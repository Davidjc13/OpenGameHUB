package input_test

import (
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/input"
)

func TestCollectGamepadInputsEdgesAndStickRepeat(t *testing.T) {
	var rep input.RepeatState
	prev := input.GamepadButtons{}
	cur := input.GamepadButtons{A: true, LeftShoulder: true, ThumbX: 25000}

	got := input.CollectGamepadInputs(prev, cur, &rep, 33*time.Millisecond)
	if len(got) != 3 || got[0] != input.InputActivate || got[1] != input.InputPreviousCategory || got[2] != input.InputMoveRight {
		t.Fatalf("unexpected initial inputs: %v", got)
	}

	// Held buttons should not re-emit; stick should wait for InitialRepeat (420ms)
	got2 := input.CollectGamepadInputs(cur, cur, &rep, 200*time.Millisecond)
	if len(got2) != 0 {
		t.Fatalf("expected no repeat before initial delay, got %v", got2)
	}

	got3 := input.CollectGamepadInputs(cur, cur, &rep, 250*time.Millisecond)
	if len(got3) != 1 || got3[0] != input.InputMoveRight {
		t.Fatalf("expected stick repeat after initial delay, got %v", got3)
	}

	// Subsequent repeat every 140ms
	got4 := input.CollectGamepadInputs(cur, cur, &rep, 150*time.Millisecond)
	if len(got4) != 1 || got4[0] != input.InputMoveRight {
		t.Fatalf("expected sustained stick repeat, got %v", got4)
	}
}

func TestMediaGuideHoldTapAndTriggers(t *testing.T) {
	var mg input.MediaGuideInput

	// Quick tap X -> Play/Pause
	acts, block := mg.Process(input.GamepadButtons{}, input.GamepadButtons{X: true}, 33*time.Millisecond)
	if len(acts) != 0 || !block {
		t.Fatalf("expected X down to block nav without emitting action, got acts=%v block=%v", acts, block)
	}
	acts, block = mg.Process(input.GamepadButtons{X: true}, input.GamepadButtons{}, 100*time.Millisecond)
	if len(acts) != 1 || acts[0] != input.MediaTogglePlay || block {
		t.Fatalf("expected tap X to emit MediaTogglePlay, got acts=%v block=%v", acts, block)
	}

	// Hold X >= 350ms -> open Media Guide
	_, _ = mg.Process(input.GamepadButtons{}, input.GamepadButtons{X: true}, 33*time.Millisecond)
	acts, _ = mg.Process(input.GamepadButtons{X: true}, input.GamepadButtons{X: true}, 360*time.Millisecond)
	if len(acts) != 1 || acts[0] != input.MediaGuideOpened || !mg.IsGuideOpen {
		t.Fatalf("expected guide to open on 350ms hold, got acts=%v open=%v", acts, mg.IsGuideOpen)
	}

	// Right trigger raises volume while open
	acts, _ = mg.Process(input.GamepadButtons{X: true}, input.GamepadButtons{X: true, RightTrigger: 200}, 33*time.Millisecond)
	if len(acts) != 1 || acts[0] != input.MediaVolumeUp {
		t.Fatalf("expected MediaVolumeUp on RT, got %v", acts)
	}

	// Press B closes guide
	acts, block = mg.Process(input.GamepadButtons{X: true}, input.GamepadButtons{X: true, B: true}, 33*time.Millisecond)
	if len(acts) != 1 || acts[0] != input.MediaGuideClosed || mg.IsGuideOpen || !block {
		t.Fatalf("expected B to close guide, got acts=%v open=%v block=%v", acts, mg.IsGuideOpen, block)
	}
}
