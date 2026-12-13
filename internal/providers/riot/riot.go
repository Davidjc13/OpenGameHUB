package riot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type CatalogEntry struct {
	ProductID string
	Title     string
	Patchline string
}

var knownProducts = []CatalogEntry{
	{ProductID: "league_of_legends", Title: "League of Legends", Patchline: "live"},
	{ProductID: "valorant", Title: "VALORANT", Patchline: "live"},
	{ProductID: "bacon", Title: "Legends of Runeterra", Patchline: "live"},
	{ProductID: "lion", Title: "2XKO", Patchline: "live"},
	{ProductID: "tft", Title: "Teamfight Tactics", Patchline: "live"},
}

var (
	metadataFolderRe = regexp.MustCompile(`(?i)^([a-z0-9_]+)\.([a-z0-9_]+)$`)
	launchProductRe  = regexp.MustCompile(`(?i)--launch-product=([a-z0-9_]+)`)
)

var productCoverIDs = map[string][]string{
	"league_of_legends": {"co49wj", "cobpn7"},
	"bacon":             {"co3wnv"},
	"valorant":          {"cobtjo"},
	"lion":              {"cobwkh"},
	"tft":               {"co8jux"},
}

var titleCoverIDs = map[string][]string{
	"league of legends":    {"co49wj", "cobpn7"},
	"legends of runeterra": {"co3wnv"},
	"valorant":             {"cobtjo"},
	"teamfight tactics":    {"co8jux"},
	"tft":                  {"co8jux"},
	"2xko":                 {"cobwkh"},
}

func FindClientServicesExecutable() string {
	for _, c := range buildClientCandidates() {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func IsLauncherInstalled() bool {
	return FindClientServicesExecutable() != ""
}

func ScanCloudGames(installed []domain.UnifiedGame) []domain.UnifiedGame {
	clientExe := FindClientServicesExecutable()
	if clientExe == "" {
		return nil
	}

	entries := ReadLibraryEntries()
	var out []domain.UnifiedGame
	for _, entry := range entries {
		if isProductInstalled(entry.ProductID, entry.Patchline) {
			continue
		}
		if matchesAnyInstalled(installed, entry) {
			continue
		}
		coverURL := ""
		if urls := GetCoverURLs(entry.ProductID, entry.Title, ""); len(urls) > 0 {
			coverURL = urls[0]
		}
		args := fmt.Sprintf("--launch-product=%s --launch-patchline=%s --skip-to-install", entry.ProductID, entry.Patchline)
		g := domain.UnifiedGame{
			Id:              fmt.Sprintf("riot:catalog:%s@%s", entry.ProductID, entry.Patchline),
			Platform:        domain.PlatformRiot,
			PlatformGameId:  entry.ProductID,
			Title:           entry.Title,
			IsInstalled:     false,
			CatalogCoverUrl: coverURL,
			LaunchSpec:      domain.LauncherArgsLaunch(clientExe, args),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	return out
}

func ReadLibraryEntries() []CatalogEntry {
	byID := make(map[string]CatalogEntry)
	for _, p := range knownProducts {
		byID[strings.ToLower(p.ProductID)] = p
	}
	for _, disc := range discoverMetadataProducts() {
		key := strings.ToLower(disc.ProductID)
		if key == "riot_client" || key == "riotclient" {
			continue
		}
		if _, exists := byID[key]; !exists {
			byID[key] = disc
		}
	}
	out := make([]CatalogEntry, 0, len(byID))
	for _, v := range byID {
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

// GetCoverURLs returns static IGDB cover URLs for Riot titles.
func GetCoverURLs(platformGameID, title, launchValue string) []string {
	var ids []string
	seen := make(map[string]struct{})
	add := func(list []string) {
		for _, id := range list {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, "https://images.igdb.com/igdb/image/upload/t_cover_big/"+id+".jpg")
			}
		}
	}

	if m := launchProductRe.FindStringSubmatch(launchValue); len(m) == 2 {
		add(productCoverIDs[strings.ToLower(m[1])])
	}
	if platformGameID != "" {
		add(productCoverIDs[strings.ToLower(platformGameID)])
	}
	norm := strings.ToLower(domain.NormalizeTitle(title))
	add(titleCoverIDs[norm])
	return ids
}

func EnrichCatalogCoverURLs(games []domain.UnifiedGame) {
	for i := range games {
		if games[i].Platform != domain.PlatformRiot || games[i].CatalogCoverUrl != "" {
			continue
		}
		if urls := GetCoverURLs(games[i].PlatformGameId, games[i].Title, games[i].LaunchSpec.Value); len(urls) > 0 {
			games[i].CatalogCoverUrl = urls[0]
		}
	}
}

func isProductInstalled(productID, patchline string) bool {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	settingsPath := filepath.Join(pd, "Riot Games", "Metadata", productID+"."+patchline, productID+"."+patchline+".product_settings.yaml")
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		return false
	}
	var doc struct {
		ProductInstallFullPath string `yaml:"product_install_full_path"`
	}
	if err := yaml.Unmarshal(raw, &doc); err == nil && strings.TrimSpace(doc.ProductInstallFullPath) != "" {
		if st, err := os.Stat(doc.ProductInstallFullPath); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func matchesAnyInstalled(installed []domain.UnifiedGame, entry CatalogEntry) bool {
	entryNorm := strings.ToLower(domain.NormalizeTitle(entry.Title))
	for _, g := range installed {
		if g.Platform != domain.PlatformRiot {
			continue
		}
		if strings.EqualFold(g.PlatformGameId, entry.ProductID) {
			return true
		}
		if m := launchProductRe.FindStringSubmatch(g.LaunchSpec.Value); len(m) == 2 && strings.EqualFold(m[1], entry.ProductID) {
			return true
		}
		if strings.ToLower(domain.NormalizeTitle(g.Title)) == entryNorm {
			return true
		}
	}
	return false
}

func discoverMetadataProducts() []CatalogEntry {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	metaDir := filepath.Join(pd, "Riot Games", "Metadata")
	entries, err := os.ReadDir(metaDir)
	if err != nil {
		return nil
	}
	var out []CatalogEntry
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m := metadataFolderRe.FindStringSubmatch(e.Name())
		if len(m) != 3 {
			continue
		}
		prod := strings.ToLower(m[1])
		patch := strings.ToLower(m[2])
		if patch != "live" {
			continue
		}
		if prod == "teamfighttactics" {
			prod = "tft"
		}
		out = append(out, CatalogEntry{
			ProductID: prod,
			Title:     formatSlugTitle(prod),
			Patchline: patch,
		})
	}
	return out
}

func formatSlugTitle(slug string) string {
	parts := strings.Split(slug, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func buildClientCandidates() []string {
	var out []string
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	installsPath := filepath.Join(pd, "Riot Games", "RiotClientInstalls.json")
	if raw, err := os.ReadFile(installsPath); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil {
			for _, k := range []string{"rc_live", "rc_default", "rc_beta"} {
				if s, ok := doc[k].(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, filepath.Clean(s))
				}
			}
			if assoc, ok := doc["associated_client"].(map[string]any); ok {
				for _, v := range assoc {
					if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
						out = append(out, filepath.Clean(s))
					}
				}
			}
		}
	}
	out = append(out,
		`C:\Riot Games\Riot Client\RiotClientServices.exe`,
		`C:\Program Files\Riot Games\Riot Client\RiotClientServices.exe`,
		`C:\Program Files (x86)\Riot Games\Riot Client\RiotClientServices.exe`,
	)
	return out
}
