// Package legacy removes what the retired C#/.NET build left behind in the
// user's data folder after an in-place update to the Go build.
package legacy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// legacyFiles are files under %LocalAppData%\OpenGameHUB that only the C# build used.
var legacyFiles = []string{
	filepath.Join("tools", "legendary.exe"),          // Epic CLI downloaded by the C# LegendaryBootstrap
	filepath.Join("tools", "legendary.exe.download"), // its partial download
}

// legacyDirs are folders under %LocalAppData%\OpenGameHUB that only the C# build used.
var legacyDirs = []string{
	"BattleNetProfile", // persistent WebView2 profile of the C# Battle.net sign-in
}

// RemoveCSharpArtifacts deletes the C# build's leftovers inside dataDir and
// returns the paths it removed. It never touches files the Go build uses
// (library.db, settings.json, secrets.dat, xbox, epic, covers, logs, AuthProfile).
// The tools folder is removed only when it ends up empty.
func RemoveCSharpArtifacts(dataDir string) ([]string, error) {
	if dataDir == "" {
		return nil, errors.New("legacy: empty data directory")
	}
	var removed []string
	var errs []error

	for _, rel := range legacyFiles {
		p := filepath.Join(dataDir, rel)
		if st, err := os.Lstat(p); err != nil || st.IsDir() {
			continue
		}
		if err := os.Remove(p); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, p)
	}

	for _, rel := range legacyDirs {
		p := filepath.Join(dataDir, rel)
		if st, err := os.Lstat(p); err != nil || !st.IsDir() {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, p)
	}

	toolsDir := filepath.Join(dataDir, "tools")
	if entries, err := os.ReadDir(toolsDir); err == nil && len(entries) == 0 {
		if err := os.Remove(toolsDir); err == nil {
			removed = append(removed, toolsDir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}

	return removed, errors.Join(errs...)
}
