package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// GameDatabase provides 100% schema-compatible access to OpenGameHUB's SQLite library.db
// while bounding SQLite page cache memory (2 MiB) for low idle RAM.
type GameDatabase struct {
	db *sql.DB
}

func OpenGameDatabase(dbPath string) (*GameDatabase, error) {
	if dbPath == "" {
		dbPath = LibraryDBPath()
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}

	// Single connection pool keeps SQLite memory overhead minimal and avoids lock contention.
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA cache_size = -2000;", // Cap SQLite page cache to ~2 MiB
		"PRAGMA temp_store = FILE;",
		"PRAGMA busy_timeout = 5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}

	gdb := &GameDatabase{db: db}
	if err := gdb.initialize(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := gdb.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return gdb, nil
}

// DB exposes the underlying *sql.DB handle for diagnostic or advanced operations.
func (g *GameDatabase) DB() *sql.DB {
	if g == nil {
		return nil
	}
	return g.db
}

func (g *GameDatabase) Close() error {
	if g == nil || g.db == nil {
		return nil
	}
	return g.db.Close()
}

func (g *GameDatabase) ReleaseUnusedMemory() {
	if g == nil || g.db == nil {
		return
	}
	_, _ = g.db.Exec("PRAGMA shrink_memory;")
}

func parseIsoTimestamp(s string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.9999999",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized timestamp %q", s)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func newUUIDHex() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:])
}
