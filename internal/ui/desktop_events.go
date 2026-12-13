package ui

import (
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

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
				a.requestLaunchOrInstallLocked(w, gameCopy)
			}
		}
		a.mu.Unlock()
	}
}

func (a *App) handleEvents(gtx layout.Context, w *app.Window) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.activeModal != modalNone {
		a.handleModalEventsLocked(gtx, w)
		return
	}

	if a.console.active {
		a.handleConsoleEventsLocked(gtx, w)
		return
	}

	// Drain pointer events absorbed by open popover surfaces so internal clicks never close them.
	for {
		if _, ok := gtx.Event(pointer.Filter{
			Target: &a.popoverSurfaceTag,
			Kinds:  pointer.Press | pointer.Release | pointer.Drag,
		}); !ok {
			break
		}
	}

	if a.btnOverlayDismiss.Clicked(gtx) && !a.cardSizeSlider.Dragging() {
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
		if a.services != nil && a.services.Collections != nil {
			if err := a.services.Collections.Delete(a.selectedColID); err == nil {
				a.reloadCollectionsLocked()
				a.viewKind = domain.ViewAllGames
				a.selectedColID = ""
				a.applyFilterLocked()
			}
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
		if a.cardSizePopoverOpen {
			a.cardSizeSlider.SetValue(a.cardSize)
		}
		a.sortDropdownOpen = false
	}
	for i, preset := range cardSizePresets {
		if a.btnCardPreset[i].Clicked(gtx) {
			a.cardSize = ClampCardSize(preset)
			a.cardSizeSlider.SetValue(a.cardSize)
			a.persistDisplayPrefsLocked()
		}
	}
	if a.btnCardSmaller.Clicked(gtx) {
		a.cardSize = ClampCardSize(a.cardSize - 16)
		a.cardSizeSlider.SetValue(a.cardSize)
		a.persistDisplayPrefsLocked()
	}
	if a.btnCardLarger.Clicked(gtx) {
		a.cardSize = ClampCardSize(a.cardSize + 16)
		a.cardSizeSlider.SetValue(a.cardSize)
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
			a.requestLaunchOrInstallLocked(w, g)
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
				a.requestLaunchOrInstallLocked(w, g)
			} else {
				a.lastCardClickID = g.Id
				a.lastCardClickAt = now
				a.selectedGameID = g.Id
			}
		}
	}

	if a.btnCloseDetail.Clicked(gtx) {
		a.detailOpen = false
	}

	if sel := a.selectedGameLocked(); sel != nil {
		selCopy := *sel
		if a.btnLaunch.Clicked(gtx) {
			a.requestLaunchOrInstallLocked(w, selCopy)
		}
		if a.btnToggleFav.Clicked(gtx) {
			a.toggleFavoriteLocked(selCopy)
		}
		if a.btnChooseStore.Clicked(gtx) && len(selCopy.AlternateListings) > 0 {
			a.storeChoiceTitle = selCopy.Title
			a.storeChoiceGames = domain.DistinctStoreListings(selCopy)
			a.activeModal = modalStoreChoice
		}
		if a.btnOpenFolder.Clicked(gtx) && selCopy.InstallPath != "" {
			if a.services != nil && a.services.Launcher != nil {
				_ = a.services.Launcher.OpenFolder(selCopy.InstallPath)
			}
		}
		if a.btnChangeCover.Clicked(gtx) {
			a.pickAndSetCustomCover(w, selCopy)
		}
		if a.btnResetCover.Clicked(gtx) && selCopy.HasCustomCover {
			a.resetCustomCoverAsync(w, selCopy)
		}
		if a.btnDeleteCustom.Clicked(gtx) && selCopy.Platform == domain.PlatformCustom {
			if a.services != nil && a.services.CustomGames != nil {
				if err := a.services.CustomGames.DeleteCustomGame(selCopy.Id); err == nil {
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
		}
		for i, col := range a.collections {
			if i >= len(a.detailColClicks) {
				break
			}
			if a.detailColClicks[i].Clicked(gtx) {
				if a.memberships[selCopy.Id] == nil {
					a.memberships[selCopy.Id] = make(map[string]struct{})
				}
				_, exists := a.memberships[selCopy.Id][col.Id]
				nextMember := !exists
				if a.services != nil && a.services.Collections != nil {
					_ = a.services.Collections.SetMembership(selCopy.Id, col.Id, nextMember)
				}
				if nextMember {
					a.memberships[selCopy.Id][col.Id] = struct{}{}
				} else {
					delete(a.memberships[selCopy.Id], col.Id)
				}
				if a.viewKind == domain.ViewUserCollection {
					a.applyFilterLocked()
				}
			}
		}
	}
}
