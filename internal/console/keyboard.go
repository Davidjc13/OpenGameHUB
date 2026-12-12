package console

import (
	"unicode/utf8"

	"github.com/Davidjc13/OpenGameHUB/internal/input"
)

type KeyKind int

const (
	KeyChar KeyKind = iota
	KeySpace
	KeyBackspace
	KeyDone
)

type Key struct {
	Label string
	Kind  KeyKind
	Char  string
	Wide  bool
}

type OnScreenKeyboard struct {
	Rows   [][]Key
	Row    int
	Column int
}

func NewOnScreenKeyboard(spaceLabel, backspaceLabel, doneLabel string) *OnScreenKeyboard {
	kb := &OnScreenKeyboard{}
	kb.Rebuild(spaceLabel, backspaceLabel, doneLabel)
	return kb
}

func (k *OnScreenKeyboard) Rebuild(spaceLabel, backspaceLabel, doneLabel string) {
	if spaceLabel == "" {
		spaceLabel = "Space"
	}
	if backspaceLabel == "" {
		backspaceLabel = "Backspace"
	}
	if doneLabel == "" {
		doneLabel = "Done"
	}
	k.Rows = [][]Key{
		charKeys("1234567890"),
		charKeys("QWERTYUIOP"),
		charKeys("ASDFGHJKL"),
		charKeys("ZXCVBNM"),
		{
			{Label: spaceLabel, Kind: KeySpace, Wide: true},
			{Label: backspaceLabel, Kind: KeyBackspace, Wide: true},
			{Label: doneLabel, Kind: KeyDone, Wide: true},
		},
	}
	k.Row = 0
	k.Column = 0
}

func (k *OnScreenKeyboard) ResetFocus() {
	k.Row = 0
	k.Column = 0
}

func (k *OnScreenKeyboard) Focused() Key {
	if len(k.Rows) == 0 || k.Row < 0 || k.Row >= len(k.Rows) {
		return Key{}
	}
	row := k.Rows[k.Row]
	if len(row) == 0 || k.Column < 0 || k.Column >= len(row) {
		return Key{}
	}
	return row[k.Column]
}

func (k *OnScreenKeyboard) Move(inp input.ConsoleInput) bool {
	if len(k.Rows) == 0 {
		return false
	}
	rowDelta, colDelta := 0, 0
	switch inp {
	case input.InputMoveLeft:
		colDelta = -1
	case input.InputMoveRight:
		colDelta = 1
	case input.InputMoveUp, input.InputPreviousCategory:
		rowDelta = -1
	case input.InputMoveDown, input.InputNextCategory:
		rowDelta = 1
	default:
		return false
	}
	if rowDelta != 0 {
		k.Row = wrap(k.Row+rowDelta, len(k.Rows))
	}
	if colDelta != 0 {
		k.Column = wrap(k.Column+colDelta, len(k.Rows[k.Row]))
	}
	if k.Column >= len(k.Rows[k.Row]) {
		k.Column = len(k.Rows[k.Row]) - 1
	}
	if k.Column < 0 {
		k.Column = 0
	}
	return true
}

// Activate applies the currently focused key to text and reports whether the keyboard should close.
func (k *OnScreenKeyboard) Activate(text string) (string, bool) {
	return ApplyKey(k.Focused(), text)
}

func ApplyKey(key Key, text string) (string, bool) {
	switch key.Kind {
	case KeySpace:
		return text + " ", false
	case KeyBackspace:
		if text == "" {
			return "", false
		}
		_, size := utf8.DecodeLastRuneInString(text)
		return text[:len(text)-size], false
	case KeyDone:
		return text, true
	default:
		if key.Char != "" {
			return text + key.Char, false
		}
		return text + key.Label, false
	}
}

func charKeys(letters string) []Key {
	out := make([]Key, 0, len(letters))
	for _, r := range letters {
		s := string(r)
		out = append(out, Key{Label: s, Kind: KeyChar, Char: s})
	}
	return out
}
