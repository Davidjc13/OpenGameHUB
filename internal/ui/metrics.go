package ui

const (
	MinCardSize = 150.0
	MaxCardSize = 260.0
	DefCardSize = 180.0
)

func ClampCardSize(v float64) float64 {
	if v < MinCardSize {
		return MinCardSize
	}
	if v > MaxCardSize {
		return MaxCardSize
	}
	return v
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
