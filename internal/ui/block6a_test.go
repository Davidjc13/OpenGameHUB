package ui

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

func TestAvaloniaColorTokensExactMatch(t *testing.T) {
	if DarkPalette.Bg.R != 0x0B || DarkPalette.Bg.G != 0x0D || DarkPalette.Bg.B != 0x12 {
		t.Fatalf("Dark Bg mismatch: %+v", DarkPalette.Bg)
	}
	if DarkPalette.BgPanel.R != 0x14 || DarkPalette.BgPanel.G != 0x18 || DarkPalette.BgPanel.B != 0x22 {
		t.Fatalf("Dark BgPanel mismatch: %+v", DarkPalette.BgPanel)
	}
	if DarkPalette.Accent.R != 0x3D || DarkPalette.Accent.G != 0x6A || DarkPalette.Accent.B != 0xF2 {
		t.Fatalf("Dark Accent mismatch: %+v", DarkPalette.Accent)
	}
	if LightPalette.Bg.R != 0xEE || LightPalette.Bg.G != 0xF1 || LightPalette.Bg.B != 0xF6 {
		t.Fatalf("Light Bg mismatch: %+v", LightPalette.Bg)
	}
	if ep := PlatformColor(domain.PlatformEpic); ep.R != 0x2F || ep.G != 0x2F || ep.B != 0x2F {
		t.Fatalf("Epic platform color mismatch: %+v", ep)
	}
}

func TestCalculateGridMetricsMatchesAvalonia(t *testing.T) {
	// 1000x680 viewport with default 224 card width:
	// cols = floor(1000/224) = 4, coverH = 224*1.45 = 324.8, slotH = 344.8
	// rows = floor(680/344.8) = 1, remainder = 335.2 > 8 -> renderCount = 4 + 4 = 8
	m := CalculateGridMetrics(1000, 680, DefCardSize)
	if m.Columns != 4 || m.Rows != 1 || m.PageSize != 4 || m.RenderCount != 8 {
		t.Fatalf("unexpected grid metrics: %+v", m)
	}

	// Narrow 500x700 viewport with clamped 160 card width:
	// cols = floor(500/160) = 3, coverH = 232, slotH = 252, rows = floor(700/252) = 2, pageSize = 6
	m2 := CalculateGridMetrics(500, 700, 120) // clamped to 160
	if m2.CardWidth != MinCardSize || m2.Columns != 3 || m2.Rows != 2 || m2.PageSize != 6 {
		t.Fatalf("unexpected compact grid metrics: %+v", m2)
	}

	if ListPageSizeFromHeight(1000) < 7 {
		t.Fatalf("expected >= 7 list items for 1000dp height, got %d", ListPageSizeFromHeight(1000))
	}

	if ResolveLayoutTier(780) != TierCompact || ResolveLayoutTier(900) != TierMedium || ResolveLayoutTier(1280) != TierWide {
		t.Fatal("unexpected responsive layout tier classification")
	}
}
