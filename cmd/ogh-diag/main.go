package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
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
	runScan := flag.Bool("scan", false, "Run a full refresh scan across all 9 providers")
	diffPath := flag.String("diff", "", "Shadow-scan into a temp DB and compare parity against this reference library.db")
	enrichMax := flag.Int("enrich-covers", 0, "Download up to N missing covers after scan/load (-1 for all)")
	bridgePath := flag.String("bridge", "", "Optional path to ogh-bridge.exe")
	flag.Parse()

	startMem := winapi.CaptureMemorySnapshot()
	startTime := time.Now()

	targetDBPath := *dbPath
	var cleanupTemp func()
	if *diffPath != "" {
		tmpDir, err := os.MkdirTemp("", "ogh-diag-diff-*")
		if err != nil {
			fmt.Fprintf(os.Stderr, "create temp dir: %v\n", err)
			os.Exit(1)
		}
		targetDBPath = filepath.Join(tmpDir, "library.db")
		cleanupTemp = func() { _ = os.RemoveAll(tmpDir) }
		defer cleanupTemp()
		*runScan = true
	}

	db, err := storage.OpenGameDatabase(targetDBPath)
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
		fmt.Printf("Mode: FULL SCAN (all 9 providers, bridge=%v)\n", stats.BridgeUsed)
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

	if *enrichMax != 0 {
		limit := *enrichMax
		if limit < 0 {
			limit = 0 // 0 means unlimited in EnrichCovers
		}
		downloaded := svc.EnrichCovers(context.Background(), games, limit, nil)
		fmt.Printf("Covers downloaded: %d\n", downloaded)
	}

	db.ReleaseUnusedMemory()
	debug.FreeOSMemory()
	endMem := winapi.CaptureMemorySnapshot()

	type platStat struct {
		total     int
		installed int
		withCover int
		withURL   int
	}
	statsByPlat := make(map[domain.Platform]*platStat)
	installed, withCover, withURL := 0, 0, 0
	for _, g := range games {
		st := statsByPlat[g.Platform]
		if st == nil {
			st = &platStat{}
			statsByPlat[g.Platform] = st
		}
		st.total++
		if g.IsInstalled {
			st.installed++
			installed++
		}
		if g.CoverPath != "" {
			st.withCover++
			withCover++
		}
		if g.CoverPath != "" || g.CatalogCoverUrl != "" {
			st.withURL++
			withURL++
		}
	}

	fmt.Printf("Total: %d (%d installed, %d cloud) in %.2fs\n",
		len(games), installed, len(games)-installed, time.Since(startTime).Seconds())
	fmt.Printf("Covers: %d cached on disk, %d with cover or catalog URL\n", withCover, withURL)
	fmt.Printf("Working set:   %.1f MB -> %.1f MB\n", toMB(startMem.WorkingSetBytes), toMB(endMem.WorkingSetBytes))
	fmt.Printf("Private bytes: %.1f MB -> %.1f MB\n", toMB(startMem.PrivateBytes), toMB(endMem.PrivateBytes))
	fmt.Printf("Go heap alloc: %.1f MB -> %.1f MB (GCs=%d, goroutines=%d)\n",
		toMB(startMem.GoHeapAllocBytes), toMB(endMem.GoHeapAllocBytes), endMem.NumGC, endMem.NumGoroutines)

	var platforms []domain.Platform
	for p := range statsByPlat {
		platforms = append(platforms, p)
	}
	sort.Slice(platforms, func(i, j int) bool { return platforms[i] < platforms[j] })
	for _, p := range platforms {
		st := statsByPlat[p]
		fmt.Printf("  %-12s total=%-4d installed=%-3d covers_disk=%-4d covers_or_url=%-4d\n",
			p.Label(), st.total, st.installed, st.withCover, st.withURL)
	}

	if *diffPath != "" {
		printParityDiff(*diffPath, games)
	}
}

func printParityDiff(refPath string, goGames []domain.UnifiedGame) {
	refDB, err := storage.OpenGameDatabase(refPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\ndiff: cannot open reference DB %q: %v\n", refPath, err)
		return
	}
	defer refDB.Close()

	refGames, err := refDB.GetAllGames()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\ndiff: cannot read reference DB: %v\n", err)
		return
	}

	refByID := make(map[string]domain.UnifiedGame, len(refGames))
	for _, g := range refGames {
		refByID[strings.ToLower(g.Id)] = g
	}
	goByID := make(map[string]domain.UnifiedGame, len(goGames))
	for _, g := range goGames {
		goByID[strings.ToLower(g.Id)] = g
	}

	matched := 0
	var onlyRef, onlyGo []domain.UnifiedGame
	for k, g := range refByID {
		if _, ok := goByID[k]; ok {
			matched++
		} else {
			onlyRef = append(onlyRef, g)
		}
	}
	for k, g := range goByID {
		if _, ok := refByID[k]; !ok {
			onlyGo = append(onlyGo, g)
		}
	}

	pct := 100.0
	if len(refGames) > 0 {
		pct = (float64(matched) / float64(len(refGames))) * 100.0
	}
	fmt.Printf("\n--- PARITY DIFF vs %s ---\n", refPath)
	fmt.Printf("Reference (C#): %d games | Go scan: %d games | Exact ID matches: %d (%.1f%%)\n",
		len(refGames), len(goGames), matched, pct)
	fmt.Printf("Only in C#: %d | Only in Go: %d\n", len(onlyRef), len(onlyGo))
	for i := 0; i < len(onlyRef) && i < 10; i++ {
		fmt.Printf("  [-C#] %-10s %-40s (%s)\n", onlyRef[i].Platform.Label(), onlyRef[i].Title, onlyRef[i].Id)
	}
	for i := 0; i < len(onlyGo) && i < 10; i++ {
		fmt.Printf("  [+Go] %-10s %-40s (%s)\n", onlyGo[i].Platform.Label(), onlyGo[i].Title, onlyGo[i].Id)
	}
}

func toMB(b uint64) float64 {
	return float64(b) / (1024 * 1024)
}
