package ui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/console"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

// layoutConsoleFooterDock renders the bottom-left MediaDock (Prev / Play-Pause with hold-X charge arc / Next / Volume / Track)
// plus bottom-right carousel index & clock.
func (a *App) layoutConsoleFooterDock(gtx layout.Context, nav console.NavigationState, m application.MediaSnapshot, charging bool, chargeProg float64, totalGames int) layout.Dimensions {
	if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
	}
	trackTitle := m.Title
	if trackTitle == "" {
		trackTitle = i18n.T("ConsoleMediaGuideTitle")
	}
	trackSub := m.Artist
	if trackSub == "" {
		trackSub = m.SourceApp
	}
	volIcon := IconVolume
	volLabel := fmt.Sprintf("%d%%", m.Volume)
	if m.Muted {
		volIcon = IconMute
		volLabel = i18n.T("MediaMuted")
	}
	playIcon := IconPlay
	if m.IsPlaying {
		playIcon = IconPause
	}

	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dockMaxW := gtx.Dp(520)
			if maxAllowed := gtx.Constraints.Max.X - gtx.Dp(200); maxAllowed > 0 && dockMaxW > maxAllowed {
				dockMaxW = maxAllowed
			}
			if dockMaxW > gtx.Constraints.Max.X {
				dockMaxW = gtx.Constraints.Max.X
			}
			if dockMaxW < 0 {
				dockMaxW = 0
			}
			dockGtx := gtx
			dockGtx.Constraints.Min = image.Point{}
			dockGtx.Constraints.Max.X = dockMaxW

			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(12), Right: unit.Dp(14)}.Layout(dockGtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.console.btnMediaPrev, IconPrev, color.NRGBA{}, DarkPalette.Text, unit.Dp(32))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(40)
						hr := clampConsoleRadius(sz/2, sz, sz)
						return a.console.btnMediaToggle.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(sz, sz))
							bg := DarkPalette.Accent
							if a.console.btnMediaToggle.Hovered() {
								bg = DarkPalette.AccentHover
							}
							paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(0, 0, sz, sz), NW: hr, NE: hr, SW: hr, SE: hr}.Op(gtx.Ops))
							layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Point{}
								return DrawIcon(gtx, playIcon, unit.Dp(18), DarkPalette.TextOnCover)
							})
							if charging && chargeProg > 0 {
								cx := float32(sz) / 2
								DrawArcRing(gtx.Ops, cx, cx, cx-float32(gtx.Dp(2)), float32(gtx.Dp(3)), -90, chargeProg*360, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
							}
							return layout.Dimensions{Size: image.Pt(sz, sz)}
						})
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.console.btnMediaNext, IconNext, color.NRGBA{}, DarkPalette.Text, unit.Dp(32))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaIconBtn(gtx, &a.console.btnMute, volIcon, color.NRGBA{}, DarkPalette.Muted, unit.Dp(30))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Caption(a.theme, volLabel)
						lbl.Color = DarkPalette.Muted
						lbl.TextSize = unit.Sp(12)
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.console.btnMediaPill.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							var rows []layout.FlexChild
							rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := material.Body2(a.theme, truncate(trackTitle, 28))
								lbl.Color = DarkPalette.Text
								lbl.Font.Weight = font.SemiBold
								lbl.TextSize = unit.Sp(12)
								lbl.MaxLines = 1
								return lbl.Layout(gtx)
							}))
							if trackSub != "" {
								rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.Caption(a.theme, truncate(trackSub, 28))
									lbl.Color = DarkPalette.Muted
									lbl.TextSize = unit.Sp(10)
									lbl.MaxLines = 1
									return lbl.Layout(gtx)
								}))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
						})
					}),
				)
			})
			call := macro.Stop()
			r := clampConsoleRadius(gtx.Dp(18), dims.Size.X, dims.Size.Y)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0x1A, G: 0x20, B: 0x30, A: 0xCC}, rr.Op(gtx.Ops))
			borderCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x26}
			borderW := float32(gtx.Dp(1))
			if nav.Menu == console.RegionMedia {
				borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
				borderW = float32(gtx.Dp(2))
			}
			paint.FillShape(gtx.Ops, borderCol, clip.Stroke{Path: rr.Path(gtx.Ops), Width: borderW}.Op())
			call.Add(gtx.Ops)
			return dims
		}),
		layout.Rigid(layout.Spacer{Width: unit.Dp(20)}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			meta := time.Now().Format("15:04")
			if totalGames > 0 {
				meta = fmt.Sprintf("%d / %d   ·   %s", nav.GameIndex+1, totalGames, meta)
			}
			lbl := material.Body2(a.theme, meta)
			lbl.Color = DarkPalette.Muted
			lbl.Font.Weight = font.Medium
			lbl.TextSize = unit.Sp(13)
			lbl.MaxLines = 1
			return lbl.Layout(gtx)
		}),
	)
}

func (a *App) layoutConsoleVolumeOSD(gtx layout.Context, m application.MediaSnapshot) layout.Dimensions {
	icon := IconVolume
	text := fmt.Sprintf("%s  %d%%", m.OSDText, m.Volume)
	if m.Muted {
		icon = IconMute
		text = i18n.T("MediaMuted")
	}
	innerGtx := gtx
	innerGtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(12), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return DrawIcon(gtx, icon, unit.Dp(16), DarkPalette.Accent)
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Body2(a.theme, text)
						lbl.Color = DarkPalette.Text
						lbl.Font.Weight = font.SemiBold
						return lbl.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				wPx, hPx := gtx.Dp(180), gtx.Dp(6)
				fillW := wPx * m.Volume / 100
				if m.Muted || fillW < 0 {
					fillW = 0
				}
				if fillW > wPx {
					fillW = wPx
				}
				trackR := clampConsoleRadius(hPx/2, wPx, hPx)
				paint.FillShape(gtx.Ops, DarkPalette.Border, clip.RRect{Rect: image.Rect(0, 0, wPx, hPx), SE: trackR, SW: trackR, NW: trackR, NE: trackR}.Op(gtx.Ops))
				if fillW > 0 {
					fillR := clampConsoleRadius(hPx/2, fillW, hPx)
					paint.FillShape(gtx.Ops, DarkPalette.Accent, clip.RRect{Rect: image.Rect(0, 0, fillW, hPx), SE: fillR, SW: fillR, NW: fillR, NE: fillR}.Op(gtx.Ops))
				}
				return layout.Dimensions{Size: image.Pt(wPx, hPx)}
			}),
		)
	})
	call := macro.Stop()
	r := clampConsoleRadius(gtx.Dp(14), dims.Size.X, dims.Size.Y)
	rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xEC}, rr.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	call.Add(gtx.Ops)
	return dims
}

// layoutConsoleMediaGuide renders the 720dp Radius-24 4-column MediaGuide overlay.
func (a *App) layoutConsoleMediaGuide(gtx layout.Context, m application.MediaSnapshot) layout.Dimensions {
	paint.Fill(gtx.Ops, color.NRGBA{R: 0x0B, G: 0x0D, B: 0x12, A: 0xBB})
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		wPx := gtx.Dp(720)
		if maxW := gtx.Constraints.Max.X - gtx.Dp(48); maxW > 0 && wPx > maxW {
			wPx = maxW
		}
		if wPx < 0 {
			wPx = 0
		}
		gtx.Constraints.Min = image.Pt(wPx, 0)
		gtx.Constraints.Max.X = wPx

		track := m.Title
		if track == "" {
			track = "System Media"
		}
		sub := m.Artist
		if sub == "" {
			sub = m.SourceApp
		}
		toggleTxt := i18n.T("MediaPlay")
		toggleIcon := IconPlay
		if m.IsPlaying {
			toggleTxt = i18n.T("MediaPause")
			toggleIcon = IconPause
		}
		volTxt := fmt.Sprintf("%s: %d%%", i18n.T("MediaVolume"), m.Volume)
		if m.Muted {
			volTxt = i18n.T("MediaMuted")
		}

		macro := op.Record(gtx.Ops)
		dims := layout.UniformInset(unit.Dp(26)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							lbl := material.H5(a.theme, i18n.T("ConsoleMediaGuideTitle"))
							lbl.Color = DarkPalette.Text
							lbl.Font.Weight = font.Bold
							return lbl.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consoleRoundPill(gtx, &a.console.btnGuideClose, i18n.T("ConsoleMediaGuideClose"), false, false, unit.Dp(18), unit.Dp(36))
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body1(a.theme, track)
					lbl.Color = DarkPalette.Text
					lbl.Font.Weight = font.SemiBold
					return lbl.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Caption(a.theme, sub)
					lbl.Color = DarkPalette.Muted
					return lbl.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMediaPrev, IconPrev, i18n.T("MediaPrevious"), false)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMediaToggle, toggleIcon, toggleTxt, true)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMediaNext, IconNext, i18n.T("MediaNext"), false)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.consoleMediaGuideCard(gtx, &a.console.btnMute, IconMute, i18n.T("ConsoleMediaGuideMute"), m.Muted)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X > 0 && gtx.Constraints.Max.X < 1<<20 {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consoleRoundPill(gtx, &a.console.btnVolDown, "LT -", false, false, unit.Dp(16), unit.Dp(36))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.Caption(a.theme, volTxt)
									lbl.Color = DarkPalette.Muted
									return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									prog := float32(m.Volume) / 100.0
									if m.Muted {
										prog = 0
									}
									return a.avaloniaProgressBar(gtx, unit.Dp(8), prog)
								}),
							)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.consoleRoundPill(gtx, &a.console.btnVolUp, "+ RT", false, false, unit.Dp(16), unit.Dp(36))
						}),
					)
				}),
			)
		})
		call := macro.Stop()
		r := clampConsoleRadius(gtx.Dp(24), dims.Size.X, dims.Size.Y)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xF5}, rr.Op(gtx.Ops))
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		call.Add(gtx.Ops)
		return dims
	})
}

func (a *App) consoleMediaGuideCard(gtx layout.Context, click *widget.Clickable, icon IconKind, label string, highlight bool) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := color.NRGBA{R: 0x1B, G: 0x21, B: 0x30, A: 0xFF}
		if highlight {
			bg = DarkPalette.Accent
		} else if click.Hovered() {
			bg = DarkPalette.CardHover
		}
		innerGtx := gtx
		innerGtx.Constraints.Min = image.Point{}
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(16), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return DrawIcon(gtx, icon, unit.Dp(22), DarkPalette.TextOnCover)
				}),
				layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lbl := material.Body2(a.theme, label)
					lbl.Color = DarkPalette.TextOnCover
					lbl.Font.Weight = font.Medium
					lbl.TextSize = unit.Sp(13)
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				}),
			)
		})
		call := macro.Stop()
		origW, origH := dims.Size.X, dims.Size.Y
		if gtx.Constraints.Max.X > dims.Size.X && gtx.Constraints.Max.X < 10000 {
			dims.Size.X = gtx.Constraints.Max.X
		}
		if minH := gtx.Dp(76); dims.Size.Y < minH {
			dims.Size.Y = minH
		}
		r := clampConsoleRadius(gtx.Dp(14), dims.Size.X, dims.Size.Y)
		rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
		paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
		offX := (dims.Size.X - origW) / 2
		offY := (dims.Size.Y - origH) / 2
		if offX > 0 || offY > 0 {
			st := op.Offset(image.Pt(offX, offY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
		} else {
			call.Add(gtx.Ops)
		}
		return dims
	})
}

// layoutConsoleOSK renders the MaxWidth-920 Radius-24 On-Screen Keyboard with 56x48 / 140x48 keys.
func (a *App) layoutConsoleOSK(gtx layout.Context, search string, compact bool) layout.Dimensions {
	if a.console.kb == nil {
		return layout.Dimensions{}
	}
	keyW, wideW, keyH := gtx.Dp(56), gtx.Dp(140), gtx.Dp(48)
	if compact {
		keyW, wideW, keyH = gtx.Dp(44), gtx.Dp(110), gtx.Dp(40)
	}

	return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return layout.Inset{Bottom: unit.Dp(36), Left: unit.Dp(24), Right: unit.Dp(24)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			maxW := gtx.Dp(920)
			if gtx.Constraints.Max.X < maxW {
				maxW = gtx.Constraints.Max.X
			}
			gtx.Constraints.Max.X = maxW

			macro := op.Record(gtx.Ops)
			dims := layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				rows := make([]layout.FlexChild, 0, len(a.console.kb.Rows)+1)
				queryTxt := search
				queryCol := DarkPalette.Text
				if queryTxt == "" {
					queryTxt = i18n.T("ConsoleSearchPlaceholder")
					queryCol = DarkPalette.Muted
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						lbl := material.H6(a.theme, queryTxt)
						lbl.Color = queryCol
						lbl.Font.Weight = font.Medium
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					})
				}))
				for rIdx, row := range a.console.kb.Rows {
					r := rIdx
					keys := row
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						cells := make([]layout.FlexChild, 0, len(keys))
						for cIdx, k := range keys {
							c := cIdx
							keyObj := k
							focused := r == a.console.kb.Row && c == a.console.kb.Column
							kw := keyW
							if keyObj.Wide || keyObj.Kind != console.KeyChar {
								kw = wideW
							}
							cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: unit.Dp(6), Bottom: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.console.kbBtns[r][c].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints = layout.Exact(image.Pt(kw, keyH))
										bg := color.NRGBA{R: 0x1B, G: 0x21, B: 0x30, A: 0xFF}
										if keyObj.Kind == console.KeyDone {
											bg = DarkPalette.Accent
										} else if focused || a.console.kbBtns[r][c].Hovered() {
											bg = DarkPalette.CardHover
										}
										kr := clampConsoleRadius(gtx.Dp(10), kw, keyH)
										krr := clip.RRect{Rect: image.Rect(0, 0, kw, keyH), NW: kr, NE: kr, SW: kr, SE: kr}
										paint.FillShape(gtx.Ops, bg, krr.Op(gtx.Ops))
										if focused {
											paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, clip.Stroke{Path: krr.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
										}
										layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Min = image.Point{}
											lbl := material.Body2(a.theme, keyObj.Label)
											lbl.Color = DarkPalette.TextOnCover
											lbl.Font.Weight = font.SemiBold
											lbl.TextSize = unit.Sp(14)
											lbl.MaxLines = 1
											return lbl.Layout(gtx)
										})
										return layout.Dimensions{Size: image.Pt(kw, keyH)}
									})
								})
							}))
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, cells...)
					}))
				}
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, rows...)
			})
			call := macro.Stop()
			r := clampConsoleRadius(gtx.Dp(24), dims.Size.X, dims.Size.Y)
			rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0x14, G: 0x18, B: 0x22, A: 0xF5}, rr.Op(gtx.Ops))
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x33}, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
			call.Add(gtx.Ops)
			return dims
		})
	})
}
