package ui

import (
	"context"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/op/paint"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
)

// decodeThumbnail decodes a cover image file and center-crops/scales it to fit targetW x targetH
// using pure Go so Gio only keeps small bounded RGBA thumbnails in RAM.
func decodeThumbnail(path string, targetW, targetH int) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}

	return scaleCover(src, targetW, targetH), nil
}

func scaleCover(src image.Image, targetW, targetH int) *image.RGBA {
	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	}

	targetAspect := float64(targetW) / float64(targetH)
	srcAspect := float64(srcW) / float64(srcH)

	cropRect := bounds
	if srcAspect > targetAspect {
		newW := int(float64(srcH) * targetAspect)
		dx := (srcW - newW) / 2
		cropRect = image.Rect(bounds.Min.X+dx, bounds.Min.Y, bounds.Min.X+dx+newW, bounds.Max.Y)
	} else if srcAspect < targetAspect {
		newH := int(float64(srcW) / targetAspect)
		dy := (srcH - newH) / 2
		cropRect = image.Rect(bounds.Min.X, bounds.Min.Y+dy, bounds.Max.X, bounds.Min.Y+dy+newH)
	}

	dst := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, cropRect, draw.Over, nil)
	return dst
}

func (a *App) clearCoverCacheLocked() {
	clear(a.imageOps)
	clear(a.failedImg)
}

func (a *App) pruneCoverOpsLocked() {
	visible := a.currentRenderGamesLocked()
	keep := make(map[string]struct{}, len(visible)+1)
	for _, g := range visible {
		keep[g.Id] = struct{}{}
	}
	if a.selectedGameID != "" {
		keep[a.selectedGameID] = struct{}{}
	}
	for id := range a.imageOps {
		if _, ok := keep[id]; !ok {
			delete(a.imageOps, id)
		}
	}
}

func (a *App) pruneConsoleCoverOpsLocked() {
	if !a.console.active || len(a.imageOps) == 0 {
		return
	}
	slots := a.console.visibleCarouselSlot
	if slots < consoleCarouselSlots {
		slots = consoleCarouselSlots
	}
	start, end := ConsoleCarouselWindow(a.console.nav.GameIndex, len(a.console.games), slots+2)
	keep := make(map[string]struct{}, end-start)
	for i := start; i < end; i++ {
		keep[a.console.games[i].Id] = struct{}{}
	}
	for id := range a.imageOps {
		if _, ok := keep[id]; !ok {
			delete(a.imageOps, id)
		}
	}
}

func (a *App) ensureCoverLoaded(game domain.UnifiedGame, w *app.Window, isDetail bool) (paint.ImageOp, bool) {
	a.mu.Lock()
	quality := a.coverQuality
	if quality == domain.CoverQualityNone && !isDetail {
		a.mu.Unlock()
		return paint.ImageOp{}, false
	}
	if op, ok := a.imageOps[game.Id]; ok {
		a.mu.Unlock()
		return op, true
	}
	if a.loadingImg[game.Id] || a.failedImg[game.Id] {
		a.mu.Unlock()
		return paint.ImageOp{}, false
	}
	a.loadingImg[game.Id] = true
	a.mu.Unlock()

	thumbW, thumbH := CoverThumbDimensions(quality)
	if isDetail || thumbW == 0 {
		thumbW, thumbH = 180, 270
	}

	go func(g domain.UnifiedGame, tw, th int) {
		a.decodeSem <- struct{}{}
		defer func() { <-a.decodeSem }()

		coverPath := g.CoverPath
		if coverPath == "" && a.services != nil && a.services.Library != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			resolved, _ := a.services.Library.EnsureCover(ctx, &g)
			cancel()
			coverPath = resolved
		}

		var img *image.RGBA
		var err error
		if coverPath != "" {
			img, err = decodeThumbnail(coverPath, tw, th)
		}

		a.mu.Lock()
		delete(a.loadingImg, g.Id)
		if coverPath != "" && coverPath != g.CoverPath {
			for i := range a.rawGames {
				if a.rawGames[i].Id == g.Id {
					a.rawGames[i].CoverPath = coverPath
					a.rawGames[i].CatalogCoverUrl = ""
					break
				}
			}
			for i := range a.allGames {
				if a.allGames[i].Id == g.Id {
					a.allGames[i].CoverPath = coverPath
					a.allGames[i].CatalogCoverUrl = ""
					break
				}
			}
			for i := range a.filtered {
				if a.filtered[i].Id == g.Id {
					a.filtered[i].CoverPath = coverPath
					a.filtered[i].CatalogCoverUrl = ""
					break
				}
			}
		}
		if err != nil || img == nil {
			a.failedImg[g.Id] = true
			a.mu.Unlock()
			return
		}
		imgOp := paint.NewImageOp(img)
		imgOp.Filter = paint.FilterLinear
		a.imageOps[g.Id] = imgOp
		remaining := len(a.loadingImg)
		a.mu.Unlock()

		if remaining == 0 {
			a.releasePostSyncMemory()
		}
		if w != nil {
			w.Invalidate()
		}
	}(game, thumbW, thumbH)

	return paint.ImageOp{}, false
}

// ensureConsoleHeroBackdrop decodes a tiny 96x144 RGBA thumbnail once per focused game
// so upscaling with FilterLinear yields a smooth blurred cinema backdrop at ~55 KB RAM.
func (a *App) ensureConsoleHeroBackdrop(game domain.UnifiedGame, w *app.Window) (paint.ImageOp, bool) {
	a.mu.Lock()
	if a.console.heroBackdropReady && a.console.heroBackdropID == game.Id {
		op := a.console.heroBackdropOp
		a.mu.Unlock()
		return op, true
	}
	if game.CoverPath == "" || a.console.heroBackdropLoading == game.Id {
		a.mu.Unlock()
		return paint.ImageOp{}, false
	}
	a.console.heroBackdropLoading = game.Id
	coverPath := game.CoverPath
	gameID := game.Id
	a.mu.Unlock()

	go func() {
		img, err := decodeThumbnail(coverPath, 96, 144)
		a.mu.Lock()
		if a.console.heroBackdropLoading == gameID {
			a.console.heroBackdropLoading = ""
		}
		if err == nil && img != nil && a.console.active {
			imgOp := paint.NewImageOp(img)
			imgOp.Filter = paint.FilterLinear
			a.console.heroBackdropID = gameID
			a.console.heroBackdropOp = imgOp
			a.console.heroBackdropReady = true
		}
		a.mu.Unlock()
		if w != nil {
			w.Invalidate()
		}
	}()

	return paint.ImageOp{}, false
}
