package input

import (
	"testing"
	"time"
)

func TestCollectGamepadInputsEdgesAndStickRepeat(t *testing.T) {
	var rep RepeatState
	prev := GamepadButtons{}
	cur := GamepadButtons{A: true, LeftShoulder: true, ThumbX: 25000}

	got := CollectGamepadInputs(prev, cur, &rep, 33*time.Millisecond)
	if len(got) != 3 || got[0] != InputActivate || got[1] != InputPreviousCategory || got[2] != InputMoveRight {
		t.Fatalf("unexpected initial inputs: %v", got)
	}

	// Held buttons should not re-emit; stick should wait for InitialRepeat (420ms)
	got2 := CollectGamepadInputs(cur, cur, &rep, 200*time.Millisecond)
	if len(got2) != 0 {
		t.Fatalf("expected no repeat before initial delay, got %v", got2)
	}

	got3 := CollectGamepadInputs(cur, cur, &rep, 250*time.Millisecond)
	if len(got3) != 1 || got3[0] != InputMoveRight {
		t.Fatalf("expected stick repeat after initial delay, got %v", got3)
	}

	// Subsequent repeat every 140ms
	got4 := CollectGamepadInputs(cur, cur, &rep, 150*time.Millisecond)
	if len(got4) != 1 || got4[0] != InputMoveRight {
		t.Fatalf("expected sustained stick repeat, got %v", got4)
	}
}

func TestMediaGuideHoldTapAndTriggers(t *testing.T) {
	var mg MediaGuideInput

	// Quick tap X -> Play/Pause
	acts, block := mg.Process(GamepadButtons{}, GamepadButtons{X: true}, 33*time.Millisecond)
	if len(acts) != 0 || !block {
		t.Fatalf("expected X down to block nav without emitting action, got acts=%v block=%v", acts, block)
	}
	acts, block = mg.Process(GamepadButtons{X: true}, GamepadButtons{}, 100*time.Millisecond)
	if len(acts) != 1 || acts[0] != MediaTogglePlay || block {
		t.Fatalf("expected tap X to emit MediaTogglePlay, got acts=%v block=%v", acts, block)
	}

	// Hold X >= 350ms -> open Media Guide
	_, _ = mg.Process(GamepadButtons{}, GamepadButtons{X: true}, 33*time.Millisecond)
	acts, _ = mg.Process(GamepadButtons{X: true}, GamepadButtons{X: true}, 360*time.Millisecond)
	if len(acts) != 1 || acts[0] != MediaGuideOpened || !mg.IsGuideOpen {
		t.Fatalf("expected guide to open on 350ms hold, got acts=%v open=%v", acts, mg.IsGuideOpen)
	}

	// Right trigger raises volume while open
	acts, _ = mg.Process(GamepadButtons{X: true}, GamepadButtons{X: true, RightTrigger: 200}, 33*time.Millisecond)
	if len(acts) != 1 || acts[0] != MediaVolumeUp {
		t.Fatalf("expected MediaVolumeUp on RT, got %v", acts)
	}

	// Press B closes guide
	acts, block = mg.Process(GamepadButtons{X: true}, GamepadButtons{X: true, B: true}, 33*time.Millisecond)
	if len(acts) != 1 || acts[0] != MediaGuideClosed || mg.IsGuideOpen || !block {
		t.Fatalf("expected B to close guide, got acts=%v open=%v block=%v", acts, mg.IsGuideOpen, block)
	}
}
