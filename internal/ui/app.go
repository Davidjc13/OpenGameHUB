package ui

import (
	"fmt"
	"image/color"
	"os"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
)

const (
	defaultPageSize   = 24
	maxSidebarCols    = 32
	maxStoreChoices   = 12
	maxInstalledProgs = 120
)

var cardSizePresets = []float64{168, 224, 288}

type modalKind int

const (
	modalNone modalKind = iota
	modalSettings
	modalNewCollection
	modalRenameCollection
	modalAddCustomGame
	modalStoreChoice
	modalSteamSetup
	modalOnboarding
)

type RunOptions struct {
	AppVersion         string
	StartConsoleMode   bool
	BenchSeconds       int
	BenchConsoleToggle bool
	ShowMetrics        bool
	OnBenchDone        func()
}

type App struct {
	services   *application.AppServices
	theme      *material.Theme
	pal        ThemePalette
	fontScale  domain.UiFontScale
	appVersion string
	decodeSem  chan struct{}
	padPoller  *input.XInputPoller
	console    consoleState

	mu            sync.Mutex
	rawGames      []domain.UnifiedGame
	allGames      []domain.UnifiedGame // grouped by title
	filtered      []domain.UnifiedGame
	collections   []domain.UserCollection
	memberships   map[string]map[string]struct{} // gameId -> set(collectionId)
	platformCount map[domain.Platform]int
	imageOps      map[string]paint.ImageOp
	loadingImg    map[string]bool
	failedImg     map[string]bool
	refreshing    bool
	statusMsg     string
	memSnap       application.MemorySnapshot
	showDevUI     bool
	activeModal   modalKind

	// Update banner state
	pendingUpdate    *application.ReleaseInfo
	updateBannerOpen bool
	updateInstalling bool

	// Filter / layout / pagination state
	viewKind               domain.LibraryViewKind
	selectedColID          string
	selectedPlat           *domain.Platform
	sortOpt                domain.SortOption
	viewMode               domain.LibraryViewMode
	cardSize               float64
	coverQuality           domain.CoverQualityMode
	page                   int
	currentPageSize        int
	gridMetrics            GridMetrics
	lastViewportW          float64
	lastViewportH          float64
	lastCardSizeForMetrics float64
	lastViewModeForMetrics domain.LibraryViewMode
	selectedGameID         string
	detailOpen             bool
	compactSidebarOpen     bool
	sortDropdownOpen       bool
	cardSizePopoverOpen    bool
	lastCardClickID        string
	lastCardClickAt        time.Time
	lastSearch             string
	favCount               int
	installedCount         int
	colCounts              map[string]int

	// Modal state
	colNameEditor    widget.Editor
	renamingColID    string
	customTitleEd    widget.Editor
	customExeEd      widget.Editor
	installedProgs   []application.InstalledProgram
	storeChoiceTitle string
	storeChoiceGames []domain.UnifiedGame
	onboardingStep   string

	// Settings draft state
	settingsDraft  domain.AppSettings
	settingsStatus string
	steamIDEd      widget.Editor
	steamKeyEd     widget.Editor
	igdbIDEd       widget.Editor
	igdbSecretEd   widget.Editor
	sgdbKeyEd      widget.Editor
	discordAppIDEd widget.Editor
	settingsList   widget.List

	// Main widgets
	searchEditor      widget.Editor
	sidebarList       widget.List
	gridList          widget.List
	detailList        widget.List
	dialogList        widget.List
	cardClicks        []widget.Clickable
	cardPlayClicks    []widget.Clickable
	cardFavClicks     []widget.Clickable
	cardManageClicks  []widget.Clickable
	cardSizeSlider    AvaloniaSlider
	btnCardPreset     [3]widget.Clickable
	popoverSurfaceTag byte
	btnSidebarToggle  widget.Clickable
	btnSearchClear    widget.Clickable
	btnHeaderFav      widget.Clickable
	btnCardSizeToggle widget.Clickable
	btnOverlayDismiss widget.Clickable
	sortOptionBtns    [6]widget.Clickable
	btnAll            widget.Clickable
	btnFav            widget.Clickable
	btnInst           widget.Clickable
	btnNewCol         widget.Clickable
	btnDelCol         widget.Clickable
	btnRenameCol      widget.Clickable
	btnRefresh        widget.Clickable
	btnConsoleMode    widget.Clickable
	btnSettings       widget.Clickable
	btnAddCustom      widget.Clickable
	btnGridView       widget.Clickable
	btnListView       widget.Clickable
	btnCardSmaller    widget.Clickable
	btnCardLarger     widget.Clickable
	btnPrevPage       widget.Clickable
	btnNextPage       widget.Clickable
	btnSort           widget.Clickable
	btnCloseDetail    widget.Clickable
	btnLaunch         widget.Clickable
	btnToggleFav      widget.Clickable
	btnChooseStore    widget.Clickable
	btnOpenFolder     widget.Clickable
	btnChangeCover    widget.Clickable
	btnResetCover     widget.Clickable
	btnDeleteCustom   widget.Clickable
	btnUpdateNow      widget.Clickable
	btnUpdateLater    widget.Clickable
	platBtns          [11]widget.Clickable
	colBtns           [maxSidebarCols]widget.Clickable
	detailColClicks   [maxSidebarCols]widget.Clickable
	storeChoiceBtns   [maxStoreChoices]widget.Clickable
	progPickBtns      [maxInstalledProgs]widget.Clickable

	// Settings & modal buttons
	btnModalCancel      widget.Clickable
	btnModalConfirm     widget.Clickable
	btnBrowseExe        widget.Clickable
	btnSetLang          widget.Clickable
	btnSetTheme         widget.Clickable
	btnSetCoverQ        widget.Clickable
	btnSetFontScale     widget.Clickable
	btnSetStartupRef    widget.Clickable
	btnSetPageSlide     widget.Clickable
	btnOpenSteamWiz     widget.Clickable
	btnDisconnectSteam  widget.Clickable
	btnDetectSteamLocal widget.Clickable
	btnSteamBrowserAuth widget.Clickable
	btnTestSaveSteam    widget.Clickable
	btnConnectEpic      widget.Clickable
	btnDisconnectEpic   widget.Clickable
	btnConnectXbox      widget.Clickable
	btnDisconnectXbox   widget.Clickable
	btnConnectBnet      widget.Clickable
	btnCheckUpdates     widget.Clickable
	btnExportPrefs      widget.Clickable
	btnImportPrefs      widget.Clickable
	btnOpenLogs         widget.Clickable
	btnDevResetConn     widget.Clickable
	btnDevClearDB       widget.Clickable
	btnOnboardDismiss   widget.Clickable
}

func NewApp(services *application.AppServices) *App {
	cur := domain.DefaultAppSettings()
	if services != nil && services.Settings != nil {
		cur = services.Settings.Current()
	}
	i18n.SetLanguage(cur.Language)

	systemLight := services != nil && services.ThemeDetector != nil && services.ThemeDetector.IsSystemLightTheme()
	pal := ResolvePaletteWithSystem(cur.ThemeMode, systemLight)
	th := material.NewTheme()
	// Avoid loading multi-megabyte Windows system fallback fonts into RAM.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	applyThemePalette(th, pal)

	a := &App{
		services:         services,
		theme:            th,
		pal:              pal,
		fontScale:        cur.UiFontScale,
		decodeSem:        make(chan struct{}, 2),
		memberships:      make(map[string]map[string]struct{}),
		platformCount:    make(map[domain.Platform]int),
		colCounts:        make(map[string]int),
		imageOps:         make(map[string]paint.ImageOp, defaultPageSize),
		loadingImg:       make(map[string]bool),
		failedImg:        make(map[string]bool),
		viewKind:         domain.ViewAllGames,
		sortOpt:          domain.SortTitleAsc,
		viewMode:         cur.LibraryViewMode,
		cardSize:         ClampCardSize(cur.GridCardSize),
		coverQuality:     cur.CoverQualityMode,
		currentPageSize:  defaultPageSize,
		gridMetrics:      CalculateGridMetrics(960, 620, ClampCardSize(cur.GridCardSize)),
		cardClicks:       make([]widget.Clickable, defaultPageSize),
		cardPlayClicks:   make([]widget.Clickable, defaultPageSize),
		cardFavClicks:    make([]widget.Clickable, defaultPageSize),
		cardManageClicks: make([]widget.Clickable, defaultPageSize),
		showDevUI:        os.Getenv("OPENGAMEHUB_DEV") == "1",
	}
	a.memSnap = a.captureMemorySnapshot()
	a.cardSizeSlider = NewAvaloniaSlider(MinCardSize, MaxCardSize, 4, a.cardSize, cardSizePresets)
	a.searchEditor.SingleLine = true
	a.searchEditor.Submit = true
	a.colNameEditor.SingleLine = true
	a.colNameEditor.Submit = true
	a.customTitleEd.SingleLine = true
	a.customExeEd.SingleLine = true
	a.steamIDEd.SingleLine = true
	a.steamKeyEd.SingleLine = true
	a.igdbIDEd.SingleLine = true
	a.igdbSecretEd.SingleLine = true
	a.sgdbKeyEd.SingleLine = true
	a.discordAppIDEd.SingleLine = true
	a.sidebarList.Axis = layout.Vertical
	a.gridList.Axis = layout.Vertical
	a.detailList.Axis = layout.Vertical
	a.settingsList.Axis = layout.Vertical
	a.dialogList.Axis = layout.Vertical
	a.initConsoleState()
	return a
}

func (a *App) resolvePalette(mode domain.ThemeMode) ThemePalette {
	systemLight := a.services != nil && a.services.ThemeDetector != nil && a.services.ThemeDetector.IsSystemLightTheme()
	return ResolvePaletteWithSystem(mode, systemLight)
}

func applyThemePalette(th *material.Theme, pal ThemePalette) {
	th.Palette.Bg = pal.Bg
	th.Palette.Fg = pal.Text
	th.Palette.ContrastBg = pal.Accent
	th.Palette.ContrastFg = DarkPalette.Text
}

func (a *App) Run(opts RunOptions) error {
	a.mu.Lock()
	a.appVersion = opts.AppVersion
	if opts.ShowMetrics {
		a.showDevUI = true
	}
	startupRefresh := a.services != nil && a.services.Settings != nil &&
		a.services.Settings.Current().RefreshLibraryOnStartup && opts.BenchSeconds == 0
	a.mu.Unlock()

	w := new(app.Window)
	w.Option(
		app.Title("OpenGameHUB"),
		app.Size(unit.Dp(1280), unit.Dp(800)),
		app.MinSize(unit.Dp(640), unit.Dp(480)),
	)

	stopTicker := make(chan struct{})
	defer close(stopTicker)
	if a.services != nil && a.services.Presence != nil {
		defer a.services.Presence.Close()
	}
	if a.services != nil && a.services.Media != nil {
		a.services.Media.SetOnChange(func() { w.Invalidate() })
		defer a.services.Media.Stop()
	}

	a.padPoller = input.NewXInputPoller(func(prev, cur input.GamepadButtons, elapsed time.Duration) {
		a.handleGamepadFrame(w, prev, cur, elapsed)
	})
	a.padPoller.Start()
	defer a.padPoller.Stop()

	if opts.StartConsoleMode {
		a.mu.Lock()
		a.enterConsoleModeLocked(w)
		a.mu.Unlock()
		a.flushPendingWindowMode(w)
	}

	if startupRefresh {
		a.mu.Lock()
		a.refreshing = true
		a.statusMsg = i18n.T("ScanningLibrary")
		a.mu.Unlock()
		go a.runRefreshAsync(w)
	}

	if opts.AppVersion != "" && !strings.EqualFold(opts.AppVersion, "dev") && opts.BenchSeconds == 0 {
		go a.checkUpdatesInBackground(w, opts.AppVersion)
	}

	if opts.ShowMetrics || opts.BenchSeconds > 0 {
		go func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-stopTicker:
					return
				case <-ticker.C:
					snap := a.captureMemorySnapshot()
					a.mu.Lock()
					a.memSnap = snap
					a.mu.Unlock()
					w.Invalidate()
				}
			}
		}()
	}

	if opts.BenchSeconds > 0 {
		go func() {
			if opts.BenchConsoleToggle {
				time.Sleep(1500 * time.Millisecond)
				a.mu.Lock()
				a.enterConsoleModeLocked(w)
				a.mu.Unlock()
				w.Invalidate()

				time.Sleep(2000 * time.Millisecond)
				a.mu.Lock()
				a.exitConsoleModeLocked(w)
				a.mu.Unlock()
				w.Invalidate()

				time.Sleep(1500 * time.Millisecond)
			} else {
				time.Sleep(time.Duration(opts.BenchSeconds) * time.Second)
			}
			a.releasePostSyncMemory()
			time.Sleep(250 * time.Millisecond)
			snap := a.captureMemorySnapshot()
			a.mu.Lock()
			total := len(a.rawGames)
			loadedCovers := len(a.imageOps)
			a.mu.Unlock()
			fmt.Printf("BENCH_RESULT games=%d loaded_covers=%d private_mb=%.1f working_set_mb=%.1f go_heap_mb=%.1f gc=%d goroutines=%d\n",
				total,
				loadedCovers,
				float64(snap.PrivateBytes)/(1024*1024),
				float64(snap.WorkingSetBytes)/(1024*1024),
				float64(snap.GoHeapAllocBytes)/(1024*1024),
				snap.NumGC,
				snap.NumGoroutines,
			)
			if opts.OnBenchDone != nil {
				opts.OnBenchDone()
			}
			w.Perform(system.ActionClose)
		}()
	}

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.handleKeyEvents(gtx, w)
			a.handleEvents(gtx, w)
			a.layoutRoot(gtx, w)
			e.Frame(gtx.Ops)
			a.flushPendingWindowMode(w)
		}
	}
}

func (a *App) layoutRoot(gtx layout.Context, w *app.Window) layout.Dimensions {
	paint.Fill(gtx.Ops, a.pal.Bg)

	a.mu.Lock()
	consoleActive := a.console.active
	activeModal := a.activeModal
	showDev := a.showDevUI
	mem := a.memSnap
	loadedCovers := len(a.imageOps)
	refreshing := a.refreshing
	ver := a.appVersion
	updateBanner := a.updateBannerOpen && a.pendingUpdate != nil
	updateInstalling := a.updateInstalling
	var pendingTag string
	if a.pendingUpdate != nil {
		pendingTag = a.pendingUpdate.TagName
	}
	var selGame *domain.UnifiedGame
	var selMemberCols map[string]struct{}
	if g := a.selectedGameLocked(); g != nil {
		gc := *g
		selGame = &gc
		selMemberCols = make(map[string]struct{})
		for cid := range a.memberships[gc.Id] {
			selMemberCols[cid] = struct{}{}
		}
	}
	detailOpen := a.detailOpen && selGame != nil
	compactSidebarOpen := a.compactSidebarOpen
	sortDropdownOpen := a.sortDropdownOpen
	cardSizePopoverOpen := a.cardSizePopoverOpen
	cols := append([]domain.UserCollection(nil), a.collections...)
	cardSize := a.cardSize
	gridCols := a.gridMetrics.Columns
	sortOpt := a.sortOpt
	a.mu.Unlock()

	if consoleActive {
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				return a.layoutConsoleMode(gtx, w)
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				if !showDev {
					return layout.Dimensions{}
				}
				return layout.SE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: unit.Dp(12), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.layoutDevMetricsOverlay(gtx, mem, loadedCovers)
					})
				})
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				if activeModal == modalNone {
					return layout.Dimensions{}
				}
				return a.layoutActiveModal(gtx, w, activeModal)
			}),
		)
	}

	pxPerDp := float64(gtx.Metric.PxPerDp)
	if pxPerDp <= 0 {
		pxPerDp = 1
	}
	winW := float64(gtx.Constraints.Max.X) / pxPerDp
	tier := ResolveLayoutTier(int(winW))

	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(16), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild

				// Row 0: Global Header
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.layoutGlobalHeader(gtx, tier, winW, selGame, refreshing, ver)
					})
				}))

				// Row 1: Update Banner
				if updateBanner {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.layoutUpdateBanner(gtx, pendingTag, updateInstalling)
					}))
				}

				// Row 2: Refresh Progress Bar (3dp)
				if refreshing {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaProgressBar(gtx, unit.Dp(3), -1)
						})
					}))
				}

				// Row 3: Body (Sidebar + Main Area) + Floating Overlays
				rows = append(rows, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Stack{}.Layout(gtx,
						layout.Expanded(func(gtx layout.Context) layout.Dimensions {
							var bodyCols []layout.FlexChild
							if tier != TierCompact {
								sideW := unit.Dp(228)
								gapW := unit.Dp(16)
								if tier == TierMedium {
									sideW = unit.Dp(196)
									gapW = unit.Dp(12)
								}
								bodyCols = append(bodyCols,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										wPx := gtx.Dp(sideW)
										gtx.Constraints.Min.X = wPx
										gtx.Constraints.Max.X = wPx
										return a.layoutSidebar(gtx, false)
									}),
									layout.Rigid(layout.Spacer{Width: gapW}.Layout),
								)
							}
							bodyCols = append(bodyCols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return a.layoutMain(gtx, w, tier)
							}))
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, bodyCols...)
						}),
						// Dismiss layer for active popovers / compact sidebar
						layout.Expanded(func(gtx layout.Context) layout.Dimensions {
							if !sortDropdownOpen && !cardSizePopoverOpen && !(tier == TierCompact && compactSidebarOpen) {
								return layout.Dimensions{}
							}
							return a.btnOverlayDismiss.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								if tier == TierCompact && compactSidebarOpen {
									paint.FillShape(gtx.Ops, color.NRGBA{A: 120}, clip.Rect{Max: gtx.Constraints.Max}.Op())
								}
								return layout.Dimensions{Size: gtx.Constraints.Max}
							})
						}),
						// Compact sidebar drawer
						layout.Stacked(func(gtx layout.Context) layout.Dimensions {
							if tier != TierCompact || !compactSidebarOpen {
								return layout.Dimensions{}
							}
							return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								wPx := gtx.Dp(252)
								if wPx > gtx.Constraints.Max.X-gtx.Dp(24) {
									wPx = gtx.Constraints.Max.X - gtx.Dp(24)
								}
								gtx.Constraints.Min.X = wPx
								gtx.Constraints.Max.X = wPx
								return a.layoutSidebar(gtx, true)
							})
						}),
						// Floating Sort Dropdown menu
						layout.Expanded(func(gtx layout.Context) layout.Dimensions {
							if !sortDropdownOpen {
								return layout.Dimensions{}
							}
							return a.layoutSortDropdownOverlay(gtx, tier, sortOpt)
						}),
						// Floating Card Size Slider Popover
						layout.Expanded(func(gtx layout.Context) layout.Dimensions {
							if !cardSizePopoverOpen {
								return layout.Dimensions{}
							}
							return a.layoutCardSizePopover(gtx, w, cardSize, gridCols, tier)
						}),
						// Floating Right-Aligned DetailDrawer
						layout.Stacked(func(gtx layout.Context) layout.Dimensions {
							if !detailOpen {
								return layout.Dimensions{}
							}
							return a.layoutFloatingDetailDrawer(gtx, w, *selGame, cols, selMemberCols)
						}),
					)
				}))

				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !showDev {
				return layout.Dimensions{}
			}
			return layout.SE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(12), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.layoutDevMetricsOverlay(gtx, mem, loadedCovers)
				})
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if activeModal == modalNone {
				return layout.Dimensions{}
			}
			return a.layoutActiveModal(gtx, w, activeModal)
		}),
	)
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "..."
}

// --- Clean exported UI state & layout helpers for black-box testing ---

// Palette returns the active ThemePalette.
func (a *App) Palette() ThemePalette {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pal
}

// SetGames loads an in-memory game slice directly (intended for headless UI tests).
func (a *App) SetGames(games []domain.UnifiedGame) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rawGames = append([]domain.UnifiedGame(nil), games...)
	a.allGames = append([]domain.UnifiedGame(nil), games...)
	a.applyFilterLocked()
	if a.console.active {
		a.rebuildConsoleCatalogLocked()
	}
}

// EnterConsoleMode switches the app into Console Mode without requiring an OS window.
func (a *App) EnterConsoleMode() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enterConsoleModeLocked(nil)
}

// ExitConsoleMode exits Console Mode back to Desktop Mode.
func (a *App) ExitConsoleMode() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.exitConsoleModeLocked(nil)
}

// ConsoleActive reports whether Console Mode is active.
func (a *App) ConsoleActive() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.console.active
}

// ConsoleGames returns a copy of the active Console Mode filtered game list.
func (a *App) ConsoleGames() []domain.UnifiedGame {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]domain.UnifiedGame(nil), a.console.games...)
}

// ConsoleGameIndex returns the focused game index in Console Mode.
func (a *App) ConsoleGameIndex() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.console.nav.GameIndex
}

// ApplyConsoleInput dispatches a ConsoleInput event in Console Mode.
func (a *App) ApplyConsoleInput(inp input.ConsoleInput) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.applyConsoleInputLocked(nil, inp)
}

// RequestLaunchOrInstall triggers the launch/install workflow (or opens store choice modal).
func (a *App) RequestLaunchOrInstall(game domain.UnifiedGame) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.requestLaunchOrInstallLocked(nil, game)
}

// StoreChoiceModalOpen reports whether the multi-store install/launch choice modal is open.
func (a *App) StoreChoiceModalOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.activeModal == modalStoreChoice
}

// StoreChoiceState returns the title and candidate listings shown in the store choice modal.
func (a *App) StoreChoiceState() (string, []domain.UnifiedGame) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.storeChoiceTitle, append([]domain.UnifiedGame(nil), a.storeChoiceGames...)
}

// StatusMessage returns the current footer/toolbar status text.
func (a *App) StatusMessage() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.statusMsg
}

// CardSize returns the current grid card width in dp.
func (a *App) CardSize() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cardSize
}

// SetCardSize updates the grid card size and syncs the card-size slider.
func (a *App) SetCardSize(size float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cardSize = ClampCardSize(size)
	a.cardSizeSlider.SetValue(a.cardSize)
}

// SetCardSizePopoverOpen toggles the floating card-size popover.
func (a *App) SetCardSizePopoverOpen(open bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cardSizePopoverOpen = open
	if open {
		a.cardSizeSlider.SetValue(a.cardSize)
	}
}

// CardSizePopoverOpen reports whether the card-size popover is open.
func (a *App) CardSizePopoverOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cardSizePopoverOpen
}

// CardSizeSliderDragging reports whether the card-size slider is currently grabbed.
func (a *App) CardSizeSliderDragging() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cardSizeSlider.Dragging()
}

// SetCoverQuality sets the active cover quality mode (e.g. CoverQualityNone in headless tests).
func (a *App) SetCoverQuality(mode domain.CoverQualityMode) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.coverQuality = mode
}

// MarkCoverUnavailable marks a game ID's cover as failed to skip async decode in headless tests.
func (a *App) MarkCoverUnavailable(gameID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failedImg[gameID] = true
}

// StepFrame executes a single headless event + layout frame.
func (a *App) StepFrame(gtx layout.Context) layout.Dimensions {
	a.handleEvents(gtx, nil)
	return a.layoutRoot(gtx, nil)
}

// HandleEvents processes pending widget events for a single headless frame.
func (a *App) HandleEvents(gtx layout.Context) {
	a.handleEvents(gtx, nil)
}

// LayoutRoot renders the full root layout tree for a headless frame.
func (a *App) LayoutRoot(gtx layout.Context) layout.Dimensions {
	return a.layoutRoot(gtx, nil)
}

// LayoutGridCard renders a single game grid card for headless geometry verification.
func (a *App) LayoutGridCard(gtx layout.Context, game domain.UnifiedGame, idx int, selected bool, cardW, cardH int) layout.Dimensions {
	return a.layoutGameGridCard(gtx, nil, game, idx, selected, cardW, cardH)
}

// LayoutFloatingDetailDrawer renders the floating detail drawer for headless geometry verification.
func (a *App) LayoutFloatingDetailDrawer(gtx layout.Context, game domain.UnifiedGame, cols []domain.UserCollection, memberCols map[string]struct{}) layout.Dimensions {
	return a.layoutFloatingDetailDrawer(gtx, nil, game, cols, memberCols)
}

// LayoutStoreChoiceModal renders the store choice modal for headless geometry verification.
func (a *App) LayoutStoreChoiceModal(gtx layout.Context) layout.Dimensions {
	return a.layoutStoreChoiceModal(gtx)
}

// LayoutIconButton renders a square icon button for headless layout verification.
func (a *App) LayoutIconButton(gtx layout.Context, click *widget.Clickable, icon IconKind, bg, fg color.NRGBA, size unit.Dp) layout.Dimensions {
	return a.avaloniaIconBtn(gtx, click, icon, bg, fg, size)
}

// LayoutSquareTextButton renders a square text button for headless layout verification.
func (a *App) LayoutSquareTextButton(gtx layout.Context, click *widget.Clickable, label string, bg, border, fg color.NRGBA, size unit.Dp) layout.Dimensions {
	return a.avaloniaSquareTextBtn(gtx, click, label, bg, border, fg, size)
}

// LayoutPrimaryButton renders a primary CTA button for headless layout verification.
func (a *App) LayoutPrimaryButton(gtx layout.Context, click *widget.Clickable, label string) layout.Dimensions {
	return a.avaloniaPrimaryBtn(gtx, click, label)
}

// ClampCornerRadius safely clamps a corner radius to half the smaller box dimension.
func ClampCornerRadius(r, w, h int) int {
	return clampCornerRadius(r, w, h)
}
