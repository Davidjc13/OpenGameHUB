package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// AvaloniaSlider is a single-tag Gio slider with Avalonia Dark/Light styling,
// a 32dp tall hitbox, preset tick marks, step snapping, immediate pointer grab
// on press, and separate live-change vs. release-commit callbacks so settings
// are only persisted once when the user finishes dragging.
type AvaloniaSlider struct {
	Min     float64
	Max     float64
	Step    float64
	Value   float64
	Presets []float64

	tag       uint8
	dragging  bool
	hovered   bool
	dirtyDrag bool
	pointerID pointer.ID
	liveFrac  float32
}

func NewAvaloniaSlider(minVal, maxVal, step, initial float64, presets []float64) AvaloniaSlider {
	s := AvaloniaSlider{
		Min:     minVal,
		Max:     maxVal,
		Step:    step,
		Presets: presets,
	}
	s.SetValue(initial)
	return s
}

func (s *AvaloniaSlider) SetValue(v float64) {
	s.Value = s.clampAndSnap(v)
	s.liveFrac = s.fraction()
}

func (s *AvaloniaSlider) Dragging() bool {
	return s.dragging
}

func (s *AvaloniaSlider) Hovered() bool {
	return s.hovered
}

func (s *AvaloniaSlider) clampAndSnap(v float64) float64 {
	if s.Max <= s.Min {
		return s.Min
	}
	if s.Step > 0 {
		v = s.Min + math.Round((v-s.Min)/s.Step)*s.Step
	}
	if v < s.Min {
		return s.Min
	}
	if v > s.Max {
		return s.Max
	}
	return v
}

func (s *AvaloniaSlider) fraction() float32 {
	if s.Max <= s.Min {
		return 0
	}
	f := (s.Value - s.Min) / (s.Max - s.Min)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return float32(f)
}

func (s *AvaloniaSlider) ValueFromFraction(f float32) float64 {
	return s.valueFromFraction(f)
}

func (s *AvaloniaSlider) valueFromFraction(f float32) float64 {
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return s.clampAndSnap(s.Min + float64(f)*(s.Max-s.Min))
}

func fractionForX(x float32, trackPad, trackW int) float32 {
	if trackW <= 0 {
		return 0
	}
	f := (x - float32(trackPad)) / float32(trackW)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func (s *AvaloniaSlider) applyPointerX(x float32, trackPad, trackW int, onChange func(val float64)) {
	f := fractionForX(x, trackPad, trackW)
	s.liveFrac = f
	next := s.valueFromFraction(f)
	if next != s.Value {
		s.Value = next
		s.dirtyDrag = true
		if onChange != nil {
			onChange(next)
		}
	}
}

func (s *AvaloniaSlider) finishDrag(onCommit func(val float64)) {
	s.dragging = false
	s.liveFrac = s.fraction()
	if s.dirtyDrag {
		s.dirtyDrag = false
		if onCommit != nil {
			onCommit(s.Value)
		}
	}
}

// Layout processes pointer input on a single [0..w, 0..h] hit area and paints
// the Avalonia-styled slider.
//   - onChange is called whenever the snapped value changes while clicking or dragging.
//   - onCommit is called once when a press/drag gesture finishes after changing the value.
func (s *AvaloniaSlider) Layout(
	gtx layout.Context,
	pal ThemePalette,
	onChange func(val float64),
	onCommit func(val float64),
) layout.Dimensions {
	w := gtx.Constraints.Max.X
	if w < gtx.Dp(80) {
		w = gtx.Dp(80)
	}
	h := gtx.Dp(32)

	trackPad := gtx.Dp(12)
	if trackPad*2 >= w {
		trackPad = w / 4
	}
	trackW := w - 2*trackPad

	// Process all pointer events on a single unshifted hitbox (no nested offset or occluded hover tag).
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &s.tag,
			Kinds:  pointer.Enter | pointer.Leave | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Enter:
			s.hovered = true
		case pointer.Leave:
			s.hovered = false
		case pointer.Press:
			if !pe.Buttons.Contain(pointer.ButtonPrimary) && pe.Source != pointer.Touch {
				continue
			}
			s.dragging = true
			s.pointerID = pe.PointerID
			s.dirtyDrag = false
			gtx.Execute(pointer.GrabCmd{Tag: &s.tag, ID: pe.PointerID})
			s.applyPointerX(pe.Position.X, trackPad, trackW, onChange)
		case pointer.Drag:
			if !s.dragging || pe.PointerID != s.pointerID {
				continue
			}
			s.applyPointerX(pe.Position.X, trackPad, trackW, onChange)
		case pointer.Release:
			if !s.dragging || pe.PointerID != s.pointerID {
				continue
			}
			s.applyPointerX(pe.Position.X, trackPad, trackW, onChange)
			s.finishDrag(onCommit)
		case pointer.Cancel:
			if s.dragging && pe.PointerID == s.pointerID {
				s.finishDrag(onCommit)
			}
			s.hovered = false
		}
	}

	// Register single full-box hit area at local origin [0..w, 0..h].
	hitArea := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag)
	pointer.CursorPointer.Add(gtx.Ops)
	hitArea.Pop()

	// Visual rendering
	cy := h / 2
	trackH := gtx.Dp(6)
	if trackH < 4 {
		trackH = 4
	}
	trackTop := cy - trackH/2
	trackR := trackH / 2

	// Background track
	bgRect := image.Rect(trackPad, trackTop, trackPad+trackW, trackTop+trackH)
	paint.FillShape(gtx.Ops, pal.Border, clip.RRect{
		Rect: bgRect, NW: trackR, NE: trackR, SW: trackR, SE: trackR,
	}.Op(gtx.Ops))

	// Active accent fill (smooth live fraction while dragging, snapped when idle)
	displayFrac := s.fraction()
	if s.dragging {
		displayFrac = s.liveFrac
		if displayFrac < 0 {
			displayFrac = 0
		} else if displayFrac > 1 {
			displayFrac = 1
		}
	}
	thumbX := trackPad + int(math.Round(float64(displayFrac)*float64(trackW)))
	if thumbX > trackPad {
		activeRect := image.Rect(trackPad, trackTop, thumbX, trackTop+trackH)
		paint.FillShape(gtx.Ops, pal.Accent, clip.RRect{
			Rect: activeRect, NW: trackR, NE: trackR, SW: trackR, SE: trackR,
		}.Op(gtx.Ops))
	}

	// Subtle preset tick markers below the track
	if s.Max > s.Min {
		tickW := gtx.Dp(2)
		if tickW < 2 {
			tickW = 2
		}
		tickH := gtx.Dp(4)
		tickY := trackTop + trackH + gtx.Dp(4)
		for _, p := range s.Presets {
			if p < s.Min || p > s.Max {
				continue
			}
			pf := (p - s.Min) / (s.Max - s.Min)
			px := trackPad + int(math.Round(pf*float64(trackW)))
			col := pal.Muted
			col.A = 140
			if math.Abs(s.Value-p) <= math.Max(s.Step, 2) {
				col = pal.Accent
			}
			paint.FillShape(gtx.Ops, col, clip.Rect{
				Min: image.Pt(px-tickW/2, tickY),
				Max: image.Pt(px-tickW/2+tickW, tickY+tickH),
			}.Op())
		}
	}

	// Thumb radius + soft hover/drag halo
	thumbR := gtx.Dp(9)
	if s.hovered || s.dragging {
		thumbR = gtx.Dp(10)
		haloR := thumbR + gtx.Dp(4)
		haloCol := pal.Accent
		haloCol.A = 55
		paint.FillShape(gtx.Ops, haloCol, clip.RRect{
			Rect: image.Rect(thumbX-haloR, cy-haloR, thumbX+haloR, cy+haloR),
			NW:   haloR, NE: haloR, SW: haloR, SE: haloR,
		}.Op(gtx.Ops))
	}

	// Circular thumb with crisp white center ring
	thumbCol := pal.Accent
	if s.hovered || s.dragging {
		thumbCol = pal.AccentHover
	}
	thumbRect := image.Rect(thumbX-thumbR, cy-thumbR, thumbX+thumbR, cy+thumbR)
	thumbRR := clip.RRect{Rect: thumbRect, NW: thumbR, NE: thumbR, SW: thumbR, SE: thumbR}
	paint.FillShape(gtx.Ops, thumbCol, thumbRR.Op(gtx.Ops))

	innerR := thumbR - gtx.Dp(3)
	if innerR < 3 {
		innerR = 3
	}
	innerRect := image.Rect(thumbX-innerR, cy-innerR, thumbX+innerR, cy+innerR)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xF0}, clip.RRect{
		Rect: innerRect, NW: innerR, NE: innerR, SW: innerR, SE: innerR,
	}.Op(gtx.Ops))

	paint.FillShape(gtx.Ops, pal.Border, clip.Stroke{Path: thumbRR.Path(gtx.Ops), Width: float32(gtx.Dp(unit.Dp(1)))}.Op())

	return layout.Dimensions{Size: image.Pt(w, h)}
}
