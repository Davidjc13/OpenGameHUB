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
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
	"github.com/Davidjc13/OpenGameHUB/internal/logging"
	"github.com/Davidjc13/OpenGameHUB/internal/media"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

const (
	consoleMaxCategories = 16
	consoleCarouselSlots = 7
)

type consoleState struct {
	active          bool
	hasPendingMode  bool
	pendingWinMode  app.WindowMode
	nav             console.NavigationState
	categories   []console.Category
	games        []domain.UnifiedGame
	search       string
	kb           *console.OnScreenKeyboard
	kbOpen       bool
	mediaGuide   input.MediaGuideInput
	padRepeat    input.RepeatState
	usingGamepad bool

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
	carouselBtns   [consoleCarouselSlots]widget.Clickable
	kbBtns         [5][12]widget.Clickable
}

func (a *App) initConsoleState() {
	a.console.kb = console.NewOnScreenKeyboard(
		i18n.T("ConsoleKeyboardSpace"),
		i18n.T("ConsoleKeyboardBackspace"),
		i18n.T("ConsoleKeyboardDone"),
	)
	a.console.nav = console.NavigationState{Menu: console.RegionGames}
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
	start, end := consoleCarouselWindow(a.console.nav.GameIndex, len(a.console.games), consoleCarouselSlots+2)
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
			a.launchGameFromUI(w, gc)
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
		case "M":
			if a.mediaCtrl != nil {
				go a.mediaCtrl.ToggleMute()
			}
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
	case "F":
		if !a.console.kbOpen {
			a.applyConsoleInputLocked(w, input.InputFavorite)
		}
	case "M":
		if !a.console.kbOpen {
			a.console.mediaGuide.IsGuideOpen = true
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
		go a.mediaCtrl.BumpVolume(-2)
	}
	if a.console.btnVolUp.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.BumpVolume(2)
	}
	if a.console.btnMute.Clicked(gtx) && a.mediaCtrl != nil {
		go a.mediaCtrl.ToggleMute()
	}
	if a.console.btnPlay.Clicked(gtx) {
		if g := a.consoleFocusedGameLocked(); g != nil {
			gc := *g
			a.launchGameFromUI(w, gc)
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

	start, end := consoleCarouselWindow(a.console.nav.GameIndex, len(a.console.games), consoleCarouselSlots)
	for slot := 0; slot < end-start && slot < consoleCarouselSlots; slot++ {
		if a.console.carouselBtns[slot].Clicked(gtx) {
			clickedIdx := start + slot
			if clickedIdx == a.console.nav.GameIndex {
				gc := a.console.games[clickedIdx]
				a.launchGameFromUI(w, gc)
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
	a.mu.Lock()
	nav := a.console.nav
	cats := append([]console.Category(nil), a.console.categories...)
	games := append([]domain.UnifiedGame(nil), a.console.games...)
	search := a.console.search
	kbOpen := a.console.kbOpen
	guideOpen := a.console.mediaGuide.IsGuideOpen
	charging := a.console.mediaGuide.IsCharging
	chargeProg := a.console.mediaGuide.HoldProgress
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

	// Console dark cinema background + subtle platform accent band at top
	bg := color.NRGBA{R: 11, G: 13, B: 20, A: 255}
	paint.Fill(gtx.Ops, bg)
	if focused != nil {
		band := PlatformColor(focused.Platform)
		band.A = 28
		paint.FillShape(gtx.Ops, band, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(260))}.Op())
	}

	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(20), Bottom: unit.Dp(16), Left: unit.Dp(32), Right: unit.Dp(32)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleTopBar(gtx, nav, search, mediaSnap)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleHero(gtx, w, nav, focused)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(14)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleCategories(gtx, nav, cats)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleCarousel(gtx, w, nav, games)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutConsoleHintsBar(gtx, nav, kbOpen, charging, chargeProg)
					}),
				)
			})
		}),
		// Floating Volume OSD
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !mediaSnap.OSDVisible || guideOpen {
				return layout.Dimensions{}
			}
			return layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(72), Right: unit.Dp(32)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.layoutConsoleVolumeOSD(gtx, mediaSnap)
				})
			})
		}),
		// Media Guide Overlay
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !guideOpen {
				return layout.Dimensions{}
			}
			return a.layoutConsoleMediaGuide(gtx, mediaSnap)
		}),
		// On-Screen Keyboard Overlay
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !kbOpen {
				return layout.Dimensions{}
			}
			return a.layoutConsoleOSK(gtx, search)
		}),
	)
}

func (a *App) layoutConsoleTopBar(gtx layout.Context, nav console.NavigationState, search string, m media.Snapshot) layout.Dimensions {
	searchLabel := i18n.T("ConsoleSearchPlaceholder")
	if search != "" {
		searchLabel = "Search: " + search
	}
	mediaLabel := fmt.Sprintf("Media · %d%%", m.Volume)
	if m.Muted {
		mediaLabel = "Media · Muted"
	} else if m.Available && m.Title != "" {
		mediaLabel = fmt.Sprintf("%s · %d%%", truncate(m.Title, 24), m.Volume)
	}
	clock := time.Now().Format("15:04")

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.H6(a.theme, "OpenGameHUB")
			lbl.Color = DarkPalette.Text
			lbl.Font.Weight = font.Bold
			return lbl.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(18)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.consolePillBtn(gtx, &a.console.btnSearch, searchLabel, nav.Menu == console.RegionSearch, false)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.consolePillBtn(gtx, &a.console.btnMediaPill, mediaLabel, nav.Menu == console.RegionMedia, false)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body1(a.theme, clock)
			lbl.Color = DarkPalette.Muted
			lbl.Font.Weight = font.Medium
			return lbl.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.consolePillBtn(gtx, &a.console.btnExit, i18n.T("ExitConsoleMode"), nav.Menu == console.RegionExit, false)
		}),
	)
}

func (a *App) layoutConsoleHero(gtx layout.Context, w *app.Window, nav console.NavigationState, focused *domain.UnifiedGame) layout.Dimensions {
	if focused == nil {
		lbl := material.H6(a.theme, i18n.T("ConsoleEmpty"))
		lbl.Color = DarkPalette.Muted
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	g := *focused
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			pw, ph := gtx.Dp(196), gtx.Dp(262)
			gtx.Constraints = layout.Exact(image.Pt(pw, ph))
			return widget.Border{Color: PlatformColor(g.Platform), Width: unit.Dp(2), CornerRadius: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if imgOp, ok := a.ensureCoverLoaded(g, w, true); ok {
					return widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
				}
				pCol := PlatformColor(g.Platform)
				pCol.A = 70
				paint.FillShape(gtx.Ops, pCol, clip.RRect{Rect: image.Rect(0, 0, pw, ph), SE: 10, SW: 10, NW: 10, NE: 10}.Op(gtx.Ops))
				lbl := material.Body2(a.theme, g.Platform.Label())
				lbl.Color = DarkPalette.Text
				return layout.Center.Layout(gtx, lbl.Layout)
			})
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(28)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			status := "Cloud"
			actionLabel := "Install"
			if g.IsInstalled {
				status = i18n.T("Installed")
				actionLabel = i18n.T("MediaPlay")
			}
			meta := fmt.Sprintf("%s  ·  %s  ·  %.1fh", g.Platform.Label(), status, float64(g.PlaytimeMinutes)/60.0)
			if len(g.AlternateListings) > 0 {
				meta += fmt.Sprintf("  ·  +%d stores", len(g.AlternateListings))
			}
			favLabel := i18n.T("ConsoleFavorites")
			if g.IsFavorite {
				favLabel = "* " + favLabel
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.H4(a.theme, g.Title)
					lbl.Color = DarkPalette.Text
					lbl.Font.Weight = font.Bold
					lbl.MaxLines = 2
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body1(a.theme, meta)
					lbl.Color = DarkPalette.Muted
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consolePillBtn(gtx, &a.console.btnPlay, actionLabel, nav.Menu == console.RegionPlay, true)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consolePillBtn(gtx, &a.console.btnFav, favLabel, false, g.IsFavorite)
						}),
					)
				}),
			)
		}),
	)
}

func (a *App) layoutConsoleCategories(gtx layout.Context, nav console.NavigationState, cats []console.Category) layout.Dimensions {
	var children []layout.FlexChild
	for i, cat := range cats {
		if i >= consoleMaxCategories {
			break
		}
		idx := i
		label := consoleCategoryLabel(cat)
		selected := idx == nav.CategoryIndex
		focused := selected && nav.Menu == console.RegionCategories
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.consolePillBtn(gtx, &a.console.catBtns[idx], label, focused, selected)
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func consoleCategoryLabel(c console.Category) string {
	switch c.Kind {
	case console.CategoryAll:
		return i18n.T("AllGames")
	case console.CategoryInstalled:
		return i18n.T("Installed")
	case console.CategoryFavorites:
		return i18n.T("Favorites")
	default:
		return c.Platform.Label()
	}
}

func (a *App) layoutConsoleCarousel(gtx layout.Context, w *app.Window, nav console.NavigationState, games []domain.UnifiedGame) layout.Dimensions {
	if len(games) == 0 {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(210))}
	}

	start, end := consoleCarouselWindow(nav.GameIndex, len(games), consoleCarouselSlots)
	var cards []layout.FlexChild
	for idx := start; idx < end; idx++ {
		slot := idx - start
		g := games[idx]
		isFocused := idx == nav.GameIndex
		inGames := nav.Menu == console.RegionGames

		cw, ch := gtx.Dp(136), gtx.Dp(182)
		if isFocused {
			cw, ch = gtx.Dp(168), gtx.Dp(224)
		}
		cards = append(cards, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.console.carouselBtns[slot].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					borderCol := DarkPalette.Border
					borderW := unit.Dp(1)
					if isFocused {
						borderCol = DarkPalette.Accent
						if inGames {
							borderW = unit.Dp(3)
						} else {
							borderW = unit.Dp(2)
						}
					}
					gtx.Constraints = layout.Exact(image.Pt(cw, ch))
					return widget.Border{Color: borderCol, Width: borderW, CornerRadius: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Stack{}.Layout(gtx,
							layout.Expanded(func(gtx layout.Context) layout.Dimensions {
								if imgOp, ok := a.ensureCoverLoaded(g, w, false); ok {
									return widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
								}
								pCol := PlatformColor(g.Platform)
								pCol.A = 65
								paint.FillShape(gtx.Ops, pCol, clip.RRect{Rect: image.Rect(0, 0, cw, ch), SE: 10, SW: 10, NW: 10, NE: 10}.Op(gtx.Ops))
								return layout.Dimensions{Size: image.Pt(cw, ch)}
							}),
							layout.Stacked(func(gtx layout.Context) layout.Dimensions {
								return layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									scrim := color.NRGBA{R: 8, G: 10, B: 16, A: 205}
									macro := op.Record(gtx.Ops)
									dims := layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(5), Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										lbl := material.Caption(a.theme, truncate(g.Title, 18))
										lbl.Color = DarkPalette.Text
										lbl.TextSize = unit.Sp(11)
										lbl.MaxLines = 1
										return lbl.Layout(gtx)
									})
									call := macro.Stop()
									paint.FillShape(gtx.Ops, scrim, clip.Rect{Max: image.Pt(cw, dims.Size.Y)}.Op())
									call.Add(gtx.Ops)
									return dims
								})
							}),
						)
					})
				})
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx, cards...)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, fmt.Sprintf("%d / %d", nav.GameIndex+1, len(games)))
			lbl.Color = DarkPalette.Muted
			return lbl.Layout(gtx)
		}),
	)
}

func (a *App) layoutConsoleHintsBar(gtx layout.Context, nav console.NavigationState, kbOpen, charging bool, chargeProg float64) layout.Dimensions {
	hints := fmt.Sprintf("[A / Enter] %s   ·   [Y / F] %s   ·   [LB/RB / Tab] %s   ·   [Hold X / M] %s   ·   [Back] %s   ·   [B / Esc] %s",
		i18n.T("MediaPlay"),
		i18n.T("ConsoleFavorites"),
		i18n.T("ConsoleHintCategories"),
		i18n.T("ConsoleMediaGuideTitle"),
		i18n.T("ConsoleHintSearch"),
		i18n.T("ExitConsoleMode"),
	)
	if kbOpen {
		hints = fmt.Sprintf("[A / Enter] %s   ·   [Arrows / Stick] %s   ·   [B / Esc] %s",
			i18n.T("ConsoleHintConfirm"),
			i18n.T("ConsoleHintMove"),
			i18n.T("ConsoleMediaGuideClose"),
		)
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, hints)
			lbl.Color = DarkPalette.Muted
			return lbl.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !charging {
				return layout.Dimensions{}
			}
			wPx := gtx.Dp(120)
			hPx := gtx.Dp(8)
			fillW := int(float64(wPx) * chargeProg)
			paint.FillShape(gtx.Ops, DarkPalette.Surface, clip.RRect{Rect: image.Rect(0, 0, wPx, hPx), SE: 4, SW: 4, NW: 4, NE: 4}.Op(gtx.Ops))
			if fillW > 0 {
				paint.FillShape(gtx.Ops, DarkPalette.Accent, clip.RRect{Rect: image.Rect(0, 0, fillW, hPx), SE: 4, SW: 4, NW: 4, NE: 4}.Op(gtx.Ops))
			}
			return layout.Dimensions{Size: image.Pt(wPx, hPx)}
		}),
	)
}

func (a *App) layoutConsoleVolumeOSD(gtx layout.Context, m media.Snapshot) layout.Dimensions {
	text := fmt.Sprintf("%s: %d%%", m.OSDText, m.Volume)
	if m.Muted {
		text = i18n.T("MediaMuted")
	}
	return widget.Border{Color: DarkPalette.Accent, Width: unit.Dp(1), CornerRadius: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(a.theme, text)
					lbl.Color = DarkPalette.Text
					lbl.Font.Weight = font.Medium
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					wPx, hPx := gtx.Dp(160), gtx.Dp(6)
					fillW := wPx * m.Volume / 100
					if m.Muted {
						fillW = 0
					}
					paint.FillShape(gtx.Ops, DarkPalette.Border, clip.RRect{Rect: image.Rect(0, 0, wPx, hPx), SE: 3, SW: 3, NW: 3, NE: 3}.Op(gtx.Ops))
					if fillW > 0 {
						paint.FillShape(gtx.Ops, DarkPalette.Accent, clip.RRect{Rect: image.Rect(0, 0, fillW, hPx), SE: 3, SW: 3, NW: 3, NE: 3}.Op(gtx.Ops))
					}
					return layout.Dimensions{Size: image.Pt(wPx, hPx)}
				}),
			)
		})
		call := macro.Stop()
		paint.FillShape(gtx.Ops, color.NRGBA{R: 18, G: 22, B: 34, A: 245}, clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), SE: 10, SW: 10, NW: 10, NE: 10}.Op(gtx.Ops))
		call.Add(gtx.Ops)
		return dims
	})
}

func (a *App) layoutConsoleMediaGuide(gtx layout.Context, m media.Snapshot) layout.Dimensions {
	paint.Fill(gtx.Ops, color.NRGBA{A: 170})
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		wPx, hPx := gtx.Dp(460), gtx.Dp(290)
		gtx.Constraints = layout.Exact(image.Pt(wPx, hPx))
		paint.FillShape(gtx.Ops, color.NRGBA{R: 20, G: 24, B: 38, A: 255}, clip.RRect{Rect: image.Rect(0, 0, wPx, hPx), SE: 14, SW: 14, NW: 14, NE: 14}.Op(gtx.Ops))
		return widget.Border{Color: DarkPalette.Accent, Width: unit.Dp(2), CornerRadius: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(22)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				track := m.Title
				if track == "" {
					track = "System Media"
				}
				sub := m.Artist
				if sub == "" {
					sub = m.SourceApp
				}
				toggleTxt := i18n.T("MediaPlay")
				if m.IsPlaying {
					toggleTxt = i18n.T("MediaPause")
				}
				volTxt := fmt.Sprintf("%s: %d%%", i18n.T("MediaVolume"), m.Volume)
				if m.Muted {
					volTxt = i18n.T("MediaMuted")
				}

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.H6(a.theme, i18n.T("ConsoleMediaGuideTitle"))
						lbl.Color = DarkPalette.Text
						lbl.Font.Weight = font.Bold
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body1(a.theme, track)
						lbl.Color = DarkPalette.Text
						lbl.Font.Weight = font.Medium
						return lbl.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Caption(a.theme, sub)
						lbl.Color = DarkPalette.Muted
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnMediaPrev, "<< "+i18n.T("MediaPrevious"), false, false)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnMediaToggle, toggleTxt, false, true)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnMediaNext, i18n.T("MediaNext")+" >>", false, false)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(16)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnVolDown, "LT -", false, false)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(a.theme, volTxt)
								lbl.Color = DarkPalette.Text
								return layout.Center.Layout(gtx, lbl.Layout)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnVolUp, "+ RT", false, false)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnMute, i18n.T("ConsoleMediaGuideMute"), false, m.Muted)
							}),
						)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.consolePillBtn(gtx, &a.console.btnGuideClose, "[B] "+i18n.T("ConsoleMediaGuideClose"), false, false)
							}),
						)
					}),
				)
			})
		})
	})
}

func (a *App) layoutConsoleOSK(gtx layout.Context, search string) layout.Dimensions {
	if a.console.kb == nil {
		return layout.Dimensions{}
	}
	return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(48), Left: unit.Dp(80), Right: unit.Dp(80)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			macro := op.Record(gtx.Ops)
			dims := widget.Border{Color: DarkPalette.Accent, Width: unit.Dp(2), CornerRadius: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					rows := make([]layout.FlexChild, 0, len(a.console.kb.Rows)+2)
					queryTxt := search
					if queryTxt == "" {
						queryTxt = i18n.T("ConsoleSearchPlaceholder")
					}
					rows = append(rows,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := material.Body1(a.theme, "> "+queryTxt)
							lbl.Color = DarkPalette.Text
							lbl.Font.Weight = font.Medium
							return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, lbl.Layout)
						}),
					)
					for rIdx, row := range a.console.kb.Rows {
						r := rIdx
						keys := row
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							cells := make([]layout.FlexChild, 0, len(keys))
							for cIdx, k := range keys {
								c := cIdx
								keyObj := k
								focused := r == a.console.kb.Row && c == a.console.kb.Column
								cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Right: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return a.consolePillBtn(gtx, &a.console.kbBtns[r][c], keyObj.Label, focused, keyObj.Kind == console.KeyDone)
									})
								}))
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, cells...)
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			})
			call := macro.Stop()
			paint.FillShape(gtx.Ops, color.NRGBA{R: 16, G: 20, B: 32, A: 248}, clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), SE: 12, SW: 12, NW: 12, NE: 12}.Op(gtx.Ops))
			call.Add(gtx.Ops)
			return dims
		})
	})
}

func (a *App) consolePillBtn(gtx layout.Context, click *widget.Clickable, label string, focused, primary bool) layout.Dimensions {
	bg := color.NRGBA{R: 28, G: 34, B: 52, A: 235}
	fg := DarkPalette.Text
	border := DarkPalette.Border
	if primary {
		bg = DarkPalette.Accent
		fg = DarkPalette.Text
		border = DarkPalette.Accent
	}
	if focused {
		border = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		if !primary {
			bg = color.NRGBA{R: 52, G: 66, B: 108, A: 255}
		}
	}
	borderW := unit.Dp(1)
	if focused {
		borderW = unit.Dp(2)
	}
	return widget.Border{Color: border, Width: borderW, CornerRadius: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		btn := material.Button(a.theme, click, strings.TrimSpace(label))
		btn.Background = bg
		btn.Color = fg
		btn.CornerRadius = unit.Dp(8)
		btn.TextSize = ScaledSp(13, a.fontScale)
		btn.Inset = layout.Inset{Top: unit.Dp(7), Bottom: unit.Dp(7), Left: unit.Dp(14), Right: unit.Dp(14)}
		return btn.Layout(gtx)
	})
}
