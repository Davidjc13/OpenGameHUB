package xbox

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestCompleteLoginPersistsDPAPITokens(t *testing.T) {
	dir := t.TempDir()
	tokens := storage.NewXboxTokenStore(dir)

	var seenLive, seenXBL, seenXSTS bool
	client := &CloudClient{
		Tokens: tokens,
		HTTP: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case "https://login.live.com/oauth20_token.srf":
					seenLive = true
					body, _ := io.ReadAll(req.Body)
					s := string(body)
					if !strings.Contains(s, "code=auth-code-123") || !strings.Contains(s, "code_verifier=pkce-verifier-456") {
						t.Errorf("unexpected oauth body: %s", s)
					}
					return jsonResp(200, `{"access_token":"live-acc","refresh_token":"live-ref","expires_in":3600,"token_type":"bearer","user_id":"uid-1"}`), nil
				case "https://user.auth.xboxlive.com/user/authenticate":
					seenXBL = true
					return jsonResp(200, `{"Token":"xbl-user-token"}`), nil
				case "https://xsts.auth.xboxlive.com/xsts/authorize":
					seenXSTS = true
					return jsonResp(200, `{"Token":"xsts-token","DisplayClaims":{"xui":[{"uhs":"12345","xid":"xid-99","gtg":"MasterChief"}]}}`), nil
				default:
					t.Fatalf("unexpected URL: %s", req.URL.String())
					return nil, nil
				}
			}),
		},
	}

	gtg, err := client.CompleteLogin(context.Background(), "auth-code-123", "pkce-verifier-456")
	if err != nil {
		t.Fatalf("CompleteLogin failed: %v", err)
	}
	if !seenLive || !seenXBL || !seenXSTS {
		t.Fatalf("missing oauth steps: live=%v xbl=%v xsts=%v", seenLive, seenXBL, seenXSTS)
	}
	if gtg != "MasterChief" {
		t.Fatalf("expected Gamertag MasterChief, got %q", gtg)
	}

	savedLive, err := tokens.LoadLiveToken()
	if err != nil || savedLive == nil || savedLive.RefreshToken != "live-ref" {
		t.Fatalf("expected persisted live token, got %+v err=%v", savedLive, err)
	}
	savedXSTS, err := tokens.LoadXstsToken()
	if err != nil || savedXSTS == nil || savedXSTS.Token != "xsts-token" {
		t.Fatalf("expected persisted xsts token, got %+v err=%v", savedXSTS, err)
	}
}
