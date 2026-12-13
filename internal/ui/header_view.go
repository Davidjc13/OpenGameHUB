package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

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

func (a *App) layoutDevMetricsOverlay(gtx layout.Context, mem application.MemorySnapshot, loadedCovers int) layout.Dimensions {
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

func (a *App) layoutMain(gtx layout.Context, w *app.Window, _ LayoutTier) layout.Dimensions {
	a.mu.Lock()
	page := a.page
	totalPages := a.totalPagesLocked()
	filteredCount := len(a.filtered)
	statusMsg := a.statusMsg
	viewMode := a.viewMode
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
		// Dynamic Viewport (measures available size and computes GridMetrics / ListPageSize)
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
			return a.layoutGrid(gtx, w, renderGames, selID, metrics)
		}),
		// Bottom Pagination Bar (Previous | Page X of Y | Next)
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
