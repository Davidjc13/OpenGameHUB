package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const ReleasesAPIURL = "https://api.github.com/repos/Davidjc13/OpenGameHUB/releases?per_page=30"

type ReleaseInfo struct {
	TagName             string
	HTMLURL             string
	DownloadURL         string
	AssetName           string
	AssetSizeBytes      int64
	ChecksumDownloadURL string
}

type parsedVersion struct {
	major   int
	minor   int
	patch   int
	channel int // 0=alpha, 1=beta, 2=rc, 3=stable
}

// CompareVersions compares release tags (e.g. alpha-0.0.7, beta-0.1.0, 1.0.0).
// Returns -1 if a < b, 0 if equal, +1 if a > b.
func CompareVersions(a, b string) int {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	if !okA && !okB {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	}
	if !okA {
		return -1
	}
	if !okB {
		return 1
	}
	if pa.major != pb.major {
		return cmpInt(pa.major, pb.major)
	}
	if pa.minor != pb.minor {
		return cmpInt(pa.minor, pb.minor)
	}
	if pa.patch != pb.patch {
		return cmpInt(pa.patch, pb.patch)
	}
	return cmpInt(pa.channel, pb.channel)
}

func parseVersion(tag string) (parsedVersion, bool) {
	s := strings.ToLower(strings.TrimSpace(tag))
	s = strings.TrimPrefix(s, "v")
	channel := 3
	switch {
	case strings.HasPrefix(s, "alpha-"):
		channel = 0
		s = strings.TrimPrefix(s, "alpha-")
	case strings.HasPrefix(s, "beta-"):
		channel = 1
		s = strings.TrimPrefix(s, "beta-")
	case strings.HasPrefix(s, "rc-"):
		channel = 2
		s = strings.TrimPrefix(s, "rc-")
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return parsedVersion{}, false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat := 0
	var err3 error
	if len(parts) == 3 {
		pat, err3 = strconv.Atoi(parts[2])
	}
	if err1 != nil || err2 != nil || err3 != nil {
		return parsedVersion{}, false
	}
	return parsedVersion{major: maj, minor: min, patch: pat, channel: channel}, true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// VerifyFileSHA256 verifies a file's SHA-256 hex digest (constant-length lowercase compare).
func VerifyFileSHA256(filePath, expectedHex string) error {
	want := strings.ToLower(strings.TrimSpace(expectedHex))
	if len(want) != 64 {
		return fmt.Errorf("invalid expected sha256 length")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return fmt.Errorf("sha256 mismatch: got %s, want %s", got, want)
	}
	return nil
}

func GetLatestRelease(ctx context.Context, client *http.Client) (*ReleaseInfo, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ReleasesAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases HTTP %d", resp.StatusCode)
	}

	var releases []struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Draft   bool   `json:"draft"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}

	var best *ReleaseInfo
	for _, rel := range releases {
		if rel.Draft || strings.TrimSpace(rel.TagName) == "" {
			continue
		}
		var installerURL, installerName, checksumURL string
		var installerSize int64
		for _, a := range rel.Assets {
			if strings.HasPrefix(a.Name, "OpenGameHUB-Setup-") && strings.HasSuffix(strings.ToLower(a.Name), ".exe") {
				installerURL = a.BrowserDownloadURL
				installerName = a.Name
				installerSize = a.Size
			} else if strings.HasSuffix(strings.ToLower(a.Name), ".sha256") {
				checksumURL = a.BrowserDownloadURL
			}
		}
		if installerURL == "" {
			continue
		}
		cand := &ReleaseInfo{
			TagName:             rel.TagName,
			HTMLURL:             rel.HTMLURL,
			DownloadURL:         installerURL,
			AssetName:           installerName,
			AssetSizeBytes:      installerSize,
			ChecksumDownloadURL: checksumURL,
		}
		if best == nil || CompareVersions(cand.TagName, best.TagName) > 0 {
			best = cand
		}
	}
	return best, nil
}
