package covers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

var (
	preferredLocalNames = []string{
		"cover.jpg", "cover.png", "cover.webp",
		"poster.jpg", "poster.png",
		"keyart.jpg", "keyart.png",
		"tile.jpg", "tile.png",
		"library_600x900.jpg", "header.jpg",
		"splash.jpg", "splash.png",
		"icon.png", "logo.png",
	}
	preferredLocalFragments = []string{
		"cover", "poster", "keyart", "splash", "hero", "banner", "background", "tile",
	}
)

// FindLocalCover mirrors C# LocalCoverScanner.FindCover.
func FindLocalCover(installPath string) string {
	if strings.TrimSpace(installPath) == "" {
		return ""
	}
	st, err := os.Stat(installPath)
	if err != nil || !st.IsDir() {
		return ""
	}

	for _, name := range preferredLocalNames {
		p := filepath.Join(installPath, name)
		if isUsableLocalImage(p) {
			return p
		}
	}

	type cand struct {
		path string
		size int64
	}
	var cands []cand
	_ = filepath.WalkDir(installPath, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
			return nil
		}
		lower := strings.ToLower(d.Name())
		matched := false
		for _, frag := range preferredLocalFragments {
			if strings.Contains(lower, frag) {
				matched = true
				break
			}
		}
		if !matched {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() >= 20000 {
			cands = append(cands, cand{path: p, size: info.Size()})
		}
		return nil
	})

	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].size > cands[j].size })
	return cands[0].path
}

func isUsableLocalImage(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() >= 20000 && IsValidImageFile(p)
}

// SearchSteamStoreCovers queries Steam Store search API to find a matching AppID cover.
func SearchSteamStoreCovers(ctx context.Context, client *http.Client, title string) []string {
	if client == nil {
		return nil
	}
	q := strings.TrimSpace(domain.NormalizeTitle(title))
	if q == "" {
		return nil
	}
	endpoint := "https://store.steampowered.com/api/storesearch/?term=" + url.QueryEscape(q) + "&l=english&cc=US"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var payload struct {
		Items []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			TinyImage string `json:"tiny_image"`
		} `json:"items"`
	}
	if json.NewDecoder(resp.Body).Decode(&payload) != nil || len(payload.Items) == 0 {
		return nil
	}

	want := strings.ToLower(q)
	bestIdx := -1
	for i, it := range payload.Items {
		if strings.ToLower(domain.NormalizeTitle(it.Name)) == want {
			bestIdx = i
			break
		}
	}
	if bestIdx < 0 {
		bestIdx = 0
	}
	best := payload.Items[bestIdx]
	if best.ID <= 0 {
		return nil
	}

	idStr := strconv.Itoa(best.ID)
	var urls []string
	seen := make(map[string]struct{})
	add := func(u string) {
		u = normalizeHTTPSURL(u)
		if u == "" {
			return
		}
		key := strings.ToLower(u)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		urls = append(urls, u)
	}

	add("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + idStr + "/library_600x900.jpg")
	add("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/" + idStr + "/header.jpg")
	for _, u := range fetchSteamStoreAppDetailsCoverURLs(ctx, client, idStr) {
		add(u)
	}
	if tiny := strings.TrimSpace(best.TinyImage); tiny != "" {
		if idx := strings.IndexByte(tiny, '?'); idx >= 0 {
			tiny = tiny[:idx]
		}
		add(tiny)
	}
	return urls
}

// fetchSteamStoreAppDetailsCoverURLs queries Steam's public Store appdetails endpoint
// for cover artwork URLs (header_image, background_raw, capsule_image) without depending
// on internal/providers/steam.
func fetchSteamStoreAppDetailsCoverURLs(ctx context.Context, client *http.Client, appID string) []string {
	if !isNumericSteamAppID(appID) || client == nil {
		return nil
	}
	id := strings.TrimSpace(appID)
	endpoint := "https://store.steampowered.com/api/appdetails?appids=" + id + "&l=english&filters=basic"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil || len(body) == 0 {
		return nil
	}

	var payload map[string]struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return nil
	}
	entry, ok := payload[id]
	if !ok || !entry.Success || len(entry.Data) == 0 {
		return nil
	}

	var data struct {
		HeaderImage   string `json:"header_image"`
		BackgroundRaw string `json:"background_raw"`
		CapsuleImage  string `json:"capsule_image"`
	}
	if json.Unmarshal(entry.Data, &data) != nil {
		return nil
	}

	var urls []string
	seen := make(map[string]struct{})
	add := func(raw string) {
		u := normalizeHTTPSURL(raw)
		if u == "" {
			return
		}
		if idx := strings.IndexByte(u, '?'); idx >= 0 {
			u = u[:idx]
		}
		key := strings.ToLower(u)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		urls = append(urls, u)
	}
	add(data.HeaderImage)
	add(data.BackgroundRaw)
	add(data.CapsuleImage)
	return urls
}

// SearchWikipediaCover finds a Wikimedia thumbnail via Wikipedia's MediaWiki API as a free fallback.
func SearchWikipediaCover(ctx context.Context, client *http.Client, title string) string {
	if client == nil {
		return ""
	}
	q := strings.TrimSpace(domain.NormalizeTitle(title))
	if q == "" {
		return ""
	}
	endpoint := "https://en.wikipedia.org/w/api.php?action=query&format=json&prop=pageimages&piprop=thumbnail&pithumbsize=600&generator=search&gsrlimit=3&gsrsearch=" + url.QueryEscape(q+" video game")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var payload struct {
		Query struct {
			Pages map[string]struct {
				Thumbnail struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
			} `json:"pages"`
		} `json:"query"`
	}
	if json.NewDecoder(resp.Body).Decode(&payload) != nil {
		return ""
	}
	for _, p := range payload.Query.Pages {
		if strings.HasPrefix(p.Thumbnail.Source, "https://") {
			return p.Thumbnail.Source
		}
	}
	return ""
}

// IgdbClient caches a Twitch OAuth bearer token and queries IGDB v4 covers.
type IgdbClient struct {
	HTTP *http.Client

	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

func (c *IgdbClient) FindCoverURL(ctx context.Context, clientID, clientSecret, title string) string {
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(clientSecret) == "" {
		return ""
	}
	token, err := c.ensureToken(ctx, clientID, clientSecret)
	if err != nil || token == "" {
		return ""
	}

	q := strings.ReplaceAll(strings.TrimSpace(domain.NormalizeTitle(title)), `"`, ``)
	if q == "" {
		return ""
	}
	body := fmt.Sprintf(`search "%s"; fields name,cover.image_id; limit 3;`, q)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.igdb.com/v4/games", bytes.NewBufferString(body))
	if err != nil {
		return ""
	}
	req.Header.Set("Client-ID", clientID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var games []struct {
		Cover *struct {
			ImageID string `json:"image_id"`
		} `json:"cover"`
	}
	if json.NewDecoder(resp.Body).Decode(&games) != nil {
		return ""
	}
	for _, g := range games {
		if g.Cover != nil && strings.TrimSpace(g.Cover.ImageID) != "" {
			return "https://images.igdb.com/igdb/image/upload/t_cover_big/" + strings.TrimSpace(g.Cover.ImageID) + ".jpg"
		}
	}
	return ""
}

func (c *IgdbClient) ensureToken(ctx context.Context, clientID, clientSecret string) (string, error) {
	c.mu.Lock()
	if c.token != "" && time.Now().Before(c.expiresAt) {
		tok := c.token
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	endpoint := fmt.Sprintf(
		"https://id.twitch.tv/oauth2/token?client_id=%s&client_secret=%s&grant_type=client_credentials",
		url.QueryEscape(clientID),
		url.QueryEscape(clientSecret),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("twitch oauth HTTP %d", resp.StatusCode)
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.token = payload.AccessToken
	c.expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn-60) * time.Second)
	c.mu.Unlock()
	return payload.AccessToken, nil
}

// SearchSteamGridDB queries SteamGridDB v2 when the user configured an API key.
func SearchSteamGridDB(ctx context.Context, client *http.Client, apiKey, title string) string {
	if client == nil {
		return ""
	}
	apiKey = strings.TrimSpace(apiKey)
	q := strings.TrimSpace(domain.NormalizeTitle(title))
	if apiKey == "" || q == "" {
		return ""
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.steamgriddb.com/api/v2/search/autocomplete/"+url.PathEscape(q), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var searchResp struct {
		Data []struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if json.NewDecoder(resp.Body).Decode(&searchResp) != nil || len(searchResp.Data) == 0 {
		return ""
	}

	gridURL := fmt.Sprintf("https://www.steamgriddb.com/api/v2/grids/game/%d?dimensions=600x900", searchResp.Data[0].ID)
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, gridURL, nil)
	if err != nil {
		return ""
	}
	req2.Header.Set("Authorization", "Bearer "+apiKey)
	resp2, err := client.Do(req2)
	if err != nil {
		return ""
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return ""
	}
	var gridResp struct {
		Data []struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if json.NewDecoder(resp2.Body).Decode(&gridResp) != nil || len(gridResp.Data) == 0 {
		return ""
	}
	return gridResp.Data[0].URL
}
