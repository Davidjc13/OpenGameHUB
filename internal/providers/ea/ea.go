package ea

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/bridge"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type CatalogEntry struct {
	SoftwareID string
	BaseSlug   string
	Title      string
}

var (
	gameSlugRe       = regexp.MustCompile(`(?i)^[a-z0-9]+(-[a-z0-9]+)*$`)
	eaLogLineRe      = regexp.MustCompile(`\[(\d{4}-\d{2}-\d{2}T[^\]]+)\].*?IS update: set installInfo for softwareId=\[([^\]]+)\] baseSlug=\[([^\]]*)\] installedStatus=\[([^\]]+)\]`)
	dlcSlugFragments = []string{
		"-dlc", "-addon", "-pack", "-bundle", "-soundtrack", "-ost", "-bonus",
		"-pre-order", "-preorder", "-upgrade", "-expansion", "-season-pass",
		"-starter", "-kit", "-stuff-pack", "-game-pack", "-currency", "-points",
		"-coins", "-credits", "-trial", "-demo", "-beta", "-pts", "-test",
	}
)

func FindEaDesktopExecutable() string {
	for _, c := range []string{
		`C:\Program Files\Electronic Arts\EA Desktop\EA Desktop\EADesktop.exe`,
		`C:\Program Files\Electronic Arts\EA Desktop\EADesktop.exe`,
		`C:\Program Files (x86)\Origin\Origin.exe`,
	} {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Origin`, registry.QUERY_VALUE)
	if err == nil {
		p, _, err := k.GetStringValue("ClientPath")
		_ = k.Close()
		if err == nil && strings.TrimSpace(p) != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func GetInstallInfoPath() string {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	p := filepath.Join(pd, "EA Desktop", "530c11479fe252fc5aabc24935b9776d4900eb3ba58fdc271e0d6229413ad40e", "IS")
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p
	}
	return ""
}

func BuildOpenLibraryURL(slug string) string {
	return "link2ea://openlibrary?slug=" + url.QueryEscape(strings.TrimSpace(slug)) + "&platform=EA"
}

func IsValidGameSlug(slug string) bool {
	slug = strings.TrimSpace(slug)
	return len(slug) >= 2 && gameSlugRe.MatchString(slug)
}

func IsLikelyDlcOrAddon(slug string) bool {
	lower := strings.ToLower(strings.TrimSpace(slug))
	for _, frag := range dlcSlugFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func SlugToTitle(slug string) string {
	parts := strings.Split(strings.TrimSpace(slug), "-")
	for i, p := range parts {
		if len(p) == 0 {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, " ")
}

// ScanInstalled detects installed EA titles via Windows Registry and __Installer/installerdata.xml.
func ScanInstalled() []domain.UnifiedGame {
	seenPaths := make(map[string]struct{})
	var games []domain.UnifiedGame

	regRoots := []string{
		`SOFTWARE\EA Games`,
		`SOFTWARE\Origin Games`,
		`SOFTWARE\Electronic Arts`,
	}

	for _, rootPath := range regRoots {
		for _, access := range []uint32{registry.ENUMERATE_SUB_KEYS | registry.WOW64_64KEY, registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY} {
			root, err := registry.OpenKey(registry.LOCAL_MACHINE, rootPath, access)
			if err != nil {
				continue
			}
			names, _ := root.ReadSubKeyNames(-1)
			_ = root.Close()
			for _, sub := range names {
				k, err := registry.OpenKey(registry.LOCAL_MACHINE, rootPath+`\`+sub, registry.QUERY_VALUE|(access&(registry.WOW64_64KEY|registry.WOW64_32KEY)))
				if err != nil {
					continue
				}
				installDir, _, _ := k.GetStringValue("Install Dir")
				if installDir == "" {
					installDir, _, _ = k.GetStringValue("InstallDir")
				}
				displayName, _, _ := k.GetStringValue("DisplayName")
				_ = k.Close()

				norm := domain.NormalizeInstallPath(installDir)
				if norm == "" {
					continue
				}
				if _, dup := seenPaths[norm]; dup {
					continue
				}
				seenPaths[norm] = struct{}{}

				xmlTitle, contentID := ReadInstallerDataXML(installDir)
				title := xmlTitle
				if title == "" {
					title = strings.TrimSpace(displayName)
				}
				if title == "" {
					title = sub
				}

				sum := sha256.Sum256([]byte(norm))
				spec := domain.ExecutableLaunch(domain.FindBestGameExecutable(installDir))
				if contentID != "" {
					spec = domain.ProtocolLaunch("origin2://game/launch?offerIds=" + url.QueryEscape(contentID))
				}

				g := domain.UnifiedGame{
					Id:             "ea:path:" + hex.EncodeToString(sum[:])[:16],
					Platform:       domain.PlatformEa,
					PlatformGameId: contentID,
					Title:          title,
					IsInstalled:    true,
					InstallPath:    installDir,
					LaunchSpec:     spec,
				}
				if !domain.IsExcluded(g) {
					games = append(games, g)
				}
			}
		}
	}
	return games
}

type installerDataXML struct {
	GameTitles []struct {
		Locale string `xml:"locale,attr"`
		Value  string `xml:",chardata"`
	} `xml:"gameTitles>gameTitle"`
	ContentIDs []string `xml:"contentIDs>contentID"`
}

func ReadInstallerDataXML(installDir string) (title, contentID string) {
	xmlPath := filepath.Join(installDir, "__Installer", "installerdata.xml")
	raw, err := os.ReadFile(xmlPath)
	if err != nil {
		return "", ""
	}
	return ParseInstallerDataXML(raw)
}

func ParseInstallerDataXML(raw []byte) (title, contentID string) {
	var doc installerDataXML
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return "", ""
	}
	for _, t := range doc.GameTitles {
		if strings.EqualFold(t.Locale, "en_US") && strings.TrimSpace(t.Value) != "" {
			title = strings.TrimSpace(t.Value)
			break
		}
	}
	if title == "" && len(doc.GameTitles) > 0 {
		title = strings.TrimSpace(doc.GameTitles[0].Value)
	}
	if len(doc.ContentIDs) > 0 {
		contentID = strings.TrimSpace(doc.ContentIDs[0])
	}
	return title, contentID
}

// ScanCloudGames decrypts EA's InstallInfo natively in pure Go (hardware fingerprint + SHA3-256 + AES-256-CBC),
// falling back to the legacy bridge (if supplied) and EA Desktop logs if decryption fails.
func ScanCloudGames(ctx context.Context, bridgeClient *bridge.Client, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if FindEaDesktopExecutable() == "" {
		return nil, nil
	}

	var entries []CatalogEntry
	if isPath := GetInstallInfoPath(); isPath != "" {
		if plaintext, err := DecryptInstallInfoFileNative(isPath); err == nil {
			entries = ParseInstallInfoJSON(plaintext)
		} else if bridgeClient != nil && bridgeClient.IsAvailable() {
			if plaintext, err := bridgeClient.DecryptEaInstallInfo(ctx, isPath); err == nil {
				entries = ParseInstallInfoJSON(plaintext)
			}
		}
	}
	if len(entries) == 0 {
		entries = ReadCatalogFromLogs()
	}

	installedIDs := make(map[string]struct{})
	installedTitles := make(map[string]struct{})
	for _, g := range installed {
		if g.Platform == domain.PlatformEa && g.PlatformGameId != "" {
			installedIDs[strings.ToLower(g.PlatformGameId)] = struct{}{}
		}
		installedTitles[strings.ToLower(domain.NormalizeTitle(g.Title))] = struct{}{}
	}

	var out []domain.UnifiedGame
	for _, e := range entries {
		if _, ok := installedIDs[strings.ToLower(e.SoftwareID)]; ok {
			continue
		}
		if _, ok := installedTitles[strings.ToLower(domain.NormalizeTitle(e.Title))]; ok {
			continue
		}
		g := domain.UnifiedGame{
			Id:             "ea:catalog:" + e.SoftwareID + "@" + e.BaseSlug,
			Platform:       domain.PlatformEa,
			PlatformGameId: e.SoftwareID,
			Title:          e.Title,
			IsInstalled:    false,
			LaunchSpec:     domain.ProtocolLaunch(BuildOpenLibraryURL(e.BaseSlug)),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	return out, nil
}

func ParseInstallInfoJSON(plaintext string) []CatalogEntry {
	var doc struct {
		InstallInfos []struct {
			SoftwareID      string `json:"softwareId"`
			BaseSlug        string `json:"baseSlug"`
			InstalledStatus string `json:"installedStatus"`
		} `json:"installInfos"`
	}
	if err := json.Unmarshal([]byte(plaintext), &doc); err != nil {
		return nil
	}
	bySlug := make(map[string]CatalogEntry)
	for _, info := range doc.InstallInfos {
		if !strings.EqualFold(info.InstalledStatus, "NotInstalled") {
			continue
		}
		if strings.TrimSpace(info.SoftwareID) == "" || !IsValidGameSlug(info.BaseSlug) || IsLikelyDlcOrAddon(info.BaseSlug) {
			continue
		}
		slugKey := strings.ToLower(strings.TrimSpace(info.BaseSlug))
		bySlug[slugKey] = CatalogEntry{
			SoftwareID: strings.TrimSpace(info.SoftwareID),
			BaseSlug:   strings.TrimSpace(info.BaseSlug),
			Title:      SlugToTitle(info.BaseSlug),
		}
	}
	out := make([]CatalogEntry, 0, len(bySlug))
	for _, v := range bySlug {
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}

func ReadCatalogFromLogs() []CatalogEntry {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return nil
	}
	roots := []string{
		filepath.Join(local, "Electronic Arts", "EA Desktop", "Logs"),
		filepath.Join(local, "EADesktop", "Logs"),
	}
	names := []string{"EADesktop.log", "EADesktop.bak", "EADesktopVerbose.log", "EADesktopVerbose.bak"}

	var combined strings.Builder
	for _, r := range roots {
		for _, n := range names {
			if raw, err := os.ReadFile(filepath.Join(r, n)); err == nil {
				combined.Write(raw)
				combined.WriteByte('\n')
			}
		}
	}
	return ParseLogContent(combined.String())
}

func ParseLogContent(content string) []CatalogEntry {
	type snapshot struct {
		softwareID string
		slug       string
		status     string
		ts         time.Time
	}
	latest := make(map[string]snapshot)

	for _, m := range eaLogLineRe.FindAllStringSubmatch(content, -1) {
		tsStr, id, slug, status := strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), strings.TrimSpace(m[3]), strings.TrimSpace(m[4])
		if id == "" || !IsValidGameSlug(slug) {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, tsStr)
		if err != nil {
			ts, err = time.Parse("2006-01-02T15:04:05.999Z", tsStr)
			if err != nil {
				continue
			}
		}
		key := strings.ToLower(slug)
		if prev, ok := latest[key]; ok && prev.ts.After(ts) {
			continue
		}
		latest[key] = snapshot{softwareID: id, slug: slug, status: status, ts: ts}
	}

	var out []CatalogEntry
	for _, s := range latest {
		if !strings.EqualFold(s.status, "NotInstalled") || IsLikelyDlcOrAddon(s.slug) {
			continue
		}
		out = append(out, CatalogEntry{
			SoftwareID: s.softwareID,
			BaseSlug:   s.slug,
			Title:      SlugToTitle(s.slug),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out
}
