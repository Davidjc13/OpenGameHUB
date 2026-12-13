package ui

import "math"

// Exact constants mirrored from C# ViewModels/LibraryGridMetrics.cs.
const (
	GridCardGap      = 12.0
	CardOuterMargin  = 12.0
	MinCardSize      = 160.0
	DefCardSize      = 224.0
	MaxCardSize      = 320.0
	CoverAspect      = 1.45
	CardChromeHeight = 20.0
)

type LayoutTier int

const (
	TierCompact LayoutTier = iota // < 820 dp (collapsible sidebar drawer)
	TierMedium                    // 820..1039 dp (compact 196dp sidebar)
	TierWide                      // >= 1040 dp (full 228dp Avalonia sidebar)
)

func ResolveLayoutTier(windowWidthDp int) LayoutTier {
	switch {
	case windowWidthDp < 820:
		return TierCompact
	case windowWidthDp < 1040:
		return TierMedium
	default:
		return TierWide
	}
}

type GridMetrics struct {
	Columns     int
	Rows        int
	CardWidth   float64
	CoverHeight float64
	PageSize    int
	RenderCount int
}

func ClampCardSize(v float64) float64 {
	if v < MinCardSize {
		return MinCardSize
	}
	if v > MaxCardSize {
		return MaxCardSize
	}
	return v
}

// CalculateGridMetrics mirrors C# LibraryGridMetrics.Calculate 1:1.
func CalculateGridMetrics(viewportW, viewportH, targetCardWidth float64) GridMetrics {
	cardW := ClampCardSize(targetCardWidth)
	coverH := cardW * CoverAspect
	slotH := coverH + CardChromeHeight

	if viewportW < 1 || viewportH < 1 {
		return GridMetrics{
			Columns:     3,
			Rows:        2,
			CardWidth:   cardW,
			CoverHeight: coverH,
			PageSize:    6,
			RenderCount: 6,
		}
	}

	cols := int(math.Floor((viewportW + 0.01) / cardW))
	if cols < 1 {
		cols = 1
	}
	rows := int(math.Floor((viewportH + 0.01) / slotH))
	if rows < 1 {
		rows = 1
	}
	ps := cols * rows
	remainder := viewportH - float64(rows)*slotH
	renderCount := ps
	if remainder > 8 {
		renderCount = ps + cols
	}

	return GridMetrics{
		Columns:     cols,
		Rows:        rows,
		CardWidth:   cardW,
		CoverHeight: coverH,
		PageSize:    ps,
		RenderCount: renderCount,
	}
}

// ListPageSizeFromHeight mirrors C# LibraryGridMetrics.ListPageSizeFromHeight 1:1.
func ListPageSizeFromHeight(viewportH float64) int {
	const rowHeight = 132.0
	n := int((viewportH + 8.0) / rowHeight)
	if n < 6 {
		return 6
	}
	return n
}

// ComputeGridColumns computes how many cards fit cleanly across the grid viewport.
func ComputeGridColumns(availWidthPx, cardWidthPx, gapPx int) int {
	if cardWidthPx <= 0 {
		return 1
	}
	cols := (availWidthPx + gapPx) / (cardWidthPx + gapPx)
	if cols < 1 {
		return 1
	}
	return cols
}
