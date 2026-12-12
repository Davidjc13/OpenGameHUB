package console

import (
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
)

func TestConsoleNavigationFlow(t *testing.T) {
	st := NavigationState{Menu: RegionGames, CategoryIndex: 0, GameIndex: 0}

	// Horizontal moves through games with wrap
	st, eff := Apply(st, input.InputMoveLeft, 4, 3, false, true)
	if eff != EffectNone || st.GameIndex != 2 {
		t.Fatalf("expected wrap to game 2, got %+v eff=%v", st, eff)
	}

	// Next category resets game index
	st, _ = Apply(st, input.InputNextCategory, 4, 3, false, true)
	if st.CategoryIndex != 1 || st.GameIndex != 0 {
		t.Fatalf("expected category 1 game 0, got %+v", st)
	}

	// Move down into Media region, activate toggles media
	st, _ = Apply(st, input.InputMoveDown, 4, 3, false, true)
	if st.Menu != RegionMedia {
		t.Fatalf("expected RegionMedia, got %v", st.Menu)
	}
	_, eff = Apply(st, input.InputActivate, 4, 3, false, true)
	if eff != EffectMediaToggle {
		t.Fatalf("expected EffectMediaToggle, got %v", eff)
	}

	// Back from Games exits Console Mode
	st.Menu = RegionGames
	_, eff = Apply(st, input.InputBack, 4, 3, false, true)
	if eff != EffectExit {
		t.Fatalf("expected EffectExit, got %v", eff)
	}
}

func TestConsoleCatalogBuildAndFilter(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-2 * time.Hour)
	games := []domain.UnifiedGame{
		{Id: "1", Title: "Zelda", Platform: domain.PlatformSteam, IsInstalled: true, LastPlayed: &earlier},
		{Id: "2", Title: "Apex", Platform: domain.PlatformEa, IsFavorite: true, LastPlayed: &now},
		{Id: "3", Title: "Cyberpunk", Platform: domain.PlatformGog},
	}

	cats := BuildCategories(games)
	if len(cats) != 6 { // All, Installed, Favorites, EA, GOG, Steam
		t.Fatalf("expected 6 categories, got %d: %+v", len(cats), cats)
	}

	all := FilterGames(games, Category{Kind: CategoryAll}, "")
	if len(all) != 3 || all[0].Title != "Apex" || all[1].Title != "Zelda" || all[2].Title != "Cyberpunk" {
		t.Fatalf("unexpected sort order: %+v", all)
	}

	favs := FilterGames(games, Category{Kind: CategoryFavorites}, "ap")
	if len(favs) != 1 || favs[0].Id != "2" {
		t.Fatalf("expected filtered favorite Apex, got %+v", favs)
	}
}

func TestOnScreenKeyboard(t *testing.T) {
	kb := NewOnScreenKeyboard("Space", "Back", "Done")
	text := ""
	text, closeKB := kb.Activate(text) // '1'
	if text != "1" || closeKB {
		t.Fatalf("expected '1', got %q close=%v", text, closeKB)
	}
	kb.Move(input.InputMoveDown) // 'Q'
	text, _ = kb.Activate(text)
	if text != "1Q" {
		t.Fatalf("expected '1Q', got %q", text)
	}
	// Jump to bottom row (wrap up twice from row 1 -> row 4)
	kb.Move(input.InputMoveUp)
	kb.Move(input.InputMoveUp)
	// Row 4: Space (0), Back (1), Done (2)
	kb.Move(input.InputMoveRight)
	text, _ = kb.Activate(text)
	if text != "1" {
		t.Fatalf("expected backspace to '1', got %q", text)
	}
	kb.Move(input.InputMoveRight)
	text, closeKB = kb.Activate(text)
	if text != "1" || !closeKB {
		t.Fatalf("expected Done to close keyboard, got %q close=%v", text, closeKB)
	}
}
