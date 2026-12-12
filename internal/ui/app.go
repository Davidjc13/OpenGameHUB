package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/input"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
	"github.com/Davidjc13/OpenGameHUB/internal/logging"
	"github.com/Davidjc13/OpenGameHUB/internal/media"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/updates"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

const (
	defaultPageSize   = 24
	maxSidebarCols    = 32
	maxStoreChoices   = 12
	maxInstalledProgs = 120
)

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
	svc        *library.Service
	theme      *material.Theme
	pal        ThemePalette
	fontScale  domain.UiFontScale
	appVersion string
	decodeSem  chan struct{}
	discordIPC *winapi.DiscordIPC
	padPoller  *input.XInputPoller
	mediaCtrl  *media.Controller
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
	memSnap       winapi.MemorySnapshot
	showDevUI     bool
	activeModal   modalKind

	// Update banner state
	pendingUpdate    *updates.ReleaseInfo
	updateBannerOpen bool
	updateInstalling bool

	// Filter / layout / pagination state
	viewKind                domain.LibraryViewKind
	selectedColID           string
	selectedPlat            *domain.Platform
	sortOpt                 domain.SortOption
	viewMode                domain.LibraryViewMode
	cardSize                float64
	coverQuality            domain.CoverQualityMode
	page                    int
	currentPageSize         int
	gridMetrics             GridMetrics
	lastViewportW           float64
	lastViewportH           float64
	lastCardSizeForMetrics  float64
	lastViewModeForMetrics  domain.LibraryViewMode
	selectedGameID          string
	detailOpen              bool
	compactSidebarOpen      bool
	sortDropdownOpen        bool
	cardSizePopoverOpen     bool
	lastCardClickID         string
	lastCardClickAt         time.Time
	lastSearch              string
	favCount                int
	installedCount          int
	colCounts               map[string]int

	// Modal state
	colNameEditor    widget.Editor
	renamingColID    string
	customTitleEd    widget.Editor
	customExeEd      widget.Editor
	installedProgs   []library.InstalledProgram
	storeChoiceGames []domain.UnifiedGame
	onboardingStep   string

	// Settings draft state
	settingsDraft    domain.AppSettings
	settingsStatus   string
	steamIDEd        widget.Editor
	steamKeyEd       widget.Editor
	igdbIDEd         widget.Editor
	igdbSecretEd     widget.Editor
	sgdbKeyEd        widget.Editor
	discordAppIDEd   widget.Editor
	settingsList     widget.List

	// Main widgets
	searchEditor       widget.Editor
	sidebarList        widget.List
	gridList           widget.List
	detailList         widget.List
	dialogList         widget.List
	cardClicks         []widget.Clickable
	cardPlayClicks     []widget.Clickable
	cardFavClicks      []widget.Clickable
	cardManageClicks   []widget.Clickable
	cardSizeSlider     widget.Float
	btnSidebarToggle   widget.Clickable
	btnSearchClear     widget.Clickable
	btnHeaderFav       widget.Clickable
	btnCardSizeToggle  widget.Clickable
	btnOverlayDismiss  widget.Clickable
	sortOptionBtns     [6]widget.Clickable
	btnAll             widget.Clickable
	btnFav             widget.Clickable
	btnInst            widget.Clickable
	btnNewCol          widget.Clickable
	btnDelCol          widget.Clickable
	btnRenameCol       widget.Clickable
	btnRefresh         widget.Clickable
	btnConsoleMode     widget.Clickable
	btnSettings        widget.Clickable
	btnAddCustom       widget.Clickable
	btnGridView        widget.Clickable
	btnListView        widget.Clickable
	btnCardSmaller     widget.Clickable
	btnCardLarger      widget.Clickable
	btnPrevPage        widget.Clickable
	btnNextPage        widget.Clickable
	btnSort            widget.Clickable
	btnCloseDetail     widget.Clickable
	btnLaunch          widget.Clickable
	btnToggleFav       widget.Clickable
	btnChooseStore     widget.Clickable
	btnOpenFolder      widget.Clickable
	btnChangeCover     widget.Clickable
	btnResetCover      widget.Clickable
	btnDeleteCustom    widget.Clickable
	btnUpdateNow       widget.Clickable
	btnUpdateLater     widget.Clickable
	platBtns           [11]widget.Clickable
	colBtns            [maxSidebarCols]widget.Clickable
	detailColClicks    [maxSidebarCols]widget.Clickable
	storeChoiceBtns    [maxStoreChoices]widget.Clickable
	progPickBtns       [maxInstalledProgs]widget.Clickable

	// Settings & modal buttons
	btnModalCancel        widget.Clickable
	btnModalConfirm       widget.Clickable
	btnBrowseExe          widget.Clickable
	btnSetLang            widget.Clickable
	btnSetTheme           widget.Clickable
	btnSetCoverQ          widget.Clickable
	btnSetFontScale       widget.Clickable
	btnSetStartupRef      widget.Clickable
	btnSetPageSlide       widget.Clickable
	btnOpenSteamWiz       widget.Clickable
	btnDisconnectSteam    widget.Clickable
	btnDetectSteamLocal   widget.Clickable
	btnSteamBrowserAuth   widget.Clickable
	btnTestSaveSteam      widget.Clickable
	btnConnectEpic        widget.Clickable
	btnDisconnectEpic     widget.Clickable
	btnConnectXbox        widget.Clickable
	btnDisconnectXbox     widget.Clickable
	btnConnectBnet        widget.Clickable
	btnCheckUpdates       widget.Clickable
	btnExportPrefs        widget.Clickable
	btnImportPrefs        widget.Clickable
	btnOpenLogs           widget.Clickable
	btnDevResetConn       widget.Clickable
	btnDevClearDB         widget.Clickable
	btnOnboardDismiss     widget.Clickable
}

func NewApp(svc *library.Service) *App {
	cur := domain.DefaultAppSettings()
	if svc != nil && svc.Settings != nil {
		cur = svc.Settings.Current()
	}
	i18n.SetLanguage(cur.Language)

	pal := ResolvePalette(cur.ThemeMode)
	th := material.NewTheme()
	// Avoid loading multi-megabyte Windows system fallback fonts into RAM.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	applyThemePalette(th, pal)

	a := &App{
		svc:              svc,
		theme:            th,
		pal:              pal,
		fontScale:        cur.UiFontScale,
		decodeSem:        make(chan struct{}, 2),
		discordIPC:       winapi.NewDiscordIPC(),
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
		memSnap:          winapi.CaptureMemorySnapshot(),
		showDevUI:        os.Getenv("OPENGAMEHUB_DEV") == "1",
	}
	a.cardSizeSlider.Value = float32((a.cardSize - MinCardSize) / (MaxCardSize - MinCardSize))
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

func applyThemePalette(th *material.Theme, pal ThemePalette) {
	th.Palette.Bg = pal.Bg
	th.Palette.Fg = pal.Text
	th.Palette.ContrastBg = pal.Accent
	th.Palette.ContrastFg = DarkPalette.Text
}

func (a *App) LoadInitial() {
	games, err := a.svc.LoadCachedGames()
	cols, _ := a.svc.DB.GetUserCollections()
	members, _ := a.svc.DB.GetMembershipIndex()

	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.statusMsg = "DB error: " + err.Error()
		return
	}
	a.rawGames = games
	a.collections = cols
	if members != nil {
		a.memberships = members
	}
	a.sortOpt = library.ResolveDefaultSort(games)
	a.rebuildGroupedAndFilterLocked()
	a.statusMsg = i18n.T("GamesInLibrary", len(a.allGames))
	a.memSnap = winapi.CaptureMemorySnapshot()
}

func (a *App) Run(opts RunOptions) error {
	a.mu.Lock()
	a.appVersion = opts.AppVersion
	if opts.ShowMetrics {
		a.showDevUI = true
	}
	startupRefresh := a.svc.Settings != nil && a.svc.Settings.Current().RefreshLibraryOnStartup && opts.BenchSeconds == 0
	a.mu.Unlock()

	w := new(app.Window)
	w.Option(
		app.Title("OpenGameHUB"),
		app.Size(unit.Dp(1280), unit.Dp(800)),
		app.MinSize(unit.Dp(640), unit.Dp(480)),
	)

	stopTicker := make(chan struct{})
	defer close(stopTicker)
	defer a.discordIPC.Close()

	a.mediaCtrl = media.NewController(nil, nil, func() { w.Invalidate() })
	defer a.mediaCtrl.Stop()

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
					snap := winapi.CaptureMemorySnapshot()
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
			a.svc.ReleasePostSyncMemory()
			time.Sleep(250 * time.Millisecond)
			snap := winapi.CaptureMemorySnapshot()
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

func (a *App) handleKeyEvents(gtx layout.Context, w *app.Window) {
	event.Op(gtx.Ops, a)
	for {
		ev, ok := gtx.Event(key.Filter{Optional: key.ModCtrl | key.ModShift | key.ModAlt})
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}

		a.mu.Lock()
		if a.handleConsoleKeyEventLocked(ke, w) {
			a.mu.Unlock()
			continue
		}
		if ke.Name == key.NameF11 && a.activeModal == modalNone {
			a.enterConsoleModeLocked(w)
			a.mu.Unlock()
			continue
		}
		hkCtx := HotkeyContext{
			SearchFocused: gtx.Focused(&a.searchEditor),
			EditorFocused: a.activeModal != modalNone && (gtx.Focused(&a.colNameEditor) || gtx.Focused(&a.customTitleEd) || gtx.Focused(&a.customExeEd)),
			PopupOpen:     a.activeModal != modalNone,
		}
		hk := MatchHotkey(ke.Name, ke.Modifiers, hkCtx)
		switch hk {
		case HotkeyFocusSearch:
			gtx.Execute(key.FocusCmd{Tag: &a.searchEditor})
		case HotkeyDismiss:
			if a.activeModal != modalNone {
				a.activeModal = modalNone
			} else if a.sortDropdownOpen || a.cardSizePopoverOpen || a.compactSidebarOpen {
				a.sortDropdownOpen = false
				a.cardSizePopoverOpen = false
				a.compactSidebarOpen = false
			} else if a.detailOpen {
				a.detailOpen = false
			} else {
				switch ResolveDismiss(hkCtx.SearchFocused, a.lastSearch != "", a.selectedGameID != "") {
				case DismissClearSearch:
					a.searchEditor.SetText("")
					a.lastSearch = ""
					a.page = 0
					a.applyFilterLocked()
				case DismissCloseDetail:
					a.selectedGameID = ""
				}
			}
		case HotkeyRefreshLibrary:
			if !a.refreshing {
				a.refreshing = true
				a.statusMsg = i18n.T("ScanningLibrary")
				go a.runRefreshAsync(w)
			}
		case HotkeyOpenSettings:
			a.openSettingsModalLocked()
		case HotkeyAddCustomGame:
			a.openAddCustomGameModalLocked()
		case HotkeySetGridView:
			a.setViewModeLocked(domain.ViewModeGrid)
		case HotkeySetListView:
			a.setViewModeLocked(domain.ViewModeList)
		case HotkeyPreviousPage:
			if a.page > 0 {
				a.page--
				a.pruneCoverOpsLocked()
			}
		case HotkeyNextPage:
			if a.page+1 < a.totalPagesLocked() {
				a.page++
				a.pruneCoverOpsLocked()
			}
		case HotkeyToggleFavorite:
			if sel := a.selectedGameLocked(); sel != nil {
				a.toggleFavoriteLocked(*sel)
			}
		case HotkeyLaunchSelected:
			if sel := a.selectedGameLocked(); sel != nil {
				gameCopy := *sel
				a.launchGameFromUI(w, gameCopy)
			}
		}
		a.mu.Unlock()
	}
}

func (a *App) handleEvents(gtx layout.Context, w *app.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.console.active {
		a.handleConsoleEventsLocked(gtx, w)
		return
	}

	if a.activeModal != modalNone {
		a.handleModalEventsLocked(gtx, w)
		return
	}

	if a.btnOverlayDismiss.Clicked(gtx) {
		a.sortDropdownOpen = false
		a.cardSizePopoverOpen = false
		a.compactSidebarOpen = false
	}
	if a.btnSidebarToggle.Clicked(gtx) {
		a.compactSidebarOpen = !a.compactSidebarOpen
		a.sortDropdownOpen = false
		a.cardSizePopoverOpen = false
	}
	if a.btnSearchClear.Clicked(gtx) {
		a.searchEditor.SetText("")
		a.lastSearch = ""
		a.page = 0
		a.applyFilterLocked()
	}
	if a.btnHeaderFav.Clicked(gtx) {
		if sel := a.selectedGameLocked(); sel != nil {
			a.toggleFavoriteLocked(*sel)
		} else {
			a.statusMsg = i18n.T("FavoriteNeedsSelection")
		}
	}

	if a.btnAll.Clicked(gtx) {
		a.viewKind = domain.ViewAllGames
		a.selectedColID = ""
		a.compactSidebarOpen = false
		a.page = 0
		a.applyFilterLocked()
	}
	if a.btnFav.Clicked(gtx) {
		a.viewKind = domain.ViewFavorites
		a.selectedColID = ""
		a.compactSidebarOpen = false
		a.page = 0
		a.applyFilterLocked()
	}
	if a.btnInst.Clicked(gtx) {
		a.viewKind = domain.ViewInstalled
		a.selectedColID = ""
		a.compactSidebarOpen = false
		a.page = 0
		a.applyFilterLocked()
	}

	for i := range a.collections {
		if i < len(a.colBtns) && a.colBtns[i].Clicked(gtx) {
			a.viewKind = domain.ViewUserCollection
			a.selectedColID = a.collections[i].Id
			a.compactSidebarOpen = false
			a.page = 0
			a.applyFilterLocked()
		}
	}
	if a.btnNewCol.Clicked(gtx) {
		a.colNameEditor.SetText("")
		a.activeModal = modalNewCollection
	}
	if a.btnRenameCol.Clicked(gtx) && a.viewKind == domain.ViewUserCollection && a.selectedColID != "" {
		for _, c := range a.collections {
			if c.Id == a.selectedColID {
				a.renamingColID = c.Id
				a.colNameEditor.SetText(c.Name)
				a.activeModal = modalRenameCollection
				break
			}
		}
	}
	if a.btnDelCol.Clicked(gtx) && a.viewKind == domain.ViewUserCollection && a.selectedColID != "" {
		if err := a.svc.DB.DeleteCollection(a.selectedColID); err == nil {
			a.reloadCollectionsLocked()
			a.viewKind = domain.ViewAllGames
			a.selectedColID = ""
			a.applyFilterLocked()
		}
	}

	for i := 0; i < len(a.platBtns); i++ {
		if a.platBtns[i].Clicked(gtx) {
			if i == 0 {
				a.selectedPlat = nil
			} else {
				p := domain.Platform(i)
				a.selectedPlat = &p
			}
			a.compactSidebarOpen = false
			a.page = 0
			a.applyFilterLocked()
		}
	}

	if txt := a.searchEditor.Text(); txt != a.lastSearch {
		a.lastSearch = txt
		a.page = 0
		a.applyFilterLocked()
	}

	if a.btnSort.Clicked(gtx) {
		a.sortDropdownOpen = !a.sortDropdownOpen
		a.cardSizePopoverOpen = false
	}
	for i := 0; i < len(a.sortOptionBtns); i++ {
		if a.sortOptionBtns[i].Clicked(gtx) {
			a.sortOpt = domain.SortOption(i)
			a.sortDropdownOpen = false
			a.page = 0
			a.applyFilterLocked()
		}
	}
	if a.btnGridView.Clicked(gtx) {
		a.setViewModeLocked(domain.ViewModeGrid)
	}
	if a.btnListView.Clicked(gtx) {
		a.setViewModeLocked(domain.ViewModeList)
		a.cardSizePopoverOpen = false
	}
	if a.btnCardSizeToggle.Clicked(gtx) {
		a.cardSizePopoverOpen = !a.cardSizePopoverOpen
		a.sortDropdownOpen = false
	}
	if a.cardSizeSlider.Update(gtx) {
		raw := MinCardSize + float64(a.cardSizeSlider.Value)*(MaxCardSize-MinCardSize)
		next := ClampCardSize(math.Round(raw))
		if next != a.cardSize {
			a.cardSize = next
			a.persistDisplayPrefsLocked()
		}
	}
	if a.btnCardSmaller.Clicked(gtx) {
		a.cardSize = ClampCardSize(a.cardSize - 16)
		a.cardSizeSlider.Value = float32((a.cardSize - MinCardSize) / (MaxCardSize - MinCardSize))
		a.persistDisplayPrefsLocked()
	}
	if a.btnCardLarger.Clicked(gtx) {
		a.cardSize = ClampCardSize(a.cardSize + 16)
		a.cardSizeSlider.Value = float32((a.cardSize - MinCardSize) / (MaxCardSize - MinCardSize))
		a.persistDisplayPrefsLocked()
	}
	if a.btnConsoleMode.Clicked(gtx) {
		a.sortDropdownOpen = false
		a.cardSizePopoverOpen = false
		a.compactSidebarOpen = false
		a.enterConsoleModeLocked(w)
		return
	}
	if a.btnSettings.Clicked(gtx) {
		a.sortDropdownOpen = false
		a.cardSizePopoverOpen = false
		a.openSettingsModalLocked()
	}
	if a.btnAddCustom.Clicked(gtx) {
		a.sortDropdownOpen = false
		a.cardSizePopoverOpen = false
		a.openAddCustomGameModalLocked()
	}

	if a.btnUpdateLater.Clicked(gtx) {
		a.updateBannerOpen = false
	}
	if a.btnUpdateNow.Clicked(gtx) && a.pendingUpdate != nil && !a.updateInstalling {
		rel := *a.pendingUpdate
		a.updateInstalling = true
		go a.installUpdateAsync(w, rel)
	}

	totalPages := a.totalPagesLocked()
	if a.btnPrevPage.Clicked(gtx) && a.page > 0 {
		a.page--
		a.pruneCoverOpsLocked()
	}
	if a.btnNextPage.Clicked(gtx) && a.page+1 < totalPages {
		a.page++
		a.pruneCoverOpsLocked()
	}

	if a.btnRefresh.Clicked(gtx) && !a.refreshing {
		a.refreshing = true
		a.statusMsg = i18n.T("ScanningLaunchers")
		go a.runRefreshAsync(w)
	}

	renderGames := a.currentRenderGamesLocked()
	for i := range renderGames {
		g := renderGames[i]
		if i < len(a.cardPlayClicks) && a.cardPlayClicks[i].Clicked(gtx) {
			a.selectedGameID = g.Id
			a.launchGameFromUI(w, g)
			continue
		}
		if i < len(a.cardFavClicks) && a.cardFavClicks[i].Clicked(gtx) {
			a.selectedGameID = g.Id
			a.toggleFavoriteLocked(g)
			continue
		}
		if i < len(a.cardManageClicks) && a.cardManageClicks[i].Clicked(gtx) {
			a.selectedGameID = g.Id
			a.detailOpen = true
			continue
		}
		if i < len(a.cardClicks) && a.cardClicks[i].Clicked(gtx) {
			now := time.Now()
			if a.lastCardClickID == g.Id && now.Sub(a.lastCardClickAt) <= 400*time.Millisecond {
				a.lastCardClickID = ""
				a.selectedGameID = g.Id
				a.launchGameFromUI(w, g)
			} else {
				a.lastCardClickID = g.Id
				a.lastCardClickAt = now
				a.selectedGameID = g.Id
				a.detailOpen = true
			}
		}
	}

	if a.btnCloseDetail.Clicked(gtx) {
		a.detailOpen = false
	}

	if sel := a.selectedGameLocked(); sel != nil {
		selCopy := *sel
		if a.btnLaunch.Clicked(gtx) {
			a.launchGameFromUI(w, selCopy)
		}
		if a.btnToggleFav.Clicked(gtx) {
			a.toggleFavoriteLocked(selCopy)
		}
		if a.btnChooseStore.Clicked(gtx) && len(selCopy.AlternateListings) > 0 {
			choices := make([]domain.UnifiedGame, 0, len(selCopy.AlternateListings)+1)
			choices = append(choices, selCopy)
			choices = append(choices, selCopy.AlternateListings...)
			a.storeChoiceGames = choices
			a.activeModal = modalStoreChoice
		}
		if a.btnOpenFolder.Clicked(gtx) && selCopy.InstallPath != "" {
			_ = winapi.OpenFolderInExplorer(selCopy.InstallPath)
		}
		if a.btnChangeCover.Clicked(gtx) {
			a.pickAndSetCustomCover(w, selCopy)
		}
		if a.btnResetCover.Clicked(gtx) && selCopy.HasCustomCover {
			a.resetCustomCoverAsync(w, selCopy)
		}
		if a.btnDeleteCustom.Clicked(gtx) && selCopy.Platform == domain.PlatformCustom {
			if ok, _ := a.svc.DB.DeleteGame(selCopy.Id); ok {
				a.selectedGameID = ""
				delete(a.imageOps, selCopy.Id)
				var kept []domain.UnifiedGame
				for _, g := range a.rawGames {
					if g.Id != selCopy.Id {
						kept = append(kept, g)
					}
				}
				a.rawGames = kept
				a.rebuildGroupedAndFilterLocked()
			}
		}
		for i, col := range a.collections {
			if i >= len(a.detailColClicks) {
				break
			}
			if a.detailColClicks[i].Clicked(gtx) {
				if a.memberships[selCopy.Id] == nil {
					a.memberships[selCopy.Id] = make(map[string]struct{})
				}
				if _, exists := a.memberships[selCopy.Id][col.Id]; exists {
					_ = a.svc.DB.RemoveGameFromCollection(col.Id, selCopy.Id)
					delete(a.memberships[selCopy.Id], col.Id)
				} else {
					_ = a.svc.DB.AddGameToCollection(col.Id, selCopy.Id)
					a.memberships[selCopy.Id][col.Id] = struct{}{}
				}
				if a.viewKind == domain.ViewUserCollection {
					a.applyFilterLocked()
				}
			}
		}
	}
}

func (a *App) setViewModeLocked(mode domain.LibraryViewMode) {
	a.viewMode = mode
	a.persistDisplayPrefsLocked()
}

func (a *App) persistDisplayPrefsLocked() {
	if a.svc.Settings == nil {
		return
	}
	cur := a.svc.Settings.Current()
	cur.LibraryViewMode = a.viewMode
	cur.GridCardSize = a.cardSize
	_ = a.svc.Settings.Save(cur)
}

func (a *App) toggleFavoriteLocked(sel domain.UnifiedGame) {
	nextFav := !sel.IsFavorite
	if err := a.svc.ToggleFavorite(sel.Id, nextFav); err == nil {
		for idx := range a.rawGames {
			if a.rawGames[idx].Id == sel.Id {
				a.rawGames[idx].IsFavorite = nextFav
				break
			}
		}
		a.rebuildGroupedAndFilterLocked()
	}
}

func (a *App) launchGameFromUI(w *app.Window, game domain.UnifiedGame) {
	a.statusMsg = "Launching " + game.Title + "..."
	discordAppID := ""
	if a.svc.Settings != nil {
		discordAppID = a.svc.Settings.Current().DiscordApplicationId
	}
	go func() {
		// On-demand Game Pass PFN -> big-id resolution before install launch
		if game.Platform == domain.PlatformGamePass && !game.IsInstalled && a.svc.XboxCloud != nil &&
			strings.HasPrefix(game.LaunchSpec.Value, "ms-windows-store://") && game.PlatformGameId != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			bigID, _ := a.svc.XboxCloud.ResolveStoreProductID(ctx, game.PlatformGameId)
			cancel()
			if bigID != "" {
				game.LaunchSpec = domain.ProtocolLaunch("msxbox://game/?productId=" + bigID)
			}
		}

		err := a.svc.LaunchAndRecord(game)
		a.mu.Lock()
		if err != nil {
			a.statusMsg = "Launch error: " + err.Error()
		} else {
			a.statusMsg = "Launched " + game.Title
		}
		a.mu.Unlock()
		w.Invalidate()

		if err == nil && game.IsInstalled {
			a.monitorPlaySession(w, game, discordAppID)
		}
	}()
}

func (a *App) monitorPlaySession(w *app.Window, game domain.UnifiedGame, discordAppID string) {
	mon := library.NewGameProcessMonitor(game, 0, nil, nil, nil)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	publishedDiscord := false
	for range ticker.C {
		phase := mon.Evaluate()
		if phase == library.PhasePlaying && !publishedDiscord {
			publishedDiscord = true
			if discordAppID != "" {
				a.discordIPC.Publish(discordAppID, &winapi.DiscordActivity{
					Details: game.Title,
					State:   "Playing via OpenGameHUB",
				})
			}
		}
		if phase == library.PhaseEnded {
			break
		}
	}

	if publishedDiscord {
		a.discordIPC.Publish(discordAppID, nil)
	}
	if mins := mon.ElapsedMinutes(); mins > 0 {
		now := time.Now().UTC()
		newTotal := game.PlaytimeMinutes + mins
		_ = a.svc.DB.UpdatePlaytime(game.Id, newTotal, &now)
		a.mu.Lock()
		for i := range a.rawGames {
			if a.rawGames[i].Id == game.Id {
				a.rawGames[i].PlaytimeMinutes = newTotal
				a.rawGames[i].LastPlayed = &now
			}
		}
		a.rebuildGroupedAndFilterLocked()
		a.mu.Unlock()
		w.Invalidate()
	}
}

func (a *App) runRefreshAsync(w *app.Window) {
	games, stats, err := a.svc.RefreshLibrary(context.Background())
	snap := winapi.CaptureMemorySnapshot()

	a.mu.Lock()
	a.refreshing = false
	a.memSnap = snap
	if err != nil {
		a.statusMsg = "Refresh failed: " + err.Error()
	} else {
		clear(a.failedImg)
		a.rawGames = games
		a.reloadCollectionsLocked()
		a.rebuildGroupedAndFilterLocked()
		a.statusMsg = fmt.Sprintf("Synced %d games (%d installed) in %.1fs",
			stats.TotalGames, stats.InstalledGames, stats.Duration.Seconds())
	}
	a.mu.Unlock()
	w.Invalidate()
}

func (a *App) reloadCollectionsLocked() {
	if cols, err := a.svc.DB.GetUserCollections(); err == nil {
		a.collections = cols
	}
	if mem, err := a.svc.DB.GetMembershipIndex(); err == nil && mem != nil {
		a.memberships = mem
	}
}

func (a *App) rebuildGroupedAndFilterLocked() {
	a.allGames = library.GroupByTitle(a.rawGames)
	clear(a.platformCount)
	clear(a.colCounts)
	a.favCount = 0
	a.installedCount = 0
	for _, g := range a.allGames {
		a.platformCount[g.Platform]++
		for _, alt := range g.AlternateListings {
			a.platformCount[alt.Platform]++
		}
		if g.IsFavorite {
			a.favCount++
		}
		if g.IsInstalled {
			a.installedCount++
		}
		if cols, ok := a.memberships[g.Id]; ok {
			for cid := range cols {
				a.colCounts[cid]++
			}
		}
	}
	a.applyFilterLocked()
	if a.console.active {
		a.rebuildConsoleCatalogLocked()
	}
}

func (a *App) applyFilterLocked() {
	var colSet map[string]struct{}
	if a.viewKind == domain.ViewUserCollection && a.selectedColID != "" {
		colSet = make(map[string]struct{})
		for gameID, cols := range a.memberships {
			if _, ok := cols[a.selectedColID]; ok {
				colSet[gameID] = struct{}{}
			}
		}
	}

	// Filter across primary + alternate platforms when a platform filter is active
	candidates := a.allGames
	if a.selectedPlat != nil {
		want := *a.selectedPlat
		matched := make([]domain.UnifiedGame, 0, len(a.allGames))
		for _, g := range a.allGames {
			if g.Platform == want {
				matched = append(matched, g)
				continue
			}
			for _, alt := range g.AlternateListings {
				if alt.Platform == want {
					matched = append(matched, g)
					break
				}
			}
		}
		candidates = matched
	}

	a.filtered = library.ApplyFilterPipeline(candidates, library.FilterOptions{
		ViewKind:          a.viewKind,
		Platform:          nil, // already matched across primary+alternates above
		SearchText:        a.lastSearch,
		Sort:              a.sortOpt,
		CollectionGameIDs: colSet,
	})
	if a.page >= a.totalPagesLocked() {
		a.page = 0
	}
	a.pruneCoverOpsLocked()
}

func (a *App) effectivePageSizeLocked() int {
	if a.currentPageSize > 0 {
		return a.currentPageSize
	}
	return defaultPageSize
}

func (a *App) ensureCardClickCapacityLocked(need int) {
	if need <= len(a.cardClicks) {
		return
	}
	grow := func(s []widget.Clickable) []widget.Clickable {
		extra := make([]widget.Clickable, need-len(s))
		return append(s, extra...)
	}
	a.cardClicks = grow(a.cardClicks)
	a.cardPlayClicks = grow(a.cardPlayClicks)
	a.cardFavClicks = grow(a.cardFavClicks)
	a.cardManageClicks = grow(a.cardManageClicks)
}

func (a *App) updateViewportMetricsLocked(vpW, vpH float64) {
	if vpW <= 0 || vpH <= 0 {
		return
	}
	if math.Abs(vpW-a.lastViewportW) < 2 &&
		math.Abs(vpH-a.lastViewportH) < 2 &&
		a.cardSize == a.lastCardSizeForMetrics &&
		a.viewMode == a.lastViewModeForMetrics {
		return
	}
	a.lastViewportW = vpW
	a.lastViewportH = vpH
	a.lastCardSizeForMetrics = a.cardSize
	a.lastViewModeForMetrics = a.viewMode

	var nextPageSize, nextRenderCount int
	if a.viewMode == domain.ViewModeList {
		nextPageSize = ListPageSizeFromHeight(vpH)
		nextRenderCount = nextPageSize
	} else {
		m := CalculateGridMetrics(vpW, vpH, a.cardSize)
		a.gridMetrics = m
		nextPageSize = m.PageSize
		nextRenderCount = m.RenderCount
	}
	if nextPageSize < 1 {
		nextPageSize = 1
	}
	if nextRenderCount < nextPageSize {
		nextRenderCount = nextPageSize
	}
	a.ensureCardClickCapacityLocked(nextRenderCount)
	if nextPageSize != a.currentPageSize {
		a.currentPageSize = nextPageSize
		if tp := a.totalPagesLocked(); a.page >= tp {
			a.page = tp - 1
		}
		if a.page < 0 {
			a.page = 0
		}
		a.pruneCoverOpsLocked()
	}
}

func (a *App) totalPagesLocked() int {
	ps := a.effectivePageSizeLocked()
	if len(a.filtered) == 0 {
		return 1
	}
	return (len(a.filtered) + ps - 1) / ps
}

func (a *App) currentPageGamesLocked() []domain.UnifiedGame {
	ps := a.effectivePageSizeLocked()
	start := a.page * ps
	if start >= len(a.filtered) {
		return nil
	}
	end := start + ps
	if end > len(a.filtered) {
		end = len(a.filtered)
	}
	return a.filtered[start:end]
}

// currentRenderGamesLocked returns the visible cards for the current page, including any
// partially-visible preview row in Grid mode (matching Avalonia LibraryGridMetrics.RenderCount).
func (a *App) currentRenderGamesLocked() []domain.UnifiedGame {
	ps := a.effectivePageSizeLocked()
	start := a.page * ps
	if start >= len(a.filtered) {
		return nil
	}
	count := ps
	if a.viewMode == domain.ViewModeGrid && a.gridMetrics.RenderCount > count {
		count = a.gridMetrics.RenderCount
	}
	end := start + count
	if end > len(a.filtered) {
		end = len(a.filtered)
	}
	a.ensureCardClickCapacityLocked(end - start)
	return a.filtered[start:end]
}

func (a *App) selectedGameLocked() *domain.UnifiedGame {
	if a.selectedGameID == "" {
		return nil
	}
	for i := range a.filtered {
		if a.filtered[i].Id == a.selectedGameID {
			return &a.filtered[i]
		}
	}
	for i := range a.allGames {
		if a.allGames[i].Id == a.selectedGameID {
			return &a.allGames[i]
		}
	}
	return nil
}

func (a *App) pruneCoverOpsLocked() {
	visible := a.currentRenderGamesLocked()
	keep := make(map[string]struct{}, len(visible)+1)
	for _, g := range visible {
		keep[g.Id] = struct{}{}
	}
	if a.selectedGameID != "" {
		keep[a.selectedGameID] = struct{}{}
	}
	for id := range a.imageOps {
		if _, ok := keep[id]; !ok {
			delete(a.imageOps, id)
		}
	}
}

func (a *App) ensureCoverLoaded(game domain.UnifiedGame, w *app.Window, isDetail bool) (paint.ImageOp, bool) {
	a.mu.Lock()
	quality := a.coverQuality
	if quality == domain.CoverQualityNone && !isDetail {
		a.mu.Unlock()
		return paint.ImageOp{}, false
	}
	if op, ok := a.imageOps[game.Id]; ok {
		a.mu.Unlock()
		return op, true
	}
	if a.loadingImg[game.Id] || a.failedImg[game.Id] {
		a.mu.Unlock()
		return paint.ImageOp{}, false
	}
	a.loadingImg[game.Id] = true
	a.mu.Unlock()

	thumbW, thumbH := CoverThumbDimensions(quality)
	if isDetail || thumbW == 0 {
		thumbW, thumbH = 180, 270
	}

	go func(g domain.UnifiedGame, tw, th int) {
		a.decodeSem <- struct{}{}
		defer func() { <-a.decodeSem }()

		coverPath := g.CoverPath
		if coverPath == "" {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			resolved, _ := a.svc.EnsureCover(ctx, &g)
			cancel()
			coverPath = resolved
		}

		var img *image.RGBA
		var err error
		if coverPath != "" {
			img, err = covers.DecodeThumbnail(coverPath, tw, th)
		}

		a.mu.Lock()
		delete(a.loadingImg, g.Id)
		if coverPath != "" && coverPath != g.CoverPath {
			for i := range a.rawGames {
				if a.rawGames[i].Id == g.Id {
					a.rawGames[i].CoverPath = coverPath
					a.rawGames[i].CatalogCoverUrl = ""
					break
				}
			}
			for i := range a.allGames {
				if a.allGames[i].Id == g.Id {
					a.allGames[i].CoverPath = coverPath
					a.allGames[i].CatalogCoverUrl = ""
					break
				}
			}
			for i := range a.filtered {
				if a.filtered[i].Id == g.Id {
					a.filtered[i].CoverPath = coverPath
					a.filtered[i].CatalogCoverUrl = ""
					break
				}
			}
		}
		if err != nil || img == nil {
			a.failedImg[g.Id] = true
			a.mu.Unlock()
			return
		}
		imgOp := paint.NewImageOp(img)
		imgOp.Filter = paint.FilterLinear
		a.imageOps[g.Id] = imgOp
		remaining := len(a.loadingImg)
		a.mu.Unlock()

		if remaining == 0 {
			a.svc.ReleasePostSyncMemory()
		}
		w.Invalidate()
	}(game, thumbW, thumbH)

	return paint.ImageOp{}, false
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

				// Row 0: Global Avalonia Header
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
						layout.Stacked(func(gtx layout.Context) layout.Dimensions {
							if !sortDropdownOpen {
								return layout.Dimensions{}
							}
							return a.layoutSortDropdownOverlay(gtx, tier, sortOpt)
						}),
						// Floating Card Size Slider Popover
						layout.Stacked(func(gtx layout.Context) layout.Dimensions {
							if !cardSizePopoverOpen {
								return layout.Dimensions{}
							}
							return a.layoutCardSizePopover(gtx, cardSize)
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

func (a *App) layoutGlobalHeader(gtx layout.Context, tier LayoutTier, winW float64, selGame *domain.UnifiedGame, refreshing bool, ver string) layout.Dimensions {
	if ver == "" {
		ver = "dev"
	}
	var leftItems []layout.FlexChild
	if tier == TierCompact {
		leftItems = append(leftItems,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.avaloniaIconBtn(gtx, &a.btnSidebarToggle, IconMenu, color.NRGBA{}, a.pal.Text, unit.Dp(36))
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
		)
	}
	leftItems = append(leftItems,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.H6(a.theme, "OpenGameHUB")
			lbl.Color = a.pal.Text
			lbl.Font.Weight = font.Bold
			lbl.TextSize = ScaledSp(18, a.fontScale)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
	if winW >= 760 {
		leftItems = append(leftItems,
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Caption(a.theme, ver)
				lbl.Color = a.pal.Muted
				lbl.TextSize = ScaledSp(12, a.fontScale)
				lbl.MaxLines = 1
				return layout.Inset{Top: unit.Dp(3)}.Layout(gtx, lbl.Layout)
			}),
		)
	}

	favIcon := IconHeartOutline
	favCol := a.pal.Muted
	if selGame != nil {
		favCol = a.pal.Text
		if selGame.IsFavorite {
			favIcon = IconHeart
			favCol = a.pal.Favorite
		}
	}

	refreshLabel := i18n.T("RefreshLibrary")
	if refreshing {
		refreshLabel = i18n.T("ScanningLaunchers")
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, leftItems...)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			maxSearchW := gtx.Dp(560)
			if gtx.Constraints.Max.X > maxSearchW {
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = maxSearchW
					gtx.Constraints.Max.X = maxSearchW
					return a.layoutSearchBox(gtx)
				})
			}
			return a.layoutSearchBox(gtx)
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(16)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaIconBtn(gtx, &a.btnConsoleMode, IconConsole, color.NRGBA{}, a.pal.Text, unit.Dp(36))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaIconBtn(gtx, &a.btnHeaderFav, favIcon, color.NRGBA{}, favCol, unit.Dp(36))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaIconBtn(gtx, &a.btnSettings, IconSettings, color.NRGBA{}, a.pal.Text, unit.Dp(36))
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaPrimaryBtn(gtx, &a.btnRefresh, refreshLabel)
				}),
			)
		}),
	)
}

func (a *App) layoutDevMetricsOverlay(gtx layout.Context, mem winapi.MemorySnapshot, loadedCovers int) layout.Dimensions {
	txt := fmt.Sprintf("WS: %.1f MB | Priv: %.1f MB | Heap: %.1f MB | Covers: %d | GC: %d",
		float64(mem.WorkingSetBytes)/(1024*1024),
		float64(mem.PrivateBytes)/(1024*1024),
		float64(mem.GoHeapAllocBytes)/(1024*1024),
		loadedCovers,
		mem.NumGC,
	)
	return widget.Border{Color: a.pal.Border, Width: unit.Dp(1), CornerRadius: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, txt)
			lbl.Color = a.pal.Success
			lbl.TextSize = unit.Sp(11)
			return lbl.Layout(gtx)
		})
		call := macro.Stop()
		paint.FillShape(gtx.Ops, a.pal.Surface, clip.RRect{
			Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), SE: 6, SW: 6, NW: 6, NE: 6,
		}.Op(gtx.Ops))
		call.Add(gtx.Ops)
		return dims
	})
}

func (a *App) layoutSidebar(gtx layout.Context, floating bool) layout.Dimensions {
	if floating {
		r := gtx.Dp(RadiusPanel)
		rr := clip.RRect{Rect: image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, a.pal.DrawerBg, rr.Op(gtx.Ops))
		paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	}

	a.mu.Lock()
	viewKind := a.viewKind
	selColID := a.selectedColID
	selPlat := a.selectedPlat
	totalAll := len(a.allGames)
	favCnt := a.favCount
	instCnt := a.installedCount
	sortOpt := a.sortOpt
	cols := append([]domain.UserCollection(nil), a.collections...)
	platCounts := make(map[domain.Platform]int, len(a.platformCount))
	for k, v := range a.platformCount {
		platCounts[k] = v
	}
	colCounts := make(map[string]int, len(a.colCounts))
	for k, v := range a.colCounts {
		colCounts[k] = v
	}
	a.mu.Unlock()

	inset := layout.Inset{}
	if floating {
		inset = layout.UniformInset(unit.Dp(12))
	}

	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Section 1: Sort label + ComboBox trigger
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Caption(a.theme, i18n.T("Sort"))
				lbl.Color = a.pal.Muted
				lbl.Font.Weight = font.SemiBold
				lbl.TextSize = ScaledSp(11, a.fontScale)
				return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaDropdownTrigger(gtx, &a.btnSort, sortLabel(sortOpt))
				})
			}),
			// Scrollable Platforms + Collections rails
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.theme, &a.sidebarList).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					var items []layout.FlexChild

					// Section 2: Platforms (exact Avalonia order)
					items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Caption(a.theme, i18n.T("Platforms"))
						lbl.Color = a.pal.Muted
						lbl.Font.Weight = font.SemiBold
						lbl.TextSize = ScaledSp(11, a.fontScale)
						return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
					}))

					platOrder := []domain.Platform{
						domain.PlatformUnknown, // represents "All"
						domain.PlatformSteam,
						domain.PlatformEpic,
						domain.PlatformGog,
						domain.PlatformUbisoft,
						domain.PlatformEa,
						domain.PlatformBattleNet,
						domain.PlatformRockstar,
						domain.PlatformRiot,
						domain.PlatformGamePass,
						domain.PlatformCustom,
					}
					for i, p := range platOrder {
						idx := i
						plat := p
						var label string
						active := false
						if idx == 0 {
							label = i18n.T("AllPlatforms")
							active = selPlat == nil
						} else {
							cnt := platCounts[plat]
							if cnt == 0 && (selPlat == nil || *selPlat != plat) {
								continue
							}
							label = fmt.Sprintf("%s (%d)", plat.Label(), cnt)
							active = selPlat != nil && *selPlat == plat
						}
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaRailItem(gtx, &a.platBtns[idx], label, active)
						}))
					}

					// Section 3: Collections header + "+" button
					items = append(items,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(14), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lbl := material.Caption(a.theme, i18n.T("Collections"))
										lbl.Color = a.pal.Muted
										lbl.Font.Weight = font.SemiBold
										lbl.TextSize = ScaledSp(11, a.fontScale)
										return lbl.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return a.avaloniaStyledBtn(gtx, &a.btnNewCol, "+", color.NRGBA{}, a.pal.Border, a.pal.Text, font.SemiBold, layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(9), Right: unit.Dp(9)}, unit.Dp(RadiusButton), false)
									}),
								)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaRailItem(gtx, &a.btnAll, i18n.T("AllGames", totalAll), viewKind == domain.ViewAllGames)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaRailItem(gtx, &a.btnFav, i18n.T("FavoritesCount", favCnt), viewKind == domain.ViewFavorites)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaRailItem(gtx, &a.btnInst, i18n.T("InstalledCount", instCnt), viewKind == domain.ViewInstalled)
						}),
					)

					for i, col := range cols {
						if i >= len(a.colBtns) {
							break
						}
						idx := i
						c := col
						active := viewKind == domain.ViewUserCollection && selColID == c.Id
						label := i18n.T("CollectionWithCount", c.Name, colCounts[c.Id])
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaRailItem(gtx, &a.colBtns[idx], label, active)
						}))
					}

					if viewKind == domain.ViewUserCollection && selColID != "" {
						items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return a.avaloniaGhostBtn(gtx, &a.btnRenameCol, i18n.T("RenameCollection"))
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return a.avaloniaStyledBtn(gtx, &a.btnDelCol, i18n.T("DeleteCollection"), color.NRGBA{}, a.pal.Danger, a.pal.Danger, font.Medium, layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(8), Right: unit.Dp(8)}, unit.Dp(RadiusButton), false)
									}),
								)
							})
						}))
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
				})
			}),
		)
	})
}

func (a *App) layoutSortDropdownOverlay(gtx layout.Context, tier LayoutTier, current domain.SortOption) layout.Dimensions {
	menuW := gtx.Dp(228)
	if tier == TierMedium {
		menuW = gtx.Dp(196)
	} else if tier == TierCompact {
		menuW = gtx.Dp(228)
	}
	return layout.NW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(60)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = menuW
			gtx.Constraints.Max.X = menuW

			macro := op.Record(gtx.Ops)
			dims := layout.UniformInset(unit.Dp(6)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for i := 0; i < len(a.sortOptionBtns); i++ {
					opt := domain.SortOption(i)
					idx := i
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaRailItem(gtx, &a.sortOptionBtns[idx], sortLabel(opt), current == opt)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
			call := macro.Stop()

			r := gtx.Dp(RadiusPanel)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, a.pal.DrawerBg, rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
			call.Add(gtx.Ops)
			return dims
		})
	})
}

func (a *App) layoutCardSizePopover(gtx layout.Context, cardSize float64) layout.Dimensions {
	popW := gtx.Dp(236)
	return layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(44), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = popW
			gtx.Constraints.Max.X = popW

			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(12), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									lbl := material.Caption(a.theme, i18n.T("GridCardSize"))
									lbl.Color = a.pal.Text
									lbl.Font.Weight = font.SemiBold
									lbl.TextSize = ScaledSp(12, a.fontScale)
									return lbl.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.Caption(a.theme, fmt.Sprintf("%.0f px", cardSize))
									lbl.Color = a.pal.Muted
									lbl.TextSize = ScaledSp(11, a.fontScale)
									return lbl.Layout(gtx)
								}),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.avaloniaStyledBtn(gtx, &a.btnCardSmaller, "-", a.pal.SurfaceAlt, a.pal.Border, a.pal.Text, font.Bold, layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(10), Right: unit.Dp(10)}, unit.Dp(RadiusButton), false)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								sl := material.Slider(a.theme, &a.cardSizeSlider)
								sl.Color = a.pal.Accent
								return sl.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.avaloniaStyledBtn(gtx, &a.btnCardLarger, "+", a.pal.SurfaceAlt, a.pal.Border, a.pal.Text, font.Bold, layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(10), Right: unit.Dp(10)}, unit.Dp(RadiusButton), false)
							}),
						)
					}),
				)
			})
			call := macro.Stop()

			r := gtx.Dp(RadiusPanel)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, a.pal.DrawerBg, rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
			call.Add(gtx.Ops)
			return dims
		})
	})
}

func (a *App) layoutMain(gtx layout.Context, w *app.Window, tier LayoutTier) layout.Dimensions {
	a.mu.Lock()
	page := a.page
	totalPages := a.totalPagesLocked()
	filteredCount := len(a.filtered)
	statusMsg := a.statusMsg
	viewMode := a.viewMode
	cardSize := a.cardSize
	selID := a.selectedGameID
	pageGamesCount := len(a.currentPageGamesLocked())
	a.mu.Unlock()

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Secondary Toolbar (StatusText left; Resize + Add Custom + Grid/List right)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var rightControls []layout.FlexChild
				if viewMode == domain.ViewModeGrid {
					rightControls = append(rightControls,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaIconBtn(gtx, &a.btnCardSizeToggle, IconResize, color.NRGBA{}, a.pal.Text, unit.Dp(36))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					)
				}
				rightControls = append(rightControls,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaGhostBtn(gtx, &a.btnAddCustom, "+ "+i18n.T("AddCustomGameShort"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if viewMode == domain.ViewModeGrid {
							return a.avaloniaPrimaryBtn(gtx, &a.btnGridView, i18n.T("ViewGrid"))
						}
						return a.avaloniaGhostBtn(gtx, &a.btnGridView, i18n.T("ViewGrid"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if viewMode == domain.ViewModeList {
							return a.avaloniaPrimaryBtn(gtx, &a.btnListView, i18n.T("ViewList"))
						}
						return a.avaloniaGhostBtn(gtx, &a.btnListView, i18n.T("ViewList"))
					}),
				)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Caption(a.theme, statusMsg)
						lbl.Color = a.pal.Muted
						lbl.TextSize = ScaledSp(12, a.fontScale)
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, rightControls...)
					}),
				)
			})
		}),
		// Dynamic Viewport (measures available size and computes Avalonia GridMetrics / ListPageSize)
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			pxPerDp := float64(gtx.Metric.PxPerDp)
			if pxPerDp <= 0 {
				pxPerDp = 1
			}
			vpW := float64(gtx.Constraints.Max.X) / pxPerDp
			vpH := float64(gtx.Constraints.Max.Y) / pxPerDp

			a.mu.Lock()
			a.updateViewportMetricsLocked(vpW, vpH)
			renderGames := append([]domain.UnifiedGame(nil), a.currentRenderGamesLocked()...)
			metrics := a.gridMetrics
			a.mu.Unlock()

			if viewMode == domain.ViewModeList {
				return a.layoutListView(gtx, w, renderGames, selID)
			}
			_ = metrics
			return a.layoutGrid(gtx, w, renderGames, selID, cardSize)
		}),
		// Bottom Pagination Bar (Avalonia MainWindow Row 2: Previous | Page X of Y | Next)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				summary := i18n.T("ShowingGamesCount")
				if filteredCount > 0 {
					summary = i18n.T("ShowingGamesPage", page+1, totalPages, pageGamesCount, filteredCount)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if page <= 0 {
							return a.avaloniaStyledBtn(gtx, &a.btnPrevPage, i18n.T("PreviousPage"), color.NRGBA{}, a.pal.Border, a.pal.Muted, font.Medium, layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(14), Right: unit.Dp(14)}, unit.Dp(RadiusButton), false)
						}
						return a.avaloniaGhostBtn(gtx, &a.btnPrevPage, i18n.T("PreviousPage"))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							lbl := material.Caption(a.theme, summary)
							lbl.Color = a.pal.Muted
							lbl.TextSize = ScaledSp(12, a.fontScale)
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if page+1 >= totalPages {
							return a.avaloniaStyledBtn(gtx, &a.btnNextPage, i18n.T("NextPage"), color.NRGBA{}, a.pal.Border, a.pal.Muted, font.Medium, layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(14), Right: unit.Dp(14)}, unit.Dp(RadiusButton), false)
						}
						return a.avaloniaGhostBtn(gtx, &a.btnNextPage, i18n.T("NextPage"))
					}),
				)
			})
		}),
	)
}

func (a *App) layoutUpdateBanner(gtx layout.Context, tag string, installing bool) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(a.theme, i18n.T("AppUpdateBannerMessage", tag))
						lbl.Color = a.pal.Text
						lbl.Font.Weight = font.Medium
						lbl.TextSize = ScaledSp(13, a.fontScale)
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaPrimaryBtn(gtx, &a.btnUpdateNow, i18n.T("AppUpdateInstallNow"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaGhostBtn(gtx, &a.btnUpdateLater, i18n.T("AppUpdateDismissLater"))
					}),
				)
			}))
			if installing {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaProgressBar(gtx, unit.Dp(3), -1)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
		call := macro.Stop()
		r := gtx.Dp(RadiusPanel)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, a.pal.BgBanner, rr.Op(gtx.Ops))
		paint.FillShape(gtx.Ops, a.pal.BorderBanner, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		call.Add(gtx.Ops)
		return dims
	})
}

func (a *App) layoutSearchBox(gtx layout.Context) layout.Dimensions {
	focused := gtx.Focused(&a.searchEditor)
	borderCol := a.pal.Border
	if focused {
		borderCol = a.pal.Accent
	}
	hasText := a.searchEditor.Text() != ""

	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		var items []layout.FlexChild
		items = append(items,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return DrawIcon(gtx, IconSearch, unit.Dp(15), a.pal.Muted)
			}),
			layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(a.theme, &a.searchEditor, i18n.T("SearchPlaceholder"))
				ed.Color = a.pal.Text
				ed.HintColor = a.pal.Muted
				ed.TextSize = ScaledSp(13, a.fontScale)
				return ed.Layout(gtx)
			}),
		)
		if hasText {
			items = append(items,
				layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaIconBtn(gtx, &a.btnSearchClear, IconClose, color.NRGBA{}, a.pal.Muted, unit.Dp(24))
				}),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, items...)
	})
	call := macro.Stop()

	origH := dims.Size.Y
	minH := gtx.Dp(40)
	if dims.Size.Y < minH {
		dims.Size.Y = minH
	}
	if gtx.Constraints.Max.X > dims.Size.X && gtx.Constraints.Max.X < 10000 {
		dims.Size.X = gtx.Constraints.Max.X
	}

	r := gtx.Dp(RadiusInput)
	rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
	paint.FillShape(gtx.Ops, a.pal.SurfaceAlt, rr.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	if offY := (dims.Size.Y - origH) / 2; offY > 0 {
		st := op.Offset(image.Pt(0, offY)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	return dims
}

func (a *App) layoutGrid(gtx layout.Context, w *app.Window, games []domain.UnifiedGame, selectedID string, cardSize float64) layout.Dimensions {
	if len(games) == 0 {
		lbl := material.Body1(a.theme, i18n.T("NoGamesFound"))
		lbl.Color = a.pal.Muted
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	cardW := gtx.Dp(unit.Dp(cardSize))
	gap := gtx.Dp(12)
	cols := ComputeGridColumns(gtx.Constraints.Max.X, cardW, gap)
	rows := (len(games) + cols - 1) / cols

	return material.List(a.theme, &a.gridList).Layout(gtx, rows, func(gtx layout.Context, row int) layout.Dimensions {
		start := row * cols
		children := make([]layout.FlexChild, 0, cols)
		for c := 0; c < cols; c++ {
			idx := start + c
			if idx >= len(games) {
				break
			}
			game := games[idx]
			clickIdx := idx
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.layoutGameCard(gtx, w, game, &a.cardClicks[clickIdx], game.Id == selectedID, cardSize)
				})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	})
}

func (a *App) layoutGameCard(gtx layout.Context, w *app.Window, game domain.UnifiedGame, click *widget.Clickable, selected bool, cardSize float64) layout.Dimensions {
	cardW := gtx.Dp(unit.Dp(cardSize))
	imgH := int(float64(cardW) * 1.32)
	cardH := imgH + gtx.Dp(54)
	gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))

	borderCol := a.pal.Border
	if selected {
		borderCol = a.pal.Accent
	}

	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, a.pal.Surface, clip.RRect{
			Rect: image.Rect(0, 0, cardW, cardH), SE: 8, SW: 8, NW: 8, NE: 8,
		}.Op(gtx.Ops))

		return widget.Border{Color: borderCol, Width: unit.Dp(2), CornerRadius: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(cardW, imgH))
					if imgOp, ok := a.ensureCoverLoaded(game, w, false); ok {
						return widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
					}
					pCol := PlatformColor(game.Platform)
					pCol.A = 45
					paint.FillShape(gtx.Ops, pCol, clip.Rect{Max: image.Pt(cardW, imgH)}.Op())
					lbl := material.Caption(a.theme, game.Platform.Label())
					lbl.Color = a.pal.Muted
					return layout.Center.Layout(gtx, lbl.Layout)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(6), Left: unit.Dp(8), Right: unit.Dp(8), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Caption(a.theme, truncate(game.Title, 22))
								lbl.Color = a.pal.Text
								lbl.Font.Weight = font.Medium
								lbl.TextSize = ScaledSp(12, a.fontScale)
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								status := "Cloud"
								statusCol := a.pal.Muted
								if game.IsInstalled {
									status = i18n.T("Installed")
									statusCol = a.pal.Success
								}
								if game.IsFavorite {
									status = "* " + status
									statusCol = a.pal.Warning
								}
								extra := ""
								if len(game.AlternateListings) > 0 {
									extra = fmt.Sprintf(" +%d", len(game.AlternateListings))
								}
								lbl := material.Caption(a.theme, game.Platform.Label()+extra+" · "+status)
								lbl.Color = statusCol
								lbl.TextSize = ScaledSp(10, a.fontScale)
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}),
						)
					})
				}),
			)
		})
	})
}

func (a *App) layoutListView(gtx layout.Context, w *app.Window, games []domain.UnifiedGame, selectedID string) layout.Dimensions {
	if len(games) == 0 {
		lbl := material.Body1(a.theme, i18n.T("NoGamesFound"))
		lbl.Color = a.pal.Muted
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	return material.List(a.theme, &a.gridList).Layout(gtx, len(games), func(gtx layout.Context, idx int) layout.Dimensions {
		game := games[idx]
		selected := game.Id == selectedID
		borderCol := a.pal.Border
		if selected {
			borderCol = a.pal.Accent
		}
		return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.cardClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				macro := op.Record(gtx.Ops)
				dims := widget.Border{Color: borderCol, Width: unit.Dp(1), CornerRadius: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								tw, th := gtx.Dp(48), gtx.Dp(70)
								gtx.Constraints = layout.Exact(image.Pt(tw, th))
								if imgOp, ok := a.ensureCoverLoaded(game, w, false); ok {
									return widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
								}
								pCol := PlatformColor(game.Platform)
								pCol.A = 60
								paint.FillShape(gtx.Ops, pCol, clip.Rect{Max: image.Pt(tw, th)}.Op())
								return layout.Dimensions{Size: image.Pt(tw, th)}
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										lbl := material.Body1(a.theme, game.Title)
										lbl.Color = a.pal.Text
										lbl.Font.Weight = font.Medium
										lbl.TextSize = ScaledSp(14, a.fontScale)
										lbl.MaxLines = 1
										return lbl.Layout(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										st := "Cloud"
										if game.IsInstalled {
											st = i18n.T("Installed")
										}
										lbl := material.Caption(a.theme, fmt.Sprintf("%s · %s · %.1fh", game.Platform.Label(), st, float64(game.PlaytimeMinutes)/60.0))
										lbl.Color = a.pal.Muted
										lbl.TextSize = ScaledSp(11, a.fontScale)
										return lbl.Layout(gtx)
									}),
								)
							}),
						)
					})
				})
				call := macro.Stop()
				paint.FillShape(gtx.Ops, a.pal.Surface, clip.RRect{
					Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), SE: 8, SW: 8, NW: 8, NE: 8,
				}.Op(gtx.Ops))
				call.Add(gtx.Ops)
				return dims
			})
		})
	})
}

func (a *App) checkUpdatesInBackground(w *app.Window, currentVersion string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rel, err := updates.GetLatestRelease(ctx, nil)
	if err != nil || rel == nil {
		return
	}
	if updates.CompareVersions(rel.TagName, currentVersion) > 0 {
		a.mu.Lock()
		a.pendingUpdate = rel
		a.updateBannerOpen = true
		a.mu.Unlock()
		w.Invalidate()
	}
}

func (a *App) installUpdateAsync(w *app.Window, rel updates.ReleaseInfo) {
	a.mu.Lock()
	a.statusMsg = "Downloading update " + rel.TagName + "..."
	a.mu.Unlock()
	w.Invalidate()

	logging.Infof("downloading update %s (%s)", rel.TagName, rel.AssetName)
	destDir := filepath.Join(os.TempDir(), "OpenGameHUB", "updates")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	installerPath, err := updates.DownloadAndVerifyInstaller(ctx, nil, rel, destDir)
	cancel()

	if err != nil {
		if errors.Is(err, updates.ErrNoChecksum) {
			logging.Warnf("update %s has no sha256 asset; opening release page", rel.TagName)
		} else {
			logging.Errorf("update download/verify failed for %s: %v", rel.TagName, err)
		}
		_ = winapi.ShellExecuteOpen(rel.HTMLURL)
		a.mu.Lock()
		a.updateInstalling = false
		a.updateBannerOpen = false
		a.statusMsg = "Opened release " + rel.TagName
		a.mu.Unlock()
		w.Invalidate()
		return
	}

	exePath, _ := os.Executable()
	if err := updates.LaunchSilentUpdateAndRelaunch(installerPath, exePath); err != nil {
		logging.Errorf("failed to launch silent updater: %v", err)
		_ = winapi.ShellExecuteOpen(rel.HTMLURL)
		a.mu.Lock()
		a.updateInstalling = false
		a.statusMsg = "Update launch failed: " + err.Error()
		a.mu.Unlock()
		w.Invalidate()
		return
	}

	logging.Infof("verified update %s; closing app to apply", rel.TagName)
	w.Perform(system.ActionClose)
}

func sortLabel(opt domain.SortOption) string {
	switch opt {
	case domain.SortLastPlayedDesc:
		return i18n.T("SortLastPlayedDesc")
	case domain.SortTitleDesc:
		return i18n.T("SortTitleDesc")
	case domain.SortPlatform:
		return i18n.T("SortPlatform")
	case domain.SortInstalledFirst:
		return i18n.T("SortInstalledFirst")
	case domain.SortPlaytimeDesc:
		return i18n.T("SortPlaytimeDesc")
	default:
		return i18n.T("SortTitleAsc")
	}
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "..."
}

// Keep storage import referenced when preferences transfer is wired in settings_view.go
var _ = storage.PreferencesFormatVersion
