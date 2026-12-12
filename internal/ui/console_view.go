package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/console"
	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
	"github.com/Davidjc13/OpenGameHUB/internal/logging"
	"github.com/Davidjc13/OpenGameHUB/internal/media"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

const (
	consoleMaxCategories   = 16
	consoleMaxCarouselSlot = 11
	consoleCarouselSlots   = 7
)

type consoleState struct {
	active              bool
	hasPendingMode      bool
	pendingWinMode      app.WindowMode
	nav                 console.NavigationState
	categories          []console.Category
	games               []domain.UnifiedGame
	search              string
	kb                  *console.OnScreenKeyboard
	kbOpen              bool
	mediaGuide          input.MediaGuideInput
	padRepeat           input.RepeatState
	usingGamepad        bool
	visibleCarouselSlot int

	// Tiny 96x144 cached hero backdrop (zero GPU blur cost, ~55 KB RGBA)
	heroBackdropID      string
	heroBackdropOp      paint.ImageOp
	heroBackdropReady   bool
	heroBackdropLoading string

	// Interactive widgets (mouse + touch alongside gamepad/keyboard)
	btnSearch      widget.Clickable
	btnExit        widget.Clickable
	btnPlay        widget.Clickable
	btnFav         widget.Clickable
	btnMediaPill   widget.Clickable
	btnMediaPrev   widget.Clickable
	btnMediaToggle widget.Clickable
	btnMediaNext   widget.Clickable
	btnVolDown     widget.Clickable
	btnVolUp       widget.Clickable
	btnMute        widget.Clickable
	btnGuideClose  widget.Clickable
	catBtns        [consoleMaxCategories]widget.Clickable
	carouselBtns   [consoleMaxCarouselSlot]widget.Clickable
	kbBtns         [5][12]widget.Clickable
}

func (a *App) initConsoleState() {
	a.console.kb = console.NewOnScreenKeyboard(
		i18n.T("ConsoleKeyboardSpace"),
		i18n.T("ConsoleKeyboardBackspace"),
		i18n.T("ConsoleKeyboardDone"),
	)
	a.console.nav = console.NavigationState{Menu: console.RegionGames}
	a.console.visibleCarouselSlot = consoleCarouselSlots
}

func (a *App) enterConsoleModeLocked(w *app.Window) {
	if a.console.active {
		return
	}
	a.console.active = true
	a.activeModal = modalNone
	a.console.kbOpen = false
	a.console.mediaGuide.Reset()
	a.console.padRepeat.Reset()
	a.console.nav = console.NavigationState{Menu: console.RegionGames}
	a.console.kb.Rebuild(
		i18n.T("ConsoleKeyboardSpace"),
		i18n.T("ConsoleKeyboardBackspace"),
		i18n.T("ConsoleKeyboardDone"),
	)
	a.rebuildConsoleCatalogLocked()

	if a.padPoller != nil {
		a.padPoller.SetInteractive(true)
	}
	if a.mediaCtrl != nil {
		a.mediaCtrl.Start()
	}
	if w != nil {
		a.console.pendingWinMode = app.Fullscreen
		a.console.hasPendingMode = true
	}
	logging.Infof("entered Console Mode (%d games)", len(a.console.games))

	if a.svc != nil && a.svc.Settings != nil {
		if appID := a.svc.Settings.Current().DiscordApplicationId; appID != "" {
			go a.discordIPC.Publish(appID, &winapi.DiscordActivity{
				Details: "OpenGameHUB",
				State:   "Console Mode",
			})
		}
	}
}

func (a *App) exitConsoleModeLocked(w *app.Window) {
	if !a.console.active {
		return
	}
	a.console.active = false
	a.console.kbOpen = false
	a.console.mediaGuide.Reset()
	a.console.padRepeat.Reset()
	a.console.heroBackdropID = ""
	a.console.heroBackdropOp = paint.ImageOp{}
	a.console.heroBackdropReady = false
	a.console.heroBackdropLoading = ""
	if a.padPoller != nil {
		a.padPoller.SetInteractive(false)
	}
	if a.mediaCtrl != nil {
		a.mediaCtrl.Stop()
	}
	if w != nil {
		a.console.pendingWinMode = app.Windowed
		a.console.hasPendingMode = true
	}
	a.pruneCoverOpsLocked()
	if a.svc != nil {
		go a.svc.ReleasePostSyncMemory()
	}
	logging.Infof("exited Console Mode")
}

// flushPendingWindowMode applies Fullscreen/Windowed mode changes outside FrameEvent
// and outside a.mu so Gio's Win32 message loop can never deadlock on WM_SIZE/FrameEvent.
func (a *App) flushPendingWindowMode(w *app.Window) {
	a.mu.Lock()
	if !a.console.hasPendingMode {
		a.mu.Unlock()
		return
	}
	mode := a.console.pendingWinMode
	a.console.hasPendingMode = false
	a.mu.Unlock()

	if w != nil {
		if mode == app.Windowed {
			go w.Option(app.Windowed.Option(), app.Size(unit.Dp(1280), unit.Dp(800)))
		} else {
			go w.Option(mode.Option())
		}
	}
}

func (a *App) rebuildConsoleCatalogLocked() {
	a.console.categories = console.BuildCategories(a.allGames)
	if len(a.console.categories) == 0 {
		a.console.nav.CategoryIndex = 0
		a.console.games = nil
		a.console.nav.GameIndex = 0
		return
	}
	if a.console.nav.CategoryIndex < 0 || a.console.nav.CategoryIndex >= len(a.console.categories) {
		a.console.nav.CategoryIndex = 0
	}
	cat := a.console.categories[a.console.nav.CategoryIndex]
	a.console.games = console.FilterGames(a.allGames, cat, a.console.search)
	if len(a.console.games) == 0 {
		a.console.nav.GameIndex = 0
	} else if a.console.nav.GameIndex >= len(a.console.games) {
		a.console.nav.GameIndex = len(a.console.games) - 1
	} else if a.console.nav.GameIndex < 0 {
		a.console.nav.GameIndex = 0
	}
	a.pruneConsoleCoverOpsLocked()
}

func (a *App) pruneConsoleCoverOpsLocked() {
	if !a.console.active || len(a.imageOps) == 0 {
		return
	}
	slots := a.console.visibleCarouselSlot
	if slots < consoleCarouselSlots {
		slots = consoleCarouselSlots
	}
	start, end := consoleCarouselWindow(a.console.nav.GameIndex, len(a.console.games), slots+2)
	keep := make(map[string]struct{}, end-start)
	for i := start; i < end; i++ {
		keep[a.console.games[i].Id] = struct{}{}
	}
	for id := range a.imageOps {
		if _, ok := keep[id]; !ok {
			delete(a.imageOps, id)
		}
	}
}

func consoleCarouselWindow(focused, total, slots int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	if total <= slots {
		return 0, total
	}
	half := slots / 2
	start := focused - half
	if start < 0 {
		start = 0
	}
	end := start + slots
	if end > total {
		end = total
		start = end - slots
		if start < 0 {
			start = 0
		}
	}
	return start, end
}

func consoleCarouselSlotsForWidth(vpW float64, compact bool) int {
	tileW := 168.0
	selW := 214.0
	gap := 18.0
	if compact {
		tileW = 140.0
		selW = 178.0
		gap = 14.0
	}
	if vpW <= selW+40 {
		return 1
	}
	availForNeighbors := vpW - selW
	neighbors := int(availForNeighbors / (tileW + gap))
	slots := 1 + neighbors
	if slots%2 == 0 && slots > 1 {
		slots--
	}
	if slots < 3 {
		slots = 3
	}
	if slots > consoleMaxCarouselSlot {
		slots = consoleMaxCarouselSlot
	}
	return slots
}

func (a *App) consoleFocusedGameLocked() *domain.UnifiedGame {
	if len(a.console.games) == 0 {
		return nil
	}
	idx := a.console.nav.GameIndex
	if idx < 0 || idx >= len(a.console.games) {
		idx = 0
	}
	return &a.console.games[idx]
}

// ensureConsoleHeroBackdrop decodes a tiny 96x144 RGBA thumbnail once per focused game
// so upscaling with FilterLinear yields an Avalonia-style blurred cinema backdrop at ~55 KB RAM.
func (a *App) ensureConsoleHeroBackdrop(game domain.UnifiedGame, w *app.Window) (paint.ImageOp, bool) {
	a.mu.Lock()
	if a.console.heroBackdropReady && a.console.heroBackdropID == game.Id {
		op := a.console.heroBackdropOp
		a.mu.Unlock()
		return op, true
	}
	if game.CoverPath == "" || a.console.heroBackdropLoading == game.Id {
		a.mu.Unlock()
		return paint.ImageOp{}, false
	}
	a.console.heroBackdropLoading = game.Id
	coverPath := game.CoverPath
	gameID := game.Id
	a.mu.Unlock()

	go func() {
		img, err := covers.DecodeThumbnail(coverPath, 96, 144)
		a.mu.Lock()
		if a.console.heroBackdropLoading == gameID {
			a.console.heroBackdropLoading = ""
		}
		if err == nil && img != nil && a.console.active {
			imgOp := paint.NewImageOp(img)
			imgOp.Filter = paint.FilterLinear
			a.console.heroBackdropID = gameID
			a.console.heroBackdropOp = imgOp
			a.console.heroBackdropReady = true
		}
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
	}()

	return paint.ImageOp{}, false
}

// handleGamepadFrame runs on the XInputPoller goroutine.
func (a *App) handleGamepadFrame(w *app.Window, prev, cur input.GamepadButtons, elapsed time.Duration) {
	a.mu.Lock()
	if !a.console.active {
		a.mu.Unlock()
		return
	}
	if input.HasGamepadActivity(prev, cur) {
		a.console.usingGamepad = true
	}

	mediaActs, blockNav := a.console.mediaGuide.Process(prev, cur, elapsed)
	var needsInvalidate bool
	if len(mediaActs) > 0 || a.console.mediaGuide.IsCharging {
		needsInvalidate = true
	}

	for _, act := range mediaActs {
		switch act {
		case input.MediaTogglePlay:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.TogglePlayPause()
			}
		case input.MediaSkipPrev:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.Previous()
			}
		case input.MediaSkipNext:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.Next()
			}
		case input.MediaVolumeUp:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.BumpVolume(2)
			}
		case input.MediaVolumeDown:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.BumpVolume(-2)
			}
		case input.MediaMute:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.ToggleMute()
			}
		case input.MediaSearch:
			a.console.kbOpen = !a.console.kbOpen
			if a.console.kbOpen {
				a.console.kb.ResetFocus()
			}
		}
	}

	if !blockNav {
		inputs := input.CollectGamepadInputs(prev, cur, &a.console.padRepeat, elapsed)
		for _, inp := range inputs {
			a.applyConsoleInputLocked(w, inp)
			needsInvalidate = true
		}
	}
	a.mu.Unlock()

	if needsInvalidate && w != nil {
		w.Invalidate()
	}
}

func (a *App) applyConsoleInputLocked(w *app.Window, inp input.ConsoleInput) {
	if a.console.kbOpen {
		switch inp {
		case input.InputBack:
			a.console.kbOpen = false
			return
		case input.InputActivate:
			nextText, closeKB := a.console.kb.Activate(a.console.search)
			if nextText != a.console.search {
				a.console.search = nextText
				a.console.nav.GameIndex = 0
				a.rebuildConsoleCatalogLocked()
			}
			if closeKB {
				a.console.kbOpen = false
			}
			return
		default:
			a.console.kb.Move(inp)
			return
		}
	}

	prevCat := a.console.nav.CategoryIndex
	prevGame := a.console.nav.GameIndex
	nextState, eff := console.Apply(
		a.console.nav,
		inp,
		len(a.console.categories),
		len(a.console.games),
		false,
		true,
	)
	a.console.nav = nextState

	if nextState.CategoryIndex != prevCat {
		a.rebuildConsoleCatalogLocked()
	} else if nextState.GameIndex != prevGame {
		a.pruneConsoleCoverOpsLocked()
	}

	switch eff {
	case console.EffectExit:
		a.exitConsoleModeLocked(w)
	case console.EffectOpenSearch:
		a.console.kbOpen = true
		a.console.kb.ResetFocus()
	case console.EffectClearSearch:
		if a.console.search != "" {
			a.console.search = ""
			a.rebuildConsoleCatalogLocked()
		}
	case console.EffectFavorite:
		if g := a.consoleFocusedGameLocked(); g != nil {
			a.toggleFavoriteLocked(*g)
			a.rebuildConsoleCatalogLocked()
		}
	case console.EffectActivate:
		if g := a.consoleFocusedGameLocked(); g != nil {
			gc := *g
			a.requestLaunchOrInstallLocked(w, gc)
		}
	case console.EffectMediaToggle:
		if a.mediaCtrl != nil {
			go a.mediaCtrl.TogglePlayPause()
		}
	case console.EffectMediaNext:
		if a.mediaCtrl != nil {
			go a.mediaCtrl.Next()
		}
	case console.EffectMediaPrevious:
		if a.mediaCtrl != nil {
			go a.mediaCtrl.Previous()
		}
	}
}

func (a *App) handleConsoleKeyEventLocked(ke key.Event, w *app.Window) bool {
	if !a.console.active {
		return false
	}
	a.console.usingGamepad = false

	if ke.Name == key.NameF11 {
		a.exitConsoleModeLocked(w)
		return true
	}
	if a.activeModal != modalNone {
		if ke.Name == key.NameEscape {
			a.activeModal = modalNone
		}
		return true
	}

	if a.console.mediaGuide.IsGuideOpen {
		switch ke.Name {
		case key.NameEscape:
			a.console.mediaGuide.Reset()
		case key.NameLeftArrow:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.Previous()
			}
		case key.NameRightArrow:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.Next()
			}
		case key.NameUpArrow:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.BumpVolume(2)
			}
		case key.NameDownArrow:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.BumpVolume(-2)
			}
		case key.NameSpace, key.NameReturn, key.NameEnter:
			if a.mediaCtrl != nil {
				go a.mediaCtrl.TogglePlayPause()
			}
		case "M", "V":
			if a.mediaCtrl != nil {
				go a.mediaCtrl.ToggleMute()
			}
		}
		return true
	}

	if ke.Modifiers.Contain(key.ModCtrl) && ke.Name == "F" {
		a.console.kbOpen = !a.console.kbOpen
		if a.console.kbOpen {
			a.console.kb.ResetFocus()
		}
		return true
	}

	switch ke.Name {
	case key.NameLeftArrow:
		a.applyConsoleInputLocked(w, input.InputMoveLeft)
	case key.NameRightArrow:
		a.applyConsoleInputLocked(w, input.InputMoveRight)
	case key.NameUpArrow:
		a.applyConsoleInputLocked(w, input.InputMoveUp)
	case key.NameDownArrow:
		a.applyConsoleInputLocked(w, input.InputMoveDown)
	case key.NameReturn, key.NameEnter:
		a.applyConsoleInputLocked(w, input.InputActivate)
	case key.NameEscape:
		a.applyConsoleInputLocked(w, input.InputBack)
	case key.NameTab:
		if ke.Modifiers.Contain(key.ModShift) {
			a.applyConsoleInputLocked(w, input.InputPreviousCategory)
		} else {
			a.applyConsoleInputLocked(w, input.InputNextCategory)
		}
	case key.NameDeleteBackward:
		if a.console.kbOpen && len(a.console.search) > 0 {
			next, _ := console.ApplyKey(console.Key{Kind: console.KeyBackspace}, a.console.search)
			a.console.search = next
			a.rebuildConsoleCatalogLocked()
		}
	case "Q":
		if !a.console.kbOpen {
			a.applyConsoleInputLocked(w, input.InputPreviousCategory)
		}
	case "E":
		if !a.console.kbOpen {
			a.applyConsoleInputLocked(w, input.InputNextCategory)
		}
	case "F", "Y":
		if !a.console.kbOpen {
			a.applyConsoleInputLocked(w, input.InputFavorite)
		}
	case "M":
		if !a.console.kbOpen {
			a.console.mediaGuide.IsGuideOpen = true
		}
	case "V":
		if !a.console.kbOpen && a.mediaCtrl != nil {
			go a.mediaCtrl.ToggleMute()
		}
	case "+", "=":
		if !a.console.kbOpen && a.mediaCtrl != nil {
			go a.mediaCtrl.BumpVolume(4)
		}
	case "-":
		if !a.console.kbOpen && a.mediaCtrl != nil {
			go a.mediaCtrl.BumpVolume(-4)
		}
	}
	return true
}

func (a *App) handleConsoleEventsLocked(gtx layout.Context, w *app.Window) {
	if a.console.btnExit.Clicked(gtx) {
		a.exitConsoleModeLocked(w)
		return
	}
	if a.console.btnSearch.Clicked(gtx) {
		a.console.kbOpen = !a.console.kbOpen
		if a.console.kbOpen {
			a.console.kb.ResetFocus()
		}
	}
	if a.console.btnMediaPill.Clicked(gtx) {
		a.console.mediaGuide.IsGuideOpen = !a.console.mediaGuide.IsGuideOpen
	}
	if a.console.btnGuideClose.Clicked(gtx) {
		a.console.mediaGuide.Reset()
	}
	if a.console.btnMediaPrev.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.Previous()
	}
	if a.console.btnMediaToggle.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.TogglePlayPause()
	}
	if a.console.btnMediaNext.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.Next()
	}
	if a.console.btnVolDown.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.BumpVolume(-4)
	}
	if a.console.btnVolUp.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.BumpVolume(4)
	}
	if a.console.btnMute.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.ToggleMute()
	}
	if a.console.btnPlay.Clicked(gtx) {
		if g := a.consoleFocusedGameLocked(); g != nil {
			gc := *g
			a.requestLaunchOrInstallLocked(w, gc)
		}
	}
	if a.console.btnFav.Clicked(gtx) {
		if g := a.consoleFocusedGameLocked(); g != nil {
			a.toggleFavoriteLocked(*g)
			a.rebuildConsoleCatalogLocked()
		}
	}

	for i := 0; i < len(a.console.categories) && i < consoleMaxCategories; i++ {
		if a.console.catBtns[i].Clicked(gtx) {
			a.console.nav.CategoryIndex = i
			a.console.nav.GameIndex = 0
			a.console.nav.Menu = console.RegionGames
			a.rebuildConsoleCatalogLocked()
		}
	}

	slots := a.console.visibleCarouselSlot
	if slots < 1 {
		slots = consoleCarouselSlots
	}
	start, end := consoleCarouselWindow(a.console.nav.GameIndex, len(a.console.games), slots)
	for slot := 0; slot < end-start && slot < consoleMaxCarouselSlot; slot++ {
		if a.console.carouselBtns[slot].Clicked(gtx) {
			clickedIdx := start + slot
			if clickedIdx == a.console.nav.GameIndex {
				gc := a.console.games[clickedIdx]
				a.requestLaunchOrInstallLocked(w, gc)
			} else {
				a.console.nav.GameIndex = clickedIdx
				a.console.nav.Menu = console.RegionGames
				a.pruneConsoleCoverOpsLocked()
			}
		}
	}

	if a.console.kbOpen && a.console.kb != nil {
		for r := range a.console.kb.Rows {
			for c := range a.console.kb.Rows[r] {
				if r < 5 && c < 12 && a.console.kbBtns[r][c].Clicked(gtx) {
					a.console.kb.Row = r
					a.console.kb.Column = c
					nextText, closeKB := a.console.kb.Activate(a.console.search)
					if nextText != a.console.search {
						a.console.search = nextText
						a.console.nav.GameIndex = 0
						a.rebuildConsoleCatalogLocked()
					}
					if closeKB {
						a.console.kbOpen = false
					}
				}
			}
		}
	}
}

func (a *App) layoutConsoleMode(gtx layout.Context, w *app.Window) layout.Dimensions {
	pxPerDp := float64(gtx.Metric.PxPerDp)
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	vpW := float64(gtx.Constraints.Max.X) / pxPerDp
	vpH := float64(gtx.Constraints.Max.Y) / pxPerDp
	compact := (vpH / 1080.0) < 0.88
	padH := unit.Dp(48)
	padTop := unit.Dp(32)
	padBot := unit.Dp(28)
	gapSection := unit.Dp(18)
	if compact {
		padH = unit.Dp(28)
		padTop = unit.Dp(18)
		padBot = unit.Dp(18)
		gapSection = unit.Dp(12)
	}
	slots := consoleCarouselSlotsForWidth(vpW-float64(padH)*2, compact)

	a.mu.Lock()
	a.console.visibleCarouselSlot = slots
	nav := a.console.nav
	cats := append([]console.Category(nil), a.console.categories...)
	games := append([]domain.UnifiedGame(nil), a.console.games...)
	search := a.console.search
	kbOpen := a.console.kbOpen
	guideOpen := a.console.mediaGuide.IsGuideOpen
	charging := a.console.mediaGuide.IsCharging
	chargeProg := a.console.mediaGuide.HoldProgress
	usingPad := a.console.usingGamepad
	var focused *domain.UnifiedGame
	if g := a.consoleFocusedGameLocked(); g != nil {
		gc := *g
		focused = &gc
	}
	a.mu.Unlock()

	var mediaSnap media.Snapshot
	if a.mediaCtrl != nil {
		mediaSnap = a.mediaCtrl.Snapshot()
	}

	// Base dark background + low-RAM 96px cinema Hero Backdrop + 4-stop Avalonia vertical scrim
	paint.Fill(gtx.Ops, DarkPalette.Bg)
	if focused != nil {
		if bgOp, ok := a.ensureConsoleHeroBackdrop(*focused, w); ok {
			imgGtx := gtx
			imgGtx.Constraints = layout.Exact(gtx.Constraints.Max)
			widget.Image{Src: bgOp, Fit: widget.Cover}.Layout(imgGtx)
		}
	}
	paintVerticalGradient(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), []gradientStop{
		{Offset: 0.00, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x99}},
		{Offset: 0.45, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xC4}},
		{Offset: 0.78, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xEE}},
		{Offset: 1.00, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xF7}},
	})

	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: padTop, Bottom: padBot, Left: padH, Right: padH}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					// Row 0: Top bar (Wordmark | Search Pill | Exit Pill)
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleTopBar(gtx, nav, search, compact)
					}),
					// Row 1: Hero (bottom-aligned inside flexible upper region)
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Bottom: gapSection}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.layoutConsoleHero(gtx, nav, focused, compact)
							})
						})
					}),
					// Row 2: Wrapping Category Chips
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: gapSection}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConsoleCategories(gtx, nav, cats)
						})
					}),
					// Row 3: Dynamic-width Horizontal Carousel (selected grows upward)
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: gapSection}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConsoleCarousel(gtx, w, nav, games, slots, compact)
						})
					}),
					// Row 4: Dynamic Gamepad / Keyboard Hints Row
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConsoleHintsBar(gtx, usingPad, kbOpen)
						})
					}),
					// Row 5: Bottom-left MediaDock + bottom-right counter & clock
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleFooterDock(gtx, nav, mediaSnap, charging, chargeProg, len(games))
					}),
				)
			})
		}),
		// Floating Volume OSD
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !mediaSnap.OSDVisible || guideOpen {
				return layout.Dimensions{}
			}
			return layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(84), Right: padH}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.layoutConsoleVolumeOSD(gtx, mediaSnap)
				})
			})
		}),
		// Media Guide Overlay (4-column Avalonia card layout)
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !guideOpen {
				return layout.Dimensions{}
			}
			return a.layoutConsoleMediaGuide(gtx, mediaSnap)
		}),
		// On-Screen Keyboard Overlay
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !kbOpen {
				return layout.Dimensions{}
			}
			return a.layoutConsoleOSK(gtx, search, compact)
		}),
	)
}

func (a *App) layoutConsoleTopBar(gtx layout.Context, nav console.NavigationState, search string, compact bool) layout.Dimensions {
	if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	searchH := unit.Dp(48)
	if compact {
		searchH = unit.Dp(40)
	}
	searchText := i18n.T("ConsoleSearchPlaceholder")
	searchCol := DarkPalette.Muted
	if search != "" {
		searchText = search
		searchCol = DarkPalette.Text
	}

	renderBrand := func(gtx layout.Context) layout.Dimensions {
		lbl := material.H5(a.theme, "OpenGameHUB")
		lbl.Color = DarkPalette.Text
		lbl.Font.Weight = font.Bold
		lbl.TextSize = unit.Sp(22)
		if compact {
			lbl.TextSize = unit.Sp(19)
		}
		return lbl.Layout(gtx)
	}
	renderSearch := func(gtx layout.Context, maxW int) layout.Dimensions {
		if maxW < 0 {
			maxW = 0
		}
		hPx := gtx.Dp(searchH)
		r := clampConsoleRadius(hPx/2, maxW, hPx)
		return a.console.btnSearch.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rect(0, 0, maxW, hPx), NW: r, NE: r, SW: r, SE: r}
			bg := color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xCC}
			if a.console.btnSearch.Hovered() {
				bg = color.NRGBA{R: 0x26, G: 0x2D, B: 0x3E, A: 0xEE}
			}
			paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
			borderCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x30}
			borderW := float32(gtx.Dp(1))
			if nav.Menu == console.RegionSearch {
				borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
				borderW = float32(gtx.Dp(2))
			}
			paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())

			// Record content with Min = 0 so icon + text vertically center cleanly inside hPx.
			innerGtx := gtx
			innerGtx.Constraints = layout.Constraints{Max: image.Pt(maxW, hPx)}
			macro := op.Record(gtx.Ops)
			innerDims := layout.Inset{Left: unit.Dp(18), Right: unit.Dp(18)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return DrawIcon(gtx, IconSearch, unit.Dp(16), DarkPalette.Muted)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body1(a.theme, searchText)
						lbl.Color = searchCol
						lbl.TextSize = unit.Sp(14)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
				)
			})
			call := macro.Stop()
			offY := (hPx - innerDims.Size.Y) / 2
			if offY < 0 {
				offY = 0
			}
			st := op.Offset(image.Pt(0, offY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
			return layout.Dimensions{Size: image.Pt(maxW, hPx)}
		})
	}
	renderExit := func(gtx layout.Context) layout.Dimensions {
		return a.consoleRoundPill(gtx, &a.console.btnExit, i18n.T("ExitConsoleMode"), nav.Menu == console.RegionExit, false, unit.Dp(24), unit.Dp(40))
	}

	// On normal/wide viewports, anchor Search to the true geometric center of the screen so it
	// aligns with the centered carousel rather than shifting right due to the wider brand text.
	availW := gtx.Constraints.Max.X
	barH := gtx.Dp(searchH)
	if barH < gtx.Dp(40) {
		barH = gtx.Dp(40)
	}
	sideReserve := gtx.Dp(200)
	if availW >= gtx.Dp(320)+2*sideReserve {
		searchW := gtx.Dp(560)
		if maxCentered := availW - 2*sideReserve; searchW > maxCentered {
			searchW = maxCentered
		}
		barGtx := gtx
		barGtx.Constraints = layout.Exact(image.Pt(availW, barH))
		return layout.Stack{}.Layout(barGtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return renderBrand(gtx)
				})
			}),
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return renderSearch(gtx, searchW)
				})
			}),
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return renderExit(gtx)
				})
			}),
		)
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(renderBrand),
		layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				maxW := gtx.Dp(560)
				if gtx.Constraints.Max.X < maxW {
					maxW = gtx.Constraints.Max.X
				}
				return renderSearch(gtx, maxW)
			})
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
		layout.Rigid(renderExit),
	)
}

func (a *App) layoutConsoleHero(gtx layout.Context, nav console.NavigationState, focused *domain.UnifiedGame, compact bool) layout.Dimensions {
	if focused == nil {
		lbl := material.H5(a.theme, i18n.T("ConsoleEmpty"))
		lbl.Color = DarkPalette.Muted
		return lbl.Layout(gtx)
	}

	g := *focused
	status := i18n.T("NotInstalled")
	actionLabel := i18n.T("Install")
	if g.IsInstalled {
		status = i18n.T("Installed")
		actionLabel = i18n.T("Play")
	}
	meta := status
	if g.PlaytimeMinutes > 0 {
		meta = fmt.Sprintf("%s  ·  %s", status, i18n.T("PlaytimePlayed", g.PlaytimeMinutes/60, g.PlaytimeMinutes%60))
	}
	if len(g.AlternateListings) > 0 {
		meta += fmt.Sprintf("  ·  +%d", len(g.AlternateListings))
	}

	titleSp := unit.Sp(52)
	playW, playH := unit.Dp(220), unit.Dp(60)
	if compact {
		titleSp = unit.Sp(38)
		playW, playH = unit.Dp(180), unit.Dp(50)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Platform kicker badge + meta
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaBadge(gtx, PlatformColor(g.Platform), DarkPalette.TextOnCover, strings.ToUpper(g.Platform.Label()))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body1(a.theme, meta)
						lbl.Color = color.NRGBA{R: 0xC6, G: 0xCF, B: 0xE2, A: 0xFF}
						lbl.TextSize = unit.Sp(15)
						return lbl.Layout(gtx)
					}),
				)
			})
		}),
		// Large Hero Title
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			maxTitleW := gtx.Dp(860)
			if gtx.Constraints.Max.X < maxTitleW {
				maxTitleW = gtx.Constraints.Max.X
			}
			gtx.Constraints.Max.X = maxTitleW
			lbl := material.H2(a.theme, g.Title)
			lbl.Color = DarkPalette.Text
			lbl.Font.Weight = font.Bold
			lbl.TextSize = titleSp
			lbl.MaxLines = 2
			return layout.Inset{Bottom: unit.Dp(18)}.Layout(gtx, lbl.Layout)
		}),
		// Giant Play pill (220x60 / 180x50, Radius 32, widens gracefully for long labels) + Favorite pill
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					minW, hPx := gtx.Dp(playW), gtx.Dp(playH)
					return a.console.btnPlay.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						padX := gtx.Dp(28)
						lblGtx := gtx
						lblGtx.Constraints.Min = image.Point{}
						if lblGtx.Constraints.Max.X > 2*padX {
							lblGtx.Constraints.Max.X -= 2 * padX
						}
						lblGtx.Constraints.Max.Y = hPx
						macro := op.Record(gtx.Ops)
						lbl := material.H6(a.theme, actionLabel)
						lbl.Color = DarkPalette.TextOnCover
						lbl.Font.Weight = font.SemiBold
						lbl.TextSize = unit.Sp(18)
						lbl.MaxLines = 1
						lblDims := lbl.Layout(lblGtx)
						call := macro.Stop()

						wPx := minW
						if needed := lblDims.Size.X + 2*padX; needed > wPx {
							wPx = needed
						}
						if gtx.Constraints.Max.X > 0 && wPx > gtx.Constraints.Max.X {
							wPx = gtx.Constraints.Max.X
						}
						r := clampConsoleRadius(hPx/2, wPx, hPx)
						bg := DarkPalette.Accent
						if a.console.btnPlay.Hovered() {
							bg = DarkPalette.AccentHover
						}
						rr := clip.RRect{Rect: image.Rect(0, 0, wPx, hPx), NW: r, NE: r, SW: r, SE: r}
						paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
						if nav.Menu == console.RegionPlay {
							paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
						}
						centerGtx := gtx
						centerGtx.Constraints = layout.Exact(image.Pt(wPx, hPx))
						layout.Center.Layout(centerGtx, func(gtx layout.Context) layout.Dimensions {
							call.Add(gtx.Ops)
							return lblDims
						})
						return layout.Dimensions{Size: image.Pt(wPx, hPx)}
					})
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					hPx := gtx.Dp(playH)
					r := clampConsoleRadius(hPx/2, hPx, hPx)
					return a.console.btnFav.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(hPx, hPx))
						bg := color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xCC}
						if a.console.btnFav.Hovered() {
							bg = DarkPalette.CardHover
						}
						rr := clip.RRect{Rect: image.Rect(0, 0, hPx, hPx), NW: r, NE: r, SW: r, SE: r}
						paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
						paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x30}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
						icon := IconHeartOutline
						col := DarkPalette.Text
						if g.IsFavorite {
							icon = IconHeart
							col = DarkPalette.Favorite
						}
						layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							return DrawIcon(gtx, icon, unit.Dp(22), col)
						})
						return layout.Dimensions{Size: image.Pt(hPx, hPx)}
					})
				}),
			)
		}),
	)
}

func (a *App) layoutConsoleCategories(gtx layout.Context, nav console.NavigationState, cats []console.Category) layout.Dimensions {
	if len(cats) == 0 {
		return layout.Dimensions{}
	}
	maxW := gtx.Constraints.Max.X
	gapX := gtx.Dp(8)
	gapY := gtx.Dp(8)
	x, y, rowH := 0, 0, 0

	for i, cat := range cats {
		if i >= consoleMaxCategories {
			break
		}
		label := consoleCategoryLabel(cat)
		selected := i == nav.CategoryIndex
		focused := selected && nav.Menu == console.RegionCategories

		macro := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		dims := a.consoleRoundPill(cgtx, &a.console.catBtns[i], label, focused, selected, unit.Dp(20), unit.Dp(36))
		call := macro.Stop()

		if x > 0 && x+dims.Size.X > maxW {
			x = 0
			y += rowH + gapY
			rowH = 0
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		x += dims.Size.X + gapX
		if dims.Size.Y > rowH {
			rowH = dims.Size.Y
		}
	}
	return layout.Dimensions{Size: image.Pt(maxW, y+rowH)}
}

func consoleCategoryLabel(c console.Category) string {
	switch c.Kind {
	case console.CategoryAll:
		return i18n.T("ConsoleAll")
	case console.CategoryInstalled:
		return i18n.T("ConsoleInstalled")
	case console.CategoryFavorites:
		return i18n.T("ConsoleFavorites")
	default:
		return c.Platform.Label()
	}
}

func (a *App) layoutConsoleCarousel(gtx layout.Context, w *app.Window, nav console.NavigationState, games []domain.UnifiedGame, slots int, compact bool) layout.Dimensions {
	selW, selH := gtx.Dp(214), gtx.Dp(321)
	tileW, tileH := gtx.Dp(168), gtx.Dp(252)
	gap := unit.Dp(18)
	if compact {
		selW, selH = gtx.Dp(178), gtx.Dp(267)
		tileW, tileH = gtx.Dp(140), gtx.Dp(210)
		gap = unit.Dp(14)
	}
	if len(games) == 0 {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tileH)}
	}

	start, end := consoleCarouselWindow(nav.GameIndex, len(games), slots)
	var cards []layout.FlexChild
	for idx := start; idx < end; idx++ {
		slot := idx - start
		if slot >= consoleMaxCarouselSlot {
			break
		}
		g := games[idx]
		isFocused := idx == nav.GameIndex
		inGames := nav.Menu == console.RegionGames

		cw, ch := tileW, tileH
		if isFocused {
			cw, ch = selW, selH
		}
		rightGap := gap
		if idx == end-1 {
			rightGap = 0
		}
		cards = append(cards, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: rightGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.console.carouselBtns[slot].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					cardExact := layout.Exact(image.Pt(cw, ch))
					gtx.Constraints = cardExact
					r := clampConsoleRadius(gtx.Dp(16), cw, ch)
					rr := clip.RRect{Rect: image.Rect(0, 0, cw, ch), NW: r, NE: r, SW: r, SE: r}
					st := rr.Push(gtx.Ops)

					paint.FillShape(gtx.Ops, DarkPalette.BgCover, clip.Rect{Max: image.Pt(cw, ch)}.Op())
					if imgOp, ok := a.ensureCoverLoaded(g, w, isFocused); ok {
						imgGtx := gtx
						imgGtx.Constraints = cardExact
						widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(imgGtx)
					} else {
						paint.FillShape(gtx.Ops, PlatformPlaceholderColor(g.Platform, g.IsInstalled), clip.Rect{Max: image.Pt(cw, ch)}.Op())
						centerGtx := gtx
						centerGtx.Constraints = cardExact
						layout.Center.Layout(centerGtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							lbl := material.Caption(a.theme, g.Platform.Label())
							lbl.Color = DarkPalette.Muted
							return lbl.Layout(gtx)
						})
					}

					if !g.IsInstalled {
						paint.FillShape(gtx.Ops, DarkPalette.OverlayDim, clip.Rect{Max: image.Pt(cw, ch)}.Op())
					}

					// Bottom gradient scrim + title
					scrimH := gtx.Dp(86)
					if scrimH > ch {
						scrimH = ch
					}
					paintVerticalGradient(gtx.Ops, image.Rect(0, ch-scrimH, cw, ch), []gradientStop{
						{Offset: 0.0, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x00}},
						{Offset: 1.0, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xEE}},
					})
					swGtx := gtx
					swGtx.Constraints = cardExact
					layout.SW.Layout(swGtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Point{}
						return layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							lbl := material.Body2(a.theme, g.Title)
							lbl.Color = DarkPalette.TextOnCover
							lbl.Font.Weight = font.SemiBold
							lbl.TextSize = unit.Sp(13)
							lbl.MaxLines = 2
							return lbl.Layout(gtx)
						})
					})

					// Circular top-right favorite badge
					if g.IsFavorite {
						neGtx := gtx
						neGtx.Constraints = cardExact
						layout.NE.Layout(neGtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							return layout.Inset{Top: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(28)
								hr := clampConsoleRadius(sz/2, sz, sz)
								paint.FillShape(gtx.Ops, color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xCC}, clip.RRect{
									Rect: image.Rect(0, 0, sz, sz), NW: hr, NE: hr, SW: hr, SE: hr,
								}.Op(gtx.Ops))
								cgtx := gtx
								cgtx.Constraints = layout.Exact(image.Pt(sz, sz))
								return layout.Center.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min = image.Point{}
									return DrawIcon(gtx, IconStar, unit.Dp(14), DarkPalette.Favorite)
								})
							})
						})
					}

					st.Pop()

					// Crisp 3dp white border on focused tile (2dp subtle accent if focus is on another region)
					if isFocused {
						borderCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
						borderW := float32(gtx.Dp(3))
						if !inGames {
							borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x88}
							borderW = float32(gtx.Dp(2))
						}
						paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())
					} else {
						paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x22}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
					}

					return layout.Dimensions{Size: image.Pt(cw, ch)}
				})
			})
		}))
	}

	// Center the carousel row horizontally so left and right outer margins are strictly symmetric.
	availW := gtx.Constraints.Max.X
	rowGtx := gtx
	rowGtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	rowDims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(rowGtx, cards...)
	call := macro.Stop()

	leftPad := consoleCarouselLeftPad(availW, rowDims.Size.X)
	if leftPad > 0 {
		st := op.Offset(image.Pt(leftPad, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	outW := availW
	if rowDims.Size.X > outW {
		outW = rowDims.Size.X
	}
	return layout.Dimensions{Size: image.Pt(outW, rowDims.Size.Y)}
}

func consoleCarouselLeftPad(availW, rowW int) int {
	if availW <= rowW {
		return 0
	}
	return (availW - rowW) / 2
}

func (a *App) layoutConsoleHintsBar(gtx layout.Context, usingGamepad, kbOpen bool) layout.Dimensions {
	type hintSpec struct {
		glyph  string
		label  string
		bg     color.NRGBA
		circle bool
	}
	var specs []hintSpec
	if kbOpen {
		if usingGamepad {
			specs = []hintSpec{
				{"A", i18n.T("ConsoleHintConfirm"), color.NRGBA{R: 0x3E, G: 0xB0, B: 0x48, A: 0xFF}, true},
				{"D-pad", i18n.T("ConsoleHintMove"), color.NRGBA{R: 0x26, G: 0x2D, B: 0x3E, A: 0xEE}, false},
				{"B", i18n.T("ConsoleMediaGuideClose"), color.NRGBA{R: 0xE2, G: 0x4B, B: 0x4A, A: 0xFF}, true},
			}
		} else {
			specs = []hintSpec{
				{"Enter", i18n.T("ConsoleHintConfirm"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
				{"Arrows", i18n.T("ConsoleHintMove"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
				{"Esc", i18n.T("ConsoleMediaGuideClose"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
			}
		}
	} else if usingGamepad {
		specs = []hintSpec{
			{"A", i18n.T("Play"), color.NRGBA{R: 0x3E, G: 0xB0, B: 0x48, A: 0xFF}, true},
			{"Y", i18n.T("ConsoleFavorites"), color.NRGBA{R: 0xF2, G: 0xC1, B: 0x4E, A: 0xFF}, true},
			{"X", i18n.T("ConsoleMediaGuideTitle"), color.NRGBA{R: 0x3D, G: 0x6A, B: 0xF2, A: 0xFF}, true},
			{"LB/RB", i18n.T("ConsoleHintCategories"), color.NRGBA{R: 0x26, G: 0x2D, B: 0x3E, A: 0xEE}, false},
			{"View", i18n.T("ConsoleHintSearch"), color.NRGBA{R: 0x26, G: 0x2D, B: 0x3E, A: 0xEE}, false},
			{"B", i18n.T("ExitConsoleMode"), color.NRGBA{R: 0xE2, G: 0x4B, B: 0x4A, A: 0xFF}, true},
		}
	} else {
		specs = []hintSpec{
			{"Enter", i18n.T("Play"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
			{"Y", i18n.T("ConsoleFavorites"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
			{"Q / E", i18n.T("ConsoleHintCategories"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
			{"M", i18n.T("ConsoleMediaGuideTitle"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
			{"Ctrl+F", i18n.T("ConsoleHintSearch"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
			{"Esc", i18n.T("ExitConsoleMode"), color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xEE}, false},
		}
	}

	children := make([]layout.FlexChild, 0, len(specs)*2)
	for i, sp := range specs {
		s := sp
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s.circle {
						sz := gtx.Dp(22)
						hr := clampConsoleRadius(sz/2, sz, sz)
						paint.FillShape(gtx.Ops, s.bg, clip.RRect{Rect: image.Rect(0, 0, sz, sz), NW: hr, NE: hr, SW: hr, SE: hr}.Op(gtx.Ops))
						cgtx := gtx
						cgtx.Constraints = layout.Exact(image.Pt(sz, sz))
						layout.Center.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							lbl := material.Caption(a.theme, s.glyph)
							lbl.Color = color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xFF}
							if s.glyph == "X" || s.glyph == "B" {
								lbl.Color = DarkPalette.TextOnCover
							}
							lbl.Font.Weight = font.Bold
							lbl.TextSize = unit.Sp(11)
							return lbl.Layout(gtx)
						})
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}
					// Keycap / shoulder pill
					innerGtx := gtx
					innerGtx.Constraints.Min = image.Point{}
					macro := op.Record(gtx.Ops)
					dims := layout.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Caption(a.theme, s.glyph)
						lbl.Color = DarkPalette.Text
						lbl.Font.Weight = font.SemiBold
						lbl.TextSize = unit.Sp(11)
						return lbl.Layout(gtx)
					})
					call := macro.Stop()
					r := clampConsoleRadius(gtx.Dp(6), dims.Size.X, dims.Size.Y)
					rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
					paint.FillShape(gtx.Ops, s.bg, rr.Op(gtx.Ops))
					paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
					call.Add(gtx.Ops)
					return dims
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Caption(a.theme, s.label)
					lbl.Color = color.NRGBA{R: 0xC6, G: 0xCF, B: 0xE2, A: 0xFF}
					lbl.TextSize = unit.Sp(12)
					return lbl.Layout(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// layoutConsoleFooterDock renders Avalonia's bottom-left MediaDock (Radius 18, Prev / blue Play-Pause with hold-X charge arc / Next / Volume / Track)
// plus bottom-right carousel index & clock.
func (a *App) layoutConsoleFooterDock(gtx layout.Context, nav console.NavigationState, m media.Snapshot, charging bool, chargeProg float64, totalGames int) layout.Dimensions {
	if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	trackTitle := m.Title
	if trackTitle == "" {
		trackTitle = i18n.T("ConsoleMediaGuideTitle")
	}
	trackSub := m.Artist
	if trackSub == "" {
		trackSub = m.SourceApp
	}
	volIcon := IconVolume
	volLabel := fmt.Sprintf("%d%%", m.Volume)
	if m.Muted {
		volIcon = IconMute
		volLabel = i18n.T("MediaMuted")
	}
	playIcon := IconPlay
	if m.IsPlaying {
		playIcon = IconPause
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		// Bottom-left MediaDock (clamped max width so it never crowds right counter/clock)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dockMaxW := gtx.Dp(520)
			if maxAllowed := gtx.Constraints.Max.X - gtx.Dp(200); maxAllowed > 0 && dockMaxW > maxAllowed {
				dockMaxW = maxAllowed
			}
			if dockMaxW > gtx.Constraints.Max.X {
				dockMaxW = gtx.Constraints.Max.X
			}
			if dockMaxW < 0 {
				dockMaxW = 0
			}
			dockGtx := gtx
			dockGtx.Constraints.Min = image.Point{}
			dockGtx.Constraints.Max.X = dockMaxW

			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(14)}.Layout(dockGtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.console.btnMediaPrev, IconPrev, color.NRGBA{}, DarkPalette.Text, unit.Dp(32))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					// Circular blue Play/Pause button with hold-X charge ring
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(40)
						hr := clampConsoleRadius(sz/2, sz, sz)
						return a.console.btnMediaToggle.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(sz, sz))
							bg := DarkPalette.Accent
							if a.console.btnMediaToggle.Hovered() {
								bg = DarkPalette.AccentHover
							}
							paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(0, 0, sz, sz), NW: hr, NE: hr, SW: hr, SE: hr}.Op(gtx.Ops))
							layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Point{}
								return DrawIcon(gtx, playIcon, unit.Dp(18), DarkPalette.TextOnCover)
							})
							if charging && chargeProg > 0 {
								cx := float32(sz) / 2
								DrawArcRing(gtx.Ops, cx, cx, cx-float32(gtx.Dp(2)), float32(gtx.Dp(3)), -90, chargeProg*360, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
							}
							return layout.Dimensions{Size: image.Pt(sz, sz)}
						})
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.console.btnMediaNext, IconNext, color.NRGBA{}, DarkPalette.Text, unit.Dp(32))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.console.btnMute, volIcon, color.NRGBA{}, DarkPalette.Muted, unit.Dp(30))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Caption(a.theme, volLabel)
						lbl.Color = DarkPalette.Muted
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					// Clickable track readout opens MediaGuide
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.console.btnMediaPill.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							var rows []layout.FlexChild
							rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(a.theme, truncate(trackTitle, 28))
								lbl.Color = DarkPalette.Text
								lbl.Font.Weight = font.SemiBold
								lbl.TextSize = unit.Sp(12)
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}))
							if trackSub != "" {
								rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.Caption(a.theme, truncate(trackSub, 28))
									lbl.Color = DarkPalette.Muted
									lbl.TextSize = unit.Sp(10)
									lbl.MaxLines = 1
									return lbl.Layout(gtx)
								}))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
						})
					}),
				)
			})
			call := macro.Stop()
			r := clampConsoleRadius(gtx.Dp(18), dims.Size.X, dims.Size.Y)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xCC}, rr.Op(gtx.Ops))
			borderCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x26}
			borderW := float32(gtx.Dp(1))
			if nav.Menu == console.RegionMedia {
				borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
				borderW = float32(gtx.Dp(2))
			}
			paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())
			call.Add(gtx.Ops)
			return dims
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}),
		// Bottom-right game counter + clock
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			meta := time.Now().Format("15:04")
			if totalGames > 0 {
				meta = fmt.Sprintf("%d / %d   ·   %s", nav.GameIndex+1, totalGames, meta)
			}
			lbl := material.Body2(a.theme, meta)
			lbl.Color = DarkPalette.Muted
			lbl.Font.Weight = font.Medium
			lbl.TextSize = unit.Sp(13)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
}

func (a *App) layoutConsoleVolumeOSD(gtx layout.Context, m media.Snapshot) layout.Dimensions {
	icon := IconVolume
	text := fmt.Sprintf("%s  %d%%", m.OSDText, m.Volume)
	if m.Muted {
		icon = IconMute
		text = i18n.T("MediaMuted")
	}
	innerGtx := gtx
	innerGtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(12), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return DrawIcon(gtx, icon, unit.Dp(16), DarkPalette.Accent)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(a.theme, text)
						lbl.Color = DarkPalette.Text
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				wPx, hPx := gtx.Dp(180), gtx.Dp(6)
				fillW := wPx * m.Volume / 100
				if m.Muted || fillW < 0 {
					fillW = 0
				}
				if fillW > wPx {
					fillW = wPx
				}
				trackR := clampConsoleRadius(hPx/2, wPx, hPx)
				paint.FillShape(gtx.Ops, DarkPalette.Border, clip.RRect{Rect: image.Rect(0, 0, wPx, hPx), SE: trackR, SW: trackR, NW: trackR, NE: trackR}.Op(gtx.Ops))
				if fillW > 0 {
					fillR := clampConsoleRadius(hPx/2, fillW, hPx)
					paint.FillShape(gtx.Ops, DarkPalette.Accent, clip.RRect{Rect: image.Rect(0, 0, fillW, hPx), SE: fillR, SW: fillR, NW: fillR, NE: fillR}.Op(gtx.Ops))
				}
				return layout.Dimensions{Size: image.Pt(wPx, hPx)}
			}),
		)
	})
	call := macro.Stop()
	r := clampConsoleRadius(gtx.Dp(14), dims.Size.X, dims.Size.Y)
	rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xEC}, rr.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	call.Add(gtx.Ops)
	return dims
}

// layoutConsoleMediaGuide implements Avalonia's 720dp Radius-24 4-column MediaGuide overlay.
func (a *App) layoutConsoleMediaGuide(gtx layout.Context, m media.Snapshot) layout.Dimensions {
	paint.Fill(gtx.Ops, color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xBB})
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		wPx := gtx.Dp(720)
		if maxW := gtx.Constraints.Max.X - gtx.Dp(48); maxW > 0 && wPx > maxW {
			wPx = maxW
		}
		if wPx < 0 {
			wPx = 0
		}
		gtx.Constraints.Min = image.Pt(wPx, 0)
		gtx.Constraints.Max.X = wPx

		track := m.Title
		if track == "" {
			track = "System Media"
		}
		sub := m.Artist
		if sub == "" {
			sub = m.SourceApp
		}
		toggleTxt := i18n.T("MediaPlay")
		toggleIcon := IconPlay
		if m.IsPlaying {
			toggleTxt = i18n.T("MediaPause")
			toggleIcon = IconPause
		}
		volTxt := fmt.Sprintf("%s: %d%%", i18n.T("MediaVolume"), m.Volume)
		if m.Muted {
			volTxt = i18n.T("MediaMuted")
		}

		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(unit.Dp(26)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				// Header + Close
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							lbl := material.H5(a.theme, i18n.T("ConsoleMediaGuideTitle"))
							lbl.Color = DarkPalette.Text
							lbl.Font.Weight = font.Bold
							return lbl.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consoleRoundPill(gtx, &a.console.btnGuideClose, i18n.T("ConsoleMediaGuideClose"), false, false, unit.Dp(18), unit.Dp(36))
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body1(a.theme, track)
					lbl.Color = DarkPalette.Text
					lbl.Font.Weight = font.SemiBold
					return lbl.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Caption(a.theme, sub)
					lbl.Color = DarkPalette.Muted
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
				// 4-column action cards (Previous, Play/Pause, Next, Mute)
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMediaPrev, IconPrev, i18n.T("MediaPrevious"), false)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMediaToggle, toggleIcon, toggleTxt, true)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMediaNext, IconNext, i18n.T("MediaNext"), false)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMute, IconMute, i18n.T("ConsoleMediaGuideMute"), m.Muted)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
				// Volume bar row
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consoleRoundPill(gtx, &a.console.btnVolDown, "LT -", false, false, unit.Dp(16), unit.Dp(36))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.Caption(a.theme, volTxt)
									lbl.Color = DarkPalette.Muted
									return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									prog := float32(m.Volume) / 100.0
									if m.Muted {
										prog = 0
									}
									return a.avaloniaProgressBar(gtx, unit.Dp(8), prog)
								}),
							)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consoleRoundPill(gtx, &a.console.btnVolUp, "+ RT", false, false, unit.Dp(16), unit.Dp(36))
						}),
					)
				}),
			)
		})
		call := macro.Stop()
		r := clampConsoleRadius(gtx.Dp(24), dims.Size.X, dims.Size.Y)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xF5}, rr.Op(gtx.Ops))
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		call.Add(gtx.Ops)
		return dims
	})
}

func (a *App) consoleMediaGuideCard(gtx layout.Context, click *widget.Clickable, icon IconKind, label string, highlight bool) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := color.NRGBA{R: 0x1B, G: 0x21, B: 0x30, A: 0xFF}
		if highlight {
			bg = DarkPalette.Accent
		} else if click.Hovered() {
			bg = DarkPalette.CardHover
		}
		innerGtx := gtx
		innerGtx.Constraints.Min = image.Point{}
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(16), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return DrawIcon(gtx, icon, unit.Dp(22), DarkPalette.TextOnCover)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(a.theme, label)
					lbl.Color = DarkPalette.TextOnCover
					lbl.Font.Weight = font.Medium
					lbl.TextSize = unit.Sp(13)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
			)
		})
		call := macro.Stop()
		origW, origH := dims.Size.X, dims.Size.Y
		if gtx.Constraints.Max.X > dims.Size.X && gtx.Constraints.Max.X < 10000 {
			dims.Size.X = gtx.Constraints.Max.X
		}
		if minH := gtx.Dp(76); dims.Size.Y < minH {
			dims.Size.Y = minH
		}
		r := clampConsoleRadius(gtx.Dp(14), dims.Size.X, dims.Size.Y)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
		offX := (dims.Size.X - origW) / 2
		offY := (dims.Size.Y - origH) / 2
		if offX > 0 || offY > 0 {
			st := op.Offset(image.Pt(offX, offY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
		} else {
			call.Add(gtx.Ops)
		}
		return dims
	})
}

// layoutConsoleOSK implements Avalonia's MaxWidth-920 Radius-24 On-Screen Keyboard with 56x48 / 140x48 keys.
func (a *App) layoutConsoleOSK(gtx layout.Context, search string, compact bool) layout.Dimensions {
	if a.console.kb == nil {
		return layout.Dimensions{}
	}
	keyW, wideW, keyH := gtx.Dp(56), gtx.Dp(140), gtx.Dp(48)
	if compact {
		keyW, wideW, keyH = gtx.Dp(44), gtx.Dp(110), gtx.Dp(40)
	}

	return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return layout.Inset{Bottom: unit.Dp(36), Left: unit.Dp(24), Right: unit.Dp(24)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			maxW := gtx.Dp(920)
			if gtx.Constraints.Max.X < maxW {
				maxW = gtx.Constraints.Max.X
			}
			gtx.Constraints.Max.X = maxW

			macro := op.Record(gtx.Ops)
			dims := layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				rows := make([]layout.FlexChild, 0, len(a.console.kb.Rows)+1)
				queryTxt := search
				queryCol := DarkPalette.Text
				if queryTxt == "" {
					queryTxt = i18n.T("ConsoleSearchPlaceholder")
					queryCol = DarkPalette.Muted
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						lbl := material.H6(a.theme, queryTxt)
						lbl.Color = queryCol
						lbl.Font.Weight = font.Medium
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					})
				}))
				for rIdx, row := range a.console.kb.Rows {
					r := rIdx
					keys := row
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						cells := make([]layout.FlexChild, 0, len(keys))
						for cIdx, k := range keys {
							c := cIdx
							keyObj := k
							focused := r == a.console.kb.Row && c == a.console.kb.Column
							kw := keyW
							if keyObj.Wide || keyObj.Kind != console.KeyChar {
								kw = wideW
							}
							cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.console.kbBtns[r][c].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints = layout.Exact(image.Pt(kw, keyH))
										bg := color.NRGBA{R: 0x1B, G: 0x21, B: 0x30, A: 0xFF}
										if keyObj.Kind == console.KeyDone {
											bg = DarkPalette.Accent
										} else if focused || a.console.kbBtns[r][c].Hovered() {
											bg = DarkPalette.CardHover
										}
										kr := clampConsoleRadius(gtx.Dp(10), kw, keyH)
										krr := clip.RRect{Rect: image.Rect(0, 0, kw, keyH), NW: kr, NE: kr, SW: kr, SE: kr}
										paint.FillShape(gtx.Ops, bg, krr.Op(gtx.Ops))
										if focused {
											paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, clip.Stroke{Path: krr.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
										}
										layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min = image.Point{}
											lbl := material.Body2(a.theme, keyObj.Label)
											lbl.Color = DarkPalette.TextOnCover
											lbl.Font.Weight = font.SemiBold
											lbl.TextSize = unit.Sp(14)
											lbl.MaxLines = 1
											return lbl.Layout(gtx)
										})
										return layout.Dimensions{Size: image.Pt(kw, keyH)}
									})
								})
							}))
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, cells...)
					}))
				}
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, rows...)
			})
			call := macro.Stop()
			r := clampConsoleRadius(gtx.Dp(24), dims.Size.X, dims.Size.Y)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xF5}, rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
			call.Add(gtx.Ops)
			return dims
		})
	})
}

// clampConsoleRadius prevents Gio clip.RRect corner pinching when radius exceeds half width or half height.
func clampConsoleRadius(r, w, h int) int {
	if r <= 0 || w <= 0 || h <= 0 {
		return 0
	}
	if maxR := w / 2; r > maxR {
		r = maxR
	}
	if maxR := h / 2; r > maxR {
		r = maxR
	}
	return r
}

func (a *App) consoleRoundPill(gtx layout.Context, click *widget.Clickable, label string, focused, selected bool, radius, minH unit.Dp) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xCC}
		if selected {
			bg = DarkPalette.Accent
		} else if click.Hovered() {
			bg = DarkPalette.CardHover
		}
		innerGtx := gtx
		innerGtx.Constraints.Min = image.Point{}
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(a.theme, strings.TrimSpace(label))
			lbl.Color = DarkPalette.TextOnCover
			lbl.Font.Weight = font.SemiBold
			lbl.TextSize = unit.Sp(13)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
		call := macro.Stop()

		origW, origH := dims.Size.X, dims.Size.Y
		minHPx := gtx.Dp(minH)
		if dims.Size.Y < minHPx {
			dims.Size.Y = minHPx
		}
		if dims.Size.X < dims.Size.Y {
			dims.Size.X = dims.Size.Y
		}
		r := clampConsoleRadius(gtx.Dp(radius), dims.Size.X, dims.Size.Y)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
		borderCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x28}
		borderW := float32(gtx.Dp(1))
		if focused {
			borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
			borderW = float32(gtx.Dp(2))
		}
		paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())
		offX := (dims.Size.X - origW) / 2
		offY := (dims.Size.Y - origH) / 2
		if offX > 0 || offY > 0 {
			st := op.Offset(image.Pt(offX, offY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
		} else {
			call.Add(gtx.Ops)
		}
		return dims
	})
}
