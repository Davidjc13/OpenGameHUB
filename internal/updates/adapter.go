package updates

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
)

// Compile-time port conformance check.
var _ application.UpdateService = (*UpdaterAdapter)(nil)

// UpdaterAdapter adapts GitHub release checking and verified silent installation
// to application.UpdateService.
type UpdaterAdapter struct {
	client     *http.Client
	destDir    string
	relaunchEx string
	fetchFn    func(ctx context.Context, client *http.Client) (*ReleaseInfo, error)
	launchFn   func(installerPath, relaunchExePath string) error
	verifyFn   func(path string) (signer string, err error)
	policy     SignaturePolicy
}

// UpdaterOptions configures custom dependencies for UpdaterAdapter.
type UpdaterOptions struct {
	Client      *http.Client
	DestDir     string
	RelaunchExe string
	FetchFn     func(ctx context.Context, client *http.Client) (*ReleaseInfo, error)
	LaunchFn    func(installerPath, relaunchExePath string) error
	// VerifySignatureFn checks the installer's Authenticode signature
	// (defaults to VerifyInstallerSignature).
	VerifySignatureFn func(path string) (signer string, err error)
	// SignaturePolicy overrides the build-time DefaultSignaturePolicy when non-nil.
	SignaturePolicy *SignaturePolicy
}

// NewUpdaterAdapter returns an UpdaterAdapter using the provided HTTP client (or default if nil).
func NewUpdaterAdapter(client *http.Client) *UpdaterAdapter {
	return NewUpdaterAdapterWithOptions(UpdaterOptions{
		Client:   client,
		FetchFn:  GetLatestRelease,
		LaunchFn: LaunchSilentUpdateAndRelaunch,
	})
}

// NewUpdaterAdapterWithOptions returns an UpdaterAdapter with caller-supplied dependencies.
func NewUpdaterAdapterWithOptions(opts UpdaterOptions) *UpdaterAdapter {
	fetchFn := opts.FetchFn
	if fetchFn == nil {
		fetchFn = GetLatestRelease
	}
	launchFn := opts.LaunchFn
	if launchFn == nil {
		launchFn = LaunchSilentUpdateAndRelaunch
	}
	verifyFn := opts.VerifySignatureFn
	if verifyFn == nil {
		verifyFn = VerifyInstallerSignature
	}
	policy := DefaultSignaturePolicy()
	if opts.SignaturePolicy != nil {
		policy = *opts.SignaturePolicy
	}
	return &UpdaterAdapter{
		client:     opts.Client,
		destDir:    opts.DestDir,
		relaunchEx: opts.RelaunchExe,
		fetchFn:    fetchFn,
		launchFn:   launchFn,
		verifyFn:   verifyFn,
		policy:     policy,
	}
}

// CheckLatest returns the latest release if it is newer than currentVersion, or (nil, nil) if up to date.
func (u *UpdaterAdapter) CheckLatest(ctx context.Context, currentVersion string) (*application.ReleaseInfo, error) {
	fetch := GetLatestRelease
	var client *http.Client
	if u != nil {
		client = u.client
		if u.fetchFn != nil {
			fetch = u.fetchFn
		}
	}

	rel, err := fetch(ctx, client)
	if err != nil || rel == nil {
		return nil, err
	}
	// Like the C# app, a dev build ("dev" or empty) is always offered the latest release.
	if cur := strings.TrimSpace(currentVersion); cur != "" && !strings.EqualFold(cur, "dev") && CompareVersions(rel.TagName, cur) <= 0 {
		return nil, nil
	}
	return toApplicationRelease(rel), nil
}

// DownloadAndInstall downloads the checksum and installer, verifies SHA-256 integrity,
// reports download progress, and spawns the silent update-and-relaunch script.
func (u *UpdaterAdapter) DownloadAndInstall(ctx context.Context, rel *application.ReleaseInfo, onProgress func(downloaded, total int64)) error {
	if rel == nil {
		return application.ErrInvalidInput
	}

	localRel := fromApplicationRelease(rel)
	destDir := filepath.Join(os.TempDir(), "OpenGameHUB-updates")
	var client *http.Client
	var relaunchExe string
	launchFn := LaunchSilentUpdateAndRelaunch
	verifyFn := VerifyInstallerSignature
	policy := DefaultSignaturePolicy()
	if u != nil {
		if u.verifyFn != nil {
			verifyFn = u.verifyFn
		}
		policy = u.policy
		client = u.client
		if strings.TrimSpace(u.destDir) != "" {
			destDir = u.destDir
		}
		relaunchExe = strings.TrimSpace(u.relaunchEx)
		if u.launchFn != nil {
			launchFn = u.launchFn
		}
	}

	installerPath, err := downloadAndVerifyWithProgress(ctx, client, localRel, destDir, onProgress)
	if err != nil {
		if errors.Is(err, ErrNoChecksum) {
			return fmt.Errorf("%w: %s", application.ErrNoChecksum, rel.TagName)
		}
		return err
	}

	// Authenticode check: an invalid signature is always rejected; an unsigned
	// installer only when the policy requires signed updates.
	signer, verifyErr := verifyFn(installerPath)
	if err := policy.Check(signer, verifyErr); err != nil {
		_ = os.Remove(installerPath)
		return err
	}

	if relaunchExe == "" {
		if exe, exeErr := os.Executable(); exeErr == nil {
			relaunchExe = exe
		}
	}
	return launchFn(installerPath, relaunchExe)
}

func downloadAndVerifyWithProgress(
	ctx context.Context,
	client *http.Client,
	rel ReleaseInfo,
	destDir string,
	onProgress func(downloaded, total int64),
) (string, error) {
	if strings.TrimSpace(rel.ChecksumDownloadURL) == "" {
		return "", ErrNoChecksum
	}
	if !isAllowedUpdateHost(rel.DownloadURL) || !isAllowedUpdateHost(rel.ChecksumDownloadURL) {
		return "", fmt.Errorf("refusing untrusted update download host")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	client = withUpdateRedirectPolicy(client)

	// 1. Fetch expected SHA-256 digest
	csReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rel.ChecksumDownloadURL, nil)
	if err != nil {
		return "", err
	}
	csReq.Header.Set("User-Agent", "OpenGameHUB/1.0")
	csResp, err := client.Do(csReq)
	if err != nil {
		return "", err
	}
	csBody, csErr := io.ReadAll(io.LimitReader(csResp.Body, 4096))
	_ = csResp.Body.Close()
	if csErr != nil {
		return "", csErr
	}
	if csResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum HTTP %d", csResp.StatusCode)
	}
	expectedHash, err := ParseSHA256Text(string(csBody))
	if err != nil {
		return "", err
	}

	// 2. Download installer binary to temp file while reporting progress
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	assetName := filepath.Base(rel.AssetName)
	if assetName == "" || assetName == "." || assetName == string(filepath.Separator) {
		assetName = "OpenGameHUB-Setup.exe"
	}
	finalPath := filepath.Join(destDir, assetName)
	tmpPath := finalPath + ".tmp"

	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rel.DownloadURL, nil)
	if err != nil {
		return "", err
	}
	dlReq.Header.Set("User-Agent", "OpenGameHUB/1.0")
	dlResp, err := client.Do(dlReq)
	if err != nil {
		return "", err
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("installer HTTP %d", dlResp.StatusCode)
	}
	if dlResp.Request != nil && dlResp.Request.URL != nil && !isAllowedUpdateHost(dlResp.Request.URL.String()) {
		return "", fmt.Errorf("refusing installer served from untrusted host %q", dlResp.Request.URL.Hostname())
	}

	limit := installerSizeLimit(rel)
	if dlResp.ContentLength > limit {
		return "", fmt.Errorf("installer is %d bytes, larger than the %d byte limit", dlResp.ContentLength, limit)
	}

	total := dlResp.ContentLength
	if total <= 0 {
		total = rel.AssetSizeBytes
	}

	out, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}
	var src io.Reader = io.LimitReader(dlResp.Body, limit+1)
	if onProgress != nil {
		src = &progressReader{r: src, total: total, onProgress: onProgress}
	}
	written, copyErr := io.Copy(out, src)
	closeErr := out.Close()
	if copyErr == nil && written > limit {
		copyErr = fmt.Errorf("installer exceeds the %d byte limit", limit)
	}
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return "", copyErr
		}
		return "", closeErr
	}

	// 3. Verify SHA-256 before moving into place
	if err := VerifyFileSHA256(tmpPath, expectedHash); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return finalPath, nil
}

type progressReader struct {
	r          io.Reader
	downloaded int64
	total      int64
	onProgress func(downloaded, total int64)
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		p.downloaded += int64(n)
		p.onProgress(p.downloaded, p.total)
	}
	return n, err
}

func toApplicationRelease(r *ReleaseInfo) *application.ReleaseInfo {
	if r == nil {
		return nil
	}
	return &application.ReleaseInfo{
		TagName:             r.TagName,
		HTMLURL:             r.HTMLURL,
		DownloadURL:         r.DownloadURL,
		AssetName:           r.AssetName,
		AssetSizeBytes:      r.AssetSizeBytes,
		ChecksumDownloadURL: r.ChecksumDownloadURL,
	}
}

func fromApplicationRelease(r *application.ReleaseInfo) ReleaseInfo {
	return ReleaseInfo{
		TagName:             r.TagName,
		HTMLURL:             r.HTMLURL,
		DownloadURL:         r.DownloadURL,
		AssetName:           r.AssetName,
		AssetSizeBytes:      r.AssetSizeBytes,
		ChecksumDownloadURL: r.ChecksumDownloadURL,
	}
}
