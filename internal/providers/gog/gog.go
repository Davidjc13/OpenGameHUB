package gog

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

const originalTitlePieceTypeID = 407

func DefaultDatabasePath() string {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "GOG.com", "Galaxy", "storage", "galaxy-2.0.db")
}

func FindGalaxyClientExecutable() string {
	for _, c := range []string{
		`C:\Program Files (x86)\GOG Galaxy\GalaxyClient.exe`,
		`C:\Program Files\GOG Galaxy\GalaxyClient.exe`,
	} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// ScanInstalledFromDB reads installed GOG games directly from galaxy-2.0.db in Go.
func ScanInstalledFromDB(dbPath, clientExe string) ([]domain.UnifiedGame, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, nil
	}

	db, err := sql.Open("sqlite", dbPath+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT
			ibp.productId,
			ibp.installationPath,
			gp.value
		FROM InstalledBaseProducts ibp
		LEFT JOIN GamePieces gp
			ON gp.releaseKey = ('gog_' || ibp.productId) AND gp.gamePieceTypeId = ?
	`, originalTitlePieceTypeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var games []domain.UnifiedGame
	for rows.Next() {
		var (
			productID   int64
			installPath sql.NullString
			titleJSON   sql.NullString
		)
		if err := rows.Scan(&productID, &installPath, &titleJSON); err != nil {
			continue
		}
		if !installPath.Valid || strings.TrimSpace(installPath.String) == "" {
			continue
		}
		if st, err := os.Stat(installPath.String); err != nil || !st.IsDir() {
			continue
		}

		title := extractTitle(titleJSON.String)
		if title == "" {
			title = filepath.Base(installPath.String)
		}

		normPath := domain.NormalizeInstallPath(installPath.String)
		id := fmt.Sprintf("gog:catalog:%d", productID)
		if normPath != "" {
			sum := sha256.Sum256([]byte(normPath))
			id = "gog:path:" + hex.EncodeToString(sum[:])[:16]
		}

		spec := domain.ProtocolLaunch(fmt.Sprintf("goggalaxy://openGameView/gog_%d", productID))
		if clientExe != "" {
			spec = domain.LauncherArgsLaunch(
				clientExe,
				fmt.Sprintf(`/command=runGame /gameId=%d /path="%s"`, productID, installPath.String),
			)
		}

		game := domain.UnifiedGame{
			Id:             id,
			Platform:       domain.PlatformGog,
			PlatformGameId: strconv.FormatInt(productID, 10),
			Title:          title,
			IsInstalled:    true,
			InstallPath:    installPath.String,
			LaunchSpec:     spec,
		}
		if !domain.IsExcluded(game) {
			games = append(games, game)
		}
	}
	return games, rows.Err()
}

// ScanCloudFromDB reads owned uninstalled GOG titles from galaxy-2.0.db.
func ScanCloudFromDB(dbPath string) ([]domain.UnifiedGame, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, nil
	}

	db, err := sql.Open("sqlite", dbPath+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT
			ptr.gogId,
			ptr.releaseKey,
			gp.value
		FROM LibraryReleases lr
		INNER JOIN ProductsToReleaseKeys ptr ON ptr.releaseKey = lr.releaseKey
		INNER JOIN ReleaseProperties rp ON rp.releaseKey = lr.releaseKey
		LEFT JOIN GamePieces gp ON gp.releaseKey = lr.releaseKey AND gp.gamePieceTypeId = ?
		WHERE rp.isDlc = 0 AND rp.isVisibleInLibrary = 1
		ORDER BY ptr.releaseKey
	`, originalTitlePieceTypeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var games []domain.UnifiedGame
	for rows.Next() {
		var (
			gogID      int64
			releaseKey string
			titleJSON  sql.NullString
		)
		if err := rows.Scan(&gogID, &releaseKey, &titleJSON); err != nil {
			continue
		}
		title := extractTitle(titleJSON.String)
		if title == "" {
			continue
		}
		game := domain.UnifiedGame{
			Id:             fmt.Sprintf("gog:catalog:%d@%s", gogID, releaseKey),
			Platform:       domain.PlatformGog,
			PlatformGameId: strconv.FormatInt(gogID, 10),
			Title:          title,
			IsInstalled:    false,
			LaunchSpec:     domain.ProtocolLaunch("goggalaxy://openGameView/" + releaseKey),
		}
		if !domain.IsExcluded(game) {
			games = append(games, game)
		}
	}
	return games, rows.Err()
}

func extractTitle(rawJSON string) string {
	if strings.TrimSpace(rawJSON) == "" {
		return ""
	}
	var payload struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &payload); err == nil {
		return strings.TrimSpace(payload.Title)
	}
	return ""
}
