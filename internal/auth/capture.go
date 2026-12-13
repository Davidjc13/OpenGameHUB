package auth

import (
	"strings"
	"sync"
)

// MaxResponseBytes caps inspected OAuth HTTP response bodies at 1 MiB.
const MaxResponseBytes = 1024 * 1024

// ProviderAllowlist returns the HTTPS host allowlist for the given auth provider.
func ProviderAllowlist(provider string) ([]string, bool) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "xbox":
		return XboxAllowedHosts, true
	case "epic":
		return EpicAllowedHosts, true
	case "steam":
		return SteamAllowedHosts, true
	case "battlenet":
		return BattleNetAllowedHosts, true
	default:
		return nil, false
	}
}

// IsAllowedHTTPSURL validates that rawURL is an absolute HTTPS URL whose host
// matches allowedHosts using DNS-label suffix comparison.
func IsAllowedHTTPSURL(rawURL string, allowedHosts []string) bool {
	u, ok := ParseAuthURL(rawURL)
	if !ok {
		return false
	}
	return IsHostAllowed(u.Hostname(), allowedHosts)
}

// CaptureSession implements the provider-specific OAuth/API-key extraction logic
// defined in docs/auth-browser-security.md without JS injection or host objects.
type CaptureSession struct {
	provider      string
	expectedState string
	allowedHosts  []string

	mu          sync.Mutex
	steamID     string
	steamAPIKey string
	result      *HostResult
}

// NewCaptureSession creates a CaptureSession bound to a provider, expected CSRF state,
// and HTTPS host allowlist.
func NewCaptureSession(provider, expectedState string, allowedHosts []string) *CaptureSession {
	return &CaptureSession{
		provider:      strings.ToLower(strings.TrimSpace(provider)),
		expectedState: expectedState,
		allowedHosts:  allowedHosts,
	}
}

// OnNavigationStarting enforces the HTTPS + DNS-label host allowlist and captures
// redirect-based authorization codes (Xbox).
func (s *CaptureSession) OnNavigationStarting(rawURL string) (cancel bool, done bool) {
	if !IsAllowedHTTPSURL(rawURL, s.allowedHosts) {
		return true, false
	}

	if s.provider == "xbox" {
		if code, ok := ExtractXboxAuthCode(rawURL, s.expectedState); ok {
			s.setResult(&HostResult{
				Ok:   true,
				Code: code,
			})
			return true, true
		}
	}
	return false, false
}

// ShouldInspectResponse returns true only when the response URL passes the provider
// allowlist and matches a path whose body may contain the expected auth artifact.
func (s *CaptureSession) ShouldInspectResponse(rawURL string) bool {
	if s.Result() != nil {
		return false
	}
	u, ok := ParseAuthURL(rawURL)
	if !ok || !IsHostAllowed(u.Hostname(), s.allowedHosts) {
		return false
	}
	switch s.provider {
	case "epic":
		return PathMatches(u, "/id/api/redirect")
	case "steam":
		return true
	default:
		return false
	}
}

// OnResponseBody parses capped (<= 1 MiB) HTTP response bodies for Epic and Steam.
func (s *CaptureSession) OnResponseBody(rawURL string, body []byte) (done bool) {
	if !IsAllowedHTTPSURL(rawURL, s.allowedHosts) {
		return false
	}
	if len(body) > MaxResponseBytes {
		body = body[:MaxResponseBytes]
	}

	switch s.provider {
	case "epic":
		if code, ok := ExtractEpicAuthCode(rawURL, body); ok {
			s.setResult(&HostResult{
				Ok:   true,
				Code: code,
			})
			return true
		}
	case "steam":
		id, key := ExtractSteamCredentials(rawURL, body)
		if id == "" && key == "" {
			return false
		}
		s.mu.Lock()
		if id != "" {
			s.steamID = id
		}
		if key != "" {
			s.steamAPIKey = key
		}
		if s.result == nil && s.steamID != "" && s.steamAPIKey != "" {
			s.result = &HostResult{
				Ok:          true,
				SteamID:     s.steamID,
				SteamApiKey: s.steamAPIKey,
			}
			s.mu.Unlock()
			return true
		}
		s.mu.Unlock()
	}
	return false
}

func (s *CaptureSession) setResult(res *HostResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		s.result = res
	}
}

// Result returns a copy of the captured HostResult, or nil if capture has not completed.
func (s *CaptureSession) Result() *HostResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return nil
	}
	cp := *s.result
	return &cp
}
