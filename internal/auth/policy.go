package auth

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

var (
	XboxAllowedHosts      = []string{"login.live.com", "login.microsoftonline.com", "account.live.com", "signup.live.com"}
	EpicAllowedHosts      = []string{"legendary.gl", "epicgames.com", "unrealengine.com"}
	SteamAllowedHosts     = []string{"steamcommunity.com", "steampowered.com"}
	BattleNetAllowedHosts = []string{"battle.net", "blizzard.com"}

	steamIDVarRe  = regexp.MustCompile(`g_steamID\s*=\s*"(\d{17})"`)
	steamApiKeyRe = regexp.MustCompile(`(?i)Key:\s*([0-9a-f]{32})`)
)

// ParseAuthURL requires an absolute HTTPS URL (rejecting http, javascript, data, file, etc.).
func ParseAuthURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !u.IsAbs() || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" {
		return nil, false
	}
	return u, true
}

// IsHostAllowed compares DNS labels right-to-left (case-insensitive).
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
		ok := true
		for i := 1; i <= len(aLabels); i++ {
			if hostLabels[len(hostLabels)-i] != aLabels[len(aLabels)-i] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// PathMatches compares URL path segments whole-segment, case-insensitively.
func PathMatches(u *url.URL, expectedPath string) bool {
	if u == nil {
		return false
	}
	actualSegs := splitPathSegments(u.Path)
	wantSegs := splitPathSegments(expectedPath)
	if len(actualSegs) != len(wantSegs) {
		return false
	}
	for i := range wantSegs {
		if !strings.EqualFold(actualSegs[i], wantSegs[i]) {
			return false
		}
	}
	return true
}

func splitPathSegments(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ExtractXboxAuthCode verifies host, path (/oauth20_desktop.srf), and CSRF state before returning code.
func ExtractXboxAuthCode(redirectURL, expectedState string) (string, bool) {
	u, ok := ParseAuthURL(redirectURL)
	if !ok || !strings.EqualFold(u.Hostname(), "login.live.com") || !PathMatches(u, "/oauth20_desktop.srf") {
		return "", false
	}
	q := u.Query()
	if expectedState != "" && q.Get("state") != expectedState {
		return "", false
	}
	code := strings.TrimSpace(q.Get("code"))
	return code, code != ""
}

// ExtractEpicAuthCode extracts only authorizationCode from Epic's /id/api/redirect JSON response.
func ExtractEpicAuthCode(responseURL string, body []byte) (string, bool) {
	u, ok := ParseAuthURL(responseURL)
	if !ok || !IsHostAllowed(u.Hostname(), EpicAllowedHosts) || !PathMatches(u, "/id/api/redirect") {
		return "", false
	}
	var payload struct {
		AuthorizationCode string `json:"authorizationCode"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return "", false
	}
	code := strings.TrimSpace(payload.AuthorizationCode)
	return code, code != ""
}

// ExtractSteamCredentials extracts SteamID64 and 32-hex API key from HTML response bodies (no JS injection).
func ExtractSteamCredentials(responseURL string, htmlBody []byte) (steamID, apiKey string) {
	u, ok := ParseAuthURL(responseURL)
	if !ok || !IsHostAllowed(u.Hostname(), SteamAllowedHosts) {
		return "", ""
	}
	text := string(htmlBody)
	if m := steamIDVarRe.FindStringSubmatch(text); len(m) == 2 {
		steamID = m[1]
	}
	if PathMatches(u, "/dev/apikey") {
		if m := steamApiKeyRe.FindStringSubmatch(text); len(m) == 2 {
			apiKey = m[1]
		}
	}
	return steamID, apiKey
}
