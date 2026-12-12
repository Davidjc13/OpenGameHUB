package library

import "github.com/Davidjc13/OpenGameHUB/internal/domain"

func NormalizeTitle(title string) string        { return domain.NormalizeTitle(title) }
func NormalizeInstallPath(path string) string   { return domain.NormalizeInstallPath(path) }
func IsExcluded(g domain.UnifiedGame) bool      { return domain.IsExcluded(g) }
