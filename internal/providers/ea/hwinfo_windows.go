//go:build windows

package ea

import (
	"encoding/binary"
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	rsmbSignature     = 0x52534D42 // 'RSMB'
	cmGetIDListFilter = 0x00000200 // CM_GETIDLIST_FILTER_CLASS
	cmGetIDListPres   = 0x00000100 // CM_GETIDLIST_FILTER_PRESENT
	displayClassGUID  = "{4d36e968-e325-11ce-bfc1-08002be10318}"
)

var (
	modKernel32EA              = syscall.NewLazyDLL("kernel32.dll")
	procGetVolumeInformationW  = modKernel32EA.NewProc("GetVolumeInformationW")
	procGetSystemFirmwareTable = modKernel32EA.NewProc("GetSystemFirmwareTable")

	modCfgMgr32            = syscall.NewLazyDLL("cfgmgr32.dll")
	procCMGetDeviceIDListS = modCfgMgr32.NewProc("CM_Get_Device_ID_List_SizeW")
	procCMGetDeviceIDListW = modCfgMgr32.NewProc("CM_Get_Device_ID_ListW")
)

func cpuidLeaf1() (eax, edx uint32)

type smbiosInfo struct {
	BIOSVendor      string
	SystemSerial    string
	BoardVendor     string
	BoardSerial     string
}

// CollectHardwareCandidates gathers local Windows hardware identifiers (zero WMI, zero subprocesses)
// and returns one HardwareInfo candidate per detected display controller PNPDeviceID.
func CollectHardwareCandidates() []HardwareInfo {
	volSerial := readSystemVolumeSerial()
	sm := readSMBIOS()
	cpuVendor, cpuName := readProcessorRegistry()
	cpuID := readProcessorID()
	gpuIDs := readDisplayPNPDeviceIDs()

	if sm.BIOSVendor == "" {
		sm.BIOSVendor = readBIOSRegString("BIOSVendor")
	}
	if sm.BoardVendor == "" {
		sm.BoardVendor = readBIOSRegString("BaseBoardManufacturer")
	}

	base := HardwareInfo{
		BaseBoardManufacturer: sm.BoardVendor,
		BaseBoardSerialNumber: sm.BoardSerial,
		BIOSManufacturer:      sm.BIOSVendor,
		BIOSSerialNumber:      sm.SystemSerial,
		VolumeSerialNumber:    volSerial,
		ProcessorManufacturer: cpuVendor,
		ProcessorID:           cpuID,
		ProcessorName:         cpuName,
	}

	if len(gpuIDs) == 0 {
		return []HardwareInfo{base}
	}

	out := make([]HardwareInfo, 0, len(gpuIDs)*2)
	for _, gpu := range gpuIDs {
		c := base
		c.VideoControllerDeviceID = gpu
		out = append(out, c)
		// Also try trimmed SMBIOS strings in case WMI trimmed trailing padding
		trimmed := HardwareInfo{
			BaseBoardManufacturer:   strings.TrimSpace(c.BaseBoardManufacturer),
			BaseBoardSerialNumber:   strings.TrimSpace(c.BaseBoardSerialNumber),
			BIOSManufacturer:        strings.TrimSpace(c.BIOSManufacturer),
			BIOSSerialNumber:        strings.TrimSpace(c.BIOSSerialNumber),
			VolumeSerialNumber:      c.VolumeSerialNumber,
			VideoControllerDeviceID: gpu,
			ProcessorManufacturer:   strings.TrimSpace(c.ProcessorManufacturer),
			ProcessorID:             c.ProcessorID,
			ProcessorName:           strings.TrimSpace(c.ProcessorName),
		}
		if trimmed != c {
			out = append(out, trimmed)
		}
	}
	return out
}

func readSystemVolumeSerial() string {
	root, err := syscall.UTF16PtrFromString(`C:\`)
	if err != nil {
		return ""
	}
	var serial uint32
	r, _, _ := procGetVolumeInformationW.Call(
		uintptr(unsafe.Pointer(root)),
		0, 0,
		uintptr(unsafe.Pointer(&serial)),
		0, 0, 0, 0,
	)
	if r == 0 {
		return ""
	}
	return fmt.Sprintf("%X", serial)
}

func readProcessorID() string {
	eax, edx := cpuidLeaf1()
	return fmt.Sprintf("%08X%08X", edx, eax)
}

func readProcessorRegistry() (vendor, name string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()
	vendor, _, _ = k.GetStringValue("VendorIdentifier")
	name, _, _ = k.GetStringValue("ProcessorNameString")
	return strings.TrimSpace(vendor), strings.TrimSpace(name)
}

func readBIOSRegString(name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return strings.TrimSpace(v)
}

func readSMBIOS() smbiosInfo {
	size, _, _ := procGetSystemFirmwareTable.Call(rsmbSignature, 0, 0, 0)
	if size < 8 || size > 4<<20 {
		return smbiosInfo{}
	}
	buf := make([]byte, size)
	n, _, _ := procGetSystemFirmwareTable.Call(rsmbSignature, 0, uintptr(unsafe.Pointer(&buf[0])), size)
	if n < 8 {
		return smbiosInfo{}
	}
	// RawSMBIOSData header is 8 bytes: Used20CallingMethod(1), Major(1), Minor(1), DmiRevision(1), Length(4)
	tableLen := int(binary.LittleEndian.Uint32(buf[4:8]))
	table := buf[8:]
	if tableLen > 0 && tableLen < len(table) {
		table = table[:tableLen]
	}
	return ParseSMBIOSTable(table)
}

// ParseSMBIOSTable extracts BIOS Vendor (Type 0), System Serial (Type 1 -> Win32_BIOS.SerialNumber),
// and BaseBoard Manufacturer/Serial (Type 2) from a raw SMBIOS structure table.
func ParseSMBIOSTable(table []byte) smbiosInfo {
	var info smbiosInfo
	pos := 0
	for pos+4 <= len(table) {
		typ := table[pos]
		length := int(table[pos+1])
		if length < 4 || pos+length > len(table) {
			break
		}
		formatted := table[pos : pos+length]

		// String section starts immediately after formatted section, terminated by \x00\x00
		strStart := pos + length
		var strs []string
		cur := strStart
		for cur < len(table) {
			if table[cur] == 0 {
				if cur == strStart {
					// empty string list: double NUL ends structure
					cur++
					if cur < len(table) && table[cur] == 0 {
						cur++
					}
					break
				}
				cur++
				break
			}
			end := cur
			for end < len(table) && table[end] != 0 {
				end++
			}
			strs = append(strs, string(table[cur:end]))
			cur = end + 1
			if cur < len(table) && table[cur] == 0 {
				cur++
				break
			}
		}

		strAt := func(offset int) string {
			if offset >= len(formatted) {
				return ""
			}
			idx := int(formatted[offset])
			if idx <= 0 || idx > len(strs) {
				return ""
			}
			return strs[idx-1]
		}

		switch typ {
		case 0: // BIOS Information
			if info.BIOSVendor == "" {
				info.BIOSVendor = strAt(4)
			}
		case 1: // System Information (Win32_BIOS.SerialNumber reads Type 1 offset 7)
			if info.SystemSerial == "" {
				info.SystemSerial = strAt(7)
			}
		case 2: // BaseBoard Information
			if info.BoardVendor == "" {
				info.BoardVendor = strAt(4)
			}
			if info.BoardSerial == "" {
				info.BoardSerial = strAt(7)
			}
		case 127: // End-of-table
			return info
		}

		if cur <= pos {
			break
		}
		pos = cur
	}
	return info
}

func readDisplayPNPDeviceIDs() []string {
	filterPtr, err := syscall.UTF16PtrFromString(displayClassGUID)
	if err != nil {
		return nil
	}
	flags := uintptr(cmGetIDListFilter | cmGetIDListPres)
	var charLen uint32
	r, _, _ := procCMGetDeviceIDListS.Call(
		uintptr(unsafe.Pointer(&charLen)),
		uintptr(unsafe.Pointer(filterPtr)),
		flags,
	)
	if r != 0 || charLen == 0 {
		return nil
	}
	buf := make([]uint16, charLen)
	r, _, _ = procCMGetDeviceIDListW.Call(
		uintptr(unsafe.Pointer(filterPtr)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(charLen),
		flags,
	)
	if r != 0 {
		return nil
	}

	var ids []string
	seen := make(map[string]struct{})
	start := 0
	for i := 0; i < len(buf); i++ {
		if buf[i] != 0 {
			continue
		}
		if i == start {
			break // double-NUL terminated
		}
		s := strings.TrimSpace(string(utf16.Decode(buf[start:i])))
		start = i + 1
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		ids = append(ids, s)
	}
	return ids
}
