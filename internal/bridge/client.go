package bridge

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

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// Client invokes the short-lived headless C# bridge (ogh-bridge.exe) ONLY on demand.
// Once each command returns, the C# child process exits and Windows reclaims 100%
// of the .NET CLR / GameLib / GameFinder memory.
type Client struct {
	ExePath string
	Timeout time.Duration
}

type bridgeResponse struct {
	Ok        bool          `json:"ok"`
	Error     string        `json:"error"`
	Games     []gameDTO     `json:"games"`
	XboxGames []XboxGameDTO `json:"xboxGames"`
	Plaintext string        `json:"plaintext"`
}

type gameDTO struct {
	Id             string `json:"id"`
	Platform       int    `json:"platform"`
	PlatformGameId string `json:"platformGameId"`
	Title          string `json:"title"`
	IsInstalled    bool   `json:"isInstalled"`
	InstallPath    string `json:"installPath"`
	LaunchKind     string `json:"launchKind"`
	LaunchValue    string `json:"launchValue"`
}

type XboxGameDTO struct {
	Id          string `json:"id"`
	DisplayName string `json:"displayName"`
	Path        string `json:"path"`
}

func NewClient(exePath string) *Client {
	if exePath == "" {
		exePath = FindBridgeExecutable()
	}
	return &Client{
		ExePath: exePath,
		Timeout: 45 * time.Second,
	}
}

func (c *Client) IsAvailable() bool {
	if c == nil || c.ExePath == "" {
		return false
	}
	st, err := os.Stat(c.ExePath)
	return err == nil && !st.IsDir()
}

func (c *Client) ScanInstalled(ctx context.Context) ([]domain.UnifiedGame, error) {
	resp, err := c.run(ctx, "scan-installed")
	if err != nil {
		return nil, err
	}

	games := make([]domain.UnifiedGame, 0, len(resp.Games))
	for _, dto := range resp.Games {
		games = append(games, domain.UnifiedGame{
			Id:             dto.Id,
			Platform:       domain.Platform(dto.Platform),
			PlatformGameId: dto.PlatformGameId,
			Title:          dto.Title,
			IsInstalled:    dto.IsInstalled,
			InstallPath:    dto.InstallPath,
			LaunchSpec: domain.LaunchSpec{
				Kind:  dto.LaunchKind,
				Value: dto.LaunchValue,
			},
		})
	}
	return games, nil
}

func (c *Client) ScanXbox(ctx context.Context) ([]XboxGameDTO, error) {
	resp, err := c.run(ctx, "scan-xbox")
	if err != nil {
		return nil, err
	}
	return resp.XboxGames, nil
}

func (c *Client) DecryptEaInstallInfo(ctx context.Context, installInfoPath string) (string, error) {
	resp, err := c.run(ctx, "ea-decrypt", installInfoPath)
	if err != nil {
		return "", err
	}
	return resp.Plaintext, nil
}

func (c *Client) run(ctx context.Context, args ...string) (*bridgeResponse, error) {
	if !c.IsAvailable() {
		return nil, errors.New("ogh-bridge executable not found")
	}

	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, c.ExePath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()

	var resp bridgeResponse
	if jsonErr := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &resp); jsonErr == nil {
		if !resp.Ok {
			return nil, fmt.Errorf("ogh-bridge %v: %s", args, resp.Error)
		}
		return &resp, nil
	}

	if runErr != nil {
		return nil, fmt.Errorf("ogh-bridge %v failed: %w (stderr=%s)", args, runErr, stderr.String())
	}
	return nil, fmt.Errorf("ogh-bridge %v returned invalid JSON", args)
}

func FindBridgeExecutable() string {
	candidates := []string{}
	if env := os.Getenv("OPENGAMEHUB_BRIDGE_PATH"); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "ogh-bridge.exe"),
			filepath.Join(dir, "tools", "ogh-bridge.exe"),
			filepath.Join(dir, "tools", "bridge", "ogh-bridge.exe"),
		)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "bridge", "OghCSharpBridge", "bin", "Release", "net8.0-windows10.0.19041.0", "ogh-bridge.exe"),
			filepath.Join(cwd, "bridge", "OghCSharpBridge", "bin", "Debug", "net8.0-windows10.0.19041.0", "ogh-bridge.exe"),
		)
	}

	for _, candidate := range candidates {
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}
