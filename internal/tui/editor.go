package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/elastic"
)

// editBuffer stores a rune offset so multibyte text can be moved and deleted.
type editBuffer struct {
	text     []rune
	pos      int
	top      int
	scrolled bool
}

func (b *editBuffer) set(s string) {
	b.text = []rune(s)
	b.pos = len(b.text)
	b.top = 0
	b.scrolled = false
}
func (b *editBuffer) insert(s string) {
	b.scrolled = false
	tail := b.text[b.pos:]
	chars := []rune(s)
	b.text = append(b.text[:b.pos], append(chars, tail...)...)
	b.pos += len(chars)
}
func (b *editBuffer) start() int {
	p := b.pos
	for p > 0 && b.text[p-1] != '\n' {
		p--
	}
	return p
}
func (b *editBuffer) end() int {
	p := b.pos
	for p < len(b.text) && b.text[p] != '\n' {
		p++
	}
	return p
}

func (b *editBuffer) key(key, text string) {
	b.scrolled = false
	switch key {
	case "left":
		b.pos = max(0, b.pos-1)
	case "right":
		b.pos = min(len(b.text), b.pos+1)
	case "home", "ctrl+a":
		b.pos = b.start()
	case "end", "ctrl+e":
		b.pos = b.end()
	case "up":
		start := b.start()
		if start > 0 {
			col := b.pos - start
			b.pos = start - 1
			b.pos = min(b.pos, b.start()+col)
		}
	case "down":
		end := b.end()
		if end < len(b.text) {
			col := b.pos - b.start()
			b.pos = end + 1
			b.pos = min(b.end(), b.pos+col)
		}
	case "backspace":
		if b.pos > 0 {
			b.text = append(b.text[:b.pos-1], b.text[b.pos:]...)
			b.pos--
		}
	case "delete":
		if b.pos < len(b.text) {
			b.text = append(b.text[:b.pos], b.text[b.pos+1:]...)
		}
	case "ctrl+w":
		p := b.pos
		for p > 0 && unicode.IsSpace(b.text[p-1]) {
			p--
		}
		for p > 0 && !unicode.IsSpace(b.text[p-1]) {
			p--
		}
		b.text = append(b.text[:p], b.text[b.pos:]...)
		b.pos = p
	case "ctrl+u":
		b.set("")
	default:
		if text != "" {
			b.insert(clean(text))
		}
	}
}

func (b editBuffer) cursor() string {
	before := string(b.text[:b.pos])
	after := b.text[b.pos:]
	current := " "
	if len(after) > 0 && after[0] != '\n' {
		current = string(after[:1])
		after = after[1:]
	}
	return before + caret + current + reset + string(after)
}

// selection is a half-open range of logical lines. A blank line inside
// a JSON or NDJSON body does not start a new request.
type selection struct {
	lines        []string
	first, limit int
}

func (b editBuffer) selection() selection {
	lines := strings.Split(string(b.text), "\n")
	current := strings.Count(string(b.text[:b.pos]), "\n")
	block := selection{lines: lines, limit: len(lines)}
	for i, line := range lines {
		if !elastic.StartsRequest(line) {
			continue
		}
		if i > current {
			block.limit = i
			break
		}
		block.first = i
	}
	return block
}

func (b editBuffer) request() string {
	s := b.selection()
	return strings.TrimSpace(strings.Join(s.lines[s.first:s.limit], "\n"))
}

const gutter = 4

// Keep the start of each soft-wrapped row in buffer coordinates. Both
// rendering and mouse hit testing use the same visible rows.
type editorRow struct {
	start  int
	text   string
	prefix string
	header bool
}

type editorView struct {
	rows         []editorRow
	first, limit int
	activeLine   int
}

func (b editBuffer) layout(width, height int, terminal bool) editorView {
	s := b.selection()
	var v editorView
	focus, start := 0, 0
	for i, line := range s.lines {
		header := elastic.StartsRequest(line)
		prefix := paint(dim, number(i+1))
		if terminal {
			prefix = paint(dim, " …  ")
			if i == 0 {
				prefix = paint(mint, " ❯  ")
			}
		} else if header && i == s.first {
			prefix = paint(mint, " ▶  ")
			v.activeLine = i + 1
		}
		// Provide one extra cell for a caret just past the last character.
		end := start + utf8.RuneCountInString(line)
		if end == b.pos {
			line += " "
		}
		for _, part := range strings.Split(ansi.Hardwrap(line, max(1, width-gutter), true), "\n") {
			if start <= b.pos {
				focus = len(v.rows)
			}
			v.rows = append(v.rows, editorRow{start, part, prefix, header})
			start += utf8.RuneCountInString(part)
			prefix = paint(border, "  · ")
		}
		start = end + 1
	}
	v.first = min(b.top, max(0, len(v.rows)-height))
	if !b.scrolled || terminal {
		v.first = max(focus-height+1, min(v.first, focus))
	}
	v.limit = min(v.first+height, len(v.rows))
	return v
}

func (v editorView) lines(b editBuffer) []string {
	lines := make([]string, 0, v.limit-v.first)
	for _, r := range v.rows[v.first:v.limit] {
		color := highlight
		if r.header {
			color = func(s string) string { return paint(mint, s) }
		}
		text := []rune(r.text)
		pos := b.pos - r.start
		var line string
		if pos >= 0 && pos < len(text) {
			line = color(string(text[:pos])) + caret + string(text[pos]) + reset + color(string(text[pos+1:]))
		} else {
			line = color(r.text)
		}
		if len(b.text) == 0 {
			line += paint(dim, " e.g. GET /_cluster/health?pretty")
		}
		lines = append(lines, r.prefix+line+reset)
	}
	return lines
}

func (r editorRow) position(column int) int {
	pos := r.start
	for rest := r.text; rest != ""; {
		cluster, width := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
		if column < width {
			break
		}
		column -= width
		pos += utf8.RuneCountInString(cluster)
		rest = rest[len(cluster):]
	}
	return pos
}
