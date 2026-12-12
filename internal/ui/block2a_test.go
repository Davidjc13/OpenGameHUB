package ui

import (
	"testing"

	"gioui.org/io/key"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

func TestThemeAndFontScale(t *testing.T) {
	dark := ResolvePalette(domain.ThemeDark)
	light := ResolvePalette(domain.ThemeLight)
	if dark.IsLight || !light.IsLight {
		t.Fatalf("unexpected theme resolution: dark=%v light=%v", dark.IsLight, light.IsLight)
	}
	if FontScaleMultiplier(domain.FontScaleExtraSmall) >= FontScaleMultiplier(domain.FontScaleNormal) {
		t.Errorf("expected ExtraSmall < Normal")
	}
	if FontScaleMultiplier(domain.FontScaleExtraLarge) <= FontScaleMultiplier(domain.FontScaleNormal) {
		t.Errorf("expected ExtraLarge > Normal")
	}
	wNone, hNone := CoverThumbDimensions(domain.CoverQualityNone)
	if wNone != 0 || hNone != 0 {
		t.Errorf("expected 0x0 for CoverQualityNone")
	}
	wLow, _ := CoverThumbDimensions(domain.CoverQualityLow)
	wHigh, _ := CoverThumbDimensions(domain.CoverQualityHigh)
	if wLow >= wHigh {
		t.Errorf("expected Low thumb < High thumb")
	}
}

func TestMatchHotkeyAndDismiss(t *testing.T) {
	idle := HotkeyContext{}
	cases := []struct {
		name key.Name
		mods key.Modifiers
		ctx  HotkeyContext
		want LibraryHotkey
	}{
		{"F", key.ModCtrl, idle, HotkeyFocusSearch},
		{"R", key.ModCtrl, idle, HotkeyRefreshLibrary},
		{"N", key.ModCtrl, idle, HotkeyAddCustomGame},
		{"D", key.ModCtrl, idle, HotkeyToggleFavorite},
		{"1", key.ModCtrl, idle, HotkeySetGridView},
		{"2", key.ModCtrl, idle, HotkeySetListView},
		{",", key.ModCtrl, idle, HotkeyOpenSettings},
		{key.NameF5, 0, idle, HotkeyRefreshLibrary},
		{key.NamePageUp, 0, idle, HotkeyPreviousPage},
		{key.NamePageDown, 0, idle, HotkeyNextPage},
		{key.NameReturn, 0, idle, HotkeyLaunchSelected},
		{key.NamePageDown, 0, HotkeyContext{SearchFocused: true}, HotkeyNone},
		{key.NameEscape, 0, HotkeyContext{PopupOpen: true}, HotkeyDismiss},
		{"F", key.ModCtrl, HotkeyContext{PopupOpen: true}, HotkeyNone},
	}

	for _, tc := range cases {
		if got := MatchHotkey(tc.name, tc.mods, tc.ctx); got != tc.want {
			t.Errorf("MatchHotkey(%v, %v, %+v) = %v, want %v", tc.name, tc.mods, tc.ctx, got, tc.want)
		}
	}

	if ResolveDismiss(false, true, true) != DismissClearSearch {
		t.Errorf("expected search cleared before detail closed")
	}
	if ResolveDismiss(false, false, true) != DismissCloseDetail {
		t.Errorf("expected detail closed when search empty")
	}
}
