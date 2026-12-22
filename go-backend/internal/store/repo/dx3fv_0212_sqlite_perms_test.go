package repo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDX3FV0212_OpenEnforces0600OnSQLiteFiles(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "panel.db")

	r, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer r.Close()

	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		info, statErr := os.Stat(f)
		if statErr != nil {
			if f == dbPath {
				t.Fatalf("db file missing: %v", statErr)
			}
			continue
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("expected %s mode 0600, got %04o", f, mode)
		}
	}
}
