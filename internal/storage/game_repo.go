package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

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

func (g *GameDatabase) UpsertGame(game domain.UnifiedGame) error {
	return g.UpsertGames([]domain.UnifiedGame{game})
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

// SetCustomCoverPath atomically updates cover_path and sets custom_cover = 1.
func (g *GameDatabase) SetCustomCoverPath(gameID, coverPath string) error {
	_, err := g.db.Exec(
		"UPDATE games SET cover_path = ?, custom_cover = 1 WHERE id = ?",
		coverPath, gameID,
	)
	return err
}

// ResetCustomCover clears custom_cover and cover_path for gameID.
func (g *GameDatabase) ResetCustomCover(gameID string) error {
	_, err := g.db.Exec(
		"UPDATE games SET custom_cover = 0, cover_path = '' WHERE id = ?",
		gameID,
	)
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

// AddPlaytimeMinutes increments playtime_minutes for gameID by minutes.
func (g *GameDatabase) AddPlaytimeMinutes(gameID string, minutes int) error {
	if minutes <= 0 {
		return nil
	}
	_, err := g.db.Exec(
		"UPDATE games SET playtime_minutes = playtime_minutes + ? WHERE id = ?",
		minutes, gameID,
	)
	return err
}

func (g *GameDatabase) RecordLauncherLaunch(id string, launchedAt time.Time) error {
	_, err := g.db.Exec(
		"UPDATE games SET last_played = ? WHERE id = ?",
		launchedAt.UTC().Format(time.RFC3339Nano),
		id,
	)
	return err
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

// ClearAllGames deletes all persisted games and collection memberships while keeping remembered favorites.
func (g *GameDatabase) ClearAllGames() error {
	tx, err := g.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec("DELETE FROM collection_games"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM games"); err != nil {
		return err
	}
	return tx.Commit()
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
