package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"runtime/pprof"

	"gioui.org/app"

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
	"github.com/Davidjc13/OpenGameHUB/internal/bridge"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
	"github.com/Davidjc13/OpenGameHUB/internal/logging"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/ui"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

// Version is injected at build time via -ldflags "-X main.Version=<tag>".
var Version = "dev"

func recoverAndReportCrash(bench bool) {
	if r := recover(); r != nil {
		stack := debug.Stack()
		logging.Crash(r, stack)
		logPath := logging.DefaultLogPath()
		fmt.Fprintf(os.Stderr, "OpenGameHUB fatal panic: %v\nLog: %s\n", r, logPath)
		if !bench {
			winapi.ShowErrorMessageBox(
				"OpenGameHUB",
				fmt.Sprintf("OpenGameHUB encountered an unexpected error.\n\nDetails were written to:\n%s", logPath),
			)
		}
		logging.CloseDefault()
		os.Exit(2)
	}
}

func main() {
	// Aggressive low-memory profile for desktop launcher
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(32 << 20)

	dbPath := flag.String("db", "", "Path to library.db")
	bridgePath := flag.String("bridge", "", "Optional path to ogh-bridge.exe")
	startConsole := flag.Bool("console", false, "Start directly in fullscreen Console Mode")
	benchSec := flag.Int("bench-seconds", 0, "If > 0, print memory stats after N seconds and exit")
	benchToggle := flag.Bool("bench-console-toggle", false, "When bench-seconds > 0, toggle Desktop -> Console Mode -> Desktop mid-session")
	memProf := flag.String("memprofile", "", "Optional path to write heap profile on bench exit")
	flag.Parse()

	_, _ = logging.InitDefault()
	defer logging.CloseDefault()
	defer recoverAndReportCrash(*benchSec > 0)

	logging.Infof("OpenGameHUB starting (version=%s)", Version)

	// Remove any orphaned WebView2 AuthProfile directories left behind by a previous crash
	auth.CleanupOrphanedProfiles()

	db, err := storage.OpenGameDatabase(*dbPath)
	if err != nil {
		logging.Errorf("failed to open library database: %v", err)
		fmt.Fprintf(os.Stderr, "failed to open library database: %v\n", err)
		if *benchSec == 0 {
			winapi.ShowErrorMessageBox("OpenGameHUB", "Failed to open library database:\n"+err.Error())
		}
		os.Exit(1)
	}
	defer db.Close()

	settings := storage.NewSettingsService("", "")
	svc := library.NewService(db, settings, bridge.NewClient(*bridgePath))

	gui := ui.NewApp(svc)
	gui.LoadInitial()

	go func() {
		defer recoverAndReportCrash(*benchSec > 0)
		err := gui.Run(ui.RunOptions{
			AppVersion:         Version,
			StartConsoleMode:   *startConsole,
			BenchSeconds:       *benchSec,
			BenchConsoleToggle: *benchToggle,
			ShowMetrics:        os.Getenv("OPENGAMEHUB_DEV") == "1" || *benchSec > 0,
			OnBenchDone: func() {
				if *memProf != "" {
					if f, err := os.Create(*memProf); err == nil {
						_ = pprof.WriteHeapProfile(f)
						_ = f.Close()
					}
				}
			},
		})
		if err != nil {
			logging.Errorf("ui exited with error: %v", err)
			fmt.Fprintf(os.Stderr, "ui exited with error: %v\n", err)
			os.Exit(1)
		}
		logging.Infof("OpenGameHUB exiting cleanly")
		logging.CloseDefault()
		os.Exit(0)
	}()

	app.Main()
}
