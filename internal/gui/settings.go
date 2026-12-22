package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/missuo/xdl/backend"
	"github.com/missuo/xdl/internal/settings"
)

func (a *App) loadToken() {
	token, err := backend.GetStoredAuthToken("public")
	a.win.Update(func() {
		if err != nil {
			a.toast("Keychain: " + err.Error())
			return
		}
		a.token, a.tokenSaved = token, token != ""
	})
}

func (a *App) saveToken() {
	token := strings.TrimSpace(a.token)
	go func() {
		err := backend.SetStoredAuthToken("public", token)
		a.win.Update(func() {
			if err != nil {
				a.toast("Saving the token failed: " + err.Error())
				return
			}
			a.tokenSaved = token != ""
			if token == "" {
				a.toast("Removed the auth token")
			} else {
				a.toast("Saved the auth token to the Keychain")
			}
		})
	}()
}

func (a *App) chooseFolder() {
	start := a.downloadDir()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win, Title: "Download Folder", ButtonLabel: "Choose",
			DefaultPath: start, Directory: true, CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.win.Update(func() {
			a.cfg.DownloadPath = paths[0]
			a.saveSettings()
		})
	}()
}

var settingsTabs = []string{"General", "Downloads", "Dependencies", "Integrations"}

func (a *App) settingsPage(c *ui.Context) {
	pageHeader(c, "Settings", "Shared with the CLI and local server · "+settings.Path(), nil)
	a.historyDialog(c)
	// Keep the segmented tab bar compact rather than stretching across the page.
	ui.Row(c).Shrink(0).Children(func() {
		if ui.Segmented(c, &a.settingsTab, settingsTabs...).Label("Settings section").Changed() && a.settingsTab == 2 && a.toolsChecked.IsZero() {
			a.checkTools()
		}
	})
	ui.Scroll(c).Grow(1).Basis(0).Gap(14).Padding(0, 4, 10, 0).Children(func() {
		switch a.settingsTab {
		case 0:
			a.generalSettings(c)
		case 1:
			a.downloadSettings(c)
		case 2:
			a.depsSection(c)
		case 3:
			a.integrations(c)
		}
	})
}

func (a *App) generalSettings(c *ui.Context) {
	t := c.Theme()
	a.updateSettingsCard(c)

	cardWithHeader(c, "X Account", "", func() {
		if a.tokenSaved {
			dotPill(c, "Connected", t.Success, t.Success, t.Success.Alpha(0.14))
		} else {
			dotPill(c, "Not configured", t.Warning, t.Warning, t.Warning.Alpha(0.14))
		}
	}, func() {
		ui.Form(c, func() {
			ui.Field(c, "auth_token", func() {
				ui.Row(c).Gap(8).Children(func() {
					ui.TextInput(c, &a.token).Password().Placeholder("40-character auth_token cookie").Grow(1)
					if ui.PrimaryButton(c, "Save").Clicked() {
						a.saveToken()
					}
				})
			}).Description(tokenHint(a.tokenSaved, a.token))
		})
	})

	card(c, "Fetching", func() {
		ui.Form(c, func() {
			ui.Field(c, "Video quality", func() {
				if ui.Select(c, &a.cfg.VideoQuality, settings.VideoQualities).Width(150).Changed() {
					a.saveSettings()
				}
			})
			ui.Field(c, "Image size", func() {
				if ui.Select(c, &a.cfg.ImageSize, settings.ImageSizes).Width(150).Changed() {
					a.saveSettings()
				}
			})
			ui.Field(c, "Seconds per page", func() {
				if ui.NumberInput(c, &a.timeout, 10, 600, 10).Width(116).Changed() {
					a.saveSettings()
				}
			}).Description("A page taking longer stops the fetch while preserving everything already fetched.")
			ui.Field(c, "Incremental refetch", func() {
				if ui.Switch(c, &a.cfg.Incremental).Changed() {
					a.saveSettings()
				}
			}).Description("Stops refetching a completed account where its saved library copy begins.")
			ui.Field(c, "Proxy", func() {
				if ui.TextInput(c, &a.cfg.Proxy).Placeholder("http://127.0.0.1:7890 — leave empty for system proxy").Changed() {
					a.saveSettings()
				}
			})
		})
	})

	card(c, "Notifications", func() {
		ui.Form(c, func() {
			ui.Field(c, "Notify when a job finishes", func() {
				if ui.Switch(c, &a.cfg.Notify).Changed() {
					a.saveSettings()
				}
			}).Description("Alerts on completed browser, CLI, agent, and subscription jobs, or app jobs while XDL is in the background.")
		})
	})

	ui.Row(c).Padding(4, 0, 0, 0).Children(func() {
		ui.Spacer(c)
		if ui.Button(c, "Restore Defaults").Clicked() {
			a.cfg = settings.Defaults()
			a.loadNumbers()
			a.saveSettings()
			a.toast("Restored default settings")
		}
	})
}

func (a *App) downloadSettings(c *ui.Context) {
	t := c.Theme()
	card(c, "Downloads", func() {
		ui.Form(c, func() {
			ui.Field(c, "Folder", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.downloadDir()).FontSize(12).Font("monospace").SingleLine().Grow(1).Selectable().
						Padding(6, 10).Radius(7).Background(insetBg(t)).Border(1, subtleBorder(t))
					if ui.Button(c, "Choose…").Clicked() {
						a.chooseFolder()
					}
					if iconButton(c, ui.Button(c, ""), iconFolder, "Open").Clicked() {
						a.openPath(a.downloadDir())
					}
				})
			})
			ui.Field(c, "Parallel downloads", func() {
				if ui.NumberInput(c, &a.concurrent, 1, 50, 1).Width(116).Changed() {
					a.saveSettings()
				}
			})
			ui.Field(c, "Retries per file", func() {
				if ui.NumberInput(c, &a.retries, 1, 5, 1).Width(116).Changed() {
					a.saveSettings()
				}
			})
			ui.Field(c, "Skip files already on disk", func() {
				if ui.Switch(c, &a.cfg.SkipExisting).Changed() {
					a.saveSettings()
				}
			})
			ui.Field(c, "Delete incomplete files", func() {
				if ui.Switch(c, &a.cfg.DeleteIncompleteFiles).Changed() {
					a.saveSettings()
				}
			})
		})
	})

	cardWithHeader(c, "Download History", "", func() {
		pill(c, formatInt(a.historyCount)+" recorded", t.TextMuted, insetBg(t))
	}, func() {
		ui.Form(c, func() {
			ui.Field(c, "Skip previously downloaded", func() {
				if ui.Switch(c, &a.cfg.DownloadHistory).Changed() {
					a.saveSettings()
				}
			}).Description(a.historyHint())
		})
		ui.Row(c).Children(func() {
			ui.Spacer(c)
			if ui.Button(c, "Clear History…").Disabled(a.historyCount == 0).Clicked() {
				a.confirmHistory = true
			}
		})
	})

	card(c, "File Names", func() {
		ui.Form(c, func() {
			ui.Field(c, "File name", func() {
				if ui.TextInput(c, &a.cfg.FilenameTemplate).Font("monospace").Changed() {
					a.saveSettings()
				}
			}).Description("{handle} {name} {date} {tweet_id} {index} {media_id} {type}")
			ui.Field(c, "Folder", func() {
				if ui.TextInput(c, &a.cfg.FolderTemplate).Font("monospace").Changed() {
					a.saveSettings()
				}
			}).Description("{handle} {name} {date}")
		})
	})

	card(c, "GIFs", func() {
		ui.Form(c, func() {
			ui.Field(c, "Convert to .gif after download", func() {
				if ui.Switch(c, &a.cfg.AutoConvertGIFs).Disabled(!backend.IsFFmpegInstalled()).Changed() {
					a.saveSettings()
				}
			}).Description("X serves GIFs as MP4 videos; converting requires FFmpeg.")
			ui.Field(c, "Quality", func() {
				if ui.Select(c, &a.cfg.GIFQuality, settings.GIFQualities).Width(150).Changed() {
					a.saveSettings()
				}
			})
			ui.Field(c, "Resolution", func() {
				if ui.Select(c, &a.cfg.GIFResolution, settings.GIFResolutions).Width(150).Changed() {
					a.saveSettings()
				}
			})
		})
	})
}

func (a *App) integrations(c *ui.Context) {
	t := c.Theme()
	exe, _ := os.Executable()

	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if a.apiErr != "" {
			dotPill(c, "Local bridge unavailable", t.Danger, t.Danger, t.Danger.Alpha(0.14))
			ui.Text(c, a.apiErr).FontSize(12).TextColor(t.Danger).Selectable()
		} else {
			dotPill(c, "Bridge listening", t.Success, t.Success, t.Success.Alpha(0.14))
			ui.Text(c, "http://"+a.srv.Addr()).Font("monospace").FontSize(12).TextColor(t.TextMuted).Selectable()
		}
	})

	integration := func(ic *ui.SVG, title, body string, actions func()) {
		card(c, "", func() {
			ui.Row(c).Gap(14).AlignItems(ui.Start).Children(func() {
				ui.Row(c).Size(38, 38).Radius(10).Center().Background(t.Accent.Alpha(0.12)).
					Border(1, t.Accent.Alpha(0.24)).Shrink(0).Children(func() {
					ui.Icon(c, ic).FontSize(18).TextColor(t.Accent)
				})
				ui.Column(c).Grow(1).Basis(0).Gap(6).Children(func() {
					ui.Text(c, title).FontSize(14).FontWeight(600)
					ui.Text(c, body).FontSize(12).LineHeight(1.45).TextColor(t.TextMuted)
					ui.Row(c).Gap(8).Margin(2, 0, 0, 0).Wrap().Children(actions)
				})
			})
		})
	}

	integration(iconExtension, "Chrome extension",
		"Adds an XDL button to X profiles in Chrome so one click sends the account straight into this queue.",
		func() {
			ext := extensionDir()
			if iconButton(c, ui.Button(c, ""), iconFolder, "Show Extension Folder").Disabled(ext == "").
				Tooltip("In chrome://extensions turn on Developer mode, then Load unpacked this folder").Clicked() {
				a.openPath(ext)
			}
			if iconButton(c, ui.Button(c, ""), iconCopy, "Copy chrome://extensions").Clicked() {
				c.WriteClipboard("chrome://extensions")
				a.toast("Copied chrome://extensions — paste it in Chrome's address bar")
			}
		})

	integration(iconTerminal, "Command line",
		"The app binary also acts as the xdl CLI (xdl download, xdl sub add, xdl jobs). Jobs started from the terminal join this queue.",
		func() {
			cmd := `sudo ln -sf "` + exe + `" /usr/local/bin/xdl`
			if runtime.GOOS == "windows" {
				cmd = `xdl.exe help`
			}
			if iconButton(c, ui.Button(c, ""), iconCopy, "Copy Install Command").Tooltip(cmd).Clicked() {
				c.WriteClipboard(cmd)
				a.toast("Copied — paste it in a terminal")
			}
		})

	mcpConfig := `{
  "mcpServers": {
    "xdl": { "command": "` + strings.ReplaceAll(exe, `\`, `\\`) + `", "args": ["mcp"] }
  }
}`
	integration(iconAgent, "AI agents (MCP)",
		"Lets agents such as Claude download accounts, inspect the queue, search the library, and manage subscriptions while XDL is running.",
		func() {
			if iconButton(c, ui.Button(c, ""), iconCopy, "Copy MCP Config").Tooltip(mcpConfig).Clicked() {
				c.WriteClipboard(mcpConfig)
				a.toast("Copied the MCP server config")
			}
			if iconButton(c, ui.Button(c, ""), iconCopy, "Copy Claude Code Command").Clicked() {
				c.WriteClipboard(`claude mcp add xdl -- "` + exe + `" mcp`)
				a.toast("Copied — run it in a terminal")
			}
			if iconButton(c, ui.Button(c, ""), iconCopy, "Copy HTTP Endpoint").Tooltip("Streamable HTTP; send the bearer token from api.json").Clicked() {
				c.WriteClipboard("http://" + a.srv.Addr() + "/mcp")
				a.toast("Copied the MCP endpoint")
			}
		})
}

func (a *App) historyHint() string {
	return fmt.Sprintf("Remembers each photo and video by its X media ID (%s so far), skipping it without a network request even after renaming or moving files.", formatInt(a.historyCount))
}

func (a *App) loadHistoryCount() {
	n, err := backend.DownloadHistoryCount()
	if err != nil {
		return
	}
	a.win.Update(func() { a.historyCount = n })
}

func (a *App) historyDialog(c *ui.Context) {
	if ui.AlertDialog(c, &a.confirmHistory, "Clear the download history?",
		"Jobs will check the disk alone again, so media you moved or deleted gets downloaded again.", "Cancel", "Clear") == 1 {
		go func() {
			_, err := backend.ClearDownloadHistory()
			a.win.Update(func() {
				if err != nil {
					a.toast(err.Error())
				}
			})
			a.loadHistoryCount()
		}()
	}
}

func tokenHint(saved bool, token string) string {
	switch {
	case !saved:
		return "Copy the auth_token cookie from x.com in your browser; it is stored securely in your system Keychain."
	case len(strings.TrimSpace(token)) != 40:
		return "Saved. (auth_token cookies are usually 40 characters.)"
	}
	return "Stored securely in your system Keychain. Save an empty field to remove it."
}

// extensionDir finds the Chrome extension: in the app's Resources, or
// next to the sources when running from a checkout.
func extensionDir() string {
	if dir, err := mygo.App.Path(mygo.PathResources); err == nil {
		if _, err := os.Stat(filepath.Join(dir, "chrome", "manifest.json")); err == nil {
			return filepath.Join(dir, "chrome")
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	exe, _ = filepath.EvalSymlinks(exe)
	candidates := []string{
		filepath.Join(filepath.Dir(exe), "extension", "chrome"),
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "extension", "chrome"))
	}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
			return filepath.Clean(dir)
		}
	}
	return ""
}
