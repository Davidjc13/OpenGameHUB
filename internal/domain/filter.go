package domain

import (
	"sort"
	"strings"
)

// FilterOptions configures the pure library filter & sort pipeline.
type FilterOptions struct {
	ViewKind          LibraryViewKind
	Platform          *Platform
	MatchAlternates   bool
	SearchText        string
	Sort              SortOption
	CollectionGameIDs map[string]struct{}
}

// ApplyFilterPipeline filters and stably sorts games according to opts.
func ApplyFilterPipeline(games []UnifiedGame, opts FilterOptions) []UnifiedGame {
	query := strings.ToLower(strings.TrimSpace(opts.SearchText))
	filtered := make([]UnifiedGame, 0, len(games))

	for _, g := range games {
		if opts.Platform != nil && !matchesPlatformFilter(g, *opts.Platform, opts.MatchAlternates) {
			continue
		}

		switch opts.ViewKind {
		case ViewFavorites:
			if !g.IsFavorite {
				continue
			}
		case ViewInstalled:
			if !g.IsInstalled {
				continue
			}
		case ViewUserCollection:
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
		case SortLastPlayedDesc:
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
		case SortTitleDesc:
			return strings.ToLower(a.Title) > strings.ToLower(b.Title)
		case SortPlatform:
			if a.Platform != b.Platform {
				return a.Platform < b.Platform
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case SortInstalledFirst:
			if a.IsInstalled != b.IsInstalled {
				return a.IsInstalled
			}
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case SortPlaytimeDesc:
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

// ResolveDefaultSort selects SortLastPlayedDesc if any game has been played, else SortTitleAsc.
func ResolveDefaultSort(games []UnifiedGame) SortOption {
	for _, g := range games {
		if g.LastPlayed != nil {
			return SortLastPlayedDesc
		}
	}
	return SortTitleAsc
}

func matchesPlatformFilter(g UnifiedGame, want Platform, includeAlternates bool) bool {
	if g.Platform == want {
		return true
	}
	if !includeAlternates {
		return false
	}
	for _, alt := range g.AlternateListings {
		if alt.Platform == want {
			return true
		}
	}
	return false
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
