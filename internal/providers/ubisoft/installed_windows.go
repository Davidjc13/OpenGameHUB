//go:build windows

package ubisoft

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// ScanInstalled detects installed Ubisoft Connect games via Windows Registry
// (HKLM\SOFTWARE\Ubisoft\Launcher\Installs\*), enriching titles & covers from local cache / Uninstall registry.
func ScanInstalled() []domain.UnifiedGame {
	titleByID := make(map[string]string)
	thumbByID := make(map[string]string)
	if entries, err := ReadLibraryEntries(); err == nil {
		for _, e := range entries {
			idStr := strconv.FormatUint(uint64(e.UplayID), 10)
			if e.Title != "" {
				titleByID[idStr] = e.Title
			}
			if e.ThumbImageURL != "" {
				thumbByID[idStr] = e.ThumbImageURL
			}
		}
	}

	seenPaths := make(map[string]struct{})
	var games []domain.UnifiedGame

	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Ubisoft\Launcher\Installs`, registry.ENUMERATE_SUB_KEYS|view)
		if err != nil {
			continue
		}
		ids, _ := root.ReadSubKeyNames(-1)
		_ = root.Close()

		for _, idStr := range ids {
			sk, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Ubisoft\Launcher\Installs\`+idStr, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			installDir, _, _ := sk.GetStringValue("InstallDir")
			_ = sk.Close()

			installDir = strings.TrimRight(strings.TrimSpace(installDir), `\/`)
			norm := domain.NormalizeInstallPath(installDir)
			if norm == "" {
				continue
			}
			if _, dup := seenPaths[norm]; dup {
				continue
			}
			seenPaths[norm] = struct{}{}

			title := titleByID[idStr]
			if title == "" {
				title = readUninstallDisplayName(idStr)
			}
			if title == "" {
				title = filepath.Base(installDir)
			}

			if g, ok := BuildInstalledGame(idStr, installDir, title, thumbByID[idStr]); ok {
				games = append(games, g)
			}
		}
	}
	return games
}

func BuildInstalledGame(uplayID, installDir, title, thumbURL string) (domain.UnifiedGame, bool) {
	norm := domain.NormalizeInstallPath(installDir)
	if norm == "" {
		return domain.UnifiedGame{}, false
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = filepath.Base(installDir)
	}
	sum := sha256.Sum256([]byte(norm))
	spec := domain.ProtocolLaunch("uplay://launch/" + uplayID + "/0")
	if strings.TrimSpace(uplayID) == "" {
		if exe := domain.FindBestGameExecutable(installDir); exe != "" {
			spec = domain.ExecutableLaunch(exe, installDir)
		}
	}
	g := domain.UnifiedGame{
		Id:              "ubisoft:path:" + hex.EncodeToString(sum[:])[:16],
		Platform:        domain.PlatformUbisoft,
		PlatformGameId:  strings.TrimSpace(uplayID),
		Title:           title,
		IsInstalled:     true,
		InstallPath:     installDir,
		CatalogCoverUrl: thumbURL,
		LaunchSpec:      spec,
	}
	if domain.IsExcluded(g) {
		return domain.UnifiedGame{}, false
	}
	return g, true
}

func readUninstallDisplayName(uplayID string) string {
	keyPath := `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Uplay Install ` + uplayID
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE|view)
		if err != nil {
			continue
		}
		name, _, err := k.GetStringValue("DisplayName")
		_ = k.Close()
		if err == nil && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return ""
}
