package library

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

type InstalledProgram struct {
	DisplayName     string
	InstallLocation string
	ExecutablePath  string
}

// AddCustomGame validates and persists a user-added custom executable game.
func AddCustomGame(db *storage.GameDatabase, title, executablePath string) (domain.UnifiedGame, error) {
	exe := strings.TrimSpace(executablePath)
	if exe == "" {
		return domain.UnifiedGame{}, fmt.Errorf("executable path is required")
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		absExe = exe
	}
	st, err := os.Stat(absExe)
	if err != nil || st.IsDir() {
		return domain.UnifiedGame{}, fmt.Errorf("executable not found: %s", absExe)
	}

	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = strings.TrimSuffix(filepath.Base(absExe), filepath.Ext(absExe))
	}

	sum := sha256.Sum256([]byte(strings.ToLower(absExe)))
	id := "custom:" + hex.EncodeToString(sum[:])[:16]

	game := domain.UnifiedGame{
		Id:             id,
		Platform:       domain.PlatformCustom,
		PlatformGameId: id,
		Title:          cleanTitle,
		IsInstalled:    true,
		InstallPath:    filepath.Dir(absExe),
		LaunchSpec:     domain.ExecutableLaunch(absExe),
	}

	if err := db.UpsertGames([]domain.UnifiedGame{game}); err != nil {
		return domain.UnifiedGame{}, err
	}
	return game, nil
}

// ScanInstalledPrograms enumerates Windows Uninstall keys for the Add Custom Game picker.
func ScanInstalledPrograms() []InstalledProgram {
	seen := make(map[string]struct{})
	var out []InstalledProgram

	type rootSpec struct {
		hive   registry.Key
		access uint32
	}
	specs := []rootSpec{
		{registry.LOCAL_MACHINE, registry.ENUMERATE_SUB_KEYS | registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY},
		{registry.CURRENT_USER, registry.ENUMERATE_SUB_KEYS},
	}

	for _, sp := range specs {
		root, err := registry.OpenKey(sp.hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, sp.access)
		if err != nil {
			continue
		}
		names, _ := root.ReadSubKeyNames(-1)
		_ = root.Close()
		for _, sub := range names {
			k, err := registry.OpenKey(sp.hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+sub, registry.QUERY_VALUE|(sp.access&(registry.WOW64_64KEY|registry.WOW64_32KEY)))
			if err != nil {
				continue
			}
			name, _, _ := k.GetStringValue("DisplayName")
			loc, _, _ := k.GetStringValue("InstallLocation")
			icon, _, _ := k.GetStringValue("DisplayIcon")
			_ = k.Close()

			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			exe := resolveProgramExe(loc, icon)
			if exe == "" {
				continue
			}
			key := strings.ToLower(exe)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, InstalledProgram{
				DisplayName:     name,
				InstallLocation: strings.TrimSpace(loc),
				ExecutablePath:  exe,
			})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].DisplayName) < strings.ToLower(out[j].DisplayName)
	})
	return out
}

func resolveProgramExe(installLoc, displayIcon string) string {
	icon := strings.TrimSpace(displayIcon)
	if idx := strings.LastIndex(icon, ","); idx > 0 {
		icon = icon[:idx]
	}
	icon = strings.Trim(icon, `" `)
	if strings.EqualFold(filepath.Ext(icon), ".exe") {
		if st, err := os.Stat(icon); err == nil && !st.IsDir() && !domain.IsUtilityExecutable(icon) {
			return icon
		}
	}
	if strings.TrimSpace(installLoc) != "" {
		return domain.FindBestGameExecutable(installLoc)
	}
	return ""
}
