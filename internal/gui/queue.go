package gui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/internal/engine"
)

var jobColumns = []ui.TableColumn{
	{Title: "Account"},
	{Title: "Mode", Width: 96},
	{Title: "Source", Width: 92},
	{Title: "State", Width: 118},
	{Title: "Progress", Width: 260},
	{Title: "Added", Width: 88, Align: ui.End},
}

var modeNames = map[engine.Mode]string{
	engine.ModeDownload: "Download",
	engine.ModeFetch:    "Fetch",
	engine.ModeLibrary:  "From library",
}

func (a *App) queuePage(c *ui.Context) {
	t := c.Theme()
	var active, queued, done, failed, finished int
	for _, j := range a.jobs {
		switch j.State {
		case engine.StateFetching, engine.StateDownloading:
			active++
		case engine.StateQueued:
			queued++
		case engine.StateDone:
			done++
			finished++
		case engine.StateFailed:
			failed++
			finished++
		case engine.StateCancelled:
			finished++
		}
	}

	clearLabel := "Clear Finished"
	if finished > 0 {
		clearLabel = fmt.Sprintf("Clear Finished (%d)", finished)
	}
	pageHeader(c, "Queue", "Jobs from the app, browser extension, CLI, and subscriptions run one at a time.", func() {
		if ui.Button(c, clearLabel).Disabled(finished == 0).Clicked() {
			a.eng.ClearFinished()
		}
	})

	jobs := a.jobs
	if len(jobs) == 0 {
		emptyPanel(c, iconQueue, "The queue is empty",
			"Start a download from the workspace, click the XDL button on an X profile in Chrome, or send a job from the CLI.",
			func() {
				hintChip(c, "Chrome extension", false)
				hintChip(c, "xdl send <user>", true)
			})
		return
	}

	// Compact queue health strip.
	ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Wrap().Children(func() {
		if active > 0 {
			dotPill(c, fmt.Sprintf("%d active", active), t.Accent, t.Accent, t.Accent.Alpha(0.13))
		}
		if queued > 0 {
			dotPill(c, fmt.Sprintf("%d queued", queued), t.TextMuted, t.TextMuted, insetBg(t))
		}
		if done > 0 {
			dotPill(c, fmt.Sprintf("%d completed", done), t.Success, t.Success, t.Success.Alpha(0.13))
		}
		if failed > 0 {
			dotPill(c, fmt.Sprintf("%d failed", failed), t.Danger, t.Danger, t.Danger.Alpha(0.13))
		}
		ui.Spacer(c)
		ui.Text(c, "Double-click a job to inspect · Right-click for actions").FontSize(11.5).TextColor(t.TextMuted)
	})

	a.jobsList.Selected = &a.jobRow
	a.jobsList.Key = func(i int) any { return jobs[i].ID }
	tableFrame(c, func() {
		table := ui.Table(c, &a.jobsList, jobColumns, len(jobs), func(row, col int) {
			j := jobs[row]
			sel := row == a.jobRow
			muted := rowMutedColor(t, sel)
			switch col {
			case 0:
				ui.Text(c, j.Label()).FontSize(12.5).FontWeight(600).SingleLine()
			case 1:
				ui.Text(c, modeNames[j.Mode]).FontSize(12).SingleLine()
			case 2:
				ui.Text(c, sourceNames[j.Source]).FontSize(12).TextColor(muted).SingleLine()
			case 3:
				stateBadgeSelected(c, j.State, sel)
			case 4:
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					switch j.State {
					case engine.StateDownloading:
						ui.Progress(c, float64(j.Percent)/100).Width(84).Label("Progress")
						ui.Textf(c, "%d/%d · %d%%", j.Current, j.Total, j.Percent).FontSize(12).SingleLine()
					case engine.StateFetching:
						ui.Progress(c, -1).Width(84).Label("Fetching")
						ui.Textf(c, "page %d · %d items", j.Pages, j.Fetched).FontSize(12).SingleLine()
					default:
						text := j.Summary()
						col := muted
						if j.State == engine.StateFailed {
							text = j.Error
							if !sel {
								col = t.Danger
							} else {
								col = t.AccentText
							}
						}
						ui.Text(c, text).FontSize(12).TextColor(col).SingleLine().Tooltip(text)
					}
				})
			case 5:
				ui.Text(c, ago(j.CreatedAt)).FontSize(12).TextColor(muted).SingleLine()
			}
		}).Grow(1).Basis(0)
		if table.Submitted() && a.jobRow >= 0 && a.jobRow < len(jobs) {
			a.showJob(jobs[a.jobRow])
		}
		table.ContextMenu(func(m *ui.Menu) {
			if a.jobRow < 0 || a.jobRow >= len(jobs) {
				return
			}
			j := jobs[a.jobRow]
			if m.Item("Show Details").Chosen() {
				a.showJob(j)
			}
			if m.Item("Open Folder").Disabled(j.OutputDir == "").Chosen() {
				a.openPath(a.jobFolder(j))
			}
			m.Separator()
			if m.Item("Cancel").Disabled(j.State.Finished()).Chosen() {
				a.eng.Cancel(j.ID)
			}
			if m.Item("Retry").Disabled(!j.State.Finished()).Chosen() {
				a.submit(engine.Request{Username: j.Username, TimelineType: j.TimelineType, Mode: j.Mode})
			}
			if m.Item("Remove").Disabled(!j.State.Finished()).Chosen() {
				a.eng.Remove(j.ID)
			}
		})
	})
}

func (a *App) showJob(j engine.Job) {
	a.focusJob = j.ID
	a.items, a.itemsJob = nil, ""
	a.loadItems(j.ID)
	a.page = pageDownload
}

func ago(at time.Time) string {
	d := time.Since(at)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return at.Format("15:04")
	}
	return at.Format("Jan 2")
}
