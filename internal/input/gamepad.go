package input

import "time"

// ConsoleInput represents normalized navigation/action inputs from gamepad or keyboard.
type ConsoleInput int

const (
	InputNone ConsoleInput = iota
	InputMoveLeft
	InputMoveRight
	InputMoveUp
	InputMoveDown
	InputPreviousCategory
	InputNextCategory
	InputActivate
	InputFavorite
	InputBack
	InputMediaToggle
	InputMediaNext
	InputMediaPrevious
)

// MediaAction represents actions emitted by the Console Media Guide hold/tap state machine.
type MediaAction int

const (
	MediaTogglePlay MediaAction = iota
	MediaSkipPrev
	MediaSkipNext
	MediaVolumeUp
	MediaVolumeDown
	MediaMute
	MediaSearch
	MediaGuideOpened
	MediaGuideClosed
)

// GamepadButtons captures one XInput controller snapshot.
type GamepadButtons struct {
	A             bool
	B             bool
	X             bool
	Y             bool
	Up            bool
	Down          bool
	Left          bool
	Right         bool
	LeftShoulder  bool
	RightShoulder bool
	Back          bool
	Start         bool
	LeftThumb     bool
	LeftTrigger   byte
	RightTrigger  byte
	ThumbX        int16
	ThumbY        int16
}

// RepeatState tracks hold-to-repeat cadence for analog sticks and triggers.
type RepeatState struct {
	Direction              int
	Elapsed                time.Duration
	WaitingForInitialDelay bool
}

func (r *RepeatState) Reset() {
	r.Direction = 0
	r.Elapsed = 0
	r.WaitingForInitialDelay = false
}

const (
	StickDeadzone    int16 = 12000
	TriggerFloor     byte  = 30
	InitialRepeat          = 420 * time.Millisecond
	RepeatInterval         = 140 * time.Millisecond
	MediaHoldTime          = 350 * time.Millisecond
	InteractivePoll        = 33 * time.Millisecond
	IdlePoll               = 400 * time.Millisecond
)

// CollectGamepadInputs diffs previous vs current snapshots and applies stick deadzone + repeat.
func CollectGamepadInputs(prev, cur GamepadButtons, repeat *RepeatState, elapsed time.Duration) []ConsoleInput {
	var out []ConsoleInput
	if pressed(prev.A, cur.A) {
		out = append(out, InputActivate)
	}
	if pressed(prev.B, cur.B) {
		out = append(out, InputBack)
	}
	if pressed(prev.Y, cur.Y) {
		out = append(out, InputFavorite)
	}
	if pressed(prev.LeftShoulder, cur.LeftShoulder) {
		out = append(out, InputPreviousCategory)
	}
	if pressed(prev.RightShoulder, cur.RightShoulder) {
		out = append(out, InputNextCategory)
	}

	usedDpad := false
	if pressed(prev.Left, cur.Left) {
		out = append(out, InputMoveLeft)
		usedDpad = true
	}
	if pressed(prev.Right, cur.Right) {
		out = append(out, InputMoveRight)
		usedDpad = true
	}
	if pressed(prev.Up, cur.Up) {
		out = append(out, InputMoveUp)
		usedDpad = true
	}
	if pressed(prev.Down, cur.Down) {
		out = append(out, InputMoveDown)
		usedDpad = true
	}

	if !usedDpad && repeat != nil {
		collectStick(cur.ThumbX, cur.ThumbY, repeat, elapsed, &out)
	}
	return out
}

func collectStick(thumbX, thumbY int16, repeat *RepeatState, elapsed time.Duration, out *[]ConsoleInput) {
	ax, ay := abs16(thumbX), abs16(thumbY)
	horizontal := ax >= ay
	val := thumbY
	if horizontal {
		val = thumbX
	}

	dir := 0
	if val > StickDeadzone {
		dir = 1
	} else if val < -StickDeadzone {
		dir = -1
	}
	if dir == 0 {
		repeat.Reset()
		return
	}

	signed := dir * 2
	var inp ConsoleInput
	if horizontal {
		signed = dir
		if dir > 0 {
			inp = InputMoveRight
		} else {
			inp = InputMoveLeft
		}
	} else {
		if dir > 0 {
			inp = InputMoveUp
		} else {
			inp = InputMoveDown
		}
	}

	if signed != repeat.Direction {
		repeat.Direction = signed
		repeat.Elapsed = 0
		repeat.WaitingForInitialDelay = true
		*out = append(*out, inp)
		return
	}

	repeat.Elapsed += elapsed
	if repeat.WaitingForInitialDelay {
		if repeat.Elapsed < InitialRepeat {
			return
		}
		repeat.WaitingForInitialDelay = false
		repeat.Elapsed = 0
		*out = append(*out, inp)
		return
	}

	if repeat.Elapsed < RepeatInterval {
		return
	}
	repeat.Elapsed -= RepeatInterval
	*out = append(*out, inp)
}

// HasGamepadActivity reports whether any button changed or stick/trigger passed threshold.
func HasGamepadActivity(prev, cur GamepadButtons) bool {
	if prev.A != cur.A || prev.B != cur.B || prev.X != cur.X || prev.Y != cur.Y ||
		prev.Up != cur.Up || prev.Down != cur.Down || prev.Left != cur.Left || prev.Right != cur.Right ||
		prev.LeftShoulder != cur.LeftShoulder || prev.RightShoulder != cur.RightShoulder ||
		prev.Back != cur.Back || prev.Start != cur.Start || prev.LeftThumb != cur.LeftThumb {
		return true
	}
	if cur.LeftTrigger >= TriggerFloor || cur.RightTrigger >= TriggerFloor {
		return true
	}
	return abs16(cur.ThumbX) > int(StickDeadzone) || abs16(cur.ThumbY) > int(StickDeadzone)
}

// MediaGuideInput tracks holding X (350ms) to open the Console Media Guide overlay,
// tapping X for Play/Pause, LT/RT for volume, and Back/Start for Search.
type MediaGuideInput struct {
	triggerRepeat      RepeatState
	xHeld              time.Duration
	xDown              bool
	openedThisPress    bool
	ignoreXUntilUp     bool
	IsGuideOpen        bool
	IsCharging         bool
	HoldProgress       float64
}

func (m *MediaGuideInput) Reset() {
	m.triggerRepeat.Reset()
	m.xHeld = 0
	m.xDown = false
	m.openedThisPress = false
	m.ignoreXUntilUp = false
	m.IsGuideOpen = false
	m.IsCharging = false
	m.HoldProgress = 0
}

func (m *MediaGuideInput) BlocksNavigation() bool {
	return m.IsGuideOpen || (m.xDown && !m.ignoreXUntilUp)
}

func (m *MediaGuideInput) Process(prev, cur GamepadButtons, elapsed time.Duration) ([]MediaAction, bool) {
	var actions []MediaAction

	if pressed(prev.B, cur.B) {
		if m.IsGuideOpen {
			m.closeGuide(&actions)
			m.ignoreXUntilUp = cur.X
			m.refreshCharge()
			return actions, true
		}
		if m.xDown {
			m.ignoreXUntilUp = cur.X
			m.xHeld = 0
			m.refreshCharge()
			return actions, true
		}
	}

	if pressed(prev.Back, cur.Back) || pressed(prev.Start, cur.Start) {
		if m.IsGuideOpen {
			m.closeGuide(&actions)
		}
		actions = append(actions, MediaSearch)
		m.refreshCharge()
		return actions, m.BlocksNavigation()
	}

	m.trackHold(cur, elapsed, &actions)

	if m.IsGuideOpen {
		if pressed(prev.Left, cur.Left) {
			actions = append(actions, MediaSkipPrev)
		}
		if pressed(prev.Right, cur.Right) {
			actions = append(actions, MediaSkipNext)
		}
		if pressed(prev.Y, cur.Y) {
			actions = append(actions, MediaMute)
		}
		m.collectTriggers(cur, elapsed, &actions)
	} else {
		m.triggerRepeat.Reset()
	}

	m.refreshCharge()
	return actions, m.BlocksNavigation()
}

func (m *MediaGuideInput) trackHold(cur GamepadButtons, elapsed time.Duration, actions *[]MediaAction) {
	if !cur.X {
		if m.xDown && !m.openedThisPress && !m.ignoreXUntilUp {
			*actions = append(*actions, MediaTogglePlay)
		}
		m.xDown = false
		m.xHeld = 0
		m.openedThisPress = false
		m.ignoreXUntilUp = false
		return
	}

	if !m.xDown {
		m.xDown = true
		m.xHeld = 0
		m.openedThisPress = false
		return
	}

	if m.openedThisPress || m.ignoreXUntilUp {
		return
	}

	m.xHeld += elapsed
	if m.xHeld < MediaHoldTime {
		return
	}

	m.IsGuideOpen = true
	m.openedThisPress = true
	*actions = append(*actions, MediaGuideOpened)
}

func (m *MediaGuideInput) closeGuide(actions *[]MediaAction) {
	if !m.IsGuideOpen {
		return
	}
	m.IsGuideOpen = false
	m.triggerRepeat.Reset()
	*actions = append(*actions, MediaGuideClosed)
}

func (m *MediaGuideInput) refreshCharge() {
	m.IsCharging = m.xDown && !m.IsGuideOpen && !m.openedThisPress && !m.ignoreXUntilUp
	if m.IsCharging {
		p := float64(m.xHeld) / float64(MediaHoldTime)
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		m.HoldProgress = p
	} else {
		m.HoldProgress = 0
	}
}

func (m *MediaGuideInput) collectTriggers(cur GamepadButtons, elapsed time.Duration, actions *[]MediaAction) {
	left := cur.LeftTrigger >= TriggerFloor
	right := cur.RightTrigger >= TriggerFloor
	dir := 0
	if left && right {
		if cur.RightTrigger >= cur.LeftTrigger {
			dir = 1
		} else {
			dir = -1
		}
	} else if right {
		dir = 1
	} else if left {
		dir = -1
	}

	if dir == 0 {
		m.triggerRepeat.Reset()
		return
	}

	act := MediaVolumeDown
	if dir > 0 {
		act = MediaVolumeUp
	}

	if dir != m.triggerRepeat.Direction {
		m.triggerRepeat.Direction = dir
		m.triggerRepeat.Elapsed = 0
		m.triggerRepeat.WaitingForInitialDelay = true
		*actions = append(*actions, act)
		return
	}

	m.triggerRepeat.Elapsed += elapsed
	if m.triggerRepeat.WaitingForInitialDelay {
		if m.triggerRepeat.Elapsed < InitialRepeat {
			return
		}
		m.triggerRepeat.WaitingForInitialDelay = false
		m.triggerRepeat.Elapsed = 0
		*actions = append(*actions, act)
		return
	}

	if m.triggerRepeat.Elapsed < RepeatInterval {
		return
	}
	m.triggerRepeat.Elapsed -= RepeatInterval
	*actions = append(*actions, act)
}

func pressed(prev, cur bool) bool {
	return !prev && cur
}

func abs16(v int16) int {
	if v < 0 {
		return -int(v)
	}
	return int(v)
}
