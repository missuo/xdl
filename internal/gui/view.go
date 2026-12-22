package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/internal/engine"
	"github.com/missuo/xdl/internal/version"
)

func (a *App) view(c *ui.Context) {
	c.SetTheme(xdlTheme(c.Theme()))
	for _, m := range toastQueue {
		c.Toast(m)
	}
	toastQueue = nil
	t := c.Theme()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		ui.Column(c).Grow(1).Basis(0).Background(t.Background).Children(func() {
			// The window controls sit over the sidebar: the page starts
			// at the top, its header dragging the window.
			bar := c.TitleBar()
			body := ui.Column(c).Grow(1).Padding(max(bar.Height, 28)+8, 28, 22).Gap(16)
			body.Children(func() {
				switch a.page {
				case pageDownload:
					a.downloadPage(c)
				case pageQueue:
					a.queuePage(c)
				case pageLibrary:
					a.libraryPage(c)
				case pageProfile:
					a.profilePage(c)
				case pageSettings:
					a.settingsPage(c)
				case pageSubs:
					a.subscriptionsPage(c)
				case pageLogs:
					a.logsPage(c)
				}
			})
		})
	})
	a.updateModal(c)
}

func (a *App) sidebar(c *ui.Context) {
	t := c.Theme()
	bar := c.TitleBar()
	queued, running := 0, 0
	for _, j := range a.jobs {
		switch j.State {
		case engine.StateQueued:
			queued++
		case engine.StateFetching, engine.StateDownloading:
			running++
		}
	}
	ui.Column(c).Width(228).Shrink(0).Background(sidebarBg(t)).
		BorderWidth(0, 1, 0, 0).BorderColor(subtleBorder(t)).Children(func() {
		// Brand header under traffic lights, level with page title.
		ui.Row(c).Padding(max(bar.Height, 28)+8, 16, 14).Gap(10).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
			if bm := appIconBitmap(); bm != nil {
				ui.Image(c, bm).Size(30, 30).Fit(ui.Contain).Shrink(0)
			}
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, "XDL").FontSize(17).FontWeight(700).LetterSpacing(-0.3)
				ui.Text(c, "Media Archiver").FontSize(11).TextColor(t.TextMuted)
			})
		})

		page := a.page
		if page == pageProfile {
			page = pageLibrary
		}
		if ui.Sidebar(c, &page, func() {
			ui.SidebarSection(c, "Workspace", nil, func() {
				ui.SidebarItem(c, pageDownload, iconDownload, "New Download")
				ui.SidebarItem(c, pageQueue, iconQueue, "Queue").Children(func() {
					if n := queued + running; n > 0 {
						b := ui.Badge(c, fmt.Sprint(n))
						if running > 0 {
							b.Background(t.Accent.Alpha(0.18)).TextColor(t.Accent)
						}
					}
				})
				ui.SidebarItem(c, pageSubs, iconSchedule, "Subscriptions").Children(func() {
					if len(a.subs) > 0 {
						ui.Badge(c, fmt.Sprint(len(a.subs)))
					}
				})
				ui.SidebarItem(c, pageLibrary, iconLibrary, "Library").Children(func() {
					if len(a.accounts) > 0 {
						ui.Badge(c, fmt.Sprint(len(a.accounts)))
					}
				})
			})
			ui.SidebarSection(c, "System", nil, func() {
				ui.SidebarItem(c, pageSettings, iconSettings, "Settings")
				ui.SidebarItem(c, pageLogs, iconLogs, "Logs")
			})
		}).Grow(1).Background(ui.Transparent).Label("Pages").Changed() {
			a.navigate(page)
		}

		a.sidebarFooter(c)
	})
}

func (a *App) navigate(page string) {
	a.page = page
	switch page {
	case pageSettings:
		a.cfg = a.store.Get()
		a.loadNumbers()
		go a.loadToken()
		go a.loadHistoryCount()
	case pageSubs:
		go a.loadSubscriptions()
	case pageLibrary:
		go a.loadAccounts()
	}
}

func (a *App) sidebarFooter(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Padding(10, 12, 14).Gap(8).Shrink(0).Children(func() {
		// Active job compact card (click to jump back to Download view).
		if active := a.activeJob(); active != nil {
			jobCard := ui.Column(c.Key("sb-job")).Padding(10, 11).Gap(6).Radius(10).
				Background(cardBg(t)).Border(1, subtleBorder(t)).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Active job " + active.Label())
			jobCard.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent).Shrink(0)
					ui.Text(c, active.Label()).FontSize(11.5).FontWeight(600).Grow(1).SingleLine()
					if active.State == engine.StateDownloading {
						ui.Textf(c, "%d%%", active.Percent).FontSize(11).FontWeight(600).TextColor(t.Accent)
					}
				})
				if active.State == engine.StateDownloading {
					ui.Progress(c, float64(active.Percent)/100).Label("Download progress")
				} else {
					ui.Progress(c, -1).Label("Fetching")
				}
				ui.Text(c, active.Summary()).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
			})
			if jobCard.Clicked() {
				a.showJob(*active)
			}
		}

		// Ambient update card (visible when update detected, downloading, verifying, or ready).
		a.sidebarUpdateCard(c)

		ui.Divider(c).Background(subtleBorder(t)).Margin(2, 0, 0, 0)

		// Quiet footer bar: browser bridge indicator + clickable version/update check.
		ui.Row(c).Gap(6).Padding(2, 4, 0, 4).AlignItems(ui.Center).Children(func() {
			dot, label := t.Success, "Bridge :"+port(a.srv.Addr())
			tip := "Local API & browser extension bridge listening on " + a.srv.Addr()
			if a.apiErr != "" {
				dot, label, tip = t.Danger, "Bridge offline", a.apiErr
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).Tooltip(tip).Children(func() {
				ui.Box(c).Size(7, 7).Radius(3.5).Background(dot).Shrink(0)
				ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
			})

			checking := a.upd != nil && a.upd.Snapshot().Phase == updateChecking
			verTip := "Check for updates"
			if checking {
				verTip = "Checking for updates…"
			}
			verBtn := ui.Row(c.Key("sb-ver")).Gap(4).Padding(3, 7).Radius(6).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(verTip).Tooltip(verTip).Shrink(0)
			if verBtn.Hovered() {
				verBtn.Background(t.SurfaceHover)
			}
			verBtn.Children(func() {
				if checking {
					ui.Spinner(c).Size(10, 10)
				} else {
					ui.Icon(c, iconRefresh).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Text(c, displayVer(version.Version)).FontSize(11).FontWeight(500).TextColor(t.TextMuted).SingleLine()
			})
			if verBtn.Clicked() {
				a.checkForUpdates(true)
			}
		})
	})
}

// pageHeader is a page's title row; actions go on its right.
func pageHeader(c *ui.Context, title, subtitle string, actions func()) {
	t := c.Theme()
	ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).DragWindow().Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(21).FontWeight(700).LetterSpacing(-0.3)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(t.TextMuted).SingleLine()
			}
		})
		if actions != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(actions)
		}
	})
}

func stateColor(t *ui.Theme, s engine.State) ui.Color {
	switch s {
	case engine.StateDone:
		return t.Success
	case engine.StateFailed:
		return t.Danger
	case engine.StateCancelled:
		return t.Warning
	case engine.StateQueued:
		return t.TextMuted
	}
	return t.Accent
}

var stateNames = map[engine.State]string{
	engine.StateQueued:      "Queued",
	engine.StateFetching:    "Fetching",
	engine.StateDownloading: "Downloading",
	engine.StateDone:        "Done",
	engine.StateFailed:      "Failed",
	engine.StateCancelled:   "Cancelled",
}

func stateBadge(c *ui.Context, s engine.State) {
	stateBadgeSelected(c, s, false)
}

func stateBadgeSelected(c *ui.Context, s engine.State, selected bool) {
	t := c.Theme()
	col := stateColor(t, s)
	if selected {
		dotPill(c, stateNames[s], t.AccentText, t.AccentText, t.AccentText.Alpha(0.22))
		return
	}
	dotPill(c, stateNames[s], col, col, col.Alpha(0.14))
}

var sourceNames = map[string]string{
	"gui": "App", "cli": "CLI", "extension": "Browser", "api": "API", "clipboard": "Clipboard",
	"schedule": "Subscription", "agent": "Agent",
}

func port(addr string) string {
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		return addr[i+1:]
	}
	return addr
}

func compact(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
