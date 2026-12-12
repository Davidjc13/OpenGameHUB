//go:build windows

package winapi

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	discordHandshakeOp uint32 = 0
	discordFrameOp     uint32 = 1
)

type DiscordActivity struct {
	Details string
	State   string
}

type DiscordIPC struct {
	mu          sync.Mutex
	handle      syscall.Handle
	connectedID string
	retryAfter  time.Time
}

func NewDiscordIPC() *DiscordIPC {
	return &DiscordIPC{handle: syscall.InvalidHandle}
}

func IsDiscordApplicationID(value string) bool {
	id := strings.TrimSpace(value)
	if len(id) < 17 || len(id) > 20 {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (d *DiscordIPC) Publish(applicationID string, activity *DiscordActivity) {
	id := strings.TrimSpace(applicationID)
	d.mu.Lock()
	defer d.mu.Unlock()

	if !IsDiscordApplicationID(id) || activity == nil {
		d.closeLocked()
		return
	}
	if !d.ensureConnectedLocked(id) {
		return
	}

	payload := map[string]any{
		"cmd":   "SET_ACTIVITY",
		"nonce": fmt.Sprintf("%d", time.Now().UnixNano()),
		"args": map[string]any{
			"pid": os.Getpid(),
			"activity": map[string]any{
				"details":  truncateRunes(strings.TrimSpace(activity.Details), 128),
				"state":    truncateRunes(strings.TrimSpace(activity.State), 128),
				"instance": false,
				"assets": map[string]string{
					"large_text": "OpenGameHUB",
				},
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	if err := d.writeFrameLocked(discordFrameOp, raw); err != nil {
		d.closeLocked()
		d.retryAfter = time.Now().Add(15 * time.Second)
	}
}

func (d *DiscordIPC) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closeLocked()
}

func (d *DiscordIPC) closeLocked() {
	if d.handle != syscall.InvalidHandle && d.handle != 0 {
		_ = syscall.CloseHandle(d.handle)
	}
	d.handle = syscall.InvalidHandle
	d.connectedID = ""
}

func (d *DiscordIPC) ensureConnectedLocked(appID string) bool {
	if d.handle != syscall.InvalidHandle && d.connectedID == appID {
		return true
	}
	if time.Now().Before(d.retryAfter) {
		return false
	}
	d.closeLocked()

	for i := 0; i < 10; i++ {
		pipePath := fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i)
		p, err := syscall.UTF16PtrFromString(pipePath)
		if err != nil {
			continue
		}
		h, err := syscall.CreateFile(
			p,
			syscall.GENERIC_READ|syscall.GENERIC_WRITE,
			0,
			nil,
			syscall.OPEN_EXISTING,
			0,
			0,
		)
		if err != nil || h == syscall.InvalidHandle {
			continue
		}

		d.handle = h
		hs, _ := json.Marshal(map[string]any{"v": 1, "client_id": appID})
		if err := d.writeFrameLocked(discordHandshakeOp, hs); err != nil {
			d.closeLocked()
			continue
		}
		d.connectedID = appID
		return true
	}

	d.retryAfter = time.Now().Add(15 * time.Second)
	return false
}

func (d *DiscordIPC) writeFrameLocked(op uint32, payload []byte) error {
	buf := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint32(buf[0:4], op)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(payload)))
	copy(buf[8:], payload)

	var written uint32
	return syscall.WriteFile(d.handle, buf, &written, nil)
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// keep unsafe import clean if needed later
var _ = unsafe.Sizeof(uint32(0))
