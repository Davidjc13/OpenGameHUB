package main

import (
	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/auth"
	"github.com/Davidjc13/OpenGameHUB/internal/covers"
	"github.com/Davidjc13/OpenGameHUB/internal/launcher"
	"github.com/Davidjc13/OpenGameHUB/internal/logging"
	"github.com/Davidjc13/OpenGameHUB/internal/media"
	"github.com/Davidjc13/OpenGameHUB/internal/providers"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/updates"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// wireAppServices is the Composition Root for the OpenGameHUB desktop/console application.
// It constructs all concrete infrastructure adapters, binds them to segregated application ports,
// and returns the unified *application.AppServices facade plus a cleanup function.
func wireAppServices(dbPath string) (*application.AppServices, func(), error) {
	db, err := storage.OpenGameDatabase(dbPath)
	if err != nil {
		return nil, nil, err
	}

	repo := storage.NewGameRepositoryAdapter(db)
	settingsStore := storage.NewSettingsService("", "")
	settingsStore.AttachDatabase(db)

	reg := providers.NewDefaultRegistry()
	coverSvc := covers.NewMetadataServiceWithSources(
		repo,
		settingsStore,
		storage.CoversDir(),
		reg.CoverSources()...,
	)

	idleClosers := append(reg.IdleClosers(), coverSvc)

	gameLauncher := launcher.NewLauncher()
	procMonitor := launcher.NewProcessMonitor(nil, nil, 0)
	progScanner := launcher.NewProgramScanner()

	authRunner := auth.NewHostRunner()
	updater := updates.NewUpdaterAdapter(nil)
	dialogs := winapi.NewDialogAdapter()
	memoryMon := winapi.NewMemoryAdapter()
	presence := winapi.NewPresenceAdapter(winapi.NewDiscordIPC())
	themeDetector := winapi.NewThemeAdapter()
	mediaCtrl := media.NewMediaAdapter(media.NewController(nil, nil, nil))
	logger := logging.NewLoggerAdapter(nil)

	libraryUC := application.NewLibraryUseCase(application.LibraryDeps{
		Games:           repo,
		Settings:        settingsStore,
		Covers:          coverSvc,
		Scanners:        reg.InstalledScanners(),
		CloudProviders:  reg.CloudProviders(),
		Enrichers:       reg.Enrichers(),
		LaunchResolvers: reg.LaunchResolvers(),
		Launcher:        gameLauncher,
		ProcessMonitor:  procMonitor,
		Presence:        presence,
		Memory:          memoryMon,
		IdleClosers:     idleClosers,
		Logger:          logger,
	})

	collectionsUC := application.NewCollectionUseCase(repo)
	customGamesUC := application.NewCustomGameUseCase(repo, progScanner)
	authUC := application.NewAuthUseCase(application.AuthDeps{
		Settings:  settingsStore,
		AuthHost:  authRunner,
		Launcher:  gameLauncher,
		Xbox:      reg.XboxGateway,
		Epic:      reg.EpicGateway,
		Steam:     reg.SteamGateway,
		BattleNet: reg.BattleNetGateway,
	})
	settingsUC := application.NewSettingsUseCase(settingsStore)
	updatesUC := application.NewUpdateUseCase(updater, gameLauncher, logger)

	services := &application.AppServices{
		Library:       libraryUC,
		Collections:   collectionsUC,
		CustomGames:   customGamesUC,
		Auth:          authUC,
		Settings:      settingsUC,
		Updates:       updatesUC,
		Dialogs:       dialogs,
		Presence:      presence,
		Memory:        memoryMon,
		Media:         mediaCtrl,
		Launcher:      gameLauncher,
		ThemeDetector: themeDetector,
		Logger:        logger,
	}

	cleanup := func() {
		presence.Close()
		_ = db.Close()
	}

	return services, cleanup, nil
}
