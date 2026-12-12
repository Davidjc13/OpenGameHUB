package domain

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var titleSuffixes = []string{
	"™", "®", "©",
	" - Steam", " (Steam)",
	" - PC", " (PC)",
	" - Windows", " (Windows)",
	" Game Preview", " - Game Preview",
}

// NormalizeTitle mirrors C# MetadataSearchHelper.NormalizeTitle.
func NormalizeTitle(title string) string {
	normalized := strings.TrimSpace(title)
	for _, suffix := range titleSuffixes {
		normalized = replaceCaseInsensitive(normalized, suffix, "")
	}
	return strings.TrimSpace(normalized)
}

func replaceCaseInsensitive(s, old, replacement string) string {
	if old == "" {
		return s
	}
	lowerS := strings.ToLower(s)
	lowerOld := strings.ToLower(old)
	var b strings.Builder
	start := 0
	for {
		idx := strings.Index(lowerS[start:], lowerOld)
		if idx < 0 {
			b.WriteString(s[start:])
			break
		}
		b.WriteString(s[start : start+idx])
		b.WriteString(replacement)
		start += idx + len(lowerOld)
	}
	return b.String()
}

// NormalizeInstallPath mirrors C# GameLibraryMerger.NormalizeInstallPath.
func NormalizeInstallPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return strings.ToLower(path)
	}
	return strings.ToLower(strings.TrimRight(abs, `\/`))
}

// IsExcluded mirrors C# GameEntryFilter.IsExcluded.
func IsExcluded(g UnifiedGame) bool {
	if g.Platform == PlatformRiot {
		if strings.Contains(g.PlatformGameId, ".") {
			return true
		}
		lower := strings.ToLower(g.Title)
		if strings.Contains(lower, ".live") ||
			strings.Contains(lower, ".pbe") ||
			strings.Contains(lower, ".game_patch") {
			return true
		}
	}

	if g.Platform == PlatformSteam && g.PlatformGameId == "228980" {
		return true
	}

	lowerTitle := strings.ToLower(g.Title)
	if strings.Contains(lowerTitle, "steamworks common") ||
		strings.Contains(lowerTitle, "steamworks redistribut") ||
		strings.Contains(lowerTitle, "provisioning") ||
		strings.Contains(lowerTitle, "redistributable") {
		return true
	}

	return strings.Contains(strings.ToLower(g.InstallPath), "steamworks shared")
}

func FindBestGameExecutable(installPath string) string {
	entries, err := os.ReadDir(installPath)
	if err != nil {
		return ""
	}
	type candidate struct {
		path string
		size int64
	}
	var cands []candidate
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
			continue
		}
		full := filepath.Join(installPath, entry.Name())
		if IsUtilityExecutable(full) {
			continue
		}
		if info, err := entry.Info(); err == nil {
			cands = append(cands, candidate{path: full, size: info.Size()})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool {
		return cands[i].size > cands[j].size
	})
	return cands[0].path
}

func IsUtilityExecutable(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	for _, token := range []string{
		"unins", "install", "redist", "crash", "setup",
		"autorun", "uplayinstaller", "createdump", "dotnet",
	} {
		if strings.Contains(name, token) {
			return true
		}
	}
	return name == "unitycrashhandler64.exe" || name == "unitycrashhandler32.exe"
}
