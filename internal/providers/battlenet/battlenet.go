package battlenet

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/protowire"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

//go:embed games.json
var embeddedGamesJSON []byte

type CatalogGame struct {
	InternalID    string   `json:"InternalId"`
	ProductID     string   `json:"ProductId"`
	Name          string   `json:"Name"`
	ApiTitleID    string   `json:"ApiTitleId"`
	AlwaysVisible bool     `json:"AlwaysVisible"`
	Aliases       []string `json:"Aliases"`
	CoverURL      string   `json:"CoverUrl"`
	IgdbCoverID   string   `json:"IgdbCoverId"`
}

type CatalogEntry struct {
	InternalID  string
	ProductID   string
	Title       string
	Playable    bool
	Installed   bool
	InstallPath string
}

type ProductInstall struct {
	UID         string
	ProductCode string
	InstallPath string
	Installed   bool
	Playable    bool
}

var (
	catalogOnce sync.Once
	catalogList []CatalogGame
	excludedUID = map[string]bool{"agent": true, "bna": true, "battle.net": true}
	testSuffix  = regexp.MustCompile(`(?i)(test|beta)$`)
	uidArgRe    = regexp.MustCompile(`(?i)--uid=([a-z0-9_]+)`)
)

func loadCatalog() []CatalogGame {
	catalogOnce.Do(func() {
		var wrapper struct {
			Games []CatalogGame `json:"Games"`
		}
		if json.Unmarshal(embeddedGamesJSON, &wrapper) == nil {
			catalogList = wrapper.Games
		}
	})
	return catalogList
}

func FindLauncherExecutable() string {
	for _, c := range []string{
		`C:\Program Files (x86)\Battle.net\Battle.net.exe`,
		`C:\Program Files\Battle.net\Battle.net.exe`,
		`C:\Program Files (x86)\Battle.net\Battle.net Launcher.exe`,
	} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func DefaultProductDBPath() string {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "Battle.net", "Agent", "product.db")
}

func ScanInstalledFromRegistry() []domain.UnifiedGame {
	launcherExe := FindLauncherExecutable()
	var games []domain.UnifiedGame
	seen := make(map[string]struct{})

	for _, access := range []uint32{registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY, registry.ENUMERATE_SUB_KEYS | registry.WOW64_64KEY} {
		root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, access)
		if err != nil {
			continue
		}
		names, _ := root.ReadSubKeyNames(-1)
		_ = root.Close()
		for _, sub := range names {
			k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+sub, registry.QUERY_VALUE|(access&(registry.WOW64_32KEY|registry.WOW64_64KEY)))
			if err != nil {
				continue
			}
			uninst, _, _ := k.GetStringValue("UninstallString")
			displayName, _, _ := k.GetStringValue("DisplayName")
			installLoc, _, _ := k.GetStringValue("InstallLocation")
			_ = k.Close()

			if !strings.Contains(strings.ToLower(uninst), "battle.net") && !strings.Contains(strings.ToLower(uninst), "blizzard") {
				continue
			}
			m := uidArgRe.FindStringSubmatch(uninst)
			if len(m) != 2 {
				continue
			}
			uid := strings.ToLower(m[1])
			if excludedUID[uid] || testSuffix.MatchString(uid) {
				continue
			}
			if strings.TrimSpace(installLoc) == "" {
				continue
			}
			if st, err := os.Stat(installLoc); err != nil || !st.IsDir() {
				continue
			}
			if _, dup := seen[uid]; dup {
				continue
			}
			seen[uid] = struct{}{}

			cg := resolveCatalogGame(uid, "")
			productID := uid
			title := strings.TrimSpace(displayName)
			if cg != nil {
				productID = cg.ProductID
				if title == "" {
					title = cg.Name
				}
			}
			if title == "" {
				title = productID
			}

			spec := domain.ExecutableLaunch(domain.FindBestGameExecutable(installLoc))
			if launcherExe != "" {
				spec = domain.LauncherArgsLaunch(launcherExe, fmt.Sprintf(`--exec="launch %s"`, productID))
			}

			coverURL := ""
			if urls := GetCoverURLs(productID, title); len(urls) > 0 {
				coverURL = urls[0]
			}
			games = append(games, domain.UnifiedGame{
				Id:              "battlenet:registry:" + uid,
				Platform:        domain.PlatformBattleNet,
				PlatformGameId:  productID,
				Title:           title,
				IsInstalled:     true,
				InstallPath:     installLoc,
				CatalogCoverUrl: coverURL,
				LaunchSpec:      spec,
			})
		}
	}
	return games
}

func ScanCloudGames(installed []domain.UnifiedGame) []domain.UnifiedGame {
	launcherExe := FindLauncherExecutable()
	if launcherExe == "" {
		return nil
	}

	entries := ReadMergedCloudEntries(DefaultProductDBPath())
	installedIDs := make(map[string]struct{})
	installedTitles := make(map[string]struct{})
	for _, g := range installed {
		if g.Platform == domain.PlatformBattleNet && g.PlatformGameId != "" {
			installedIDs[strings.ToLower(g.PlatformGameId)] = struct{}{}
		}
		installedTitles[strings.ToLower(domain.NormalizeTitle(g.Title))] = struct{}{}
	}

	var out []domain.UnifiedGame
	for _, e := range entries {
		if e.Installed {
			continue
		}
		if _, ok := installedIDs[strings.ToLower(e.ProductID)]; ok {
			continue
		}
		if _, ok := installedTitles[strings.ToLower(domain.NormalizeTitle(e.Title))]; ok {
			continue
		}
		coverURL := ""
		if urls := GetCoverURLs(e.ProductID, e.Title); len(urls) > 0 {
			coverURL = urls[0]
		}
		g := domain.UnifiedGame{
			Id:              "battlenet:catalog:" + strings.ToLower(e.ProductID),
			Platform:        domain.PlatformBattleNet,
			PlatformGameId:  e.ProductID,
			Title:           e.Title,
			IsInstalled:     false,
			CatalogCoverUrl: coverURL,
			LaunchSpec:      domain.LauncherArgsLaunch(launcherExe, fmt.Sprintf(`--exec="install %s"`, e.ProductID)),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	return out
}

func ReadMergedCloudEntries(productDBPath string) []CatalogEntry {
	merged := make(map[string]CatalogEntry)

	if raw, err := os.ReadFile(productDBPath); err == nil {
		for _, e := range ParseProductDBBytes(raw) {
			merged[strings.ToLower(e.ProductID)] = e
		}
	}

	// Merge optional cached account library (written by Battle.net account sign-in)
	for _, acc := range readAccountLibraryCache() {
		key := strings.ToLower(acc.ProductID)
		if _, exists := merged[key]; !exists {
			merged[key] = acc
		}
	}

	out := make([]CatalogEntry, 0, len(merged))
	for _, v := range merged {
		if v.Playable || v.Installed {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

func ParseProductDBBytes(b []byte) []CatalogEntry {
	installs := decodeProductDatabase(b)
	byProd := make(map[string]CatalogEntry)

	for _, inst := range installs {
		uid := strings.TrimSpace(inst.UID)
		if uid == "" || excludedUID[strings.ToLower(uid)] || isExcludedTestUID(uid) {
			continue
		}
		cg := resolveCatalogGame(uid, inst.ProductCode)
		pathInstalled := false
		if strings.TrimSpace(inst.InstallPath) != "" {
			if st, err := os.Stat(inst.InstallPath); err == nil && st.IsDir() {
				pathInstalled = true
			}
		}
		installed := inst.Installed || pathInstalled
		playable := inst.Playable || installed

		productID := inst.ProductCode
		title := inst.ProductCode
		internalID := uid
		if cg != nil {
			productID = cg.ProductID
			title = cg.Name
			internalID = cg.InternalID
		}
		if productID == "" {
			productID = uid
		}
		if title == "" {
			title = productID
		}

		key := strings.ToLower(productID)
		if existing, ok := byProd[key]; ok {
			if !existing.Installed && installed {
				existing.Installed = true
				existing.InstallPath = inst.InstallPath
				byProd[key] = existing
			}
			continue
		}
		byProd[key] = CatalogEntry{
			InternalID:  internalID,
			ProductID:   productID,
			Title:       title,
			Playable:    playable,
			Installed:   installed,
			InstallPath: inst.InstallPath,
		}
	}

	out := make([]CatalogEntry, 0, len(byProd))
	for _, v := range byProd {
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

func GetCoverURLs(platformGameID, title string) []string {
	cg := resolveCoverGame(platformGameID, title)
	if cg == nil {
		return nil
	}
	var urls []string
	if strings.TrimSpace(cg.CoverURL) != "" {
		urls = append(urls, strings.TrimSpace(cg.CoverURL))
	}
	if strings.TrimSpace(cg.IgdbCoverID) != "" {
		urls = append(urls, "https://images.igdb.com/igdb/image/upload/t_cover_big/"+strings.TrimSpace(cg.IgdbCoverID)+".jpg")
	}
	return urls
}

func EnrichCatalogCoverURLs(games []domain.UnifiedGame) {
	for i := range games {
		if games[i].Platform != domain.PlatformBattleNet || games[i].CatalogCoverUrl != "" {
			continue
		}
		if urls := GetCoverURLs(games[i].PlatformGameId, games[i].Title); len(urls) > 0 {
			games[i].CatalogCoverUrl = urls[0]
		}
	}
}

func resolveCoverGame(platformGameID, title string) *CatalogGame {
	if byTitle := findByTitle(title); byTitle != nil && (byTitle.CoverURL != "" || byTitle.IgdbCoverID != "") {
		return byTitle
	}
	if byID := resolveCatalogGame(platformGameID, platformGameID); byID != nil && (byID.CoverURL != "" || byID.IgdbCoverID != "") {
		return byID
	}
	return nil
}

func resolveCatalogGame(uid, productCode string) *CatalogGame {
	games := loadCatalog()
	for i := range games {
		if strings.EqualFold(games[i].InternalID, uid) || strings.EqualFold(games[i].ProductID, uid) {
			return &games[i]
		}
	}
	if productCode != "" {
		for i := range games {
			if strings.EqualFold(games[i].ProductID, productCode) || strings.EqualFold(games[i].InternalID, productCode) {
				return &games[i]
			}
		}
	}
	return nil
}

func findByTitle(title string) *CatalogGame {
	norm := strings.ToLower(domain.NormalizeTitle(title))
	if norm == "" {
		return nil
	}
	games := loadCatalog()
	for i := range games {
		if strings.ToLower(domain.NormalizeTitle(games[i].Name)) == norm {
			return &games[i]
		}
		for _, a := range games[i].Aliases {
			if strings.ToLower(domain.NormalizeTitle(a)) == norm {
				return &games[i]
			}
		}
	}
	return nil
}

func isExcludedTestUID(uid string) bool {
	if strings.EqualFold(uid, "hs_beta") {
		return false
	}
	return testSuffix.MatchString(uid)
}

func readAccountLibraryCache() []CatalogEntry {
	cachePath := filepath.Join(storage.AppDataDir(), "battlenet", "library-cache.json")
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		return nil
	}
	var cache struct {
		OwnedGames []struct {
			TitleID       string `json:"titleId"`
			LocalizedName string `json:"localizedName"`
		} `json:"ownedGames"`
	}
	if json.Unmarshal(raw, &cache) != nil {
		return nil
	}
	games := loadCatalog()
	byAPI := make(map[string]*CatalogGame, len(games))
	for i := range games {
		if games[i].ApiTitleID != "" {
			if _, ok := byAPI[games[i].ApiTitleID]; !ok {
				byAPI[games[i].ApiTitleID] = &games[i]
			}
		}
	}
	var out []CatalogEntry
	for _, og := range cache.OwnedGames {
		cg := byAPI[og.TitleID]
		if cg == nil {
			cg = findByTitle(og.LocalizedName)
		}
		productID := og.TitleID
		title := og.LocalizedName
		if cg != nil {
			productID = cg.ProductID
			if title == "" {
				title = cg.Name
			}
		}
		if productID == "" {
			continue
		}
		if title == "" {
			title = productID
		}
		out = append(out, CatalogEntry{
			ProductID: productID,
			Title:     title,
			Playable:  true,
		})
	}
	return out
}

func decodeProductDatabase(b []byte) []ProductInstall {
	var out []ProductInstall
	for len(b) > 0 {
		field, wt, n, err := protowire.ConsumeTag(b)
		if err != nil {
			break
		}
		b = b[n:]
		if field == 1 && wt == protowire.WireBytes {
			msg, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				break
			}
			b = b[m:]
			out = append(out, decodeProductInstall(msg))
			continue
		}
		skip, err := protowire.SkipField(b, wt)
		if err != nil {
			break
		}
		b = b[skip:]
	}
	return out
}

func decodeProductInstall(b []byte) ProductInstall {
	var inst ProductInstall
	for len(b) > 0 {
		field, wt, n, err := protowire.ConsumeTag(b)
		if err != nil {
			break
		}
		b = b[n:]
		switch {
		case field == 1 && wt == protowire.WireBytes:
			v, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				return inst
			}
			inst.UID = string(v)
			b = b[m:]
		case field == 2 && wt == protowire.WireBytes:
			v, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				return inst
			}
			inst.ProductCode = string(v)
			b = b[m:]
		case field == 3 && wt == protowire.WireBytes:
			msg, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				return inst
			}
			inst.InstallPath = decodeUserSettingsInstallPath(msg)
			b = b[m:]
		case field == 4 && wt == protowire.WireBytes:
			msg, m, err := protowire.ConsumeBytes(b)
			if err != nil {
				return inst
			}
			inst.Installed, inst.Playable = decodeCachedProductState(msg)
			b = b[m:]
		default:
			skip, err := protowire.SkipField(b, wt)
			if err != nil {
				return inst
			}
			b = b[skip:]
		}
	}
	return inst
}

func decodeUserSettingsInstallPath(b []byte) string {
	for len(b) > 0 {
		field, wt, n, err := protowire.ConsumeTag(b)
		if err != nil {
			break
		}
		b = b[n:]
		if field == 1 && wt == protowire.WireBytes {
			v, _, err := protowire.ConsumeBytes(b)
			if err == nil {
				return string(v)
			}
			break
		}
		skip, err := protowire.SkipField(b, wt)
		if err != nil {
			break
		}
		b = b[skip:]
	}
	return ""
}

func decodeCachedProductState(b []byte) (installed, playable bool) {
	for len(b) > 0 {
		field, wt, n, err := protowire.ConsumeTag(b)
		if err != nil {
			break
		}
		b = b[n:]
		if field == 1 && wt == protowire.WireBytes {
			msg, _, err := protowire.ConsumeBytes(b)
			if err == nil {
				return decodeBaseProductState(msg)
			}
			break
		}
		skip, err := protowire.SkipField(b, wt)
		if err != nil {
			break
		}
		b = b[skip:]
	}
	return false, false
}

func decodeBaseProductState(b []byte) (installed, playable bool) {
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
				return installed, playable
			}
			installed = v != 0
			b = b[m:]
		case field == 2 && wt == protowire.WireVarint:
			v, m, err := protowire.ConsumeVarint(b)
			if err != nil {
				return installed, playable
			}
			playable = v != 0
			b = b[m:]
		default:
			skip, err := protowire.SkipField(b, wt)
			if err != nil {
				return installed, playable
			}
			b = b[skip:]
		}
	}
	return installed, playable
}
