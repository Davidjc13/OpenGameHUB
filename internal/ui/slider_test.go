package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestAvaloniaSliderSnapAndClamp(t *testing.T) {
	s := NewAvaloniaSlider(MinCardSize, MaxCardSize, 4, 224, []float64{168, 224, 288})
	s.trackStart = 10
	s.trackWidth = 200

	if got := s.valueForX(-50); got != MinCardSize {
		t.Fatalf("left clamp = %v, want %v", got, MinCardSize)
	}
	if got := s.valueForX(500); got != MaxCardSize {
		t.Fatalf("right clamp = %v, want %v", got, MaxCardSize)
	}
	if got := s.valueForX(110); got != 240 {
		t.Fatalf("midpoint = %v, want 240", got)
	}
	// Verify snapping to step=4
	s.SetValue(225.7)
	if s.Value != 224 {
		t.Fatalf("snap 225.7 = %v, want 224", s.Value)
	}
	s.SetValue(226.2)
	if s.Value != 228 {
		t.Fatalf("snap 226.2 = %v, want 228", s.Value)
	}
}

func TestAvaloniaSliderPressDragReleaseSignals(t *testing.T) {
	s := NewAvaloniaSlider(MinCardSize, MaxCardSize, 4, DefCardSize, []float64{168, 224, 288})
	var r input.Router
	var ops op.Ops

	frame := func(evs ...pointer.Event) (bool, bool) {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Source:      r.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(260, 40)},
		}
		changed, committed := s.Update(gtx)
		s.Layout(gtx, DarkPalette)
		r.Frame(gtx.Ops)
		for _, ev := range evs {
			r.Queue(ev)
		}
		return changed, committed
	}

	// Frame 0: register hit area & queue press near the right side
	frame(pointer.Event{
		Kind:      pointer.Press,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(230, 16),
	})

	// Frame 1: Press updates value live (changed=true, committed=false) & queue Move (Router synthesizes Drag)
	changed, committed := frame(pointer.Event{
		Kind:      pointer.Move,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(40, 80), // intentionally outside vertically while dragging!
	})
	if !changed || committed || !s.Dragging() {
		t.Fatalf("after press: changed=%v committed=%v dragging=%v val=%v", changed, committed, s.Dragging(), s.Value)
	}
	if s.Value <= DefCardSize {
		t.Fatalf("expected value to jump right on click-to-seek, got %v", s.Value)
	}

	// Frame 2: Drag continues tracking even vertically outside (changed=true, committed=false) & queue Release
	changed, committed = frame(pointer.Event{
		Kind:      pointer.Release,
		Source:    pointer.Mouse,
		PointerID: 1,
		Position:  f32.Pt(40, 80),
	})
	if !changed || committed || !s.Dragging() {
		t.Fatalf("after drag: changed=%v committed=%v dragging=%v val=%v", changed, committed, s.Dragging(), s.Value)
	}
	if s.Value >= DefCardSize {
		t.Fatalf("expected value to move left during drag, got %v", s.Value)
	}

	// Frame 3: Release commits once (committed=true, dragging=false)
	_, committed = frame()
	if !committed || s.Dragging() {
		t.Fatalf("after release: committed=%v dragging=%v", committed, s.Dragging())
	}
}
