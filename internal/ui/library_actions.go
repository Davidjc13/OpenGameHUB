package ui

import (
	"context"
	"fmt"
	"math"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/widget"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

func (a *App) LoadInitial() {
	if a.services == nil || a.services.Library == nil {
		return
	}
	games, err := a.services.Library.LoadCachedGames()
	var cols []domain.UserCollection
	var members map[string]map[string]struct{}
	if a.services.Collections != nil {
		cols, _ = a.services.Collections.List()
		members, _ = a.services.Collections.MembershipSet()
	}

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
	a.sortOpt = domain.ResolveDefaultSort(games)
	a.rebuildGroupedAndFilterLocked()
	a.statusMsg = i18n.T("GamesInLibrary", len(a.allGames))
	a.memSnap = a.captureMemorySnapshot()
}

func (a *App) captureMemorySnapshot() application.MemorySnapshot {
	if a.services != nil && a.services.Memory != nil {
		return a.services.Memory.CaptureSnapshot()
	}
	return application.MemorySnapshot{}
}

func (a *App) releasePostSyncMemory() {
	if a.services != nil && a.services.Library != nil {
		a.services.Library.ReleasePostSyncMemory()
	}
}

func (a *App) logInfof(format string, args ...any) {
	if a.services != nil && a.services.Logger != nil {
		a.services.Logger.Infof(format, args...)
	}
}

func (a *App) logWarnf(format string, args ...any) {
	if a.services != nil && a.services.Logger != nil {
		a.services.Logger.Warnf(format, args...)
	}
}

func (a *App) logErrorf(format string, args ...any) {
	if a.services != nil && a.services.Logger != nil {
		a.services.Logger.Errorf(format, args...)
	}
}

func (a *App) setViewModeLocked(mode domain.LibraryViewMode) {
	a.viewMode = mode
	a.persistDisplayPrefsLocked()
}

func (a *App) persistDisplayPrefsLocked() {
	if a.services == nil || a.services.Settings == nil {
		return
	}
	cur := a.services.Settings.Current()
	cur.LibraryViewMode = a.viewMode
	cur.GridCardSize = a.cardSize
	_ = a.services.Settings.Save(cur)
}

func (a *App) toggleFavoriteLocked(sel domain.UnifiedGame) {
	if a.services == nil || a.services.Library == nil {
		return
	}
	nextFav := !sel.IsFavorite
	if err := a.services.Library.ToggleFavorite(sel.Id, nextFav); err == nil {
		for idx := range a.rawGames {
			if a.rawGames[idx].Id == sel.Id {
				a.rawGames[idx].IsFavorite = nextFav
				break
			}
		}
		a.rebuildGroupedAndFilterLocked()
	}
}

// UninstalledInstallTargets returns every distinct uninstalled store listing for game.
func UninstalledInstallTargets(game domain.UnifiedGame) []domain.UnifiedGame {
	return domain.DistinctUninstalledInstallTargets(game)
}

func uninstalledInstallTargets(game domain.UnifiedGame) []domain.UnifiedGame {
	return UninstalledInstallTargets(game)
}

func (a *App) requestLaunchOrInstallLocked(w *app.Window, game domain.UnifiedGame) {
	if game.IsInstalled {
		a.launchGameFromUI(w, game)
		return
	}
	targets := UninstalledInstallTargets(game)
	if len(targets) > 1 {
		a.storeChoiceTitle = game.Title
		a.storeChoiceGames = targets
		a.activeModal = modalStoreChoice
		return
	}
	if len(targets) == 1 {
		a.launchGameFromUI(w, targets[0])
		return
	}
	a.launchGameFromUI(w, game)
}

func (a *App) launchGameFromUI(w *app.Window, game domain.UnifiedGame) {
	a.statusMsg = "Launching " + game.Title + "..."
	if a.services == nil || a.services.Library == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := a.services.Library.LaunchAndRecord(ctx, game)
		cancel()

		a.mu.Lock()
		if err != nil {
			a.statusMsg = "Launch error: " + err.Error()
		} else {
			a.statusMsg = "Launched " + game.Title
		}
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}

		if err == nil && game.IsInstalled {
			a.trackPlaySessionAsync(w, game)
		}
	}()
}

func (a *App) trackPlaySessionAsync(w *app.Window, game domain.UnifiedGame) {
	if a.services == nil || a.services.Library == nil {
		return
	}
	res, err := a.services.Library.TrackPlaySession(context.Background(), game)
	if err != nil || res.ElapsedMinutes <= 0 {
		return
	}
	now := res.LastPlayed
	if now.IsZero() {
		now = time.Now().UTC()
	}
	a.mu.Lock()
	for i := range a.rawGames {
		if a.rawGames[i].Id == game.Id {
			a.rawGames[i].PlaytimeMinutes += res.ElapsedMinutes
			t := now
			a.rawGames[i].LastPlayed = &t
		}
	}
	a.rebuildGroupedAndFilterLocked()
	a.mu.Unlock()
	if w != nil {
		w.Invalidate()
	}
}

func (a *App) runRefreshAsync(w *app.Window) {
	if a.services == nil || a.services.Library == nil {
		a.mu.Lock()
		a.refreshing = false
		a.mu.Unlock()
		return
	}
	games, stats, err := a.services.Library.RefreshLibrary(context.Background())
	snap := a.captureMemorySnapshot()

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
	if w != nil {
		w.Invalidate()
	}
}

func (a *App) reloadCollectionsLocked() {
	if a.services == nil || a.services.Collections == nil {
		return
	}
	if cols, err := a.services.Collections.List(); err == nil {
		a.collections = cols
	}
	if mem, err := a.services.Collections.MembershipSet(); err == nil && mem != nil {
		a.memberships = mem
	}
}

func (a *App) rebuildGroupedAndFilterLocked() {
	a.allGames = domain.GroupByTitle(a.rawGames)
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

	a.filtered = domain.ApplyFilterPipeline(a.allGames, domain.FilterOptions{
		ViewKind:          a.viewKind,
		Platform:          a.selectedPlat,
		MatchAlternates:   true,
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
// partially-visible preview row in Grid mode.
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

func (a *App) pickAndSetCustomCover(w *app.Window, game domain.UnifiedGame) {
	if a.services == nil || a.services.Dialogs == nil || a.services.Library == nil {
		return
	}
	go func() {
		filePath, err := a.services.Dialogs.OpenImage()
		if err != nil || filePath == "" {
			return
		}
		gCopy := game
		err = a.services.Library.SetCustomCover(&gCopy, filePath)
		a.mu.Lock()
		if err != nil {
			a.statusMsg = i18n.T("CoverUpdateFailedDetail", err.Error())
		} else {
			delete(a.imageOps, gCopy.Id)
			delete(a.failedImg, gCopy.Id)
			for i := range a.rawGames {
				if a.rawGames[i].Id == gCopy.Id {
					a.rawGames[i].CoverPath = gCopy.CoverPath
					a.rawGames[i].HasCustomCover = true
				}
			}
			a.rebuildGroupedAndFilterLocked()
			a.statusMsg = i18n.T("CoverUpdated", gCopy.Title)
		}
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
	}()
}

func (a *App) resetCustomCoverAsync(w *app.Window, game domain.UnifiedGame) {
	if a.services == nil || a.services.Library == nil {
		return
	}
	go func() {
		gCopy := game
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		newPath, err := a.services.Library.ResetCustomCover(ctx, &gCopy)
		cancel()

		a.mu.Lock()
		if err != nil {
			a.statusMsg = i18n.T("CoverUpdateFailedDetail", err.Error())
		} else {
			delete(a.imageOps, gCopy.Id)
			delete(a.failedImg, gCopy.Id)
			for i := range a.rawGames {
				if a.rawGames[i].Id == gCopy.Id {
					a.rawGames[i].CoverPath = newPath
					a.rawGames[i].HasCustomCover = false
				}
			}
			a.rebuildGroupedAndFilterLocked()
			if newPath == "" {
				a.statusMsg = i18n.T("CoverResetNoReplacement", gCopy.Title)
			} else {
				a.statusMsg = i18n.T("CoverReset", gCopy.Title)
			}
		}
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
	}()
}

func (a *App) checkUpdatesInBackground(w *app.Window, currentVersion string) {
	if a.services == nil || a.services.Updates == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rel, err := a.services.Updates.CheckForUpdate(ctx, currentVersion)
	if err != nil || rel == nil {
		return
	}
	a.mu.Lock()
	a.pendingUpdate = rel
	a.updateBannerOpen = true
	a.mu.Unlock()
	if w != nil {
		w.Invalidate()
	}
}

func (a *App) installUpdateAsync(w *app.Window, rel application.ReleaseInfo) {
	if a.services == nil || a.services.Updates == nil {
		return
	}
	a.mu.Lock()
	a.statusMsg = "Downloading update " + rel.TagName + "..."
	a.mu.Unlock()
	if w != nil {
		w.Invalidate()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	err := a.services.Updates.InstallUpdate(ctx, &rel, nil)
	cancel()

	if err != nil {
		a.mu.Lock()
		a.updateInstalling = false
		a.updateBannerOpen = false
		a.statusMsg = "Opened release " + rel.TagName
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
		return
	}

	a.logInfof("verified update %s; closing app to apply", rel.TagName)
	if w != nil {
		w.Perform(system.ActionClose)
	}
}
