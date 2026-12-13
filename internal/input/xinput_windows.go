//go:build windows

package input

import (
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	xinputDpadUp        = 0x0001
	xinputDpadDown      = 0x0002
	xinputDpadLeft      = 0x0004
	xinputDpadRight     = 0x0008
	xinputStart         = 0x0010
	xinputBack          = 0x0020
	xinputLeftThumb     = 0x0040
	xinputLeftShoulder  = 0x0100
	xinputRightShoulder = 0x0200
	xinputA             = 0x1000
	xinputB             = 0x2000
	xinputX             = 0x4000
	xinputY             = 0x8000
)

type xinputGamepad struct {
	Buttons      uint16
	LeftTrigger  byte
	RightTrigger byte
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type xinputState struct {
	PacketNumber uint32
	Gamepad      xinputGamepad
}

var (
	xinputOnce    sync.Once
	xinputGetProc *syscall.Proc

	modUser32Input       = syscall.NewLazyDLL("user32.dll")
	procGetForegroundWnd = modUser32Input.NewProc("GetForegroundWindow")
	procGetWindowPID     = modUser32Input.NewProc("GetWindowThreadProcessId")
)

func loadXInput() *syscall.Proc {
	xinputOnce.Do(func() {
		for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
			dll, err := syscall.LoadDLL(name)
			if err != nil {
				continue
			}
			proc, err := dll.FindProc("XInputGetState")
			if err == nil {
				xinputGetProc = proc
				return
			}
		}
	})
	return xinputGetProc
}

// ReadFirstGamepad reads controller slots 0..3 and returns the first connected XInput pad.
func ReadFirstGamepad() (GamepadButtons, bool) {
	proc := loadXInput()
	if proc == nil {
		return GamepadButtons{}, false
	}
	var st xinputState
	for idx := uintptr(0); idx < 4; idx++ {
		r, _, _ := proc.Call(idx, uintptr(unsafe.Pointer(&st)))
		if r != 0 {
			continue
		}
		g := st.Gamepad
		return GamepadButtons{
			A:             g.Buttons&xinputA != 0,
			B:             g.Buttons&xinputB != 0,
			X:             g.Buttons&xinputX != 0,
			Y:             g.Buttons&xinputY != 0,
			Up:            g.Buttons&xinputDpadUp != 0,
			Down:          g.Buttons&xinputDpadDown != 0,
			Left:          g.Buttons&xinputDpadLeft != 0,
			Right:         g.Buttons&xinputDpadRight != 0,
			LeftShoulder:  g.Buttons&xinputLeftShoulder != 0,
			RightShoulder: g.Buttons&xinputRightShoulder != 0,
			Back:          g.Buttons&xinputBack != 0,
			Start:         g.Buttons&xinputStart != 0,
			LeftThumb:     g.Buttons&xinputLeftThumb != 0,
			LeftTrigger:   g.LeftTrigger,
			RightTrigger:  g.RightTrigger,
			ThumbX:        g.ThumbLX,
			ThumbY:        g.ThumbLY,
		}, true
	}
	return GamepadButtons{}, false
}

// IsCurrentProcessForeground returns true when any window owned by this process has focus.
func IsCurrentProcessForeground() bool {
	hwnd, _, _ := procGetForegroundWnd.Call()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	_, _, _ = procGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return int(pid) == os.Getpid()
}

// XInputPoller polls connected controllers at 33ms when active/connected and 400ms when idle.
type XInputPoller struct {
	interactive atomic.Bool
	stopCh      chan struct{}
	once        sync.Once
	onFrame     func(prev, cur GamepadButtons, elapsed time.Duration)
}

func NewXInputPoller(onFrame func(prev, cur GamepadButtons, elapsed time.Duration)) *XInputPoller {
	return &XInputPoller{
		stopCh:  make(chan struct{}),
		onFrame: onFrame,
	}
}

func (p *XInputPoller) SetInteractive(active bool) {
	p.interactive.Store(active)
}

func (p *XInputPoller) Start() {
	go p.loop()
}

func (p *XInputPoller) Stop() {
	p.once.Do(func() { close(p.stopCh) })
}

func (p *XInputPoller) loop() {
	var prev GamepadButtons
	hasSample := false
	lastPoll := time.Now()
	interval := IdlePoll
	timer := time.NewTimer(interval)
	defer timer.Stop()

	for {
		select {
		case <-p.stopCh:
			return
		case <-timer.C:
			fg := IsCurrentProcessForeground()
			padConnected := false
			if fg {
				if cur, ok := ReadFirstGamepad(); ok {
					padConnected = true
					now := time.Now()
					if !hasSample {
						prev = cur
						hasSample = true
						lastPoll = now
					} else {
						elapsed := now.Sub(lastPoll)
						if elapsed < 0 {
							elapsed = 0
						}
						lastPoll = now
						if p.onFrame != nil {
							p.onFrame(prev, cur, elapsed)
						}
						prev = cur
					}
				} else {
					hasSample = false
				}
			} else {
				hasSample = false
			}

			if fg && (p.interactive.Load() || padConnected) {
				interval = InteractivePoll
			} else {
				interval = IdlePoll
			}
			timer.Reset(interval)
		}
	}
}
