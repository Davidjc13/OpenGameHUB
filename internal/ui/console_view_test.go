package ui

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
)

func TestConsoleCarouselWindowBounds(t *testing.T) {
	s, e := consoleCarouselWindow(0, 50, 7)
	if s != 0 || e != 7 {
		t.Fatalf("expected [0,7), got [%d,%d)", s, e)
	}
	s, e = consoleCarouselWindow(25, 50, 7)
	if s != 22 || e != 29 {
		t.Fatalf("expected [22,29), got [%d,%d)", s, e)
	}
	s, e = consoleCarouselWindow(49, 50, 7)
	if s != 43 || e != 50 {
		t.Fatalf("expected [43,50), got [%d,%d)", s, e)
	}
	s, e = consoleCarouselWindow(1, 3, 7)
	if s != 0 || e != 3 {
		t.Fatalf("expected [0,3), got [%d,%d)", s, e)
	}
}

func TestConsoleModeEnterNavigateAndExit(t *testing.T) {
	a := NewApp(nil)
	a.allGames = []domain.UnifiedGame{
		{Id: "g1", Title: "Alpha", Platform: domain.PlatformSteam, IsInstalled: true},
		{Id: "g2", Title: "Beta", Platform: domain.PlatformEpic},
		{Id: "g3", Title: "Gamma", Platform: domain.PlatformGog},
	}

	a.enterConsoleModeLocked(nil)
	if !a.console.active || len(a.console.games) != 3 {
		t.Fatalf("expected console active with 3 games, got active=%v len=%d", a.console.active, len(a.console.games))
	}

	a.applyConsoleInputLocked(nil, input.InputMoveRight)
	if a.console.nav.GameIndex != 1 {
		t.Fatalf("expected GameIndex=1, got %d", a.console.nav.GameIndex)
	}

	// Switch to Installed category -> only 1 game
	a.applyConsoleInputLocked(nil, input.InputNextCategory)
	if len(a.console.games) != 1 || a.console.games[0].Id != "g1" {
		t.Fatalf("expected 1 installed game g1, got %+v", a.console.games)
	}

	// Back exits Console Mode
	a.applyConsoleInputLocked(nil, input.InputBack)
	if a.console.active {
		t.Fatal("expected Console Mode to exit on InputBack")
	}
}
