package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"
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

// layoutFloatingDetailDrawer renders Avalonia's right-aligned floating DetailDrawer overlay
// (340dp wide or adaptive on compact windows, Radius 16, BgPanel, soft left drop shadow).
func (a *App) layoutFloatingDetailDrawer(gtx layout.Context, w *app.Window, game domain.UnifiedGame, cols []domain.UserCollection, memberCols map[string]struct{}) layout.Dimensions {
	availW := gtx.Constraints.Max.X
	availH := gtx.Constraints.Max.Y
	drawerW := gtx.Dp(340)
	maxDrawerW := availW - gtx.Dp(24)
	if maxDrawerW < gtx.Dp(260) {
		maxDrawerW = availW
	}
	if drawerW > maxDrawerW {
		drawerW = maxDrawerW
	}
	if drawerW <= 0 || availH <= 0 {
		return layout.Dimensions{}
	}

	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// Paint soft left drop shadow outside the drawer edge
		paintLeftShadow(gtx.Ops, 0, availH, gtx.Dp(28))

		r := clampCornerRadius(gtx.Dp(RadiusPanelLg), drawerW, availH)
		rr := clip.RRect{Rect: image.Rect(0, 0, drawerW, availH), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, a.pal.DrawerBg, rr.Op(gtx.Ops))
		paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())

		// Reset Min constraints so availH never leaks into inner children.
		gtx.Constraints = layout.Constraints{
			Min: image.Point{},
			Max: image.Pt(drawerW, availH),
		}

		layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(16), Left: unit.Dp(18), Right: unit.Dp(18)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				// Header row: "Details" + crisp 32x32dp close icon button
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body1(a.theme, i18n.T("Detail"))
								lbl.Color = a.pal.Text
								lbl.Font.Weight = font.SemiBold
								lbl.TextSize = ScaledSp(15, a.fontScale)
								return lbl.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.avaloniaIconBtn(gtx, &a.btnCloseDetail, IconClose, color.NRGBA{}, a.pal.Muted, unit.Dp(32))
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
		return layout.Dimensions{Size: image.Pt(drawerW, availH)}
	})
}

func (a *App) layoutDetailBody(gtx layout.Context, w *app.Window, game domain.UnifiedGame, cols []domain.UserCollection, memberCols map[string]struct{}) layout.Dimensions {
	actionLabel := i18n.T("Install")
	if game.IsInstalled {
		actionLabel = i18n.T("Play")
	}
	statusText := i18n.T("NotInstalled")
	if game.IsInstalled {
		statusText = i18n.T("Installed")
	}

	children := []layout.FlexChild{
		// Cover preview framed in cover-frame-lg (200x300, Radius 12)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				cw, ch := gtx.Dp(200), gtx.Dp(300)
				if gtx.Constraints.Max.X < cw {
					cw = gtx.Constraints.Max.X
					ch = int(float64(cw) * 1.5)
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y = 0
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(cw, ch))
					r := gtx.Dp(RadiusCover)
					rr := clip.RRect{Rect: image.Rect(0, 0, cw, ch), NW: r, NE: r, SW: r, SE: r}
					st := rr.Push(gtx.Ops)
					paint.FillShape(gtx.Ops, a.pal.BgCover, clip.Rect{Max: image.Pt(cw, ch)}.Op())
					if imgOp, ok := a.ensureCoverLoaded(game, w, true); ok {
						widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
					} else {
						paint.FillShape(gtx.Ops, PlatformPlaceholderColor(game.Platform, game.IsInstalled), clip.Rect{Max: image.Pt(cw, ch)}.Op())
						lbl := material.Caption(a.theme, game.Platform.Label())
						lbl.Color = a.pal.Muted
						lbl.TextSize = ScaledSp(12, a.fontScale)
						layout.Center.Layout(gtx, lbl.Layout)
					}
					if !game.IsInstalled {
						paint.FillShape(gtx.Ops, a.pal.OverlayDim, clip.Rect{Max: image.Pt(cw, ch)}.Op())
					}
					st.Pop()
					return layout.Dimensions{Size: image.Pt(cw, ch)}
				})
			})
		}),
		// Platform badge + optional "Also on" badge
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				badges := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaBadge(gtx, PlatformColor(game.Platform), a.pal.TextOnCover, game.Platform.Label())
					}),
				}
				if alsoOn := alsoOnBadgeLabel(game, false); alsoOn != "" {
					badges = append(badges,
						layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaBadge(gtx, a.pal.SurfaceAlt, a.pal.Muted, alsoOn)
						}),
					)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, badges...)
			})
		}),
		// Title
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.H6(a.theme, game.Title)
			lbl.Color = a.pal.Text
			lbl.Font.Weight = font.SemiBold
			lbl.TextSize = ScaledSp(16, a.fontScale)
			lbl.MaxLines = 2
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, lbl.Layout)
		}),
		// Status + Playtime line
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			meta := statusText
			if game.PlaytimeMinutes > 0 {
				h := game.PlaytimeMinutes / 60
				m := game.PlaytimeMinutes % 60
				meta = fmt.Sprintf("%s  ·  %s", statusText, i18n.T("PlaytimePlayed", h, m))
			}
			lbl := material.Caption(a.theme, meta)
			lbl.Color = a.pal.Muted
			lbl.TextSize = ScaledSp(12, a.fontScale)
			return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
		}),
	}

	if game.InstallPath != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, game.InstallPath)
			lbl.Color = a.pal.Muted
			lbl.TextSize = ScaledSp(11, a.fontScale)
			lbl.MaxLines = 2
			return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, lbl.Layout)
		}))
	}

	// Primary action row matching Avalonia MainWindow.axaml (343-376):
	// [Flexed(1) Primary Play/Install] + 8dp + [36x36 Heart] + (if alternates: 8dp + [36x36 Settings/ChooseStore])
	hasAlternates := len(distinctAlternatePlatforms(game)) > 0
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := []layout.FlexChild{
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaPrimaryBtn(gtx, &a.btnLaunch, actionLabel)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					icon := IconHeartOutline
					col := a.pal.Muted
					bg := a.pal.SurfaceAlt
					if game.IsFavorite {
						icon = IconHeart
						col = a.pal.Favorite
					}
					return a.avaloniaIconBtn(gtx, &a.btnToggleFav, icon, bg, col, unit.Dp(36))
				}),
			}
			if hasAlternates {
				row = append(row,
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.btnChooseStore, IconSettings, a.pal.SurfaceAlt, a.pal.Text, unit.Dp(36))
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}))

	// Subtle divider
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(1)
			paint.FillShape(gtx.Ops, a.pal.Border, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, h)}.Op())
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		})
	}))

	// Quiet action rows matching Avalonia DetailDrawer
	if game.InstallPath != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.avaloniaQuietBtn(gtx, &a.btnOpenFolder, i18n.T("OpenInstallFolder"), a.pal.TextSidebar)
			})
		}))
	}

	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.avaloniaQuietBtn(gtx, &a.btnChangeCover, i18n.T("ChangeCover"), a.pal.TextSidebar)
		})
	}))

	if game.HasCustomCover {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.avaloniaQuietBtn(gtx, &a.btnResetCover, i18n.T("ResetCover"), a.pal.Muted)
			})
		}))
	}

	if game.Platform == domain.PlatformCustom {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.avaloniaQuietBtn(gtx, &a.btnDeleteCustom, i18n.T("RemoveFromLibrary"), a.pal.Danger)
			})
		}))
	}

	// User collections membership checkboxes
	if len(cols) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(a.theme, strings.ToUpper(i18n.T("Collections")))
			lbl.Color = a.pal.Muted
			lbl.Font.Weight = font.SemiBold
			lbl.TextSize = ScaledSp(11, a.fontScale)
			return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
		}))
		for i, col := range cols {
			if i >= len(a.detailColClicks) {
				break
			}
			idx := i
			c := col
			_, isMember := memberCols[c.Id]
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.avaloniaCheckRow(gtx, &a.detailColClicks[idx], c.Name, isMember)
			}))
		}
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (a *App) pickAndSetCustomCover(w *app.Window, game domain.UnifiedGame) {
	go func() {
		filePath, ok := winapi.OpenFileDialog(
			i18n.T("ChangeCoverDialogTitle"),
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
			a.statusMsg = i18n.T("CoverUpdateFailedDetail", err.Error())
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
			a.statusMsg = i18n.T("CoverUpdated", gCopy.Title)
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
			a.statusMsg = i18n.T("CoverUpdateFailedDetail", err.Error())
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
			if newPath == "" {
				a.statusMsg = i18n.T("CoverResetNoReplacement", gCopy.Title)
			} else {
				a.statusMsg = i18n.T("CoverReset", gCopy.Title)
			}
		}
		a.mu.Unlock()
		w.Invalidate()
	}()
}
