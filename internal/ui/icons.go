package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type IconKind int

const (
	IconConsole IconKind = iota
	IconHeart
	IconHeartOutline
	IconSettings
	IconResize
	IconStar
	IconClose
	IconPlay
	IconPause
	IconPrev
	IconNext
	IconVolume
	IconMute
	IconChevronDown
	IconMenu
	IconSearch
)

// DrawIcon renders crisp pure-vector Avalonia icons on a 24x24 normalized grid (zero system fonts, zero PNGs).
func DrawIcon(gtx layout.Context, kind IconKind, sizeDp unit.Dp, col color.NRGBA) layout.Dimensions {
	sz := gtx.Dp(sizeDp)
	if sz <= 0 {
		return layout.Dimensions{}
	}
	s := float32(sz) / 24.0
	pt := func(x, y float32) f32.Point { return f32.Pt(x*s, y*s) }

	strokePath := func(width float32, build func(p *clip.Path)) {
		var p clip.Path
		p.Begin(gtx.Ops)
		build(&p)
		st := clip.Stroke{Path: p.End(), Width: width * s}.Op()
		paint.FillShape(gtx.Ops, col, st)
	}
	fillPath := func(build func(p *clip.Path)) {
		var p clip.Path
		p.Begin(gtx.Ops)
		build(&p)
		p.Close()
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
	}
	fillRect := func(x, y, w, h, r float32) {
		rect := image.Rect(int(math.Round(float64(x*s))), int(math.Round(float64(y*s))), int(math.Round(float64((x+w)*s))), int(math.Round(float64((y+h)*s))))
		rad := int(math.Round(float64(r * s)))
		if rad > 0 {
			paint.FillShape(gtx.Ops, col, clip.RRect{Rect: rect, NW: rad, NE: rad, SW: rad, SE: rad}.Op(gtx.Ops))
		} else {
			paint.FillShape(gtx.Ops, col, clip.Rect(rect).Op())
		}
	}

	switch kind {
	case IconConsole:
		// Gamepad body outline + D-pad + two action buttons (mirrors GeometryConsole)
		strokePath(2.0, func(p *clip.Path) {
			p.MoveTo(pt(4, 6.5))
			p.LineTo(pt(20, 6.5))
			p.QuadTo(pt(22.5, 6.5), pt(22.5, 9))
			p.LineTo(pt(22.5, 15.5))
			p.QuadTo(pt(22.5, 18), pt(20, 18))
			p.LineTo(pt(4, 18))
			p.QuadTo(pt(1.5, 18), pt(1.5, 15.5))
			p.LineTo(pt(1.5, 9))
			p.QuadTo(pt(1.5, 6.5), pt(4, 6.5))
		})
		fillRect(4.5, 11.2, 6, 1.8, 0.5)
		fillRect(6.6, 9.1, 1.8, 6, 0.5)
		fillRect(14.5, 12.2, 2.6, 2.6, 1.3)
		fillRect(17.8, 9.5, 2.6, 2.6, 1.3)

	case IconHeart:
		fillPath(func(p *clip.Path) {
			p.MoveTo(pt(12, 20.8))
			p.CubeTo(pt(5.2, 15.4), pt(2.2, 12.1), pt(2.2, 8.6))
			p.CubeTo(pt(2.2, 5.4), pt(4.6, 3.2), pt(7.6, 3.2))
			p.CubeTo(pt(9.5, 3.2), pt(11.1, 4.2), pt(12, 5.7))
			p.CubeTo(pt(12.9, 4.2), pt(14.5, 3.2), pt(16.4, 3.2))
			p.CubeTo(pt(19.4, 3.2), pt(21.8, 5.4), pt(21.8, 8.6))
			p.CubeTo(pt(21.8, 12.1), pt(18.8, 15.4), pt(12, 20.8))
		})

	case IconHeartOutline:
		strokePath(2.0, func(p *clip.Path) {
			p.MoveTo(pt(12, 20.2))
			p.CubeTo(pt(5.5, 15.1), pt(2.8, 12.0), pt(2.8, 8.6))
			p.CubeTo(pt(2.8, 5.8), pt(4.9, 3.8), pt(7.6, 3.8))
			p.CubeTo(pt(9.4, 3.8), pt(11.0, 4.9), pt(12, 6.4))
			p.CubeTo(pt(13.0, 4.9), pt(14.6, 3.8), pt(16.4, 3.8))
			p.CubeTo(pt(19.1, 3.8), pt(21.2, 5.8), pt(21.2, 8.6))
			p.CubeTo(pt(21.2, 12.0), pt(18.5, 15.1), pt(12, 20.2))
		})

	case IconSettings:
		// Crisp gear ring + 8 radial teeth
		strokePath(2.2, func(p *clip.Path) {
			circlePath(p, 12*s, 12*s, 5.4*s)
		})
		for i := 0; i < 8; i++ {
			ang := float64(i) * math.Pi / 4.0
			x1 := 12 + float32(math.Cos(ang))*6.5
			y1 := 12 + float32(math.Sin(ang))*6.5
			x2 := 12 + float32(math.Cos(ang))*9.5
			y2 := 12 + float32(math.Sin(ang))*9.5
			strokePath(2.6, func(p *clip.Path) {
				p.MoveTo(pt(x1, y1))
				p.LineTo(pt(x2, y2))
			})
		}

	case IconResize:
		// 4 corner brackets (mirrors GeometryResize: M4,9V4H9 M15,4H20V9 M20,15V20H15 M9,20H4V15)
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(4, 9.5))
			p.LineTo(pt(4, 4))
			p.LineTo(pt(9.5, 4))
		})
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(14.5, 4))
			p.LineTo(pt(20, 4))
			p.LineTo(pt(20, 9.5))
		})
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(20, 14.5))
			p.LineTo(pt(20, 20))
			p.LineTo(pt(14.5, 20))
		})
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(9.5, 20))
			p.LineTo(pt(4, 20))
			p.LineTo(pt(4, 14.5))
		})

	case IconStar:
		fillPath(func(p *clip.Path) {
			for i := 0; i < 10; i++ {
				r := float32(9.8)
				if i%2 == 1 {
					r = 4.3
				}
				ang := -math.Pi/2 + float64(i)*math.Pi/5.0
				x := 12 + r*float32(math.Cos(ang))
				y := 12 + r*float32(math.Sin(ang))
				if i == 0 {
					p.MoveTo(pt(x, y))
				} else {
					p.LineTo(pt(x, y))
				}
			}
		})

	case IconClose:
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(6, 6))
			p.LineTo(pt(18, 18))
		})
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(18, 6))
			p.LineTo(pt(6, 18))
		})

	case IconPlay:
		fillPath(func(p *clip.Path) {
			p.MoveTo(pt(7, 4.5))
			p.LineTo(pt(19.5, 12))
			p.LineTo(pt(7, 19.5))
		})

	case IconPause:
		fillRect(6, 5, 4, 14, 1)
		fillRect(14, 5, 4, 14, 1)

	case IconPrev:
		fillRect(5, 6, 2.5, 12, 0.8)
		fillPath(func(p *clip.Path) {
			p.MoveTo(pt(18.5, 5.5))
			p.LineTo(pt(8.5, 12))
			p.LineTo(pt(18.5, 18.5))
		})

	case IconNext:
		fillRect(16.5, 6, 2.5, 12, 0.8)
		fillPath(func(p *clip.Path) {
			p.MoveTo(pt(5.5, 5.5))
			p.LineTo(pt(15.5, 12))
			p.LineTo(pt(5.5, 18.5))
		})

	case IconVolume, IconMute:
		fillPath(func(p *clip.Path) {
			p.MoveTo(pt(3, 9.5))
			p.LineTo(pt(7.5, 9.5))
			p.LineTo(pt(12.5, 5))
			p.LineTo(pt(12.5, 19))
			p.LineTo(pt(7.5, 14.5))
			p.LineTo(pt(3, 14.5))
		})
		if kind == IconVolume {
			strokePath(2.0, func(p *clip.Path) {
				p.MoveTo(pt(15.5, 8.5))
				p.QuadTo(pt(18, 12), pt(15.5, 15.5))
			})
			strokePath(2.0, func(p *clip.Path) {
				p.MoveTo(pt(18.2, 6.2))
				p.QuadTo(pt(21.8, 12), pt(18.2, 17.8))
			})
		} else {
			strokePath(2.2, func(p *clip.Path) {
				p.MoveTo(pt(15.5, 9))
				p.LineTo(pt(21, 15))
			})
			strokePath(2.2, func(p *clip.Path) {
				p.MoveTo(pt(21, 9))
				p.LineTo(pt(15.5, 15))
			})
		}

	case IconChevronDown:
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(6, 9))
			p.LineTo(pt(12, 15))
			p.LineTo(pt(18, 9))
		})

	case IconMenu:
		fillRect(3.5, 6, 17, 2, 1)
		fillRect(3.5, 11, 17, 2, 1)
		fillRect(3.5, 16, 17, 2, 1)

	case IconSearch:
		strokePath(2.0, func(p *clip.Path) {
			circlePath(p, 10.5*s, 10.5*s, 6.0*s)
		})
		strokePath(2.2, func(p *clip.Path) {
			p.MoveTo(pt(15, 15))
			p.LineTo(pt(20, 20))
		})
	}

	return layout.Dimensions{Size: image.Pt(sz, sz)}
}

func circlePath(p *clip.Path, cx, cy, r float32) {
	const steps = 20
	for i := 0; i <= steps; i++ {
		ang := float64(i) * (2 * math.Pi / steps)
		x := cx + r*float32(math.Cos(ang))
		y := cy + r*float32(math.Sin(ang))
		if i == 0 {
			p.MoveTo(f32.Pt(x, y))
		} else {
			p.LineTo(f32.Pt(x, y))
		}
	}
}

// DrawArcRing draws a circular progress ring (used by Console Mode hold-X Media Guide charge).
func DrawArcRing(ops *op.Ops, cx, cy, radius, strokeWidth float32, startDeg, sweepDeg float64, col color.NRGBA) {
	if sweepDeg <= 0.5 || radius <= 0 {
		return
	}
	steps := int(math.Max(8, math.Ceil(sweepDeg/10.0)))
	var p clip.Path
	p.Begin(ops)
	for i := 0; i <= steps; i++ {
		deg := startDeg + sweepDeg*float64(i)/float64(steps)
		rad := deg * math.Pi / 180.0
		x := cx + radius*float32(math.Cos(rad))
		y := cy + radius*float32(math.Sin(rad))
		if i == 0 {
			p.MoveTo(f32.Pt(x, y))
		} else {
			p.LineTo(f32.Pt(x, y))
		}
	}
	paint.FillShape(ops, col, clip.Stroke{Path: p.End(), Width: strokeWidth}.Op())
}
