package ui

import (
	"context"
	"fmt"
	"image"
	"os"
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

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
	"github.com/Davidjc13/OpenGameHUB/internal/domain"
	"github.com/Davidjc13/OpenGameHUB/internal/i18n"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/epic"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/steam"
	"github.com/Davidjc13/OpenGameHUB/internal/providers/xbox"
	"github.com/Davidjc13/OpenGameHUB/internal/storage"
	"github.com/Davidjc13/OpenGameHUB/internal/updates"
	"github.com/Davidjc13/OpenGameHUB/internal/winapi"
)

func (a *App) openSettingsModalLocked() {
	cur := domain.DefaultAppSettings()
	if a.svc.Settings != nil {
		cur = a.svc.Settings.Current()
	}
	a.settingsDraft = cur
	a.settingsStatus = ""
	a.steamIDEd.SetText(cur.SteamId)
	a.steamKeyEd.SetText(cur.SteamApiKey)
	a.igdbIDEd.SetText(cur.IgdbClientId)
	a.igdbSecretEd.SetText(cur.IgdbClientSecret)
	a.sgdbKeyEd.SetText(cur.SteamGridDbApiKey)
	a.discordAppIDEd.SetText(cur.DiscordApplicationId)
	a.activeModal = modalSettings
}

func (a *App) handleSettingsEventsLocked(gtx layout.Context, w *app.Window) {
	if a.btnModalCancel.Clicked(gtx) {
		a.activeModal = modalNone
		return
	}

	if a.btnSetLang.Clicked(gtx) {
		if i18n.ResolveLanguage(a.settingsDraft.Language) == "es" {
			a.settingsDraft.Language = "en"
		} else {
			a.settingsDraft.Language = "es"
		}
	}
	if a.btnSetTheme.Clicked(gtx) {
		a.settingsDraft.ThemeMode = (a.settingsDraft.ThemeMode + 1) % 3
	}
	if a.btnSetCoverQ.Clicked(gtx) {
		a.settingsDraft.CoverQualityMode = (a.settingsDraft.CoverQualityMode + 1) % 3
	}
	if a.btnSetFontScale.Clicked(gtx) {
		a.settingsDraft.UiFontScale = (a.settingsDraft.UiFontScale + 1) % 5
	}
	if a.btnSetStartupRef.Clicked(gtx) {
		a.settingsDraft.RefreshLibraryOnStartup = !a.settingsDraft.RefreshLibraryOnStartup
	}
	if a.btnSetPageSlide.Clicked(gtx) {
		a.settingsDraft.PageSlideEnabled = !a.settingsDraft.PageSlideEnabled
	}

	if a.btnOpenSteamWiz.Clicked(gtx) {
		a.steamIDEd.SetText(a.settingsDraft.SteamId)
		a.steamKeyEd.SetText(a.settingsDraft.SteamApiKey)
		a.settingsStatus = ""
		a.activeModal = modalSteamSetup
		return
	}
	if a.btnDisconnectSteam.Clicked(gtx) {
		a.settingsDraft.SteamApiKey = ""
		a.settingsDraft.SteamId = ""
		a.steamKeyEd.SetText("")
		a.steamIDEd.SetText("")
		a.settingsStatus = "Steam Web API cleared (Save to apply)"
	}

	if a.btnConnectXbox.Clicked(gtx) {
		a.settingsStatus = "Launching isolated Xbox sign-in..."
		go a.runInteractiveOAuthAsync(w, "xbox")
	}
	if a.btnDisconnectXbox.Clicked(gtx) {
		if a.svc.XboxCloud != nil && a.svc.XboxCloud.Tokens != nil {
			a.svc.XboxCloud.Tokens.Clear()
		}
		a.settingsDraft.XboxGamertag = ""
		a.settingsStatus = "Xbox account disconnected"
	}

	if a.btnConnectEpic.Clicked(gtx) {
		a.settingsStatus = "Launching isolated Epic sign-in..."
		go a.runInteractiveOAuthAsync(w, "epic")
	}
	if a.btnDisconnectEpic.Clicked(gtx) {
		if a.svc.EpicCloud != nil {
			go a.svc.EpicCloud.Logout(context.Background())
		}
		a.settingsDraft.EpicAccountId = ""
		a.settingsDraft.EpicDisplayName = ""
		a.settingsStatus = "Epic account disconnected"
	}

	if a.btnConnectBnet.Clicked(gtx) {
		a.settingsStatus = "Launching isolated Battle.net sign-in..."
		go a.runInteractiveOAuthAsync(w, "battlenet")
	}

	if a.btnCheckUpdates.Clicked(gtx) {
		a.settingsStatus = "Checking GitHub releases..."
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			rel, err := updates.GetLatestRelease(ctx, nil)
			cancel()
			a.mu.Lock()
			if err != nil {
				a.settingsStatus = "Update check error: " + err.Error()
			} else if rel == nil {
				a.settingsStatus = "No releases found"
			} else if a.appVersion != "" && updates.CompareVersions(rel.TagName, a.appVersion) <= 0 {
				a.settingsStatus = "Up to date (" + a.appVersion + ")"
			} else {
				a.pendingUpdate = rel
				a.updateBannerOpen = true
				a.settingsStatus = "New version available: " + rel.TagName
			}
			a.mu.Unlock()
			w.Invalidate()
		}()
	}

	if a.btnExportPrefs.Clicked(gtx) {
		draft := a.settingsDraft
		go func() {
			p, ok := winapi.SaveFileDialog(
				i18n.T("ExportPreferences"),
				"OpenGameHUB-preferences.json",
				"json",
				"JSON Files (*.json)", "*.json",
			)
			if !ok || p == "" {
				return
			}
			prefs, err := storage.ExportPreferences(draft, a.svc.DB)
			if err == nil {
				err = storage.WritePreferencesFile(p, prefs)
			}
			a.mu.Lock()
			if err != nil {
				a.settingsStatus = "Export failed: " + err.Error()
			} else {
				a.settingsStatus = "Exported preferences to " + p
			}
			a.mu.Unlock()
			w.Invalidate()
		}()
	}

	if a.btnImportPrefs.Clicked(gtx) {
		go func() {
			p, ok := winapi.OpenFileDialog(
				i18n.T("ImportPreferences"),
				"JSON Files (*.json)", "*.json",
			)
			if !ok || p == "" {
				return
			}
			prefs, err := storage.ReadPreferencesFile(p)
			a.mu.Lock()
			if err != nil {
				a.settingsStatus = "Import failed: " + err.Error()
			} else {
				a.settingsDraft.Language = prefs.Language
				a.settingsDraft.ThemeMode = prefs.ThemeMode
				a.settingsDraft.UiFontScale = prefs.UiFontScale
				a.settingsDraft.CoverQualityMode = prefs.CoverQualityMode
				a.settingsDraft.PageSlideEnabled = prefs.PageSlideEnabled
				a.settingsDraft.LibraryViewMode = prefs.LibraryViewMode
				if prefs.GridCardSize > 0 {
					a.settingsDraft.GridCardSize = ClampCardSize(prefs.GridCardSize)
				}
				for _, favID := range prefs.FavoriteGameIDs {
					_ = a.svc.DB.SetFavorite(favID, true)
				}
				for _, col := range prefs.Collections {
					created, err := a.svc.DB.CreateCollection(col.Name)
					if err == nil {
						for _, gid := range col.GameIDs {
							_ = a.svc.DB.AddGameToCollection(created.Id, gid)
						}
					}
				}
				a.reloadCollectionsLocked()
				a.settingsStatus = "Imported preferences (click Save to apply display settings)"
			}
			a.mu.Unlock()
			w.Invalidate()
		}()
	}

	if a.btnOpenLogs.Clicked(gtx) {
		_ = os.MkdirAll(storage.LogsDir(), 0o755)
		_ = winapi.OpenFolderInExplorer(storage.LogsDir())
	}

	if a.showDevUI && a.btnDevResetConn.Clicked(gtx) {
		a.settingsDraft.DismissSteamApiKeyPrompt = false
		a.settingsDraft.DismissEaLibraryPrompt = false
		a.settingsDraft.DismissLegendaryPrompt = false
		a.settingsStatus = "Onboarding flags reset (click Save)"
	}

	if a.showDevUI && a.btnDevClearDB.Clicked(gtx) {
		for _, g := range a.rawGames {
			_, _ = a.svc.DB.DeleteGame(g.Id)
		}
		a.rawGames = nil
		clear(a.imageOps)
		clear(a.failedImg)
		a.rebuildGroupedAndFilterLocked()
		a.settingsStatus = "Local library database cleared"
	}

	if a.btnModalConfirm.Clicked(gtx) {
		a.settingsDraft.IgdbClientId = strings.TrimSpace(a.igdbIDEd.Text())
		a.settingsDraft.IgdbClientSecret = strings.TrimSpace(a.igdbSecretEd.Text())
		a.settingsDraft.SteamGridDbApiKey = strings.TrimSpace(a.sgdbKeyEd.Text())
		a.settingsDraft.DiscordApplicationId = strings.TrimSpace(a.discordAppIDEd.Text())

		if a.svc.Settings != nil {
			_ = a.svc.Settings.Save(a.settingsDraft)
		}
		// Apply live theme, language, font scale, cover quality
		i18n.SetLanguage(a.settingsDraft.Language)
		a.pal = ResolvePalette(a.settingsDraft.ThemeMode)
		applyThemePalette(a.theme, a.pal)
		a.fontScale = a.settingsDraft.UiFontScale
		if a.coverQuality != a.settingsDraft.CoverQualityMode {
			a.coverQuality = a.settingsDraft.CoverQualityMode
			clear(a.imageOps)
			clear(a.failedImg)
		}
		a.activeModal = modalNone
		a.statusMsg = "Settings saved"
		w.Invalidate()
	}
}

func (a *App) layoutSettingsModal(gtx layout.Context) layout.Dimensions {
	a.mu.Lock()
	draft := a.settingsDraft
	status := a.settingsStatus
	devUI := a.showDevUI
	xboxAuth := a.svc.XboxCloud != nil && a.svc.XboxCloud.IsAuthenticated()
	epicAuth := a.svc.EpicCloud != nil && a.svc.EpicCloud.IsAuthenticated()
	epicName := draft.EpicDisplayName
	if epicAuth && epicName == "" {
		_, epicName = a.svc.EpicCloud.StoredUser()
	}
	a.mu.Unlock()

	return a.layoutModalFrame(gtx, 560, 660, i18n.T("SettingsTitle"), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.theme, &a.settingsList).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					var sections []layout.FlexChild

					sections = append(sections,
						a.settingsSection(i18n.T("Language"), func(gtx layout.Context) layout.Dimensions {
							langName := "English"
							if i18n.ResolveLanguage(draft.Language) == "es" {
								langName = "Español"
							}
							return a.settingActionBtn(gtx, &a.btnSetLang, i18n.T("Language")+": "+langName)
						}),

						a.settingsSection(i18n.T("SteamWebApi"), func(gtx layout.Context) layout.Dimensions {
							st := "Not configured"
							if draft.IsSteamApiConfigured() {
								st = "Connected (" + draft.SteamId + ")"
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(a.mutedCaption(st)),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return a.settingActionBtn(gtx, &a.btnOpenSteamWiz, i18n.T("SteamSetupButton"))
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !draft.IsSteamApiConfigured() {
												return layout.Dimensions{}
											}
											return a.settingGhostBtn(gtx, &a.btnDisconnectSteam, i18n.T("SteamDisconnectApi"))
										}),
									)
								}),
							)
						}),

						a.settingsSection(i18n.T("EpicLibrarySection"), func(gtx layout.Context) layout.Dimensions {
							st := "Not connected"
							if epicAuth || draft.HasEpicAuth() {
								st = "Connected"
								if epicName != "" {
									st += " (" + epicName + ")"
								}
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(a.mutedCaption(st)),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return a.settingActionBtn(gtx, &a.btnConnectEpic, i18n.T("EpicConnectAccount"))
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !epicAuth && !draft.HasEpicAuth() {
												return layout.Dimensions{}
											}
											return a.settingGhostBtn(gtx, &a.btnDisconnectEpic, i18n.T("EpicDisconnectAccount"))
										}),
									)
								}),
							)
						}),

						a.settingsSection(i18n.T("XboxLibrarySection"), func(gtx layout.Context) layout.Dimensions {
							st := "Not connected"
							if xboxAuth {
								st = "Connected"
								if draft.XboxGamertag != "" {
									st += " (" + draft.XboxGamertag + ")"
								}
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(a.mutedCaption(st)),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return a.settingActionBtn(gtx, &a.btnConnectXbox, i18n.T("XboxConnectAccount"))
										}),
										layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !xboxAuth {
												return layout.Dimensions{}
											}
											return a.settingGhostBtn(gtx, &a.btnDisconnectXbox, i18n.T("XboxDisconnectAccount"))
										}),
									)
								}),
							)
						}),

						a.settingsSection(i18n.T("DisplaySection"), func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingActionBtn(gtx, &a.btnSetTheme, i18n.T("ThemeModeSection")+": "+themeModeLabel(draft.ThemeMode))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingActionBtn(gtx, &a.btnSetCoverQ, i18n.T("CoverQualitySection")+": "+coverQualityLabel(draft.CoverQualityMode))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingActionBtn(gtx, &a.btnSetFontScale, i18n.T("UiFontScaleSection")+": "+fontScaleLabel(draft.UiFontScale))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingActionBtn(gtx, &a.btnSetStartupRef, boolCheck(draft.RefreshLibraryOnStartup)+" "+i18n.T("RefreshLibraryOnStartup"))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingActionBtn(gtx, &a.btnSetPageSlide, boolCheck(draft.PageSlideEnabled)+" "+i18n.T("PageSlideEnabled"))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.modalTextField(gtx, &a.discordAppIDEd, i18n.T("DiscordApplicationIdPlaceholder"))
								}),
							)
						}),

						a.settingsSection(i18n.T("CoverArtSection"), func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.modalTextField(gtx, &a.igdbIDEd, i18n.T("IgdbClientIdOptional"))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.modalTextField(gtx, &a.igdbSecretEd, i18n.T("IgdbClientSecretOptional"))
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.modalTextField(gtx, &a.sgdbKeyEd, i18n.T("SteamGridDbApiKeyOptional"))
								}),
							)
						}),

						a.settingsSection(i18n.T("AppUpdateSection"), func(gtx layout.Context) layout.Dimensions {
							return a.settingActionBtn(gtx, &a.btnCheckUpdates, i18n.T("AppCheckForUpdates"))
						}),

						a.settingsSection(i18n.T("PreferencesTransferSection"), func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingActionBtn(gtx, &a.btnExportPrefs, i18n.T("ExportPreferences"))
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingGhostBtn(gtx, &a.btnImportPrefs, i18n.T("ImportPreferences"))
								}),
							)
						}),

						a.settingsSection(i18n.T("DiagnosticsSection"), func(gtx layout.Context) layout.Dimensions {
							return a.settingGhostBtn(gtx, &a.btnOpenLogs, i18n.T("OpenLogsFolder"))
						}),
					)

					if devUI {
						sections = append(sections, a.settingsSection(i18n.T("DevModeSection"), func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.settingGhostBtn(gtx, &a.btnDevResetConn, i18n.T("DevResetConnections"))
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									btn := material.Button(a.theme, &a.btnDevClearDB, i18n.T("DevClearLocalDatabase"))
									btn.Background = a.pal.Danger
									btn.Color = DarkPalette.Text
									btn.TextSize = ScaledSp(12, a.fontScale)
									return btn.Layout(gtx)
								}),
							)
						}))
					}

					if status != "" {
						sections = append(sections, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := material.Caption(a.theme, status)
							lbl.Color = a.pal.Success
							return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(8)}.Layout(gtx, lbl.Layout)
						}))
					}

					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, sections...)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.settingGhostBtn(gtx, &a.btnModalCancel, i18n.T("Cancel"))
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							btn := material.Button(a.theme, &a.btnModalConfirm, i18n.T("Save"))
							btn.Background = a.pal.Accent
							btn.Color = DarkPalette.Text
							btn.TextSize = ScaledSp(13, a.fontScale)
							return btn.Layout(gtx)
						}),
					)
				})
			}),
		)
	})
}

func (a *App) settingsSection(title string, body layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return widget.Border{Color: a.pal.Border, Width: unit.Dp(1), CornerRadius: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(10)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := material.Body2(a.theme, title)
							lbl.Color = a.pal.Text
							lbl.Font.Weight = font.Bold
							lbl.TextSize = ScaledSp(13, a.fontScale)
							return layout.Inset{Bottom: unit.Dp(6)}.Layout(gtx, lbl.Layout)
						}),
						layout.Rigid(body),
					)
				})
			})
		})
	})
}

func (a *App) settingActionBtn(gtx layout.Context, click *widget.Clickable, label string) layout.Dimensions {
	btn := material.Button(a.theme, click, label)
	btn.Background = a.pal.SurfaceAlt
	btn.Color = a.pal.Text
	btn.TextSize = ScaledSp(12, a.fontScale)
	btn.Inset = layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10), Right: unit.Dp(10)}
	return btn.Layout(gtx)
}

func (a *App) settingGhostBtn(gtx layout.Context, click *widget.Clickable, label string) layout.Dimensions {
	btn := material.Button(a.theme, click, label)
	btn.Background = a.pal.Bg
	btn.Color = a.pal.Muted
	btn.TextSize = ScaledSp(12, a.fontScale)
	btn.Inset = layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10), Right: unit.Dp(10)}
	return btn.Layout(gtx)
}

func (a *App) mutedCaption(text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		lbl := material.Caption(a.theme, text)
		lbl.Color = a.pal.Muted
		lbl.TextSize = ScaledSp(11, a.fontScale)
		return lbl.Layout(gtx)
	}
}

func (a *App) modalTextField(gtx layout.Context, ed *widget.Editor, hint string) layout.Dimensions {
	return widget.Border{Color: a.pal.Border, Width: unit.Dp(1), CornerRadius: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			e := material.Editor(a.theme, ed, hint)
			e.Color = a.pal.Text
			e.HintColor = a.pal.Muted
			e.TextSize = ScaledSp(12, a.fontScale)
			return e.Layout(gtx)
		})
	})
}

func (a *App) layoutModalFrame(gtx layout.Context, maxW, maxH unit.Dp, title string, content layout.Widget) layout.Dimensions {
	paint.Fill(gtx.Ops, a.pal.OverlayBg)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		wPx := gtx.Dp(maxW)
		hPx := gtx.Dp(maxH)
		if wPx > gtx.Constraints.Max.X-gtx.Dp(32) {
			wPx = gtx.Constraints.Max.X - gtx.Dp(32)
		}
		if hPx > gtx.Constraints.Max.Y-gtx.Dp(32) {
			hPx = gtx.Constraints.Max.Y - gtx.Dp(32)
		}
		gtx.Constraints = layout.Exact(image.Pt(wPx, hPx))

		paint.FillShape(gtx.Ops, a.pal.Surface, clip.RRect{
			Rect: image.Rect(0, 0, wPx, hPx), SE: 10, SW: 10, NW: 10, NE: 10,
		}.Op(gtx.Ops))

		return widget.Border{Color: a.pal.Border, Width: unit.Dp(1), CornerRadius: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.H6(a.theme, title)
						lbl.Color = a.pal.Text
						lbl.Font.Weight = font.Bold
						lbl.TextSize = ScaledSp(17, a.fontScale)
						return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, lbl.Layout)
					}),
					layout.Flexed(1, content),
				)
			})
		})
	})
}

func (a *App) runInteractiveOAuthAsync(w *app.Window, provider string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var status string
	switch provider {
	case "xbox":
		sess, err := xbox.CreateOAuthSession()
		if err != nil {
			status = "Xbox OAuth init error: " + err.Error()
			break
		}
		res, err := auth.RunIsolatedAuth(ctx, "xbox", sess.AuthorizeURL, sess.State, "Sign in — Xbox")
		if err != nil {
			_ = winapi.ShellExecuteOpen(sess.AuthorizeURL)
			status = "Opened Xbox login in system browser (" + err.Error() + ")"
			break
		}
		if res.Cancelled {
			status = "Xbox sign-in cancelled"
			break
		}
		gtg, err := a.svc.XboxCloud.CompleteLogin(ctx, res.Code, sess.CodeVerifier)
		if err != nil {
			status = "Xbox token exchange failed: " + err.Error()
			break
		}
		a.mu.Lock()
		a.settingsDraft.XboxGamertag = gtg
		if a.svc.Settings != nil {
			_ = a.svc.Settings.Save(a.settingsDraft)
		}
		a.mu.Unlock()
		status = "Xbox connected (" + gtg + ")"

	case "epic":
		epicURL := epic.AuthorizeURL()
		res, err := auth.RunIsolatedAuth(ctx, "epic", epicURL, "", "Sign in — Epic Games")
		if err != nil {
			_ = winapi.ShellExecuteOpen(epicURL)
			status = "Opened Epic login in system browser (" + err.Error() + ")"
			break
		}
		if res.Cancelled {
			status = "Epic sign-in cancelled"
			break
		}
		accID, disp, err := a.svc.EpicCloud.CompleteLogin(ctx, res.Code)
		if err != nil {
			status = "Epic auth failed: " + err.Error()
			break
		}
		a.mu.Lock()
		a.settingsDraft.EpicAccountId = accID
		a.settingsDraft.EpicDisplayName = disp
		if a.svc.Settings != nil {
			_ = a.svc.Settings.Save(a.settingsDraft)
		}
		a.mu.Unlock()
		status = "Epic connected (" + disp + ")"

	case "steam":
		steamURL := "https://steamcommunity.com/dev/apikey"
		res, err := auth.RunIsolatedAuth(ctx, "steam", steamURL, "", "Sign in — Steam")
		if err != nil {
			_ = winapi.ShellExecuteOpen(steamURL)
			status = "Opened Steam API key page in browser"
			break
		}
		if res.Cancelled {
			status = "Steam sign-in cancelled"
			break
		}
		a.mu.Lock()
		a.settingsDraft.SteamId = res.SteamID
		a.settingsDraft.SteamApiKey = res.SteamApiKey
		a.steamIDEd.SetText(res.SteamID)
		a.steamKeyEd.SetText(res.SteamApiKey)
		if a.svc.Settings != nil {
			_ = a.svc.Settings.Save(a.settingsDraft)
		}
		a.mu.Unlock()
		status = "Steam Web API connected (" + res.SteamID + ")"

	default:
		_ = winapi.ShellExecuteOpen("https://account.battle.net/games")
		status = fmt.Sprintf("Opened %s sign-in flow", provider)
	}

	a.mu.Lock()
	a.settingsStatus = status
	a.mu.Unlock()
	w.Invalidate()
}

func themeModeLabel(m domain.ThemeMode) string {
	switch m {
	case domain.ThemeLight:
		return "Light"
	case domain.ThemeDark:
		return "Dark"
	default:
		return "System"
	}
}

func coverQualityLabel(m domain.CoverQualityMode) string {
	switch m {
	case domain.CoverQualityNone:
		return "None (lowest RAM)"
	case domain.CoverQualityHigh:
		return "High"
	default:
		return "Low (balanced)"
	}
}

func fontScaleLabel(s domain.UiFontScale) string {
	switch s {
	case domain.FontScaleExtraSmall:
		return "Extra Small"
	case domain.FontScaleSmall:
		return "Small"
	case domain.FontScaleLarge:
		return "Large"
	case domain.FontScaleExtraLarge:
		return "Extra Large"
	default:
		return "Normal"
	}
}

func boolCheck(b bool) string {
	if b {
		return "[x]"
	}
	return "[ ]"
}

// Reference steam package for SteamSetup wizard in dialogs_view.go
var _ = steam.FindSteamDir
