package xbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

const (
	pcGamePassSiglID   = "fdd9e2a7-0fee-49f6-ad69-4354098401ff"
	productBatchSize   = 25
	xboxOAuthClientID  = "38cd2fa8-66fd-4760-afb2-405eb65d5b0c"
	xboxOAuthRedirect  = "https://login.live.com/oauth20_desktop.srf"
	xboxOAuthScope     = "Xboxlive.signin Xboxlive.offline_access"
)

type CatalogEntry struct {
	Pfn             string
	Title           string
	StoreProductID  string
	CoverURL        string
	PlaytimeMinutes int
}

type OAuthSession struct {
	AuthorizeURL string
	State        string
	CodeVerifier string
}

// CreateOAuthSession generates a PKCE (S256) + CSRF state Xbox Live OAuth session.
func CreateOAuthSession() (OAuthSession, error) {
	state, err := randomURLToken(32)
	if err != nil {
		return OAuthSession{}, err
	}
	verifier, err := randomURLToken(64)
	if err != nil {
		return OAuthSession{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	q := url.Values{}
	q.Set("client_id", xboxOAuthClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", xboxOAuthRedirect)
	q.Set("scope", xboxOAuthScope)
	q.Set("approval_prompt", "auto")
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")

	return OAuthSession{
		AuthorizeURL: "https://login.live.com/oauth20_authorize.srf?" + q.Encode(),
		State:        state,
		CodeVerifier: verifier,
	}, nil
}

func randomURLToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

type CloudClient struct {
	HTTP           *http.Client
	Tokens         *storage.XboxTokenStore
	SiglBaseURL    string
	CatalogBaseURL string
}

func NewCloudClient() *CloudClient {
	return &CloudClient{
		HTTP:           &http.Client{Timeout: 30 * time.Second},
		Tokens:         storage.NewXboxTokenStore(""),
		SiglBaseURL:    "https://catalog.gamepass.com",
		CatalogBaseURL: "https://displaycatalog.mp.microsoft.com",
	}
}

func (c *CloudClient) IsAuthenticated() bool {
	return c != nil && c.Tokens != nil && c.Tokens.HasTokens()
}

// ScanCloudGames fetches PC Game Pass catalog games (when authenticated via Xbox DPAPI tokens)
// and excludes titles already installed locally.
func (c *CloudClient) ScanCloudGames(ctx context.Context, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if !c.IsAuthenticated() {
		return nil, nil
	}

	catalog, err := c.GetInstallablePcGames(ctx, "US", "en-us")
	if err != nil {
		return nil, err
	}

	installedPFNs := make(map[string]struct{})
	installedTitles := make(map[string]struct{})
	for _, g := range installed {
		if g.Platform == domain.PlatformGamePass {
			if g.PlatformGameId != "" {
				installedPFNs[strings.ToLower(g.PlatformGameId)] = struct{}{}
			}
			installedTitles[strings.ToLower(domain.NormalizeTitle(g.Title))] = struct{}{}
		}
	}

	var out []domain.UnifiedGame
	for _, entry := range catalog {
		if entry.Pfn != "" {
			if _, ok := installedPFNs[strings.ToLower(entry.Pfn)]; ok {
				continue
			}
		}
		if _, ok := installedTitles[strings.ToLower(domain.NormalizeTitle(entry.Title))]; ok {
			continue
		}

		catalogKey := entry.Pfn
		if catalogKey == "" {
			catalogKey = entry.StoreProductID
		}
		if catalogKey == "" {
			catalogKey = entry.Title
		}
		platformGameID := entry.Pfn
		if platformGameID == "" {
			platformGameID = entry.StoreProductID
		}

		launchURL := "msxbox://game/?productId=" + url.QueryEscape(entry.StoreProductID)
		if entry.StoreProductID == "" && entry.Pfn != "" {
			launchURL = "ms-windows-store://pdp/?PFN=" + url.QueryEscape(entry.Pfn)
		}

		g := domain.UnifiedGame{
			Id:              "gamepass:catalog:" + strings.ToLower(catalogKey),
			Platform:        domain.PlatformGamePass,
			PlatformGameId:  platformGameID,
			Title:           entry.Title,
			IsInstalled:     false,
			CatalogCoverUrl: entry.CoverURL,
			PlaytimeMinutes: entry.PlaytimeMinutes,
			LaunchSpec:      domain.ProtocolLaunch(launchURL),
		}
		if !domain.IsExcluded(g) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (c *CloudClient) GetInstallablePcGames(ctx context.Context, market, language string) ([]CatalogEntry, error) {
	ids, err := c.fetchSiglProductIDs(ctx, market, language)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 && !strings.EqualFold(market, "US") {
		market, language = "US", "en-us"
		ids, err = c.fetchSiglProductIDs(ctx, market, language)
		if err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}

	byKey := make(map[string]CatalogEntry, len(ids))
	for start := 0; start < len(ids); start += productBatchSize {
		end := start + productBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		products, err := c.fetchProductsBatch(ctx, ids[start:end], market, language)
		if err != nil {
			continue
		}
		for _, p := range products {
			k := strings.ToLower(p.StoreProductID)
			if k == "" {
				k = strings.ToLower(p.Pfn)
			}
			if _, exists := byKey[k]; !exists {
				byKey[k] = p
			}
		}
	}

	out := make([]CatalogEntry, 0, len(byKey))
	for _, e := range byKey {
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out, nil
}

func (c *CloudClient) ResolveStoreProductID(ctx context.Context, pfn string) (string, error) {
	if strings.TrimSpace(pfn) == "" {
		return "", nil
	}
	endpoint := fmt.Sprintf(
		"%s/v7.0/products/lookup?alternateId=PackageFamilyName&value=%s&market=US&languages=en-us&fieldsTemplate=Details",
		strings.TrimRight(c.CatalogBaseURL, "/"),
		url.QueryEscape(strings.TrimSpace(pfn)),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("displaycatalog lookup HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Products []struct {
			ProductID string `json:"ProductId"`
		} `json:"Products"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if len(payload.Products) == 0 {
		return "", nil
	}
	return strings.TrimSpace(payload.Products[0].ProductID), nil
}

func (c *CloudClient) fetchSiglProductIDs(ctx context.Context, market, language string) ([]string, error) {
	endpoint := fmt.Sprintf(
		"%s/sigls/v2?id=%s&language=%s&market=%s",
		strings.TrimRight(c.SiglBaseURL, "/"),
		pcGamePassSiglID,
		url.QueryEscape(language),
		url.QueryEscape(market),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sigl HTTP %d", resp.StatusCode)
	}

	var items []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		if id := strings.TrimSpace(it.ID); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (c *CloudClient) fetchProductsBatch(ctx context.Context, productIDs []string, market, language string) ([]CatalogEntry, error) {
	endpoint := fmt.Sprintf(
		"%s/v7.0/products?bigIds=%s&market=%s&languages=%s",
		strings.TrimRight(c.CatalogBaseURL, "/"),
		url.QueryEscape(strings.Join(productIDs, ",")),
		url.QueryEscape(market),
		url.QueryEscape(language),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenGameHUB/1.0")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("displaycatalog HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Products []displayProduct `json:"Products"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	var out []CatalogEntry
	for _, p := range payload.Products {
		if !IsInstallableOnPc(p) {
			continue
		}
		if entry, ok := MapDisplayProduct(p); ok {
			out = append(out, entry)
		}
	}
	return out, nil
}

type displayProduct struct {
	ProductID           string `json:"ProductId"`
	LocalizedProperties []struct {
		ProductTitle string `json:"ProductTitle"`
		Images       []struct {
			ImagePurpose string `json:"ImagePurpose"`
			URI          string `json:"Uri"`
			Width        int    `json:"Width"`
			Height       int    `json:"Height"`
		} `json:"Images"`
	} `json:"LocalizedProperties"`
	Properties struct {
		PackageFamilyName string `json:"PackageFamilyName"`
		ProductGroupName  string `json:"ProductGroupName"`
		Attributes        []struct {
			Name string `json:"Name"`
		} `json:"Attributes"`
	} `json:"Properties"`
	DisplaySkuAvailabilities []struct {
		Sku struct {
			Properties struct {
				InstallationTerms string `json:"InstallationTerms"`
				Packages          []struct {
					PackageFamilyName string `json:"PackageFamilyName"`
				} `json:"Packages"`
			} `json:"Properties"`
		} `json:"Sku"`
	} `json:"DisplaySkuAvailabilities"`
}

func IsInstallableOnPc(p displayProduct) bool {
	if len(p.LocalizedProperties) > 0 {
		t := strings.ToLower(p.LocalizedProperties[0].ProductTitle)
		if strings.Contains(t, "(pc)") || strings.Contains(t, "(windows)") {
			return true
		}
	}
	if strings.Contains(strings.ToLower(p.Properties.ProductGroupName), "pc") {
		return true
	}
	for _, attr := range p.Properties.Attributes {
		if strings.EqualFold(attr.Name, "PcGamePad") || strings.EqualFold(attr.Name, "XPA") {
			return true
		}
	}
	for _, sa := range p.DisplaySkuAvailabilities {
		terms := strings.ToLower(sa.Sku.Properties.InstallationTerms)
		if strings.Contains(terms, "restrictivepc") ||
			strings.Contains(terms, "installationtermspc") ||
			strings.Contains(terms, "restrictivexpa") ||
			strings.Contains(terms, "installationtermsxpa") {
			return true
		}
	}
	return false
}

func MapDisplayProduct(p displayProduct) (CatalogEntry, bool) {
	pid := strings.TrimSpace(p.ProductID)
	if pid == "" || len(p.LocalizedProperties) == 0 {
		return CatalogEntry{}, false
	}
	title := normalizeXboxTitle(p.LocalizedProperties[0].ProductTitle)
	if title == "" {
		return CatalogEntry{}, false
	}

	pfn := strings.TrimSpace(p.Properties.PackageFamilyName)
	if pfn == "" {
		for _, sa := range p.DisplaySkuAvailabilities {
			for _, pkg := range sa.Sku.Properties.Packages {
				if strings.TrimSpace(pkg.PackageFamilyName) != "" {
					pfn = strings.TrimSpace(pkg.PackageFamilyName)
					break
				}
			}
			if pfn != "" {
				break
			}
		}
	}

	return CatalogEntry{
		Pfn:            pfn,
		Title:          title,
		StoreProductID: pid,
		CoverURL:       SelectPosterURL(p),
	}, true
}

func SelectPosterURL(p displayProduct) string {
	if len(p.LocalizedProperties) == 0 {
		return ""
	}
	purposes := []string{"Poster", "BoxArt", "BrandedKeyArt", "TitledHeroArt", "Tile", "Logo"}
	imgs := p.LocalizedProperties[0].Images
	for _, purpose := range purposes {
		bestURI := ""
		bestArea := -1
		for _, img := range imgs {
			if !strings.EqualFold(img.ImagePurpose, purpose) || strings.TrimSpace(img.URI) == "" {
				continue
			}
			area := img.Width * img.Height
			if area > bestArea {
				bestArea = area
				bestURI = strings.TrimSpace(img.URI)
			}
		}
		if bestURI != "" {
			if strings.HasPrefix(bestURI, "//") {
				return "https:" + bestURI
			}
			if strings.HasPrefix(strings.ToLower(bestURI), "http://") {
				return "https://" + bestURI[len("http://"):]
			}
			return bestURI
		}
	}
	return ""
}

func normalizeXboxTitle(title string) string {
	s := strings.TrimSpace(title)
	for _, tok := range []string{"(PC)", "(Windows)", "(BATTLEMODE)", "for Windows 10", "- Windows 10"} {
		s = replaceCI(s, tok, "")
	}
	return strings.TrimSpace(s)
}

func replaceCI(s, old, rep string) string {
	lowerS, lowerOld := strings.ToLower(s), strings.ToLower(old)
	var b bytes.Buffer
	start := 0
	for {
		idx := strings.Index(lowerS[start:], lowerOld)
		if idx < 0 {
			b.WriteString(s[start:])
			break
		}
		b.WriteString(s[start : start+idx])
		b.WriteString(rep)
		start += idx + len(lowerOld)
	}
	return b.String()
}

// ParseDisplayProductJSON is exposed for unit tests.
func ParseDisplayProductJSON(raw []byte) (CatalogEntry, bool, error) {
	var p displayProduct
	if err := json.Unmarshal(raw, &p); err != nil {
		return CatalogEntry{}, false, err
	}
	if !IsInstallableOnPc(p) {
		return CatalogEntry{}, false, nil
	}
	e, ok := MapDisplayProduct(p)
	return e, ok, nil
}
