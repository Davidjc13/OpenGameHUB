package media

import (
	"math"
	"strings"
	"sync"
	"time"
)

type Transport int

const (
	TransportPlayPause Transport = iota
	TransportNext
	TransportPrevious
)

type Snapshot struct {
	Available  bool
	Title      string
	Artist     string
	IsPlaying  bool
	SourceApp  string
	Volume     int // 0..100
	Muted      bool
	CanVolume  bool
	OSDVisible bool
	OSDText    string
}

type VolumeBackend interface {
	GetVolume() (level float32, muted bool, ok bool)
	StepVolume(deltaSteps int) (level float32, muted bool, ok bool)
	SetMute(muted bool) bool
}

type TransportBackend interface {
	QuerySpotifyTitle() (string, bool)
	SendTransport(t Transport)
}

// SpotifyPlaybackFromTitle parses a Spotify desktop window title ("Artist - Track").
func SpotifyPlaybackFromTitle(title string) Snapshot {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return Snapshot{}
	}
	if strings.EqualFold(trimmed, "Spotify") ||
		strings.EqualFold(trimmed, "Spotify Premium") ||
		strings.EqualFold(trimmed, "Spotify Free") {
		return Snapshot{
			Available: true,
			Title:     "Spotify",
			IsPlaying: false,
			SourceApp: "Spotify",
		}
	}
	parts := strings.SplitN(trimmed, " - ", 2)
	artist := "Spotify"
	track := trimmed
	if len(parts) == 2 {
		artist = strings.TrimSpace(parts[0])
		track = strings.TrimSpace(parts[1])
	}
	return Snapshot{
		Available: true,
		Title:     track,
		Artist:    artist,
		IsPlaying: true,
		SourceApp: "Spotify",
	}
}

type SpotifyTracker struct {
	lastTitle string
	paused    bool
}

func (s *SpotifyTracker) Observe(title string) Snapshot {
	snap := SpotifyPlaybackFromTitle(title)
	if !snap.Available {
		s.lastTitle = ""
		s.paused = false
		return snap
	}
	trimmed := strings.TrimSpace(title)
	if trimmed != s.lastTitle {
		s.lastTitle = trimmed
		s.paused = false
	}
	if snap.IsPlaying {
		snap.IsPlaying = !s.paused
	}
	return snap
}

func (s *SpotifyTracker) NoteToggle()  { s.paused = !s.paused }
func (s *SpotifyTracker) NoteSkipped() { s.paused = false }

// Controller coordinates system media transport, Spotify metadata, CoreAudio volume, and 2s OSD.
type Controller struct {
	mu        sync.Mutex
	vol       VolumeBackend
	transport TransportBackend
	tracker   SpotifyTracker
	snap      Snapshot
	osdUntil  time.Time
	onChange  func()
	stopCh    chan struct{}
	running   bool
}

func NewController(vol VolumeBackend, transport TransportBackend, onChange func()) *Controller {
	if vol == nil {
		vol = newPlatformVolumeBackend()
	}
	if transport == nil {
		transport = newPlatformTransportBackend()
	}
	return &Controller{
		vol:       vol,
		transport: transport,
		onChange:  onChange,
	}
}

func (c *Controller) SetOnChange(fn func()) {
	c.mu.Lock()
	c.onChange = fn
	c.mu.Unlock()
}

func (c *Controller) Start() {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running = true
	c.stopCh = make(chan struct{})
	stopCh := c.stopCh
	c.mu.Unlock()

	go func() {
		c.Refresh()
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				c.Refresh()
			}
		}
	}()
}

func (c *Controller) Stop() {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	c.running = false
	close(c.stopCh)
	c.osdUntil = time.Time{}
	c.snap.OSDVisible = false
	c.mu.Unlock()
}

func (c *Controller) Refresh() {
	title, _ := c.transport.QuerySpotifyTitle()
	level, muted, volOK := c.vol.GetVolume()

	c.mu.Lock()
	next := c.tracker.Observe(title)
	if !next.Available {
		next.Title = "System Media"
		next.SourceApp = "System"
	}
	next.CanVolume = volOK
	if volOK {
		next.Volume = int(math.Round(float64(clamp01(level)) * 100))
		next.Muted = muted || next.Volume == 0
	} else {
		next.Volume = 100
	}
	if !c.osdUntil.IsZero() && time.Now().Before(c.osdUntil) {
		next.OSDVisible = true
		next.OSDText = c.snap.OSDText
	}
	changed := next != c.snap
	c.snap = next
	cb := c.onChange
	c.mu.Unlock()

	if changed && cb != nil {
		cb()
	}
}

func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.snap
	if s.OSDVisible && !c.osdUntil.IsZero() && time.Now().After(c.osdUntil) {
		s.OSDVisible = false
		c.snap.OSDVisible = false
	}
	return s
}

func (c *Controller) TogglePlayPause() {
	c.transport.SendTransport(TransportPlayPause)
	c.mu.Lock()
	c.tracker.NoteToggle()
	c.snap.IsPlaying = !c.snap.IsPlaying
	cb := c.onChange
	c.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (c *Controller) Next() {
	c.transport.SendTransport(TransportNext)
	c.mu.Lock()
	c.tracker.NoteSkipped()
	c.mu.Unlock()
	go func() {
		time.Sleep(350 * time.Millisecond)
		c.Refresh()
	}()
}

func (c *Controller) Previous() {
	c.transport.SendTransport(TransportPrevious)
	c.mu.Lock()
	c.tracker.NoteSkipped()
	c.mu.Unlock()
	go func() {
		time.Sleep(350 * time.Millisecond)
		c.Refresh()
	}()
}

func (c *Controller) BumpVolume(steps int) {
	if steps == 0 {
		return
	}
	level, muted, ok := c.vol.StepVolume(steps)
	c.mu.Lock()
	if ok {
		c.snap.CanVolume = true
		c.snap.Volume = int(math.Round(float64(clamp01(level)) * 100))
		c.snap.Muted = muted
	}
	c.pulseOSDLocked()
	cb := c.onChange
	c.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (c *Controller) ToggleMute() {
	c.mu.Lock()
	wantMute := !c.snap.Muted
	c.mu.Unlock()

	if c.vol.SetMute(wantMute) {
		level, muted, ok := c.vol.GetVolume()
		c.mu.Lock()
		if ok {
			c.snap.CanVolume = true
			c.snap.Volume = int(math.Round(float64(clamp01(level)) * 100))
			c.snap.Muted = muted
		} else {
			c.snap.Muted = wantMute
		}
		c.pulseOSDLocked()
		cb := c.onChange
		c.mu.Unlock()
		if cb != nil {
			cb()
		}
		return
	}

	c.mu.Lock()
	c.pulseOSDLocked()
	cb := c.onChange
	c.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (c *Controller) pulseOSDLocked() {
	c.osdUntil = time.Now().Add(2 * time.Second)
	c.snap.OSDVisible = true
	if !c.snap.CanVolume {
		c.snap.OSDText = "Volume unavailable"
	} else if c.snap.Muted {
		c.snap.OSDText = "Muted"
	} else {
		c.snap.OSDText = "Volume"
	}
	cb := c.onChange
	until := c.osdUntil
	go func() {
		time.Sleep(2100 * time.Millisecond)
		c.mu.Lock()
		if c.osdUntil.Equal(until) {
			c.snap.OSDVisible = false
			c.osdUntil = time.Time{}
		}
		c.mu.Unlock()
		if cb != nil {
			cb()
		}
	}()
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
