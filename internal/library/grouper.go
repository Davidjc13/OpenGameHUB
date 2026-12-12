package library

import (
	"sort"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// GroupByTitle mirrors C# GameLibraryGrouper.GroupByTitle:
// merges copies of the same game across different platforms into AlternateListings,
// leaving PlatformCustom and same-platform duplicates untouched.
func GroupByTitle(games []domain.UnifiedGame) []domain.UnifiedGame {
	if len(games) == 0 {
		return nil
	}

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
