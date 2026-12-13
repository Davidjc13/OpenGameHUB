package updates_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/updates"
)

// The expected results come from the legacy C# ReleaseVersionComparer
// (Services/Updates/ReleaseVersionComparer.cs in beta-0.1.6). Both apps must
// agree, because the C# app picks the release that migrates users to Go.
func TestCompareVersionsMatchesLegacyCSharpComparer(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		// Migration path: every C# release must see the Go release as newer.
		{"beta-0.2.0", "beta-0.1.6", 1},
		{"beta-0.2.0", "beta-0.1.3", 1},
		{"beta-0.2.0", "alpha-0.0.29", 1},
		{"beta-0.2.0-rc1", "beta-0.1.6", 1},
		{"beta-0.2.0-rc1", "beta-0.1.5", 1},

		// Release candidates.
		{"beta-0.2.0", "beta-0.2.0-rc1", 1},
		{"beta-0.2.0-rc1", "beta-0.2.0", -1},
		{"beta-0.2.0-rc2", "beta-0.2.0-rc1", 1},
		{"beta-0.2.0-rc1", "beta-0.2.0-rc1", 0},
		{"beta-0.2.0-RC1", "beta-0.2.0-rc1", 0},
		{"beta-0.2.0-rc10", "beta-0.2.0-rc9", -1}, // text compare, as in C#
		{"beta-0.2.0-2", "beta-0.2.0-10", -1},     // numeric suffixes compare as numbers
		{"beta-0.2.1-rc1", "beta-0.2.0", 1},

		// Channel decides before the version number.
		{"1.0.0", "beta-9.9.9", 1},
		{"beta-0.1.0", "alpha-9.9.9", 1},
		{"alpha-0.1.0", "beta-0.1.0", -1},
		{"beta-1.0.0", "1.0.0", -1},

		// Numeric ordering and System.Version component rules.
		{"alpha-0.0.7", "alpha-0.0.8", -1},
		{"beta-0.1.10", "beta-0.1.9", 1},
		{"1.2.3", "1.2.3", 0},
		{"1.2", "1.2.0", -1},
		{"1.2.3.4", "1.2.3", 1},

		// Unparseable tags fall back to case-insensitive text comparison.
		{"dev", "DEV", 0},
		{"nightly", "beta-0.1.0", 1},
	}
	for _, tc := range cases {
		if got := updates.CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		if got := updates.CompareVersions(tc.b, tc.a); got != -tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d (antisymmetry)", tc.b, tc.a, got, -tc.want)
		}
	}
}

func TestCheckLatestOffersReleaseCandidatesAndDevBuilds(t *testing.T) {
	adapter := updates.NewUpdaterAdapterWithOptions(updates.UpdaterOptions{
		FetchFn: func(ctx context.Context, client *http.Client) (*updates.ReleaseInfo, error) {
			return &updates.ReleaseInfo{TagName: "beta-0.2.0-rc2"}, nil
		},
	})
	for current, wantOffer := range map[string]bool{
		"beta-0.1.6":     true,
		"beta-0.2.0-rc1": true,
		"beta-0.2.0-rc2": false,
		"beta-0.2.0":     false,
		"dev":            true,
		"":               true,
	} {
		rel, err := adapter.CheckLatest(context.Background(), current)
		if err != nil {
			t.Fatalf("CheckLatest(%q): %v", current, err)
		}
		if got := rel != nil; got != wantOffer {
			t.Errorf("CheckLatest(%q) offered=%v, want %v", current, got, wantOffer)
		}
	}
}
