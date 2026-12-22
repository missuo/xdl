package gui

import (
	"fmt"
	"html"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/backend"
	"github.com/missuo/xdl/internal/engine"
)

var timelineLabels = []string{"Media", "Timeline", "Tweets", "With Replies", "Likes", "Bookmarks"}

func timelineOf(label string) string {
	for i, l := range timelineLabels {
		if l == label {
			return engine.TimelineTypes[i]
		}
	}
	return "media"
}

func labelOf(timeline string) string {
	for i, t := range engine.TimelineTypes {
		if t == timeline {
			return timelineLabels[i]
		}
	}
	return "Media"
}

type downloadForm struct {
	label string
	full  bool
}

func (a *App) downloadPage(c *ui.Context) {
	pageHeader(c, "New Download", "Fetch an account's timeline and archive its media locally.", nil)
	a.newDownloadCard(c)
	if j, ok := a.focused(); ok {
		a.jobCard(c, j)
	} else {
		emptyPanel(c, iconDownload, "Ready to archive",
			"Enter a handle or profile URL above to start downloading, send one from the Chrome extension, or trigger a job from the CLI.",
			func() {
				hintChip(c, "@username or x.com/user", false)
				hintChip(c, "Chrome extension", false)
				hintChip(c, "xdl download <user>", true)
			})
	}
}

func (a *App) startFromForm(mode engine.Mode) {
	timeline := timelineOf(a.form.label)
	handle := engine.NormalizeHandle(a.handle)
	if handle == "" && timeline != "bookmarks" {
		a.toast("Enter a username or a profile URL")
		return
	}
	a.submit(engine.Request{Username: handle, TimelineType: timeline, Mode: mode, Full: a.form.full})
	a.handle = ""
}

func (a *App) newDownloadCard(c *ui.Context) {
	t := c.Theme()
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
				if ui.Autocomplete(c, &a.handle, known).Placeholder("@username or x.com/username").
					Label("Account").Disabled(a.form.label == "Bookmarks").Submitted() {
					a.startFromForm(engine.ModeDownload)
				}
			})
			ui.Column(c).Width(150).Gap(5).Children(func() {
				ui.Text(c, "Timeline").FontSize(11.5).FontWeight(500).TextColor(t.TextMuted)
				ui.Select(c, &a.form.label, timelineLabels).Label("Timeline")
			})
			if iconButton(c, ui.PrimaryButton(c, ""), iconDownload, "Download").Clicked() {
				a.startFromForm(engine.ModeDownload)
			}
		})

		ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			changed := false
			changed = filterToggleChip(c, "f-photos", &a.cfg.IncludePhotos, iconImage, "Photos") || changed
			changed = filterToggleChip(c, "f-videos", &a.cfg.IncludeVideos, iconVideo, "Videos") || changed
			changed = filterToggleChip(c, "f-gifs", &a.cfg.IncludeGifs, iconGIF, "GIFs") || changed
			changed = filterToggleChip(c, "f-text", &a.cfg.IncludeText, iconText, "Text") || changed
			changed = filterToggleChip(c, "f-rt", &a.cfg.Retweets, iconRepeat, "Retweets") || changed
			if changed {
				a.saveSettings()
			}
			ui.Box(c).Width(1).Height(18).Background(subtleBorder(t)).Margin(0, 4).Shrink(0)
			ui.Checkbox(c, &a.form.full, "Full refetch").
				Tooltip("Fetch the whole timeline again instead of stopping where the library's copy begins")
			ui.Spacer(c)
			if ui.Button(c, "Fetch Only").Tooltip("Save the timeline to the library without downloading").Clicked() {
				a.startFromForm(engine.ModeFetch)
			}
		})
	}).Shrink(0)
}

func (a *App) jobCard(c *ui.Context, j engine.Job) {
	t := c.Theme()
	card(c, "", func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			name, nick, picture := j.Username, j.Label(), ""
			if j.Account != nil {
				if j.Account.Nick != "" {
					nick = j.Account.Nick
				}
				picture = j.Account.ProfileImage
			}
			ui.Avatar(c, nick, a.avatar(picture)).Size(44, 44).Radius(22).Shrink(0)
			ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, nick).FontSize(15).FontWeight(700).SingleLine()
					stateBadge(c, j.State)
				})
				var parts []string
				if j.TimelineType != "bookmarks" {
					parts = append(parts, "@"+name)
				}
				parts = append(parts, labelOf(j.TimelineType))
				if j.Account != nil && j.Account.FollowersCount > 0 {
					parts = append(parts, compact(j.Account.FollowersCount)+" followers")
				}
				if j.Fetched > 0 {
					parts = append(parts, fmt.Sprintf("%s items (%s new)", formatInt(j.Fetched), formatInt(j.New)))
				}
				ui.Text(c, strings.Join(parts, "  ·  ")).FontSize(12).TextColor(t.TextMuted).SingleLine()
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if !j.State.Finished() {
					if iconButton(c, ui.Button(c, ""), iconStop, "Stop").Clicked() {
						a.eng.Cancel(j.ID)
					}
				} else if j.Mode != engine.ModeFetch {
					if iconButton(c, ui.Button(c, ""), iconRefresh, "Download Again").
						Tooltip("Download what the library holds; existing files are skipped").Clicked() {
						a.submit(engine.Request{Username: j.Username, TimelineType: j.TimelineType, Mode: engine.ModeLibrary})
					}
				}
				if j.OutputDir != "" {
					if iconButton(c, ui.Button(c, ""), iconFolder, "Open Folder").Clicked() {
						a.openPath(a.jobFolder(j))
					}
				}
			})
		})

		if !j.State.Finished() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				switch j.State {
				case engine.StateQueued:
					ui.Progress(c, 0).Grow(1).Height(7).Radius(3.5).Label("Queued")
				case engine.StateFetching:
					ui.Progress(c, -1).Grow(1).Height(7).Radius(3.5).Label("Fetching")
				case engine.StateDownloading:
					ui.Progress(c, float64(j.Percent)/100).Grow(1).Height(7).Radius(3.5).Label("Downloading")
					ui.Textf(c, "%d%%", j.Percent).FontSize(12).FontWeight(600).TextColor(t.Accent).Shrink(0)
				}
			})
		}

		if j.State == engine.StateFailed {
			ui.Row(c).Gap(8).Padding(8, 11).Radius(8).Background(t.Danger.Alpha(0.10)).
				Border(1, t.Danger.Alpha(0.28)).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconX).FontSize(14).TextColor(t.Danger).Shrink(0)
				ui.Text(c, j.Summary()).FontSize(12).TextColor(t.Danger).Selectable().Grow(1)
			})
		} else {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, j.Summary()).FontSize(12).TextColor(t.TextMuted).Selectable()
				if j.State == engine.StateDownloading || (j.State.Finished() && j.Total > 0) {
					ui.Spacer(c)
					metric := func(val int, label string, col ui.Color) {
						ui.Row(c).Gap(4).Padding(2.5, 8).Radius(6).Background(insetBg(t)).AlignItems(ui.Center).Children(func() {
							ui.Text(c, formatInt(val)).FontSize(11.5).FontWeight(600).TextColor(col)
							ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
						})
					}
					metric(j.Downloaded, "downloaded", t.Success)
					metric(j.Skipped+j.Known, "skipped", t.TextMuted)
					failCol := t.TextMuted
					if j.Failed > 0 {
						failCol = t.Danger
					}
					metric(j.Failed, "failed", failCol)
				}
			})
		}
	}).Shrink(0)

	if len(a.items) > 0 && a.itemsJob == j.ID {
		a.itemsTable(c)
	} else if j.State == engine.StateFetching {
		ui.Column(c).Grow(1)
	}
}

// jobFolder is where a job's files land: the account's folder when the
// folder template is the default one.
func (a *App) jobFolder(j engine.Job) string {
	if j.TimelineType != "bookmarks" && j.TimelineType != "likes" &&
		strings.TrimSpace(a.cfg.FolderTemplate) == "{handle}" {
		dir := backend.GetFolderPath(j.OutputDir, j.Username)
		if backend.CheckFolderExists(j.OutputDir, j.Username) {
			return dir
		}
	}
	return j.OutputDir
}

var itemColumns = []ui.TableColumn{
	{Title: "#", Width: 48, Align: ui.End, Fixed: true},
	{Title: "Type", Width: 88},
	{Title: "Date", Width: 138},
	{Title: "Post"},
	{Title: "Status", Width: 146},
}

func (a *App) itemsTable(c *ui.Context) {
	t := c.Theme()
	items := a.items
	a.itemsList.Selected = &a.itemRow
	a.itemsList.Key = func(i int) any { return i }
	tableFrame(c, func() {
		table := ui.Table(c, &a.itemsList, itemColumns, len(items), func(row, col int) {
			it := items[row]
			sel := row == a.itemRow
			muted := rowMutedColor(t, sel)
			switch col {
			case 0:
				ui.Textf(c, "%d", row+1).TextColor(muted).FontSize(12)
			case 1:
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					icCol := typeColors[it.Type]
					if sel {
						icCol = t.AccentText
					}
					ui.Icon(c, typeIcon(it.Type)).FontSize(13).TextColor(icCol)
					ui.Text(c, typeName(it.Type)).FontSize(12).SingleLine()
				})
			case 2:
				ui.Text(c, shortDate(it.Date)).FontSize(12).TextColor(muted).SingleLine()
			case 3:
				text := it.Content
				if text == "" {
					text = it.URL
				}
				ui.Text(c, strings.ReplaceAll(html.UnescapeString(text), "\n", " ")).FontSize(12).SingleLine()
			case 4:
				itemStatusSelected(c, it.Status, sel)
			}
		}).Grow(1).Basis(0)
		if table.Submitted() && a.itemRow >= 0 && a.itemRow < len(items) {
			a.openItem(items[a.itemRow])
		}
		table.ContextMenu(func(m *ui.Menu) {
			if a.itemRow < 0 || a.itemRow >= len(items) {
				return
			}
			it := items[a.itemRow]
			if m.Item("Open File").Disabled(it.Path == "").Chosen() {
				a.openPath(it.Path)
			}
			if m.Item("Show in Folder").Disabled(it.Path == "").Chosen() {
				a.openPath(filepath.Dir(it.Path))
			}
			if m.Item("Open Post on X").Chosen() {
				c.OpenURL(fmt.Sprintf("https://x.com/i/status/%d", int64(it.TweetID)))
			}
			if m.Item("Copy Media URL").Chosen() {
				c.WriteClipboard(it.URL)
			}
		})
	})
}

func (a *App) openItem(it engine.Item) {
	if it.Path != "" {
		a.openPath(it.Path)
	}
}

func itemStatus(c *ui.Context, status string) {
	itemStatusSelected(c, status, false)
}

func itemStatusSelected(c *ui.Context, status string, sel bool) {
	t := c.Theme()
	muted := rowMutedColor(t, sel)
	switch status {
	case "success":
		icCol := t.Success
		if sel {
			icCol = t.AccentText
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconCheck).TextColor(icCol).FontSize(13)
			ui.Text(c, "Downloaded").FontSize(12).SingleLine()
		})
	case "skipped":
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconSkip).TextColor(muted).FontSize(13)
			ui.Text(c, "On disk").FontSize(12).TextColor(muted).SingleLine()
		})
	case "failed":
		col := t.Danger
		if sel {
			col = t.AccentText
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconX).TextColor(col).FontSize(13)
			ui.Text(c, "Failed").FontSize(12).TextColor(col).SingleLine()
		})
	case engine.StatusDownloadedBefore:
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconBefore).TextColor(muted).FontSize(13)
			ui.Text(c, "Previously saved").FontSize(12).TextColor(muted).SingleLine()
		})
	case "cancelled":
		col := t.Warning
		if sel {
			col = t.AccentText
		}
		ui.Text(c, "Stopped").FontSize(12).TextColor(col).SingleLine()
	default:
		ui.Text(c, "—").FontSize(12).TextColor(muted).SingleLine()
	}
}

// shortDate writes X's timestamps (Twitter's Ruby dates, or
// RFC 3339) as local "2026-01-02 15:04".
func shortDate(s string) string {
	for _, layout := range []string{time.RubyDate, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Local().Format("2006-01-02 15:04")
		}
	}
	return s
}
