package media

import "github.com/Davidjc13/OpenGameHUB/internal/application"

// Compile-time port conformance check.
var _ application.MediaController = (*MediaAdapter)(nil)

// MediaAdapter wraps *Controller to implement application.MediaController.
type MediaAdapter struct {
	ctrl *Controller
}

func NewMediaAdapter(ctrl *Controller) *MediaAdapter {
	if ctrl == nil {
		ctrl = NewController(nil, nil, nil)
	}
	return &MediaAdapter{ctrl: ctrl}
}

func (m *MediaAdapter) SetOnChange(fn func()) {
	if m != nil && m.ctrl != nil {
		m.ctrl.SetOnChange(fn)
	}
}

func (m *MediaAdapter) Start() {
	if m != nil && m.ctrl != nil {
		m.ctrl.Start()
	}
}

func (m *MediaAdapter) Stop() {
	if m != nil && m.ctrl != nil {
		m.ctrl.Stop()
	}
}

func (m *MediaAdapter) Refresh() {
	if m != nil && m.ctrl != nil {
		m.ctrl.Refresh()
	}
}

func (m *MediaAdapter) Snapshot() application.MediaSnapshot {
	if m == nil || m.ctrl == nil {
		return application.MediaSnapshot{}
	}
	s := m.ctrl.Snapshot()
	return application.MediaSnapshot{
		Available:  s.Available,
		Title:      s.Title,
		Artist:     s.Artist,
		IsPlaying:  s.IsPlaying,
		SourceApp:  s.SourceApp,
		Volume:     s.Volume,
		Muted:      s.Muted,
		CanVolume:  s.CanVolume,
		OSDVisible: s.OSDVisible,
		OSDText:    s.OSDText,
	}
}

func (m *MediaAdapter) TogglePlayPause() {
	if m != nil && m.ctrl != nil {
		m.ctrl.TogglePlayPause()
	}
}

func (m *MediaAdapter) Next() {
	if m != nil && m.ctrl != nil {
		m.ctrl.Next()
	}
}

func (m *MediaAdapter) Previous() {
	if m != nil && m.ctrl != nil {
		m.ctrl.Previous()
	}
}

func (m *MediaAdapter) BumpVolume(steps int) {
	if m != nil && m.ctrl != nil {
		m.ctrl.BumpVolume(steps)
	}
}

func (m *MediaAdapter) ToggleMute() {
	if m != nil && m.ctrl != nil {
		m.ctrl.ToggleMute()
	}
}
