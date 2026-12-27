package gui

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/backend"
	"github.com/missuo/xdl/internal/engine"
	"github.com/missuo/xdl/internal/schedule"
)

type subscriptionForm struct {
	handle   string
	timeline string
	interval string
}

var intervalLabels = []string{"Every hour", "Every 6 hours", "Every 12 hours", "Every day", "Every week"}
var intervalValues = []time.Duration{time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

func intervalOf(label string) time.Duration {
	for i, l := range intervalLabels {
		if l == label {
			return intervalValues[i]
		}
	}
	return schedule.DefaultInterval
}

var subColumns = []ui.TableColumn{
	{Title: "Account"},
	{Title: "Schedule", Width: 112},
	{Title: "Last check", Width: 112},
	{Title: "Result"},
	{Title: "Next check", Width: 126, Align: ui.End},
}

func (a *App) loadSubscriptions() {
	subs, err := backend.ListSubscriptions()
	if err != nil {
		return
	}
	unsubscribed, err := backend.DownloadedUnsubscribed()
	if err != nil {
		log.Printf("subscriptions: %v", err)
	}
	a.win.Update(func() {
		a.subs, a.unsubscribed = subs, unsubscribed
		if a.subRow >= len(subs) {
			a.subRow = -1
		}
	})
}

func (a *App) subscribe(handle, timeline string, every time.Duration) {
	go func() {
		sub, err := a.sched.Subscribe(handle, timeline, every)
		a.win.Update(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.toast(fmt.Sprintf("Subscribed to @%s — checking now, then every %s", sub.Username, schedule.Describe(sub.IntervalMins)))
		})
		a.loadSubscriptions()
	}()
}

func (a *App) subscribeDownloaded(every time.Duration) {
	go func() {
		subs, err := a.sched.SubscribeDownloaded(every)
		a.win.Update(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.toast(fmt.Sprintf("Added %s — checking now, then every %s",
				countOf(len(subs), "subscription"), schedule.Describe(int(every/time.Minute))))
		})
		a.loadSubscriptions()
	}()
}

func countOf(n int, unit string) string {
	if n != 1 {
		unit += "s"
	}
	return formatInt(n) + " " + unit
}

func (a *App) updateSubscription(id int64, every time.Duration, enabled bool) {
	go func() {
		if _, err := a.sched.Update(id, every, enabled); err != nil {
			a.win.Update(func() { a.toast(err.Error()) })
		}
		a.loadSubscriptions()
	}()
}

func (a *App) subscriptionsPage(c *ui.Context) {
	t := c.Theme()
	activeCount, pausedCount := 0, 0
	for _, s := range a.subs {
		if s.Enabled {
			activeCount++
		} else {
			pausedCount++
		}
	}

	pageHeader(c, "Subscriptions", "XDL checks these accounts on a schedule and archives new posts automatically.", func() {
		if activeCount > 0 {
			dotPill(c, fmt.Sprintf("%d active", activeCount), t.Success, t.Success, t.Success.Alpha(0.13))
		}
		if pausedCount > 0 {
			dotPill(c, fmt.Sprintf("%d paused", pausedCount), t.Warning, t.Warning, t.Warning.Alpha(0.13))
		}
		if len(a.unsubscribed) > 0 && ui.Button(c, "Subscribe All Downloaded…").
			Tooltip("Subscribe to every account you downloaded before that has no subscription").Clicked() {
			a.confirmSubDownloaded = true
		}
	})
	every := intervalOf(a.subForm.interval)
	if ui.AlertDialog(c, &a.confirmSubDownloaded,
		"Add "+countOf(len(a.unsubscribed), "subscription")+"?",
		fmt.Sprintf("XDL checks every account you downloaded before now, then %s, and downloads what is new. Accounts already subscribed, paused ones too, stay as they are.",
			strings.ToLower(intervalLabel(int(every/time.Minute)))),
		"Cancel", "Subscribe") == 1 {
		a.subscribeDownloaded(every)
	}

	card(c, "", func() {
		ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Column(c).Grow(1).Gap(5).Children(func() {
				ui.Text(c, "Account").FontSize(11.5).FontWeight(500).TextColor(t.TextMuted)
				known := make([]string, 0, len(a.accounts))
				for _, acc := range a.accounts {
					if acc.Username != "bookmarks" {
						known = append(known, "@"+acc.Username)
					}
				}
				if ui.Autocomplete(c, &a.subForm.handle, known).Placeholder("@username or x.com/username").Label("Account").Submitted() {
					a.submitSubForm()
				}
			})
			ui.Column(c).Width(140).Gap(5).Children(func() {
				ui.Text(c, "Timeline").FontSize(11.5).FontWeight(500).TextColor(t.TextMuted)
				ui.Select(c, &a.subForm.timeline, timelineLabels).Label("Timeline")
			})
			ui.Column(c).Width(152).Gap(5).Children(func() {
				ui.Text(c, "Interval").FontSize(11.5).FontWeight(500).TextColor(t.TextMuted)
				ui.Select(c, &a.subForm.interval, intervalLabels).Label("Check interval")
			})
			if iconButton(c, ui.PrimaryButton(c, ""), iconSchedule, "Subscribe").Clicked() {
				a.submitSubForm()
			}
		})
	}).Shrink(0)

	subs := a.subs
	if len(subs) == 0 {
		emptyPanel(c, iconSchedule, "No subscriptions yet",
			"Add an account above to check it automatically. Any check missed while XDL was closed catches up on launch.",
			func() {
				hintChip(c, "xdl sub add <user> 1d", true)
			})
		return
	}

	var sel *backend.Subscription
	if a.subRow >= 0 && a.subRow < len(subs) {
		sel = &subs[a.subRow]
	}

	a.subsList.Selected = &a.subRow
	a.subsList.Key = func(i int) any { return subs[i].ID }
	tableFrame(c, func() {
		table := ui.Table(c, &a.subsList, subColumns, len(subs), func(row, col int) {
			s := subs[row]
			isSel := row == a.subRow
			muted := rowMutedColor(t, isSel)
			switch col {
			case 0:
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					label := engine.Job{Username: s.Username, TimelineType: s.TimelineType}.Label()
					ui.Text(c, label).FontSize(12.5).FontWeight(600).SingleLine()
					if !s.Enabled {
						if isSel {
							pill(c, "Paused", t.AccentText, t.AccentText.Alpha(0.22))
						} else {
							pill(c, "Paused", t.Warning, t.Warning.Alpha(0.15))
						}
					}
				})
			case 1:
				ui.Text(c, intervalLabel(s.IntervalMins)).FontSize(12).SingleLine()
			case 2:
				last := "never"
				if s.LastRun != nil {
					last = ago(*s.LastRun)
				}
				ui.Text(c, last).FontSize(12).TextColor(muted).SingleLine()
			case 3:
				col := muted
				text := s.LastMessage
				switch s.LastStatus {
				case "running":
					text = "Checking…"
					if !isSel {
						col = t.Accent
					} else {
						col = t.AccentText
					}
				case string(engine.StateFailed):
					if !isSel {
						col = t.Danger
					} else {
						col = t.AccentText
					}
				case backend.StatusUnavailable:
					if !isSel {
						col = t.Warning
					} else {
						col = t.AccentText
					}
					if s.UnavailableSince != nil {
						text += " · since " + s.UnavailableSince.Local().Format("Jan 2")
					}
				case "":
					text = "—"
				}
				ui.Text(c, text).FontSize(12).TextColor(col).SingleLine().Tooltip(text)
			case 4:
				next := until(s.NextRun)
				if !s.Enabled {
					next = "paused"
				}
				ui.Text(c, next).FontSize(12).TextColor(muted).SingleLine()
			}
		}).Grow(1).Basis(0)

		if table.Submitted() && sel != nil {
			a.checkNow(*sel)
		}
		table.ContextMenu(func(m *ui.Menu) {
			if sel == nil {
				return
			}
			s := *sel
			if m.Item("Check Now").Chosen() {
				a.checkNow(s)
			}
			if s.Enabled {
				if m.Item("Pause").Chosen() {
					a.updateSubscription(s.ID, 0, false)
				}
			} else if m.Item("Resume").Chosen() {
				a.updateSubscription(s.ID, 0, true)
			}
			m.Submenu("Check Every", func(m *ui.Menu) {
				for i, label := range intervalLabels {
					d := intervalValues[i]
					if m.Item(label).Checked(time.Duration(s.IntervalMins)*time.Minute == d).Chosen() {
						a.updateSubscription(s.ID, d, s.Enabled)
					}
				}
			})
			if m.Item("Open Folder").Chosen() {
				a.openPath(backend.GetFolderPath(a.downloadDir(), s.Username))
			}
			m.Separator()
			if m.Item("Unsubscribe…").Danger().Chosen() {
				a.confirmSub = true
			}
		})
	})

	if ui.AlertDialog(c, &a.confirmSub, "Unsubscribe?", "XDL stops checking the account. Its downloads and library entry stay.",
		"Cancel", "Unsubscribe") == 1 && sel != nil {
		id := sel.ID
		go func() {
			if err := a.sched.Unsubscribe(id); err != nil {
				a.win.Update(func() { a.toast(err.Error()) })
			}
			a.loadSubscriptions()
		}()
	}
	ui.Text(c, "Double-click to check now · Right-click to pause, change interval, or unsubscribe.").
		FontSize(11.5).TextColor(t.TextMuted)
}

func (a *App) submitSubForm() {
	handle := engine.NormalizeHandle(a.subForm.handle)
	timeline := timelineOf(a.subForm.timeline)
	if handle == "" && timeline != "bookmarks" {
		a.toast("Enter a username or a profile URL")
		return
	}
	a.subscribe(handle, timeline, intervalOf(a.subForm.interval))
	a.subForm.handle = ""
}

func (a *App) checkNow(s backend.Subscription) {
	go func() {
		j, err := a.sched.RunNow(s.ID)
		a.win.Update(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.applyJob(j, false)
			a.toast("Checking " + j.Label())
		})
		a.loadSubscriptions()
	}()
}

func until(at time.Time) string {
	d := time.Until(at)
	switch {
	case d <= time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("in %d min", int(d.Minutes()))
	case sameDay(at, time.Now()):
		return "today " + at.Format("15:04")
	case sameDay(at, time.Now().AddDate(0, 0, 1)):
		return "tomorrow " + at.Format("15:04")
	}
	return at.Format("Jan 2 15:04")
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

func intervalLabel(mins int) string {
	for i, d := range intervalValues {
		if time.Duration(mins)*time.Minute == d {
			return intervalLabels[i]
		}
	}
	return "Every " + schedule.Describe(mins)
}
