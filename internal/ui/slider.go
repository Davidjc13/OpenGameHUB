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

// AvaloniaSlider is a custom Gio slider built for smooth desktop ergonomics:
// - 32dp tall hitbox spanning the full track width
// - Instant click-to-seek + continuous pointer drag capture (stays active even if cursor leaves vertically)
// - Separate Changed (live preview) and Committed (persist on release) signals to avoid disk writes per drag frame
// - Crisp Avalonia Dark/Light styling with optional preset tick marks.
type AvaloniaSlider struct {
	Min     float64
	Max     float64
	Step    float64
	Value   float64
	Presets []float64

	dragging   bool
	hovered    bool
	didChange  bool
	pointerID  pointer.ID
	trackStart float32
	trackWidth float32
	tag        struct{}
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

func (s *AvaloniaSlider) valueForX(x float32) float64 {
	if s.trackWidth <= 0 || s.Max <= s.Min {
		return s.Value
	}
	frac := float64((x - s.trackStart) / s.trackWidth)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return s.clampAndSnap(s.Min + frac*(s.Max-s.Min))
}

// Update processes queued pointer events for the slider (call once per frame in handleEvents).
// Returns:
//   - changed:   true if Value changed on this frame (update UI live)
//   - committed: true if a press/drag gesture just ended after changing Value (safe moment to persist to disk)
func (s *AvaloniaSlider) Update(gtx layout.Context) (changed bool, committed bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &s.tag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave,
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
			if pe.Buttons.Contain(pointer.ButtonPrimary) || pe.Source == pointer.Touch {
				s.dragging = true
				s.didChange = false
				s.pointerID = pe.PointerID
				next := s.valueForX(pe.Position.X)
				if next != s.Value {
					s.Value = next
					changed = true
					s.didChange = true
				}
			}
		case pointer.Drag:
			if s.dragging && pe.PointerID == s.pointerID {
				next := s.valueForX(pe.Position.X)
				if next != s.Value {
					s.Value = next
					changed = true
					s.didChange = true
				}
			}
		case pointer.Release, pointer.Cancel:
			if s.dragging && pe.PointerID == s.pointerID {
				if pe.Kind == pointer.Release {
					next := s.valueForX(pe.Position.X)
					if next != s.Value {
						s.Value = next
						changed = true
						s.didChange = true
					}
				}
				s.dragging = false
				if s.didChange {
					committed = true
					s.didChange = false
				}
			}
		}
	}
	return changed, committed
}

// Layout registers the 32dp-tall pointer hit area and paints the Avalonia-styled slider track,
// active accent bar, preset ticks, and circular thumb.
func (s *AvaloniaSlider) Layout(gtx layout.Context, pal ThemePalette) layout.Dimensions {
	w := gtx.Constraints.Max.X
	if w < gtx.Dp(80) {
		w = gtx.Dp(80)
	}
	h := gtx.Dp(32)
	thumbR := gtx.Dp(9)
	if s.hovered || s.dragging {
		thumbR = gtx.Dp(10)
	}
	trackPad := gtx.Dp(11)
	if trackPad*2 >= w {
		trackPad = w / 4
	}
	trackW := w - 2*trackPad
	s.trackStart = float32(trackPad)
	s.trackWidth = float32(trackW)

	// Register generous 32dp pointer hit target
	area := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.tag)
	pointer.CursorPointer.Add(gtx.Ops)
	area.Pop()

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

	// Active accent fill
	frac := s.fraction()
	thumbX := trackPad + int(math.Round(float64(frac)*float64(trackW)))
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

	// Soft hover/drag halo around thumb
	if s.hovered || s.dragging {
		haloR := thumbR + gtx.Dp(4)
		haloCol := pal.Accent
		haloCol.A = 55
		paint.FillShape(gtx.Ops, haloCol, clip.RRect{
			Rect: image.Rect(thumbX-haloR, cy-haloR, thumbX+haloR, cy+haloR),
			NW:   haloR, NE: haloR, SW: haloR, SE: haloR,
		}.Op(gtx.Ops))
	}

	// Circular thumb with crisp white ring (Avalonia Fluent slider thumb)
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

	// Subtle outer stroke for light-theme contrast
	paint.FillShape(gtx.Ops, pal.Border, clip.Stroke{Path: thumbRR.Path(gtx.Ops), Width: float32(gtx.Dp(unit.Dp(1)))}.Op())

	return layout.Dimensions{Size: image.Pt(w, h)}
}
