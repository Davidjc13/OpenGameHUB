package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"runtime/debug"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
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

	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

const (
	pageSize       = 24
	coverThumbW    = 160
	coverThumbH    = 240
	maxCachedCover = 32
)

var (
	colBg        = color.NRGBA{R: 15, G: 17, B: 23, A: 255}
	colSidebar   = color.NRGBA{R: 20, G: 24, B: 33, A: 255}
	colSurface   = color.NRGBA{R: 26, G: 31, B: 44, A: 255}
	colCardHover = color.NRGBA{R: 36, G: 43, B: 60, A: 255}
	colAccent    = color.NRGBA{R: 59, G: 130, B: 246, A: 255}
	colGreen     = color.NRGBA{R: 34, G: 197, B: 94, A: 255}
	colAmber     = color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	colText      = color.NRGBA{R: 235, G: 240, B: 248, A: 255}
	colMuted     = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
	colBorder    = color.NRGBA{R: 45, G: 55, B: 72, A: 255}
)

type App struct {
	svc        *library.Service
	theme      *material.Theme
	coverCache *covers.LRUCache
	decodeSem  chan struct{}

	mu         sync.Mutex
	allGames   []domain.UnifiedGame
	filtered   []domain.UnifiedGame
	imageOps   map[string]paint.ImageOp
	loadingImg map[string]bool
	failedImg  map[string]bool
	refreshing bool
	statusMsg  string
	memSnap    winapi.MemorySnapshot

	// Filter / pagination state
	viewKind       domain.LibraryViewKind
	selectedPlat   *domain.Platform
	sortOpt        domain.SortOption
	page           int
	selectedGameID string
	lastSearch     string

	// Widgets
	searchEditor widget.Editor
	gridList     widget.List
	cardClicks   []widget.Clickable
	btnAll       widget.Clickable
	btnFav       widget.Clickable
	btnInst      widget.Clickable
	btnRefresh   widget.Clickable
	btnPrevPage  widget.Clickable
	btnNextPage  widget.Clickable
	btnSort      widget.Clickable
	btnLaunch    widget.Clickable
	btnToggleFav widget.Clickable
	platBtns     [10]widget.Clickable
}

type RunOptions struct {
	BenchSeconds int
	ShowMetrics  bool
	OnBenchDone  func()
}

func NewApp(svc *library.Service) *App {
	th := material.NewTheme()
	// Avoid loading giant multi-megabyte Windows system fallback fonts (CJK/Symbol)
	// into RAM; use the lightweight embedded Go font collection only.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	th.Palette.Bg = colBg
	th.Palette.Fg = colText
	th.Palette.ContrastBg = colAccent
	th.Palette.ContrastFg = colText

	a := &App{
		svc:        svc,
		theme:      th,
		coverCache: covers.NewLRUCache(maxCachedCover),
		decodeSem:  make(chan struct{}, 2), // max 2 concurrent cover decoders
		imageOps:   make(map[string]paint.ImageOp, maxCachedCover),
		loadingImg: make(map[string]bool),
		failedImg:  make(map[string]bool),
		viewKind:   domain.ViewAllGames,
		sortOpt:    domain.SortTitleAsc,
		cardClicks: make([]widget.Clickable, pageSize),
		memSnap:    winapi.CaptureMemorySnapshot(),
	}
	a.searchEditor.SingleLine = true
	a.searchEditor.Submit = true
	a.gridList.Axis = layout.Vertical
	return a
}

func (a *App) LoadInitial() {
	games, err := a.svc.LoadCachedGames()
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.statusMsg = "DB error: " + err.Error()
		return
	}
	a.allGames = games
	a.sortOpt = library.ResolveDefaultSort(games)
	a.applyFilterLocked()
	a.statusMsg = fmt.Sprintf("Loaded %d cached games", len(games))
	a.memSnap = winapi.CaptureMemorySnapshot()
}

func (a *App) Run(opts RunOptions) error {
	w := new(app.Window)
	w.Option(
		app.Title("OpenGameHUB (Go PoC)"),
		app.Size(unit.Dp(1240), unit.Dp(780)),
	)

	stopTicker := make(chan struct{})
	defer close(stopTicker)

	if opts.ShowMetrics || opts.BenchSeconds > 0 {
		go func() {
			ticker := time.NewTicker(1 * time.Second)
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
			time.Sleep(time.Duration(opts.BenchSeconds) * time.Second)
			debug.FreeOSMemory()
			time.Sleep(250 * time.Millisecond)
			snap := winapi.CaptureMemorySnapshot()
			a.mu.Lock()
			total := len(a.allGames)
			loadedCovers := a.coverCache.Len()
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
			a.handleEvents(gtx, w)
			a.layoutRoot(gtx, w)
			e.Frame(gtx.Ops)
		}
	}
}

func (a *App) handleEvents(gtx layout.Context, w *app.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.btnAll.Clicked(gtx) {
		a.viewKind = domain.ViewAllGames
		a.page = 0
		a.applyFilterLocked()
	}
	if a.btnFav.Clicked(gtx) {
		a.viewKind = domain.ViewFavorites
		a.page = 0
		a.applyFilterLocked()
	}
	if a.btnInst.Clicked(gtx) {
		a.viewKind = domain.ViewInstalled
		a.page = 0
		a.applyFilterLocked()
	}

	for i := 0; i < len(a.platBtns); i++ {
		if a.platBtns[i].Clicked(gtx) {
			if i == 0 {
				a.selectedPlat = nil
			} else {
				p := domain.Platform(i)
				a.selectedPlat = &p
			}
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
		a.sortOpt = (a.sortOpt + 1) % 6
		a.page = 0
		a.applyFilterLocked()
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
		a.statusMsg = "Refreshing library (ephemeral bridge + Go scanners)..."
		go a.runRefreshAsync(w)
	}

	pageGames := a.currentPageGamesLocked()
	for i := range pageGames {
		if i < len(a.cardClicks) && a.cardClicks[i].Clicked(gtx) {
			a.selectedGameID = pageGames[i].Id
		}
	}

	if sel := a.selectedGameLocked(); sel != nil {
		if a.btnLaunch.Clicked(gtx) {
			gameCopy := *sel
			a.statusMsg = "Launching " + gameCopy.Title + "..."
			go func() {
				err := a.svc.LaunchAndRecord(gameCopy)
				a.mu.Lock()
				if err != nil {
					a.statusMsg = "Launch error: " + err.Error()
				} else {
					a.statusMsg = "Launched " + gameCopy.Title
				}
				a.mu.Unlock()
				w.Invalidate()
			}()
		}
		if a.btnToggleFav.Clicked(gtx) {
			nextFav := !sel.IsFavorite
			if err := a.svc.ToggleFavorite(sel.Id, nextFav); err == nil {
				for idx := range a.allGames {
					if a.allGames[idx].Id == sel.Id {
						a.allGames[idx].IsFavorite = nextFav
						break
					}
				}
				a.applyFilterLocked()
			}
		}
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
		a.allGames = games
		a.applyFilterLocked()
		a.statusMsg = fmt.Sprintf("Synced %d games (%d installed) in %.1fs",
			stats.TotalGames, stats.InstalledGames, stats.Duration.Seconds())
	}
	a.mu.Unlock()
	w.Invalidate()
}

func (a *App) applyFilterLocked() {
	a.filtered = library.ApplyFilterPipeline(a.allGames, library.FilterOptions{
		ViewKind:   a.viewKind,
		Platform:   a.selectedPlat,
		SearchText: a.lastSearch,
		Sort:       a.sortOpt,
	})
	if a.page >= a.totalPagesLocked() {
		a.page = 0
	}
	a.pruneCoverOpsLocked()
}

func (a *App) totalPagesLocked() int {
	if len(a.filtered) == 0 {
		return 1
	}
	return (len(a.filtered) + pageSize - 1) / pageSize
}

func (a *App) currentPageGamesLocked() []domain.UnifiedGame {
	start := a.page * pageSize
	if start >= len(a.filtered) {
		return nil
	}
	end := start + pageSize
	if end > len(a.filtered) {
		end = len(a.filtered)
	}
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
	return nil
}

func (a *App) pruneCoverOpsLocked() {
	keep := make(map[string]struct{}, pageSize)
	for _, g := range a.currentPageGamesLocked() {
		keep[g.Id] = struct{}{}
	}
	for id := range a.imageOps {
		if _, ok := keep[id]; !ok {
			delete(a.imageOps, id)
		}
	}
	a.coverCache.Clear()
}

func (a *App) ensureCoverLoaded(game domain.UnifiedGame, w *app.Window) (paint.ImageOp, bool) {
	a.mu.Lock()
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

	go func(g domain.UnifiedGame) {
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
			img, err = covers.DecodeThumbnail(coverPath, coverThumbW, coverThumbH)
		}

		a.mu.Lock()
		delete(a.loadingImg, g.Id)
		if coverPath != "" && coverPath != g.CoverPath {
			for i := range a.allGames {
				if a.allGames[i].Id == g.Id {
					a.allGames[i].CoverPath = coverPath
					break
				}
			}
			for i := range a.filtered {
				if a.filtered[i].Id == g.Id {
					a.filtered[i].CoverPath = coverPath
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

		a.coverCache.Put(g.Id, img)
		if remaining == 0 {
			debug.FreeOSMemory()
		}
		w.Invalidate()
	}(game)

	return paint.ImageOp{}, false
}

func (a *App) layoutRoot(gtx layout.Context, w *app.Window) layout.Dimensions {
	paint.Fill(gtx.Ops, colBg)

	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(210)
			gtx.Constraints.Max.X = gtx.Dp(210)
			return a.layoutSidebar(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.layoutMain(gtx, w)
		}),
	)
}

func (a *App) layoutSidebar(gtx layout.Context) layout.Dimensions {
	paint.FillShape(gtx.Ops, colSidebar, clip.Rect{Max: gtx.Constraints.Max}.Op())

	a.mu.Lock()
	viewKind := a.viewKind
	selPlat := a.selectedPlat
	refreshing := a.refreshing
	totalAll := len(a.allGames)
	a.mu.Unlock()

	return layout.UniformInset(unit.Dp(12)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.H6(a.theme, "OpenGameHUB")
				lbl.Font.Weight = font.Bold
				lbl.Color = colText
				return lbl.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Caption(a.theme, fmt.Sprintf("Go Engine · %d games", totalAll))
				lbl.Color = colMuted
				return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, lbl.Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.sidebarButton(gtx, &a.btnAll, "All Games", viewKind == domain.ViewAllGames)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.sidebarButton(gtx, &a.btnFav, "Favorites", viewKind == domain.ViewFavorites)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.sidebarButton(gtx, &a.btnInst, "Installed", viewKind == domain.ViewInstalled)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Caption(a.theme, "PLATFORMS")
				lbl.Color = colMuted
				return layout.Inset{Top: unit.Dp(14), Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
			}),
		}

		platNames := []string{"All Platforms", "Steam", "Epic", "GOG", "Ubisoft", "EA", "Battle.net", "Rockstar", "Riot", "Game Pass"}
		for i, name := range platNames {
			idx := i
			label := name
			active := (idx == 0 && selPlat == nil) || (idx > 0 && selPlat != nil && int(*selPlat) == idx)
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.sidebarButton(gtx, &a.platBtns[idx], label, active)
			}))
		}

		refreshLabel := "Refresh Library (F5)"
		if refreshing {
			refreshLabel = "Scanning..."
		}
		children = append(children,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.btnRefresh, refreshLabel)
				btn.Background = colAccent
				btn.Color = colText
				return btn.Layout(gtx)
			}),
		)

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (a *App) sidebarButton(gtx layout.Context, clickable *widget.Clickable, label string, active bool) layout.Dimensions {
	bg := colSidebar
	fg := colMuted
	if active {
		bg = colSurface
		fg = colText
	}
	return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		btn := material.Button(a.theme, clickable, label)
		btn.Background = bg
		btn.Color = fg
		btn.TextSize = unit.Sp(13)
		btn.Inset = layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10), Right: unit.Dp(10)}
		return btn.Layout(gtx)
	})
}

func (a *App) layoutMain(gtx layout.Context, w *app.Window) layout.Dimensions {
	a.mu.Lock()
	pageGames := append([]domain.UnifiedGame(nil), a.currentPageGamesLocked()...)
	page := a.page
	totalPages := a.totalPagesLocked()
	filteredCount := len(a.filtered)
	sortOpt := a.sortOpt
	statusMsg := a.statusMsg
	mem := a.memSnap
	selID := a.selectedGameID
	var selGame *domain.UnifiedGame
	if g := a.selectedGameLocked(); g != nil {
		gc := *g
		selGame = &gc
	}
	a.mu.Unlock()

	return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Top toolbar + live memory badge
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.layoutSearchBox(gtx)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							btn := material.Button(a.theme, &a.btnSort, "Sort: "+sortLabel(sortOpt))
							btn.Background = colSurface
							btn.TextSize = unit.Sp(12)
							return btn.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							btn := material.Button(a.theme, &a.btnPrevPage, "<")
							btn.Background = colSurface
							return btn.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := material.Caption(a.theme, fmt.Sprintf(" %d / %d (%d) ", page+1, totalPages, filteredCount))
							lbl.Color = colMuted
							return lbl.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							btn := material.Button(a.theme, &a.btnNextPage, ">")
							btn.Background = colSurface
							return btn.Layout(gtx)
						}),
					)
				})
			}),

			// Live memory metrics strip
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				txt := fmt.Sprintf("RAM Private: %.1f MB  |  WS: %.1f MB  |  Go Heap: %.1f MB  |  Covers LRU: %d/%d  |  %s",
					float64(mem.PrivateBytes)/(1024*1024),
					float64(mem.WorkingSetBytes)/(1024*1024),
					float64(mem.GoHeapAllocBytes)/(1024*1024),
					a.coverCache.Len(),
					maxCachedCover,
					statusMsg,
				)
				lbl := material.Caption(a.theme, txt)
				lbl.Color = colGreen
				return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, lbl.Layout)
			}),

			// Paginated cover grid
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.layoutGrid(gtx, w, pageGames, selID)
			}),

			// Detail action bar
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if selGame == nil {
					return layout.Dimensions{}
				}
				return a.layoutDetailBar(gtx, *selGame)
			}),
		)
	})
}

func (a *App) layoutSearchBox(gtx layout.Context) layout.Dimensions {
	return widget.Border{Color: colBorder, Width: unit.Dp(1), CornerRadius: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(a.theme, &a.searchEditor, "Search library...")
			ed.Color = colText
			ed.HintColor = colMuted
			ed.TextSize = unit.Sp(13)
			return ed.Layout(gtx)
		})
	})
}

func (a *App) layoutGrid(gtx layout.Context, w *app.Window, games []domain.UnifiedGame, selectedID string) layout.Dimensions {
	if len(games) == 0 {
		lbl := material.Body1(a.theme, "No games match the current filter. Click Refresh Library (F5) to scan.")
		lbl.Color = colMuted
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	cardW := gtx.Dp(168)
	gap := gtx.Dp(12)
	cols := (gtx.Constraints.Max.X + gap) / (cardW + gap)
	if cols < 1 {
		cols = 1
	}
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
					return a.layoutGameCard(gtx, w, game, &a.cardClicks[clickIdx], game.Id == selectedID)
				})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	})
}

func (a *App) layoutGameCard(gtx layout.Context, w *app.Window, game domain.UnifiedGame, click *widget.Clickable, selected bool) layout.Dimensions {
	cardW := gtx.Dp(160)
	cardH := gtx.Dp(255)
	gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))

	borderCol := colBorder
	if selected {
		borderCol = colAccent
	}

	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colSurface, clip.RRect{
			Rect: image.Rect(0, 0, cardW, cardH),
			SE:   8, SW: 8, NW: 8, NE: 8,
		}.Op(gtx.Ops))

		return widget.Border{Color: borderCol, Width: unit.Dp(2), CornerRadius: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					imgH := gtx.Dp(196)
					gtx.Constraints = layout.Exact(image.Pt(cardW, imgH))
					if imgOp, ok := a.ensureCoverLoaded(game, w); ok {
						return widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
					}
					paint.FillShape(gtx.Ops, colCardHover, clip.Rect{Max: image.Pt(cardW, imgH)}.Op())
					lbl := material.Caption(a.theme, game.Platform.Label())
					lbl.Color = colMuted
					return layout.Center.Layout(gtx, lbl.Layout)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(6), Left: unit.Dp(8), Right: unit.Dp(8), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Caption(a.theme, truncate(game.Title, 20))
								lbl.Color = colText
								lbl.Font.Weight = font.Medium
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								status := "Cloud"
								statusCol := colMuted
								if game.IsInstalled {
									status = "Installed"
									statusCol = colGreen
								}
								if game.IsFavorite {
									status = "* " + status
									statusCol = colAmber
								}
								lbl := material.Caption(a.theme, game.Platform.Label()+" · "+status)
								lbl.Color = statusCol
								lbl.TextSize = unit.Sp(10)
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

func (a *App) layoutDetailBar(gtx layout.Context, game domain.UnifiedGame) layout.Dimensions {
	return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colSurface, clip.RRect{
			Rect: image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(58)),
			SE:   8, SW: 8, NW: 8, NE: 8,
		}.Op(gtx.Ops))

		return layout.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			actionLabel := "Install"
			if game.IsInstalled {
				actionLabel = "Play"
			}
			favLabel := "Favorite"
			if game.IsFavorite {
				favLabel = "* Favorited"
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					info := fmt.Sprintf("%s  ·  %s  ·  %.1fh",
						game.Title, game.Platform.Label(), float64(game.PlaytimeMinutes)/60.0)
					lbl := material.Body1(a.theme, info)
					lbl.Color = colText
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.btnToggleFav, favLabel)
					btn.Background = colCardHover
					return btn.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.btnLaunch, actionLabel)
					btn.Background = colGreen
					return btn.Layout(gtx)
				}),
			)
		})
	})
}

func sortLabel(opt domain.SortOption) string {
	switch opt {
	case domain.SortLastPlayedDesc:
		return "Last Played"
	case domain.SortTitleDesc:
		return "Z-A"
	case domain.SortPlatform:
		return "Platform"
	case domain.SortInstalledFirst:
		return "Installed"
	case domain.SortPlaytimeDesc:
		return "Playtime"
	default:
		return "A-Z"
	}
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
