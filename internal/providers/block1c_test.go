package providers_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestXboxTokenStore_DPAPIRoundTrip(t *testing.T) {
	store := storage.NewXboxTokenStore(t.TempDir())
	if store.HasTokens() {
		t.Fatalf("expected HasTokens=false initially")
	}

	live := &storage.XboxLiveTokenData{
		AccessToken:  "access-123",
		RefreshToken: "refresh-456",
		ExpiresIn:    3600,
		CreationDate: time.Now().UTC().Truncate(time.Second),
		TokenType:    "bearer",
		UserID:       "user-1",
	}
	if err := store.SaveLiveToken(live); err != nil {
		t.Fatalf("SaveLiveToken failed: %v", err)
	}

	xsts := &storage.XboxAuthorizationData{Token: "xsts-token-789"}
	if err := store.SaveXstsToken(xsts); err != nil {
		t.Fatalf("SaveXstsToken failed: %v", err)
	}
	if !store.HasTokens() {
		t.Fatalf("expected HasTokens=true after saving live+xsts")
	}

	gotLive, err := store.LoadLiveToken()
	if err != nil || gotLive.RefreshToken != "refresh-456" {
		t.Fatalf("LoadLiveToken mismatch: %+v err=%v", gotLive, err)
	}
	gotXsts, err := store.LoadXstsToken()
	if err != nil || gotXsts.Token != "xsts-token-789" {
		t.Fatalf("LoadXstsToken mismatch: %+v err=%v", gotXsts, err)
	}
}

func TestXboxCreateOAuthSession_PKCE(t *testing.T) {
	sess, err := xbox.CreateOAuthSession()
	if err != nil {
		t.Fatalf("CreateOAuthSession failed: %v", err)
	}
	if !strings.Contains(sess.AuthorizeURL, "code_challenge_method=S256") ||
		!strings.Contains(sess.AuthorizeURL, "state="+sess.State) ||
		len(sess.CodeVerifier) < 40 {
		t.Fatalf("invalid PKCE session: %+v", sess)
	}
}

func TestXboxGamePassCatalogClient_MockHTTP(t *testing.T) {
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var body string
			status := http.StatusOK
			switch {
			case strings.HasPrefix(r.URL.Path, "/sigls/v2"):
				body = `[{"siglId":"fdd9e2a7"},{"id":"9NBLGGH537BL"},{"id":"9CONSOLEONLY"}]`
			case strings.HasPrefix(r.URL.Path, "/v7.0/products"):
				body = `{
					"Products": [
						{
							"ProductId": "9NBLGGH537BL",
							"LocalizedProperties": [{
								"ProductTitle": "Forza Horizon 5 (PC)",
								"Images": [{"ImagePurpose":"Poster","Uri":"//store-images.s-microsoft.com/image/forza.jpg","Width":600,"Height":900}]
							}],
							"Properties": {"PackageFamilyName":"Microsoft.624F8B84B80_8wekyb3d8bbwe"},
							"DisplaySkuAvailabilities": []
						},
						{
							"ProductId": "9CONSOLEONLY",
							"LocalizedProperties": [{"ProductTitle":"Console Only Game"}],
							"Properties": {},
							"DisplaySkuAvailabilities": []
						}
					]
				}`
			default:
				status = http.StatusNotFound
			}
			return &http.Response{
				StatusCode: status,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	client := &xbox.CloudClient{
		HTTP:           httpClient,
		SiglBaseURL:    "https://catalog.gamepass.com",
		CatalogBaseURL: "https://displaycatalog.mp.microsoft.com",
	}

	entries, err := client.GetInstallablePcGames(context.Background(), "US", "en-us")
	if err != nil {
		t.Fatalf("GetInstallablePcGames failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 PC-installable game, got %d", len(entries))
	}
	if entries[0].Title != "Forza Horizon 5" || entries[0].CoverURL != "https://store-images.s-microsoft.com/image/forza.jpg" {
		t.Errorf("unexpected Xbox catalog entry: %+v", entries[0])
	}
}
