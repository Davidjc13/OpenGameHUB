package storage

import "github.com/Davidjc13/OpenGameHUB/internal/application"

// Compile-time port conformance checks.
var (
	_ application.GameRepository       = (*GameRepositoryAdapter)(nil)
	_ application.CoverPathStore       = (*GameRepositoryAdapter)(nil)
	_ application.CollectionRepository = (*GameRepositoryAdapter)(nil)
	_ application.CollectionRepository = (*GameDatabase)(nil)
	_ application.SettingsStore        = (*SettingsService)(nil)
	_ application.SettingsReader       = (*SettingsService)(nil)
)
