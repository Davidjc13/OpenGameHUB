package library

import (
	"sort"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// GroupByTitle mirrors C# GameLibraryGrouper.GroupByTitle:
// merges copies of the same game across different platforms into AlternateListings,
// leaving PlatformCustom untouched and collapsing same-platform duplicates defensively first.
func GroupByTitle(games []domain.UnifiedGame) []domain.UnifiedGame {
	if len(games) == 0 {
		return nil
	}
	games = ConsolidatePlatformDuplicates(games)

	titleGroups := make(map[string][]domain.UnifiedGame)
	for _, g := range games {
		if g.Platform == domain.PlatformCustom {
			continue
		}
		k := strings.ToLower(domain.NormalizeTitle(g.Title))
		titleGroups[k] = append(titleGroups[k], g)
	}

	groupedPrimaries := make(map[string]domain.UnifiedGame)
	consumedIDs := make(map[string]struct{})

	for titleKey, members := range titleGroups {
		platforms := make(map[domain.Platform]struct{}, len(members))
		for _, m := range members {
			platforms[m.Platform] = struct{}{}
		}
		if len(platforms) <= 1 {
			continue
		}

		primary := PickPreferred(members)
		var alts []domain.UnifiedGame
		for _, m := range members {
			consumedIDs[m.Id] = struct{}{}
			if !strings.EqualFold(m.Id, primary.Id) {
				alts = append(alts, m)
			}
		}
		sort.SliceStable(alts, func(i, j int) bool {
			return strings.ToLower(alts[i].Platform.Label()) < strings.ToLower(alts[j].Platform.Label())
		})
		if strings.TrimSpace(primary.CoverPath) == "" {
			for _, alt := range alts {
				if strings.TrimSpace(alt.CoverPath) != "" {
					primary.CoverPath = alt.CoverPath
					break
				}
			}
		}
		primary.AlternateListings = alts
		groupedPrimaries[titleKey] = primary
	}

	result := make([]domain.UnifiedGame, 0, len(games)-len(consumedIDs)+len(groupedPrimaries))
	for _, g := range games {
		if _, consumed := consumedIDs[g.Id]; consumed {
			k := strings.ToLower(domain.NormalizeTitle(g.Title))
			if primary, ok := groupedPrimaries[k]; ok && strings.EqualFold(primary.Id, g.Id) {
				result = append(result, primary)
				delete(groupedPrimaries, k)
			}
			continue
		}
		result = append(result, g)
	}

	sort.SliceStable(result, func(i, j int) bool {
		return strings.ToLower(result[i].Title) < strings.ToLower(result[j].Title)
	})
	return result
}

// UninstalledInstallTargets returns all uninstalled install targets for a game
// in order: [primary (if !IsInstalled), alts where !IsInstalled].
// Mirrors Avalonia GameItemViewModel.GetUninstalledInstallTargets().
func UninstalledInstallTargets(game domain.UnifiedGame) []domain.UnifiedGame {
	var targets []domain.UnifiedGame
	if !game.IsInstalled {
		targets = append(targets, game)
	}
	for _, alt := range game.AlternateListings {
		if !alt.IsInstalled {
			targets = append(targets, alt)
		}
	}
	return targets
}
