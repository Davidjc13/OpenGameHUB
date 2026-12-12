package ui

import (
	"context"
	"fmt"
	"image"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

func (a *App) layoutDetailDrawer(gtx layout.Context, w *app.Window, game domain.UnifiedGame, cols []domain.UserCollection, memberCols map[string]struct{}) layout.Dimensions {
	drawerW := gtx.Dp(310)
	gtx.Constraints.Min.X = drawerW
	gtx.Constraints.Max.X = drawerW

	paint.FillShape(gtx.Ops, a.pal.DrawerBg, clip.Rect{Max: gtx.Constraints.Max}.Op())

	return widget.Border{Color: a.pal.Border, Width: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(14)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				// Header
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body1(a.theme, i18n.T("Detail"))
								lbl.Color = a.pal.Text
								lbl.Font.Weight = font.Bold
								lbl.TextSize = ScaledSp(15, a.fontScale)
								return lbl.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								btn := material.Button(a.theme, &a.btnCloseDetail, "X")
								btn.Background = a.pal.SurfaceAlt
								btn.Color = a.pal.Text
								btn.TextSize = ScaledSp(12, a.fontScale)
								btn.Inset = layout.UniformInset(unit.Dp(6))
								return btn.Layout(gtx)
							}),
						)
					})
				}),
				// Scrollable detail body
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return material.List(a.theme, &a.detailList).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
						return a.layoutDetailBody(gtx, w, game, cols, memberCols)
					})
				}),
			)
		})
	})
}

func (a *App) layoutDetailBody(gtx layout.Context, w *app.Window, game domain.UnifiedGame, cols []domain.UserCollection, memberCols map[string]struct{}) layout.Dimensions {
	actionLabel := i18n.T("Install")
	if game.IsInstalled {
		actionLabel = i18n.T("Play")
	}
	favLabel := i18n.T("Favorite")
	if game.IsFavorite {
		favLabel = "* " + i18n.T("Favorites")
	}
	statusText := i18n.T("NotInstalled")
	if game.IsInstalled {
		statusText = i18n.T("Installed")
	}

	children := []layout.FlexChild{
		// Cover preview
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				cw, ch := gtx.Dp(180), gtx.Dp(270)
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(cw, ch))
					if imgOp, ok := a.ensureCoverLoaded(game, w, true); ok {
						return widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
					}
					paint.FillShape(gtx.Ops, a.pal.SurfaceAlt, clip.RRect{
						Rect: image.Rect(0, 0, cw, ch), SE: 8, SW: 8, NW: 8, NE: 8,
					}.Op(gtx.Ops))
					lbl := material.Caption(a.theme, game.Platform.Label())
					lbl.Color = a.pal.Muted
					return layout.Center.Layout(gtx, lbl.Layout)
				})
			})
		}),
		// Title
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.H6(a.theme, game.Title)
			lbl.Color = a.pal.Text
			lbl.Font.Weight = font.Bold
			lbl.TextSize = ScaledSp(16, a.fontScale)
			return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
		}),
		// Platform badge + install status + playtime
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			meta := fmt.Sprintf("%s  ·  %s  ·  %.1fh", game.Platform.Label(), statusText, float64(game.PlaytimeMinutes)/60.0)
			if len(game.AlternateListings) > 0 {
				meta += fmt.Sprintf(" (+%d)", len(game.AlternateListings))
			}
			lbl := material.Caption(a.theme, meta)
			lbl.Color = PlatformColor(game.Platform)
			lbl.TextSize = ScaledSp(12, a.fontScale)
			return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
		}),
	}

	if game.InstallPath != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, game.InstallPath)
			lbl.Color = a.pal.Muted
			lbl.TextSize = ScaledSp(11, a.fontScale)
			return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, lbl.Layout)
		}))
	}

	// Primary action row: Launch/Install + Favorite
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.btnLaunch, actionLabel)
					btn.Background = a.pal.Success
					btn.Color = DarkPalette.Text
					btn.TextSize = ScaledSp(13, a.fontScale)
					return btn.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.btnToggleFav, favLabel)
					if game.IsFavorite {
						btn.Background = a.pal.Warning
						btn.Color = DarkPalette.Bg
					} else {
						btn.Background = a.pal.SurfaceAlt
						btn.Color = a.pal.Text
					}
					btn.TextSize = ScaledSp(12, a.fontScale)
					return btn.Layout(gtx)
				}),
			)
		})
	}))

	// Multi-store switch button if grouped across multiple platforms
	if len(game.AlternateListings) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.btnChooseStore, fmt.Sprintf("Other Stores (%d)", len(game.AlternateListings)+1))
				btn.Background = a.pal.SurfaceAlt
				btn.Color = a.pal.Text
				btn.TextSize = ScaledSp(12, a.fontScale)
				return btn.Layout(gtx)
			})
		}))
	}

	// Open install folder
	if game.InstallPath != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.btnOpenFolder, i18n.T("OpenInstallFolder"))
				btn.Background = a.pal.SurfaceAlt
				btn.Color = a.pal.Text
				btn.TextSize = ScaledSp(12, a.fontScale)
				return btn.Layout(gtx)
			})
		}))
	}

	// Custom cover actions
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			btn := material.Button(a.theme, &a.btnChangeCover, i18n.T("ChangeCover"))
			btn.Background = a.pal.SurfaceAlt
			btn.Color = a.pal.Text
			btn.TextSize = ScaledSp(12, a.fontScale)
			return btn.Layout(gtx)
		})
	}))
	if game.HasCustomCover {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.btnResetCover, i18n.T("ResetCover"))
				btn.Background = a.pal.SurfaceAlt
				btn.Color = a.pal.Muted
				btn.TextSize = ScaledSp(12, a.fontScale)
				return btn.Layout(gtx)
			})
		}))
	}

	// Delete custom game
	if game.Platform == domain.PlatformCustom {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				btn := material.Button(a.theme, &a.btnDeleteCustom, i18n.T("RemoveCustomGame"))
				btn.Background = a.pal.Danger
				btn.Color = DarkPalette.Text
				btn.TextSize = ScaledSp(12, a.fontScale)
				return btn.Layout(gtx)
			})
		}))
	}

	// User collections membership toggles
	if len(cols) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, i18n.T("AddToCollection"))
			lbl.Color = a.pal.Muted
			lbl.TextSize = ScaledSp(11, a.fontScale)
			return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
		}))
		for i, col := range cols {
			if i >= len(a.detailColClicks) {
				break
			}
			idx := i
			c := col
			_, isMember := memberCols[c.Id]
			prefix := "[ ] "
			if isMember {
				prefix = "[x] "
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					btn := material.Button(a.theme, &a.detailColClicks[idx], prefix+c.Name)
					if isMember {
						btn.Background = a.pal.Accent
						btn.Color = DarkPalette.Text
					} else {
						btn.Background = a.pal.SurfaceAlt
						btn.Color = a.pal.Text
					}
					btn.TextSize = ScaledSp(12, a.fontScale)
					btn.Inset = layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5), Left: unit.Dp(8), Right: unit.Dp(8)}
					return btn.Layout(gtx)
				})
			}))
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (a *App) pickAndSetCustomCover(w *app.Window, game domain.UnifiedGame) {
	go func() {
		filePath, ok := winapi.OpenFileDialog(
			i18n.T("ChangeCover"),
			"Image Files (*.jpg;*.jpeg;*.png;*.webp)", "*.jpg;*.jpeg;*.png;*.webp",
			"All Files (*.*)", "*.*",
		)
		if !ok || filePath == "" {
			return
		}
		gCopy := game
		err := a.svc.SetCustomCover(&gCopy, filePath)
		a.mu.Lock()
		if err != nil {
			a.statusMsg = "Cover error: " + err.Error()
		} else {
			delete(a.imageOps, gCopy.Id)
			delete(a.failedImg, gCopy.Id)
			for i := range a.rawGames {
				if a.rawGames[i].Id == gCopy.Id {
					a.rawGames[i].CoverPath = gCopy.CoverPath
					a.rawGames[i].HasCustomCover = true
				}
			}
			a.rebuildGroupedAndFilterLocked()
			a.statusMsg = "Updated custom cover for " + gCopy.Title
		}
		a.mu.Unlock()
		w.Invalidate()
	}()
}

func (a *App) resetCustomCoverAsync(w *app.Window, game domain.UnifiedGame) {
	go func() {
		gCopy := game
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		newPath, err := a.svc.ResetCustomCover(ctx, &gCopy)
		cancel()

		a.mu.Lock()
		if err != nil {
			a.statusMsg = "Reset cover error: " + err.Error()
		} else {
			delete(a.imageOps, gCopy.Id)
			delete(a.failedImg, gCopy.Id)
			for i := range a.rawGames {
				if a.rawGames[i].Id == gCopy.Id {
					a.rawGames[i].CoverPath = newPath
					a.rawGames[i].HasCustomCover = false
				}
			}
			a.rebuildGroupedAndFilterLocked()
			a.statusMsg = "Reset cover for " + gCopy.Title
		}
		a.mu.Unlock()
		w.Invalidate()
	}()
}
