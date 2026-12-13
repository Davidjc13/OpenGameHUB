package i18n_test

import (
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

func TestI18nCatalogParityAndFormatting(t *testing.T) {
	loc := i18n.New("en")
	enKeys := loc.Keys("en")
	esKeys := loc.Keys("es")

	if len(enKeys) < 400 || len(esKeys) < 400 {
		t.Fatalf("expected >400 keys in en/es catalogs, got en=%d es=%d", len(enKeys), len(esKeys))
	}
	for k := range enKeys {
		if _, ok := esKeys[k]; !ok {
			t.Errorf("key %q present in en.json but missing from es.json", k)
		}
	}

	if got := loc.T("SettingsTitle"); got != "Settings" {
		t.Errorf("expected SettingsTitle='Settings' in English, got %q", got)
	}
	loc.SetLanguage("es")
	if got := loc.T("SettingsTitle"); got == "Settings" || got == "" {
		t.Errorf("expected Spanish translation for SettingsTitle, got %q", got)
	}
	if got := loc.T("DownloadingCoversProgress", 3, 10); got == "DownloadingCoversProgress" {
		t.Errorf("expected formatted DownloadingCoversProgress, got %q", got)
	}
}
