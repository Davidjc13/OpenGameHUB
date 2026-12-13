package ui

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

// layoutGrid renders Avalonia's centered, vertically-clipped full-bleed poster grid (CenteredWrapPanel + GameGridCard).
func (a *App) layoutGrid(gtx layout.Context, w *app.Window, games []domain.UnifiedGame, selectedID string, metrics GridMetrics) layout.Dimensions {
	if len(games) == 0 {
		lbl := material.Body1(a.theme, i18n.T("ShowingGamesCount"))
		lbl.Color = a.pal.Muted
		lbl.TextSize = ScaledSp(14, a.fontScale)
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	availW := gtx.Constraints.Max.X
	availH := gtx.Constraints.Max.Y
	if availW <= 0 || availH <= 0 {
		return layout.Dimensions{}
	}

	cols := metrics.Columns
	if cols < 1 {
		cols = 1
	}
	cardW := gtx.Dp(unit.Dp(metrics.CardWidth))
	coverH := gtx.Dp(unit.Dp(metrics.CoverHeight))
	if cardW < 80 {
		cardW = gtx.Dp(DefCardSize)
		coverH = int(float64(cardW) * CoverAspect)
	}
	gap := gtx.Dp(12)

	// CenteredWrapPanel horizontal centering: center the full-row column track, keeping partial last row left-aligned.
	fullRowW := cols*cardW + (cols-1)*gap
	leftPad := (availW - fullRowW) / 2
	if leftPad < 0 {
		leftPad = 0
	}

	// Clip strictly to the grid viewport so a partial preview row clips cleanly like Avalonia.
	vpClip := clip.Rect{Max: image.Pt(availW, availH)}.Push(gtx.Ops)
	defer vpClip.Pop()

	rows := (len(games) + cols - 1) / cols
	y := 0
	for r := 0; r < rows; r++ {
		if y >= availH {
			break
		}
		x := leftPad
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx >= len(games) {
				break
			}
			game := games[idx]
			off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(cardW, coverH))
			a.layoutGameGridCard(cgtx, w, game, idx, game.Id == selectedID, cardW, coverH)
			off.Pop()
			x += cardW + gap
		}
		y += coverH + gap
	}

	return layout.Dimensions{Size: image.Pt(availW, availH)}
}

func distinctAlternatePlatforms(game domain.UnifiedGame) []domain.Platform {
	if len(game.AlternateListings) == 0 {
		return nil
	}
	seen := map[domain.Platform]bool{game.Platform: true}
	var others []domain.Platform
	for _, alt := range game.AlternateListings {
		if seen[alt.Platform] {
			continue
		}
		seen[alt.Platform] = true
		others = append(others, alt.Platform)
	}
	sort.Slice(others, func(i, j int) bool {
		return strings.ToLower(others[i].Label()) < strings.ToLower(others[j].Label())
	})
	return others
}

// AlsoOnBadgeLabel formats deduplicated secondary platforms for multi-store listings.
// When compact is true (grid cards), 1 alternate renders as "+Game Pass" and 2+ render as "+N".
// When compact is false (list cards / detail drawer), all distinct labels render as "+Epic, Game Pass".
func AlsoOnBadgeLabel(game domain.UnifiedGame, compact bool) string {
	others := distinctAlternatePlatforms(game)
	if len(others) == 0 {
		return ""
	}
	if compact {
		if len(others) == 1 {
			return "+" + others[0].Label()
		}
		return fmt.Sprintf("+%d", len(others))
	}
	names := make([]string, len(others))
	for i, p := range others {
		names[i] = p.Label()
	}
	return "+" + strings.Join(names, ", ")
}

func alsoOnBadgeLabel(game domain.UnifiedGame, compact bool) string {
	return AlsoOnBadgeLabel(game, compact)
}

// layoutGameGridCard implements Controls/GameGridCard.axaml 1:1:
// full-bleed rounded poster (Radius 14), non-installed dim overlay, top-left favorite star pill,
// bottom 124dp gradient scrim with colored platform badge + alternate store badge + 2-line white title,
// and hover/selected overlay with centered Primary Play/Install + top-right Heart & Settings icon buttons.
func (a *App) layoutGameGridCard(
	gtx layout.Context,
	w *app.Window,
	game domain.UnifiedGame,
	idx int,
	selected bool,
	cardW, cardH int,
) layout.Dimensions {
	cardClick := &a.cardClicks[idx]
	playClick := &a.cardPlayClicks[idx]
	favClick := &a.cardFavClicks[idx]
	manageClick := &a.cardManageClicks[idx]

	hovered := cardClick.Hovered() || playClick.Hovered() || favClick.Hovered() || manageClick.Hovered()
	showActions := hovered || selected

	radius := gtx.Dp(RadiusCard)
	rr := clip.RRect{Rect: image.Rect(0, 0, cardW, cardH), NW: radius, NE: radius, SW: radius, SE: radius}

	return layout.Stack{}.Layout(gtx,
		// Base hit layer + poster visual
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))
			return cardClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))
				st := rr.Push(gtx.Ops)

				// Cover background + cover image or platform placeholder
				paint.FillShape(gtx.Ops, a.pal.BgCover, clip.Rect{Max: image.Pt(cardW, cardH)}.Op())
				if imgOp, ok := a.ensureCoverLoaded(game, w, false); ok {
					imgGtx := gtx
					imgGtx.Constraints = layout.Exact(image.Pt(cardW, cardH))
					widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(imgGtx)
				} else {
					paint.FillShape(gtx.Ops, PlatformPlaceholderColor(game.Platform, game.IsInstalled), clip.Rect{Max: image.Pt(cardW, cardH)}.Op())
					lbl := material.Caption(a.theme, game.Platform.Label())
					lbl.Color = a.pal.Muted
					lbl.TextSize = ScaledSp(12, a.fontScale)
					layout.Center.Layout(gtx, lbl.Layout)
				}

				// Dim cloud/uninstalled games (exact Avalonia OverlayDim)
				if !game.IsInstalled {
					paint.FillShape(gtx.Ops, a.pal.OverlayDim, clip.Rect{Max: image.Pt(cardW, cardH)}.Op())
				}

				// Subtle dark wash when hover actions are visible so centered button pops
				if showActions {
					paint.FillShape(gtx.Ops, color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x48}, clip.Rect{Max: image.Pt(cardW, cardH)}.Op())
				}

				// Bottom gradient scrim (up to 124dp tall)
				scrimH := gtx.Dp(124)
				if maxScrim := (cardH * 62) / 100; scrimH > maxScrim {
					scrimH = maxScrim
				}
				paintVerticalGradient(gtx.Ops, image.Rect(0, cardH-scrimH, cardW, cardH), []gradientStop{
					{Offset: 0.0, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x00}},
					{Offset: 0.45, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x99}},
					{Offset: 1.0, Color: color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xF2}},
				})

				// Anchor bottom badges + title to bottom-left and favorite star to top-left on EVERY card.
				gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))
				layout.SW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Bottom: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									badges := []layout.FlexChild{
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return a.avaloniaBadge(gtx, PlatformColor(game.Platform), a.pal.TextOnCover, game.Platform.Label())
										}),
									}
									if alsoOn := alsoOnBadgeLabel(game, true); alsoOn != "" {
										badges = append(badges,
											layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return a.avaloniaBadge(gtx, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xCC}, a.pal.TextOnCover, alsoOn)
											}),
										)
									}
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, badges...)
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(a.theme, game.Title)
								lbl.Color = a.pal.TextOnCover
								lbl.Font.Weight = font.SemiBold
								lbl.TextSize = ScaledSp(14, a.fontScale)
								lbl.MaxLines = 2
								return lbl.Layout(gtx)
							}),
						)
					})
				})

				// Top-left favorite mark (gold star on translucent dark pill)
				if game.IsFavorite {
					gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))
					layout.NW.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(8), Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							sz := gtx.Dp(28)
							br := gtx.Dp(RadiusButton)
							paint.FillShape(gtx.Ops, color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0x99}, clip.RRect{
								Rect: image.Rect(0, 0, sz, sz), NW: br, NE: br, SW: br, SE: br,
							}.Op(gtx.Ops))
							cgtx := gtx
							cgtx.Constraints = layout.Exact(image.Pt(sz, sz))
							return layout.Center.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
								return DrawIcon(gtx, IconStar, unit.Dp(14), a.pal.Favorite)
							})
						})
					})
				}

				st.Pop()

				// Outer 2dp border (Accent when selected, subtle border on hover)
				if selected {
					paint.FillShape(gtx.Ops, a.pal.Accent, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
				} else if hovered {
					paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
				}

				return layout.Dimensions{Size: image.Pt(cardW, cardH)}
			})
		}),
		// Interactive Hover / Selected Overlay (top-right Heart & Settings + centered Primary Play/Install)
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !showActions {
				return layout.Dimensions{}
			}
			gtx.Constraints = layout.Exact(image.Pt(cardW, cardH))
			pillBg := color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xCC}

			// Top-right action icons
			layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					favIcon := IconHeartOutline
					favCol := a.pal.TextOnCover
					if game.IsFavorite {
						favIcon = IconHeart
						favCol = a.pal.Favorite
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaIconBtn(gtx, favClick, favIcon, pillBg, favCol, unit.Dp(34))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaIconBtn(gtx, manageClick, IconSettings, pillBg, a.pal.TextOnCover, unit.Dp(34))
						}),
					)
				})
			})

			// Centered Primary Play / Install button (positioned slightly above the bottom scrim)
			actionLabel := i18n.T("Install")
			if game.IsInstalled {
				actionLabel = i18n.T("Play")
			}
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.avaloniaPrimaryBtn(gtx, playClick, actionLabel)
				})
			})

			return layout.Dimensions{Size: image.Pt(cardW, cardH)}
		}),
	)
}

// layoutListView renders Controls/GameListCard.axaml 1:1:
// rounded horizontal cards (Radius 14, Padding 12,10), 72x108 rounded cover with OverlayDim,
// platform + alternate badges + star + SemiBold title + status/playtime,
// and right-aligned Ghost Play/Install + Heart + Settings buttons.
func (a *App) layoutListView(gtx layout.Context, w *app.Window, games []domain.UnifiedGame, selectedID string) layout.Dimensions {
	if len(games) == 0 {
		lbl := material.Body1(a.theme, i18n.T("ShowingGamesCount"))
		lbl.Color = a.pal.Muted
		lbl.TextSize = ScaledSp(14, a.fontScale)
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	return material.List(a.theme, &a.gridList).Layout(gtx, len(games), func(gtx layout.Context, idx int) layout.Dimensions {
		game := games[idx]
		selected := game.Id == selectedID
		return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return a.layoutGameListCard(gtx, w, game, idx, selected)
		})
	})
}

func (a *App) layoutGameListCard(gtx layout.Context, w *app.Window, game domain.UnifiedGame, idx int, selected bool) layout.Dimensions {
	cardClick := &a.cardClicks[idx]
	playClick := &a.cardPlayClicks[idx]
	favClick := &a.cardFavClicks[idx]
	manageClick := &a.cardManageClicks[idx]

	hovered := cardClick.Hovered() || playClick.Hovered() || favClick.Hovered() || manageClick.Hovered()
	bg := a.pal.Surface
	if selected {
		bg = a.pal.BgSelected
	} else if hovered {
		bg = a.pal.CardHover
	}
	borderCol := a.pal.Border
	borderW := float32(gtx.Dp(1))
	if selected {
		borderCol = a.pal.Accent
		borderW = float32(gtx.Dp(2))
	}

	actionLabel := i18n.T("Install")
	if game.IsInstalled {
		actionLabel = i18n.T("Play")
	}
	statusText := i18n.T("NotInstalled")
	if game.IsInstalled {
		statusText = i18n.T("Installed")
	}
	if game.PlaytimeMinutes > 0 {
		h := game.PlaytimeMinutes / 60
		m := game.PlaytimeMinutes % 60
		statusText = fmt.Sprintf("%s  ·  %s", statusText, i18n.T("PlaytimePlayed", h, m))
	}

	r := gtx.Dp(RadiusCard)
	return layout.Stack{}.Layout(gtx,
		// Base card surface + full-row selection click area
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return cardClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				sz := gtx.Constraints.Min
				rr := clip.RRect{Rect: image.Rect(0, 0, sz.X, sz.Y), NW: r, NE: r, SW: r, SE: r}
				paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
				paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())
				return layout.Dimensions{Size: sz}
			})
		}),
		// Foreground row content
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					// Left 72x108 rounded cover
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						tw, th := gtx.Dp(72), gtx.Dp(108)
						gtx.Constraints = layout.Exact(image.Pt(tw, th))
						cr := gtx.Dp(RadiusCover)
						crr := clip.RRect{Rect: image.Rect(0, 0, tw, th), NW: cr, NE: cr, SW: cr, SE: cr}
						st := crr.Push(gtx.Ops)
						paint.FillShape(gtx.Ops, a.pal.BgCover, clip.Rect{Max: image.Pt(tw, th)}.Op())
						if imgOp, ok := a.ensureCoverLoaded(game, w, false); ok {
							widget.Image{Src: imgOp, Fit: widget.Cover}.Layout(gtx)
						} else {
							paint.FillShape(gtx.Ops, PlatformPlaceholderColor(game.Platform, game.IsInstalled), clip.Rect{Max: image.Pt(tw, th)}.Op())
						}
						if !game.IsInstalled {
							paint.FillShape(gtx.Ops, a.pal.OverlayDim, clip.Rect{Max: image.Pt(tw, th)}.Op())
						}
						st.Pop()
						return layout.Dimensions{Size: image.Pt(tw, th)}
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(14)}.Layout),
					// Center metadata stack
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
									if game.IsFavorite {
										badges = append(badges,
											layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return DrawIcon(gtx, IconStar, unit.Dp(13), a.pal.Favorite)
											}),
										)
									}
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, badges...)
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body1(a.theme, game.Title)
								lbl.Color = a.pal.Text
								lbl.Font.Weight = font.SemiBold
								lbl.TextSize = ScaledSp(14, a.fontScale)
								lbl.MaxLines = 1
								return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, lbl.Layout)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Caption(a.theme, statusText)
								lbl.Color = a.pal.Muted
								lbl.TextSize = ScaledSp(11, a.fontScale)
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					// Right action buttons: Ghost Play/Install (MinWidth 88) + Heart + Settings
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						favIcon := IconHeartOutline
						favCol := a.pal.Muted
						if game.IsFavorite {
							favIcon = IconHeart
							favCol = a.pal.Favorite
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								minW := gtx.Dp(88)
								gtx.Constraints.Min.X = minW
								return a.avaloniaGhostBtn(gtx, playClick, actionLabel)
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.avaloniaIconBtn(gtx, favClick, favIcon, color.NRGBA{}, favCol, unit.Dp(36))
							}),
							layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.avaloniaIconBtn(gtx, manageClick, IconSettings, color.NRGBA{}, a.pal.Muted, unit.Dp(36))
							}),
						)
					}),
				)
			})
		}),
	)
}
