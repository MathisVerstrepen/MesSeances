package database

import (
	"regexp"
	"testing"
)

func TestMigrationFingerprint(t *testing.T) {
	first, err := MigrationFingerprint()
	if err != nil {
		t.Fatal(err)
	}
	second, err := MigrationFingerprint()
	if err != nil || first != second {
		t.Fatalf("fingerprint is not stable: %q %q err=%v", first, second, err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(first) {
		t.Fatalf("fingerprint=%q, want 64 lowercase hex digits", first)
	}
	if first != fingerprintMigrations(mustEmbeddedMigrations(t)) {
		t.Fatal("exported fingerprint differs from the embedded migrations' one")
	}

	base := []migration{{version: 1, name: "001_a.sql", sql: "CREATE TABLE a ();"}, {version: 2, name: "002_b.sql", sql: "SELECT 1;"}}
	want := fingerprintMigrations(base)
	for name, changed := range map[string][]migration{
		"sql edited":       {base[0], {version: 2, name: "002_b.sql", sql: "SELECT 2;"}},
		"renamed":          {base[0], {version: 2, name: "002_c.sql", sql: "SELECT 1;"}},
		"renumbered":       {base[0], {version: 3, name: "002_b.sql", sql: "SELECT 1;"}},
		"migration added":  {base[0], base[1], {version: 3, name: "003_c.sql", sql: ""}},
		"migration absent": {base[0]},
		"field boundary":   {base[0], {version: 2, name: "002_b.sqlS", sql: "ELECT 1;"}},
	} {
		if fingerprintMigrations(changed) == want {
			t.Errorf("%s: fingerprint unchanged", name)
		}
	}
}
