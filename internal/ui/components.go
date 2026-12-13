package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type gradientStop struct {
	Offset float32 // 0.0 .. 1.0
	Color  color.NRGBA
}

// paintVerticalGradient renders a smooth vertical multi-stop gradient inside rect using lightweight bands.
func paintVerticalGradient(ops *op.Ops, rect image.Rectangle, stops []gradientStop) {
	h := rect.Dy()
	if h <= 0 || rect.Dx() <= 0 || len(stops) < 2 {
		return
	}
	bands := 20
	if h < bands {
		bands = h
	}
	for i := 0; i < bands; i++ {
		y0 := rect.Min.Y + (h*i)/bands
		y1 := rect.Min.Y + (h*(i+1))/bands
		if y1 <= y0 {
			continue
		}
		t := (float32(i) + 0.5) / float32(bands)
		c := sampleGradient(stops, t)
		if c.A == 0 {
			continue
		}
		paint.FillShape(ops, c, clip.Rect{Min: image.Pt(rect.Min.X, y0), Max: image.Pt(rect.Max.X, y1)}.Op())
	}
}

func sampleGradient(stops []gradientStop, t float32) color.NRGBA {
	if t <= stops[0].Offset {
		return stops[0].Color
	}
	last := stops[len(stops)-1]
	if t >= last.Offset {
		return last.Color
	}
	for i := 0; i < len(stops)-1; i++ {
		a, b := stops[i], stops[i+1]
		if t >= a.Offset && t <= b.Offset {
			span := b.Offset - a.Offset
			var f float32
			if span > 0 {
				f = (t - a.Offset) / span
			}
			lerp := func(u, v uint8) uint8 {
				return uint8(math.Round(float64(u) + float64(int(v)-int(u))*float64(f)))
			}
			return color.NRGBA{
				R: lerp(a.Color.R, b.Color.R),
				G: lerp(a.Color.G, b.Color.G),
				B: lerp(a.Color.B, b.Color.B),
				A: lerp(a.Color.A, b.Color.A),
			}
		}
	}
	return last.Color
}

// paintLeftShadow renders a soft left-edge drop shadow matching Avalonia's DetailDrawer BoxShadow (-12 0 36 #66000000).
func paintLeftShadow(ops *op.Ops, xEdge, height, width int) {
	if width <= 0 || height <= 0 {
		return
	}
	steps := 8
	for i := 0; i < steps; i++ {
		x0 := xEdge - width + (width*i)/steps
		x1 := xEdge - width + (width*(i+1))/steps
		if x1 <= x0 {
			continue
		}
		frac := float64(i+1) / float64(steps)
		alpha := uint8(math.Round(frac * frac * 90))
		paint.FillShape(ops, color.NRGBA{A: alpha}, clip.Rect{Min: image.Pt(x0, 0), Max: image.Pt(x1, height)}.Op())
	}
}

func (a *App) avaloniaPrimaryBtn(gtx layout.Context, click *widget.Clickable, label string) layout.Dimensions {
	bg := a.pal.Accent
	if click.Hovered() {
		bg = a.pal.AccentHover
	}
	return a.avaloniaStyledBtn(gtx, click, label, bg, color.NRGBA{}, a.pal.TextOnCover, font.SemiBold, layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(14), Right: unit.Dp(14)}, unit.Dp(RadiusButton), false)
}

func (a *App) avaloniaSecondaryBtn(gtx layout.Context, click *widget.Clickable, label string) layout.Dimensions {
	bg := a.pal.SurfaceAlt
	if click.Hovered() {
		bg = a.pal.CardHover
	}
	return a.avaloniaStyledBtn(gtx, click, label, bg, a.pal.Border, a.pal.Text, font.Medium, layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(14), Right: unit.Dp(14)}, unit.Dp(RadiusButton), false)
}

func (a *App) avaloniaGhostBtn(gtx layout.Context, click *widget.Clickable, label string) layout.Dimensions {
	bg := color.NRGBA{}
	if click.Hovered() {
		bg = a.pal.CardHover
	}
	return a.avaloniaStyledBtn(gtx, click, label, bg, a.pal.Border, a.pal.Text, font.Medium, layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(14), Right: unit.Dp(14)}, unit.Dp(RadiusButton), false)
}

func (a *App) avaloniaQuietBtn(gtx layout.Context, click *widget.Clickable, label string, textCol color.NRGBA) layout.Dimensions {
	bg := color.NRGBA{}
	if click.Hovered() {
		bg = a.pal.CardHover
	}
	return a.avaloniaStyledBtn(gtx, click, label, bg, color.NRGBA{}, textCol, font.Normal, layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(10)}, unit.Dp(RadiusButton), true)
}

func clampCornerRadius(r, w, h int) int {
	if r < 0 {
		return 0
	}
	if maxR := w / 2; r > maxR {
		r = maxR
	}
	if maxR := h / 2; r > maxR {
		r = maxR
	}
	if r < 0 {
		return 0
	}
	return r
}

func (a *App) avaloniaStyledBtn(
	gtx layout.Context,
	click *widget.Clickable,
	label string,
	bg, border, fg color.NRGBA,
	weight font.Weight,
	inset layout.Inset,
	radius unit.Dp,
	alignLeft bool,
) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		innerGtx := gtx
		innerGtx.Constraints.Min = image.Point{}
		macro := op.Record(innerGtx.Ops)
		dims := inset.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(a.theme, label)
			lbl.Color = fg
			lbl.Font.Weight = weight
			lbl.TextSize = ScaledSp(13, a.fontScale)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
		call := macro.Stop()

		origW := dims.Size.X
		origH := dims.Size.Y
		minH := gtx.Dp(36)
		if dims.Size.Y < minH {
			dims.Size.Y = minH
		}
		if gtx.Constraints.Min.X > dims.Size.X {
			dims.Size.X = gtx.Constraints.Min.X
		}
		if alignLeft && gtx.Constraints.Max.X > dims.Size.X && gtx.Constraints.Max.X < 10000 {
			dims.Size.X = gtx.Constraints.Max.X
		}

		r := clampCornerRadius(gtx.Dp(radius), dims.Size.X, dims.Size.Y)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		if bg.A > 0 {
			paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
		}
		if border.A > 0 {
			paint.FillShape(gtx.Ops, border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		}

		offX := 0
		if !alignLeft && dims.Size.X > origW {
			offX = (dims.Size.X - origW) / 2
		}
		offY := (dims.Size.Y - origH) / 2
		if offY < 0 {
			offY = 0
		}
		if offX > 0 || offY > 0 {
			st := op.Offset(image.Pt(offX, offY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
		} else {
			call.Add(gtx.Ops)
		}
		return dims
	})
}

// avaloniaSquareTextBtn renders an exact square text-glyph button (e.g. 28x28dp sidebar "+").
func (a *App) avaloniaSquareTextBtn(gtx layout.Context, click *widget.Clickable, label string, bg, border, fg color.NRGBA, sizeDp unit.Dp) layout.Dimensions {
	sz := gtx.Dp(sizeDp)
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(sz, sz))
		fill := bg
		if click.Hovered() {
			fill = a.pal.CardHover
		}
		r := clampCornerRadius(gtx.Dp(RadiusButton), sz, sz)
		rr := clip.RRect{Rect: image.Rect(0, 0, sz, sz), NW: r, NE: r, SW: r, SE: r}
		if fill.A > 0 {
			paint.FillShape(gtx.Ops, fill, rr.Op(gtx.Ops))
		}
		if border.A > 0 {
			paint.FillShape(gtx.Ops, border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body2(a.theme, label)
			lbl.Color = fg
			lbl.Font.Weight = font.SemiBold
			lbl.TextSize = ScaledSp(14, a.fontScale)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		})
	})
}

// avaloniaIconBtn renders a crisp square icon button (matching Button.icon / Button.manage-icon in Controls.axaml).
func (a *App) avaloniaIconBtn(gtx layout.Context, click *widget.Clickable, icon IconKind, bg, iconCol color.NRGBA, sizeDp unit.Dp) layout.Dimensions {
	sz := gtx.Dp(sizeDp)
	gtx.Constraints = layout.Exact(image.Pt(sz, sz))
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(sz, sz))
		fill := bg
		if click.Hovered() {
			fill = a.pal.CardHover
		}
		r := clampCornerRadius(gtx.Dp(RadiusButton), sz, sz)
		if fill.A > 0 {
			paint.FillShape(gtx.Ops, fill, clip.RRect{Rect: image.Rect(0, 0, sz, sz), NW: r, NE: r, SW: r, SE: r}.Op(gtx.Ops))
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return DrawIcon(gtx, icon, unit.Dp(16), iconCol)
		})
	})
}

// avaloniaRailItem renders a sidebar ListBox.rail-list row (Radius 8, MinHeight 34, Padding 10,8).
func (a *App) avaloniaRailItem(gtx layout.Context, click *widget.Clickable, label string, active bool) layout.Dimensions {
	return layout.Inset{Top: unit.Dp(1), Bottom: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			bg := color.NRGBA{}
			fg := a.pal.TextSidebar
			weight := font.Normal
			if active {
				bg = a.pal.BgSelected
				fg = a.pal.Text
				weight = font.SemiBold
			} else if click.Hovered() {
				bg = a.pal.CardHover
			}

			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(a.theme, label)
				lbl.Color = fg
				lbl.Font.Weight = weight
				lbl.TextSize = ScaledSp(13, a.fontScale)
				lbl.MaxLines = 1
				return lbl.Layout(gtx)
			})
			call := macro.Stop()

			origH := dims.Size.Y
			minH := gtx.Dp(34)
			if dims.Size.Y < minH {
				dims.Size.Y = minH
			}
			if gtx.Constraints.Max.X > dims.Size.X && gtx.Constraints.Max.X < 10000 {
				dims.Size.X = gtx.Constraints.Max.X
			}

			r := gtx.Dp(RadiusButton)
			if bg.A > 0 {
				paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}.Op(gtx.Ops))
			}
			if offY := (dims.Size.Y - origH) / 2; offY > 0 {
				st := op.Offset(image.Pt(0, offY)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				st.Pop()
			} else {
				call.Add(gtx.Ops)
			}
			return dims
		})
	})
}

// avaloniaBadge renders Border.platform-badge (Radius 6, Padding 6,2, 10sp Bold white).
func (a *App) avaloniaBadge(gtx layout.Context, bg, fg color.NRGBA, text string) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		lbl := material.Caption(a.theme, text)
		lbl.Color = fg
		lbl.Font.Weight = font.Bold
		lbl.TextSize = ScaledSp(10, a.fontScale)
		lbl.MaxLines = 1
		return lbl.Layout(gtx)
	})
	call := macro.Stop()

	r := gtx.Dp(RadiusBadge)
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}.Op(gtx.Ops))
	call.Add(gtx.Ops)
	return dims
}

// avaloniaDropdownTrigger renders a Fluent ComboBox-style button (Radius 10, MinHeight 36, chevron icon).
func (a *App) avaloniaDropdownTrigger(gtx layout.Context, click *widget.Clickable, value string) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := a.pal.SurfaceAlt
		if click.Hovered() {
			bg = a.pal.CardHover
		}
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(a.theme, value)
					lbl.Color = a.pal.Text
					lbl.TextSize = ScaledSp(13, a.fontScale)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return DrawIcon(gtx, IconChevronDown, unit.Dp(14), a.pal.Muted)
				}),
			)
		})
		call := macro.Stop()

		origH := dims.Size.Y
		minH := gtx.Dp(36)
		if dims.Size.Y < minH {
			dims.Size.Y = minH
		}
		r := gtx.Dp(RadiusInput)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
		paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		if offY := (dims.Size.Y - origH) / 2; offY > 0 {
			st := op.Offset(image.Pt(0, offY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
		} else {
			call.Add(gtx.Ops)
		}
		return dims
	})
}

// avaloniaCheckRow renders a crisp rounded checkbox + label matching Avalonia CheckBox.
func (a *App) avaloniaCheckRow(gtx layout.Context, click *widget.Clickable, label string, checked bool) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(18)
					r := gtx.Dp(4)
					rr := clip.RRect{Rect: image.Rect(0, 0, sz, sz), NW: r, NE: r, SW: r, SE: r}
					if checked {
						paint.FillShape(gtx.Ops, a.pal.Accent, rr.Op(gtx.Ops))
						inner := image.Rect(sz/4, sz/4, sz-sz/4, sz-sz/4)
						paint.FillShape(gtx.Ops, a.pal.TextOnCover, clip.RRect{Rect: inner, NW: 2, NE: 2, SW: 2, SE: 2}.Op(gtx.Ops))
					} else {
						bg := a.pal.SurfaceAlt
						if click.Hovered() {
							bg = a.pal.CardHover
						}
						paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
						paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
					}
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(a.theme, label)
					lbl.Color = a.pal.TextSidebar
					lbl.TextSize = ScaledSp(13, a.fontScale)
					return lbl.Layout(gtx)
				}),
			)
		})
	})
}

func (a *App) avaloniaProgressBar(gtx layout.Context, heightDp unit.Dp, progress float32) layout.Dimensions {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(heightDp)
	if w <= 0 || h <= 0 {
		return layout.Dimensions{}
	}
	r := h / 2
	paint.FillShape(gtx.Ops, a.pal.SurfaceAlt, clip.RRect{Rect: image.Rect(0, 0, w, h), NW: r, NE: r, SW: r, SE: r}.Op(gtx.Ops))
	if progress < 0 {
		// Indeterminate bar centered pill
		barW := w / 3
		x0 := w / 3
		paint.FillShape(gtx.Ops, a.pal.Accent, clip.RRect{Rect: image.Rect(x0, 0, x0+barW, h), NW: r, NE: r, SW: r, SE: r}.Op(gtx.Ops))
	} else {
		if progress > 1 {
			progress = 1
		}
		barW := int(float32(w) * progress)
		if barW > 0 {
			paint.FillShape(gtx.Ops, a.pal.Accent, clip.RRect{Rect: image.Rect(0, 0, barW, h), NW: r, NE: r, SW: r, SE: r}.Op(gtx.Ops))
		}
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}
