package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

const usageMessage = "Usage: ogh-auth --provider <xbox|epic|steam|battlenet> --url <https://...> [--state <csrf>]"

// hostOutput matches HostResult JSON keys while omitting empty optional strings.
type hostOutput struct {
	Ok          bool   `json:"ok"`
	Cancelled   bool   `json:"cancelled"`
	Error       string `json:"error,omitempty"`
	Code        string `json:"code,omitempty"`
	SteamID     string `json:"steamId,omitempty"`
	SteamApiKey string `json:"steamApiKey,omitempty"`
}

func writeHostResult(w io.Writer, res HostResult) {
	if w == nil {
		w = os.Stdout
	}
	out := hostOutput{
		Ok:          res.Ok,
		Cancelled:   res.Cancelled,
		Error:       res.Error,
		Code:        res.Code,
		SteamID:     res.SteamID,
		SteamApiKey: res.SteamApiKey,
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out)
}

func randomHexID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func removeDirWithRetry(path string) {
	for attempt := 0; attempt < 8; attempt++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return
		}
		if err := os.RemoveAll(path); err == nil {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// RunAuthHostCLI parses ogh-auth CLI flags, validates the HTTPS allowlist, runs
// the isolated WebView2 auth window, writes JSON to stdout, and returns an exit code.
func RunAuthHostCLI(args []string) int {
	return RunAuthHostCLIWithOutput(args, os.Stdout)
}

// RunAuthHostCLIWithOutput executes the ogh-auth CLI flow writing JSON output to out.
func RunAuthHostCLIWithOutput(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("ogh-auth", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	provider := fs.String("provider", "", "Auth provider (xbox|epic|steam|battlenet)")
	startURL := fs.String("url", "", "Start HTTPS URL")
	expectedState := fs.String("state", "", "Expected OAuth CSRF state")
	windowTitle := fs.String("title", "", "Window title")

	if err := fs.Parse(args); err != nil {
		writeHostResult(out, HostResult{Ok: false, Error: usageMessage})
		return 2
	}

	prov := strings.ToLower(strings.TrimSpace(*provider))
	urlStr := strings.TrimSpace(*startURL)
	allowedHosts, ok := ProviderAllowlist(prov)
	if !ok || urlStr == "" {
		writeHostResult(out, HostResult{Ok: false, Error: usageMessage})
		return 2
	}

	if !IsAllowedHTTPSURL(urlStr, allowedHosts) {
		writeHostResult(out, HostResult{Ok: false, Error: "Start URL violates provider HTTPS allowlist"})
		return 2
	}

	title := strings.TrimSpace(*windowTitle)
	if title == "" {
		title = fmt.Sprintf("Sign in — %s", prov)
	}

	sessionID, err := randomHexID()
	if err != nil {
		writeHostResult(out, HostResult{Ok: false, Error: "Failed to allocate isolated profile id: " + err.Error()})
		return 1
	}
	profileDir := filepath.Join(storage.AppDataDir(), "AuthProfile", sessionID)
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		writeHostResult(out, HostResult{Ok: false, Error: "Failed to create isolated profile directory: " + err.Error()})
		return 1
	}
	defer removeDirWithRetry(profileDir)

	session := NewCaptureSession(prov, *expectedState, allowedHosts)
	if err := runAuthWindow(title, urlStr, profileDir, session); err != nil {
		writeHostResult(out, HostResult{Ok: false, Error: err.Error()})
		return 1
	}

	res := session.Result()
	if res == nil {
		res = &HostResult{
			Ok:        false,
			Cancelled: true,
			Error:     "Sign-in cancelled",
		}
	}
	writeHostResult(out, *res)
	if res.Ok {
		return 0
	}
	return 1
}
