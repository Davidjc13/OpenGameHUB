package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/storage"
)

type HostResult struct {
	Ok          bool   `json:"ok"`
	Cancelled   bool   `json:"cancelled"`
	Error       string `json:"error"`
	Code        string `json:"code"`
	SteamID     string `json:"steamId"`
	SteamApiKey string `json:"steamApiKey"`
}

// CleanupOrphanedProfiles removes any stale %LocalAppData%\OpenGameHUB\AuthProfile\* directories
// left behind by a crash during WebView2 sign-in.
func CleanupOrphanedProfiles() {
	CleanupOrphanedProfilesAt(filepath.Join(storage.AppDataDir(), "AuthProfile"))
}

// CleanupOrphanedProfilesAt removes stale profile directories inside root.
func CleanupOrphanedProfilesAt(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(root, e.Name()))
	}
}

func FindAuthHostExecutable() string {
	candidates := []string{}
	if env := os.Getenv("OPENGAMEHUB_AUTH_HOST_PATH"); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "ogh-auth.exe"),
			filepath.Join(dir, "tools", "ogh-auth.exe"),
			filepath.Join(dir, "tools", "auth", "ogh-auth.exe"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "bridge", "OghAuthHost", "bin", "Release", "net8.0-windows10.0.19041.0", "ogh-auth.exe"),
			filepath.Join(cwd, "bridge", "OghAuthHost", "bin", "Debug", "net8.0-windows10.0.19041.0", "ogh-auth.exe"),
		)
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// RunIsolatedAuth spawns the ephemeral WebView2 ogh-auth.exe process and waits for it to exit,
// guaranteeing 0 MB of WebView2 overhead in OpenGameHUB.exe after login completes.
func RunIsolatedAuth(ctx context.Context, provider, startURL, state, title string) (*HostResult, error) {
	CleanupOrphanedProfiles()

	exe := FindAuthHostExecutable()
	if exe == "" {
		return nil, errors.New("ogh-auth.exe not found")
	}

	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	args := []string{"--provider", provider, "--url", startURL}
	if state != "" {
		args = append(args, "--state", state)
	}
	if title != "" {
		args = append(args, "--title", title)
	}

	cmd := exec.CommandContext(runCtx, exe, args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	_ = cmd.Run()

	var res HostResult
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &res); err != nil {
		return nil, fmt.Errorf("ogh-auth returned invalid output: %w", err)
	}
	if !res.Ok {
		if res.Cancelled {
			return &res, nil
		}
		return &res, errors.New(res.Error)
	}
	return &res, nil
}
