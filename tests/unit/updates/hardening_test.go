package updates_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/updates"
)

const (
	hardeningInstallerURL = "https://github.com/Davidjc13/OpenGameHUB/releases/download/2.0.0/OpenGameHUB-Setup-2.0.0.exe"
	hardeningChecksumURL  = hardeningInstallerURL + ".sha256"
)

func hardeningRelease(size int64) updates.ReleaseInfo {
	return updates.ReleaseInfo{
		TagName:             "2.0.0",
		AssetName:           "OpenGameHUB-Setup-2.0.0.exe",
		AssetSizeBytes:      size,
		DownloadURL:         hardeningInstallerURL,
		ChecksumDownloadURL: hardeningChecksumURL,
	}
}

func checksumResponse(payload []byte) *http.Response {
	sum := sha256.Sum256(payload)
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(hex.EncodeToString(sum[:]) + "  OpenGameHUB-Setup-2.0.0.exe\n")),
	}
}

func TestDownloadRejectsInstallerLargerThanReleaseAsset(t *testing.T) {
	payload := []byte("0123456789abcdef")
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case hardeningChecksumURL:
			return checksumResponse(payload), nil
		case hardeningInstallerURL:
			// ContentLength unknown (-1) so only the streaming cap can catch it.
			return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	_, err := updates.DownloadAndVerifyInstaller(context.Background(), client, hardeningRelease(4), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected size limit error, got %v", err)
	}
}

func TestDownloadRejectsDeclaredContentLengthOverLimit(t *testing.T) {
	payload := []byte("0123456789abcdef")
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case hardeningChecksumURL:
			return checksumResponse(payload), nil
		case hardeningInstallerURL:
			return &http.Response{StatusCode: 200, ContentLength: int64(len(payload)), Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	_, err := updates.DownloadAndVerifyInstaller(context.Background(), client, hardeningRelease(8), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected size limit error, got %v", err)
	}
}

func TestDownloadRefusesRedirectToUntrustedHost(t *testing.T) {
	payload := []byte("installer")
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case hardeningChecksumURL:
			return checksumResponse(payload), nil
		case hardeningInstallerURL:
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": []string{"https://evil.example.com/setup.exe"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		case "https://evil.example.com/setup.exe":
			t.Fatal("redirect to untrusted host must not be followed")
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	_, err := updates.DownloadAndVerifyInstaller(context.Background(), client, hardeningRelease(0), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "untrusted host") {
		t.Fatalf("expected untrusted redirect error, got %v", err)
	}
}

func TestDownloadFollowsRedirectToGitHubAssetHost(t *testing.T) {
	payload := []byte("installer")
	const assetURL = "https://release-assets.githubusercontent.com/github-production-release-asset/setup.exe"
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case hardeningChecksumURL:
			return checksumResponse(payload), nil
		case hardeningInstallerURL:
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": []string{assetURL}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		case assetURL:
			return &http.Response{StatusCode: 200, ContentLength: int64(len(payload)), Body: io.NopCloser(strings.NewReader(string(payload))), Request: req}, nil
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	if _, err := updates.DownloadAndVerifyInstaller(context.Background(), client, hardeningRelease(int64(len(payload))), t.TempDir()); err != nil {
		t.Fatalf("expected redirect to GitHub asset host to succeed, got %v", err)
	}
}

func TestGetLatestReleasePairsChecksumWithInstaller(t *testing.T) {
	const body = `[{
		"tag_name": "2.0.0",
		"html_url": "https://github.com/Davidjc13/OpenGameHUB/releases/tag/2.0.0",
		"assets": [
			{"name": "OpenGameHUB-Setup-2.0.0.exe", "browser_download_url": "` + hardeningInstallerURL + `", "size": 10},
			{"name": "OpenGameHUB-Setup-2.0.0.exe.sha256", "browser_download_url": "` + hardeningChecksumURL + `", "size": 90},
			{"name": "other-tool.exe.sha256", "browser_download_url": "https://github.com/x/other-tool.exe.sha256", "size": 90}
		]
	}, {
		"tag_name": "1.9.0",
		"assets": [
			{"name": "OpenGameHUB-Setup-1.9.0.exe", "browser_download_url": "https://github.com/x/OpenGameHUB-Setup-1.9.0.exe", "size": 10},
			{"name": "unrelated.sha256", "browser_download_url": "https://github.com/x/unrelated.sha256", "size": 90}
		]
	}]`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	rel, err := updates.GetLatestRelease(context.Background(), client)
	if err != nil || rel == nil {
		t.Fatalf("GetLatestRelease: rel=%v err=%v", rel, err)
	}
	if rel.TagName != "2.0.0" || rel.ChecksumDownloadURL != hardeningChecksumURL {
		t.Fatalf("expected 2.0.0 with its own checksum, got %+v", rel)
	}
	if u, _ := url.Parse(rel.ChecksumDownloadURL); u == nil || !strings.HasSuffix(u.Path, "OpenGameHUB-Setup-2.0.0.exe.sha256") {
		t.Fatalf("checksum URL not paired with installer: %s", rel.ChecksumDownloadURL)
	}
}
