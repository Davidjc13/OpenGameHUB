package application_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// --- In-memory test doubles implementing segregated application ports ---

type fakeGameRepo struct {
	games           map[string]domain.UnifiedGame
	lastLaunched    map[string]time.Time
	playtimeAdded   map[string]int
	memoryReleased  int
	clearedAllCount int
}

func newFakeGameRepo(initial ...domain.UnifiedGame) *fakeGameRepo {
	m := make(map[string]domain.UnifiedGame, len(initial))
	for _, g := range initial {
		m[g.Id] = g
	}
	return &fakeGameRepo{
		games:         m,
		lastLaunched:  make(map[string]time.Time),
		playtimeAdded: make(map[string]int),
	}
}

func (f *fakeGameRepo) GetAllGames() ([]domain.UnifiedGame, error) {
	out := make([]domain.UnifiedGame, 0, len(f.games))
	for _, g := range f.games {
		out = append(out, g)
	}
	return out, nil
}

func (f *fakeGameRepo) SyncScannedGames(games []domain.UnifiedGame) error {
	next := make(map[string]domain.UnifiedGame, len(games))
	for _, g := range games {
		// Strip transient CatalogCoverUrl as SQLite would
		g.CatalogCoverUrl = ""
		next[g.Id] = g
	}
	f.games = next
	return nil
}

func (f *fakeGameRepo) UpsertGame(game domain.UnifiedGame) error {
	f.games[game.Id] = game
	return nil
}

func (f *fakeGameRepo) DeleteGame(gameID string) error {
	delete(f.games, gameID)
	return nil
}

func (f *fakeGameRepo) SetFavorite(gameID string, isFavorite bool) error {
	g := f.games[gameID]
	g.IsFavorite = isFavorite
	f.games[gameID] = g
	return nil
}

func (f *fakeGameRepo) RecordLauncherLaunch(gameID string, when time.Time) error {
	f.lastLaunched[gameID] = when
	return nil
}

func (f *fakeGameRepo) AddPlaytimeMinutes(gameID string, minutes int) error {
	f.playtimeAdded[gameID] += minutes
	return nil
}

func (f *fakeGameRepo) ClearAllGames() error {
	f.games = make(map[string]domain.UnifiedGame)
	f.clearedAllCount++
	return nil
}

func (f *fakeGameRepo) UpdateCoverPath(gameID, coverPath string) error {
	g := f.games[gameID]
	g.CoverPath = coverPath
	f.games[gameID] = g
	return nil
}

func (f *fakeGameRepo) SetCustomCover(gameID, coverPath string) error {
	g := f.games[gameID]
	g.CoverPath = coverPath
	g.HasCustomCover = true
	f.games[gameID] = g
	return nil
}

func (f *fakeGameRepo) ResetCustomCover(gameID string) error {
	g := f.games[gameID]
	g.CoverPath = ""
	g.HasCustomCover = false
	f.games[gameID] = g
	return nil
}

func (f *fakeGameRepo) ReleaseUnusedMemory() { f.memoryReleased++ }

type fakeSettingsStore struct {
	cur          domain.AppSettings
	savedCount   int
	exportedPath string
	resetCount   int
}

func (f *fakeSettingsStore) Current() domain.AppSettings { return f.cur }
func (f *fakeSettingsStore) Save(s domain.AppSettings) error {
	f.cur = s
	f.savedCount++
	return nil
}
func (f *fakeSettingsStore) ExportPreferences(path string) error {
	f.exportedPath = path
	return nil
}
func (f *fakeSettingsStore) ImportPreferences(_ string) (domain.AppSettings, error) {
	imported := f.cur
	imported.Language = "es"
	f.cur = imported
	return imported, nil
}
func (f *fakeSettingsStore) ResetAll() error {
	f.cur = domain.DefaultAppSettings()
	f.resetCount++
	return nil
}

type fakeScanner struct {
	plat  domain.Platform
	games []domain.UnifiedGame
	err   error
}

func (s fakeScanner) Platform() domain.Platform { return s.plat }
func (s fakeScanner) ScanInstalled(context.Context) ([]domain.UnifiedGame, error) {
	return s.games, s.err
}

type fakeCloudProvider struct {
	plat      domain.Platform
	available bool
	games     []domain.UnifiedGame
	err       error
}

func (p fakeCloudProvider) Platform() domain.Platform           { return p.plat }
func (p fakeCloudProvider) IsAvailable(domain.AppSettings) bool { return p.available }
func (p fakeCloudProvider) FetchCloudGames(context.Context, domain.AppSettings, []domain.UnifiedGame) ([]domain.UnifiedGame, error) {
	return p.games, p.err
}

type fakeEnricher struct{}

func (fakeEnricher) Enrich(_ context.Context, _ domain.AppSettings, games []domain.UnifiedGame) []domain.UnifiedGame {
	for i := range games {
		if games[i].Platform == domain.PlatformSteam && games[i].CatalogCoverUrl == "" {
			games[i].CatalogCoverUrl = "https://cdn.example/steam/" + games[i].PlatformGameId + ".jpg"
		}
	}
	return games
}

type fakeLaunchResolver struct {
	plat domain.Platform
	spec domain.LaunchSpec
}

func (r fakeLaunchResolver) Platform() domain.Platform { return r.plat }
func (r fakeLaunchResolver) ResolveLaunchTarget(context.Context, domain.UnifiedGame) (domain.LaunchSpec, bool) {
	return r.spec, true
}

type fakeLauncher struct {
	launched []domain.UnifiedGame
	urls     []string
}

func (l *fakeLauncher) Launch(g domain.UnifiedGame) error {
	l.launched = append(l.launched, g)
	return nil
}
func (l *fakeLauncher) OpenFolder(string) error { return nil }
func (l *fakeLauncher) OpenURL(rawURL string) error {
	l.urls = append(l.urls, rawURL)
	return nil
}
func (l *fakeLauncher) OpenLogsFolder() error { return nil }

type fakeProcessMonitor struct {
	dur  time.Duration
	tick bool
}

func (m fakeProcessMonitor) MonitorSession(_ context.Context, _ domain.UnifiedGame, onTick func(int)) (time.Duration, error) {
	if m.tick && onTick != nil {
		onTick(0)
		onTick(int(m.dur.Minutes()))
	}
	return m.dur, nil
}

type fakePresence struct {
	playingTitle string
	playingAppID string
	cleared      int
}

func (p *fakePresence) SetPlaying(title, appID string) {
	p.playingTitle = title
	p.playingAppID = appID
}
func (p *fakePresence) SetActivity(string, string, string) {}
func (p *fakePresence) Clear()                             { p.cleared++ }
func (p *fakePresence) Close()                             {}

type fakeMemory struct{ trimmed int }

func (m *fakeMemory) CaptureSnapshot() application.MemorySnapshot {
	return application.MemorySnapshot{WorkingSetBytes: 42}
}
func (m *fakeMemory) TrimWorkingSet() { m.trimmed++ }

type fakeIdleCloser struct{ closed int }

func (c *fakeIdleCloser) CloseIdleConnections() { c.closed++ }

type fakeCoverService struct{ cleared int }

func (c *fakeCoverService) ReconcileCachedCovers([]domain.UnifiedGame) int { return 0 }
func (c *fakeCoverService) EnsureCover(context.Context, *domain.UnifiedGame) (string, error) {
	return "", nil
}
func (c *fakeCoverService) EnrichCovers(context.Context, []domain.UnifiedGame, int, func(int, int)) int {
	return 0
}
func (c *fakeCoverService) SetCustomCover(*domain.UnifiedGame, string) error { return nil }
func (c *fakeCoverService) ResetCustomCover(context.Context, *domain.UnifiedGame) (string, error) {
	return "", nil
}
func (c *fakeCoverService) CachePathFor(id string) string { return id + ".jpg" }
func (c *fakeCoverService) ClearCache() error {
	c.cleared++
	return nil
}

// --- Tests ---

func TestLibraryUseCase_RefreshLaunchAndTrack(t *testing.T) {
	t.Setenv("OPENGAMEHUB_NO_POST_SYNC_TRIM", "0")
	t.Setenv("OPENGAMEHUB_NO_POST_SYNC_IDLE", "0")

	repo := newFakeGameRepo(
		domain.UnifiedGame{Id: "custom:1", Platform: domain.PlatformCustom, Title: "My Custom", IsInstalled: true},
		domain.UnifiedGame{Id: "epic:legendary:AlanWake2", Platform: domain.PlatformEpic, Title: "Alan Wake 2"},
	)
	settings := &fakeSettingsStore{cur: domain.AppSettings{
		AppSettingsDocument: domain.AppSettingsDocument{DiscordApplicationId: "123456789012345678"},
	}}
	launcher := &fakeLauncher{}
	presence := &fakePresence{}
	mem := &fakeMemory{}
	closer := &fakeIdleCloser{}
	covers := &fakeCoverService{}

	uc := application.NewLibraryUseCase(application.LibraryDeps{
		Games:    repo,
		Settings: settings,
		Covers:   covers,
		Scanners: []application.InstalledScanner{
			fakeScanner{plat: domain.PlatformSteam, games: []domain.UnifiedGame{
				{Id: "steam:620", Platform: domain.PlatformSteam, PlatformGameId: "620", Title: "Portal 2", IsInstalled: true},
			}},
		},
		CloudProviders: []application.CloudLibraryProvider{
			fakeCloudProvider{plat: domain.PlatformEpic, available: true, err: errors.New("offline")},
		},
		Enrichers: []application.PostScanEnricher{fakeEnricher{}},
		LaunchResolvers: []application.LaunchTargetResolver{
			fakeLaunchResolver{plat: domain.PlatformGamePass, spec: domain.ProtocolLaunch("msxbox://game/?productId=BIGID")},
		},
		Launcher:       launcher,
		ProcessMonitor: fakeProcessMonitor{dur: 12 * time.Minute, tick: true},
		Presence:       presence,
		Memory:         mem,
		IdleClosers:    []application.IdleConnectionCloser{closer},
	})

	games, stats, err := uc.RefreshLibrary(context.Background())
	if err != nil {
		t.Fatalf("RefreshLibrary failed: %v", err)
	}
	if stats.TotalGames != 3 || stats.InstalledGames != 2 || stats.CloudGames != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if len(stats.PlatformFailures) != 1 {
		t.Fatalf("expected 1 isolated cloud failure, got %v", stats.PlatformFailures)
	}
	if closer.closed != 1 || repo.memoryReleased != 1 || mem.trimmed != 1 {
		t.Errorf("expected post-sync memory release hooks invoked, got closer=%d repo=%d mem=%d", closer.closed, repo.memoryReleased, mem.trimmed)
	}

	foundSteamURL := false
	for _, g := range games {
		if g.Id == "steam:620" && g.CatalogCoverUrl == "https://cdn.example/steam/620.jpg" {
			foundSteamURL = true
		}
	}
	if !foundSteamURL {
		t.Errorf("expected transient CatalogCoverUrl restored for coverless steam:620")
	}

	// Launch uninstalled Game Pass entry -> LaunchTargetResolver should upgrade spec
	gp := domain.UnifiedGame{
		Id:             "gamepass:catalog:halo",
		Platform:       domain.PlatformGamePass,
		PlatformGameId: "PFN_HALO",
		Title:          "Halo",
		IsInstalled:    false,
		LaunchSpec:     domain.ProtocolLaunch("ms-windows-store://pdp/?PFN=PFN_HALO"),
	}
	if err := uc.LaunchAndRecord(context.Background(), gp); err != nil {
		t.Fatalf("LaunchAndRecord failed: %v", err)
	}
	if len(launcher.launched) != 1 || launcher.launched[0].LaunchSpec.Value != "msxbox://game/?productId=BIGID" {
		t.Fatalf("expected resolved Game Pass LaunchSpec, got %+v", launcher.launched)
	}

	// Track play session -> Discord presence + playtime minutes persisted
	res, err := uc.TrackPlaySession(context.Background(), domain.UnifiedGame{Id: "steam:620", Title: "Portal 2", IsInstalled: true})
	if err != nil {
		t.Fatalf("TrackPlaySession failed: %v", err)
	}
	if res.ElapsedMinutes != 12 || repo.playtimeAdded["steam:620"] != 12 {
		t.Errorf("expected 12 playtime minutes persisted, got res=%+v added=%d", res, repo.playtimeAdded["steam:620"])
	}
	if presence.playingTitle != "Portal 2" || presence.cleared != 1 {
		t.Errorf("expected Discord presence published and cleared, got %+v", presence)
	}

	if err := uc.ClearDatabase(); err != nil || repo.clearedAllCount != 1 {
		t.Errorf("ClearDatabase failed: err=%v count=%d", err, repo.clearedAllCount)
	}
	if err := uc.ClearCoverCache(); err != nil || covers.cleared != 1 {
		t.Errorf("ClearCoverCache failed: err=%v count=%d", err, covers.cleared)
	}
}

type fakeCollectionRepo struct {
	cols        map[string]domain.UserCollection
	memberships map[string]map[string]bool
}

func (f *fakeCollectionRepo) GetAllCollections() ([]domain.UserCollection, error) {
	out := make([]domain.UserCollection, 0, len(f.cols))
	for _, c := range f.cols {
		out = append(out, c)
	}
	return out, nil
}
func (f *fakeCollectionRepo) CreateCollection(name string) (domain.UserCollection, error) {
	c := domain.UserCollection{Id: "col-1", Name: name}
	f.cols[c.Id] = c
	return c, nil
}
func (f *fakeCollectionRepo) RenameCollection(id, newName string) error {
	c := f.cols[id]
	c.Name = newName
	f.cols[id] = c
	return nil
}
func (f *fakeCollectionRepo) DeleteCollection(id string) error {
	delete(f.cols, id)
	return nil
}
func (f *fakeCollectionRepo) GetAllCollectionMemberships() (map[string][]string, error) {
	out := make(map[string][]string)
	for gid, set := range f.memberships {
		for cid, ok := range set {
			if ok {
				out[gid] = append(out[gid], cid)
			}
		}
	}
	return out, nil
}
func (f *fakeCollectionRepo) SetGameInCollection(gameID, collectionID string, member bool) error {
	if f.memberships[gameID] == nil {
		f.memberships[gameID] = make(map[string]bool)
	}
	f.memberships[gameID][collectionID] = member
	return nil
}

func TestCollectionAndCustomGameUseCases(t *testing.T) {
	colRepo := &fakeCollectionRepo{
		cols:        make(map[string]domain.UserCollection),
		memberships: make(map[string]map[string]bool),
	}
	colUC := application.NewCollectionUseCase(colRepo)

	if _, err := colUC.Create("   "); !errors.Is(err, application.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for blank collection name, got %v", err)
	}
	created, err := colUC.Create("  RPGs ")
	if err != nil || created.Name != "RPGs" {
		t.Fatalf("Create failed: %+v err=%v", created, err)
	}
	if err := colUC.SetMembership("steam:620", created.Id, true); err != nil {
		t.Fatal(err)
	}
	set, err := colUC.MembershipSet()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := set["steam:620"][created.Id]; !ok {
		t.Errorf("expected steam:620 in collection %s", created.Id)
	}

	// Custom game use case with shortcut resolution
	dir := t.TempDir()
	realExe := filepath.Join(dir, "Game.exe")
	_ = os.WriteFile(realExe, []byte("MZ"), 0o600)

	gameRepo := newFakeGameRepo()
	customUC := application.NewCustomGameUseCase(gameRepo, fakeProgramScanner{resolved: realExe})
	added, err := customUC.AddCustomGame("", filepath.Join(dir, "Cool Game.lnk"))
	if err != nil {
		t.Fatalf("AddCustomGame with .lnk failed: %v", err)
	}
	if added.Title != "Cool Game" || added.Platform != domain.PlatformCustom {
		t.Errorf("unexpected custom game: %+v", added)
	}
	if err := customUC.DeleteCustomGame(added.Id); err != nil {
		t.Fatal(err)
	}
	if len(gameRepo.games) != 0 {
		t.Errorf("expected custom game deleted")
	}
}

type fakeProgramScanner struct{ resolved string }

func (f fakeProgramScanner) ScanInstalledPrograms() []application.InstalledProgram { return nil }
func (f fakeProgramScanner) ResolveShortcut(string) (string, error)                { return f.resolved, nil }

type fakeAuthHost struct {
	res *application.AuthHostResult
	err error
}

func (f fakeAuthHost) RunIsolatedAuth(context.Context, string, string, string, string) (*application.AuthHostResult, error) {
	return f.res, f.err
}
func (f fakeAuthHost) CleanupOrphanedProfiles() {}

type fakeXboxGW struct {
	authed   bool
	gamertag string
}

func (g *fakeXboxGW) IsAuthenticated() bool { return g.authed }
func (g *fakeXboxGW) CreateOAuthSession() (application.OAuthSession, error) {
	return application.OAuthSession{AuthorizeURL: "https://login.live.com/auth", State: "st", CodeVerifier: "ver"}, nil
}
func (g *fakeXboxGW) CompleteLogin(context.Context, string, string) (string, error) {
	g.authed = true
	return g.gamertag, nil
}
func (g *fakeXboxGW) Logout(context.Context) error {
	g.authed = false
	return nil
}

type fakeSteamGW struct{ owned int }

func (g fakeSteamGW) AuthorizeURL() string { return "https://steamcommunity.com/dev/apikey" }
func (g fakeSteamGW) DetectLocalAccount() *application.SteamLocalAccount {
	return &application.SteamLocalAccount{SteamID64: "76561198000000001", PersonaName: "Player1"}
}
func (g fakeSteamGW) VerifyCredentials(context.Context, string, string) (int, error) {
	return g.owned, nil
}

func TestAuthSettingsAndUpdateUseCases(t *testing.T) {
	settingsStore := &fakeSettingsStore{cur: domain.DefaultAppSettings()}
	launcher := &fakeLauncher{}
	xboxGW := &fakeXboxGW{gamertag: "Chief117"}

	authUC := application.NewAuthUseCase(application.AuthDeps{
		Settings: settingsStore,
		AuthHost: fakeAuthHost{res: &application.AuthHostResult{Ok: true, Code: "XBOX_CODE"}},
		Launcher: launcher,
		Xbox:     xboxGW,
		Steam:    fakeSteamGW{owned: 85},
	})

	outcome, err := authUC.ConnectXbox(context.Background())
	if err != nil || !outcome.Connected || outcome.DisplayName != "Chief117" {
		t.Fatalf("ConnectXbox unexpected: %+v err=%v", outcome, err)
	}
	if settingsStore.cur.XboxGamertag != "Chief117" {
		t.Errorf("expected XboxGamertag saved to settings")
	}

	owned, err := authUC.TestAndSaveSteam(context.Background(), "KEY", "76561198000000001")
	if err != nil || owned != 85 || !settingsStore.cur.IsSteamApiConfigured() {
		t.Fatalf("TestAndSaveSteam failed: owned=%d err=%v", owned, err)
	}

	statuses := authUC.AccountStatuses()
	if !statuses.Xbox.Connected || !statuses.Steam.Connected {
		t.Errorf("expected Xbox and Steam connected in statuses: %+v", statuses)
	}

	if err := authUC.DisconnectXbox(context.Background()); err != nil || settingsStore.cur.XboxGamertag != "" {
		t.Errorf("DisconnectXbox failed: err=%v tag=%q", err, settingsStore.cur.XboxGamertag)
	}

	// SettingsUseCase
	settingsUC := application.NewSettingsUseCase(settingsStore)
	if err := settingsUC.ExportPreferences("prefs.json"); err != nil || settingsStore.exportedPath != "prefs.json" {
		t.Fatalf("ExportPreferences failed: %v", err)
	}
	imported, err := settingsUC.ImportPreferences("prefs.json")
	if err != nil || imported.Language != "es" {
		t.Fatalf("ImportPreferences failed: %+v err=%v", imported, err)
	}

	// UpdateUseCase: opens fallback URL when checksum is missing
	updUC := application.NewUpdateUseCase(fakeUpdateSvc{installErr: application.ErrNoChecksum}, launcher, nil)
	rel := &application.ReleaseInfo{TagName: "1.0.0", HTMLURL: "https://github.com/Davidjc13/OpenGameHUB/releases/tag/1.0.0"}
	if err := updUC.InstallUpdate(context.Background(), rel, nil); !errors.Is(err, application.ErrNoChecksum) {
		t.Fatalf("expected ErrNoChecksum, got %v", err)
	}
	if len(launcher.urls) != 1 || launcher.urls[0] != rel.HTMLURL {
		t.Errorf("expected fallback release URL opened, got %v", launcher.urls)
	}
}

type fakeUpdateSvc struct {
	latest     *application.ReleaseInfo
	installErr error
}

func (f fakeUpdateSvc) CheckLatest(context.Context, string) (*application.ReleaseInfo, error) {
	return f.latest, nil
}
func (f fakeUpdateSvc) DownloadAndInstall(context.Context, *application.ReleaseInfo, func(int64, int64)) error {
	return f.installErr
}

func TestLibraryUseCase_LoadCachedGamesConsolidatesLegacyDuplicates(t *testing.T) {
	newer := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := newFakeGameRepo(
		domain.UnifiedGame{
			Id:              "steam:path:abc123",
			Platform:        domain.PlatformSteam,
			PlatformGameId:  "753640",
			Title:           "Resident Evil 2",
			IsInstalled:     true,
			PlaytimeMinutes: 10,
		},
		domain.UnifiedGame{
			Id:              "steam:753640",
			Platform:        domain.PlatformSteam,
			PlatformGameId:  "753640",
			Title:           "Resident Evil 2",
			IsInstalled:     false,
			CoverPath:       `C:\Covers\re2.jpg`,
			PlaytimeMinutes: 180,
			LastPlayed:      &newer,
			IsFavorite:      true,
		},
	)

	uc := application.NewLibraryUseCase(application.LibraryDeps{Games: repo})
	games, err := uc.LoadCachedGames()
	if err != nil {
		t.Fatalf("LoadCachedGames failed: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("expected 1 consolidated game, got %d (%+v)", len(games), games)
	}
	if games[0].Id != "steam:path:abc123" || !games[0].IsInstalled || !games[0].IsFavorite || games[0].PlaytimeMinutes != 180 || games[0].CoverPath != `C:\Covers\re2.jpg` {
		t.Errorf("unexpected consolidated game: %+v", games[0])
	}
}
