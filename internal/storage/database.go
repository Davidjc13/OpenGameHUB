package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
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

func (g *GameDatabase) Close() error {
	if g == nil || g.db == nil {
		return nil
	}
	return g.db.Close()
}

func (g *GameDatabase) ReleaseUnusedMemory() {
	_, _ = g.db.Exec("PRAGMA shrink_memory;")
}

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
	rows, err := g.db.Query("PRAGMA table_info(games)")
	if err != nil {
		return err
	}
	hasCustomCover := false
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err == nil {
			if strings.EqualFold(name, "custom_cover") {
				hasCustomCover = true
			}
		}
	}
	_ = rows.Close()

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

func (g *GameDatabase) GetAllGames() ([]domain.UnifiedGame, error) {
	rows, err := g.db.Query(`
		SELECT
			id, platform, platform_game_id, title, is_installed,
			install_path, cover_path, custom_cover, playtime_minutes,
			last_played, is_favorite, launch_kind, launch_value
		FROM games
		ORDER BY title COLLATE NOCASE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var games []domain.UnifiedGame
	for rows.Next() {
		var (
			game           domain.UnifiedGame
			platformInt    int
			isInstalledInt int
			installPath    sql.NullString
			coverPath      sql.NullString
			customCoverInt int
			lastPlayedStr  sql.NullString
			isFavoriteInt  int
		)
		if err := rows.Scan(
			&game.Id,
			&platformInt,
			&game.PlatformGameId,
			&game.Title,
			&isInstalledInt,
			&installPath,
			&coverPath,
			&customCoverInt,
			&game.PlaytimeMinutes,
			&lastPlayedStr,
			&isFavoriteInt,
			&game.LaunchSpec.Kind,
			&game.LaunchSpec.Value,
		); err != nil {
			return nil, err
		}

		game.Platform = domain.Platform(platformInt)
		game.IsInstalled = isInstalledInt == 1
		if installPath.Valid {
			game.InstallPath = installPath.String
		}
		if coverPath.Valid {
			game.CoverPath = coverPath.String
		}
		game.HasCustomCover = customCoverInt == 1
		game.IsFavorite = isFavoriteInt == 1
		if lastPlayedStr.Valid && strings.TrimSpace(lastPlayedStr.String) != "" {
			if t, err := parseIsoTimestamp(lastPlayedStr.String); err == nil {
				game.LastPlayed = &t
			}
		}

		games = append(games, game)
	}
	return games, rows.Err()
}

func (g *GameDatabase) UpsertGames(games []domain.UnifiedGame) error {
	if len(games) == 0 {
		return nil
	}

	tx, err := g.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
		INSERT INTO games (
			id, platform, platform_game_id, title, is_installed, install_path,
			cover_path, custom_cover, playtime_minutes, last_played, is_favorite,
			launch_kind, launch_value, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			platform = excluded.platform,
			platform_game_id = excluded.platform_game_id,
			title = excluded.title,
			is_installed = excluded.is_installed,
			install_path = excluded.install_path,
			cover_path = COALESCE(NULLIF(excluded.cover_path, ''), games.cover_path),
			custom_cover = excluded.custom_cover,
			playtime_minutes = excluded.playtime_minutes,
			last_played = excluded.last_played,
			launch_kind = excluded.launch_kind,
			launch_value = excluded.launch_value,
			updated_at = excluded.updated_at;
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, game := range games {
		var installPath any
		if strings.TrimSpace(game.InstallPath) != "" {
			installPath = game.InstallPath
		}
		var coverPath any
		if strings.TrimSpace(game.CoverPath) != "" {
			coverPath = game.CoverPath
		}
		var lastPlayed any
		if game.LastPlayed != nil {
			lastPlayed = game.LastPlayed.UTC().Format(time.RFC3339Nano)
		}

		if _, err := stmt.Exec(
			game.Id,
			int(game.Platform),
			game.PlatformGameId,
			game.Title,
			boolToInt(game.IsInstalled),
			installPath,
			coverPath,
			boolToInt(game.HasCustomCover),
			game.PlaytimeMinutes,
			lastPlayed,
			boolToInt(game.IsFavorite),
			game.LaunchSpec.Kind,
			game.LaunchSpec.Value,
			now,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// SyncScannedGames mirrors C# GameDatabase.SyncScannedGames: preserves favorites,
// custom covers, cached covers, and last_played while pruning removed entries.
func (g *GameDatabase) SyncScannedGames(scanned []domain.UnifiedGame, normalizeTitle func(string) string) error {
	if len(scanned) == 0 {
		return nil
	}

	existing, err := g.GetAllGames()
	if err != nil {
		return err
	}

	rememberedFavs, err := g.getRememberedFavoriteIDs()
	if err != nil {
		return err
	}

	favByID := make(map[string]bool)
	favKeys := make(map[string]bool)
	favTitles := make(map[string]bool)
	existingCovers := make(map[string]string, len(existing))
	existingCustom := make(map[string]bool)
	existingLastPlayed := make(map[string]time.Time)
	existingIDs := make(map[string]struct{}, len(existing))

	for _, e := range existing {
		existingIDs[e.Id] = struct{}{}
		if e.IsFavorite {
			favByID[e.Id] = true
			favKeys[strings.ToLower(favoriteKey(int(e.Platform), e.PlatformGameId, e.InstallPath))] = true
			if normalizeTitle != nil {
				favTitles[strings.ToLower(normalizeTitle(e.Title))] = true
			}
		}
		if e.HasCustomCover {
			existingCustom[e.Id] = true
		}
		if strings.TrimSpace(e.CoverPath) != "" {
			existingCovers[e.Id] = e.CoverPath
		}
		if e.LastPlayed != nil {
			existingLastPlayed[e.Id] = *e.LastPlayed
		}
	}

	for i := range scanned {
		game := &scanned[i]
		titleKey := ""
		if normalizeTitle != nil {
			titleKey = strings.ToLower(normalizeTitle(game.Title))
		}
		game.IsFavorite = favByID[game.Id] ||
			rememberedFavs[game.Id] ||
			favKeys[strings.ToLower(favoriteKey(int(game.Platform), game.PlatformGameId, game.InstallPath))] ||
			(titleKey != "" && favTitles[titleKey])

		if existingCustom[game.Id] {
			game.HasCustomCover = true
		}
		if strings.TrimSpace(game.CoverPath) == "" {
			if c := existingCovers[game.Id]; c != "" {
				game.CoverPath = c
			}
		}
		if strings.TrimSpace(game.CoverPath) == "" {
			cachePath := CoverCachePath(game.Id)
			if st, err := os.Stat(cachePath); err == nil && !st.IsDir() && st.Size() > 0 {
				game.CoverPath = cachePath
			}
		}
		if lp, ok := existingLastPlayed[game.Id]; ok {
			lpCopy := lp
			game.LastPlayed = &lpCopy
		}
	}

	if err := g.UpsertGames(scanned); err != nil {
		return err
	}

	scannedIDs := make(map[string]struct{}, len(scanned))
	for _, s := range scanned {
		scannedIDs[s.Id] = struct{}{}
	}

	var removedIDs []string
	for id := range existingIDs {
		if _, ok := scannedIDs[id]; !ok {
			removedIDs = append(removedIDs, id)
		}
	}
	if len(removedIDs) == 0 {
		return nil
	}

	tx, err := g.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	delGame, err := tx.Prepare("DELETE FROM games WHERE id = ?")
	if err != nil {
		return err
	}
	defer delGame.Close()

	delCol, err := tx.Prepare("DELETE FROM collection_games WHERE game_id = ?")
	if err != nil {
		return err
	}
	defer delCol.Close()

	for _, id := range removedIDs {
		if _, err := delGame.Exec(id); err != nil {
			return err
		}
		if _, err := delCol.Exec(id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (g *GameDatabase) SetFavorite(id string, isFavorite bool) error {
	if _, err := g.db.Exec("UPDATE games SET is_favorite = ? WHERE id = ?", boolToInt(isFavorite), id); err != nil {
		return err
	}
	if isFavorite {
		_, err := g.db.Exec("INSERT OR IGNORE INTO saved_favorites (game_id) VALUES (?)", id)
		return err
	}
	_, err := g.db.Exec("DELETE FROM saved_favorites WHERE game_id = ?", id)
	return err
}

func (g *GameDatabase) UpdateCoverPath(id, coverPath string) error {
	_, err := g.db.Exec("UPDATE games SET cover_path = ? WHERE id = ?", coverPath, id)
	return err
}

func (g *GameDatabase) SetCustomCover(id string, hasCustom bool) error {
	_, err := g.db.Exec("UPDATE games SET custom_cover = ? WHERE id = ?", boolToInt(hasCustom), id)
	return err
}

func (g *GameDatabase) UpdatePlaytime(id string, playtimeMinutes int, lastPlayed *time.Time) error {
	var lp any
	if lastPlayed != nil {
		lp = lastPlayed.UTC().Format(time.RFC3339Nano)
	}
	_, err := g.db.Exec(
		"UPDATE games SET playtime_minutes = ?, last_played = COALESCE(?, last_played) WHERE id = ?",
		playtimeMinutes, lp, id,
	)
	return err
}

func (g *GameDatabase) RenameCollection(id, name string) error {
	_, err := g.db.Exec(
		"UPDATE collections SET name = ?, updated_at = ? WHERE id = ?",
		strings.TrimSpace(name), time.Now().UTC().Format(time.RFC3339Nano), id,
	)
	return err
}

func (g *GameDatabase) DeleteCollection(id string) error {
	_, err := g.db.Exec("DELETE FROM collections WHERE id = ?", id)
	return err
}

func (g *GameDatabase) RemoveGameFromCollection(collectionID, gameID string) error {
	_, err := g.db.Exec(
		"DELETE FROM collection_games WHERE collection_id = ? AND game_id = ?",
		collectionID, gameID,
	)
	return err
}

func (g *GameDatabase) GetMembershipIndex() (map[string]map[string]struct{}, error) {
	rows, err := g.db.Query("SELECT collection_id, game_id FROM collection_games")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	idx := make(map[string]map[string]struct{})
	for rows.Next() {
		var colID, gameID string
		if err := rows.Scan(&colID, &gameID); err != nil {
			return nil, err
		}
		if idx[gameID] == nil {
			idx[gameID] = make(map[string]struct{})
		}
		idx[gameID][colID] = struct{}{}
	}
	return idx, rows.Err()
}

func (g *GameDatabase) RecordLauncherLaunch(id string, launchedAt time.Time) error {
	_, err := g.db.Exec(
		"UPDATE games SET last_played = ? WHERE id = ?",
		launchedAt.UTC().Format(time.RFC3339Nano),
		id,
	)
	return err
}

func (g *GameDatabase) GetUserCollections() ([]domain.UserCollection, error) {
	rows, err := g.db.Query(`
		SELECT id, name, sort_order
		FROM collections
		ORDER BY sort_order, name COLLATE NOCASE
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []domain.UserCollection
	for rows.Next() {
		var c domain.UserCollection
		if err := rows.Scan(&c.Id, &c.Name, &c.SortOrder); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (g *GameDatabase) CreateCollection(name string) (domain.UserCollection, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var maxOrder sql.NullInt64
	_ = g.db.QueryRow("SELECT MAX(sort_order) FROM collections").Scan(&maxOrder)
	order := 0
	if maxOrder.Valid {
		order = int(maxOrder.Int64) + 1
	}

	col := domain.UserCollection{
		Id:        newUUIDHex(),
		Name:      strings.TrimSpace(name),
		SortOrder: order,
	}
	_, err := g.db.Exec(
		"INSERT INTO collections (id, name, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		col.Id, col.Name, col.SortOrder, now, now,
	)
	return col, err
}

func (g *GameDatabase) AddGameToCollection(collectionID, gameID string) error {
	_, err := g.db.Exec(
		"INSERT OR IGNORE INTO collection_games (collection_id, game_id, added_at) VALUES (?, ?, ?)",
		collectionID, gameID, time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (g *GameDatabase) GetCollectionGameIDs(collectionID string) (map[string]struct{}, error) {
	rows, err := g.db.Query("SELECT game_id FROM collection_games WHERE collection_id = ?", collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = struct{}{}
	}
	return ids, rows.Err()
}

func (g *GameDatabase) DeleteGame(id string) (bool, error) {
	res, err := g.db.Exec("DELETE FROM games WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		_, _ = g.db.Exec("DELETE FROM collection_games WHERE game_id = ?", id)
		return true, nil
	}
	return false, nil
}

func (g *GameDatabase) getRememberedFavoriteIDs() (map[string]bool, error) {
	rows, err := g.db.Query("SELECT game_id FROM saved_favorites")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func favoriteKey(platform int, platformGameID, installPath string) string {
	norm := normalizePathNoExistCheck(installPath)
	if norm == "" {
		norm = platformGameID
	}
	return fmt.Sprintf("%d|%s", platform, norm)
}

func normalizePathNoExistCheck(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	return strings.TrimRight(abs, `\/`)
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
