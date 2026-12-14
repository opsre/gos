package bootstrap

import (
	"path/filepath"
	"testing"
)

func TestArtifactForeignKeysOnPooledConnections(t *testing.T) {
	cfg := defaultConfig()
	cfg.Database.Driver = "sqlite"
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "registry.db")
	cfg.Database.MaxOpenConns = 2
	db, err := OpenDatabase(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for range 2 {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var enabled int
		if err := conn.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled != 1 {
			t.Fatalf("foreign_keys=%d err=%v", enabled, err)
		}
	}
}
