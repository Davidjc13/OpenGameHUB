package media_test

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/media"
)

type stubVol struct{}

func (stubVol) GetVolume() (float32, bool, bool)     { return 0.5, false, true }
func (stubVol) StepVolume(int) (float32, bool, bool) { return 0.6, false, true }
func (stubVol) SetMute(bool) bool                    { return true }

type stubTransport struct{}

func (stubTransport) QuerySpotifyTitle() (string, bool) { return "Artist - Track", true }
func (stubTransport) SendTransport(media.Transport)     {}

func TestMediaAdapter_SnapshotAndControls(t *testing.T) {
	ctrl := media.NewController(stubVol{}, stubTransport{}, nil)
	adapter := media.NewMediaAdapter(ctrl)
	adapter.Refresh()

	snap := adapter.Snapshot()
	if !snap.Available || snap.Title != "Track" || snap.Artist != "Artist" || snap.Volume != 50 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	adapter.BumpVolume(1)
	if adapter.Snapshot().Volume != 60 {
		t.Fatalf("expected volume 60 after bump, got %d", adapter.Snapshot().Volume)
	}
}
