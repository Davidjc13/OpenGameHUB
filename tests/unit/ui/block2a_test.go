package ui_test

import (
	"testing"

	"gioui.org/io/key"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/ui"
)

func TestThemeAndFontScale(t *testing.T) {
	dark := ui.ResolvePalette(domain.ThemeDark)
	light := ui.ResolvePalette(domain.ThemeLight)
	if dark.IsLight || !light.IsLight {
		t.Fatalf("unexpected theme resolution: dark=%v light=%v", dark.IsLight, light.IsLight)
	}
	if ui.FontScaleMultiplier(domain.FontScaleExtraSmall) >= ui.FontScaleMultiplier(domain.FontScaleNormal) {
		t.Errorf("expected ExtraSmall < Normal")
	}
	if ui.FontScaleMultiplier(domain.FontScaleExtraLarge) <= ui.FontScaleMultiplier(domain.FontScaleNormal) {
		t.Errorf("expected ExtraLarge > Normal")
	}
	wNone, hNone := ui.CoverThumbDimensions(domain.CoverQualityNone)
	if wNone != 0 || hNone != 0 {
		t.Errorf("expected 0x0 for CoverQualityNone")
	}
	wLow, _ := ui.CoverThumbDimensions(domain.CoverQualityLow)
	wHigh, _ := ui.CoverThumbDimensions(domain.CoverQualityHigh)
	if wLow >= wHigh {
		t.Errorf("expected Low thumb < High thumb")
	}
}

func TestMatchHotkeyAndDismiss(t *testing.T) {
	idle := ui.HotkeyContext{}
	cases := []struct {
		name key.Name
		mods key.Modifiers
		ctx  ui.HotkeyContext
		want ui.LibraryHotkey
	}{
		{"F", key.ModCtrl, idle, ui.HotkeyFocusSearch},
		{"R", key.ModCtrl, idle, ui.HotkeyRefreshLibrary},
		{"N", key.ModCtrl, idle, ui.HotkeyAddCustomGame},
		{"D", key.ModCtrl, idle, ui.HotkeyToggleFavorite},
		{"1", key.ModCtrl, idle, ui.HotkeySetGridView},
		{"2", key.ModCtrl, idle, ui.HotkeySetListView},
		{",", key.ModCtrl, idle, ui.HotkeyOpenSettings},
		{key.NameF5, 0, idle, ui.HotkeyRefreshLibrary},
		{key.NamePageUp, 0, idle, ui.HotkeyPreviousPage},
		{key.NamePageDown, 0, idle, ui.HotkeyNextPage},
		{key.NameReturn, 0, idle, ui.HotkeyLaunchSelected},
		{key.NamePageDown, 0, ui.HotkeyContext{SearchFocused: true}, ui.HotkeyNone},
		{key.NameEscape, 0, ui.HotkeyContext{PopupOpen: true}, ui.HotkeyDismiss},
		{"F", key.ModCtrl, ui.HotkeyContext{PopupOpen: true}, ui.HotkeyNone},
	}

	for _, tc := range cases {
		if got := ui.MatchHotkey(tc.name, tc.mods, tc.ctx); got != tc.want {
			t.Errorf("MatchHotkey(%v, %v, %+v) = %v, want %v", tc.name, tc.mods, tc.ctx, got, tc.want)
		}
	}

	if ui.ResolveDismiss(false, true, true) != ui.DismissClearSearch {
		t.Errorf("expected search cleared before detail closed")
	}
	if ui.ResolveDismiss(false, false, true) != ui.DismissCloseDetail {
		t.Errorf("expected detail closed when search empty")
	}
}
