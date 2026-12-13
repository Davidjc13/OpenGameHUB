//go:build windows

package launcher

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// Compile-time port conformance check.
var _ application.InstalledProgramScanner = (*ProgramScanner)(nil)

var (
	lnkCLSID = []byte{
		0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
	}
	winEnvVarRe = regexp.MustCompile(`%([^%]+)%`)
)

const (
	lnkFlagHasLinkTargetIDList = 1 << 0
	lnkFlagHasLinkInfo         = 1 << 1
	lnkFlagHasName             = 1 << 2
	lnkFlagHasRelativePath     = 1 << 3
	lnkFlagHasWorkingDir       = 1 << 4
	lnkFlagHasArguments        = 1 << 5
	lnkFlagHasIconLocation     = 1 << 6
	lnkFlagIsUnicode           = 1 << 7

	lnkInfoVolumeIDAndLocalBasePath = 1 << 0
	lnkEnvVarDataBlockSig           = 0xA0000001
)

// ProgramScanner discovers installed Windows desktop applications via the Uninstall
// registry keys and resolves Windows .lnk shell shortcuts.
type ProgramScanner struct{}

func NewProgramScanner() *ProgramScanner {
	return &ProgramScanner{}
}

// ScanInstalledPrograms enumerates Windows Uninstall keys for the Add Custom Game picker.
func (s *ProgramScanner) ScanInstalledPrograms() []application.InstalledProgram {
	seen := make(map[string]struct{})
	var out []application.InstalledProgram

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
			k, err := registry.OpenKey(
				sp.hive,
				`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+sub,
				registry.QUERY_VALUE|(sp.access&(registry.WOW64_64KEY|registry.WOW64_32KEY)),
			)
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
			out = append(out, application.InstalledProgram{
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

// ResolveShortcut parses a Windows .lnk Shell Link file (MS-SHLLINK) and returns its target path.
func (s *ProgramScanner) ResolveShortcut(path string) (string, error) {
	clean := strings.TrimSpace(path)
	if clean == "" {
		return "", application.ErrInvalidInput
	}
	data, err := os.ReadFile(clean)
	if err != nil {
		return "", err
	}
	target, err := parseLnkTarget(data, filepath.Dir(clean))
	if err != nil {
		return "", err
	}
	return filepath.Clean(target), nil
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

func parseLnkTarget(data []byte, shortcutDir string) (string, error) {
	if len(data) < 76 {
		return "", fmt.Errorf("shortcut file too short")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != 0x4C || !bytes.Equal(data[4:20], lnkCLSID) {
		return "", fmt.Errorf("invalid .lnk header")
	}

	flags := binary.LittleEndian.Uint32(data[20:24])
	pos := 76

	if flags&lnkFlagHasLinkTargetIDList != 0 {
		if pos+2 > len(data) {
			return "", fmt.Errorf("truncated LinkTargetIDList")
		}
		idListSize := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2 + idListSize
		if pos > len(data) {
			return "", fmt.Errorf("LinkTargetIDList exceeds file size")
		}
	}

	var linkInfoPath string
	if flags&lnkFlagHasLinkInfo != 0 {
		if pos+4 > len(data) {
			return "", fmt.Errorf("truncated LinkInfo")
		}
		liSize := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		if liSize < 28 || pos+liSize > len(data) {
			return "", fmt.Errorf("invalid LinkInfo size")
		}
		linkInfoPath = extractLinkInfoPath(data[pos : pos+liSize])
		pos += liSize
	}

	isUnicode := flags&lnkFlagIsUnicode != 0
	var relativePath string
	for _, flag := range []uint32{
		lnkFlagHasName,
		lnkFlagHasRelativePath,
		lnkFlagHasWorkingDir,
		lnkFlagHasArguments,
		lnkFlagHasIconLocation,
	} {
		if flags&flag == 0 {
			continue
		}
		str, nextPos, ok := readCountedLnkString(data, pos, isUnicode)
		if !ok {
			break
		}
		pos = nextPos
		if flag == lnkFlagHasRelativePath {
			relativePath = strings.TrimSpace(str)
		}
	}

	var envTarget string
	for pos+4 <= len(data) {
		blockSize := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		if blockSize < 4 || pos+blockSize > len(data) {
			break
		}
		if blockSize >= 788 && binary.LittleEndian.Uint32(data[pos+4:pos+8]) == lnkEnvVarDataBlockSig {
			target := readNullTermUTF16(data[pos+8+260 : pos+8+260+520])
			if target == "" {
				target = readNullTermANSI(data[pos+8 : pos+8+260])
			}
			if target != "" {
				envTarget = expandWindowsEnvVars(target)
			}
		}
		pos += blockSize
	}

	if linkInfoPath != "" {
		return linkInfoPath, nil
	}
	if envTarget != "" {
		return envTarget, nil
	}
	if relativePath != "" {
		if filepath.IsAbs(relativePath) {
			return relativePath, nil
		}
		return filepath.Join(shortcutDir, relativePath), nil
	}
	return "", fmt.Errorf("shortcut does not contain a local target path")
}

func extractLinkInfoPath(li []byte) string {
	liHeaderSize := int(binary.LittleEndian.Uint32(li[4:8]))
	liFlags := binary.LittleEndian.Uint32(li[8:12])
	if liFlags&lnkInfoVolumeIDAndLocalBasePath == 0 {
		return ""
	}

	if liHeaderSize >= 0x24 && len(li) >= 36 {
		baseOff := int(binary.LittleEndian.Uint32(li[28:32]))
		suffixOff := int(binary.LittleEndian.Uint32(li[32:36]))
		var base, suffix string
		if baseOff > 0 && baseOff < len(li) {
			base = readNullTermUTF16(li[baseOff:])
		}
		if suffixOff > 0 && suffixOff < len(li) {
			suffix = readNullTermUTF16(li[suffixOff:])
		}
		if joined := joinLnkPath(base, suffix); joined != "" {
			return joined
		}
	}

	baseOff := int(binary.LittleEndian.Uint32(li[16:20]))
	suffixOff := int(binary.LittleEndian.Uint32(li[24:28]))
	var base, suffix string
	if baseOff > 0 && baseOff < len(li) {
		base = readNullTermANSI(li[baseOff:])
	}
	if suffixOff > 0 && suffixOff < len(li) {
		suffix = readNullTermANSI(li[suffixOff:])
	}
	return joinLnkPath(base, suffix)
}

func joinLnkPath(base, suffix string) string {
	base = strings.TrimSpace(base)
	suffix = strings.TrimSpace(suffix)
	if base == "" {
		return suffix
	}
	if suffix == "" {
		return base
	}
	return filepath.Join(base, suffix)
}

func readCountedLnkString(data []byte, pos int, unicode bool) (string, int, bool) {
	if pos+2 > len(data) {
		return "", pos, false
	}
	count := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
	pos += 2
	if unicode {
		byteLen := count * 2
		if pos+byteLen > len(data) {
			return "", pos, false
		}
		u16 := make([]uint16, count)
		for i := 0; i < count; i++ {
			u16[i] = binary.LittleEndian.Uint16(data[pos+i*2 : pos+i*2+2])
		}
		return string(utf16.Decode(u16)), pos + byteLen, true
	}
	if pos+count > len(data) {
		return "", pos, false
	}
	return string(data[pos : pos+count]), pos + count, true
}

func readNullTermUTF16(b []byte) string {
	var u16 []uint16
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func readNullTermANSI(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		return string(b[:idx])
	}
	return string(b)
}

func expandWindowsEnvVars(s string) string {
	return winEnvVarRe.ReplaceAllStringFunc(s, func(match string) string {
		name := match[1 : len(match)-1]
		if val, ok := os.LookupEnv(name); ok {
			return val
		}
		return match
	})
}
