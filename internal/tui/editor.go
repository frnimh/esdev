package tui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// editBuffer stores a rune offset so multibyte text can be moved and deleted.
type editBuffer struct {
	text []rune
	pos  int
}

func (b *editBuffer) set(s string) { b.text = []rune(s); b.pos = len(b.text) }
func (b *editBuffer) insert(s string) {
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

func (b editBuffer) lines(width, height int, terminal bool) []string {
	raw := strings.Split(b.cursor(), "\n")
	lines := []string{}
	focus := 0
	for i, s := range raw {
		if len(b.text) == 0 {
			s += paint(dim, " e.g. GET /_cluster/health?pretty")
		}
		if i == 0 {
			method, path, ok := strings.Cut(s, " ")
			if ok && !strings.Contains(method, caret) {
				s = paint(mint, method) + " " + path
			}
		} else if before, rest, found := strings.Cut(s, caret); found {
			current, after, _ := strings.Cut(rest, reset)
			s = highlight(before) + caret + current + reset + highlight(after)
		} else {
			s = highlight(s)
		}
		// The wrapping library leaves an escape sequence at the end of the
		// previous line when its first visible character wraps.
		wrapped := strings.ReplaceAll(ansi.Hardwrap(s, width-4, true), caret+"\n", "\n"+caret)
		for j, row := range strings.Split(wrapped, "\n") {
			if strings.Contains(row, caret) {
				focus = len(lines)
			}
			prefix := paint(border, "  · ")
			if j == 0 {
				if terminal {
					if i == 0 {
						prefix = paint(mint, " ❯  ")
					} else {
						prefix = paint(dim, " …  ")
					}
				} else {
					prefix = paint(dim, number(i+1))
				}
			}
			lines = append(lines, prefix+row+reset)
		}
	}
	offset := max(0, focus-height+1)
	return lines[offset:min(offset+height, len(lines))]
}
