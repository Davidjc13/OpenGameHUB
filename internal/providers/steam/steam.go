package steam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

var storeAppDetailsEndpoint = "https://store.steampowered.com/api/appdetails"

// FindLocalCachedCoverDefault locates a locally cached Steam cover under the
// detected Steam installation's appcache/librarycache directory.
func FindLocalCachedCoverDefault(appID string) string {
	return FindLocalCachedCover(FindSteamDir(), appID)
}

// FindLocalCachedCover locates a locally cached Steam cover for appID under
// <steamDir>\appcache\librarycache, supporting both legacy flat files
// (<appID>_library_600x900.jpg, <appID>_library_600x900_2x.jpg, <appID>_header.jpg)
// and Steam's newer per-app / hash-subfolder layout (<appID>\...\*library_600x900*.jpg,
// *library_capsule*.jpg, *header*.jpg).
func FindLocalCachedCover(steamDir, appID string) string {
	steamDir = strings.TrimSpace(steamDir)
	id, ok := normalizeNumericAppID(appID)
	if steamDir == "" || !ok {
		return ""
	}

	cacheDir := filepath.Join(steamDir, "appcache", "librarycache")

	// 1. Legacy flat portrait covers (fastest, zero directory walk).
	for _, name := range []string{
		id + "_library_600x900.jpg",
		id + "_library_600x900_2x.jpg",
	} {
		candidate := filepath.Join(cacheDir, name)
		if isNonEmptyFile(candidate) {
			return candidate
		}
	}

	// 2. Per-app subfolder (<cacheDir>\<appID>\, including hash subfolders).
	var (
		bestNestedPortrait string
		bestPortraitRank   = 999
		bestNestedHeader   string
		bestHeaderRank     = 999
	)

	appSubdir := filepath.Join(cacheDir, id)
	if st, err := os.Stat(appSubdir); err == nil && st.IsDir() {
		_ = filepath.WalkDir(appSubdir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			lower := strings.ToLower(d.Name())
			if !strings.HasSuffix(lower, ".jpg") && !strings.HasSuffix(lower, ".jpeg") {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.Size() <= 0 {
				return nil
			}

			rank, isPortrait := rankNestedSteamCover(lower)
			if rank < 0 {
				return nil
			}
			if isPortrait {
				if rank < bestPortraitRank || (rank == bestPortraitRank && p < bestNestedPortrait) {
					bestPortraitRank = rank
					bestNestedPortrait = p
				}
			} else {
				if rank < bestHeaderRank || (rank == bestHeaderRank && p < bestNestedHeader) {
					bestHeaderRank = rank
					bestNestedHeader = p
				}
			}
			return nil
		})
	}

	if bestNestedPortrait != "" {
		return bestNestedPortrait
	}

	// 3. Fallback to flat header cover, then nested header cover.
	flatHeader := filepath.Join(cacheDir, id+"_header.jpg")
	if isNonEmptyFile(flatHeader) {
		return flatHeader
	}
	return bestNestedHeader
}

func rankNestedSteamCover(lower string) (rank int, isPortrait bool) {
	switch {
	case lower == "library_600x900.jpg" || lower == "library_600x900_2x.jpg":
		return 0, true
	case strings.Contains(lower, "library_600x900"):
		return 1, true
	case lower == "library_capsule_2x.jpg":
		return 2, true
	case lower == "library_capsule.jpg":
		return 3, true
	case strings.Contains(lower, "library_capsule"):
		return 4, true
	case lower == "header.jpg" || lower == "header_2x.jpg":
		return 0, false
	case strings.Contains(lower, "header"):
		return 1, false
	default:
		return -1, false
	}
}

func isNonEmptyFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Size() > 0
}

func normalizeNumericAppID(appID string) (string, bool) {
	id := strings.TrimSpace(appID)
	if id == "" {
		return "", false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return "", false
		}
	}
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return "", false
	}
	return id, true
}

// FetchStoreCoverURLs queries Steam's appdetails API for cover artwork URLs
// (header_image, background_raw, capsule_image), normalized to HTTPS without
// query parameters (matching C# SteamStoreClient.GetCoverUrlsAsync).
func FetchStoreCoverURLs(ctx context.Context, client *http.Client, appID string) []string {
	id, ok := normalizeNumericAppID(appID)
	if !ok {
		return nil
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}

	endpoint := fmt.Sprintf("%s?appids=%s&l=english&filters=basic", storeAppDetailsEndpoint, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil
	}
	return ParseStoreCoverURLs(body, id)
}

// ParseStoreCoverURLs extracts normalized HTTPS cover URLs from a Steam store
// appdetails JSON response body for the specified appID.
func ParseStoreCoverURLs(body []byte, appID string) []string {
	id, ok := normalizeNumericAppID(appID)
	if !ok || len(body) == 0 {
		return nil
	}

	var payload map[string]struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	entry, ok := payload[id]
	if !ok || !entry.Success || len(entry.Data) == 0 {
		return nil
	}

	var data struct {
		HeaderImage   string `json:"header_image"`
		BackgroundRaw string `json:"background_raw"`
		CapsuleImage  string `json:"capsule_image"`
	}
	if err := json.Unmarshal(entry.Data, &data); err != nil {
		return nil
	}

	var urls []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		normalized := normalizeStoreAssetURL(raw)
		if normalized == "" {
			return
		}
		key := strings.ToLower(normalized)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		urls = append(urls, normalized)
	}

	add(data.HeaderImage)
	add(data.BackgroundRaw)
	add(data.CapsuleImage)
	return urls
}

func normalizeStoreAssetURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "http://") {
		u = "https://" + u[len("http://"):]
	} else if !strings.HasPrefix(lower, "https://") {
		return ""
	}
	if idx := strings.IndexByte(u, '?'); idx >= 0 {
		u = u[:idx]
	}
	return u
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
