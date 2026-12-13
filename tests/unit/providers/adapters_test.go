package providers_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/providers"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/battlenet"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
)

func TestDefaultRegistry_WiresAllNinePlatformsAndPorts(t *testing.T) {
	reg := providers.NewDefaultRegistry()
	if reg == nil {
		t.Fatal("NewDefaultRegistry returned nil")
	}

	expectedPlatforms := map[domain.Platform]bool{
		domain.PlatformSteam:     true,
		domain.PlatformEpic:      true,
		domain.PlatformEa:        true,
		domain.PlatformBattleNet: true,
		domain.PlatformUbisoft:   true,
		domain.PlatformRiot:      true,
		domain.PlatformRockstar:  true,
		domain.PlatformGamePass:  true,
		domain.PlatformGog:       true,
	}

	scanners := reg.InstalledScanners()
	if len(scanners) != 9 {
		t.Fatalf("expected 9 installed scanners, got %d", len(scanners))
	}
	seenScan := make(map[domain.Platform]bool, len(scanners))
	for _, s := range scanners {
		if s == nil {
			t.Fatal("nil InstalledScanner in registry")
		}
		seenScan[s.Platform()] = true
	}
	for plat := range expectedPlatforms {
		if !seenScan[plat] {
			t.Errorf("missing InstalledScanner for platform %v", plat)
		}
	}

	cloudProviders := reg.CloudProviders()
	if len(cloudProviders) != 9 {
		t.Fatalf("expected 9 cloud providers, got %d", len(cloudProviders))
	}
	seenCloud := make(map[domain.Platform]bool, len(cloudProviders))
	for _, c := range cloudProviders {
		if c == nil {
			t.Fatal("nil CloudLibraryProvider in registry")
		}
		seenCloud[c.Platform()] = true
	}
	for plat := range expectedPlatforms {
		if !seenCloud[plat] {
			t.Errorf("missing CloudLibraryProvider for platform %v", plat)
		}
	}

	if len(reg.Enrichers()) < 5 {
		t.Errorf("expected at least 5 post-scan enrichers, got %d", len(reg.Enrichers()))
	}
	if len(reg.LaunchResolvers()) < 1 {
		t.Errorf("expected at least 1 launch resolver (Xbox), got %d", len(reg.LaunchResolvers()))
	}
	if len(reg.CoverSources()) < 7 {
		t.Errorf("expected at least 7 cover sources, got %d", len(reg.CoverSources()))
	}
	if len(reg.IdleClosers()) < 4 {
		t.Errorf("expected at least 4 idle connection closers, got %d", len(reg.IdleClosers()))
	}

	if reg.XboxGateway == nil || reg.EpicGateway == nil || reg.SteamGateway == nil || reg.BattleNetGateway == nil {
		t.Fatalf("expected all 4 account gateways to be non-nil")
	}
	if !strings.HasPrefix(reg.SteamGateway.AuthorizeURL(), "https://steamcommunity.com/") {
		t.Errorf("unexpected Steam authorize URL: %q", reg.SteamGateway.AuthorizeURL())
	}
	if !strings.HasPrefix(reg.EpicGateway.AuthorizeURL(), "https://www.epicgames.com/") {
		t.Errorf("unexpected Epic authorize URL: %q", reg.EpicGateway.AuthorizeURL())
	}
	if !strings.HasPrefix(reg.BattleNetGateway.AuthorizeURL(), "https://account.battle.net/") {
		t.Errorf("unexpected Battle.net authorize URL: %q", reg.BattleNetGateway.AuthorizeURL())
	}
	sess, err := reg.XboxGateway.CreateOAuthSession()
	if err != nil || sess.AuthorizeURL == "" || sess.State == "" || sess.CodeVerifier == "" {
		t.Errorf("Xbox CreateOAuthSession failed: sess=%+v err=%v", sess, err)
	}

	// Verify CloseIdleConnections is safe on all closers
	for _, closer := range reg.IdleClosers() {
		closer.CloseIdleConnections()
	}
}

func TestSteamCloudProviderAndEnricher_WebAPIAndLocalFallback(t *testing.T) {
	lastPlayedUnix := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC).Unix()
	cloud := steam.NewCloudProvider()
	cloud.FetchOwned = func(_ context.Context, apiKey, steamID string) ([]steam.OwnedGame, error) {
		return []steam.OwnedGame{
			{AppID: 620, Name: "Portal 2", PlaytimeForever: 420, RtimeLastPlayed: lastPlayedUnix},
			{AppID: 400, Name: "Portal", PlaytimeForever: 90, RtimeLastPlayed: 0},
		}, nil
	}
	enricher := steam.NewEnricher(cloud)

	installed := []domain.UnifiedGame{
		{
			Id:             "steam:path:abc",
			Platform:       domain.PlatformSteam,
			PlatformGameId: "620",
			Title:          "Portal 2",
			IsInstalled:    true,
		},
	}

	settings := domain.DefaultAppSettings()
	settings.SteamApiKey = "KEY"
	settings.SteamId = "76561198000000000"

	cloudGames, err := cloud.FetchCloudGames(context.Background(), settings, installed)
	if err != nil {
		t.Fatalf("FetchCloudGames failed: %v", err)
	}
	if len(cloudGames) != 1 || cloudGames[0].PlatformGameId != "400" {
		t.Fatalf("expected only uninstalled Portal (400), got %+v", cloudGames)
	}

	merged := append(installed, cloudGames...)
	merged = enricher.Enrich(context.Background(), settings, merged)

	if merged[0].PlaytimeMinutes != 420 {
		t.Errorf("expected Portal 2 playtime enriched to 420, got %d", merged[0].PlaytimeMinutes)
	}
	if merged[0].LastPlayed == nil || merged[0].LastPlayed.Unix() != lastPlayedUnix {
		t.Errorf("expected Portal 2 LastPlayed=%d, got %v", lastPlayedUnix, merged[0].LastPlayed)
	}
	if merged[0].CatalogCoverUrl == "" {
		t.Errorf("expected Portal 2 CatalogCoverUrl to be populated by SteamEnricher")
	}

	// Local VDF fallback path when Steam API is not configured
	localLast := time.Date(2026, 4, 1, 8, 0, 0, 0, time.UTC)
	cloud.ReadLocal = func(string) []steam.LocalAppEntry {
		return []steam.LocalAppEntry{
			{AppID: 620, PlaytimeMinutes: 500, LastPlayed: &localLast},
			{AppID: 220, PlaytimeMinutes: 35},
		}
	}
	localCloud, err := cloud.FetchCloudGames(context.Background(), domain.AppSettings{}, installed)
	if err != nil {
		t.Fatalf("local fallback FetchCloudGames failed: %v", err)
	}
	if len(localCloud) != 1 || localCloud[0].PlatformGameId != "220" {
		t.Fatalf("expected local uninstalled app 220, got %+v", localCloud)
	}
	mergedLocal := enricher.Enrich(context.Background(), domain.AppSettings{}, append(installed, localCloud...))
	if mergedLocal[0].PlaytimeMinutes != 500 {
		t.Errorf("expected local playtime 500 merged onto installed Portal 2, got %d", mergedLocal[0].PlaytimeMinutes)
	}
}

func TestXboxLaunchTargetResolver(t *testing.T) {
	client := xbox.NewCloudClient()
	client.CatalogBaseURL = "https://displaycatalog.test"
	client.HTTP = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"Products":[{"ProductId":"9NBLGGH5FVSK"}]}`)),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	}

	resolver := xbox.NewLaunchTargetResolver(client)
	game := domain.UnifiedGame{
		Platform:       domain.PlatformGamePass,
		PlatformGameId: "Microsoft.HaloInfinite_8wekyb3d8bbwe",
		IsInstalled:    false,
		LaunchSpec:     domain.ProtocolLaunch("ms-windows-store://pdp/?PFN=Microsoft.HaloInfinite_8wekyb3d8bbwe"),
	}

	spec, ok := resolver.ResolveLaunchTarget(context.Background(), game)
	if !ok {
		t.Fatalf("expected ResolveLaunchTarget to succeed")
	}
	if spec.Value != "msxbox://game/?productId=9NBLGGH5FVSK" {
		t.Errorf("unexpected resolved launch spec: %+v", spec)
	}
}

func TestBattleNetAccountGateway_CacheAndSettings(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "library-cache.json")
	gw := &battlenet.AccountGateway{CachePath: cacheFile}

	if gw.IsAuthenticated(domain.AppSettings{}) {
		t.Errorf("expected unauthenticated when no settings and no cache file")
	}
	bnetSettings := domain.DefaultAppSettings()
	bnetSettings.BattleNetDisplayName = "Player#1234"
	if !gw.IsAuthenticated(bnetSettings) {
		t.Errorf("expected authenticated when BattleNetDisplayName is set")
	}
	if err := os.WriteFile(cacheFile, []byte(`{"ownedGames":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !gw.IsAuthenticated(domain.AppSettings{}) {
		t.Errorf("expected authenticated when local Battle.net cache file exists")
	}
}

func TestCoverSources_IntegrationWithMetadataService(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 80, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 80; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: 180, B: 90, A: 255})
		}
	}
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	jpgBytes := jpgBuf.Bytes()

	// 1. Verify SteamLocalCoverSource hits with 0 HTTP requests
	dir := t.TempDir()
	steamDir := filepath.Join(dir, "Steam")
	localCover := filepath.Join(steamDir, "appcache", "librarycache", "620_library_600x900.jpg")
	if err := os.MkdirAll(filepath.Dir(localCover), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localCover, jpgBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	netCalls := 0
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			netCalls++
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
				Header:     make(http.Header),
				Request:    r,
			}, nil
		}),
	}

	sources := []application.CoverSource{
		&providers.SteamLocalCoverSource{SteamDir: steamDir},
		providers.NewCatalogURLCoverSource(),
		providers.NewSteamCDNCoverSource(),
		providers.NewBattleNetCoverSource(),
		providers.NewRiotCoverSource(),
		providers.NewRockstarCoverSource(),
		providers.NewSteamStoreAPICoverSource(httpClient),
	}

	meta := covers.NewMetadataServiceWithSources(nil, nil, filepath.Join(dir, "covers"), sources...)
	meta.HTTP = httpClient
	meta.Downloader = covers.NewSafeDownloader(httpClient)

	steamGame := domain.UnifiedGame{
		Id:             "steam:620",
		Platform:       domain.PlatformSteam,
		PlatformGameId: "620",
		Title:          "Portal 2",
	}
	saved, err := meta.EnsureCover(context.Background(), &steamGame)
	if err != nil || saved == "" {
		t.Fatalf("EnsureCover Steam local source failed: saved=%q err=%v", saved, err)
	}
	if netCalls != 0 {
		t.Errorf("expected 0 network calls for SteamLocalCoverSource, got %d", netCalls)
	}

	// 2. Verify RiotCoverSource resolves & downloads cleanly via MetadataService
	riotGame := domain.UnifiedGame{
		Id:             "riot:valorant",
		Platform:       domain.PlatformRiot,
		PlatformGameId: "valorant",
		Title:          "VALORANT",
	}
	riotSaved, err := meta.EnsureCover(context.Background(), &riotGame)
	if err != nil || riotSaved == "" {
		t.Fatalf("EnsureCover Riot source failed: saved=%q err=%v", riotSaved, err)
	}
	if netCalls != 1 {
		t.Errorf("expected exactly 1 network call for RiotCoverSource, got %d", netCalls)
	}
}
