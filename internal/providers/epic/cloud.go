package epic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

const (
	// Public Epic Games Launcher OAuth client credentials (same public client used by Legendary/Heroic/Playnite).
	epicLauncherClientID     = "34a02cf8f4414e29b15921876da36f9a"
	epicLauncherClientSecret = "daafbccc737745039dffe53d94fc76cf"

	epicOAuthTokenURL     = "https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/token"
	epicOAuthKillBaseURL  = "https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/sessions/kill/"
	epicAssetsWindowsURL  = "https://launcher-public-service-prod06.ol.epicgames.com/launcher/api/public/assets/Windows?label=Live"
	epicCatalogBulkFmt    = "https://catalog-public-service-prod06.ol.epicgames.com/catalog/api/shared/namespace/%s/bulk/items"
	epicLauncherUserAgent = "UELauncher/14.0.8-22004686+++Portal+Release-Live Windows/10.0.19041.1.256.64bit"

	epicCatalogBatchSize   = 50
	epicCatalogConcurrency = 4
)

// AuthorizeURL returns the direct Epic Games OAuth authorization URL (no third-party redirect needed).
func AuthorizeURL() string {
	redirect := "https://www.epicgames.com/id/api/redirect?clientId=" + epicLauncherClientID + "&responseType=code"
	return "https://www.epicgames.com/id/login?redirectUrl=" + url.QueryEscape(redirect)
}

// CloudClient is a pure-Go Epic Games OAuth2 + Assets + Catalog API client backed by DPAPI token storage.
type CloudClient struct {
	Tokens *storage.EpicTokenStore
	HTTP   *http.Client
	Now    func() time.Time

	migrateOnce sync.Once
	mu          sync.Mutex
}

func NewCloudClient() *CloudClient {
	return &CloudClient{
		Tokens: storage.NewEpicTokenStore(""),
		HTTP:   &http.Client{Timeout: 20 * time.Second},
		Now:    time.Now,
	}
}

func (c *CloudClient) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *CloudClient) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// EnsureMigrated performs a one-time non-destructive migration from ~/.config/legendary/user.json
// if DPAPI tokens.dat does not exist yet.
func (c *CloudClient) EnsureMigrated() {
	if c == nil || c.Tokens == nil {
		return
	}
	c.migrateOnce.Do(func() {
		_, _ = c.Tokens.MigrateFromLegendary("")
	})
}

func (c *CloudClient) IsAuthenticated() bool {
	if c == nil || c.Tokens == nil {
		return false
	}
	c.EnsureMigrated()
	return c.Tokens.HasTokens()
}

func (c *CloudClient) StoredUser() (accountID, displayName string) {
	if c == nil || c.Tokens == nil {
		return "", ""
	}
	c.EnsureMigrated()
	tok, err := c.Tokens.Load()
	if err != nil || tok == nil {
		return "", ""
	}
	return tok.AccountID, tok.DisplayName
}

// CompleteLogin exchanges an Epic authorizationCode captured from /id/api/redirect
// for OAuth2 tokens, persists them via DPAPI, and returns (accountID, displayName).
func (c *CloudClient) CompleteLogin(ctx context.Context, authCode string) (accountID, displayName string, err error) {
	code := strings.TrimSpace(authCode)
	if code == "" {
		return "", "", errors.New("epic authorization code is empty")
	}
	defer c.httpClient().CloseIdleConnections()

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("token_type", "eg1")

	tok, err := c.requestToken(ctx, form)
	if err != nil {
		return "", "", err
	}
	if err := c.Tokens.Save(tok); err != nil {
		return "", "", err
	}
	return tok.AccountID, tok.DisplayName, nil
}

// EnsureAccessToken returns a valid Epic access token, refreshing via refresh_token if expired.
func (c *CloudClient) EnsureAccessToken(ctx context.Context) (string, error) {
	if c == nil || c.Tokens == nil {
		return "", errors.New("epic token store unavailable")
	}
	c.EnsureMigrated()

	c.mu.Lock()
	defer c.mu.Unlock()

	tok, err := c.Tokens.Load()
	if err != nil {
		return "", fmt.Errorf("epic not signed in: %w", err)
	}
	now := c.now()
	if tok.IsAccessTokenValid(now) {
		return tok.AccessToken, nil
	}
	if !tok.IsRefreshTokenValid(now) {
		return "", errors.New("epic refresh token expired; please sign in again")
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", tok.RefreshToken)
	form.Set("token_type", "eg1")

	refreshed, err := c.requestToken(ctx, form)
	if err != nil {
		return "", err
	}
	if refreshed.AccountID == "" {
		refreshed.AccountID = tok.AccountID
	}
	if refreshed.DisplayName == "" {
		refreshed.DisplayName = tok.DisplayName
	}
	if err := c.Tokens.Save(refreshed); err != nil {
		return "", err
	}
	return refreshed.AccessToken, nil
}

// Logout revokes the active Epic OAuth session (best-effort) and clears DPAPI tokens.
func (c *CloudClient) Logout(ctx context.Context) {
	if c == nil || c.Tokens == nil {
		return
	}
	if tok, err := c.Tokens.Load(); err == nil && tok != nil && strings.TrimSpace(tok.AccessToken) != "" {
		reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodDelete, epicOAuthKillBaseURL+url.PathEscape(tok.AccessToken), nil)
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
			req.Header.Set("User-Agent", epicLauncherUserAgent)
			if resp, err := c.httpClient().Do(req); err == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
			}
		}
		cancel()
		c.httpClient().CloseIdleConnections()
	}
	c.Tokens.Clear()
}

func (c *CloudClient) requestToken(ctx context.Context, form url.Values) (*storage.EpicTokenData, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, epicOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	basic := base64.StdEncoding.EncodeToString([]byte(epicLauncherClientID + ":" + epicLauncherClientSecret))
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", epicLauncherUserAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("epic oauth HTTP %d", resp.StatusCode)
	}

	var payload struct {
		AccessToken      string `json:"access_token"`
		ExpiresIn        int    `json:"expires_in"`
		ExpiresAt        string `json:"expires_at"`
		RefreshToken     string `json:"refresh_token"`
		RefreshExpires   int    `json:"refresh_expires"`
		RefreshExpiresAt string `json:"refresh_expires_at"`
		AccountID        string `json:"account_id"`
		DisplayName      string `json:"displayName"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode epic oauth response: %w", err)
	}
	if strings.TrimSpace(payload.AccessToken) == "" {
		return nil, errors.New("epic oauth response missing access token")
	}

	now := c.now()
	exp, err := time.Parse(time.RFC3339, strings.TrimSpace(payload.ExpiresAt))
	if err != nil && payload.ExpiresIn > 0 {
		exp = now.Add(time.Duration(payload.ExpiresIn) * time.Second)
	}
	refExp, err := time.Parse(time.RFC3339, strings.TrimSpace(payload.RefreshExpiresAt))
	if err != nil && payload.RefreshExpires > 0 {
		refExp = now.Add(time.Duration(payload.RefreshExpires) * time.Second)
	}

	return &storage.EpicTokenData{
		AccessToken:      strings.TrimSpace(payload.AccessToken),
		RefreshToken:     strings.TrimSpace(payload.RefreshToken),
		ExpiresAt:        exp,
		RefreshExpiresAt: refExp,
		AccountID:        strings.TrimSpace(payload.AccountID),
		DisplayName:      strings.TrimSpace(payload.DisplayName),
	}, nil
}

type epicAssetDTO struct {
	AppName       string `json:"appName"`
	CatalogItemID string `json:"catalogItemId"`
	Namespace     string `json:"namespace"`
}

type epicKeyImageDTO struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type epicCatalogItemDTO struct {
	ID           string            `json:"id"`
	Namespace    string            `json:"namespace"`
	Title        string            `json:"title"`
	KeyImages    []epicKeyImageDTO `json:"keyImages"`
	Categories   []struct {
		Path string `json:"path"`
	} `json:"categories"`
	MainGameItem any `json:"mainGameItem"`
}

// ListCloudGames fetches owned Windows Epic games directly from Epic's Assets & Catalog APIs,
// filtering out Unreal Engine assets, DLCs, and already-installed games while preserving stable IDs.
func (c *CloudClient) ListCloudGames(ctx context.Context, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if !c.IsAuthenticated() {
		return nil, nil
	}
	defer c.httpClient().CloseIdleConnections()

	accessToken, err := c.EnsureAccessToken(ctx)
	if err != nil {
		return nil, err
	}

	assets, err := c.fetchWindowsAssets(ctx, accessToken)
	if err != nil {
		return nil, err
	}
	if len(assets) == 0 {
		return nil, nil
	}

	// Deduplicate by appName and group catalogItemIds by namespace
	byApp := make(map[string]epicAssetDTO, len(assets))
	nsIDs := make(map[string][]string)
	nsSeen := make(map[string]map[string]struct{})
	for _, a := range assets {
		app := strings.TrimSpace(a.AppName)
		ns := strings.TrimSpace(a.Namespace)
		cid := strings.TrimSpace(a.CatalogItemID)
		if app == "" || ns == "" || cid == "" || strings.EqualFold(ns, "ue") {
			continue
		}
		key := strings.ToLower(app)
		if _, dup := byApp[key]; dup {
			continue
		}
		byApp[key] = epicAssetDTO{AppName: app, Namespace: ns, CatalogItemID: cid}
		if nsSeen[ns] == nil {
			nsSeen[ns] = make(map[string]struct{})
		}
		if _, dupID := nsSeen[ns][cid]; !dupID {
			nsSeen[ns][cid] = struct{}{}
			nsIDs[ns] = append(nsIDs[ns], cid)
		}
	}

	catalog := c.fetchCatalogBulk(ctx, accessToken, nsIDs)

	installedApps := make(map[string]struct{}, len(installed))
	installedTitles := make(map[string]struct{}, len(installed))
	for _, g := range installed {
		if g.Platform == domain.PlatformEpic && g.PlatformGameId != "" {
			installedApps[strings.ToLower(g.PlatformGameId)] = struct{}{}
		}
		installedTitles[strings.ToLower(domain.NormalizeTitle(g.Title))] = struct{}{}
	}

	var out []domain.UnifiedGame
	for _, asset := range byApp {
		if _, ok := installedApps[strings.ToLower(asset.AppName)]; ok {
			continue
		}

		item, hasMeta := catalog[asset.Namespace+":"+asset.CatalogItemID]
		if hasMeta && isNonGameCatalogItem(item) {
			continue
		}

		title := asset.AppName
		coverURL := ""
		if hasMeta {
			if t := strings.TrimSpace(item.Title); t != "" {
				title = t
			}
			coverURL = pickCatalogCoverURL(item.KeyImages)
		}

		if _, ok := installedTitles[strings.ToLower(domain.NormalizeTitle(title))]; ok {
			continue
		}

		game := domain.UnifiedGame{
			Id:              "epic:legendary:" + asset.AppName,
			Platform:        domain.PlatformEpic,
			PlatformGameId:  asset.AppName,
			Title:           title,
			IsInstalled:     false,
			CatalogCoverUrl: coverURL,
			LaunchSpec:      domain.ProtocolLaunch(buildNativeEpicInstallURL(asset.Namespace, asset.CatalogItemID, asset.AppName)),
		}
		if !domain.IsExcluded(game) {
			out = append(out, game)
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out, nil
}

func (c *CloudClient) fetchWindowsAssets(ctx context.Context, accessToken string) ([]epicAssetDTO, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, epicAssetsWindowsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("User-Agent", epicLauncherUserAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("epic assets HTTP %d", resp.StatusCode)
	}
	var assets []epicAssetDTO
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&assets); err != nil {
		return nil, fmt.Errorf("decode epic assets: %w", err)
	}
	return assets, nil
}

func (c *CloudClient) fetchCatalogBulk(ctx context.Context, accessToken string, nsIDs map[string][]string) map[string]epicCatalogItemDTO {
	type batchJob struct {
		namespace string
		ids       []string
	}
	var jobs []batchJob
	for ns, ids := range nsIDs {
		for start := 0; start < len(ids); start += epicCatalogBatchSize {
			end := start + epicCatalogBatchSize
			if end > len(ids) {
				end = len(ids)
			}
			jobs = append(jobs, batchJob{namespace: ns, ids: ids[start:end]})
		}
	}

	results := make(map[string]epicCatalogItemDTO)
	if len(jobs) == 0 {
		return results
	}

	var mu sync.Mutex
	sem := make(chan struct{}, epicCatalogConcurrency)
	var wg sync.WaitGroup

	for _, job := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j batchJob) {
			defer wg.Done()
			defer func() { <-sem }()

			q := url.Values{}
			for _, id := range j.ids {
				q.Add("id", id)
			}
			q.Set("includeDLCDetails", "true")
			q.Set("includeMainGameDetails", "true")
			q.Set("country", "US")
			q.Set("locale", "en")

			endpoint := fmt.Sprintf(epicCatalogBulkFmt, url.PathEscape(j.namespace)) + "?" + q.Encode()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
			if err != nil {
				return
			}
			req.Header.Set("Authorization", "Bearer "+accessToken)
			req.Header.Set("User-Agent", epicLauncherUserAgent)

			resp, err := c.httpClient().Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}

			var items map[string]epicCatalogItemDTO
			if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&items); err != nil {
				return
			}
			mu.Lock()
			for id, item := range items {
				results[j.namespace+":"+id] = item
			}
			mu.Unlock()
		}(job)
	}
	wg.Wait()
	return results
}

func isNonGameCatalogItem(item epicCatalogItemDTO) bool {
	if item.MainGameItem != nil {
		return true
	}
	hasGameCat := false
	for _, cat := range item.Categories {
		p := strings.ToLower(strings.TrimSpace(cat.Path))
		switch p {
		case "games", "games/edition/base", "games/edition", "applications", "freegames":
			hasGameCat = true
		case "addons", "addons/durable", "addons/consumable", "dlc", "engines", "plugins", "mods", "digitalextras":
			return true
		}
		if strings.HasPrefix(p, "addons/") || strings.HasPrefix(p, "engines/") || strings.HasPrefix(p, "plugins/") {
			return true
		}
	}
	return len(item.Categories) > 0 && !hasGameCat
}

func buildNativeEpicInstallURL(namespace, catalogID, appName string) string {
	if namespace != "" && catalogID != "" {
		composite := url.PathEscape(namespace) + "%3A" + url.PathEscape(catalogID) + "%3A" + url.PathEscape(appName)
		return "com.epicgames.launcher://apps/" + composite + "?action=install"
	}
	return "com.epicgames.launcher://apps/" + url.PathEscape(appName) + "?action=install"
}

func pickCatalogCoverURL(images []epicKeyImageDTO) string {
	preferred := []string{"DieselGameBoxTall", "OfferImageTall", "Thumbnail", "DieselGameBox"}
	for _, want := range preferred {
		for _, img := range images {
			if strings.EqualFold(img.Type, want) && strings.HasPrefix(img.URL, "https://") {
				return img.URL
			}
		}
	}
	return ""
}
