// Package dbtest gives integration tests an isolated PostgreSQL database that
// already has every embedded migration applied.
//
// Applying the migrations takes about a second, and integration tests need a
// fresh database each, so Config applies them once per migration set to a
// template database and clones that template for every test (CREATE DATABASE
// ... TEMPLATE takes tens of milliseconds). Tests of the migrations themselves
// still migrate their own schema step by step.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"messeances/api/internal/database"
)

const (
	templatePrefix = "movieflow_template_"
	testPrefix     = "movieflow_test_"
	setupTimeout   = 2 * time.Minute
	cleanupTimeout = 30 * time.Second
)

// templates caches, per TEST_DATABASE_URL, the template database name once
// this test process has made sure it exists.
var templates sync.Map

// Config returns the pool configuration of a database created for this test
// with every migration applied and search_path set to public, as production
// uses. The database is dropped when the test ends: create the pool after
// calling Config, so that its t.Cleanup(pool.Close) runs before the drop.
// Without TEST_DATABASE_URL the test is skipped.
//
// The database is cloned from a template named after the migration
// fingerprint. Templates are kept, so a later run with the same migrations
// reuses them. When the role may not create databases (a direct manual
// TEST_DATABASE_URL that only grants schema creation), Config migrates a fresh
// schema of the configured database instead and sets search_path to it.
func Config(t testing.TB) *pgxpool.Config {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if strings.TrimSpace(raw) == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	base, err := pgxpool.ParseConfig(raw)
	if err != nil {
		t.Fatal("parse integration database configuration failed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	admin, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal("connect integration database failed")
	}
	closeAdmin := func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer closeCancel()
		_ = admin.Close(closeCtx)
	}
	name, err := randomName()
	if err != nil {
		closeAdmin()
		t.Fatal("generate integration database name failed")
	}
	var canCreate bool
	if err := admin.QueryRow(ctx, `SELECT rolcreatedb OR rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&canCreate); err != nil {
		closeAdmin()
		t.Fatal("read integration role privileges failed")
	}
	if !canCreate {
		return migratedSchema(t, ctx, admin, closeAdmin, base, name)
	}
	template, err := ensureTemplate(ctx, admin, base, raw)
	if err != nil {
		closeAdmin()
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" TEMPLATE "+pgx.Identifier{template}.Sanitize()); err != nil {
		closeAdmin()
		t.Fatal("clone integration template database failed")
	}
	t.Cleanup(func() {
		defer closeAdmin()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error("drop integration database failed")
		}
	})
	config := base.Copy()
	config.ConnConfig.Database = name
	config.ConnConfig.RuntimeParams["search_path"] = "public"
	return config
}

// Pool returns a pool on a fresh migrated database, see Config.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	config := Config(t)
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("create integration pool failed")
	}
	t.Cleanup(pool.Close)
	return pool
}

// ensureTemplate returns the name of the migrated template database for the
// embedded migrations, building it if needed. A session advisory lock
// serializes the build across the test processes of one go test run.
func ensureTemplate(ctx context.Context, admin *pgx.Conn, base *pgxpool.Config, raw string) (string, error) {
	fingerprint, err := database.MigrationFingerprint()
	if err != nil {
		return "", err
	}
	name := templatePrefix + fingerprint[:24]
	cacheKey := raw + "\x00" + name
	if _, ok := templates.Load(cacheKey); ok {
		return name, nil
	}
	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", name); err != nil {
		return "", errors.New("lock integration template database failed")
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		_, _ = admin.Exec(unlockCtx, "SELECT pg_advisory_unlock(hashtextextended($1, 0))", name)
	}()
	identifier := pgx.Identifier{name}.Sanitize()
	var ready bool
	err = admin.QueryRow(ctx, "SELECT datistemplate FROM pg_database WHERE datname = $1", name).Scan(&ready)
	switch {
	case err == nil && ready:
		templates.Store(cacheKey, true)
		return name, nil
	case err == nil:
		// An interrupted build left a database that was never marked ready.
		if _, err := admin.Exec(ctx, "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			return "", errors.New("drop incomplete integration template database failed")
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return "", errors.New("read integration template database failed")
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		return "", errors.New("create integration template database failed")
	}
	config := base.Copy()
	config.ConnConfig.Database = name
	config.ConnConfig.RuntimeParams["search_path"] = "public"
	if err := migrate(ctx, config); err != nil {
		dropCtx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		_, _ = admin.Exec(dropCtx, "DROP DATABASE "+identifier+" WITH (FORCE)")
		return "", err
	}
	// Refusing connections keeps clones from failing on a lingering session.
	if _, err := admin.Exec(ctx, "ALTER DATABASE "+identifier+" WITH ALLOW_CONNECTIONS false IS_TEMPLATE true"); err != nil {
		return "", errors.New("mark integration template database ready failed")
	}
	templates.Store(cacheKey, true)
	return name, nil
}

// migratedSchema is the fallback for roles that may not create databases: a
// fresh schema of the configured database, migrated in place.
func migratedSchema(t testing.TB, ctx context.Context, admin *pgx.Conn, closeAdmin func(), base *pgxpool.Config, name string) *pgxpool.Config {
	t.Helper()
	identifier := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		closeAdmin()
		t.Fatal("create integration schema failed")
	}
	t.Cleanup(func() {
		defer closeAdmin()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error("drop integration schema failed")
		}
	})
	config := base.Copy()
	config.ConnConfig.RuntimeParams["search_path"] = identifier
	if err := migrate(ctx, config); err != nil {
		t.Fatal(err)
	}
	return config
}

func migrate(ctx context.Context, config *pgxpool.Config) error {
	config = config.Copy()
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return errors.New("connect integration migration pool failed")
	}
	defer pool.Close()
	return database.RunMigrations(ctx, pool)
}

func randomName() (string, error) {
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return testPrefix + hex.EncodeToString(nonce), nil
}
