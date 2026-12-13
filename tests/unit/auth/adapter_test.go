package auth_test

import (
	"context"
	"testing"

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
)

func TestHostRunnerAdapter(t *testing.T) {
	cleaned := false
	runner := auth.NewHostRunnerWithOptions(auth.HostRunnerOptions{
		RunFn: func(ctx context.Context, provider, startURL, state, title string) (*auth.HostResult, error) {
			return &auth.HostResult{
				Ok:          true,
				Code:        "auth-code-123",
				SteamID:     "76561198000000000",
				SteamApiKey: "0123456789abcdef0123456789abcdef",
			}, nil
		},
		CleanupFn: func() { cleaned = true },
	})

	res, err := runner.RunIsolatedAuth(context.Background(), "xbox", "https://login.live.com", "st", "Sign in")
	if err != nil || res == nil || !res.Ok || res.Code != "auth-code-123" {
		t.Fatalf("unexpected result: res=%+v err=%v", res, err)
	}
	runner.CleanupOrphanedProfiles()
	if !cleaned {
		t.Fatalf("expected CleanupOrphanedProfiles to delegate")
	}
}
