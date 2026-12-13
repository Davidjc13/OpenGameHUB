package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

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

					// Section 2: Platforms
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
										return a.avaloniaSquareTextBtn(gtx, &a.btnNewCol, "+", color.NRGBA{}, a.pal.Border, a.pal.Text, unit.Dp(28))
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
		gtx.Constraints.Min = image.Point{}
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

			r := clampCornerRadius(gtx.Dp(RadiusPanel), dims.Size.X, dims.Size.Y)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, a.pal.DrawerBg, rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
			// Absorb background clicks inside the popover so btnOverlayDismiss underneath never closes it.
			surf := rr.Push(gtx.Ops)
			event.Op(gtx.Ops, &a.popoverSurfaceTag)
			surf.Pop()
			call.Add(gtx.Ops)
			return dims
		})
	})
}

func (a *App) layoutCardSizePopover(gtx layout.Context, w *app.Window, cardSize float64, gridCols int, tier LayoutTier) layout.Dimensions {
	popW := gtx.Dp(288)
	if maxW := gtx.Constraints.Max.X - gtx.Dp(16); maxW > 0 && popW > maxW {
		popW = maxW
	}
	rightInset := unit.Dp(168)
	if tier == TierCompact || gtx.Constraints.Max.X < popW+gtx.Dp(184) {
		rightInset = unit.Dp(8)
	}
	readout := fmt.Sprintf("%.0f px", cardSize)
	if gridCols > 0 {
		readout = fmt.Sprintf("%.0f px · %d cols", cardSize, gridCols)
	}
	presetLabels := [3]string{"S", "M", "L"}

	onChange := func(val float64) {
		a.mu.Lock()
		next := ClampCardSize(val)
		if next != a.cardSize {
			a.cardSize = next
		}
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
	}
	onCommit := func(val float64) {
		a.mu.Lock()
		a.cardSize = ClampCardSize(val)
		a.persistDisplayPrefsLocked()
		a.mu.Unlock()
	}

	rightPx := gtx.Dp(rightInset)
	leftX := gtx.Constraints.Max.X - rightPx - popW
	if leftX < 0 {
		leftX = 0
	}
	topY := gtx.Dp(42)
	padX := gtx.Dp(14)
	padY := gtx.Dp(12)
	row1H := gtx.Dp(24)
	gap1 := gtx.Dp(8)
	sliderH := gtx.Dp(32)
	gap2 := gtx.Dp(10)
	row3H := gtx.Dp(32)
	popH := padY + row1H + gap1 + sliderH + gap2 + row3H + padY
	innerW := popW - 2*padX
	if innerW < gtx.Dp(80) {
		innerW = gtx.Dp(80)
	}

	popOff := op.Offset(image.Pt(leftX, topY)).Push(gtx.Ops)

	// Popover rounded panel background + pointer click blocker (no op.Record macros wrapping the slider).
	r := clampCornerRadius(gtx.Dp(RadiusPanel), popW, popH)
	rr := clip.RRect{Rect: image.Rect(0, 0, popW, popH), NW: r, NE: r, SW: r, SE: r}
	paint.FillShape(gtx.Ops, a.pal.DrawerBg, rr.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	surf := clip.Rect{Max: image.Pt(popW, popH)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.popoverSurfaceTag)
	surf.Pop()

	// Row 1: Title + live px/columns readout pill
	row1Off := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	row1Gtx := gtx
	row1Gtx.Constraints = layout.Constraints{Min: image.Pt(innerW, row1H), Max: image.Pt(innerW, row1H)}
	layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(row1Gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, i18n.T("GridCardSize"))
			lbl.Color = a.pal.Text
			lbl.Font.Weight = font.SemiBold
			lbl.TextSize = ScaledSp(12, a.fontScale)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.avaloniaBadge(gtx, a.pal.SurfaceAlt, a.pal.Muted, readout)
		}),
	)
	row1Off.Pop()

	// Row 2: Full-width AvaloniaSlider positioned directly without macro replay
	row2Off := op.Offset(image.Pt(padX, padY+row1H+gap1)).Push(gtx.Ops)
	sliderGtx := gtx
	sliderGtx.Constraints = layout.Exact(image.Pt(innerW, sliderH))
	a.cardSizeSlider.Layout(sliderGtx, a.pal, onChange, onCommit)
	row2Off.Pop()

	// Row 3: Quick controls [-] [S] [M] [L] [+]
	row3Off := op.Offset(image.Pt(padX, padY+row1H+gap1+sliderH+gap2)).Push(gtx.Ops)
	row3Gtx := gtx
	row3Gtx.Constraints = layout.Constraints{Min: image.Pt(innerW, row3H), Max: image.Pt(innerW, row3H)}
	presetBtn := func(gtx layout.Context, idx int) layout.Dimensions {
		active := math.Abs(cardSize-cardSizePresets[idx]) <= 4
		bg := a.pal.SurfaceAlt
		border := a.pal.Border
		fg := a.pal.Text
		weight := font.Medium
		if active {
			bg = a.pal.Accent
			border = color.NRGBA{}
			fg = a.pal.TextOnCover
			weight = font.SemiBold
		} else if a.btnCardPreset[idx].Hovered() {
			bg = a.pal.CardHover
		}
		return a.avaloniaStyledBtn(gtx, &a.btnCardPreset[idx], presetLabels[idx], bg, border, fg, weight, layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(8), Right: unit.Dp(8)}, unit.Dp(RadiusButton), false)
	}
	layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(row3Gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.avaloniaSquareTextBtn(gtx, &a.btnCardSmaller, "-", a.pal.SurfaceAlt, a.pal.Border, a.pal.Text, unit.Dp(32))
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return presetBtn(gtx, 0) }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return presetBtn(gtx, 1) }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return presetBtn(gtx, 2) }),
		layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.avaloniaSquareTextBtn(gtx, &a.btnCardLarger, "+", a.pal.SurfaceAlt, a.pal.Border, a.pal.Text, unit.Dp(32))
		}),
	)
	row3Off.Pop()

	popOff.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Max}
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
