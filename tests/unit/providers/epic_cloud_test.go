package providers_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/epic"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

func jsonHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestEpicCloudCompleteLoginRefreshAndCatalog(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	store := storage.NewEpicTokenStore(t.TempDir())

	const (
		oauthTokenURL    = "https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/token"
		oauthKillBaseURL = "https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/sessions/kill/"
		assetsWindowsURL = "https://launcher-public-service-prod06.ol.epicgames.com/launcher/api/public/assets/Windows?label=Live"
	)

	var sawAuthCode, sawRefresh, sawKill bool
	client := &epic.CloudClient{
		Tokens: store,
		Now:    func() time.Time { return now },
		HTTP: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case req.URL.String() == oauthTokenURL:
					raw, _ := io.ReadAll(req.Body)
					body := string(raw)
					if strings.Contains(body, "grant_type=authorization_code") && strings.Contains(body, "code=auth-xyz") {
						sawAuthCode = true
						return jsonHTTPResponse(200, `{
							"access_token":"tok-initial",
							"expires_in":3600,
							"refresh_token":"ref-1",
							"refresh_expires":86400,
							"account_id":"acc-77",
							"displayName":"HeroPlayer"
						}`), nil
					}
					if strings.Contains(body, "grant_type=refresh_token") && strings.Contains(body, "refresh_token=ref-1") {
						sawRefresh = true
						return jsonHTTPResponse(200, `{
							"access_token":"tok-refreshed",
							"expires_in":7200,
							"refresh_token":"ref-2",
							"refresh_expires":86400,
							"account_id":"acc-77",
							"displayName":"HeroPlayer"
						}`), nil
					}
					t.Fatalf("unexpected oauth body: %s", body)
				case req.URL.String() == assetsWindowsURL:
					if req.Header.Get("Authorization") != "Bearer tok-refreshed" {
						t.Fatalf("expected refreshed bearer token, got %q", req.Header.Get("Authorization"))
					}
					return jsonHTTPResponse(200, `[
						{"appName":"AlanWake2","catalogItemId":"cid-aw2","namespace":"ns1"},
						{"appName":"AlanWake2DLC","catalogItemId":"cid-dlc","namespace":"ns1"},
						{"appName":"UnrealEngine5","catalogItemId":"cid-ue","namespace":"ue"},
						{"appName":"HadesApp","catalogItemId":"cid-hades","namespace":"ns2"}
					]`), nil
				case strings.HasPrefix(req.URL.String(), "https://catalog-public-service-prod06.ol.epicgames.com/catalog/api/shared/namespace/ns1/bulk/items"):
					return jsonHTTPResponse(200, `{
						"cid-aw2": {
							"id":"cid-aw2","namespace":"ns1","title":"Alan Wake 2",
							"categories":[{"path":"games"}],
							"keyImages":[{"type":"DieselGameBoxTall","url":"https://cdn1.epicgames.com/aw2-tall.jpg"}]
						},
						"cid-dlc": {
							"id":"cid-dlc","namespace":"ns1","title":"Alan Wake 2 Night Springs",
							"categories":[{"path":"addons"}],
							"mainGameItem":{"id":"cid-aw2"}
						}
					}`), nil
				case strings.HasPrefix(req.URL.String(), "https://catalog-public-service-prod06.ol.epicgames.com/catalog/api/shared/namespace/ns2/bulk/items"):
					return jsonHTTPResponse(200, `{
						"cid-hades": {
							"id":"cid-hades","namespace":"ns2","title":"Hades",
							"categories":[{"path":"games"}],
							"keyImages":[{"type":"OfferImageTall","url":"https://cdn1.epicgames.com/hades.jpg"}]
						}
					}`), nil
				case req.Method == http.MethodDelete && strings.HasPrefix(req.URL.String(), oauthKillBaseURL):
					sawKill = true
					return jsonHTTPResponse(204, ""), nil
				default:
					t.Fatalf("unexpected URL: %s %s", req.Method, req.URL.String())
				}
				return nil, nil
			}),
		},
	}

	// 1. Login with auth code
	accID, disp, err := client.CompleteLogin(context.Background(), "auth-xyz")
	if err != nil || !sawAuthCode || accID != "acc-77" || disp != "HeroPlayer" {
		t.Fatalf("CompleteLogin failed: acc=%q disp=%q err=%v", accID, disp, err)
	}

	// 2. Advance clock past access token expiry so ListCloudGames triggers refresh_token
	now = now.Add(2 * time.Hour)
	installed := []domain.UnifiedGame{
		{Id: "epic:manifest:HadesApp@c:\\games\\hades", Platform: domain.PlatformEpic, PlatformGameId: "HadesApp", Title: "Hades", IsInstalled: true},
	}
	games, err := client.ListCloudGames(context.Background(), installed)
	if err != nil {
		t.Fatalf("ListCloudGames failed: %v", err)
	}
	if !sawRefresh {
		t.Fatal("expected automatic refresh_token exchange")
	}
	if len(games) != 1 {
		t.Fatalf("expected 1 cloud game (Alan Wake 2; DLC, UE, and installed Hades excluded), got %d: %+v", len(games), games)
	}
	g := games[0]
	if g.Id != "epic:legendary:AlanWake2" || g.Title != "Alan Wake 2" || g.CatalogCoverUrl != "https://cdn1.epicgames.com/aw2-tall.jpg" {
		t.Fatalf("unexpected Epic cloud game: %+v", g)
	}
	if !strings.Contains(g.LaunchSpec.Value, "com.epicgames.launcher://apps/ns1%3Acid-aw2%3AAlanWake2?action=install") {
		t.Fatalf("unexpected install launch spec: %+v", g.LaunchSpec)
	}

	// 3. Logout revokes session and clears DPAPI store
	client.Logout(context.Background())
	if !sawKill || store.HasTokens() {
		t.Fatalf("expected session kill and cleared store, sawKill=%v hasTokens=%v", sawKill, store.HasTokens())
	}
}
