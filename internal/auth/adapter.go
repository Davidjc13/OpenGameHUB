package auth

import (
	"context"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
)

// Compile-time port conformance check.
var _ application.AuthHostRunner = (*HostRunner)(nil)

// HostRunner adapts the isolated WebView2 auth helper process functions
// to application.AuthHostRunner.
type HostRunner struct {
	runFn     func(ctx context.Context, provider, startURL, state, title string) (*HostResult, error)
	cleanupFn func()
}

// HostRunnerOptions configures custom callbacks for HostRunner.
type HostRunnerOptions struct {
	RunFn     func(ctx context.Context, provider, startURL, state, title string) (*HostResult, error)
	CleanupFn func()
}

// NewHostRunner returns a HostRunner backed by the default isolated auth helper.
func NewHostRunner() *HostRunner {
	return NewHostRunnerWithOptions(HostRunnerOptions{
		RunFn:     RunIsolatedAuth,
		CleanupFn: CleanupOrphanedProfiles,
	})
}

// NewHostRunnerWithOptions returns a HostRunner with caller-supplied dependencies.
func NewHostRunnerWithOptions(opts HostRunnerOptions) *HostRunner {
	runFn := opts.RunFn
	if runFn == nil {
		runFn = RunIsolatedAuth
	}
	cleanupFn := opts.CleanupFn
	if cleanupFn == nil {
		cleanupFn = CleanupOrphanedProfiles
	}
	return &HostRunner{
		runFn:     runFn,
		cleanupFn: cleanupFn,
	}
}

func (r *HostRunner) RunIsolatedAuth(ctx context.Context, provider, startURL, state, title string) (*application.AuthHostResult, error) {
	fn := RunIsolatedAuth
	if r != nil && r.runFn != nil {
		fn = r.runFn
	}
	res, err := fn(ctx, provider, startURL, state, title)
	return toApplicationHostResult(res), err
}

func (r *HostRunner) CleanupOrphanedProfiles() {
	if r != nil && r.cleanupFn != nil {
		r.cleanupFn()
		return
	}
	CleanupOrphanedProfiles()
}

func toApplicationHostResult(res *HostResult) *application.AuthHostResult {
	if res == nil {
		return nil
	}
	return &application.AuthHostResult{
		Ok:          res.Ok,
		Cancelled:   res.Cancelled,
		Error:       res.Error,
		Code:        res.Code,
		SteamID:     res.SteamID,
		SteamApiKey: res.SteamApiKey,
	}
}
