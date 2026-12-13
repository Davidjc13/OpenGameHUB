package application

import (
	"context"
	"errors"
	"strings"
)

// UpdateUseCase coordinates checking for new releases and running verified updates.
type UpdateUseCase struct {
	service  UpdateService
	launcher GameLauncher
	logger   Logger
}

func NewUpdateUseCase(service UpdateService, launcher GameLauncher, logger Logger) *UpdateUseCase {
	return &UpdateUseCase{
		service:  service,
		launcher: launcher,
		logger:   logger,
	}
}

// CheckForUpdate queries the configured UpdateService for a release newer than currentVersion.
// Returns (nil, nil) when no newer release is available.
func (u *UpdateUseCase) CheckForUpdate(ctx context.Context, currentVersion string) (*ReleaseInfo, error) {
	if u.service == nil {
		return nil, ErrNotConfigured
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return u.service.CheckLatest(ctx, strings.TrimSpace(currentVersion))
}

// InstallUpdate downloads, verifies, and launches the installer for rel.
// On failure, logs diagnostics and opens the release HTML page if a launcher is wired.
func (u *UpdateUseCase) InstallUpdate(ctx context.Context, rel *ReleaseInfo, onProgress func(downloaded, total int64)) error {
	if u.service == nil {
		return ErrNotConfigured
	}
	if rel == nil {
		return ErrInvalidInput
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if u.logger != nil {
		u.logger.Infof("downloading update %s (%s)", rel.TagName, rel.AssetName)
	}
	err := u.service.DownloadAndInstall(ctx, rel, onProgress)
	if err != nil {
		if u.logger != nil {
			if errors.Is(err, ErrNoChecksum) {
				u.logger.Warnf("update %s has no sha256 asset; opening release page", rel.TagName)
			} else {
				u.logger.Errorf("update download/install failed for %s: %v", rel.TagName, err)
			}
		}
		_ = u.OpenReleasePage(rel)
		return err
	}

	if u.logger != nil {
		u.logger.Infof("verified update %s; ready to apply", rel.TagName)
	}
	return nil
}

// OpenReleasePage opens the GitHub release page in the user's browser.
func (u *UpdateUseCase) OpenReleasePage(rel *ReleaseInfo) error {
	if rel == nil || strings.TrimSpace(rel.HTMLURL) == "" {
		return ErrInvalidInput
	}
	if u.launcher == nil {
		return ErrNotConfigured
	}
	return u.launcher.OpenURL(rel.HTMLURL)
}
