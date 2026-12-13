package ubisoft

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"
	"gopkg.in/yaml.v3"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/protowire"
)

const AssetURLBase = "https://ubistatic3-a.akamaihd.net/orbit/uplay_launcher_3_0/assets/"

type CatalogEntry struct {
	UplayID       uint32
	Title         string
	ThumbImageURL string
}

type rawCacheGame struct {
	UplayID   uint32
	InstallID uint32
	GameInfo  string
}

type productInfoYAML struct {
	Root *struct {
		Name               string `yaml:"name"`
		ThumbImage         string `yaml:"thumb_image"`
		ThirdPartyPlatform any    `yaml:"third_party_platform"`
		IsULC              bool   `yaml:"is_ulc"`
		StartGame          any    `yaml:"start_game"`
		Addons             []struct {
			ID uint32 `yaml:"id"`
		} `yaml:"addons"`
	} `yaml:"root"`
	Localizations *struct {
		Default map[string]string `yaml:"default"`
	} `yaml:"localizations"`
}

func FindLauncherInstallDir() string {
	for _, access := range []uint32{registry.QUERY_VALUE | registry.WOW64_64KEY, registry.QUERY_VALUE | registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Ubisoft\Launcher`, access)
		if err == nil {
			val, _, err := k.GetStringValue("InstallDir")
			_ = k.Close()
			if err == nil && strings.TrimSpace(val) != "" {
				cleaned := strings.TrimRight(strings.TrimSpace(val), `\/`)
				if st, err := os.Stat(cleaned); err == nil && st.IsDir() {
					return cleaned
				}
			}
		}
	}
	for _, fallback := range []string{
		`C:\Program Files (x86)\Ubisoft\Ubisoft Game Launcher`,
		`C:\Program Files\Ubisoft\Ubisoft Game Launcher`,
	} {
		if st, err := os.Stat(fallback); err == nil && st.IsDir() {
			return fallback
		}
	}
	return ""
}

func FindConfigurationsCachePath() string {
	var candidates []string
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Ubisoft Game Launcher", "cache", "configuration", "configurations"))
	}
	if dir := FindLauncherInstallDir(); dir != "" {
		candidates = append(candidates, filepath.Join(dir, "cache", "configuration", "configurations"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func IsCloudLibraryAvailable() bool {
	return FindLauncherInstallDir() != "" && FindConfigurationsCachePath() != ""
}

func ReadLibraryEntries() ([]CatalogEntry, error) {
	p := FindConfigurationsCachePath()
	if p == "" {
		return nil, os.ErrNotExist
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return ParseConfigurationsBytes(raw)
}

func ParseConfigurationsBytes(data []byte) ([]CatalogEntry, error) {
	rawGames, err := decodeCacheCollection(data)
	if err != nil {
		return nil, err
	}

	dlcs := make(map[uint32]struct{})
	var entries []CatalogEntry

	for _, item := range rawGames {
		if strings.TrimSpace(item.GameInfo) == "" {
			continue
		}
		var info productInfoYAML
		if err := yaml.Unmarshal([]byte(item.GameInfo), &info); err != nil || info.Root == nil {
			continue
		}
		root := info.Root
		for _, addon := range root.Addons {
			dlcs[addon.ID] = struct{}{}
		}
		if root.ThirdPartyPlatform != nil {
			continue
		}
		if root.IsULC {
			dlcs[item.UplayID] = struct{}{}
			continue
		}
		if _, isDLC := dlcs[item.UplayID]; isDLC {
			continue
		}
		if root.StartGame == nil {
			continue
		}

		title := resolveLocalized(&info, root.Name)
		if title == "" {
			title = root.Name
		}
		title = strings.TrimSpace(title)
		if title == "" || title == "NAME" || title == "GAMENAME" {
			continue
		}

		thumbURL := resolveAssetURL(&info, root.ThumbImage)
		entries = append(entries, CatalogEntry{
			UplayID:       item.UplayID,
			Title:         title,
			ThumbImageURL: thumbURL,
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Title) < strings.ToLower(entries[j].Title)
	})
	return entries, nil
}

func ScanCloudGames(installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if !IsCloudLibraryAvailable() {
		return nil, nil
	}
	entries, err := ReadLibraryEntries()
	if err != nil {
		return nil, err
	}

	installedIDs := make(map[string]struct{})
	installedTitles := make(map[string]struct{})
	for _, g := range installed {
		if g.Platform == domain.PlatformUbisoft && g.PlatformGameId != "" {
			installedIDs[g.PlatformGameId] = struct{}{}
		}
		installedTitles[strings.ToLower(domain.NormalizeTitle(g.Title))] = struct{}{}
	}

	var out []domain.UnifiedGame
	for _, entry := range entries {
		idStr := strconv.FormatUint(uint64(entry.UplayID), 10)
		if _, ok := installedIDs[idStr]; ok {
			continue
		}
		if _, ok := installedTitles[strings.ToLower(domain.NormalizeTitle(entry.Title))]; ok {
			continue
		}
		g := domain.UnifiedGame{
			Id:              fmt.Sprintf("ubisoft:catalog:%d", entry.UplayID),
			Platform:        domain.PlatformUbisoft,
			PlatformGameId:  idStr,
			Title:           entry.Title,
			IsInstalled:     false,
			CatalogCoverUrl: entry.ThumbImageURL,
			LaunchSpec:      domain.ProtocolLaunch("uplay://install/" + idStr),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	return out, nil
}

func EnrichCatalogCoverURLs(games []domain.UnifiedGame) {
	if !IsCloudLibraryAvailable() {
		return
	}
	entries, err := ReadLibraryEntries()
	if err != nil {
		return
	}
	byID := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.ThumbImageURL != "" {
			byID[strconv.FormatUint(uint64(e.UplayID), 10)] = e.ThumbImageURL
		}
	}
	for i := range games {
		if games[i].Platform != domain.PlatformUbisoft || games[i].CatalogCoverUrl != "" {
			continue
		}
		if url, ok := byID[games[i].PlatformGameId]; ok {
			games[i].CatalogCoverUrl = url
		}
	}
}

func decodeCacheCollection(b []byte) ([]rawCacheGame, error) {
	var out []rawCacheGame
	for len(b) > 0 {
		field, wt, n, err := protowire.ConsumeTag(b)
		if err != nil {
			return out, nil
		}
		b = b[n:]
		if field == 1 && wt == protowire.WireBytes {
			msg, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				break
			}
			b = b[m:]
			if g, ok := decodeCacheGame(msg); ok {
				out = append(out, g)
			}
			continue
		}
		skip, err := protowire.SkipField(b, wt)
		if err != nil {
			break
		}
		b = b[skip:]
	}
	return out, nil
}

func decodeCacheGame(b []byte) (rawCacheGame, bool) {
	var g rawCacheGame
	for len(b) > 0 {
		field, wt, n, err := protowire.ConsumeTag(b)
		if err != nil {
			break
		}
		b = b[n:]
		switch {
		case field == 1 && wt == protowire.WireVarint:
			v, m, err := protowire.ConsumeVarint(b)
			if err != nil {
				return g, g.UplayID > 0
			}
			g.UplayID = uint32(v)
			b = b[m:]
		case field == 2 && wt == protowire.WireVarint:
			v, m, err := protowire.ConsumeVarint(b)
			if err != nil {
				return g, g.UplayID > 0
			}
			g.InstallID = uint32(v)
			b = b[m:]
		case field == 3 && wt == protowire.WireBytes:
			s, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				return g, g.UplayID > 0
			}
			g.GameInfo = string(s)
			b = b[m:]
		default:
			skip, err := protowire.SkipField(b, wt)
			if err != nil {
				return g, g.UplayID > 0
			}
			b = b[skip:]
		}
	}
	return g, g.UplayID > 0
}

func resolveLocalized(info *productInfoYAML, key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if info.Localizations != nil && info.Localizations.Default != nil {
		if v, ok := info.Localizations.Default[key]; ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return key
}

func resolveAssetURL(info *productInfoYAML, assetKey string) string {
	resolved := strings.TrimSpace(resolveLocalized(info, assetKey))
	if resolved == "" {
		return ""
	}
	lower := strings.ToLower(resolved)
	if strings.HasPrefix(lower, "http://") {
		return "https://" + resolved[len("http://"):]
	}
	if strings.HasPrefix(lower, "https://") {
		return resolved
	}
	return AssetURLBase + resolved
}
