package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/console"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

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
