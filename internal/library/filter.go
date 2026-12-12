package library

import (
	"sort"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type FilterOptions struct {
	ViewKind          domain.LibraryViewKind
	Platform          *domain.Platform
	SearchText        string
	Sort              domain.SortOption
	CollectionGameIDs map[string]struct{}
}

// ApplyFilterPipeline mirrors C# LibraryFilterPipeline.Apply.
func ApplyFilterPipeline(games []domain.UnifiedGame, opts FilterOptions) []domain.UnifiedGame {
	query := strings.ToLower(strings.TrimSpace(opts.SearchText))
	filtered := make([]domain.UnifiedGame, 0, len(games))

	for _, g := range games {
		if opts.Platform != nil && g.Platform != *opts.Platform {
			continue
		}

		switch opts.ViewKind {
		case domain.ViewFavorites:
			if !g.IsFavorite {
				continue
			}
		case domain.ViewInstalled:
			if !g.IsInstalled {
				continue
			}
		case domain.ViewUserCollection:
			if opts.CollectionGameIDs != nil {
				if _, ok := opts.CollectionGameIDs[g.Id]; !ok {
					continue
				}
			}
		}

		if query != "" && !matchesTitle(g.Title, query) {
			continue
		}

		filtered = append(filtered, g)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		switch opts.Sort {
		case domain.SortLastPlayedDesc:
			if a.LastPlayed != nil && b.LastPlayed == nil {
				return true
			}
			if a.LastPlayed == nil && b.LastPlayed != nil {
				return false
			}
			if a.LastPlayed != nil && b.LastPlayed != nil && !a.LastPlayed.Equal(*b.LastPlayed) {
				return a.LastPlayed.After(*b.LastPlayed)
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case domain.SortTitleDesc:
			return strings.ToLower(a.Title) > strings.ToLower(b.Title)
		case domain.SortPlatform:
			if a.Platform != b.Platform {
				return a.Platform < b.Platform
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case domain.SortInstalledFirst:
			if a.IsInstalled != b.IsInstalled {
				return a.IsInstalled
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case domain.SortPlaytimeDesc:
			if a.PlaytimeMinutes != b.PlaytimeMinutes {
				return a.PlaytimeMinutes > b.PlaytimeMinutes
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		default: // SortTitleAsc
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		}
	})

	return filtered
}

func ResolveDefaultSort(games []domain.UnifiedGame) domain.SortOption {
	for _, g := range games {
		if g.LastPlayed != nil {
			return domain.SortLastPlayedDesc
		}
	}
	return domain.SortTitleAsc
}

func matchesTitle(title, lowerQuery string) bool {
	lowerTitle := strings.ToLower(title)
	for _, token := range strings.Fields(lowerQuery) {
		if !strings.Contains(lowerTitle, token) {
			return false
		}
	}
	return true
}
