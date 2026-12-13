package storage

import (
	"database/sql"
	"strings"
)

func (g *GameDatabase) initialize() error {
	_, err := g.db.Exec(`
		CREATE TABLE IF NOT EXISTS games (
			id TEXT PRIMARY KEY,
			platform INTEGER NOT NULL,
			platform_game_id TEXT NOT NULL,
			title TEXT NOT NULL,
			is_installed INTEGER NOT NULL,
			install_path TEXT,
			cover_path TEXT,
			playtime_minutes INTEGER NOT NULL DEFAULT 0,
			last_played TEXT,
			is_favorite INTEGER NOT NULL DEFAULT 0,
			launch_kind TEXT NOT NULL,
			launch_value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
	`)
	return err
}

func (g *GameDatabase) migrate() error {
	hasCustomCover, err := g.hasColumn("games", "custom_cover")
	if err != nil {
		return err
	}

	if !hasCustomCover {
		if _, err := g.db.Exec("ALTER TABLE games ADD COLUMN custom_cover INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}

	_, err = g.db.Exec(`
		CREATE TABLE IF NOT EXISTS collections (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS collection_games (
			collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
			game_id TEXT NOT NULL,
			added_at TEXT NOT NULL,
			PRIMARY KEY (collection_id, game_id)
		);

		CREATE INDEX IF NOT EXISTS idx_collection_games_game
			ON collection_games(game_id);

		CREATE TABLE IF NOT EXISTS saved_favorites (
			game_id TEXT PRIMARY KEY
		);
	`)
	return err
}

func (g *GameDatabase) hasColumn(table, column string) (bool, error) {
	rows, err := g.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid     int
			name    string
			colType string
			notNull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil {
			if strings.EqualFold(name, column) {
				return true, nil
			}
		}
	}
	return false, rows.Err()
}
