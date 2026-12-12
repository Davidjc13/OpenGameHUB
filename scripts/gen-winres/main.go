// Pure-Go Windows x64 COFF .syso resource generator.
// Embeds an ICO file (RT_ICON + RT_GROUP_ICON ID 1) and an application manifest (RT_MANIFEST ID 1)
// so `go build` links the official icon and manifest into OpenGameHUB.exe with zero external tools.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"sort"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtManifest  = 24
	langEnUS    = 0x0409

	imageFileMachineAMD64 = 0x8664
	imageRelAMD64Addr32NB = 0x0003
	scnCntInitData        = 0x00000040
	scnMemRead            = 0x40000000
	scnAlign4Bytes        = 0x00300000
)

type icoDirEntry struct {
	Width       uint8
	Height      uint8
	ColorCount  uint8
	Reserved    uint8
	Planes      uint16
	BitCount    uint16
	BytesInRes  uint32
	ImageOffset uint32
}

type grpIconDirEntry struct {
	Width      uint8
	Height     uint8
	ColorCount uint8
	Reserved   uint8
	Planes     uint16
	BitCount   uint16
	BytesInRes uint32
	ID         uint16
}

type resLeaf struct {
	typeID uint32
	nameID uint32
	langID uint32
	data   []byte
}

func parseICO(raw []byte) ([]resLeaf, error) {
	if len(raw) < 6 {
		return nil, fmt.Errorf("ico file too small")
	}
	reserved := binary.LittleEndian.Uint16(raw[0:2])
	typ := binary.LittleEndian.Uint16(raw[2:4])
	count := int(binary.LittleEndian.Uint16(raw[4:6]))
	if reserved != 0 || typ != 1 || count == 0 {
		return nil, fmt.Errorf("invalid ico header")
	}
	if len(raw) < 6+count*16 {
		return nil, fmt.Errorf("truncated ico directory")
	}

	var leaves []resLeaf
	var grp bytes.Buffer
	_ = binary.Write(&grp, binary.LittleEndian, uint16(0))
	_ = binary.Write(&grp, binary.LittleEndian, uint16(1))
	_ = binary.Write(&grp, binary.LittleEndian, uint16(count))

	for i := 0; i < count; i++ {
		var e icoDirEntry
		off := 6 + i*16
		_ = binary.Read(bytes.NewReader(raw[off:off+16]), binary.LittleEndian, &e)
		end := uint64(e.ImageOffset) + uint64(e.BytesInRes)
		if end > uint64(len(raw)) {
			return nil, fmt.Errorf("ico entry %d out of bounds", i)
		}
		iconID := uint16(i + 1)
		leaves = append(leaves, resLeaf{
			typeID: rtIcon,
			nameID: uint32(iconID),
			langID: langEnUS,
			data:   raw[e.ImageOffset:end],
		})
		ge := grpIconDirEntry{
			Width:      e.Width,
			Height:     e.Height,
			ColorCount: e.ColorCount,
			Reserved:   0,
			Planes:     e.Planes,
			BitCount:   e.BitCount,
			BytesInRes: e.BytesInRes,
			ID:         iconID,
		}
		_ = binary.Write(&grp, binary.LittleEndian, &ge)
	}

	leaves = append(leaves, resLeaf{
		typeID: rtGroupIcon,
		nameID: 1,
		langID: langEnUS,
		data:   grp.Bytes(),
	})
	return leaves, nil
}

func align4(n uint32) uint32 {
	return (n + 3) &^ 3
}

func buildRsrcSection(leaves []resLeaf) ([]byte, []uint32) {
	// Group leaves: typeID -> nameID -> []leaf
	byType := map[uint32]map[uint32][]resLeaf{}
	for _, l := range leaves {
		if byType[l.typeID] == nil {
			byType[l.typeID] = map[uint32][]resLeaf{}
		}
		byType[l.typeID][l.nameID] = append(byType[l.typeID][l.nameID], l)
	}

	var typeIDs []uint32
	for tid := range byType {
		typeIDs = append(typeIDs, tid)
	}
	sort.Slice(typeIDs, func(i, j int) bool { return typeIDs[i] < typeIDs[j] })

	// Compute section offsets:
	// [Root dir] -> [Type dirs...] -> [Name dirs...] -> [Data entries...] -> [Raw payloads...]
	var offset uint32
	rootSize := uint32(16 + len(typeIDs)*8)
	offset += rootSize

	typeDirOff := map[uint32]uint32{}
	nameIDsByType := map[uint32][]uint32{}
	for _, tid := range typeIDs {
		var nids []uint32
		for nid := range byType[tid] {
			nids = append(nids, nid)
		}
		sort.Slice(nids, func(i, j int) bool { return nids[i] < nids[j] })
		nameIDsByType[tid] = nids
		typeDirOff[tid] = offset
		offset += uint32(16 + len(nids)*8)
	}

	type nameKey struct{ tid, nid uint32 }
	nameDirOff := map[nameKey]uint32{}
	for _, tid := range typeIDs {
		for _, nid := range nameIDsByType[tid] {
			k := nameKey{tid, nid}
			nameDirOff[k] = offset
			offset += uint32(16 + len(byType[tid][nid])*8)
		}
	}

	type leafPos struct {
		entryOff uint32
		dataOff  uint32
		leaf     resLeaf
	}
	var ordered []leafPos
	for _, tid := range typeIDs {
		for _, nid := range nameIDsByType[tid] {
			ls := byType[tid][nid]
			sort.Slice(ls, func(i, j int) bool { return ls[i].langID < ls[j].langID })
			for _, l := range ls {
				ordered = append(ordered, leafPos{entryOff: offset, leaf: l})
				offset += 16
			}
		}
	}

	offset = align4(offset)
	for i := range ordered {
		ordered[i].dataOff = offset
		offset = align4(offset + uint32(len(ordered[i].leaf.data)))
	}

	buf := make([]byte, offset)
	writeDirHeader := func(pos uint32, idCount uint16) {
		binary.LittleEndian.PutUint16(buf[pos+14:pos+16], idCount)
	}
	writeDirEntry := func(pos uint32, id, val uint32) {
		binary.LittleEndian.PutUint32(buf[pos:pos+4], id)
		binary.LittleEndian.PutUint32(buf[pos+4:pos+8], val)
	}

	// Root dir
	writeDirHeader(0, uint16(len(typeIDs)))
	for i, tid := range typeIDs {
		writeDirEntry(uint32(16+i*8), tid, 0x80000000|typeDirOff[tid])
	}

	// Type dirs
	for _, tid := range typeIDs {
		pos := typeDirOff[tid]
		nids := nameIDsByType[tid]
		writeDirHeader(pos, uint16(len(nids)))
		for i, nid := range nids {
			writeDirEntry(pos+uint32(16+i*8), nid, 0x80000000|nameDirOff[nameKey{tid, nid}])
		}
	}

	// Name dirs + Data entries + Payloads
	entryIdx := 0
	var relocOffsets []uint32
	for _, tid := range typeIDs {
		for _, nid := range nameIDsByType[tid] {
			pos := nameDirOff[nameKey{tid, nid}]
			ls := byType[tid][nid]
			writeDirHeader(pos, uint16(len(ls)))
			for i := range ls {
				lp := ordered[entryIdx]
				entryIdx++
				writeDirEntry(pos+uint32(16+i*8), lp.leaf.langID, lp.entryOff)

				// IMAGE_RESOURCE_DATA_ENTRY
				binary.LittleEndian.PutUint32(buf[lp.entryOff:lp.entryOff+4], lp.dataOff)
				binary.LittleEndian.PutUint32(buf[lp.entryOff+4:lp.entryOff+8], uint32(len(lp.leaf.data)))
				relocOffsets = append(relocOffsets, lp.entryOff)

				copy(buf[lp.dataOff:], lp.leaf.data)
			}
		}
	}

	return buf, relocOffsets
}

func writeCOFF(outPath string, rsrc []byte, relocOffsets []uint32) error {
	var out bytes.Buffer

	const coffHeaderSize = 20
	const secHeaderSize = 40
	rawDataPtr := uint32(coffHeaderSize + secHeaderSize)
	relocPtr := rawDataPtr + uint32(len(rsrc))
	symTabPtr := relocPtr + uint32(len(relocOffsets)*10)

	// COFF File Header (20 bytes)
	_ = binary.Write(&out, binary.LittleEndian, uint16(imageFileMachineAMD64))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))         // NumberOfSections
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))         // TimeDateStamp
	_ = binary.Write(&out, binary.LittleEndian, symTabPtr)         // PointerToSymbolTable
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))         // NumberOfSymbols
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))         // SizeOfOptionalHeader
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))         // Characteristics

	// Section Header ".rsrc" (40 bytes)
	var name [8]byte
	copy(name[:], ".rsrc")
	out.Write(name[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))                          // VirtualSize
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))                          // VirtualAddress
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrc)))                  // SizeOfRawData
	_ = binary.Write(&out, binary.LittleEndian, rawDataPtr)                         // PointerToRawData
	_ = binary.Write(&out, binary.LittleEndian, relocPtr)                           // PointerToRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))                          // PointerToLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(relocOffsets)))          // NumberOfRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))                          // NumberOfLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint32(scnCntInitData|scnMemRead|scnAlign4Bytes))

	// Section raw data
	out.Write(rsrc)

	// Relocations (10 bytes each)
	for _, roff := range relocOffsets {
		_ = binary.Write(&out, binary.LittleEndian, roff)
		_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // SymbolTableIndex 0 (.rsrc)
		_ = binary.Write(&out, binary.LittleEndian, uint16(imageRelAMD64Addr32NB))
	}

	// Symbol table (1 symbol: ".rsrc", 18 bytes)
	out.Write(name[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&out, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	_ = binary.Write(&out, binary.LittleEndian, uint8(3))  // StorageClass = IMAGE_SYM_CLASS_STATIC
	_ = binary.Write(&out, binary.LittleEndian, uint8(0))  // NumberOfAuxSymbols

	// String table size (4 bytes, minimum 4)
	_ = binary.Write(&out, binary.LittleEndian, uint32(4))

	return os.WriteFile(outPath, out.Bytes(), 0o644)
}

func main() {
	icoPath := flag.String("ico", "Assets/app.ico", "Path to .ico file")
	manifestPath := flag.String("manifest", "app.manifest", "Path to .manifest file")
	outPath := flag.String("out", "cmd/opengamehub/rsrc_windows_amd64.syso", "Output .syso path")
	flag.Parse()

	var leaves []resLeaf
	if *icoPath != "" {
		raw, err := os.ReadFile(*icoPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read ico: %v\n", err)
			os.Exit(1)
		}
		icoLeaves, err := parseICO(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parse ico: %v\n", err)
			os.Exit(1)
		}
		leaves = append(leaves, icoLeaves...)
	}
	if *manifestPath != "" {
		raw, err := os.ReadFile(*manifestPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read manifest: %v\n", err)
			os.Exit(1)
		}
		leaves = append(leaves, resLeaf{
			typeID: rtManifest,
			nameID: 1,
			langID: langEnUS,
			data:   raw,
		})
	}

	rsrc, relocs := buildRsrcSection(leaves)
	if err := writeCOFF(*outPath, rsrc, relocs); err != nil {
		fmt.Fprintf(os.Stderr, "write syso: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Generated %s (%d resource entries, %d bytes)\n", *outPath, len(leaves), len(rsrc))
}
