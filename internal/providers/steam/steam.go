package steam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

var (
	vdfPairRe = regexp.MustCompile(`"([^"]+)"\s+"([^"]*)"`)
)

// FindSteamDir locates the local Steam installation via registry or standard paths.
func FindSteamDir() string {
	for _, access := range []uint32{registry.QUERY_VALUE | registry.WOW64_64KEY, registry.QUERY_VALUE | registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, access)
		if err == nil {
			val, _, err := k.GetStringValue("SteamPath")
			_ = k.Close()
			if err == nil && strings.TrimSpace(val) != "" {
				candidate := filepath.Clean(strings.ReplaceAll(val, "/", `\`))
				if st, err := os.Stat(candidate); err == nil && st.IsDir() {
					return candidate
				}
			}
		}
	}

	for _, fallback := range []string{
		`C:\Program Files (x86)\Steam`,
		`C:\Program Files\Steam`,
	} {
		if st, err := os.Stat(fallback); err == nil && st.IsDir() {
			return fallback
		}
	}
	return ""
}

// ScanInstalled scans Steam library folders directly in pure Go (no GameLib.NET required)
// by parsing steamapps/libraryfolders.vdf and appmanifest_*.acf.
func ScanInstalled() []domain.UnifiedGame {
	steamDir := FindSteamDir()
	if steamDir == "" {
		return nil
	}
	return ScanInstalledFromDir(steamDir)
}

func ScanInstalledFromDir(steamDir string) []domain.UnifiedGame {
	steamExe := filepath.Join(steamDir, "steam.exe")
	libRoots := collectLibraryFolders(steamDir)

	seen := make(map[string]struct{})
	var games []domain.UnifiedGame

	for _, root := range libRoots {
		steamapps := filepath.Join(root, "steamapps")
		entries, err := os.ReadDir(steamapps)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasPrefix(strings.ToLower(name), "appmanifest_") || !strings.HasSuffix(strings.ToLower(name), ".acf") {
				continue
			}
			game, ok := parseAppManifest(filepath.Join(steamapps, name), steamapps, steamExe)
			if !ok {
				continue
			}
			if _, dup := seen[game.Id]; dup {
				continue
			}
			seen[game.Id] = struct{}{}
			if !domain.IsExcluded(game) {
				games = append(games, game)
			}
		}
	}

	return games
}

func collectLibraryFolders(steamDir string) []string {
	seen := make(map[string]struct{})
	var roots []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		cleaned := filepath.Clean(strings.ReplaceAll(p, `\\`, `\`))
		k := strings.ToLower(cleaned)
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			roots = append(roots, cleaned)
		}
	}

	add(steamDir)
	vdfPath := filepath.Join(steamDir, "steamapps", "libraryfolders.vdf")
	raw, err := os.ReadFile(vdfPath)
	if err != nil {
		return roots
	}

	for _, m := range vdfPairRe.FindAllStringSubmatch(string(raw), -1) {
		key := strings.ToLower(m[1])
		val := m[2]
		if key == "path" {
			add(val)
		} else if _, err := strconv.Atoi(key); err == nil && strings.Contains(val, `:`) {
			// Legacy libraryfolders.vdf format: "1" "D:\\SteamLibrary"
			add(val)
		}
	}
	return roots
}

func parseAppManifest(acfPath, steamappsDir, steamExe string) (domain.UnifiedGame, bool) {
	raw, err := os.ReadFile(acfPath)
	if err != nil {
		return domain.UnifiedGame{}, false
	}

	var appID, name, installDir string
	for _, m := range vdfPairRe.FindAllStringSubmatch(string(raw), -1) {
		switch strings.ToLower(m[1]) {
		case "appid":
			if appID == "" {
				appID = strings.TrimSpace(m[2])
			}
		case "name":
			if name == "" {
				name = strings.TrimSpace(m[2])
			}
		case "installdir":
			if installDir == "" {
				installDir = strings.TrimSpace(m[2])
			}
		}
	}

	if appID == "" || name == "" || installDir == "" {
		return domain.UnifiedGame{}, false
	}

	fullInstallPath := filepath.Join(steamappsDir, "common", installDir)
	if st, err := os.Stat(fullInstallPath); err != nil || !st.IsDir() {
		return domain.UnifiedGame{}, false
	}

	normPath := domain.NormalizeInstallPath(fullInstallPath)
	id := "steam:" + appID
	if normPath != "" {
		sum := sha256.Sum256([]byte(normPath))
		id = "steam:path:" + hex.EncodeToString(sum[:])[:16]
	}

	spec := domain.ProtocolLaunch("steam://rungameid/" + appID)
	if st, err := os.Stat(steamExe); err == nil && !st.IsDir() {
		spec = domain.LauncherArgsLaunch(steamExe, "-applaunch "+appID)
	}

	return domain.UnifiedGame{
		Id:              id,
		Platform:        domain.PlatformSteam,
		PlatformGameId:  appID,
		Title:           name,
		IsInstalled:     true,
		InstallPath:     fullInstallPath,
		CatalogCoverUrl: SteamCoverURL(appID),
		LaunchSpec:      spec,
	}, true
}

func SteamCoverURL(appID string) string {
	return "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + appID + "/library_600x900.jpg"
}

type OwnedGame struct {
	AppID           int    `json:"appid"`
	Name            string `json:"name"`
	PlaytimeForever int    `json:"playtime_forever"`
	RtimeLastPlayed int64  `json:"rtime_last_played"`
}

// FetchOwnedGames queries Steam Web API IPlayerService/GetOwnedGames/v1.
func FetchOwnedGames(ctx context.Context, apiKey, steamID string) ([]OwnedGame, error) {
	if strings.TrimSpace(apiKey) == "" || strings.TrimSpace(steamID) == "" {
		return nil, nil
	}

	endpoint := fmt.Sprintf(
		"https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/?key=%s&steamid=%s&include_appinfo=1&include_played_free_games=1&format=json",
		url.QueryEscape(strings.TrimSpace(apiKey)),
		url.QueryEscape(strings.TrimSpace(steamID)),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("steam api returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Response struct {
			Games []OwnedGame `json:"games"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Response.Games, nil
}
