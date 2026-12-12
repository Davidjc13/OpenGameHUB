package epic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

// LegendaryClient wraps the external legendary.exe CLI (the same Epic engine used by Heroic)
// until Phase 5 replaces it with a native Go Epic OAuth2 + Catalog HTTP client.
type LegendaryClient struct {
	ExePath string
}

type legendaryRawEntry struct {
	AppName  string `json:"app_name"`
	AppTitle string `json:"app_title"`
	Metadata struct {
		Namespace string `json:"namespace"`
		ID        string `json:"id"`
		IsDLC     bool   `json:"is_dlc"`
		KeyImages []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"keyImages"`
	} `json:"metadata"`
}

func NewLegendaryClient() *LegendaryClient {
	return &LegendaryClient{ExePath: FindLegendaryExecutable()}
}

func (c *LegendaryClient) IsAvailable() bool {
	return c != nil && c.ExePath != ""
}

func (c *LegendaryClient) HasStoredCredentials() bool {
	cfgDir := os.Getenv("LEGENDARY_CONFIG_PATH")
	if strings.TrimSpace(cfgDir) == "" {
		home, _ := os.UserHomeDir()
		cfgDir = filepath.Join(home, ".config", "legendary")
	}
	st, err := os.Stat(filepath.Join(cfgDir, "user.json"))
	return err == nil && !st.IsDir() && st.Size() > 0
}

// RunAuthWithCode passes the captured Epic authorizationCode to legendary without logging it.
func (c *LegendaryClient) RunAuthWithCode(ctx context.Context, code string) (accountID, displayName string, err error) {
	if !c.IsAvailable() {
		return "", "", fmt.Errorf("legendary.exe not available")
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, c.ExePath, "auth", "--code", strings.TrimSpace(code))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("legendary auth failed: %s", strings.TrimSpace(stderr.String()))
	}
	return c.ReadStoredUser()
}

func (c *LegendaryClient) ReadStoredUser() (accountID, displayName string, err error) {
	cfgDir := os.Getenv("LEGENDARY_CONFIG_PATH")
	if strings.TrimSpace(cfgDir) == "" {
		home, _ := os.UserHomeDir()
		cfgDir = filepath.Join(home, ".config", "legendary")
	}
	raw, err := os.ReadFile(filepath.Join(cfgDir, "user.json"))
	if err != nil {
		return "", "", err
	}
	var doc struct {
		AccountID   string `json:"account_id"`
		DisplayName string `json:"displayName"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", "", err
	}
	return doc.AccountID, doc.DisplayName, nil
}

func (c *LegendaryClient) ListCloudGames(ctx context.Context, installed []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	if !c.IsAvailable() || !c.HasStoredCredentials() {
		return nil, nil
	}

	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, c.ExePath, "list", "--json")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("legendary list --json failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	var raw []legendaryRawEntry
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return nil, fmt.Errorf("parse legendary catalog: %w", err)
	}

	installedApps := make(map[string]struct{}, len(installed))
	installedTitles := make(map[string]struct{}, len(installed))
	for _, g := range installed {
		if g.Platform == domain.PlatformEpic && g.PlatformGameId != "" {
			installedApps[strings.ToLower(g.PlatformGameId)] = struct{}{}
		}
		installedTitles[strings.ToLower(domain.NormalizeTitle(g.Title))] = struct{}{}
	}

	var out []domain.UnifiedGame
	for _, entry := range raw {
		if entry.Metadata.IsDLC || strings.TrimSpace(entry.AppName) == "" {
			continue
		}
		title := strings.TrimSpace(entry.AppTitle)
		if title == "" {
			title = entry.AppName
		}
		if _, ok := installedApps[strings.ToLower(entry.AppName)]; ok {
			continue
		}
		if _, ok := installedTitles[strings.ToLower(domain.NormalizeTitle(title))]; ok {
			continue
		}

		installURL := buildEpicInstallURL(entry.Metadata.Namespace, entry.Metadata.ID, entry.AppName)
		game := domain.UnifiedGame{
			Id:              "epic:legendary:" + entry.AppName,
			Platform:        domain.PlatformEpic,
			PlatformGameId:  entry.AppName,
			Title:           title,
			IsInstalled:     false,
			CatalogCoverUrl: pickEpicCoverURL(entry.Metadata.KeyImages),
			LaunchSpec:      domain.ProtocolLaunch(installURL),
		}
		if !domain.IsExcluded(game) {
			out = append(out, game)
		}
	}
	return out, nil
}

func buildEpicInstallURL(namespace, catalogID, appName string) string {
	if namespace != "" && catalogID != "" {
		composite := url.PathEscape(namespace) + "%3A" + url.PathEscape(catalogID) + "%3A" + url.PathEscape(appName)
		return "com.epicgames.launcher://apps/" + composite + "?action=install"
	}
	return "com.epicgames.launcher://apps/" + url.PathEscape(appName) + "?action=install"
}

func pickEpicCoverURL(images []struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}) string {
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

func FindLegendaryExecutable() string {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "tools", "legendary.exe"))
	}
	candidates = append(candidates, filepath.Join(storage.ToolsDir(), "legendary.exe"))
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	if p, err := exec.LookPath("legendary"); err == nil {
		return p
	}
	return ""
}
