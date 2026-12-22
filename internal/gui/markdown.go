package gui

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// A lightweight Markdown parser & renderer tailored for GitHub release notes
// (headings, paragraphs, bullet/numbered lists, blockquotes, fenced code
// blocks, horizontal rules, bold, italic, inline code, and links).

type mdBlockKind int

const (
	mdParagraph mdBlockKind = iota
	mdHeading
	mdList
	mdQuote
	mdCode
	mdRule
)

type mdInlineKind int

const (
	mdText mdInlineKind = iota
	mdStrong
	mdEmphasis
	mdCodeSpan
	mdLink
)

type mdInline struct {
	kind     mdInlineKind
	text     string
	url      string
	children []mdInline
}

type mdBlock struct {
	kind    mdBlockKind
	level   int
	ordered bool
	inlines []mdInline
	items   [][]mdInline
	text    string
}

func parseMarkdown(src string) []mdBlock {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	var blocks []mdBlock

	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}

		// Fenced code block.
		if strings.HasPrefix(trimmed, "```") {
			i++
			var buf []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				buf = append(buf, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			blocks = append(blocks, mdBlock{kind: mdCode, text: strings.Join(buf, "\n")})
			continue
		}

		// Horizontal rule.
		if isRuleLine(trimmed) {
			blocks = append(blocks, mdBlock{kind: mdRule})
			i++
			continue
		}

		// Heading (# .. ###).
		if lvl, rest, ok := parseHeadingLine(trimmed); ok {
			blocks = append(blocks, mdBlock{kind: mdHeading, level: lvl, inlines: parseInlines(rest)})
			i++
			continue
		}

		// Blockquote.
		if strings.HasPrefix(trimmed, ">") {
			var q []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				s := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				q = append(q, strings.TrimSpace(s))
				i++
			}
			blocks = append(blocks, mdBlock{kind: mdQuote, inlines: parseInlines(strings.Join(q, " "))})
			continue
		}

		// Unordered or ordered list.
		if ordered, _, ok := parseListLine(trimmed); ok {
			var items [][]mdInline
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if t == "" {
					break
				}
				ord, itemText, isItem := parseListLine(t)
				if isItem && ord == ordered {
					// Gather indented continuation lines (as CHANGELOG.md wraps bullets).
					parts := []string{itemText}
					for i+1 < len(lines) {
						next := lines[i+1]
						nt := strings.TrimSpace(next)
						if nt == "" || isRuleLine(nt) || strings.HasPrefix(nt, "#") || strings.HasPrefix(nt, "```") || strings.HasPrefix(nt, ">") {
							break
						}
						if _, _, another := parseListLine(nt); another {
							break
						}
						parts = append(parts, nt)
						i++
					}
					items = append(items, parseInlines(strings.Join(parts, " ")))
					i++
					continue
				}
				break
			}
			blocks = append(blocks, mdBlock{kind: mdList, ordered: ordered, items: items})
			continue
		}

		// Paragraph.
		var para []string
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			if t == "" || isRuleLine(t) || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "```") || strings.HasPrefix(t, ">") {
				break
			}
			if _, _, isItem := parseListLine(t); isItem {
				break
			}
			para = append(para, t)
			i++
		}
		blocks = append(blocks, mdBlock{kind: mdParagraph, inlines: parseInlines(strings.Join(para, " "))})
	}
	return blocks
}

func isRuleLine(s string) bool {
	if len(s) < 3 {
		return false
	}
	ch := s[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ch {
			count++
		} else if s[i] != ' ' {
			return false
		}
	}
	return count >= 3
}

func parseHeadingLine(s string) (int, string, bool) {
	lvl := 0
	for lvl < len(s) && s[lvl] == '#' && lvl < 6 {
		lvl++
	}
	if lvl == 0 || lvl >= len(s) || s[lvl] != ' ' {
		return 0, "", false
	}
	return lvl, strings.TrimSpace(s[lvl+1:]), true
}

func parseListLine(s string) (ordered bool, text string, ok bool) {
	if len(s) >= 2 && (s[0] == '-' || s[0] == '*' || s[0] == '+') && s[1] == ' ' {
		return false, strings.TrimSpace(s[2:]), true
	}
	j := 0
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j > 0 && j+1 < len(s) && (s[j] == '.' || s[j] == ')') && s[j+1] == ' ' {
		return true, strings.TrimSpace(s[j+2:]), true
	}
	return false, "", false
}

func parseInlines(s string) []mdInline {
	var out []mdInline
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, mdInline{kind: mdText, text: buf.String()})
			buf.Reset()
		}
	}

	for i := 0; i < len(s); {
		switch {
		case s[i] == '`':
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				flush()
				out = append(out, mdInline{kind: mdCodeSpan, text: s[i+1 : i+1+end]})
				i += end + 2
				continue
			}
		case strings.HasPrefix(s[i:], "**"):
			if end := strings.Index(s[i+2:], "**"); end > 0 {
				flush()
				out = append(out, mdInline{kind: mdStrong, children: parseInlines(s[i+2 : i+2+end])})
				i += end + 4
				continue
			}
		case s[i] == '*' && !strings.HasPrefix(s[i:], "**"):
			if end := strings.IndexByte(s[i+1:], '*'); end > 0 {
				flush()
				out = append(out, mdInline{kind: mdEmphasis, children: parseInlines(s[i+1 : i+1+end])})
				i += end + 2
				continue
			}
		case s[i] == '[':
			if closeBr := strings.IndexByte(s[i+1:], ']'); closeBr >= 0 {
				rest := s[i+1+closeBr+1:]
				if strings.HasPrefix(rest, "(") {
					if closePar := strings.IndexByte(rest[1:], ')'); closePar >= 0 {
						label := s[i+1 : i+1+closeBr]
						u := strings.TrimSpace(rest[1 : 1+closePar])
						if u != "" {
							flush()
							out = append(out, mdInline{kind: mdLink, url: u, children: parseInlines(label)})
							i += 1 + closeBr + 1 + 1 + closePar + 1
							continue
						}
					}
				}
			}
		}
		buf.WriteByte(s[i])
		i++
	}
	flush()
	return out
}

func renderMarkdown(c *ui.Context, src string) {
	t := c.Theme()
	blocks := parseMarkdown(src)
	codeBg := t.Border.Alpha(0.75)
	if t.Dark {
		codeBg = ui.RGBA(255, 255, 255, 0.08)
	} else {
		codeBg = ui.RGBA(15, 23, 42, 0.07)
	}

	ui.Column(c).Gap(8).Children(func() {
		for idx, b := range blocks {
			switch b.kind {
			case mdHeading:
				size := float32(13)
				switch b.level {
				case 1:
					size = 15
				case 2:
					size = 13.5
				}
				top := float32(0)
				if idx > 0 {
					top = 4
				}
				ui.RichText(c).FontSize(size).FontWeight(600).Margin(top, 0, 0, 0).Selectable().Children(func() {
					renderInlines(c, b.inlines, codeBg)
				})
			case mdParagraph:
				ui.RichText(c).FontSize(12.5).LineHeight(1.48).TextColor(t.Text.Alpha(0.92)).Selectable().Children(func() {
					renderInlines(c, b.inlines, codeBg)
				})
			case mdList:
				ui.Column(c).Gap(6).Children(func() {
					for i, item := range b.items {
						ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
							if b.ordered {
								ui.Text(c, strconv.Itoa(i+1)+".").FontSize(12).FontWeight(600).
									TextColor(t.TextMuted).Width(18).TextAlign(ui.End).Shrink(0)
							} else {
								ui.Box(c).Size(5, 5).Radius(2.5).Background(t.Accent.Alpha(0.75)).
									Margin(6.5, 2, 0, 4).Shrink(0)
							}
							ui.RichText(c).Grow(1).Basis(0).FontSize(12.5).LineHeight(1.48).
								TextColor(t.Text.Alpha(0.92)).Selectable().Children(func() {
								renderInlines(c, item, codeBg)
							})
						})
					}
				})
			case mdQuote:
				ui.Column(c).BorderWidth(0, 0, 0, 3).BorderColor(t.Accent.Alpha(0.45)).
					Padding(2, 0, 2, 10).Children(func() {
					ui.RichText(c).FontSize(12.5).LineHeight(1.45).TextColor(t.TextMuted).Selectable().Children(func() {
						renderInlines(c, b.inlines, codeBg)
					})
				})
			case mdCode:
				ui.ScrollHorizontal(c).Background(codeBg).Radius(6).Children(func() {
					ui.Text(c, b.text).Font("monospace").FontSize(11.5).NoWrap().Padding(8, 10).Selectable()
				})
			case mdRule:
				ui.Divider(c).Margin(2, 0)
			}
		}
	})
}

func renderInlines(c *ui.Context, inlines []mdInline, codeBg ui.Color) {
	for _, in := range inlines {
		switch in.kind {
		case mdText:
			ui.Text(c, in.text)
		case mdStrong:
			ui.RichText(c).FontWeight(600).Children(func() { renderInlines(c, in.children, codeBg) })
		case mdEmphasis:
			ui.RichText(c).Italic().Children(func() { renderInlines(c, in.children, codeBg) })
		case mdCodeSpan:
			ui.Text(c, " "+in.text+" ").Font("monospace").FontSize(11.5).TextBackground(codeBg)
		case mdLink:
			ui.Link(c, "", in.url).Children(func() { renderInlines(c, in.children, codeBg) })
		}
	}
}
