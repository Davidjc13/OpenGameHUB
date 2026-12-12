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
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/ui"
)

func main() {
	// Aggressive low-memory profile for desktop launcher
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(32 << 20)

	// Remove any orphaned WebView2 AuthProfile directories left behind by a previous crash
	auth.CleanupOrphanedProfiles()

	dbPath := flag.String("db", "", "Path to library.db")
	bridgePath := flag.String("bridge", "", "Optional path to ogh-bridge.exe")
	benchSec := flag.Int("bench-seconds", 0, "If > 0, print memory stats after N seconds and exit")
	memProf := flag.String("memprofile", "", "Optional path to write heap profile on bench exit")
	flag.Parse()

	db, err := storage.OpenGameDatabase(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to open library database: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	settings := storage.NewSettingsService("", "")
	svc := library.NewService(db, settings, bridge.NewClient(*bridgePath))

	gui := ui.NewApp(svc)
	gui.LoadInitial()

	go func() {
		err := gui.Run(ui.RunOptions{
			BenchSeconds: *benchSec,
			ShowMetrics:  os.Getenv("OPENGAMEHUB_DEV") == "1" || *benchSec > 0,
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
			fmt.Fprintf(os.Stderr, "ui exited with error: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()

	app.Main()
}
