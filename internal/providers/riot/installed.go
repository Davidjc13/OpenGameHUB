package riot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// ScanInstalled detects installed Riot Games titles from %ProgramData%\Riot Games\Metadata\*\*.product_settings.yaml.
func ScanInstalled() []domain.UnifiedGame {
	pd := os.Getenv("PROGRAMDATA")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	metaDir := filepath.Join(pd, "Riot Games", "Metadata")
	clientExe := FindClientServicesExecutable()
	return ScanInstalledFromDir(metaDir, clientExe)
}

// ScanInstalledFromDir scans a Riot Metadata directory for installed live games.
func ScanInstalledFromDir(metaDir, clientExe string) []domain.UnifiedGame {
	entries, err := os.ReadDir(metaDir)
	if err != nil {
		return nil
	}

	knownTitleByID := make(map[string]string, len(knownProducts))
	for _, p := range knownProducts {
		knownTitleByID[strings.ToLower(p.ProductID)] = p.Title
	}

	seenPaths := make(map[string]struct{})
	var games []domain.UnifiedGame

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
		if prod == "riot_client" || prod == "riotclient" || patch != "live" {
			continue
		}

		settingsPath := filepath.Join(metaDir, e.Name(), e.Name()+".product_settings.yaml")
		raw, err := os.ReadFile(settingsPath)
		if err != nil {
			continue
		}
		var doc struct {
			ProductInstallFullPath string `yaml:"product_install_full_path"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			continue
		}

		installDir := filepath.Clean(strings.TrimSpace(doc.ProductInstallFullPath))
		norm := domain.NormalizeInstallPath(installDir)
		if norm == "" {
			continue
		}
		if _, dup := seenPaths[norm]; dup {
			continue
		}
		seenPaths[norm] = struct{}{}

		canonProd := prod
		if canonProd == "teamfighttactics" {
			canonProd = "tft"
		}
		title := knownTitleByID[canonProd]
		if title == "" {
			title = formatSlugTitle(canonProd)
		}

		var spec domain.LaunchSpec
		if clientExe != "" {
			args := fmt.Sprintf("--launch-product=%s --launch-patchline=%s", prod, patch)
			spec = domain.LauncherArgsLaunch(clientExe, args)
		} else if exe := domain.FindBestGameExecutable(installDir); exe != "" {
			spec = domain.ExecutableLaunch(exe, installDir)
		} else {
			continue
		}

		coverURL := ""
		if urls := GetCoverURLs(canonProd, title, spec.Value); len(urls) > 0 {
			coverURL = urls[0]
		}

		sum := sha256.Sum256([]byte(norm))
		g := domain.UnifiedGame{
			Id:              "riot:path:" + hex.EncodeToString(sum[:])[:16],
			Platform:        domain.PlatformRiot,
			PlatformGameId:  canonProd,
			Title:           title,
			IsInstalled:     true,
			InstallPath:     installDir,
			CatalogCoverUrl: coverURL,
			LaunchSpec:      spec,
		}
		if !domain.IsExcluded(g) {
			games = append(games, g)
		}
	}
	return games
}
