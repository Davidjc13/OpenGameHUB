package updates_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/updates"
)

func TestUpdaterAdapter_CheckLatestAndDownloadAndInstall(t *testing.T) {
	payload := []byte("verified-setup-binary-payload")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.1.0/OpenGameHUB-Setup-1.1.0.exe.sha256":
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(hexSum + "  OpenGameHUB-Setup-1.1.0.exe\n")),
				}, nil
			case "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.1.0/OpenGameHUB-Setup-1.1.0.exe":
				return &http.Response{
					StatusCode:    200,
					ContentLength: int64(len(payload)),
					Body:          io.NopCloser(strings.NewReader(string(payload))),
				}, nil
			default:
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
		}),
	}

	var launchedPath string
	adapter := updates.NewUpdaterAdapterWithOptions(updates.UpdaterOptions{
		Client:      client,
		DestDir:     t.TempDir(),
		RelaunchExe: `C:\Program Files\OpenGameHUB\OpenGameHUB.exe`,
		FetchFn: func(ctx context.Context, client *http.Client) (*updates.ReleaseInfo, error) {
			return &updates.ReleaseInfo{
				TagName:             "1.1.0",
				HTMLURL:             "https://github.com/Davidjc13/OpenGameHUB/releases/tag/1.1.0",
				DownloadURL:         "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.1.0/OpenGameHUB-Setup-1.1.0.exe",
				AssetName:           "OpenGameHUB-Setup-1.1.0.exe",
				AssetSizeBytes:      int64(len(payload)),
				ChecksumDownloadURL: "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.1.0/OpenGameHUB-Setup-1.1.0.exe.sha256",
			}, nil
		},
		LaunchFn: func(installerPath, relaunchExePath string) error {
			launchedPath = installerPath
			return nil
		},
	})

	// Up-to-date returns (nil, nil)
	if rel, err := adapter.CheckLatest(context.Background(), "1.1.0"); err != nil || rel != nil {
		t.Fatalf("expected (nil, nil) when up to date, got rel=%+v err=%v", rel, err)
	}

	// Older current version returns newer release
	rel, err := adapter.CheckLatest(context.Background(), "1.0.0")
	if err != nil || rel == nil || rel.TagName != "1.1.0" {
		t.Fatalf("expected 1.1.0 release, got rel=%+v err=%v", rel, err)
	}

	// DownloadAndInstall reports progress and invokes LaunchFn
	var lastDownloaded, lastTotal int64
	err = adapter.DownloadAndInstall(context.Background(), rel, func(downloaded, total int64) {
		lastDownloaded = downloaded
		lastTotal = total
	})
	if err != nil {
		t.Fatalf("DownloadAndInstall failed: %v", err)
	}
	if lastDownloaded != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("unexpected progress: downloaded=%d total=%d", lastDownloaded, lastTotal)
	}
	if launchedPath == "" {
		t.Fatalf("expected launchFn to be invoked")
	}

	// Missing checksum translates to application.ErrNoChecksum
	noChecksumRel := *rel
	noChecksumRel.ChecksumDownloadURL = ""
	if err := adapter.DownloadAndInstall(context.Background(), &noChecksumRel, nil); !errors.Is(err, application.ErrNoChecksum) {
		t.Fatalf("expected application.ErrNoChecksum, got %v", err)
	}
}
