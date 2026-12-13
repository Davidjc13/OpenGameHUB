package i18n

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

//go:embed en.json
var enJSON []byte

//go:embed es.json
var esJSON []byte

var (
	modKernel32              = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultUILang = modKernel32.NewProc("GetUserDefaultUILanguage")
)

type Localizer struct {
	mu      sync.RWMutex
	lang    string
	en      map[string]string
	es      map[string]string
	current map[string]string
}

var defaultLoc = New("")

func New(language string) *Localizer {
	l := &Localizer{
		en: parseCatalog(enJSON),
		es: parseCatalog(esJSON),
	}
	l.SetLanguage(language)
	return l
}

func Default() *Localizer { return defaultLoc }

func T(key string, args ...any) string {
	return defaultLoc.T(key, args...)
}

func SetLanguage(lang string) {
	defaultLoc.SetLanguage(lang)
}

func CurrentLanguage() string {
	return defaultLoc.Language()
}

func (l *Localizer) Language() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.lang
}

func (l *Localizer) SetLanguage(lang string) {
	resolved := ResolveLanguage(lang)
	l.mu.Lock()
	l.lang = resolved
	if resolved == "es" {
		l.current = l.es
	} else {
		l.current = l.en
	}
	l.mu.Unlock()
}

// T formats localized strings using .NET-style {0}, {1}, ... placeholders.
func (l *Localizer) T(key string, args ...any) string {
	l.mu.RLock()
	val, ok := l.current[key]
	if !ok {
		val, ok = l.en[key]
	}
	l.mu.RUnlock()
	if !ok {
		return key
	}
	if len(args) == 0 {
		return val
	}
	out := val
	for i, arg := range args {
		out = strings.ReplaceAll(out, "{"+strconv.Itoa(i)+"}", fmt.Sprint(arg))
	}
	return out
}

func (l *Localizer) Keys(lang string) map[string]string {
	if lang == "es" {
		return l.es
	}
	return l.en
}

func ResolveLanguage(configured string) string {
	norm := strings.ToLower(strings.TrimSpace(configured))
	if strings.HasPrefix(norm, "es") {
		return "es"
	}
	if strings.HasPrefix(norm, "en") {
		return "en"
	}
	// Detect Windows user UI language (primary language ID 0x0A = Spanish)
	if r, _, _ := procGetUserDefaultUILang.Call(); r != 0 {
		primaryLang := r & 0x3FF
		if primaryLang == 0x0A {
			return "es"
		}
	}
	return "en"
}

func parseCatalog(raw []byte) map[string]string {
	clean := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	m := make(map[string]string, 500)
	_ = json.Unmarshal(clean, &m)
	return m
}
