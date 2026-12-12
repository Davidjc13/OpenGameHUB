package xbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/bridge"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type ManifestInfo struct {
	IdentityName  string
	DisplayName   string
	Categories    []string
	ApplicationID string
	Executable    string
	CoverPath     string
}

type appxPackageXML struct {
	Identity struct {
		Name string `xml:"Name,attr"`
	} `xml:"Identity"`
	Properties struct {
		DisplayName string   `xml:"DisplayName"`
		Logo        string   `xml:"Logo"`
		Categories  []string `xml:"Category"`
	} `xml:"Properties"`
	Applications struct {
		Apps []struct {
			ID             string `xml:"Id,attr"`
			Executable     string `xml:"Executable,attr"`
			VisualElements struct {
				Square150x150Logo string `xml:"Square150x150Logo,attr"`
				Square44x44Logo   string `xml:"Square44x44Logo,attr"`
				Logo              string `xml:"Logo,attr"`
			} `xml:"VisualElements"`
		} `xml:"Application"`
	} `xml:"Applications"`
}

func ResolveManifestPath(installPath string) string {
	if strings.TrimSpace(installPath) == "" {
		return ""
	}
	direct := filepath.Join(installPath, "AppxManifest.xml")
	if st, err := os.Stat(direct); err == nil && !st.IsDir() {
		return direct
	}
	content := filepath.Join(installPath, "Content", "AppxManifest.xml")
	if st, err := os.Stat(content); err == nil && !st.IsDir() {
		return content
	}
	return ""
}

func ReadManifest(manifestPath string) (ManifestInfo, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return ManifestInfo{}, err
	}
	var pkg appxPackageXML
	if err := xml.Unmarshal(raw, &pkg); err != nil {
		return ManifestInfo{}, err
	}

	manifestDir := filepath.Dir(manifestPath)
	info := ManifestInfo{
		IdentityName: strings.TrimSpace(pkg.Identity.Name),
		DisplayName:  strings.TrimSpace(pkg.Properties.DisplayName),
	}
	for _, c := range pkg.Properties.Categories {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			info.Categories = append(info.Categories, trimmed)
		}
	}

	var logoCandidates []string
	for _, app := range pkg.Applications.Apps {
		if strings.TrimSpace(app.Executable) != "" {
			info.ApplicationID = strings.TrimSpace(app.ID)
			info.Executable = strings.TrimSpace(app.Executable)
			logoCandidates = append(logoCandidates,
				app.VisualElements.Square150x150Logo,
				pkg.Properties.Logo,
				app.VisualElements.Square44x44Logo,
				app.VisualElements.Logo,
			)
			break
		}
	}
	if len(logoCandidates) == 0 {
		logoCandidates = append(logoCandidates, pkg.Properties.Logo)
	}

	info.CoverPath = resolveFirstImage(manifestDir, logoCandidates)
	return info, nil
}

func IsGameManifest(info ManifestInfo) bool {
	for _, c := range info.Categories {
		if strings.EqualFold(c, "games") || strings.EqualFold(c, "game") {
			return true
		}
	}
	return strings.TrimSpace(info.Executable) != ""
}

// ConvertBridgeEntries enriches raw GameFinder.Xbox paths using Go's native XboxManifestReader.
func ConvertBridgeEntries(entries []bridge.XboxGameDTO) []domain.UnifiedGame {
	seen := make(map[string]struct{})
	var games []domain.UnifiedGame

	for _, entry := range entries {
		manifestPath := ResolveManifestPath(entry.Path)
		if manifestPath == "" {
			continue
		}
		meta, err := ReadManifest(manifestPath)
		if err != nil || !IsGameManifest(meta) {
			continue
		}

		normPath := domain.NormalizeInstallPath(entry.Path)
		if normPath == "" {
			normPath = strings.ToLower(entry.Path)
		}
		if _, dup := seen[normPath]; dup {
			continue
		}
		seen[normPath] = struct{}{}

		title := meta.DisplayName
		if title == "" {
			title = strings.TrimSpace(entry.DisplayName)
		}
		if title == "" {
			continue
		}

		sum := sha256.Sum256([]byte(normPath))
		id := "gamepass:path:" + hex.EncodeToString(sum[:])[:16]

		spec := domain.ExecutableLaunch(entry.Path)
		if exe := resolveXboxExecutable(entry.Path, meta.Executable); exe != "" {
			spec = domain.ExecutableLaunch(exe, entry.Path)
		}

		games = append(games, domain.UnifiedGame{
			Id:              id,
			Platform:        domain.PlatformGamePass,
			PlatformGameId:  entry.Id,
			Title:           title,
			IsInstalled:     true,
			InstallPath:     entry.Path,
			CatalogCoverUrl: meta.CoverPath,
			LaunchSpec:      spec,
		})
	}
	return games
}

func resolveXboxExecutable(installPath, manifestExe string) string {
	if strings.TrimSpace(manifestExe) != "" {
		for _, cand := range []string{
			filepath.Join(installPath, manifestExe),
			filepath.Join(installPath, "Content", manifestExe),
		} {
			if st, err := os.Stat(cand); err == nil && !st.IsDir() && !domain.IsUtilityExecutable(cand) {
				return cand
			}
		}
	}
	return domain.FindBestGameExecutable(installPath)
}

func resolveFirstImage(manifestDir string, relPaths []string) string {
	for _, rel := range relPaths {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		cand := filepath.Join(manifestDir, filepath.FromSlash(rel))
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}
