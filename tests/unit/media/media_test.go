package media_test

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/media"
)

type fakeVolume struct {
	level float32
	muted bool
}

func (f *fakeVolume) GetVolume() (float32, bool, bool) { return f.level, f.muted, true }
func (f *fakeVolume) StepVolume(steps int) (float32, bool, bool) {
	if steps > 0 {
		f.muted = false
	}
	f.level += float32(steps) * 0.05
	if f.level < 0 {
		f.level = 0
	}
	if f.level > 1 {
		f.level = 1
	}
	return f.level, f.muted, true
}
func (f *fakeVolume) SetMute(m bool) bool { f.muted = m; return true }

type fakeTransport struct {
	title string
	sent  []media.Transport
}

func (f *fakeTransport) QuerySpotifyTitle() (string, bool) { return f.title, f.title != "" }
func (f *fakeTransport) SendTransport(t media.Transport)   { f.sent = append(f.sent, t) }

func TestSpotifyPlaybackFromTitle(t *testing.T) {
	idle := media.SpotifyPlaybackFromTitle("Spotify Premium")
	if !idle.Available || idle.IsPlaying || idle.Title != "Spotify" {
		t.Fatalf("unexpected idle snapshot: %+v", idle)
	}
	playing := media.SpotifyPlaybackFromTitle("Daft Punk - Aerodynamic")
	if !playing.Available || !playing.IsPlaying || playing.Artist != "Daft Punk" || playing.Title != "Aerodynamic" {
		t.Fatalf("unexpected playing snapshot: %+v", playing)
	}
}

func TestControllerVolumeAndTransport(t *testing.T) {
	vol := &fakeVolume{level: 0.50, muted: false}
	tr := &fakeTransport{title: "C418 - Sweden"}
	ctrl := media.NewController(vol, tr, nil)

	ctrl.Refresh()
	s := ctrl.Snapshot()
	if !s.Available || s.Artist != "C418" || s.Title != "Sweden" || s.Volume != 50 || s.Muted {
		t.Fatalf("unexpected initial snapshot: %+v", s)
	}

	ctrl.BumpVolume(2)
	s = ctrl.Snapshot()
	if s.Volume != 60 || !s.OSDVisible {
		t.Fatalf("expected volume 60 + OSD visible, got %+v", s)
	}

	ctrl.ToggleMute()
	s = ctrl.Snapshot()
	if !s.Muted || !s.OSDVisible {
		t.Fatalf("expected muted + OSD visible, got %+v", s)
	}

	ctrl.TogglePlayPause()
	if len(tr.sent) != 1 || tr.sent[0] != media.TransportPlayPause {
		t.Fatalf("expected PlayPause sent, got %v", tr.sent)
	}
}
