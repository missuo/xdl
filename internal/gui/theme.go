package gui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// xdlTheme returns XDL's signature palette layered over the platform's light or
// dark theme: obsidian charcoal in dark mode, cool alabaster in light mode,
// hairline borders, and X Sky purely for primary actions and active signals.
func xdlTheme(base *ui.Theme) *ui.Theme {
	t := *base
	t.Radius = 7
	if t.Dark {
		t.Background = ui.Hex("#0E1014")
		t.Surface = ui.Hex("#161920")
		t.SurfaceHover = ui.Hex("#1F232C")
		t.SurfacePressed = ui.Hex("#272C37")
		t.Border = ui.RGBA(255, 255, 255, 0.09)
		t.Text = ui.Hex("#F2F4F8")
		t.TextMuted = ui.Hex("#8E96A6")
		t.Accent = ui.Hex("#1D9BF0")
		t.AccentHover = ui.Hex("#38A8F5")
		t.AccentPressed = ui.Hex("#1583CE")
		t.AccentText = ui.Hex("#FFFFFF")
		t.Danger = ui.Hex("#F43F5E")
		t.Warning = ui.Hex("#F59E0B")
		t.Success = ui.Hex("#22C55E")
		t.Selection = ui.RGBA(29, 155, 240, 0.30)
		t.Focus = ui.RGBA(29, 155, 240, 0.58)
		t.Scrollbar = ui.RGBA(255, 255, 255, 0.24)
	} else {
		t.Background = ui.Hex("#F7F8FA")
		t.Surface = ui.Hex("#FFFFFF")
		t.SurfaceHover = ui.Hex("#F0F2F6")
		t.SurfacePressed = ui.Hex("#E4E8F0")
		t.Border = ui.RGBA(15, 23, 42, 0.10)
		t.Text = ui.Hex("#111318")
		t.TextMuted = ui.Hex("#646C7C")
		t.Accent = ui.Hex("#0F8AE5")
		t.AccentHover = ui.Hex("#0B79CC")
		t.AccentPressed = ui.Hex("#0968B0")
		t.AccentText = ui.Hex("#FFFFFF")
		t.Danger = ui.Hex("#E11D48")
		t.Warning = ui.Hex("#D97706")
		t.Success = ui.Hex("#16A34A")
		t.Selection = ui.RGBA(15, 138, 229, 0.20)
		t.Focus = ui.RGBA(15, 138, 229, 0.50)
		t.Scrollbar = ui.RGBA(15, 23, 42, 0.24)
	}
	return &t
}

// Surface hierarchy helpers derived from the active theme.
func sidebarBg(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#12141A")
	}
	return ui.Hex("#F1F3F7")
}

func cardBg(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#161920")
	}
	return ui.Hex("#FFFFFF")
}

func insetBg(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.Hex("#101217")
	}
	return ui.Hex("#F3F5F8")
}

func subtleBorder(t *ui.Theme) ui.Color {
	if t.Dark {
		return ui.RGBA(255, 255, 255, 0.08)
	}
	return ui.RGBA(15, 23, 42, 0.09)
}

func cardShadow(e ui.Element, t *ui.Theme) ui.Element {
	if t.Dark {
		return e.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.25))
	}
	return e.Shadow(0, 1, 3, 0, ui.RGBA(15, 23, 42, 0.05))
}

// rowMutedColor keeps secondary text legible on an accent-highlighted table row.
func rowMutedColor(t *ui.Theme, selected bool) ui.Color {
	if selected {
		return t.AccentText.Alpha(0.84)
	}
	return t.TextMuted
}

// card is an elevated workspace panel with optional title and right-aligned header slot.
func card(c *ui.Context, title string, body func()) ui.Element {
	return cardWithHeader(c, title, "", nil, body)
}

func cardWithHeader(c *ui.Context, title, subtitle string, right func(), body func()) ui.Element {
	t := c.Theme()
	box := ui.Column(c).Padding(16, 18).Gap(12).Radius(12).Background(cardBg(t)).Border(1, subtleBorder(t))
	cardShadow(box, t)
	return box.Children(func() {
		if title != "" || right != nil {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					if title != "" {
						ui.Text(c, title).FontSize(13.5).FontWeight(600)
					}
					if subtitle != "" {
						ui.Text(c, subtitle).FontSize(11.5).TextColor(t.TextMuted)
					}
				})
				if right != nil {
					right()
				}
			})
		}
		body()
	})
}

// tableFrame wraps a ui.Table in a rounded, bordered surface container so data
// tables feel anchored rather than floating on the page background.
func tableFrame(c *ui.Context, body func()) ui.Element {
	t := c.Theme()
	box := ui.Column(c).Grow(1).Basis(0).MinHeight(160).Radius(12).Background(cardBg(t)).
		Border(1, subtleBorder(t)).Clip()
	cardShadow(box, t)
	return box.Children(body)
}

// emptyPanel renders a calm, framed empty state centered inside its space.
func emptyPanel(c *ui.Context, ic *ui.SVG, title, subtitle string, extra func()) {
	t := c.Theme()
	box := ui.Column(c).Grow(1).Basis(0).Center().Padding(32).Gap(10).Radius(12).
		Background(cardBg(t)).Border(1, subtleBorder(t))
	cardShadow(box, t)
	box.Children(func() {
		ui.Row(c).Size(48, 48).Radius(14).Center().Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
			ui.Icon(c, ic).FontSize(22).TextColor(t.TextMuted)
		})
		ui.Text(c, title).FontSize(14.5).FontWeight(600)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(12.5).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(420)
		}
		if extra != nil {
			ui.Row(c).Gap(8).Margin(6, 0, 0, 0).Wrap().Justify(ui.Center).Children(extra)
		}
	})
}

// pill renders a compact, readable status or metadata pill.
func pill(c *ui.Context, text string, fg, bg ui.Color) ui.Element {
	return ui.Row(c).Padding(2.5, 8).Radius(999).Background(bg).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
	})
}

// dotPill renders a pill with a leading 6px status indicator dot.
func dotPill(c *ui.Context, text string, dot, fg, bg ui.Color) ui.Element {
	return ui.Row(c).Gap(6).Padding(3, 9).Radius(999).Background(bg).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(dot).Shrink(0)
		ui.Text(c, text).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
	})
}

// filterToggleChip renders a compact selectable chip with an optional icon.
func filterToggleChip(c *ui.Context, key any, on *bool, ic *ui.SVG, label string) bool {
	t := c.Theme()
	active := *on
	chip := ui.Row(c.Key(key)).Gap(5).Padding(4.5, 10).Radius(999).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleToggleButton).Checked(active).Label(label).Focusable().Shrink(0)
	if active {
		chip.Background(t.Accent.Alpha(0.14)).Border(1, t.Accent.Alpha(0.40))
	} else {
		chip.Background(insetBg(t)).Border(1, subtleBorder(t))
	}
	chip.Children(func() {
		fg := t.TextMuted
		if active {
			fg = t.Accent
		}
		if ic != nil {
			ui.Icon(c, ic).FontSize(12.5).TextColor(fg)
		}
		txtCol := t.TextMuted
		if active {
			txtCol = t.Text
		}
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(txtCol).SingleLine()
	})
	if chip.Clicked() {
		*on = !*on
		return true
	}
	return false
}

// hintChip renders a quiet, non-interactive command or workflow hint chip.
func hintChip(c *ui.Context, text string, mono bool) {
	t := c.Theme()
	ui.Row(c).Padding(4, 10).Radius(999).Background(insetBg(t)).Border(1, subtleBorder(t)).Children(func() {
		txt := ui.Text(c, text).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
		if mono {
			txt.Font("monospace")
		}
	})
}

// formatInt formats non-negative integers with thousands separators (e.g. 1,428).
func formatInt(n int) string {
	s := fmt.Sprint(n)
	if len(s) <= 3 {
		return s
	}
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
