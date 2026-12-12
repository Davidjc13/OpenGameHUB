package ui

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

func testContext(cs layout.Constraints) layout.Context {
	return layout.Context{
		Ops:         new(op.Ops),
		Constraints: cs,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
}

func TestUninstalledInstallTargets(t *testing.T) {
	multiUninstalled := domain.UnifiedGame{
		Id:          "steam:883710",
		Title:       "Resident Evil 2",
		Platform:    domain.PlatformSteam,
		IsInstalled: false,
		AlternateListings: []domain.UnifiedGame{
			{Id: "steam:dup:883710", Title: "Resident Evil 2", Platform: domain.PlatformSteam, IsInstalled: false},
			{Id: "gamepass:re2", Title: "Resident Evil 2", Platform: domain.PlatformGamePass, IsInstalled: false},
			{Id: "epic:re2", Title: "Resident Evil 2", Platform: domain.PlatformEpic, IsInstalled: true},
		},
	}

	got := uninstalledInstallTargets(multiUninstalled)
	if len(got) != 2 {
		t.Fatalf("expected 2 distinct uninstalled targets, got %d: %+v", len(got), got)
	}
	if got[0].Platform != domain.PlatformSteam || got[1].Platform != domain.PlatformGamePass {
		t.Fatalf("unexpected platforms order: %v, %v", got[0].Platform, got[1].Platform)
	}

	installedPrimary := domain.UnifiedGame{
		Id:          "steam:883710",
		Title:       "Resident Evil 2",
		Platform:    domain.PlatformSteam,
		IsInstalled: true,
		AlternateListings: []domain.UnifiedGame{
			{Id: "gamepass:re2", Title: "Resident Evil 2", Platform: domain.PlatformGamePass, IsInstalled: false},
			{Id: "gog:re2", Title: "Resident Evil 2", Platform: domain.PlatformGog, IsInstalled: true},
		},
	}
	gotInstalled := uninstalledInstallTargets(installedPrimary)
	if len(gotInstalled) != 1 || gotInstalled[0].Platform != domain.PlatformGamePass {
		t.Fatalf("expected only uninstalled Game Pass alternate, got %+v", gotInstalled)
	}
}

func TestRequestLaunchOrInstallOpensStoreChoiceModal(t *testing.T) {
	a := NewApp(nil)
	game := domain.UnifiedGame{
		Id:          "steam:883710",
		Title:       "Resident Evil 2",
		Platform:    domain.PlatformSteam,
		IsInstalled: false,
		AlternateListings: []domain.UnifiedGame{
			{Id: "gamepass:re2", Title: "Resident Evil 2", Platform: domain.PlatformGamePass, IsInstalled: false},
		},
	}

	a.requestLaunchOrInstallLocked(nil, game)

	if a.activeModal != modalStoreChoice {
		t.Fatalf("expected activeModal=modalStoreChoice, got %v", a.activeModal)
	}
	if a.storeChoiceTitle != game.Title {
		t.Fatalf("expected storeChoiceTitle=%q, got %q", game.Title, a.storeChoiceTitle)
	}
	if len(a.storeChoiceGames) != 2 {
		t.Fatalf("expected 2 store choices, got %d", len(a.storeChoiceGames))
	}
	if a.storeChoiceGames[0].Platform != domain.PlatformSteam || a.storeChoiceGames[1].Platform != domain.PlatformGamePass {
		t.Fatalf("unexpected storeChoiceGames: %+v", a.storeChoiceGames)
	}
	if a.statusMsg != "" {
		t.Fatalf("expected no direct launch statusMsg when prompting for store, got %q", a.statusMsg)
	}
}

func TestAlsoOnBadgeLabelDeduplication(t *testing.T) {
	samePlatOnly := domain.UnifiedGame{
		Platform: domain.PlatformSteam,
		AlternateListings: []domain.UnifiedGame{
			{Platform: domain.PlatformSteam},
		},
	}
	if got := alsoOnBadgeLabel(samePlatOnly, true); got != "" {
		t.Fatalf("expected empty badge for same-platform duplicate, got %q", got)
	}

	oneOther := domain.UnifiedGame{
		Platform: domain.PlatformSteam,
		AlternateListings: []domain.UnifiedGame{
			{Platform: domain.PlatformSteam},
			{Platform: domain.PlatformGamePass},
			{Platform: domain.PlatformGamePass},
		},
	}
	if got := alsoOnBadgeLabel(oneOther, true); got != "+Game Pass" {
		t.Fatalf("expected compact +Game Pass, got %q", got)
	}
	if got := alsoOnBadgeLabel(oneOther, false); got != "+Game Pass" {
		t.Fatalf("expected full +Game Pass, got %q", got)
	}

	twoOthers := domain.UnifiedGame{
		Platform: domain.PlatformSteam,
		AlternateListings: []domain.UnifiedGame{
			{Platform: domain.PlatformGamePass},
			{Platform: domain.PlatformEpic},
		},
	}
	if got := alsoOnBadgeLabel(twoOthers, true); got != "+2" {
		t.Fatalf("expected compact +2, got %q", got)
	}
	if got := alsoOnBadgeLabel(twoOthers, false); got != "+Epic, Game Pass" {
		t.Fatalf("expected full +Epic, Game Pass, got %q", got)
	}
}

func TestSquareButtonsAndCornerRadiusClamping(t *testing.T) {
	a := NewApp(nil)
	var click widget.Clickable

	stretched := layout.Constraints{Min: image.Pt(200, 100), Max: image.Pt(300, 200)}
	iconDims := a.avaloniaIconBtn(testContext(stretched), &click, IconHeart, a.pal.SurfaceAlt, a.pal.Favorite, unit.Dp(36))
	if iconDims.Size != image.Pt(36, 36) {
		t.Fatalf("expected exact 36x36 icon button, got %v", iconDims.Size)
	}

	sqDims := a.avaloniaSquareTextBtn(testContext(stretched), &click, "+", color.NRGBA{}, a.pal.Border, a.pal.Text, unit.Dp(28))
	if sqDims.Size != image.Pt(28, 28) {
		t.Fatalf("expected exact 28x28 square text button, got %v", sqDims.Size)
	}

	flexed := layout.Constraints{Min: image.Pt(220, 0), Max: image.Pt(220, 100)}
	primaryDims := a.avaloniaPrimaryBtn(testContext(flexed), &click, "Install")
	if primaryDims.Size.X != 220 || primaryDims.Size.Y < 36 {
		t.Fatalf("expected full-width 220x>=36 primary button, got %v", primaryDims.Size)
	}

	if got := clampCornerRadius(20, 28, 12); got != 6 {
		t.Fatalf("expected clamped radius 6, got %d", got)
	}
}

func TestGridCardAndDetailDrawerLayoutRenderCleanly(t *testing.T) {
	a := NewApp(nil)
	a.coverQuality = domain.CoverQualityNone // avoid spawning cover decode goroutines with nil svc/window
	game := domain.UnifiedGame{
		Id:          "steam:883710",
		Title:       "Resident Evil 2",
		Platform:    domain.PlatformSteam,
		IsInstalled: false,
		IsFavorite:  true,
		AlternateListings: []domain.UnifiedGame{
			{Id: "gamepass:re2", Title: "Resident Evil 2", Platform: domain.PlatformGamePass, IsInstalled: false},
		},
	}
	a.failedImg[game.Id] = true // skip async cover decode in headless unit test

	for _, selected := range []bool{false, true} {
		gtx := testContext(layout.Exact(image.Pt(180, 270)))
		dims := a.layoutGameGridCard(gtx, nil, game, 0, selected, 180, 270)
		if dims.Size != image.Pt(180, 270) {
			t.Fatalf("selected=%v: expected 180x270 grid card, got %v", selected, dims.Size)
		}
	}

	// Render floating detail drawer and store choice modal cleanly.
	drawerGtx := testContext(layout.Constraints{Min: image.Pt(1280, 800), Max: image.Pt(1280, 800)})
	drawerDims := a.layoutFloatingDetailDrawer(drawerGtx, nil, game, nil, nil)
	if drawerDims.Size.X != 1280 || drawerDims.Size.Y != 800 {
		t.Fatalf("expected layout.E container dims 1280x800, got %v", drawerDims.Size)
	}

	a.requestLaunchOrInstallLocked(nil, game)
	modalDims := a.layoutStoreChoiceModal(testContext(layout.Exact(image.Pt(1280, 800))))
	if modalDims.Size != image.Pt(1280, 800) {
		t.Fatalf("expected modal dims 1280x800, got %v", modalDims.Size)
	}
}
