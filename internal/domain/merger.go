package domain

import (
	"sort"
	"strings"
)

// Deduplicate mirrors C# GameLibraryMerger.Deduplicate:
// 1. Groups games sharing the same existing normalized install path.
// 2. Groups remaining games by catalog ID or normalized title.
// 3. Collapses same-platform entries sharing the same non-empty (Platform, PlatformGameId).
// 4. Picks preferred entry (installed > platform priority > lexicographical ID) and merges preserved fields.
func Deduplicate(games []UnifiedGame) []UnifiedGame {
	pathGroups := make(map[string][]UnifiedGame)
	var pathOrder []string
	var withoutPath []UnifiedGame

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

	combined := make([]UnifiedGame, 0, len(pathOrder)+len(withoutPath))
	for _, key := range pathOrder {
		combined = append(combined, mergeDuplicateGroup(pathGroups[key]))
	}
	combined = append(combined, withoutPath...)

	keyGroups := make(map[string][]UnifiedGame, len(combined))
	var keyOrder []string
	for _, g := range combined {
		k := strings.ToLower(getDedupKey(g))
		if _, exists := keyGroups[k]; !exists {
			keyOrder = append(keyOrder, k)
		}
		keyGroups[k] = append(keyGroups[k], g)
	}

	result := make([]UnifiedGame, 0, len(keyOrder))
	for _, k := range keyOrder {
		result = append(result, mergeDuplicateGroup(keyGroups[k]))
	}

	result = ConsolidatePlatformDuplicates(result)

	sort.SliceStable(result, func(i, j int) bool {
		return strings.ToLower(result[i].Title) < strings.ToLower(result[j].Title)
	})
	return result
}

type platformGameKey struct {
	platform       Platform
	platformGameID string
}

// ConsolidatePlatformDuplicates collapses same-platform entries sharing the same
// non-empty (Platform, PlatformGameId) (case-insensitive), picking the preferred
// entry (IsInstalled first) and merging preserved user/metadata fields from duplicates.
func ConsolidatePlatformDuplicates(games []UnifiedGame) []UnifiedGame {
	if len(games) <= 1 {
		return games
	}

	type slot struct {
		key    platformGameKey
		hasKey bool
		game   UnifiedGame
	}

	groups := make(map[platformGameKey][]UnifiedGame, len(games))
	slots := make([]slot, 0, len(games))

	for _, g := range games {
		pgid := strings.ToLower(strings.TrimSpace(g.PlatformGameId))
		if pgid == "" {
			slots = append(slots, slot{game: g})
			continue
		}
		k := platformGameKey{platform: g.Platform, platformGameID: pgid}
		if _, exists := groups[k]; !exists {
			slots = append(slots, slot{key: k, hasKey: true})
		}
		groups[k] = append(groups[k], g)
	}

	out := make([]UnifiedGame, 0, len(slots))
	for _, s := range slots {
		if !s.hasKey {
			out = append(out, s.game)
			continue
		}
		out = append(out, mergeDuplicateGroup(groups[s.key]))
	}
	return out
}

func mergeDuplicateGroup(group []UnifiedGame) UnifiedGame {
	if len(group) == 1 {
		return group[0]
	}

	best := PickPreferred(group)
	if best.LastPlayed != nil {
		lp := *best.LastPlayed
		best.LastPlayed = &lp
	}

	for _, other := range group {
		if other.IsFavorite {
			best.IsFavorite = true
		}
		if other.PlaytimeMinutes > best.PlaytimeMinutes {
			best.PlaytimeMinutes = other.PlaytimeMinutes
		}
		if other.LastPlayed != nil && (best.LastPlayed == nil || other.LastPlayed.After(*best.LastPlayed)) {
			lp := *other.LastPlayed
			best.LastPlayed = &lp
		}
		if other.HasCustomCover && strings.TrimSpace(other.CoverPath) != "" && !best.HasCustomCover {
			best.CoverPath = other.CoverPath
			best.HasCustomCover = true
		} else if strings.TrimSpace(best.CoverPath) == "" && strings.TrimSpace(other.CoverPath) != "" {
			best.CoverPath = other.CoverPath
			if other.HasCustomCover {
				best.HasCustomCover = true
			}
		} else if other.HasCustomCover && strings.TrimSpace(best.CoverPath) == "" {
			best.HasCustomCover = true
		}
		if strings.TrimSpace(best.CatalogCoverUrl) == "" && strings.TrimSpace(other.CatalogCoverUrl) != "" {
			best.CatalogCoverUrl = other.CatalogCoverUrl
		}
	}
	return best
}

// PreserveCatalogEntriesForFailedProviders retains previously synced catalog entries
// for any cloud platform that failed during the current refresh.
func PreserveCatalogEntriesForFailedProviders(
	scanned []UnifiedGame,
	existing []UnifiedGame,
	failedCloudPlatforms map[Platform]bool,
) []UnifiedGame {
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

// PickPreferred selects the winning entry among duplicates:
// installed > higher platform priority > lexicographical ID.
func PickPreferred(group []UnifiedGame) UnifiedGame {
	best := group[0]
	for _, candidate := range group[1:] {
		if isBetterDuplicate(candidate, best) {
			best = candidate
		}
	}
	return best
}

func isBetterDuplicate(a, b UnifiedGame) bool {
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

// FilterEpicWrappers removes installed Epic entries whose normalized title matches
// an installed native launcher entry (Riot, Ubisoft, EA, Battle.net, or Rockstar).
func FilterEpicWrappers(games []UnifiedGame) []UnifiedGame {
	nativeTitles := make(map[string]struct{})
	for _, g := range games {
		if !g.IsInstalled {
			continue
		}
		switch g.Platform {
		case PlatformRiot, PlatformUbisoft, PlatformEa, PlatformBattleNet, PlatformRockstar:
			nativeTitles[strings.ToLower(NormalizeTitle(g.Title))] = struct{}{}
		}
	}
	if len(nativeTitles) == 0 {
		return games
	}
	out := make([]UnifiedGame, 0, len(games))
	for _, g := range games {
		if g.Platform == PlatformEpic && g.IsInstalled {
			if _, wrapped := nativeTitles[strings.ToLower(NormalizeTitle(g.Title))]; wrapped {
				continue
			}
		}
		out = append(out, g)
	}
	return out
}

var uniqueIDPrefixes = []string{
	"ea:catalog:",
	"ea:path:",
	"ubisoft:catalog:",
	"ubisoft:path:",
	"gog:catalog:",
	"gog:path:",
	"steam:",
	"epic:legendary:",
	"epic:manifest:",
	"gamepass:catalog:",
	"gamepass:path:",
	"rockstar:catalog:",
	"rockstar:path:",
	"riot:catalog:",
	"riot:path:",
	"battlenet:catalog:",
	"battlenet:registry:",
}

func getDedupKey(g UnifiedGame) string {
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
