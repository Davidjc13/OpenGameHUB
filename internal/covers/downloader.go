package covers

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const MaxCoverDownloadBytes = 10 << 20 // 10 MiB cap

var AllowedCoverHosts = []string{
	"steamstatic.com",
	"igdb.com",
	"steamgriddb.com",
	"wikimedia.org",
	"epicgames.com",
	"unrealengine.com",
	"ubistatic3-a.akamaihd.net",
	"media-rockstargames-com.akamaized.net",
	"bnetproduct-a.akamaihd.net",
	"store-images.s-microsoft.com",
}

// IsHostAllowed compares DNS labels right-to-left (case-insensitive),
// rejecting prefix/suffix spoofs like evilsteamstatic.com.
func IsHostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return false
	}
	hostLabels := strings.Split(host, ".")
	for _, entry := range allowed {
		a := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(entry), "."))
		if a == "" {
			continue
		}
		aLabels := strings.Split(a, ".")
		if len(hostLabels) < len(aLabels) {
			continue
		}
		match := true
		for i := 1; i <= len(aLabels); i++ {
			if hostLabels[len(hostLabels)-i] != aLabels[len(aLabels)-i] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func IsCoverURLAllowed(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	return IsHostAllowed(u.Hostname(), AllowedCoverHosts)
}

func IsValidImageBytes(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	// JPEG: FF D8 FF
	if b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return true
	}
	// PNG: 89 50 4E 47 0D 0A 1A 0A
	if bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return true
	}
	// GIF: GIF87a / GIF89a
	if bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")) {
		return true
	}
	// WebP: RIFF....WEBP
	if bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")) {
		return true
	}
	return false
}

func IsValidImageFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [16]byte
	n, err := io.ReadFull(f, hdr[:12])
	if err != nil && err != io.ErrUnexpectedEOF {
		return false
	}
	return IsValidImageBytes(hdr[:n])
}

type SafeDownloader struct {
	Client *http.Client
}

func NewSafeDownloader(client *http.Client) *SafeDownloader {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &SafeDownloader{Client: client}
}

func (d *SafeDownloader) DownloadAndNormalize(ctx context.Context, rawURL, dstPath string) error {
	if !IsCoverURLAllowed(rawURL) {
		return fmt.Errorf("cover host not allowed: %s", rawURL)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")

	resp, err := d.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cover download HTTP %d", resp.StatusCode)
	}
	if resp.Request != nil && resp.Request.URL != nil && !IsCoverURLAllowed(resp.Request.URL.String()) {
		return fmt.Errorf("cover redirect to disallowed host: %s", resp.Request.URL.Host)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxCoverDownloadBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > MaxCoverDownloadBytes {
		return fmt.Errorf("cover image exceeds %d bytes", MaxCoverDownloadBytes)
	}
	if !IsValidImageBytes(raw) {
		return fmt.Errorf("downloaded payload is not a valid image")
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	tmpRaw := dstPath + ".dl.tmp"
	if err := os.WriteFile(tmpRaw, raw, 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpRaw) }()

	return NormalizeToCacheFile(tmpRaw, dstPath)
}
