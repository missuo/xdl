package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *App) logsPage(c *ui.Context) {
	t := c.Theme()
	lines := a.filteredLogs()
	subtitle := fmt.Sprintf("%s events recorded since launch.", formatInt(len(a.logs)))
	if a.logFilter != "" {
		subtitle = fmt.Sprintf("Showing %s of %s events.", formatInt(len(lines)), formatInt(len(a.logs)))
	}
	pageHeader(c, "Logs", subtitle, func() {
		ui.SearchField(c, &a.logFilter).Placeholder("Filter logs…").Label("Filter logs").Width(190)
		if iconButton(c, ui.Button(c, ""), iconCopy, "Copy").Disabled(len(lines) == 0).Clicked() {
			c.WriteClipboard(strings.Join(lines, "\n"))
			a.toast("Copied log output")
		}
	})

	if len(lines) == 0 {
		msg := "Activity logs will stream here as XDL runs."
		if a.logFilter != "" {
			msg = "No log lines match \"" + a.logFilter + "\"."
		}
		emptyPanel(c, iconLogs, "No log entries", msg, nil)
		return
	}

	logList.FollowEnd = a.logFilter == ""
	box := ui.Column(c).Grow(1).Basis(0).Radius(12).Background(insetBg(t)).
		Border(1, subtleBorder(t)).Padding(6, 4).Clip()
	box.Children(func() {
		ui.List(c, &logList, len(lines), func(i int) {
			line := lines[i]
			col := t.Text.Alpha(0.88)
			lower := strings.ToLower(line)
			switch {
			case strings.Contains(lower, "error") || strings.Contains(lower, "failed"):
				col = t.Danger
			case strings.Contains(lower, "warn") || strings.Contains(lower, "retry"):
				col = t.Warning
			}
			ui.Text(c, line).Font("monospace").FontSize(11.5).LineHeight(1.4).
				TextColor(col).Padding(2, 10).Selectable()
		}).Grow(1).Basis(0)
	})
}

func (a *App) filteredLogs() []string {
	q := strings.ToLower(strings.TrimSpace(a.logFilter))
	if q == "" {
		return a.logs
	}
	out := make([]string, 0, len(a.logs))
	for _, l := range a.logs {
		if strings.Contains(strings.ToLower(l), q) {
			out = append(out, l)
		}
	}
	return out
}

var logList ui.ListState
