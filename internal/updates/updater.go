package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const ReleasesAPIURL = "https://api.github.com/repos/Davidjc13/OpenGameHUB/releases?per_page=30"

var ErrNoChecksum = errors.New("release does not provide a .sha256 checksum asset")

type ReleaseInfo struct {
	TagName             string
	HTMLURL             string
	DownloadURL         string
	AssetName           string
	AssetSizeBytes      int64
	ChecksumDownloadURL string
}

// parsedVersion mirrors the C# ReleaseVersionComparer's parse result so that the
// legacy C# app and the Go app always agree on which release is the latest.
type parsedVersion struct {
	channel   int   // 1=alpha, 2=beta, 3=stable (C# ChannelRank)
	parts     []int // 2 to 4 numeric components (System.Version)
	suffix    string
	hasSuffix bool
}

// CompareVersions compares release tags such as alpha-0.0.7, beta-0.1.0,
// beta-0.2.0-rc1 and 1.0.0, returning -1, 0 or +1.
//
// It follows the C# ReleaseVersionComparer exactly:
//   - the channel decides first (stable > beta > alpha);
//   - then the numeric version, where a missing component sorts below 0
//     (1.2 < 1.2.0), like System.Version;
//   - then the suffix after the first '-': no suffix beats any suffix
//     (beta-0.2.0 > beta-0.2.0-rc1), two numbers compare numerically and
//     anything else compares as case-insensitive text (so rc10 < rc9);
//   - if either tag cannot be parsed, both compare as case-insensitive text.
func CompareVersions(a, b string) int {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	if !okA || !okB {
		return compareText(a, b)
	}
	if pa.channel != pb.channel {
		return cmpInt(pa.channel, pb.channel)
	}
	if c := compareParts(pa.parts, pb.parts); c != 0 {
		return c
	}
	return compareSuffix(pa, pb)
}

func parseVersion(tag string) (parsedVersion, bool) {
	s := strings.TrimSpace(tag)
	if s == "" {
		return parsedVersion{}, false
	}
	lower := strings.ToLower(s)
	channel := 3
	switch {
	case strings.HasPrefix(lower, "alpha-"):
		channel = 1
		s = s[len("alpha-"):]
	case strings.HasPrefix(lower, "beta-"):
		channel = 2
		s = s[len("beta-"):]
	}

	versionPart, suffix, hasSuffix := strings.Cut(s, "-")
	// Go-only convenience: accept a leading "v" (v1.2.3). C# tags never use it.
	if channel == 3 {
		versionPart = strings.TrimPrefix(strings.TrimPrefix(versionPart, "v"), "V")
	}
	fields := strings.Split(versionPart, ".")
	if len(fields) < 2 || len(fields) > 4 {
		return parsedVersion{}, false
	}
	parts := make([]int, len(fields))
	for i, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 || strings.TrimSpace(f) != f {
			return parsedVersion{}, false
		}
		parts[i] = n
	}
	suffix = strings.TrimSpace(suffix)
	return parsedVersion{channel: channel, parts: parts, suffix: suffix, hasSuffix: hasSuffix && suffix != ""}, true
}

func compareParts(a, b []int) int {
	for i := 0; i < 4; i++ {
		av, bv := -1, -1
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			return cmpInt(av, bv)
		}
	}
	return 0
}

func compareSuffix(a, b parsedVersion) int {
	switch {
	case !a.hasSuffix && !b.hasSuffix:
		return 0
	case !a.hasSuffix:
		return 1
	case !b.hasSuffix:
		return -1
	}
	an, errA := strconv.Atoi(a.suffix)
	bn, errB := strconv.Atoi(b.suffix)
	if errA == nil && errB == nil {
		return cmpInt(an, bn)
	}
	return compareText(a.suffix, b.suffix)
}

// compareText mirrors string.Compare(x, y, StringComparison.OrdinalIgnoreCase).
func compareText(a, b string) int {
	return cmpInt(strings.Compare(strings.ToUpper(a), strings.ToUpper(b)), 0)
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
			}
		}
		if installerURL == "" {
			continue
		}
		// Only accept the checksum published for this exact installer
		// (e.g. OpenGameHUB-Setup-1.0.0.exe.sha256), never an unrelated .sha256 asset.
		for _, a := range rel.Assets {
			if strings.EqualFold(a.Name, installerName+".sha256") {
				checksumURL = a.BrowserDownloadURL
			}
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

// ParseSHA256Text extracts a 64-character lowercase hex digest from a standard .sha256 file.
func ParseSHA256Text(raw string) (string, error) {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		cand := strings.ToLower(strings.TrimPrefix(fields[0], "\uFEFF"))
		if len(cand) == 64 {
			if _, err := hex.DecodeString(cand); err == nil {
				return cand, nil
			}
		}
	}
	return "", fmt.Errorf("no valid sha256 digest found")
}

func isAllowedUpdateHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	allowed := []string{
		"github.com",
		"objects.githubusercontent.com",
		"release-assets.githubusercontent.com",
		"github-releases.githubusercontent.com",
	}
	for _, suffix := range allowed {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

// MaxInstallerBytes is the hard cap on a downloaded installer, whatever the release metadata says.
const MaxInstallerBytes int64 = 512 << 20

// maxUpdateRedirects bounds the redirect chain followed for update downloads.
const maxUpdateRedirects = 10

// withUpdateRedirectPolicy returns a shallow copy of client whose redirects are only
// followed to HTTPS hosts on the update allowlist.
func withUpdateRedirectPolicy(client *http.Client) *http.Client {
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxUpdateRedirects {
			return fmt.Errorf("too many update download redirects")
		}
		if !isAllowedUpdateHost(req.URL.String()) {
			return fmt.Errorf("refusing update redirect to untrusted host %q", req.URL.Hostname())
		}
		return nil
	}
	return &c
}

// installerSizeLimit returns the maximum number of bytes accepted for rel's installer.
func installerSizeLimit(rel ReleaseInfo) int64 {
	if rel.AssetSizeBytes > 0 && rel.AssetSizeBytes < MaxInstallerBytes {
		return rel.AssetSizeBytes
	}
	return MaxInstallerBytes
}

// DownloadAndVerifyInstaller downloads the .sha256 digest and installer binary into destDir,
// verifies SHA-256 integrity, and returns the verified installer path.
func DownloadAndVerifyInstaller(ctx context.Context, client *http.Client, rel ReleaseInfo, destDir string) (string, error) {
	return downloadAndVerifyWithProgress(ctx, client, rel, destDir, nil)
}

// LaunchSilentUpdateAndRelaunch spawns a detached Windows helper script that runs the Inno Setup
// installer silently after OpenGameHUB exits and then relaunches the app.
func LaunchSilentUpdateAndRelaunch(installerPath, relaunchExePath string) error {
	dir := filepath.Dir(installerPath)
	scriptPath := filepath.Join(dir, "apply-update.cmd")
	script := fmt.Sprintf("@echo off\r\nping 127.0.0.1 -n 3 > nul\r\n\"%s\" /SILENT /NORESTART /CLOSEAPPLICATIONS\r\nif exist \"%s\" start \"\" \"%s\"\r\ndel \"%%~f0\"\r\n",
		installerPath, relaunchExePath, relaunchExePath)
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("cmd.exe", "/C", "start", "", "/B", scriptPath)
	return cmd.Start()
}
