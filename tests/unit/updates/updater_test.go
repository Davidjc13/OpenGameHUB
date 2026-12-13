package updates_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/updates"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCompareVersions(t *testing.T) {
	if updates.CompareVersions("alpha-0.0.7", "alpha-0.0.8") >= 0 {
		t.Fatal("expected alpha-0.0.7 < alpha-0.0.8")
	}
	if updates.CompareVersions("alpha-0.1.0", "beta-0.1.0") >= 0 {
		t.Fatal("expected alpha-0.1.0 < beta-0.1.0")
	}
	if updates.CompareVersions("beta-1.0.0", "1.0.0") >= 0 {
		t.Fatal("expected beta-1.0.0 < 1.0.0")
	}
	if updates.CompareVersions("1.2.3", "1.2.3") != 0 {
		t.Fatal("expected equal versions")
	}
}

func TestDownloadAndVerifyInstaller(t *testing.T) {
	payload := []byte("fake-inno-setup-installer-binary")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.0.0/OpenGameHUB-Setup-1.0.0.exe.sha256":
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(hexSum + "  OpenGameHUB-Setup-1.0.0.exe\n")),
				}, nil
			case "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.0.0/OpenGameHUB-Setup-1.0.0.exe":
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(string(payload))),
				}, nil
			default:
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
		}),
	}

	rel := updates.ReleaseInfo{
		TagName:             "1.0.0",
		AssetName:           "OpenGameHUB-Setup-1.0.0.exe",
		DownloadURL:         "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.0.0/OpenGameHUB-Setup-1.0.0.exe",
		ChecksumDownloadURL: "https://github.com/Davidjc13/OpenGameHUB/releases/download/1.0.0/OpenGameHUB-Setup-1.0.0.exe.sha256",
	}

	dest := t.TempDir()
	path, err := updates.DownloadAndVerifyInstaller(context.Background(), client, rel, dest)
	if err != nil {
		t.Fatalf("DownloadAndVerifyInstaller failed: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("unexpected downloaded file content: %q err=%v", string(got), err)
	}

	// Missing checksum returns ErrNoChecksum
	relNoCS := rel
	relNoCS.ChecksumDownloadURL = ""
	if _, err := updates.DownloadAndVerifyInstaller(context.Background(), client, relNoCS, dest); !errors.Is(err, updates.ErrNoChecksum) {
		t.Fatalf("expected ErrNoChecksum, got %v", err)
	}

	// Untrusted host must be rejected
	relBadHost := rel
	relBadHost.DownloadURL = "https://evil.example.com/setup.exe"
	if _, err := updates.DownloadAndVerifyInstaller(context.Background(), client, relBadHost, dest); err == nil {
		t.Fatal("expected untrusted host error")
	}
}
