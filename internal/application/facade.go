package application

// AppServices bundles all application use cases and UI-facing infrastructure ports
// for clean dependency injection into the presentation layer (internal/ui).
type AppServices struct {
	Library     *LibraryUseCase
	Collections *CollectionUseCase
	CustomGames *CustomGameUseCase
	Auth        *AuthUseCase
	Settings    *SettingsUseCase
	Updates     *UpdateUseCase

	Dialogs       FileDialogService
	Presence      PresenceClient
	Memory        MemoryMonitor
	Media         MediaController
	Launcher      GameLauncher
	ThemeDetector SystemThemeDetector
	Logger        Logger
}
