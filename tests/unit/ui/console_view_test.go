package ui_test

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
	"github.com/Davidjc13/OpenGameHUB/internal/ui"
)

func TestConsoleCarouselWindowBounds(t *testing.T) {
	s, e := ui.ConsoleCarouselWindow(0, 50, 7)
	if s != 0 || e != 7 {
		t.Fatalf("expected [0,7), got [%d,%d)", s, e)
	}
	s, e = ui.ConsoleCarouselWindow(25, 50, 7)
	if s != 22 || e != 29 {
		t.Fatalf("expected [22,29), got [%d,%d)", s, e)
	}
	s, e = ui.ConsoleCarouselWindow(49, 50, 7)
	if s != 43 || e != 50 {
		t.Fatalf("expected [43,50), got [%d,%d)", s, e)
	}
	s, e = ui.ConsoleCarouselWindow(1, 3, 7)
	if s != 0 || e != 3 {
		t.Fatalf("expected [0,3), got [%d,%d)", s, e)
	}
}

func TestConsoleModeEnterNavigateAndExit(t *testing.T) {
	a := ui.NewApp(nil)
	a.SetGames([]domain.UnifiedGame{
		{Id: "g1", Title: "Alpha", Platform: domain.PlatformSteam, IsInstalled: true},
		{Id: "g2", Title: "Beta", Platform: domain.PlatformEpic},
		{Id: "g3", Title: "Gamma", Platform: domain.PlatformGog},
	})

	a.EnterConsoleMode()
	if !a.ConsoleActive() || len(a.ConsoleGames()) != 3 {
		t.Fatalf("expected console active with 3 games, got active=%v len=%d", a.ConsoleActive(), len(a.ConsoleGames()))
	}

	a.ApplyConsoleInput(input.InputMoveRight)
	if a.ConsoleGameIndex() != 1 {
		t.Fatalf("expected GameIndex=1, got %d", a.ConsoleGameIndex())
	}

	// Switch to Installed category -> only 1 game
	a.ApplyConsoleInput(input.InputNextCategory)
	games := a.ConsoleGames()
	if len(games) != 1 || games[0].Id != "g1" {
		t.Fatalf("expected 1 installed game g1, got %+v", games)
	}

	// Back exits Console Mode
	a.ApplyConsoleInput(input.InputBack)
	if a.ConsoleActive() {
		t.Fatal("expected Console Mode to exit on InputBack")
	}
}

func TestConsoleCarouselSymmetry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		vpW     float64
		compact bool
		padH    float64
	}{
		{"720p-compact", 1280, true, 28},
		{"1080p-normal", 1920, false, 48},
		{"1440p-normal", 2560, false, 48},
	} {
		usableW := tc.vpW - 2*tc.padH
		slots := ui.ConsoleCarouselSlotsForWidth(usableW, tc.compact)
		if slots < 3 || slots%2 == 0 {
			t.Fatalf("%s: expected odd slots >= 3, got %d", tc.name, slots)
		}
		tileW, selW, gap := 168, 214, 18
		if tc.compact {
			tileW, selW, gap = 140, 178, 14
		}
		rowW := selW + (slots-1)*tileW + (slots-1)*gap
		leftPad := ui.ConsoleCarouselLeftPad(int(usableW), rowW)
		rightPad := int(usableW) - rowW - leftPad
		if diff := leftPad - rightPad; diff < -1 || diff > 1 {
			t.Fatalf("%s: asymmetric carousel margins left=%d right=%d (usable=%d row=%d)", tc.name, leftPad, rightPad, int(usableW), rowW)
		}
	}
}
