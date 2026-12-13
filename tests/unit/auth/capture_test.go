package auth_test

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
)

func TestXboxNavigationCapture(t *testing.T) {
	hosts, ok := auth.ProviderAllowlist("xbox")
	if !ok {
		t.Fatal("expected xbox allowlist")
	}
	sess := auth.NewCaptureSession("xbox", "csrf-123", hosts)

	// Allowed login navigation stays open
	if cancel, done := sess.OnNavigationStarting("https://login.live.com/oauth20_authorize.srf"); cancel || done {
		t.Fatalf("expected normal login page allowed, got cancel=%v done=%v", cancel, done)
	}

	// Disallowed hosts and non-HTTPS must be cancelled
	for _, bad := range []string{
		"http://login.live.com/oauth20_desktop.srf?code=abc&state=csrf-123",
		"https://evil-login.live.com/oauth20_desktop.srf?code=abc&state=csrf-123",
		"https://login.live.com.evil.tld/oauth20_desktop.srf?code=abc&state=csrf-123",
		"javascript:alert(1)",
	} {
		if cancel, done := sess.OnNavigationStarting(bad); !cancel || done {
			t.Fatalf("expected %q cancelled & not done, got cancel=%v done=%v", bad, cancel, done)
		}
	}

	// Mismatched CSRF state must not complete auth
	if cancel, done := sess.OnNavigationStarting("https://login.live.com/oauth20_desktop.srf?code=abc&state=wrong"); cancel || done {
		t.Fatalf("expected wrong state not captured, got cancel=%v done=%v", cancel, done)
	}

	// Matching state + code cancels navigation and completes
	cancel, done := sess.OnNavigationStarting("https://login.live.com/oauth20_desktop.srf?code=M.R3_BAY.xyz&state=csrf-123")
	if !cancel || !done {
		t.Fatalf("expected cancel=true done=true, got cancel=%v done=%v", cancel, done)
	}
	res := sess.Result()
	if res == nil || !res.Ok || res.Code != "M.R3_BAY.xyz" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestEpicResponseCapture(t *testing.T) {
	hosts, ok := auth.ProviderAllowlist("epic")
	if !ok {
		t.Fatal("expected epic allowlist")
	}
	sess := auth.NewCaptureSession("epic", "", hosts)

	if sess.ShouldInspectResponse("https://www.epicgames.com/id/login") {
		t.Fatal("should not inspect non-redirect epic URL")
	}
	if sess.ShouldInspectResponse("https://epicgames.com.evil.tld/id/api/redirect") {
		t.Fatal("should reject spoofed host")
	}
	if !sess.ShouldInspectResponse("https://www.epicgames.com/id/api/redirect") {
		t.Fatal("should inspect /id/api/redirect on epicgames.com")
	}

	done := sess.OnResponseBody("https://www.epicgames.com/id/api/redirect", []byte(`{"authorizationCode":"epic-code-999"}`))
	if !done {
		t.Fatal("expected epic capture to complete")
	}
	res := sess.Result()
	if res == nil || !res.Ok || res.Code != "epic-code-999" {
		t.Fatalf("unexpected epic result: %+v", res)
	}
}

func TestSteamResponseCapture(t *testing.T) {
	hosts, ok := auth.ProviderAllowlist("steam")
	if !ok {
		t.Fatal("expected steam allowlist")
	}
	sess := auth.NewCaptureSession("steam", "", hosts)

	// Spoofed path must not capture API key
	if sess.OnResponseBody("https://steamcommunity.com/dev/apikey-evil", []byte(`g_steamID = "76561198000000001"; Key: 0123456789abcdef0123456789abcdef`)) {
		t.Fatal("expected /dev/apikey-evil not to complete with API key")
	}

	// Capture SteamID from profile/login page first
	if sess.OnResponseBody("https://steamcommunity.com/my", []byte(`<script>g_steamID = "76561198000000001";</script>`)) {
		t.Fatal("should not complete before API key is also captured")
	}

	// Capture API key from /dev/apikey
	if !sess.OnResponseBody("https://steamcommunity.com/dev/apikey", []byte(`<p>Key: 0123456789abcdef0123456789abcdef</p>`)) {
		t.Fatal("expected steam capture to complete once both ID and key are present")
	}
	res := sess.Result()
	if res == nil || !res.Ok || res.SteamID != "76561198000000001" || res.SteamApiKey != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("unexpected steam result: %+v", res)
	}
}

func TestResponseBodyCap(t *testing.T) {
	hosts, _ := auth.ProviderAllowlist("epic")
	sess := auth.NewCaptureSession("epic", "", hosts)

	// Payload placed strictly past the 1 MiB cap must be ignored
	oversized := strings.Repeat(" ", auth.MaxResponseBytes+16) + `{"authorizationCode":"too-late"}`
	if sess.OnResponseBody("https://www.epicgames.com/id/api/redirect", []byte(oversized)) {
		t.Fatal("expected oversized response beyond 1 MiB cap not to be parsed")
	}
}

func TestCLIValidationExitCodes(t *testing.T) {
	if code := auth.RunAuthHostCLIWithOutput([]string{}, io.Discard); code != 2 {
		t.Fatalf("missing args: expected exit 2, got %d", code)
	}
	if code := auth.RunAuthHostCLIWithOutput([]string{"--provider", "unknown", "--url", "https://example.com"}, io.Discard); code != 2 {
		t.Fatalf("unknown provider: expected exit 2, got %d", code)
	}
	if code := auth.RunAuthHostCLIWithOutput([]string{"--provider", "xbox", "--url", "https://evil.example.com/login"}, io.Discard); code != 2 {
		t.Fatalf("disallowed host: expected exit 2, got %d", code)
	}
	if code := auth.RunAuthHostCLIWithOutput([]string{"--provider", "xbox", "--url", "http://login.live.com/oauth20_authorize.srf"}, io.Discard); code != 2 {
		t.Fatalf("non-https url: expected exit 2, got %d", code)
	}
}

func TestFindEmbeddedWebViewDLLOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	dll, err := auth.FindEmbeddedWebViewDLL()
	if err != nil {
		t.Skipf("WebView2 runtime not installed in this environment: %v", err)
	}
	if _, err := os.Stat(dll); err != nil {
		t.Fatalf("discovered DLL does not exist: %s: %v", dll, err)
	}
}
