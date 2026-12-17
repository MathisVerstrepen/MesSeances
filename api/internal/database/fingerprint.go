package database

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// MigrationFingerprint identifies the embedded migration set: it changes
// whenever a migration is added, renamed or edited. Integration tests key
// their migrated template database on it.
func MigrationFingerprint() (string, error) {
	migrations, err := embeddedMigrations()
	if err != nil {
		return "", fmt.Errorf("database migration discovery failed")
	}
	return fingerprintMigrations(migrations), nil
}

// fingerprintMigrations hashes each migration's version, name and SQL with
// length prefixes, so moving bytes between fields changes the result.
func fingerprintMigrations(migrations []migration) string {
	hash := sha256.New()
	for _, item := range migrations {
		var header [8]byte
		binary.BigEndian.PutUint64(header[:], uint64(item.version))
		hash.Write(header[:])
		for _, part := range []string{item.name, item.sql} {
			binary.BigEndian.PutUint64(header[:], uint64(len(part)))
			hash.Write(header[:])
			hash.Write([]byte(part))
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}
