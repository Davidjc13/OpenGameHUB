//go:build windows

package xbox

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

const driveFixed = 3

var (
	modKernel32Xbox     = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrv   = modKernel32Xbox.NewProc("GetLogicalDrives")
	procGetDriveTypeW   = modKernel32Xbox.NewProc("GetDriveTypeW")
)

// ParseGamingRoot parses a Windows Xbox .GamingRoot binary file:
// 4-byte ASCII magic "RGBX", 4-byte little-endian version, then UTF-16LE null-terminated relative folder path.
func ParseGamingRoot(raw []byte) (string, bool) {
	if len(raw) < 10 {
		return "", false
	}
	if string(raw[:4]) != "RGBX" {
		return "", false
	}
	payload := raw[8:]
	u16 := make([]uint16, 0, len(payload)/2)
	for i := 0; i+1 < len(payload); i += 2 {
		v := binary.LittleEndian.Uint16(payload[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	rel := strings.TrimSpace(string(utf16.Decode(u16)))
	rel = strings.TrimLeft(rel, `\/`)
	if rel == "" {
		return "", false
	}
	return filepath.FromSlash(rel), true
}

// ScanInstalled discovers installed Xbox / PC Game Pass games purely in Go
// by reading .GamingRoot on all fixed drives, GamingServices registry roots, and AppxManifest.xml.
func ScanInstalled() []domain.UnifiedGame {
	roots := discoverGamingRoots()
	return ScanInstalledFromRoots(roots)
}

// ScanInstalledFromRoots scans the given Xbox game library root folders for AppxManifest.xml games.
func ScanInstalledFromRoots(roots []string) []domain.UnifiedGame {
	seen := make(map[string]struct{})
	var games []domain.UnifiedGame

	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			gameDir := filepath.Join(root, entry.Name())
			manifestPath := ResolveManifestPath(gameDir)
			if manifestPath == "" {
				continue
			}
			meta, err := ReadManifest(manifestPath)
			if err != nil || !IsGameManifest(meta) {
				continue
			}

			normPath := domain.NormalizeInstallPath(gameDir)
			if normPath == "" {
				normPath = strings.ToLower(gameDir)
			}
			if _, dup := seen[normPath]; dup {
				continue
			}
			seen[normPath] = struct{}{}

			title := strings.TrimSpace(meta.DisplayName)
			if title == "" || strings.HasPrefix(strings.ToLower(title), "ms-resource:") {
				title = strings.TrimSpace(entry.Name())
			}
			if title == "" {
				continue
			}

			platformID := strings.TrimSpace(meta.IdentityName)
			if platformID == "" {
				platformID = entry.Name()
			}

			sum := sha256.Sum256([]byte(normPath))
			id := "gamepass:path:" + hex.EncodeToString(sum[:])[:16]

			spec := domain.ExecutableLaunch(gameDir)
			if exe := resolveXboxExecutable(gameDir, meta.Executable); exe != "" {
				spec = domain.ExecutableLaunch(exe, gameDir)
			}

			g := domain.UnifiedGame{
				Id:              id,
				Platform:        domain.PlatformGamePass,
				PlatformGameId:  platformID,
				Title:           title,
				IsInstalled:     true,
				InstallPath:     gameDir,
				CatalogCoverUrl: meta.CoverPath,
				LaunchSpec:      spec,
			}
			if !domain.IsExcluded(g) {
				games = append(games, g)
			}
		}
	}
	return games
}

func discoverGamingRoots() []string {
	seen := make(map[string]struct{})
	var roots []string
	addRoot := func(dir string) {
		norm := domain.NormalizeInstallPath(dir)
		if norm == "" {
			return
		}
		if _, dup := seen[norm]; dup {
			return
		}
		seen[norm] = struct{}{}
		roots = append(roots, dir)
	}

	// 1. Inspect every fixed drive for .GamingRoot (RGBX) and default XboxGames directory
	for _, drive := range listFixedDrives() {
		grPath := filepath.Join(drive, ".GamingRoot")
		if raw, err := os.ReadFile(grPath); err == nil {
			if rel, ok := ParseGamingRoot(raw); ok {
				addRoot(filepath.Join(drive, rel))
			}
		}
		addRoot(filepath.Join(drive, "XboxGames"))
	}

	// 2. Inspect Windows GamingServices PackageRepository registry roots
	for _, access := range []uint32{registry.ENUMERATE_SUB_KEYS | registry.WOW64_64KEY, registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\GamingServices\PackageRepository\Root`, access)
		if err != nil {
			continue
		}
		subs, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, sub := range subs {
			sk, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\GamingServices\PackageRepository\Root\`+sub, registry.QUERY_VALUE|(access&(registry.WOW64_64KEY|registry.WOW64_32KEY)))
			if err != nil {
				continue
			}
			if rootVal, _, err := sk.GetStringValue("Root"); err == nil && strings.TrimSpace(rootVal) != "" {
				addRoot(strings.TrimSpace(rootVal))
			}
			_ = sk.Close()
		}
	}

	return roots
}

func listFixedDrives() []string {
	mask, _, _ := procGetLogicalDrv.Call()
	var drives []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		ptr, err := syscall.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(ptr)))
		if dt == driveFixed {
			drives = append(drives, root)
		}
	}
	return drives
}
