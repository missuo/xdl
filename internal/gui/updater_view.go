package gui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/internal/version"
)

func displayVer(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return v
	}
	return "v" + v
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func releaseTagURL(ver string) string {
	ver = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if ver == "" {
		return githubReleasesURL
	}
	return githubReleasesURL + "/tag/v" + ver
}

func (a *App) checkForUpdates(openSheet bool) {
	if a.upd == nil {
		return
	}
	if openSheet {
		a.updateSheetOpen = true
	}
	a.upd.CheckNow()
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) openUpdateSheet() {
	a.updateSheetOpen = true
	if a.win != nil {
		a.win.Invalidate()
	}
}

// sidebarUpdateCard shows an ambient, clickable update card in the sidebar
// whenever a new version is detected, downloading, verifying, or ready to
// restart. When idle, it stays quiet (handled by the compact version bar).
func (a *App) sidebarUpdateCard(c *ui.Context) {
	if a.upd == nil {
		return
	}
	snap := a.upd.Snapshot()
	t := c.Theme()

	switch snap.Phase {
	case updateAvailable:
		box := ui.Column(c.Key("upd-avail")).Padding(10, 12).Gap(5).Radius(10).
			Background(t.Accent.Alpha(0.11)).Border(1, t.Accent.Alpha(0.32)).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Update available " + displayVer(snap.Version)).Focusable()
		box.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconUpdate).FontSize(14).TextColor(t.Accent)
				ui.Text(c, "Update available").FontSize(12).FontWeight(600).TextColor(t.Text).Grow(1).SingleLine()
				pill(c, displayVer(snap.Version), t.Accent, t.Accent.Alpha(0.16))
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "View release notes & install").FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine()
				ui.Icon(c, iconNext).FontSize(11).TextColor(t.TextMuted)
			})
		})
		if box.Clicked() {
			a.openUpdateSheet()
		}

	case updateDownloading:
		pct := 0.0
		if snap.Total > 0 {
			pct = float64(snap.Downloaded) / float64(snap.Total)
		}
		box := ui.Column(c.Key("upd-dl")).Padding(10, 12).Gap(6).Radius(10).
			Background(t.Accent.Alpha(0.09)).Border(1, t.Accent.Alpha(0.28)).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Downloading update").Focusable()
		box.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Updating to "+displayVer(snap.Version)).FontSize(11.5).FontWeight(600).Grow(1).SingleLine()
				if snap.Total > 0 {
					ui.Textf(c, "%d%%", int(pct*100+0.5)).FontSize(11).FontWeight(600).TextColor(t.Accent)
				}
			})
			if snap.Total > 0 {
				ui.Progress(c, pct).Label("Update download progress")
				ui.Text(c, formatBytes(snap.Downloaded)+" / "+formatBytes(snap.Total)).
					FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			} else {
				ui.Progress(c, -1).Label("Starting download")
				ui.Text(c, "Starting download…").FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			}
		})
		if box.Clicked() {
			a.openUpdateSheet()
		}

	case updateInstalling:
		box := ui.Column(c.Key("upd-inst")).Padding(10, 12).Gap(6).Radius(10).
			Background(t.Accent.Alpha(0.09)).Border(1, t.Accent.Alpha(0.28)).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Installing update").Focusable()
		box.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(12, 12)
				ui.Text(c, "Verifying "+displayVer(snap.Version)+"…").FontSize(11.5).FontWeight(600).Grow(1).SingleLine()
			})
			ui.Progress(c, -1).Label("Verifying update")
		})
		if box.Clicked() {
			a.openUpdateSheet()
		}

	case updateReady:
		restarted := false
		box := ui.Column(c.Key("upd-ready")).Padding(10, 12).Gap(7).Radius(10).
			Background(t.Success.Alpha(0.11)).Border(1, t.Success.Alpha(0.35)).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Restart to update").Focusable()
		box.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconCheck).FontSize(14).TextColor(t.Success)
				ui.Text(c, displayVer(snap.Version)+" ready").FontSize(12).FontWeight(600).TextColor(t.Text).Grow(1).SingleLine()
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Restart to finish").FontSize(11).TextColor(t.TextMuted).Grow(1).SingleLine()
				restart := ui.Row(c.Key("upd-restart-pill")).Padding(3, 9).Radius(999).
					Background(t.Success).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Restart")
				restart.Children(func() {
					ui.Text(c, "Restart").FontSize(11).FontWeight(600).TextColor(ui.RGB(255, 255, 255)).SingleLine()
				})
				if restart.Clicked() {
					restarted = true
					if a.activeJob() != nil {
						a.openUpdateSheet()
					} else {
						a.upd.Relaunch()
					}
				}
			})
		})
		if !restarted && box.Clicked() {
			a.openUpdateSheet()
		}
	}
}

// updateModal renders XDL's bespoke, in-app update sheet over the main window.
// Every state — checking, up to date, new version with release notes, download
// progress, verification, ready to restart, unavailable, and error — lives in
// one steady, well-proportioned dialog with zero jarring window resizing.
func (a *App) updateModal(c *ui.Context) {
	if !a.updateSheetOpen || a.upd == nil {
		return
	}
	snap := a.upd.Snapshot()
	t := c.Theme()

	ui.Overlay(c, func() {
		back := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Padding(28).
			Background(ui.RGBA(0, 0, 0, 0.56)).Modal()
		back.Children(func() {
			ww, wh := c.Size()
			panel := ui.Column(c).Width(540).MaxWidth(ww - 48).MaxHeight(wh - 56).
				Radius(16).Background(cardBg(t)).Border(1, subtleBorder(t)).Clip().
				Shadow(0, 20, 56, 0, ui.RGBA(0, 0, 0, 0.45)).
				Role(ui.RoleDialog).Label("Software Update")

			panel.Children(func() {
				a.updateModalHeader(c, snap)
				ui.Divider(c).Background(subtleBorder(t))
				a.updateModalBody(c, snap)
				ui.Divider(c).Background(subtleBorder(t))
				a.updateModalFooter(c, snap)
			})

			canDismiss := snap.Phase != updateInstalling
			if canDismiss && (back.OverlayShortcut(0, ui.KeyEscape) || (panel.PressedOutside() && back.Pressed())) {
				a.dismissUpdateSheet(snap)
			}
		})
	})
}

func (a *App) dismissUpdateSheet(snap updateSnapshot) {
	if snap.Phase == updateChecking {
		a.upd.Cancel()
	}
	a.updateSheetOpen = false
}

func (a *App) updateModalHeader(c *ui.Context, snap updateSnapshot) {
	t := c.Theme()
	curVer := displayVer(version.Version)
	newVer := displayVer(snap.Version)

	title, subtitle := "Software Update", "Currently running "+curVer
	switch snap.Phase {
	case updateChecking:
		title = "Checking for Updates"
		subtitle = "Comparing " + curVer + " against signed GitHub releases"
	case updateUpToDate:
		title = "You're Up to Date"
		subtitle = "XDL " + curVer + " is the latest version available"
	case updateAvailable:
		title = "New Version Available"
		subtitle = ""
	case updateDownloading:
		title = "Downloading XDL " + newVer
		subtitle = ""
	case updateInstalling:
		title = "Preparing XDL " + newVer
		subtitle = "Verifying signature and staging the new bundle"
	case updateReady:
		title = "Ready to Restart"
		subtitle = "XDL " + newVer + " is verified and ready to launch"
	case updateUnavailable:
		title = "Self-Update Unavailable"
		subtitle = "Currently running " + curVer
	case updateError:
		title = firstOf(snap.ErrTitle, "Update Failed")
		subtitle = "Currently running " + curVer
	}

	ui.Row(c).Padding(20, 22, 18).Gap(14).AlignItems(ui.Center).Children(func() {
		a.updateIconBadge(c, snap)
		ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
			ui.Text(c, title).FontSize(17).FontWeight(700).LetterSpacing(-0.2)
			if snap.Phase == updateAvailable || snap.Phase == updateDownloading {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					pill(c, curVer, t.TextMuted, insetBg(t))
					ui.Text(c, "→").FontSize(12).TextColor(t.TextMuted)
					pill(c, newVer, t.AccentText, t.Accent)
					if !snap.Date.IsZero() {
						ui.Text(c, "·  "+snap.Date.Local().Format("Jan 2, 2006")).FontSize(11.5).TextColor(t.TextMuted)
					}
					ui.Row(c).Gap(4).Padding(2, 7).Radius(999).Background(t.Success.Alpha(0.12)).AlignItems(ui.Center).
						Tooltip("Signed with XDL's Ed25519 release key").Children(func() {
						ui.Icon(c, iconShield).FontSize(11).TextColor(t.Success)
						ui.Text(c, "Signed").FontSize(10.5).FontWeight(600).TextColor(t.Success)
					})
				})
			} else if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(t.TextMuted)
			}
		})
		if snap.Phase != updateInstalling {
			closeBtn := ui.Row(c.Key("upd-close")).Size(28, 28).Radius(14).Center().
				Background(insetBg(t)).Border(1, subtleBorder(t)).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Close").Tooltip("Close (Esc)").Shrink(0)
			closeBtn.Children(func() {
				ui.Icon(c, iconClose).FontSize(14).TextColor(t.TextMuted)
			})
			if closeBtn.Clicked() {
				a.dismissUpdateSheet(snap)
			}
		}
	})
}

func (a *App) updateIconBadge(c *ui.Context, snap updateSnapshot) {
	t := c.Theme()
	ui.Box(c).Size(52, 52).Shrink(0).Children(func() {
		if bm := appIconBitmap(); bm != nil {
			ui.Image(c, bm).Size(48, 48).Fit(ui.Contain)
		} else {
			ui.Box(c).Size(48, 48).Radius(12).Background(t.Accent).Center().Children(func() {
				ui.Text(c, "X").FontSize(22).Bold().TextColor(t.AccentText)
			})
		}
		var badgeBg ui.Color
		var badgeIc *ui.SVG
		showSpin := false
		switch snap.Phase {
		case updateChecking, updateDownloading, updateInstalling:
			badgeBg = t.Accent
			showSpin = true
		case updateAvailable:
			badgeBg = t.Accent
			badgeIc = iconArrowUp
		case updateUpToDate, updateReady:
			badgeBg = t.Success
			badgeIc = iconBefore
		case updateError:
			badgeBg = t.Danger
			badgeIc = iconClose
		case updateUnavailable:
			badgeBg = t.Warning
			badgeIc = iconLock
		}
		if showSpin || badgeIc != nil {
			ui.Row(c).Absolute().Right(0).Bottom(0).Size(20, 20).Radius(10).Center().
				Background(badgeBg).Border(2, cardBg(t)).Children(func() {
				if showSpin {
					ui.Spinner(c).Size(10, 10).TextColor(ui.RGB(255, 255, 255))
				} else {
					ui.Icon(c, badgeIc).FontSize(11).TextColor(ui.RGB(255, 255, 255))
				}
			})
		}
	})
}

func (a *App) updateModalBody(c *ui.Context, snap updateSnapshot) {
	t := c.Theme()
	ui.Column(c).Padding(18, 22).Gap(14).Children(func() {
		switch snap.Phase {
		case updateChecking, updateIdle:
			ui.Column(c).Padding(16, 18).Gap(10).Radius(10).Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Size(16, 16)
					ui.Text(c, "Contacting GitHub Releases…").FontSize(13).FontWeight(500)
				})
				ui.Progress(c, -1).Label("Checking for updates")
			})

		case updateUpToDate:
			ui.Column(c).Padding(16, 18).Gap(10).Radius(10).Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Size(28, 28).Radius(14).Center().Background(t.Success.Alpha(0.14)).Shrink(0).Children(func() {
						ui.Icon(c, iconCheck).FontSize(15).TextColor(t.Success)
					})
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, "No newer version found").FontSize(13).FontWeight(600)
						checked := "Checked just now"
						if !snap.LastCheck.IsZero() && time.Since(snap.LastCheck) >= time.Minute {
							checked = "Last checked " + ago(snap.LastCheck)
						}
						ui.Text(c, checked+" · Verified against signed release manifests").FontSize(11.5).TextColor(t.TextMuted)
					})
				})
				if snap.SkippedVersion != "" {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 10).Radius(8).
						Background(cardBg(t)).Border(1, subtleBorder(t)).Children(func() {
						ui.Text(c, "You previously skipped "+displayVer(snap.SkippedVersion)+".").
							FontSize(11.5).TextColor(t.TextMuted).Grow(1)
						if ui.Button(c, "Reset").Clicked() {
							a.upd.ResetSkipped()
							a.upd.CheckNow()
						}
					})
				}
			})

		case updateAvailable:
			ui.Column(c).Gap(8).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSparkles).FontSize(13).TextColor(t.Accent)
					ui.Text(c, "What's New").FontSize(12.5).FontWeight(600).Grow(1)
					ui.Link(c, "View on GitHub", releaseTagURL(snap.Version)).FontSize(11.5)
				})
				notesBox := ui.Scroll(c).MaxHeight(270).MinHeight(110).Padding(14, 16).Radius(10).
					Background(insetBg(t)).Border(1, subtleBorder(t))
				notesBox.Children(func() {
					if strings.TrimSpace(snap.Notes) != "" {
						renderMarkdown(c, snap.Notes)
					} else {
						ui.Column(c).Gap(6).Children(func() {
							ui.Text(c, "Release notes were not included in this manifest.").FontSize(12.5).TextColor(t.TextMuted)
							ui.Link(c, "Read the changelog on GitHub", releaseTagURL(snap.Version)).FontSize(12.5)
						})
					}
				})
			})
			autoDL := snap.AutomaticDownloads
			ui.Row(c).Padding(10, 12).Radius(9).Background(insetBg(t)).Border(1, subtleBorder(t)).
				AlignItems(ui.Center).Children(func() {
				if ui.Checkbox(c, &autoDL, "Automatically download future updates in the background").Changed() {
					a.upd.SetAutomaticDownloads(autoDL)
				}
			})

		case updateDownloading:
			pct := 0.0
			if snap.Total > 0 {
				pct = float64(snap.Downloaded) / float64(snap.Total)
			}
			ui.Column(c).Padding(16, 18).Gap(10).Radius(10).Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Downloading signed package…").FontSize(13).FontWeight(600).Grow(1)
					if snap.Total > 0 {
						ui.Textf(c, "%d%%", int(pct*100+0.5)).FontSize(13).FontWeight(700).TextColor(t.Accent)
					}
				})
				if snap.Total > 0 {
					ui.Progress(c, pct).Height(8).Radius(4).Label("Update download progress")
				} else {
					ui.Progress(c, -1).Height(8).Radius(4).Label("Connecting")
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					left := "Connecting to release server…"
					if snap.Total > 0 {
						left = formatBytes(snap.Downloaded) + " of " + formatBytes(snap.Total)
					}
					ui.Text(c, left).FontSize(11.5).TextColor(t.TextMuted).Grow(1)
					if snap.SpeedBPS > 0 {
						ui.Text(c, formatBytes(int64(snap.SpeedBPS))+"/s").FontSize(11.5).TextColor(t.TextMuted)
					}
				})
			})
			ui.Text(c, "You can continue using XDL while this downloads in the background.").
				FontSize(11.5).TextColor(t.TextMuted)

		case updateInstalling:
			ui.Column(c).Padding(16, 18).Gap(12).Radius(10).Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconCheck).FontSize(14).TextColor(t.Success)
					ui.Text(c, "Download complete").FontSize(12.5).TextColor(t.TextMuted)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Size(14, 14)
					ui.Text(c, "Verifying Ed25519 signature and staging update…").FontSize(13).FontWeight(600)
				})
				ui.Progress(c, -1).Height(8).Radius(4).Label("Installing update")
			})

		case updateReady:
			ui.Column(c).Padding(16, 18).Gap(10).Radius(10).Background(t.Success.Alpha(0.08)).
				Border(1, t.Success.Alpha(0.28)).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
					ui.Row(c).Size(28, 28).Radius(14).Center().Background(t.Success.Alpha(0.16)).Shrink(0).Children(func() {
						ui.Icon(c, iconCheck).FontSize(15).TextColor(t.Success)
					})
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, "XDL "+displayVer(snap.Version)+" is installed and verified").FontSize(13).FontWeight(600)
						ui.Text(c, "Restart XDL to switch to the new version. Your library, subscriptions, and settings remain untouched.").
							FontSize(12).TextColor(t.TextMuted)
					})
				})
			})
			if active := a.activeJob(); active != nil {
				ui.Row(c).Padding(11, 14).Gap(10).Radius(10).
					Background(t.Warning.Alpha(0.10)).Border(1, t.Warning.Alpha(0.32)).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Background(t.Warning).Shrink(0)
					ui.Text(c, active.Label()+" is currently running. Choose Restart Later to finish it first, then restart from the sidebar.").
						FontSize(12).TextColor(t.Text).Grow(1)
				})
			}

		case updateUnavailable:
			msg := "This copy of XDL cannot write to its installation folder, so in-app updates are disabled. If you installed it with a package manager, update it there instead."
			if snap.IsDev {
				msg = "Self-updating is turned off in development builds. Signed release builds from GitHub update themselves automatically."
			}
			ui.Column(c).Padding(16, 18).Gap(10).Radius(10).Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
				ui.Text(c, msg).FontSize(12.5).LineHeight(1.48).TextColor(t.Text.Alpha(0.9))
				if !snap.IsDev && runtime.GOOS == "darwin" {
					cmd := "brew upgrade --cask xdl"
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, cmd).Font("monospace").FontSize(12).Selectable().Grow(1).
							Padding(7, 10).Radius(7).Background(cardBg(t)).Border(1, subtleBorder(t))
						if iconButton(c, ui.Button(c, ""), iconCopy, "Copy").Clicked() {
							c.WriteClipboard(cmd)
							a.toast("Copied Homebrew upgrade command")
						}
					})
				}
			})

		case updateError:
			ui.Column(c).Padding(16, 18).Gap(10).Radius(10).
				Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.28)).Children(func() {
				ui.Text(c, "XDL could not reach GitHub Releases or complete the update. Check your network or proxy settings and try again.").
					FontSize(12.5).LineHeight(1.45)
				if snap.ErrDetail != "" {
					ui.Text(c, snap.ErrDetail).Font("monospace").FontSize(11).TextColor(t.TextMuted).
						Padding(8, 10).Radius(7).Background(cardBg(t)).Border(1, subtleBorder(t)).Selectable()
				}
			})
		}
	})
}

func (a *App) updateModalFooter(c *ui.Context, snap updateSnapshot) {
	t := c.Theme()
	ui.Row(c).Padding(14, 22).Gap(8).AlignItems(ui.Center).Children(func() {
		switch snap.Phase {
		case updateChecking, updateIdle:
			ui.Spacer(c)
			if ui.Button(c, "Cancel").Clicked() {
				a.dismissUpdateSheet(snap)
			}

		case updateUpToDate:
			if iconButton(c, ui.Button(c, ""), iconRefresh, "Check Again").Clicked() {
				a.upd.CheckNow()
			}
			ui.Spacer(c)
			if ui.PrimaryButton(c, "Done").Clicked() {
				a.updateSheetOpen = false
			}

		case updateAvailable:
			skip := ui.Button(c, "Skip "+displayVer(snap.Version)).TextColor(t.TextMuted)
			if skip.Clicked() {
				ver := a.upd.Skip()
				a.updateSheetOpen = false
				if ver != "" {
					a.toast("Skipped " + displayVer(ver) + " — check Settings anytime to update")
				}
			}
			ui.Spacer(c)
			if ui.Button(c, "Later").Clicked() {
				a.updateSheetOpen = false
			}
			if iconButton(c, ui.PrimaryButton(c, ""), iconDownload, "Download & Install").Clicked() {
				a.upd.Install()
			}

		case updateDownloading:
			if ui.Button(c, "Cancel").Clicked() {
				a.upd.Cancel()
			}
			ui.Spacer(c)
			if ui.Button(c, "Continue in Background").Clicked() {
				a.updateSheetOpen = false
			}

		case updateInstalling:
			ui.Text(c, "Do not quit XDL while verifying").FontSize(11.5).TextColor(t.TextMuted)
			ui.Spacer(c)
			ui.PrimaryButton(c, "Installing…").Disabled(true)

		case updateReady:
			ui.Spacer(c)
			if ui.Button(c, "Restart Later").Clicked() {
				a.updateSheetOpen = false
			}
			if iconButton(c, ui.PrimaryButton(c, ""), iconRefresh, "Restart Now").Clicked() {
				a.upd.Relaunch()
			}

		case updateUnavailable:
			if iconButton(c, ui.Button(c, ""), iconOpen, "Open Releases").Clicked() {
				c.OpenURL(githubReleasesURL)
			}
			ui.Spacer(c)
			if ui.PrimaryButton(c, "Close").Clicked() {
				a.updateSheetOpen = false
			}

		case updateError:
			if iconButton(c, ui.Button(c, ""), iconOpen, "Releases").Clicked() {
				c.OpenURL(githubReleasesURL)
			}
			ui.Spacer(c)
			if ui.Button(c, "Close").Clicked() {
				a.updateSheetOpen = false
			}
			if iconButton(c, ui.PrimaryButton(c, ""), iconRefresh, "Try Again").Clicked() {
				a.upd.Retry()
			}
		}
	})
}

// updateSettingsCard is the featured Updates section in Settings → General.
func (a *App) updateSettingsCard(c *ui.Context) {
	if a.upd == nil {
		return
	}
	snap := a.upd.Snapshot()
	t := c.Theme()

	card(c, "", func() {
		// Hero status row: app icon + version + live state pill + adaptive action button.
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			if bm := appIconBitmap(); bm != nil {
				ui.Image(c, bm).Size(36, 36).Fit(ui.Contain).Shrink(0)
			}
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, "XDL "+displayVer(version.Version)).FontSize(14).FontWeight(700)
					switch snap.Phase {
					case updateChecking:
						pill(c, "Checking…", t.Accent, t.Accent.Alpha(0.14))
					case updateAvailable:
						pill(c, displayVer(snap.Version)+" available", t.Accent, t.Accent.Alpha(0.15))
					case updateDownloading:
						pct := 0
						if snap.Total > 0 {
							pct = int(float64(snap.Downloaded)/float64(snap.Total)*100 + 0.5)
						}
						pill(c, fmt.Sprintf("Downloading %d%%", pct), t.Accent, t.Accent.Alpha(0.15))
					case updateInstalling:
						pill(c, "Verifying…", t.Accent, t.Accent.Alpha(0.15))
					case updateReady:
						pill(c, displayVer(snap.Version)+" ready", t.Success, t.Success.Alpha(0.15))
					case updateUpToDate:
						pill(c, "Up to date", t.Success, t.Success.Alpha(0.14))
					case updateError:
						pill(c, "Check failed", t.Danger, t.Danger.Alpha(0.14))
					default:
						if !snap.Enabled {
							pill(c, "Manual updates", t.TextMuted, insetBg(t))
						}
					}
				})
				ui.Text(c, updateSummaryLine(snap)).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
			})

			switch snap.Phase {
			case updateChecking:
				ui.Button(c, "Checking…").Disabled(true)
			case updateAvailable:
				if iconButton(c, ui.PrimaryButton(c, ""), iconUpdate, "View Update").Clicked() {
					a.openUpdateSheet()
				}
			case updateDownloading, updateInstalling:
				if ui.Button(c, "View Progress").Clicked() {
					a.openUpdateSheet()
				}
			case updateReady:
				if iconButton(c, ui.PrimaryButton(c, ""), iconRefresh, "Restart to Update").Clicked() {
					a.openUpdateSheet()
				}
			default:
				if iconButton(c, ui.Button(c, ""), iconRefresh, "Check for Updates").Clicked() {
					a.checkForUpdates(true)
				}
			}
		})

		if snap.Phase == updateDownloading && snap.Total > 0 {
			ui.Progress(c, float64(snap.Downloaded)/float64(snap.Total)).Label("Update download progress")
		}

		ui.Divider(c).Background(subtleBorder(t))

		ui.Form(c, func() {
			auto := snap.AutomaticChecks
			ui.Field(c, "Check automatically", func() {
				if ui.Switch(c, &auto).Disabled(!snap.Enabled).Changed() {
					a.upd.SetAutomaticChecks(auto)
				}
			}).Description("Checks GitHub Releases on launch and once every 24 hours.")

			install := snap.AutomaticDownloads
			ui.Field(c, "Download in background", func() {
				if ui.Switch(c, &install).Disabled(!snap.Enabled || !auto).Changed() {
					a.upd.SetAutomaticDownloads(install)
				}
			}).Description("Downloads and verifies signed updates silently; ready the next time you restart XDL.")
		})

		if snap.SkippedVersion != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 12).Radius(8).
				Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
				ui.Text(c, "Skipped "+displayVer(snap.SkippedVersion)+" for automatic prompts.").
					FontSize(11.5).TextColor(t.TextMuted).Grow(1)
				if ui.Button(c, "Restore & Check").Clicked() {
					a.upd.ResetSkipped()
					a.checkForUpdates(true)
				}
			})
		}
	})
}

func updateSummaryLine(snap updateSnapshot) string {
	if !snap.Enabled {
		if snap.IsDev {
			return "Development build — self-updates are enabled in signed releases."
		}
		return "Managed externally — update via Homebrew or GitHub Releases."
	}
	if !snap.LastCheck.IsZero() {
		return "Last checked " + snap.LastCheck.Local().Format("2006-01-02 15:04") + " · Signed with Ed25519"
	}
	return "Signed with Ed25519 · Only verified release packages are installed."
}
