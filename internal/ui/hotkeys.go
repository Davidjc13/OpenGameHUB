package ui

import (
	"gioui.org/io/key"
)

type LibraryHotkey int

const (
	HotkeyNone LibraryHotkey = iota
	HotkeyFocusSearch
	HotkeyDismiss
	HotkeyLaunchSelected
	HotkeyRefreshLibrary
	HotkeyOpenSettings
	HotkeyAddCustomGame
	HotkeyToggleFavorite
	HotkeySetGridView
	HotkeySetListView
	HotkeyPreviousPage
	HotkeyNextPage
)

type LibraryDismiss int

const (
	DismissNone LibraryDismiss = iota
	DismissClearSearch
	DismissCloseDetail
)

type HotkeyContext struct {
	SearchFocused bool
	EditorFocused bool
	PopupOpen     bool
}

// MatchHotkey mirrors C# LibraryHotkeys.Match.
func MatchHotkey(name key.Name, mods key.Modifiers, ctx HotkeyContext) LibraryHotkey {
	if ctx.PopupOpen {
		if name == key.NameEscape && mods == 0 {
			return HotkeyDismiss
		}
		return HotkeyNone
	}

	if mods == key.ModCtrl {
		switch name {
		case "F":
			return HotkeyFocusSearch
		case "R":
			return HotkeyRefreshLibrary
		case "N":
			return HotkeyAddCustomGame
		case "D":
			return HotkeyToggleFavorite
		case "1":
			return HotkeySetGridView
		case "2":
			return HotkeySetListView
		case ",":
			return HotkeyOpenSettings
		}
		return HotkeyNone
	}

	if mods != 0 {
		return HotkeyNone
	}

	switch name {
	case key.NameF5:
		return HotkeyRefreshLibrary
	case key.NameEscape:
		if !ctx.EditorFocused {
			return HotkeyDismiss
		}
	case key.NameReturn, key.NameEnter:
		if !ctx.EditorFocused {
			return HotkeyLaunchSelected
		}
	case key.NamePageUp:
		if !ctx.EditorFocused && !ctx.SearchFocused {
			return HotkeyPreviousPage
		}
	case key.NamePageDown:
		if !ctx.EditorFocused && !ctx.SearchFocused {
			return HotkeyNextPage
		}
	}
	return HotkeyNone
}

func ResolveDismiss(searchFocused, searchHasText, detailOpen bool) LibraryDismiss {
	if searchHasText || searchFocused {
		return DismissClearSearch
	}
	if detailOpen {
		return DismissCloseDetail
	}
	return DismissNone
}
