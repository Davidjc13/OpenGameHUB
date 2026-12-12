package library

import (
	"sort"
	"strings"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// Deduplicate mirrors C# GameLibraryMerger.Deduplicate:
// 1. Groups games sharing the same existing normalized install path.
// 2. Groups remaining games by catalog ID or normalized title.
// 3. Picks preferred entry (installed > platform priority > lexicographical ID).
func Deduplicate(games []domain.UnifiedGame) []domain.UnifiedGame {
	pathGroups := make(map[string][]domain.UnifiedGame)
	var pathOrder []string
	var withoutPath []domain.UnifiedGame

	for _, g := range games {
		norm := NormalizeInstallPath(g.InstallPath)
		if norm == "" {
			withoutPath = append(withoutPath, g)
			continue
		}
		if _, exists := pathGroups[norm]; !exists {
			pathOrder = append(pathOrder, norm)
		}
		pathGroups[norm] = append(pathGroups[norm], g)
	}

	combined := make([]domain.UnifiedGame, 0, len(pathOrder)+len(withoutPath))
	for _, key := range pathOrder {
		combined = append(combined, PickPreferred(pathGroups[key]))
	}
	combined = append(combined, withoutPath...)

	keyGroups := make(map[string][]domain.UnifiedGame, len(combined))
	var keyOrder []string
	for _, g := range combined {
		k := strings.ToLower(getDedupKey(g))
		if _, exists := keyGroups[k]; !exists {
			keyOrder = append(keyOrder, k)
		}
		keyGroups[k] = append(keyGroups[k], g)
	}

	result := make([]domain.UnifiedGame, 0, len(keyOrder))
	for _, k := range keyOrder {
		result = append(result, PickPreferred(keyGroups[k]))
	}

	sort.SliceStable(result, func(i, j int) bool {
		return strings.ToLower(result[i].Title) < strings.ToLower(result[j].Title)
	})
	return result
}

func PreserveCatalogEntriesForFailedProviders(
	scanned []domain.UnifiedGame,
	existing []domain.UnifiedGame,
	failedCloudPlatforms map[domain.Platform]bool,
) []domain.UnifiedGame {
	if len(failedCloudPlatforms) == 0 {
		return scanned
	}

	scannedIDs := make(map[string]struct{}, len(scanned))
	for _, g := range scanned {
		scannedIDs[strings.ToLower(g.Id)] = struct{}{}
	}

	for _, g := range existing {
		if !isCatalogGameID(g.Id) || !failedCloudPlatforms[g.Platform] {
			continue
		}
		key := strings.ToLower(g.Id)
		if _, ok := scannedIDs[key]; ok {
			continue
		}
		scanned = append(scanned, g)
		scannedIDs[key] = struct{}{}
	}
	return scanned
}

func PickPreferred(group []domain.UnifiedGame) domain.UnifiedGame {
	best := group[0]
	for _, candidate := range group[1:] {
		if isBetterDuplicate(candidate, best) {
			best = candidate
		}
	}
	return best
}

func isBetterDuplicate(a, b domain.UnifiedGame) bool {
	if a.IsInstalled != b.IsInstalled {
		return a.IsInstalled
	}
	pa, pb := a.Platform.Priority(), b.Platform.Priority()
	if pa != pb {
		return pa > pb
	}
	return a.Id < b.Id
}

func isCatalogGameID(id string) bool {
	lower := strings.ToLower(id)
	return strings.Contains(lower, ":catalog:") ||
		strings.HasPrefix(lower, "steam:store:") ||
		strings.HasPrefix(lower, "epic:legendary:")
}

var uniqueIDPrefixes = []string{
	"ea:catalog:",
	"ea:path:",
	"ubisoft:catalog:",
	"gog:catalog:",
	"gog:path:",
	"steam:",
	"epic:legendary:",
	"epic:manifest:",
	"gamepass:catalog:",
	"gamepass:path:",
	"rockstar:catalog:",
	"riot:catalog:",
	"battlenet:catalog:",
	"battlenet:registry:",
}

func getDedupKey(g domain.UnifiedGame) string {
	if norm := NormalizeInstallPath(g.InstallPath); norm != "" {
		return norm
	}
	lowerID := strings.ToLower(g.Id)
	for _, prefix := range uniqueIDPrefixes {
		if strings.HasPrefix(lowerID, prefix) {
			return lowerID
		}
	}
	return strings.ToLower(NormalizeTitle(g.Title))
}
