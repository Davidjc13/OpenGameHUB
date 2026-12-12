package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"sort"
	"time"

	"github.com/Davidjc13/OpenGameHUB/internal/bridge"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/library"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

func main() {
	// Tune Go GC for low desktop memory footprint
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(64 << 20)

	dbPath := flag.String("db", "", "Path to library.db (defaults to %LocalAppData%\\OpenGameHUB\\library.db)")
	runScan := flag.Bool("scan", false, "Run a full refresh scan instead of cached read only")
	bridgePath := flag.String("bridge", "", "Optional path to ogh-bridge.exe")
	flag.Parse()

	startMem := winapi.CaptureMemorySnapshot()
	startTime := time.Now()

	db, err := storage.OpenGameDatabase(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open db failed: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	settings := storage.NewSettingsService("", "")
	svc := library.NewService(db, settings, bridge.NewClient(*bridgePath))

	var games []domain.UnifiedGame
	if *runScan {
		var stats library.RefreshStats
		games, stats, err = svc.RefreshLibrary(context.Background())
		if err != nil {
			fmt.Fprintf(os.Stderr, "refresh failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Mode: FULL SCAN (bridge=%v)\n", stats.BridgeUsed)
		for _, f := range stats.PlatformFailures {
			fmt.Printf("  warn: %s\n", f)
		}
	} else {
		games, err = svc.LoadCachedGames()
		if err != nil {
			fmt.Fprintf(os.Stderr, "load cache failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Mode: CACHED READ")
	}

	db.ReleaseUnusedMemory()
	debug.FreeOSMemory()
	endMem := winapi.CaptureMemorySnapshot()

	counts := make(map[domain.Platform]int)
	installed := 0
	for _, g := range games {
		counts[g.Platform]++
		if g.IsInstalled {
			installed++
		}
	}

	fmt.Printf("Total: %d (%d installed, %d cloud) in %.2fs\n",
		len(games), installed, len(games)-installed, time.Since(startTime).Seconds())
	fmt.Printf("Working set:   %.1f MB -> %.1f MB\n", toMB(startMem.WorkingSetBytes), toMB(endMem.WorkingSetBytes))
	fmt.Printf("Private bytes: %.1f MB -> %.1f MB\n", toMB(startMem.PrivateBytes), toMB(endMem.PrivateBytes))
	fmt.Printf("Go heap alloc: %.1f MB -> %.1f MB (GCs=%d, goroutines=%d)\n",
		toMB(startMem.GoHeapAllocBytes), toMB(endMem.GoHeapAllocBytes), endMem.NumGC, endMem.NumGoroutines)

	var platforms []domain.Platform
	for p := range counts {
		platforms = append(platforms, p)
	}
	sort.Slice(platforms, func(i, j int) bool { return platforms[i] < platforms[j] })
	for _, p := range platforms {
		fmt.Printf("  %-12s %d\n", p.Label(), counts[p])
	}
}

func toMB(b uint64) float64 {
	return float64(b) / (1024 * 1024)
}
