package ui

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/Davidjc13/OpenGameHUB/internal/application"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
)

func (a *App) openAddCustomGameModalLocked() {
	a.customTitleEd.SetText("")
	a.customExeEd.SetText("")
	a.settingsStatus = ""
	a.activeModal = modalAddCustomGame
	if len(a.installedProgs) == 0 && a.services != nil && a.services.CustomGames != nil {
		go func() {
			progs := a.services.CustomGames.ScanInstalledPrograms()
			if len(progs) > maxInstalledProgs {
				progs = progs[:maxInstalledProgs]
			}
			a.mu.Lock()
			a.installedProgs = progs
			a.mu.Unlock()
		}()
	}
}

func (a *App) handleModalEventsLocked(gtx layout.Context, w *app.Window) {
	switch a.activeModal {
	case modalSettings:
		a.handleSettingsEventsLocked(gtx, w)
	case modalNewCollection, modalRenameCollection:
		if a.btnModalCancel.Clicked(gtx) {
			a.activeModal = modalNone
			return
		}
		if a.btnModalConfirm.Clicked(gtx) {
			name := strings.TrimSpace(a.colNameEditor.Text())
			if name != "" && a.services != nil && a.services.Collections != nil {
				if a.activeModal == modalNewCollection {
					_, _ = a.services.Collections.Create(name)
				} else if a.renamingColID != "" {
					_ = a.services.Collections.Rename(a.renamingColID, name)
				}
				a.reloadCollectionsLocked()
			}
			a.activeModal = modalNone
		}
	case modalAddCustomGame:
		if a.btnModalCancel.Clicked(gtx) {
			a.activeModal = modalNone
			return
		}
		if a.btnBrowseExe.Clicked(gtx) {
			if a.services != nil && a.services.Dialogs != nil {
				go func() {
					p, err := a.services.Dialogs.OpenExecutable()
					if err != nil || p == "" {
						return
					}
					a.mu.Lock()
					a.customExeEd.SetText(p)
					a.mu.Unlock()
					if w != nil {
						w.Invalidate()
					}
				}()
			}
		}
		for i, prog := range a.installedProgs {
			if i >= len(a.progPickBtns) {
				break
			}
			if a.progPickBtns[i].Clicked(gtx) {
				a.customTitleEd.SetText(prog.DisplayName)
				a.customExeEd.SetText(prog.ExecutablePath)
			}
		}
		if a.btnModalConfirm.Clicked(gtx) {
			if a.services == nil || a.services.CustomGames == nil {
				a.settingsStatus = application.ErrNotConfigured.Error()
				return
			}
			title := strings.TrimSpace(a.customTitleEd.Text())
			exe := strings.TrimSpace(a.customExeEd.Text())
			game, err := a.services.CustomGames.AddCustomGame(title, exe)
			if err != nil {
				a.settingsStatus = err.Error()
			} else {
				a.rawGames = append(a.rawGames, game)
				a.rebuildGroupedAndFilterLocked()
				a.selectedGameID = game.Id
				a.activeModal = modalNone
				a.statusMsg = "Added custom game: " + game.Title
			}
		}
	case modalStoreChoice:
		if a.btnModalCancel.Clicked(gtx) {
			a.activeModal = modalNone
			return
		}
		for i, choice := range a.storeChoiceGames {
			if i >= len(a.storeChoiceBtns) {
				break
			}
			if a.storeChoiceBtns[i].Clicked(gtx) {
				a.activeModal = modalNone
				a.launchGameFromUI(w, choice)
				return
			}
		}
	case modalSteamSetup:
		if a.btnModalCancel.Clicked(gtx) {
			a.activeModal = modalSettings
			return
		}
		if a.btnDetectSteamLocal.Clicked(gtx) {
			var acc *application.SteamLocalAccount
			if a.services != nil && a.services.Auth != nil {
				acc = a.services.Auth.DetectSteamLocal()
			}
			if acc != nil {
				a.steamIDEd.SetText(acc.SteamID64)
				a.settingsStatus = "Detected local Steam account: " + acc.PersonaName + " (" + acc.SteamID64 + ")"
			} else {
				a.settingsStatus = "Could not detect local Steam loginusers.vdf"
			}
		}
		if a.btnSteamBrowserAuth.Clicked(gtx) {
			go a.runInteractiveOAuthAsync(w, "steam")
		}
		if a.btnTestSaveSteam.Clicked(gtx) {
			apiKey := strings.TrimSpace(a.steamKeyEd.Text())
			steamID := strings.TrimSpace(a.steamIDEd.Text())
			a.settingsStatus = "Testing Steam Web API..."
			go func() {
				if a.services == nil || a.services.Auth == nil {
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				ownedCount, err := a.services.Auth.TestAndSaveSteam(ctx, apiKey, steamID)
				cancel()
				a.mu.Lock()
				if err != nil {
					a.settingsStatus = "Steam API error: " + err.Error()
				} else {
					a.settingsDraft.SteamApiKey = apiKey
					a.settingsDraft.SteamId = steamID
					a.settingsStatus = fmt.Sprintf("Steam connected! (%d owned games)", ownedCount)
					a.activeModal = modalSettings
				}
				a.mu.Unlock()
				if w != nil {
					w.Invalidate()
				}
			}()
		}
	}
}

func (a *App) layoutActiveModal(gtx layout.Context, _ *app.Window, kind modalKind) layout.Dimensions {
	switch kind {
	case modalSettings:
		return a.layoutSettingsModal(gtx)
	case modalNewCollection:
		return a.layoutCollectionNameModal(gtx, i18n.T("NewCollection"))
	case modalRenameCollection:
		return a.layoutCollectionNameModal(gtx, i18n.T("RenameCollection"))
	case modalAddCustomGame:
		return a.layoutAddCustomGameModal(gtx)
	case modalStoreChoice:
		return a.layoutStoreChoiceModal(gtx)
	case modalSteamSetup:
		return a.layoutSteamSetupModal(gtx)
	default:
		return layout.Dimensions{}
	}
}

func (a *App) layoutCollectionNameModal(gtx layout.Context, title string) layout.Dimensions {
	return a.layoutModalFrame(gtx, 420, 210, title, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.mutedCaption(i18n.T("CollectionNamePrompt"))),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.modalTextField(gtx, &a.colNameEditor, i18n.T("CollectionNamePlaceholder"))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaGhostBtn(gtx, &a.btnModalCancel, i18n.T("Cancel"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaPrimaryBtn(gtx, &a.btnModalConfirm, i18n.T("Save"))
					}),
				)
			}),
		)
	})
}

func (a *App) layoutAddCustomGameModal(gtx layout.Context) layout.Dimensions {
	a.mu.Lock()
	progs := append([]application.InstalledProgram(nil), a.installedProgs...)
	status := a.settingsStatus
	a.mu.Unlock()

	return a.layoutModalFrame(gtx, 540, 540, i18n.T("AddCustomGameTitle"), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.mutedCaption(i18n.T("AddCustomGamePrompt"))),
			layout.Rigid(layout.Spacer{Height: unit.Dp(10)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.modalTextField(gtx, &a.customTitleEd, i18n.T("CustomGameTitlePlaceholder"))
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return a.modalTextField(gtx, &a.customExeEd, i18n.T("CustomGameExecutablePlaceholder"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaSecondaryBtn(gtx, &a.btnBrowseExe, i18n.T("BrowseExecutable"))
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Caption(a.theme, fmt.Sprintf("Installed Windows programs (%d)", len(progs)))
				lbl.Color = a.pal.Muted
				lbl.TextSize = ScaledSp(12, a.fontScale)
				return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.theme, &a.dialogList).Layout(gtx, len(progs), func(gtx layout.Context, i int) layout.Dimensions {
					if i >= len(a.progPickBtns) {
						return layout.Dimensions{}
					}
					return a.avaloniaRailItem(gtx, &a.progPickBtns[i], progs[i].DisplayName, false)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if status == "" {
					return layout.Dimensions{}
				}
				lbl := material.Caption(a.theme, status)
				lbl.Color = a.pal.Danger
				lbl.TextSize = ScaledSp(12, a.fontScale)
				return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, lbl.Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaGhostBtn(gtx, &a.btnModalCancel, i18n.T("Cancel"))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaPrimaryBtn(gtx, &a.btnModalConfirm, i18n.T("AddCustomGameShort"))
						}),
					)
				})
			}),
		)
	})
}

func (a *App) layoutStoreChoiceModal(gtx layout.Context) layout.Dimensions {
	a.mu.Lock()
	choices := append([]domain.UnifiedGame(nil), a.storeChoiceGames...)
	title := a.storeChoiceTitle
	a.mu.Unlock()
	if title == "" && len(choices) > 0 {
		title = choices[0].Title
	}

	return a.layoutModalFrame(gtx, 460, 360, i18n.T("ChooseInstallStoreTitle"), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(a.theme, i18n.T("ChooseInstallStoreMessage", title))
				lbl.Color = a.pal.Muted
				lbl.TextSize = ScaledSp(13, a.fontScale)
				return layout.Inset{Bottom: unit.Dp(14)}.Layout(gtx, lbl.Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.theme, &a.dialogList).Layout(gtx, len(choices), func(gtx layout.Context, i int) layout.Dimensions {
					if i >= len(a.storeChoiceBtns) {
						return layout.Dimensions{}
					}
					c := choices[i]
					btn := &a.storeChoiceBtns[i]
					actionLabel := i18n.T("Install")
					statusLabel := i18n.T("NotInstalled")
					if c.IsInstalled {
						actionLabel = i18n.T("Play")
						statusLabel = i18n.T("Installed")
					}
					return layout.Inset{Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							bg := a.pal.SurfaceAlt
							if btn.Hovered() {
								bg = a.pal.CardHover
							}
							innerGtx := gtx
							innerGtx.Constraints.Min = image.Point{}
							macro := op.Record(innerGtx.Ops)
							dims := layout.Inset{Top: unit.Dp(10), Bottom: unit.Dp(10), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(innerGtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return a.avaloniaBadge(gtx, PlatformColor(c.Platform), a.pal.TextOnCover, c.Platform.Label())
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lbl := material.Caption(a.theme, statusLabel)
										lbl.Color = a.pal.Muted
										lbl.TextSize = ScaledSp(12, a.fontScale)
										lbl.MaxLines = 1
										return lbl.Layout(gtx)
									}),
									layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										lbl := material.Body2(a.theme, actionLabel)
										lbl.Color = a.pal.Accent
										lbl.Font.Weight = font.SemiBold
										lbl.TextSize = ScaledSp(13, a.fontScale)
										lbl.MaxLines = 1
										return lbl.Layout(gtx)
									}),
								)
							})
							call := macro.Stop()

							origH := dims.Size.Y
							minH := gtx.Dp(44)
							if dims.Size.Y < minH {
								dims.Size.Y = minH
							}
							if gtx.Constraints.Max.X > dims.Size.X && gtx.Constraints.Max.X < 10000 {
								dims.Size.X = gtx.Constraints.Max.X
							}

							r := clampCornerRadius(gtx.Dp(RadiusButton), dims.Size.X, dims.Size.Y)
							rr := clip.RRect{Rect: image.Rect(0, 0, dims.Size.X, dims.Size.Y), NW: r, NE: r, SW: r, SE: r}
							paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
							paint.FillShape(gtx.Ops, a.pal.Border, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())

							if offY := (dims.Size.Y - origH) / 2; offY > 0 {
								st := op.Offset(image.Pt(0, offY)).Push(gtx.Ops)
								call.Add(gtx.Ops)
								st.Pop()
							} else {
								call.Add(gtx.Ops)
							}
							return dims
						})
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.avaloniaGhostBtn(gtx, &a.btnModalCancel, i18n.T("Cancel"))
						}),
					)
				})
			}),
		)
	})
}

func (a *App) layoutSteamSetupModal(gtx layout.Context) layout.Dimensions {
	a.mu.Lock()
	status := a.settingsStatus
	a.mu.Unlock()

	return a.layoutModalFrame(gtx, 520, 400, i18n.T("SteamSetupTitle"), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.mutedCaption(i18n.T("SteamSetupDescription"))),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaSecondaryBtn(gtx, &a.btnDetectSteamLocal, i18n.T("SteamSetupDetectAccount"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaSecondaryBtn(gtx, &a.btnSteamBrowserAuth, i18n.T("SteamSetupSignInWithBrowser"))
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.modalTextField(gtx, &a.steamIDEd, i18n.T("SteamIdPlaceholder"))
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.modalTextField(gtx, &a.steamKeyEd, i18n.T("SteamApiKeyPlaceholder"))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if status == "" {
					return layout.Dimensions{}
				}
				lbl := material.Caption(a.theme, status)
				lbl.Color = a.pal.Success
				lbl.TextSize = ScaledSp(12, a.fontScale)
				return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, lbl.Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaGhostBtn(gtx, &a.btnModalCancel, i18n.T("Cancel"))
					}),
					layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.avaloniaPrimaryBtn(gtx, &a.btnTestSaveSteam, i18n.T("SteamSetupTestAndSave"))
					}),
				)
			}),
		)
	})
}
