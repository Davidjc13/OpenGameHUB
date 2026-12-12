package epic

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
)

type itemManifest struct {
	AppName         string `json:"AppName"`
	DisplayName     string `json:"DisplayName"`
	InstallLocation string `json:"InstallLocation"`
	IsIncomplete    bool   `json:"bIsIncompleteInstall"`
}

// ScanInstalledManifests reads Epic Games Launcher's canonical *.item manifests in Go
// without invoking C# or GameLib.NET.
func ScanInstalledManifests() []domain.UnifiedGame {
	roots := manifestRoots()
	seenPaths := make(map[string]struct{})
	var games []domain.UnifiedGame

	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".item") {
				continue
			}
			full := filepath.Join(root, entry.Name())
			game, ok := parseManifestFile(full)
			if !ok {
				continue
			}
			key := strings.ToLower(game.InstallPath)
			if key == "" {
				key = strings.ToLower(game.Id)
			}
			if _, dup := seenPaths[key]; dup {
				continue
			}
			seenPaths[key] = struct{}{}
			if !library.IsExcluded(game) {
				games = append(games, game)
			}
		}
	}
	return games
}

func parseManifestFile(path string) (domain.UnifiedGame, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return domain.UnifiedGame{}, false
	}
	var m itemManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return domain.UnifiedGame{}, false
	}
	if m.IsIncomplete || strings.TrimSpace(m.InstallLocation) == "" {
		return domain.UnifiedGame{}, false
	}
	st, err := os.Stat(m.InstallLocation)
	if err != nil || !st.IsDir() {
		return domain.UnifiedGame{}, false
	}

	appName := strings.TrimSpace(m.AppName)
	if appName == "" {
		appName = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	title := strings.TrimSpace(m.DisplayName)
	if title == "" {
		title = appName
	}

	installPath := strings.TrimSpace(m.InstallLocation)
	normPath, err := filepath.Abs(installPath)
	if err != nil {
		normPath = installPath
	}
	normPath = strings.TrimRight(normPath, `\/`)

	spec := domain.ProtocolLaunch("com.epicgames.launcher://apps/" + url.PathEscape(appName) + "?action=launch&silent=true")
	if exe := library.FindBestGameExecutable(installPath); exe != "" {
		spec = domain.ExecutableLaunch(exe)
	}

	return domain.UnifiedGame{
		Id:             "epic:manifest:" + appName + "@" + normPath,
		Platform:       domain.PlatformEpic,
		PlatformGameId: appName,
		Title:          title,
		IsInstalled:    true,
		InstallPath:    installPath,
		LaunchSpec:     spec,
	}, true
}

func manifestRoots() []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		k := strings.ToLower(p)
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			out = append(out, p)
		}
	}
	add(`C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests`)
	if pd := os.Getenv("PROGRAMDATA"); pd != "" {
		add(filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests"))
	}
	return out
}
