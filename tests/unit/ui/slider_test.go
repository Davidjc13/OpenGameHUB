package ui_test

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/Davidjc13/OpenGameHUB/internal/ui"
)

func TestAvaloniaSliderSnapAndClamp(t *testing.T) {
	s := ui.NewAvaloniaSlider(ui.MinCardSize, ui.MaxCardSize, 4, 224, []float64{168, 224, 288})

	if got := s.ValueFromFraction(-0.5); got != ui.MinCardSize {
		t.Fatalf("left clamp = %v, want %v", got, ui.MinCardSize)
	}
	if got := s.ValueFromFraction(1.5); got != ui.MaxCardSize {
		t.Fatalf("right clamp = %v, want %v", got, ui.MaxCardSize)
	}
	if got := s.ValueFromFraction(0.5); got != 240 {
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
	s := ui.NewAvaloniaSlider(ui.MinCardSize, ui.MaxCardSize, 4, ui.DefCardSize, []float64{168, 224, 288})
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
		s.Layout(gtx, ui.DarkPalette,
			func(float64) { changes++ },
			func(float64) { commits++ },
		)
		r.Frame(gtx.Ops)
		for _, ev := range evs {
			r.Queue(ev)
		}
	}

	// Frame 0: register hit area & hover then queue Press near right end (x=220 of 260)
	frame(pointer.Event{
		Kind:      pointer.Move,
		Source:    pointer.Mouse,
		PointerID: 1,
		Position:  f32.Pt(220, 16),
	})
	frame(pointer.Event{
		Kind:      pointer.Press,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(220, 16),
	})
	if !s.Hovered() {
		t.Fatalf("expected slider to report Hovered()=true on pointer enter")
	}

	// Frame 1: Press moves value right (no commit yet), queue Drag left & vertically outside
	frame(pointer.Event{
		Kind:      pointer.Move,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(60, 90),
	})
	if changes == 0 || commits != 0 || !s.Dragging() || s.Value <= ui.DefCardSize {
		t.Fatalf("after press: changes=%d commits=%d dragging=%v val=%v", changes, commits, s.Dragging(), s.Value)
	}

	// Frame 2: Drag updates value left while still grabbed, queue second Drag right
	prevChanges := changes
	valAfterLeftDrag := s.Value
	frame(pointer.Event{
		Kind:      pointer.Move,
		Source:    pointer.Mouse,
		Buttons:   pointer.ButtonPrimary,
		PointerID: 1,
		Position:  f32.Pt(180, 90),
	})
	if changes <= prevChanges || commits != 0 || !s.Dragging() || s.Value >= ui.DefCardSize || s.Value == ui.MinCardSize {
		t.Fatalf("after left drag: changes=%d commits=%d dragging=%v val=%v (prev=%v)", changes, commits, s.Dragging(), s.Value, valAfterLeftDrag)
	}

	// Frame 3: Second drag moves smoothly back right, queue Release
	prevChanges = changes
	frame(pointer.Event{
		Kind:      pointer.Release,
		Source:    pointer.Mouse,
		PointerID: 1,
		Position:  f32.Pt(180, 90),
	})
	if changes <= prevChanges || commits != 0 || !s.Dragging() || s.Value <= ui.DefCardSize {
		t.Fatalf("after right drag: changes=%d commits=%d dragging=%v val=%v", changes, commits, s.Dragging(), s.Value)
	}

	// Frame 4: Release commits ONCE
	frame()
	if commits != 1 || s.Dragging() {
		t.Fatalf("after release: commits=%d dragging=%v val=%v", commits, s.Dragging(), s.Value)
	}
}

func TestCardSizePopoverSliderCoordinateMapping(t *testing.T) {
	for _, scale := range []float32{1.0, 1.25, 1.5} {
		a := ui.NewApp(nil)
		a.SetCardSize(224)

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
			a.StepFrame(gtx)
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
		a.HandleEvents(gtxOpen)
		a.SetCardSizePopoverOpen(true)
		a.LayoutRoot(gtxOpen)
		r.Frame(gtxOpen.Ops)

		// Immediately press near right end of slider (x=1030*scale, y=152*scale)
		xRight := float32(1030) * scale
		xMid := float32(950) * scale
		y := float32(152) * scale

		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: f32.Pt(xRight, y)})
		step()
		if a.CardSize() <= 250 || !a.CardSizeSliderDragging() || !a.CardSizePopoverOpen() {
			t.Fatalf("scale=%.2f after Press at right end: cardSize=%v dragging=%v open=%v (must NOT jump to 160!)",
				scale, a.CardSize(), a.CardSizeSliderDragging(), a.CardSizePopoverOpen())
		}

		// Drag to midpoint (and vertically outside)
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, PointerID: 0, Position: f32.Pt(xMid, y+80*scale)})
		step()
		if a.CardSize() < 210 || a.CardSize() > 265 || !a.CardSizeSliderDragging() || !a.CardSizePopoverOpen() {
			t.Fatalf("scale=%.2f after Drag to mid: cardSize=%v dragging=%v open=%v",
				scale, a.CardSize(), a.CardSizeSliderDragging(), a.CardSizePopoverOpen())
		}

		// Release
		r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, PointerID: 0, Position: f32.Pt(xMid, y+80*scale)})
		step()
		if a.CardSizeSliderDragging() || !a.CardSizePopoverOpen() {
			t.Fatalf("scale=%.2f after Release: dragging=%v open=%v", scale, a.CardSizeSliderDragging(), a.CardSizePopoverOpen())
		}
	}
}
