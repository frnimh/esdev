package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

const (
	reset    = "\x1b[0m"
	caret    = "\x1b[7m"
	dim      = "38;5;246"
	border   = "38;5;240"
	mint     = "38;5;43"
	blue     = "38;5;75"
	gold     = "38;5;221"
	rose     = "38;5;204"
	green    = "38;5;114"
	bold     = "1"
	selected = "1;38;5;234;48;5;43"
)

func paint(style, s string) string { return "\x1b[" + style + "m" + s + reset }
func clean(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "  ")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, s)
}
func single(s string) string { return strings.ReplaceAll(clean(s), "\n", " ") }
func number(n int) string    { return fmt.Sprintf("%3d ", n%1000) }
func pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
func center(s string, w int) string {
	return strings.Repeat(" ", max(0, (w-ansi.StringWidth(s))/2)) + s
}
func spread(l, r string, w int) string {
	if ansi.StringWidth(l)+ansi.StringWidth(r)+1 > w {
		return pad(l, w)
	}
	return pad(l, w-ansi.StringWidth(r)) + r
}
func hint(key, label string) string { return paint(mint, key) + " " + label }
func frame(title, info string, lines []string, width, height int, active bool) []string {
	color := border
	if active {
		color = mint
	}
	edge := func(s string) string { return paint(color, s) }
	top := ""
	if title != "" {
		textColor := dim
		if active {
			textColor = mint
		}
		top = " " + paint("1;"+textColor, title) + " "
	}
	if info != "" {
		available := width - ansi.StringWidth(top) - 5
		if available >= 4 {
			top += ansi.Truncate(info, available, "…") + " "
		}
	}
	top = ansi.Truncate(top, width-3, "…")
	result := []string{edge("╭─") + top + edge(strings.Repeat("─", max(0, width-3-ansi.StringWidth(top)))+"╮")}
	for i := 0; i < height-2; i++ {
		row := ""
		if i < len(lines) {
			row = lines[i]
		}
		result = append(result, edge("│")+pad(row, width-2)+reset+edge("│"))
	}
	return append(result, edge("╰"+strings.Repeat("─", width-2)+"╯"))
}

var tokens = regexp.MustCompile(`"(?:[^"\\]|\\.)*"(?:\s*:)?|\b(?:true|false|null)\b|-?[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?`)

func highlight(s string) string {
	return tokens.ReplaceAllStringFunc(s, func(v string) string {
		switch v[0] {
		case '"':
			if strings.HasSuffix(v, ":") {
				return paint(blue, v[:len(v)-1]) + ":"
			}
			return paint(green, v)
		case 'f', 't':
			return paint(rose, v)
		case 'n':
			return paint(dim, v)
		default:
			return paint(gold, v)
		}
	})
}

// Keep large and deeply nested payloads from expanding without bound.
func format(data []byte) string {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return paint(dim, "(empty response)")
	}
	if !json.Valid(raw) {
		return clean(string(raw))
	}
	var buf bytes.Buffer
	if canIndent(raw) && json.Indent(&buf, raw, "", "  ") == nil {
		raw = buf.Bytes()
	}
	return highlight(clean(string(raw)))
}

// Estimate an upper bound before json.Indent allocates whitespace. A small,
// deeply nested array can otherwise produce gigabytes of padding.
func canIndent(raw []byte) bool {
	size, depth := len(raw), 0
	quoted, escaped := false, false
	for _, c := range raw {
		if quoted {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case '{', '[':
			depth++
			size += 1 + 2*depth
		case '}', ']':
			depth--
			size += 1 + 2*depth
		case ',':
			size += 1 + 2*depth
		case ':':
			size++
		}
		if size > 2<<20 {
			return false
		}
	}
	return true
}
