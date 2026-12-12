//go:build windows

package rockstar

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// ScanInstalled detects installed Rockstar Games titles from decrypted titles.dat entries
// and Windows Registry (HKLM\SOFTWARE\Rockstar Games\* + Uninstall keys).
func ScanInstalled() []domain.UnifiedGame {
	launcherExe := FindLauncherExecutable()
	seenPaths := make(map[string]struct{})
	var games []domain.UnifiedGame

	addCandidate := func(titleID, title, installDir string) {
		installDir = strings.TrimRight(strings.TrimSpace(installDir), `\/`)
		norm := domain.NormalizeInstallPath(installDir)
		if norm == "" {
			return
		}
		if _, dup := seenPaths[norm]; dup {
			return
		}
		if g, ok := BuildInstalledGame(titleID, title, installDir, launcherExe); ok {
			seenPaths[norm] = struct{}{}
			games = append(games, g)
		}
	}

	// 1. Entries from titles.dat / recognised_titles.dat that have an existing InstallPath
	for _, entry := range ReadLibraryEntries() {
		if entry.InstallPath != "" {
			addCandidate(entry.TitleID, entry.Title, entry.InstallPath)
		}
	}

	// 2. HKLM\SOFTWARE\Rockstar Games\* (64 & 32-bit views)
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Rockstar Games`, registry.ENUMERATE_SUB_KEYS|view)
		if err != nil {
			continue
		}
		subs, _ := root.ReadSubKeyNames(-1)
		_ = root.Close()
		for _, sub := range subs {
			lowerSub := strings.ToLower(sub)
			if lowerSub == "launcher" || strings.Contains(lowerSub, "social club") {
				continue
			}
			sk, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Rockstar Games\`+sub, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			dir, _, _ := sk.GetStringValue("InstallFolder")
			if dir == "" {
				dir, _, _ = sk.GetStringValue("InstallPath")
			}
			_ = sk.Close()
			if dir != "" {
				addCandidate(TryResolveTitleID("", sub), sub, dir)
			}
		}
	}

	// 3. Uninstall registry entries published by Rockstar Games
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		root, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|view)
		if err != nil {
			continue
		}
		subs, _ := root.ReadSubKeyNames(-1)
		_ = root.Close()
		for _, sub := range subs {
			sk, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+sub, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			pub, _, _ := sk.GetStringValue("Publisher")
			name, _, _ := sk.GetStringValue("DisplayName")
			loc, _, _ := sk.GetStringValue("InstallLocation")
			_ = sk.Close()
			if !strings.Contains(strings.ToLower(pub), "rockstar games") {
				continue
			}
			lowerName := strings.ToLower(name)
			if strings.Contains(lowerName, "launcher") || strings.Contains(lowerName, "social club") || strings.Contains(lowerName, "sdk") {
				continue
			}
			if loc != "" {
				addCandidate(TryResolveTitleID("", name), name, loc)
			}
		}
	}

	return games
}

func BuildInstalledGame(titleID, title, installDir, launcherExe string) (domain.UnifiedGame, bool) {
	norm := domain.NormalizeInstallPath(installDir)
	if norm == "" {
		return domain.UnifiedGame{}, false
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = filepath.Base(installDir)
	}
	if titleID == "" {
		titleID = TryResolveTitleID("", title)
	}

	var spec domain.LaunchSpec
	if launcherExe != "" {
		spec = domain.LauncherArgsLaunch(launcherExe, fmt.Sprintf(`-launchTitleInFolder "%s"`, installDir))
	} else if exe := domain.FindBestGameExecutable(installDir); exe != "" {
		spec = domain.ExecutableLaunch(exe, installDir)
	} else {
		return domain.UnifiedGame{}, false
	}

	sum := sha256.Sum256([]byte(norm))
	g := domain.UnifiedGame{
		Id:              "rockstar:path:" + hex.EncodeToString(sum[:])[:16],
		Platform:        domain.PlatformRockstar,
		PlatformGameId:  titleID,
		Title:           title,
		IsInstalled:     true,
		InstallPath:     installDir,
		CatalogCoverUrl: GetCoverURL(titleID, title),
		LaunchSpec:      spec,
	}
	if domain.IsExcluded(g) {
		return domain.UnifiedGame{}, false
	}
	return g, true
}
