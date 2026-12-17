package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/database"
)

func TestConfigIntegration(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(raw) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal("connect integration database failed")
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	exists := func(name string) bool {
		t.Helper()
		var found bool
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&found); err != nil {
			t.Fatal(err)
		}
		return found
	}

	var canCreate bool
	if err := admin.QueryRow(ctx, `SELECT rolcreatedb OR rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&canCreate); err != nil {
		t.Fatal(err)
	}
	if canCreate {
		t.Run("cloned_databases", func(t *testing.T) {
			var names []string
			t.Run("clones", func(t *testing.T) {
				for range 2 {
					config := Config(t)
					names = append(names, config.ConnConfig.Database)
					pool, err := pgxpool.NewWithConfig(ctx, config)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(pool.Close)
					assertMigrated(t, ctx, pool, "public")
					if _, err := pool.Exec(ctx, `CREATE TABLE dbtest_isolation_marker ()`); err != nil {
						t.Fatal("clone rejected a write", err)
					}
				}
				if names[0] == names[1] || !strings.HasPrefix(names[0], testPrefix) {
					t.Fatalf("clones are not distinct test databases: %q", names)
				}
				for _, name := range names {
					if !exists(name) {
						t.Fatalf("clone %s missing during its test", name)
					}
				}
			})
			for _, name := range names {
				if exists(name) {
					t.Fatalf("clone %s survived its test", name)
				}
			}
			fingerprint, err := database.MigrationFingerprint()
			if err != nil {
				t.Fatal(err)
			}
			var template, allowConnections bool
			if err := admin.QueryRow(ctx, "SELECT datistemplate, datallowconn FROM pg_database WHERE datname = $1", templatePrefix+fingerprint[:24]).Scan(&template, &allowConnections); err != nil || !template || allowConnections {
				t.Fatalf("template is_template=%t allow_connections=%t err=%v", template, allowConnections, err)
			}
		})
	}

	t.Run("schema_fallback_without_createdb", func(t *testing.T) {
		var superuser bool
		if err := admin.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&superuser); err != nil || !superuser {
			t.Skip("creating a role without CREATEDB needs a superuser")
		}
		nonce := make([]byte, 8)
		if _, err := rand.Read(nonce); err != nil {
			t.Fatal(err)
		}
		role, password := "movieflow_test_role_"+hex.EncodeToString(nonce), hex.EncodeToString(nonce)+"-password"
		var databaseName string
		if err := admin.QueryRow(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
			t.Fatal(err)
		}
		quotedRole := pgx.Identifier{role}.Sanitize()
		if _, err := admin.Exec(ctx, "CREATE ROLE "+quotedRole+" LOGIN NOCREATEDB NOSUPERUSER PASSWORD '"+password+"'"); err != nil {
			t.Fatal("create test role failed")
		}
		t.Cleanup(func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := admin.Exec(cleanup, "DROP OWNED BY "+quotedRole); err != nil {
				t.Error("drop test role objects failed")
			}
			if _, err := admin.Exec(cleanup, "DROP ROLE "+quotedRole); err != nil {
				t.Error("drop test role failed")
			}
		})
		if _, err := admin.Exec(ctx, "GRANT CREATE ON DATABASE "+pgx.Identifier{databaseName}.Sanitize()+" TO "+quotedRole); err != nil {
			t.Fatal("grant schema creation failed")
		}
		parsed, err := url.Parse(raw)
		if err != nil {
			t.Fatal("parse integration database URL failed")
		}
		parsed.User = url.UserPassword(role, password)
		t.Setenv("TEST_DATABASE_URL", parsed.String())

		var schema string
		t.Run("schema", func(t *testing.T) {
			config := Config(t)
			if config.ConnConfig.Database != databaseName {
				t.Fatalf("fallback left the configured database: %q", config.ConnConfig.Database)
			}
			schema = strings.Trim(config.ConnConfig.RuntimeParams["search_path"], `"`)
			if !strings.HasPrefix(schema, testPrefix) {
				t.Fatalf("fallback search_path=%q", config.ConnConfig.RuntimeParams["search_path"])
			}
			pool, err := pgxpool.NewWithConfig(ctx, config)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)
			assertMigrated(t, ctx, pool, schema)
		})
		var survived bool
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)", schema).Scan(&survived); err != nil || survived {
			t.Fatalf("fallback schema %q survived its test (err=%v)", schema, err)
		}
	})
}

// assertMigrated checks that pool runs in schema with every migration applied
// and that the isolated database holds no other test's objects.
func assertMigrated(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string) {
	t.Helper()
	var current string
	if err := pool.QueryRow(ctx, "SELECT current_schema()").Scan(&current); err != nil || current != schema {
		t.Fatalf("current_schema=%q want %q err=%v", current, schema, err)
	}
	var applied, latest int64
	if err := pool.QueryRow(ctx, "SELECT count(*), max(version) FROM movieflow_schema_migrations").Scan(&applied, &latest); err != nil || applied < 100 || applied != latest {
		t.Fatalf("migrations applied=%d latest=%d err=%v", applied, latest, err)
	}
	if err := database.RunMigrations(ctx, pool); err != nil {
		t.Fatal("repeat migration run failed", err)
	}
	var shared bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('dbtest_isolation_marker') IS NOT NULL").Scan(&shared); err != nil || shared {
		t.Fatalf("database shared with another test: marker=%t err=%v", shared, err)
	}
}
