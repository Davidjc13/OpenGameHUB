package ui

import (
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

	"github.com/Davidjc13/OpenGameHUB/internal/console"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// ConsoleCarouselWindow computes the visible [start, end) slice bounds centered around focused.
func ConsoleCarouselWindow(focused, total, slots int) (int, int) {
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

func consoleCarouselWindow(focused, total, slots int) (int, int) {
	return ConsoleCarouselWindow(focused, total, slots)
}

// ConsoleCarouselSlotsForWidth returns the responsive odd slot count fitting usable width vpW.
func ConsoleCarouselSlotsForWidth(vpW float64, compact bool) int {
	tileW := 168.0
	selW := 214.0
	gap := 18.0
	if compact {
		tileW = 140.0
		selW = 178.0
		gap = 14.0
	}
	if vpW <= selW+40 {
		return 1
	}
	availForNeighbors := vpW - selW
	neighbors := int(availForNeighbors / (tileW + gap))
	slots := 1 + neighbors
	if slots%2 == 0 && slots > 1 {
		slots--
	}
	if slots < 3 {
		slots = 3
	}
	if slots > consoleMaxCarouselSlot {
		slots = consoleMaxCarouselSlot
	}
	return slots
}

func consoleCarouselSlotsForWidth(vpW float64, compact bool) int {
	return ConsoleCarouselSlotsForWidth(vpW, compact)
}

// ConsoleCarouselLeftPad returns the horizontal offset that centers rowW inside availW.
func ConsoleCarouselLeftPad(availW, rowW int) int {
	if availW <= rowW {
		return 0
	}
	return (availW - rowW) / 2
}

func consoleCarouselLeftPad(availW, rowW int) int {
	return ConsoleCarouselLeftPad(availW, rowW)
}

func (a *App) layoutConsoleCarousel(gtx layout.Context, w *app.Window, nav console.NavigationState, games []domain.UnifiedGame, slots int, compact bool) layout.Dimensions {
	selW, selH := gtx.Dp(214), gtx.Dp(321)
	tileW, tileH := gtx.Dp(168), gtx.Dp(252)
	gap := unit.Dp(18)
	if compact {
		selW, selH = gtx.Dp(178), gtx.Dp(267)
		tileW, tileH = gtx.Dp(140), gtx.Dp(210)
		gap = unit.Dp(14)
	}
	if len(games) == 0 {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, tileH)}
	}

	start, end := ConsoleCarouselWindow(nav.GameIndex, len(games), slots)
	var cards []layout.FlexChild
	for idx := start; idx < end; idx++ {
		slot := idx - start
		if slot >= consoleMaxCarouselSlot {
			break
		}
		g := games[idx]
		isFocused := idx == nav.GameIndex
		inGames := nav.Menu == console.RegionGames

		cw, ch := tileW, tileH
		if isFocused {
			cw, ch = selW, selH
		}
		rightGap := gap
		if idx == end-1 {
			rightGap = 0
		}
		cards = append(cards, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: rightGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.console.carouselBtns[slot].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					cardExact := layout.Exact(image.Pt(cw, ch))
					gtx.Constraints = cardExact
					r := clampConsoleRadius(gtx.Dp(16), cw, ch)
					rr := clip.RRect{Rect: image.Rect(0, 0, cw, ch), NW: r, NE: r, SW: r, SE: r}
					st := rr.Push(gtx.Ops)

					paint.FillShape(gtx.Ops, DarkPalette.BgCover, clip.Rect{Max: image.Pt(cw, ch)}.Op())
					if imgOp, ok := a.ensureCoverLoaded(g, w, isFocused); ok {
						imgGtx := gtx
						imgGtx.Constraints = cardExact
						widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(imgGtx)
					} else {
						paint.FillShape(gtx.Ops, PlatformPlaceholderColor(g.Platform, g.IsInstalled), clip.Rect{Max: image.Pt(cw, ch)}.Op())
						centerGtx := gtx
						centerGtx.Constraints = cardExact
						layout.Center.Layout(centerGtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							lbl := material.Caption(a.theme, g.Platform.Label())
							lbl.Color = DarkPalette.Muted
							return lbl.Layout(gtx)
						})
					}

					if !g.IsInstalled {
						paint.FillShape(gtx.Ops, DarkPalette.OverlayDim, clip.Rect{Max: image.Pt(cw, ch)}.Op())
					}

					// Bottom gradient scrim + title
					scrimH := gtx.Dp(86)
					if scrimH > ch {
						scrimH = ch
					}
					paintVerticalGradient(gtx.Ops, image.Rect(0, ch-scrimH, cw, ch), []gradientStop{
						{Offset: 0.0, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x00}},
						{Offset: 1.0, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xEE}},
					})
					swGtx := gtx
					swGtx.Constraints = cardExact
					layout.SW.Layout(swGtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Point{}
						return layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							lbl := material.Body2(a.theme, g.Title)
							lbl.Color = DarkPalette.TextOnCover
							lbl.Font.Weight = font.SemiBold
							lbl.TextSize = unit.Sp(13)
							lbl.MaxLines = 2
							return lbl.Layout(gtx)
						})
					})

					// Circular top-right favorite badge
					if g.IsFavorite {
						neGtx := gtx
						neGtx.Constraints = cardExact
						layout.NE.Layout(neGtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							return layout.Inset{Top: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(28)
								hr := clampConsoleRadius(sz/2, sz, sz)
								paint.FillShape(gtx.Ops, color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xCC}, clip.RRect{
									Rect: image.Rect(0, 0, sz, sz), NW: hr, NE: hr, SW: hr, SE: hr,
								}.Op(gtx.Ops))
								cgtx := gtx
								cgtx.Constraints = layout.Exact(image.Pt(sz, sz))
								return layout.Center.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min = image.Point{}
									return DrawIcon(gtx, IconStar, unit.Dp(14), DarkPalette.Favorite)
								})
							})
						})
					}

					st.Pop()

					// Crisp 3dp white border on focused tile (2dp subtle accent if focus is on another region)
					if isFocused {
						borderCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
						borderW := float32(gtx.Dp(3))
						if !inGames {
							borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x88}
							borderW = float32(gtx.Dp(2))
						}
						paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())
					} else {
						paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x22}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
					}

					return layout.Dimensions{Size: image.Pt(cw, ch)}
				})
			})
		}))
	}

	// Center the carousel row horizontally so left and right outer margins are strictly symmetric.
	availW := gtx.Constraints.Max.X
	rowGtx := gtx
	rowGtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	rowDims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(rowGtx, cards...)
	call := macro.Stop()

	leftPad := ConsoleCarouselLeftPad(availW, rowDims.Size.X)
	if leftPad > 0 {
		st := op.Offset(image.Pt(leftPad, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	outW := availW
	if rowDims.Size.X > outW {
		outW = rowDims.Size.X
	}
	return layout.Dimensions{Size: image.Pt(outW, rowDims.Size.Y)}
}
