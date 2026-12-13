package storage

import (
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// GameRepositoryAdapter wraps *GameDatabase to satisfy application.GameRepository,
// application.CoverPathStore, and application.CollectionRepository while keeping
// legacy *GameDatabase method signatures intact for callers pending Wave 2/3 migration.
type GameRepositoryAdapter struct {
	*GameDatabase
}

func NewGameRepositoryAdapter(db *GameDatabase) *GameRepositoryAdapter {
	return &GameRepositoryAdapter{GameDatabase: db}
}

func (a *GameRepositoryAdapter) SyncScannedGames(games []domain.UnifiedGame) error {
	return a.GameDatabase.SyncScannedGames(games, domain.NormalizeTitle)
}

func (a *GameRepositoryAdapter) DeleteGame(gameID string) error {
	_, err := a.GameDatabase.DeleteGame(gameID)
	return err
}

func (a *GameRepositoryAdapter) SetCustomCover(gameID, coverPath string) error {
	return a.GameDatabase.SetCustomCoverPath(gameID, coverPath)
}
