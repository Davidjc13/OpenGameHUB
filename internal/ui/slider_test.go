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

	if got := s.valueFromFraction(-0.5); got != MinCardSize {
		t.Fatalf("left clamp = %v, want %v", got, MinCardSize)
	}
	if got := s.valueFromFraction(1.5); got != MaxCardSize {
		t.Fatalf("right clamp = %v, want %v", got, MaxCardSize)
	}
	if got := s.valueFromFraction(0.5); got != 240 {
		t.Fatalf("midpoint = %v, want 240", got)
	}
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

	changes := 0
	commits := 0
	frame := func(evs ...pointer.Event) {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Source:      r.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Constraints{Max: image.Pt(260, 40)},
		}
		s.Layout(gtx, DarkPalette,
			func(float64) { changes++ },
			func(float64) { commits++ },
		)
		r.Frame(gtx.Ops)
		for _, ev := range evs {
			r.Queue(ev)
		}
	}

	// Frame 0: register hit area & queue Press near right end (x=220 of 260)
	frame(pointer.Event{
		Kind:      pointer.Press,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(220, 16),
	})

	// Frame 1: Press moves value right (no commit yet), queue Drag left & vertically outside
	frame(pointer.Event{
		Kind:      pointer.Move,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(60, 90),
	})
	if changes == 0 || commits != 0 || !s.Dragging() || s.Value <= DefCardSize {
		t.Fatalf("after press: changes=%d commits=%d dragging=%v val=%v", changes, commits, s.Dragging(), s.Value)
	}

	// Frame 2: Drag updates value left while still grabbed, queue Release
	prevChanges := changes
	frame(pointer.Event{
		Kind:      pointer.Release,
		Source:    pointer.Mouse,
		PointerID: 1,
		Position:  f32.Pt(60, 90),
	})
	if changes <= prevChanges || commits != 0 || !s.Dragging() || s.Value >= DefCardSize {
		t.Fatalf("after drag: changes=%d commits=%d dragging=%v val=%v", changes, commits, s.Dragging(), s.Value)
	}

	// Frame 3: Release commits ONCE
	frame()
	if commits != 1 || s.Dragging() {
		t.Fatalf("after release: commits=%d dragging=%v val=%v", commits, s.Dragging(), s.Value)
	}
}

func TestCardSizePopoverSliderCoordinateMapping(t *testing.T) {
	for _, scale := range []float32{1.0, 1.25, 1.5} {
		a := NewApp(nil)
		a.cardSize = 224
		a.cardSizeSlider.SetValue(224)

		var r input.Router
		var ops op.Ops

		step := func(evs ...pointer.Event) {
			ops.Reset()
			gtx := layout.Context{
				Ops:         &ops,
				Source:      r.Source(),
				Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
				Constraints: layout.Exact(image.Pt(int(1280*scale), int(720*scale))),
			}
			a.handleEvents(gtx, nil)
			a.layoutRoot(gtx, nil)
			r.Frame(gtx.Ops)
			for _, ev := range evs {
				r.Queue(ev)
			}
		}

		// Frame 0: popover closed
		step()

		// Frame 1: popover opens during handleEvents (just like clicking IconResize)
		ops.Reset()
		gtxOpen := layout.Context{
			Ops:         &ops,
			Source:      r.Source(),
			Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
			Constraints: layout.Exact(image.Pt(int(1280*scale), int(720*scale))),
		}
		a.handleEvents(gtxOpen, nil)
		a.mu.Lock()
		a.cardSizePopoverOpen = true
		a.cardSizeSlider.SetValue(a.cardSize)
		a.mu.Unlock()
		a.layoutRoot(gtxOpen, nil)
		r.Frame(gtxOpen.Ops)

		// Immediately press near right end of slider (x=1030*scale, y=152*scale)
		xRight := float32(1030) * scale
		xMid := float32(950) * scale
		y := float32(152) * scale

		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: f32.Pt(xRight, y)})
		step()
		if a.cardSize <= 250 || !a.cardSizeSlider.Dragging() || !a.cardSizePopoverOpen {
			t.Fatalf("scale=%.2f after Press at right end: cardSize=%v dragging=%v open=%v (must NOT jump to 160!)",
				scale, a.cardSize, a.cardSizeSlider.Dragging(), a.cardSizePopoverOpen)
		}

		// Drag to midpoint (and vertically outside)
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: f32.Pt(xMid, y+80*scale)})
		step()
		if a.cardSize < 210 || a.cardSize > 265 || !a.cardSizeSlider.Dragging() || !a.cardSizePopoverOpen {
			t.Fatalf("scale=%.2f after Drag to mid: cardSize=%v dragging=%v open=%v",
				scale, a.cardSize, a.cardSizeSlider.Dragging(), a.cardSizePopoverOpen)
		}

		// Release
		r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 0, Position: f32.Pt(xMid, y+80*scale)})
		step()
		if a.cardSizeSlider.Dragging() || !a.cardSizePopoverOpen {
			t.Fatalf("scale=%.2f after Release: dragging=%v open=%v", scale, a.cardSizeSlider.Dragging(), a.cardSizePopoverOpen)
		}
	}
}
