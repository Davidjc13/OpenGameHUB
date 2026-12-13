package ui

import (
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

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/console"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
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
	if a.services != nil && a.services.Media != nil {
		a.services.Media.Start()
	}
	if w != nil {
		a.console.pendingWinMode = app.Fullscreen
		a.console.hasPendingMode = true
	}
	a.logInfof("entered Console Mode (%d games)", len(a.console.games))

	if a.services != nil && a.services.Settings != nil && a.services.Presence != nil {
		if appID := a.services.Settings.Current().DiscordApplicationId; appID != "" {
			go a.services.Presence.SetActivity("OpenGameHUB", "Console Mode", appID)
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
	if a.services != nil && a.services.Media != nil {
		a.services.Media.Stop()
	}
	if w != nil {
		a.console.pendingWinMode = app.Windowed
		a.console.hasPendingMode = true
	}
	a.pruneCoverOpsLocked()
	go a.releasePostSyncMemory()
	a.logInfof("exited Console Mode")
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

func (a *App) mediaController() application.MediaController {
	if a.services == nil {
		return nil
	}
	return a.services.Media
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

	mediaCtrl := a.mediaController()
	for _, act := range mediaActs {
		switch act {
		case input.MediaTogglePlay:
			if mediaCtrl != nil {
				go mediaCtrl.TogglePlayPause()
			}
		case input.MediaSkipPrev:
			if mediaCtrl != nil {
				go mediaCtrl.Previous()
			}
		case input.MediaSkipNext:
			if mediaCtrl != nil {
				go mediaCtrl.Next()
			}
		case input.MediaVolumeUp:
			if mediaCtrl != nil {
				go mediaCtrl.BumpVolume(2)
			}
		case input.MediaVolumeDown:
			if mediaCtrl != nil {
				go mediaCtrl.BumpVolume(-2)
			}
		case input.MediaMute:
			if mediaCtrl != nil {
				go mediaCtrl.ToggleMute()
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

	mediaCtrl := a.mediaController()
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
		if mediaCtrl != nil {
			go mediaCtrl.TogglePlayPause()
		}
	case console.EffectMediaNext:
		if mediaCtrl != nil {
			go mediaCtrl.Next()
		}
	case console.EffectMediaPrevious:
		if mediaCtrl != nil {
			go mediaCtrl.Previous()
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

	mediaCtrl := a.mediaController()
	if a.console.mediaGuide.IsGuideOpen {
		switch ke.Name {
		case key.NameEscape:
			a.console.mediaGuide.Reset()
		case key.NameLeftArrow:
			if mediaCtrl != nil {
				go mediaCtrl.Previous()
			}
		case key.NameRightArrow:
			if mediaCtrl != nil {
				go mediaCtrl.Next()
			}
		case key.NameUpArrow:
			if mediaCtrl != nil {
				go mediaCtrl.BumpVolume(2)
			}
		case key.NameDownArrow:
			if mediaCtrl != nil {
				go mediaCtrl.BumpVolume(-2)
			}
		case key.NameSpace, key.NameReturn, key.NameEnter:
			if mediaCtrl != nil {
				go mediaCtrl.TogglePlayPause()
			}
		case "M", "V":
			if mediaCtrl != nil {
				go mediaCtrl.ToggleMute()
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
		if !a.console.kbOpen && mediaCtrl != nil {
			go mediaCtrl.ToggleMute()
		}
	case "+", "=":
		if !a.console.kbOpen && mediaCtrl != nil {
			go mediaCtrl.BumpVolume(4)
		}
	case "-":
		if !a.console.kbOpen && mediaCtrl != nil {
			go mediaCtrl.BumpVolume(-4)
		}
	}
	return true
}

func (a *App) handleConsoleEventsLocked(gtx layout.Context, w *app.Window) {
	mediaCtrl := a.mediaController()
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
	if a.console.btnMediaPrev.Clicked(gtx) && mediaCtrl != nil {
		go mediaCtrl.Previous()
	}
	if a.console.btnMediaToggle.Clicked(gtx) && mediaCtrl != nil {
		go mediaCtrl.TogglePlayPause()
	}
	if a.console.btnMediaNext.Clicked(gtx) && mediaCtrl != nil {
		go mediaCtrl.Next()
	}
	if a.console.btnVolDown.Clicked(gtx) && mediaCtrl != nil {
		go mediaCtrl.BumpVolume(-4)
	}
	if a.console.btnVolUp.Clicked(gtx) && mediaCtrl != nil {
		go mediaCtrl.BumpVolume(4)
	}
	if a.console.btnMute.Clicked(gtx) && mediaCtrl != nil {
		go mediaCtrl.ToggleMute()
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
	start, end := ConsoleCarouselWindow(a.console.nav.GameIndex, len(a.console.games), slots)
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
	slots := ConsoleCarouselSlotsForWidth(vpW-float64(padH)*2, compact)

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

	var mediaSnap application.MediaSnapshot
	if mediaCtrl := a.mediaController(); mediaCtrl != nil {
		mediaSnap = mediaCtrl.Snapshot()
	}

	// Base dark background + low-RAM 96px cinema Hero Backdrop + 4-stop vertical scrim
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
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleTopBar(gtx, nav, search, compact)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Bottom: gapSection}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.layoutConsoleHero(gtx, nav, focused, compact)
							})
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: gapSection}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConsoleCategories(gtx, nav, cats)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: gapSection}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConsoleCarousel(gtx, w, nav, games, slots, compact)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConsoleHintsBar(gtx, usingPad, kbOpen)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleFooterDock(gtx, nav, mediaSnap, charging, chargeProg, len(games))
					}),
				)
			})
		}),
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
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !guideOpen {
				return layout.Dimensions{}
			}
			return a.layoutConsoleMediaGuide(gtx, mediaSnap)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if !kbOpen {
				return layout.Dimensions{}
			}
			return a.layoutConsoleOSK(gtx, search, compact)
		}),
	)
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
