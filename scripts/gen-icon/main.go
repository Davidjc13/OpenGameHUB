// Pure-Go PNG-to-ICO multi-resolution Windows icon generator.
// Replaces the legacy C# tools/GenerateIcon utility with zero external toolchain dependencies.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

var iconSizes = []int{16, 32, 48, 64, 128, 256}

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

func buildICO(src image.Image, sizes []int) ([]byte, error) {
	frames := make([][]byte, 0, len(sizes))
	enc := png.Encoder{CompressionLevel: png.BestCompression}

	for _, size := range sizes {
		dst := image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

		var pngBuf bytes.Buffer
		if err := enc.Encode(&pngBuf, dst); err != nil {
			return nil, fmt.Errorf("encode %dx%d png: %w", size, size, err)
		}
		frames = append(frames, pngBuf.Bytes())
	}

	var out bytes.Buffer
	// ICONDIR header: reserved=0, type=1 (ICO), count=len(sizes)
	if err := binary.Write(&out, binary.LittleEndian, uint16(0)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(1)); err != nil {
		return nil, err
	}
	if err := binary.Write(&out, binary.LittleEndian, uint16(len(sizes))); err != nil {
		return nil, err
	}

	offset := uint32(6 + 16*len(sizes))
	for i, size := range sizes {
		dim := uint8(size)
		if size >= 256 {
			dim = 0
		}
		entry := icoDirEntry{
			Width:       dim,
			Height:      dim,
			ColorCount:  0,
			Reserved:    0,
			Planes:      1,
			BitCount:    32,
			BytesInRes:  uint32(len(frames[i])),
			ImageOffset: offset,
		}
		if err := binary.Write(&out, binary.LittleEndian, entry); err != nil {
			return nil, err
		}
		offset += uint32(len(frames[i]))
	}

	for _, frame := range frames {
		out.Write(frame)
	}
	return out.Bytes(), nil
}

func main() {
	inPath := flag.String("in", "", "Input PNG path")
	outPath := flag.String("out", "", "Output ICO path")
	flag.Parse()

	in := *inPath
	out := *outPath
	if in == "" && flag.NArg() >= 1 {
		in = flag.Arg(0)
	}
	if out == "" && flag.NArg() >= 2 {
		out = flag.Arg(1)
	}
	if in == "" || out == "" {
		fmt.Fprintln(os.Stderr, "Usage: gen-icon -in <input.png> -out <output.ico>")
		os.Exit(2)
	}

	f, err := os.Open(in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open input %s: %v\n", in, err)
		os.Exit(1)
	}
	defer f.Close()

	src, err := png.Decode(f)
	if err != nil {
		fmt.Fprintf(os.Stderr, "decode png %s: %v\n", in, err)
		os.Exit(1)
	}

	icoBytes, err := buildICO(src, iconSizes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build ico: %v\n", err)
		os.Exit(1)
	}

	if dir := filepath.Dir(out); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "mkdir %s: %v\n", dir, err)
			os.Exit(1)
		}
	}
	if err := os.WriteFile(out, icoBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", out, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s (%d sizes, %d bytes)\n", out, len(iconSizes), len(icoBytes))
}
