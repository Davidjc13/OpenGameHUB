package console

import (
	"sort"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

type CategoryKind int

const (
	CategoryAll CategoryKind = iota
	CategoryInstalled
	CategoryFavorites
	CategoryPlatform
)

type Category struct {
	Kind     CategoryKind
	Platform domain.Platform
}

// BuildCategories creates the Console Mode category strip: All, Installed, Favorites,
// followed by every platform present in the library sorted alphabetically.
func BuildCategories(games []domain.UnifiedGame) []Category {
	cats := []Category{
		{Kind: CategoryAll},
		{Kind: CategoryInstalled},
		{Kind: CategoryFavorites},
	}

	seen := make(map[domain.Platform]struct{})
	var plats []domain.Platform
	addPlat := func(p domain.Platform) {
		if p == domain.PlatformUnknown {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		plats = append(plats, p)
	}

	for _, g := range games {
		addPlat(g.Platform)
		for _, alt := range g.AlternateListings {
			addPlat(alt.Platform)
		}
	}

	sort.Slice(plats, func(i, j int) bool {
		return strings.ToLower(plats[i].Label()) < strings.ToLower(plats[j].Label())
	})
	for _, p := range plats {
		cats = append(cats, Category{Kind: CategoryPlatform, Platform: p})
	}
	return cats
}

// FilterGames returns games matching category + title query, sorted by LastPlayed desc then Title asc.
func FilterGames(games []domain.UnifiedGame, cat Category, search string) []domain.UnifiedGame {
	q := strings.ToLower(strings.TrimSpace(search))
	out := make([]domain.UnifiedGame, 0, len(games))
	for _, g := range games {
		switch cat.Kind {
		case CategoryInstalled:
			if !g.IsInstalled {
				continue
			}
		case CategoryFavorites:
			if !g.IsFavorite {
				continue
			}
		case CategoryPlatform:
			if !matchesPlatform(g, cat.Platform) {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(g.Title), q) {
			continue
		}
		out = append(out, g)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.LastPlayed != nil && b.LastPlayed != nil && !a.LastPlayed.Equal(*b.LastPlayed) {
			return a.LastPlayed.After(*b.LastPlayed)
		}
		if a.LastPlayed != nil && b.LastPlayed == nil {
			return true
		}
		if a.LastPlayed == nil && b.LastPlayed != nil {
			return false
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	})
	return out
}

func matchesPlatform(g domain.UnifiedGame, p domain.Platform) bool {
	if g.Platform == p {
		return true
	}
	for _, alt := range g.AlternateListings {
		if alt.Platform == p {
			return true
		}
	}
	return false
}
