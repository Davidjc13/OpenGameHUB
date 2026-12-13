package ui_test

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/ui"
)

func TestAvaloniaColorTokensExactMatch(t *testing.T) {
	if ui.DarkPalette.Bg.R != 0x0B || ui.DarkPalette.Bg.G != 0x0D || ui.DarkPalette.Bg.B != 0x12 {
		t.Fatalf("Dark Bg mismatch: %+v", ui.DarkPalette.Bg)
	}
	if ui.DarkPalette.BgPanel.R != 0x14 || ui.DarkPalette.BgPanel.G != 0x18 || ui.DarkPalette.BgPanel.B != 0x22 {
		t.Fatalf("Dark BgPanel mismatch: %+v", ui.DarkPalette.BgPanel)
	}
	if ui.DarkPalette.Accent.R != 0x3D || ui.DarkPalette.Accent.G != 0x6A || ui.DarkPalette.Accent.B != 0xF2 {
		t.Fatalf("Dark Accent mismatch: %+v", ui.DarkPalette.Accent)
	}
	if ui.LightPalette.Bg.R != 0xEE || ui.LightPalette.Bg.G != 0xF1 || ui.LightPalette.Bg.B != 0xF6 {
		t.Fatalf("Light Bg mismatch: %+v", ui.LightPalette.Bg)
	}
	if ep := ui.PlatformColor(domain.PlatformEpic); ep.R != 0x2F || ep.G != 0x2F || ep.B != 0x2F {
		t.Fatalf("Epic platform color mismatch: %+v", ep)
	}
}

func TestCalculateGridMetricsMatchesAvalonia(t *testing.T) {
	// 1000x680 viewport with default 224 card width:
	// cols = floor(1000/224) = 4, coverH = 224*1.45 = 324.8, slotH = 344.8
	// rows = floor(680/344.8) = 1, remainder = 335.2 > 8 -> renderCount = 4 + 4 = 8
	m := ui.CalculateGridMetrics(1000, 680, ui.DefCardSize)
	if m.Columns != 4 || m.Rows != 1 || m.PageSize != 4 || m.RenderCount != 8 {
		t.Fatalf("unexpected grid metrics: %+v", m)
	}

	// Narrow 500x700 viewport with clamped 160 card width:
	// cols = floor(500/160) = 3, coverH = 232, slotH = 252, rows = floor(700/252) = 2, pageSize = 6
	m2 := ui.CalculateGridMetrics(500, 700, 120) // clamped to 160
	if m2.CardWidth != ui.MinCardSize || m2.Columns != 3 || m2.Rows != 2 || m2.PageSize != 6 {
		t.Fatalf("unexpected compact grid metrics: %+v", m2)
	}

	if ui.ListPageSizeFromHeight(1000) < 7 {
		t.Fatalf("expected >= 7 list items for 1000dp height, got %d", ui.ListPageSizeFromHeight(1000))
	}

	if ui.ResolveLayoutTier(780) != ui.TierCompact || ui.ResolveLayoutTier(900) != ui.TierMedium || ui.ResolveLayoutTier(1280) != ui.TierWide {
		t.Fatal("unexpected responsive layout tier classification")
	}
}
