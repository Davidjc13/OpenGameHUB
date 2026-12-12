package console

import "github.com/Davidjc13/OpenGameHUB/internal/input"

type MenuRegion int

const (
	RegionSearch MenuRegion = iota
	RegionExit
	RegionPlay
	RegionCategories
	RegionGames
	RegionMedia
)

type InputEffect int

const (
	EffectNone InputEffect = iota
	EffectActivate
	EffectFavorite
	EffectExit
	EffectClearSearch
	EffectOpenSearch
	EffectMediaToggle
	EffectMediaNext
	EffectMediaPrevious
)

type NavigationState struct {
	CategoryIndex int
	GameIndex     int
	SearchFocused bool
	Menu          MenuRegion
}

// Apply transitions Console Mode navigation state for a single normalized input.
func Apply(state NavigationState, inp input.ConsoleInput, categoryCount, gameCount int, textConsumesHorizontal, hasMedia bool) (NavigationState, InputEffect) {
	switch inp {
	case input.InputMediaToggle:
		return state, EffectMediaToggle
	case input.InputMediaNext:
		return state, EffectMediaNext
	case input.InputMediaPrevious:
		return state, EffectMediaPrevious
	case input.InputBack:
		if state.SearchFocused || state.Menu == RegionSearch {
			state.SearchFocused = false
			state.Menu = RegionGames
			return state, EffectClearSearch
		}
		return state, EffectExit
	case input.InputActivate:
		return activate(state, gameCount)
	case input.InputFavorite:
		if state.Menu == RegionGames && gameCount > 0 {
			return state, EffectFavorite
		}
		return state, EffectNone
	case input.InputMoveLeft, input.InputMoveRight:
		if textConsumesHorizontal {
			return state, EffectNone
		}
		return moveHorizontal(state, inp, categoryCount, gameCount)
	case input.InputMoveUp, input.InputMoveDown:
		delta := -1
		if inp == input.InputMoveDown {
			delta = 1
		}
		menu := ShiftMenu(state.Menu, delta, categoryCount, gameCount, hasMedia)
		state.Menu = menu
		state.SearchFocused = menu == RegionSearch
		return state, EffectNone
	case input.InputPreviousCategory:
		state.CategoryIndex = wrapDelta(state.CategoryIndex, -1, categoryCount)
		state.GameIndex = 0
		return state, EffectNone
	case input.InputNextCategory:
		state.CategoryIndex = wrapDelta(state.CategoryIndex, 1, categoryCount)
		state.GameIndex = 0
		return state, EffectNone
	default:
		return state, EffectNone
	}
}

func activate(state NavigationState, gameCount int) (NavigationState, InputEffect) {
	switch state.Menu {
	case RegionSearch:
		state.SearchFocused = true
		return state, EffectOpenSearch
	case RegionExit:
		return state, EffectExit
	case RegionMedia:
		return state, EffectMediaToggle
	case RegionCategories:
		return state, EffectNone
	default:
		if gameCount > 0 {
			return state, EffectActivate
		}
		return state, EffectNone
	}
}

func moveHorizontal(state NavigationState, inp input.ConsoleInput, categoryCount, gameCount int) (NavigationState, InputEffect) {
	delta := -1
	if inp == input.InputMoveRight {
		delta = 1
	}
	switch state.Menu {
	case RegionCategories:
		state.CategoryIndex = wrapDelta(state.CategoryIndex, delta, categoryCount)
		state.GameIndex = 0
		return state, EffectNone
	case RegionMedia:
		if delta > 0 {
			return state, EffectMediaNext
		}
		return state, EffectMediaPrevious
	case RegionSearch:
		if delta > 0 {
			state.Menu = RegionExit
			state.SearchFocused = false
		} else {
			state.Menu = RegionSearch
			state.SearchFocused = true
		}
		return state, EffectNone
	case RegionExit:
		if delta < 0 {
			state.Menu = RegionSearch
			state.SearchFocused = true
		}
		return state, EffectNone
	case RegionPlay:
		return state, EffectNone
	default:
		state.GameIndex = wrapDelta(state.GameIndex, delta, gameCount)
		return state, EffectNone
	}
}

func ShiftMenu(current MenuRegion, delta, categoryCount, gameCount int, hasMedia bool) MenuRegion {
	regions := buildMenus(categoryCount > 0, gameCount > 0, hasMedia)
	from := current
	if from == RegionExit {
		from = RegionSearch
	}
	idx := -1
	for i, r := range regions {
		if r == from {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i, r := range regions {
			if r == RegionGames {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		idx = 0
	}
	return regions[wrap(idx+delta, len(regions))]
}

func buildMenus(hasCategories, hasPlay, hasMedia bool) []MenuRegion {
	regions := make([]MenuRegion, 0, 5)
	regions = append(regions, RegionSearch)
	if hasPlay {
		regions = append(regions, RegionPlay)
	}
	if hasCategories {
		regions = append(regions, RegionCategories)
	}
	regions = append(regions, RegionGames)
	if hasMedia {
		regions = append(regions, RegionMedia)
	}
	return regions
}

func wrapDelta(index, delta, count int) int {
	if count <= 0 {
		return 0
	}
	next := (index + delta) % count
	if next < 0 {
		next += count
	}
	return next
}

func wrap(index, count int) int {
	if count <= 0 {
		return 0
	}
	next := index % count
	if next < 0 {
		next += count
	}
	return next
}
