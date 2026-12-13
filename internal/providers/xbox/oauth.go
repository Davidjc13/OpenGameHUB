package xbox

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

// CompleteLogin exchanges the OAuth authorization code + PKCE code_verifier
// outside WebView2, acquires XBL + XSTS tokens, persists them via DPAPI, and returns the Gamertag.
func (c *CloudClient) CompleteLogin(ctx context.Context, authCode, codeVerifier string) (string, error) {
	defer c.HTTP.CloseIdleConnections()

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", strings.TrimSpace(authCode))
	form.Set("client_id", xboxOAuthClientID)
	form.Set("redirect_uri", xboxOAuthRedirect)
	form.Set("scope", xboxOAuthScope)
	form.Set("code_verifier", strings.TrimSpace(codeVerifier))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://login.live.com/oauth20_token.srf", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("live oauth token HTTP %d", resp.StatusCode)
	}

	var oauth struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		TokenType    string `json:"token_type"`
		UserID       string `json:"user_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&oauth); err != nil {
		return "", err
	}

	live := &storage.XboxLiveTokenData{
		AccessToken:  oauth.AccessToken,
		RefreshToken: oauth.RefreshToken,
		ExpiresIn:    oauth.ExpiresIn,
		CreationDate: time.Now().UTC(),
		TokenType:    oauth.TokenType,
		UserID:       oauth.UserID,
	}
	if err := c.Tokens.SaveLiveToken(live); err != nil {
		return "", err
	}

	xsts, err := c.exchangeXBLAndXSTS(ctx, oauth.AccessToken)
	if err != nil {
		return "", err
	}
	if err := c.Tokens.SaveXstsToken(xsts); err != nil {
		return "", err
	}

	if len(xsts.DisplayClaims.Xui) > 0 {
		return xsts.DisplayClaims.Xui[0].Gtg, nil
	}
	return "", nil
}

func (c *CloudClient) exchangeXBLAndXSTS(ctx context.Context, accessToken string) (*storage.XboxAuthorizationData, error) {
	xblBody, _ := json.Marshal(map[string]any{
		"RelyingParty": "http://auth.xboxlive.com",
		"TokenType":    "JWT",
		"Properties": map[string]any{
			"AuthMethod": "RPS",
			"SiteName":   "user.auth.xboxlive.com",
			"RpsTicket":  "d=" + accessToken,
		},
	})
	req1, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://user.auth.xboxlive.com/user/authenticate", bytes.NewReader(xblBody))
	if err != nil {
		return nil, err
	}
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("x-xbl-contract-version", "1")
	resp1, err := c.HTTP.Do(req1)
	if err != nil {
		return nil, err
	}
	defer resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("xbl authenticate HTTP %d", resp1.StatusCode)
	}
	var xblResp struct {
		Token string `json:"Token"`
	}
	if err := json.NewDecoder(resp1.Body).Decode(&xblResp); err != nil || xblResp.Token == "" {
		return nil, fmt.Errorf("missing xbox user token")
	}

	xstsBody, _ := json.Marshal(map[string]any{
		"RelyingParty": "http://xboxlive.com",
		"TokenType":    "JWT",
		"Properties": map[string]any{
			"SandboxId":  "RETAIL",
			"UserTokens": []string{xblResp.Token},
		},
	})
	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://xsts.auth.xboxlive.com/xsts/authorize", bytes.NewReader(xstsBody))
	if err != nil {
		return nil, err
	}
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("x-xbl-contract-version", "1")
	resp2, err := c.HTTP.Do(req2)
	if err != nil {
		return nil, err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("xsts authorize HTTP %d", resp2.StatusCode)
	}

	var xsts storage.XboxAuthorizationData
	if err := json.NewDecoder(resp2.Body).Decode(&xsts); err != nil {
		return nil, err
	}
	return &xsts, nil
}
