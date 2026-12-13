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

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/updates"
)

func TestSignaturePolicyCheck(t *testing.T) {
	invalid := errors.New("TRUST_E_BAD_DIGEST")
	cases := []struct {
		name    string
		policy  updates.SignaturePolicy
		signer  string
		verify  error
		wantErr bool
	}{
		{"unsigned allowed by default", updates.SignaturePolicy{}, "", updates.ErrInstallerUnsigned, false},
		{"unsigned rejected when required", updates.SignaturePolicy{RequireSigned: true}, "", updates.ErrInstallerUnsigned, true},
		{"invalid signature always rejected", updates.SignaturePolicy{}, "", invalid, true},
		{"valid signature, any publisher", updates.SignaturePolicy{RequireSigned: true}, "Someone", nil, false},
		{"valid signature, expected publisher", updates.SignaturePolicy{ExpectedPublisher: "OpenGameHUB"}, "opengamehub", nil, false},
		{"valid signature, wrong publisher", updates.SignaturePolicy{ExpectedPublisher: "OpenGameHUB"}, "Mallory", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.policy.Check(tc.signer, tc.verify)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Check(%q, %v) = %v, wantErr %v", tc.signer, tc.verify, err, tc.wantErr)
			}
		})
	}
}

func TestDefaultSignaturePolicyAcceptsUnsignedUntilReleasesAreSigned(t *testing.T) {
	p := updates.DefaultSignaturePolicy()
	if p.RequireSigned {
		t.Fatal("default build must not require signed installers while releases are unsigned")
	}
}

func TestDownloadAndInstallRejectsBadSignature(t *testing.T) {
	payload := []byte("tampered-installer")
	sum := sha256.Sum256(payload)
	const base = "https://github.com/Davidjc13/OpenGameHUB/releases/download/3.0.0/OpenGameHUB-Setup-3.0.0.exe"
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case base + ".sha256":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(hex.EncodeToString(sum[:])))}, nil
		case base:
			return &http.Response{StatusCode: 200, ContentLength: int64(len(payload)), Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
		}
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}

	rel := &application.ReleaseInfo{
		TagName:             "3.0.0",
		DownloadURL:         base,
		AssetName:           "OpenGameHUB-Setup-3.0.0.exe",
		AssetSizeBytes:      int64(len(payload)),
		ChecksumDownloadURL: base + ".sha256",
	}

	run := func(policy updates.SignaturePolicy, signer string, verifyErr error) (launched bool, installerPath string, err error) {
		adapter := updates.NewUpdaterAdapterWithOptions(updates.UpdaterOptions{
			Client:  client,
			DestDir: t.TempDir(),
			VerifySignatureFn: func(path string) (string, error) {
				installerPath = path
				return signer, verifyErr
			},
			SignaturePolicy: &policy,
			LaunchFn: func(string, string) error {
				launched = true
				return nil
			},
		})
		err = adapter.DownloadAndInstall(context.Background(), rel, nil)
		return launched, installerPath, err
	}

	launched, path, err := run(updates.SignaturePolicy{}, "", errors.New("TRUST_E_BAD_DIGEST"))
	if err == nil || launched {
		t.Fatalf("invalid signature must block the update: err=%v launched=%v", err, launched)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("rejected installer must be deleted, stat err=%v", statErr)
	}

	if launched, _, err := run(updates.SignaturePolicy{RequireSigned: true}, "", updates.ErrInstallerUnsigned); err == nil || launched {
		t.Fatalf("unsigned installer must be rejected when signing is required: err=%v launched=%v", err, launched)
	}

	if launched, _, err := run(updates.SignaturePolicy{ExpectedPublisher: "OpenGameHUB"}, "OpenGameHUB", nil); err != nil || !launched {
		t.Fatalf("correctly signed installer must be launched: err=%v launched=%v", err, launched)
	}
}
