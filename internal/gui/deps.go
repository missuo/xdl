package gui

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/backend"
)

// toolInfo is what the Dependencies tab shows of a tool, read off the main
// thread: finding a tool and asking its version run programs.
type toolInfo struct {
	path, version string
}

func (a *App) checkTools() {
	if a.toolsChecking {
		return
	}
	a.toolsChecking = true
	go func() {
		found := map[string]toolInfo{}
		for _, t := range backend.Tools {
			found[t.Name] = toolInfo{path: t.Path(), version: t.Version()}
		}
		a.win.Update(func() {
			a.tools, a.toolsChecked, a.toolsChecking = found, time.Now(), false
		})
	}()
}

func (a *App) depsSection(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Optional companion tools installed through your package manager. XDL never downloads external binaries.").
			FontSize(12).TextColor(t.TextMuted).Grow(1)
		label := "Check Again"
		if a.toolsChecking {
			label = "Checking…"
		}
		if iconButton(c, ui.Button(c, ""), iconRefresh, label).Disabled(a.toolsChecking).Clicked() {
			a.checkTools()
		}
	})
	ui.Column(c).Gap(12).Children(func() {
		for _, tool := range backend.Tools {
			info, known := a.tools[tool.Name]
			card(c, "", func() {
				ui.Column(c).Gap(8).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tool.Title).FontSize(14).FontWeight(600)
						switch {
						case !known:
							dotPill(c, "Checking…", t.TextMuted, t.TextMuted, insetBg(t))
						case info.path == "":
							dotPill(c, "Not installed", t.Warning, t.Warning, t.Warning.Alpha(0.14))
						default:
							dotPill(c, "Installed", t.Success, t.Success, t.Success.Alpha(0.14))
						}
					})
					ui.Text(c, tool.Purpose).FontSize(12).LineHeight(1.45).TextColor(t.TextMuted)
					if known && info.path != "" {
						text := info.path
						if info.version != "" {
							text = info.version + "  ·  " + text
						}
						ui.Text(c, text).Font("monospace").FontSize(11.5).TextColor(t.TextMuted).
							Padding(7, 10).Radius(7).Background(insetBg(t)).Border(1, subtleBorder(t)).Selectable()
					}
					if known && info.path == "" {
						cmd := tool.InstallCommand()
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, cmd).Font("monospace").FontSize(12).Selectable().Grow(1).
								Padding(7, 10).Radius(7).Background(insetBg(t)).Border(1, subtleBorder(t))
							if iconButton(c, ui.Button(c, ""), iconCopy, "Copy").Clicked() {
								c.WriteClipboard(cmd)
								a.toast("Copied — run it in a terminal, then click Check Again")
							}
						})
					}
				})
			})
		}
	})
}
