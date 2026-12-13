package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/config"
)

func (m *model) View() tea.View {
	var rows []string
	switch {
	case m.w < 40 || m.h < 10:
		rows = []string{"Resize to 40 × 10 or larger"}
	case m.active != none:
		rows = m.dialog()
	case m.client == nil:
		rows = m.picker()
	default:
		rows = m.console()
	}
	for i, s := range rows {
		rows[i] = ansi.Truncate(s, m.w, "…")
	}
	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	if m.client != nil && m.active == none {
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.KeyboardEnhancements.ReportAlternateKeys = true
	return v
}

func (m *model) centered(lines []string) []string {
	top := max(0, (m.h-len(lines))/2)
	rows := make([]string, top)
	for _, line := range lines {
		rows = append(rows, center(line, m.w))
	}
	return rows
}

func (m *model) picker() []string {
	w := min(76, m.w-4)
	n := len(m.cfg.Connections)
	lines := []string{}
	if m.h >= 18 {
		lines = append(lines,
			paint(rose, "██████  █████  █████   ██████  ██  ██"),
			paint(gold, "██     ██      ██  ██  ██      ██  ██"),
			paint(mint, "█████   █████  ██  ██  █████   ██  ██"),
			paint(blue, "██          ██ ██  ██  ██       ████ "),
			paint(green, "██████  █████  █████   ██████    ██  "),
			"", paint(bold, "Elasticsearch dev console"), "")
	} else {
		lines = append(lines, paint(mint, "esdev")+"   Elasticsearch dev console", "")
	}
	size := 3
	if m.h < 17 || n > 3 && m.h < 25 {
		size = 1
	}
	visible := max(1, (m.h-len(lines)-5)/size)
	first := max(0, m.selected-visible+1)
	lines = append(lines, spread(paint(bold, " Clusters"), paint(dim, fmt.Sprintf("%d of %d ", min(n, m.selected+1), n)), w))
	if n == 0 {
		lines = append(lines, "", hint("a", "Add your first cluster"))
	}
	for i := first; i < min(n, first+visible); i++ {
		c := m.cfg.Connections[i]
		active := i == m.selected
		name := "  " + c.Name
		if active {
			name = paint(mint, "› ") + paint(bold, c.Name)
		}
		info := paint(dim, c.URL())
		if c.ReadOnly {
			info += "  " + paint(gold, "RO")
		}
		if c.UseTLS && c.TLS != nil && c.TLS.SkipVerify {
			info += "  " + paint(rose, "TLS unchecked")
		}
		if size == 1 {
			lines = append(lines, spread(name, info, w))
		} else {
			lines = append(lines, frame("", "", []string{spread(name, info+" ", w-2)}, w, 3, active)...)
		}
	}
	lines = append(lines, "", hint("↑↓", "Select")+"   "+hint("Enter", "Open")+"   "+hint("a", "Add")+"   "+hint("e", "Edit")+"   "+hint("d", "Remove"))
	if m.message != "" {
		lines = append(lines, paint(gold, single(m.message)))
	} else {
		lines = append(lines, hint("F1", "Help")+"   "+hint("F3", "Settings")+"   "+hint("F4", "Details")+"   "+hint("F10", "Quit"))
	}
	return m.centered(lines)
}

func (m *model) enterKeys() (string, string) {
	plain, modified := "Enter", "Ctrl+Enter"
	if m.cfg.Settings.EnterSends {
		return plain, modified
	}
	return modified, plain
}

func (m *model) console() []string {
	w, h := m.w, m.h-3
	c := m.cfg.Connections[m.selected]
	title := paint(selected, " esdev ") + "  " + paint(bold, c.Name)
	if c.ReadOnly {
		title += "  " + paint(gold, "READ ONLY")
	}
	if c.UseTLS && c.TLS != nil && c.TLS.SkipVerify {
		title += "  " + paint(rose, "TLS unchecked")
	}
	title += "  " + paint(dim, c.URL())
	rows := []string{spread(title, hint("F2", "Clusters")+" ", w)}
	send, newline := m.enterKeys()
	info := ""
	if len(m.records) > 0 {
		info = m.records[len(m.records)-1].meta
	}
	if m.requestCancel != nil {
		info = paint(gold, "Sending…")
	}
	lw, lh := m.editorSize()
	view := m.editor.layout(lw-2, lh-2, m.terminal())
	edit := view.lines(m.editor)
	if m.terminal() {
		count := h - 2
		end := len(m.output) + len(edit) - m.offset
		start := max(0, end-count)
		lines := append([]string{}, m.output[min(start, len(m.output)):min(end, len(m.output))]...)
		if end > len(m.output) {
			lines = append(lines, edit[:end-len(m.output)]...)
		}
		rows = append(rows, frame("Terminal", "", lines, w, h, !m.responseFocus)...)
	} else {
		rw, rh := w-lw, h
		if m.cfg.Settings.Layout == config.Stack {
			rw, rh = w, h-lh
		}
		active := ""
		if view.activeLine > 0 {
			active = paint(mint, fmt.Sprintf("line %d", view.activeLine))
		}
		left := frame("Request", active, edit, lw, lh, !m.responseFocus)
		out := m.output[min(len(m.output), m.offset):]
		if len(m.records) == 0 && m.requestCancel == nil {
			out = []string{"", paint(dim, "  Ready for a request"), "", "  " + hint(send, "Send") + "    " + hint("F1", "Help")}
		}
		right := frame("Response", info, out, rw, rh, m.responseFocus)
		if m.cfg.Settings.Layout == config.Stack {
			rows = append(rows, left...)
			rows = append(rows, right...)
		} else {
			for i := range left {
				rows = append(rows, left[i]+right[i])
			}
		}
	}
	status := hint(send, "Send") + "   " + hint(newline, "New line") + "   " + hint("Tab", "Output") + "   " + hint("PgUp/Dn", "Scroll")
	if m.responseFocus {
		status = hint("Tab", "Back to editor") + "   " + hint("↑↓", "Scroll") + "   " + hint("Home / End", "Jump")
	}
	if m.requestCancel != nil {
		status = paint(gold, "Sending…") + "   " + hint("Ctrl+C", "Cancel")
	}
	if m.message != "" {
		status = paint(gold, single(m.message))
	}

	tools := hint("Ctrl+S", "Settings") + "   " + hint("Ctrl+D", "Details") + "   " + hint("Ctrl+H", "Help") + "   " + hint("Ctrl+Q", "Quit")
	if !m.terminal() && len(m.output) > m.page() {
		status = spread(" "+status, fmt.Sprintf(" %d–%d / %d ", m.offset+1, min(m.offset+m.page(), len(m.output)), len(m.output)), w)
	} else {
		status = " " + status
	}
	return append(rows, status, " "+tools)
}

func (m *model) dialog() []string {
	titles := map[panel]string{help: "Help", settings: "Settings", details: "Cluster details", quit: "Quit", profile: "New cluster", remove: "Remove cluster"}
	title := titles[m.active]
	footer := hint("↑↓", "Scroll") + "    " + hint("Esc", "Close")
	w := min(m.w-4, 86)
	switch m.active {
	case details:
		title += " · " + m.cfg.Connections[m.selected].Name
		footer += "    " + hint("r", "Refresh")
	case settings:
		footer = hint("↑↓", "Select") + "   " + hint("←→", "Change") + "   " + hint("Esc", "Save & close")
	case profile:
		if m.form.editing {
			title = "Edit cluster"
		}
		footer = hint("Esc", "Save") + "   " + hint("Ctrl+C", "Cancel") + "   " + hint("Tab", "Next") + "   " + hint("Space", "Toggle")
	case quit, remove:
		footer = ""
	}
	if m.message != "" {
		footer = paint(gold, single(m.message))
	}
	lines := m.panelLines()
	height := min(m.h-4, len(lines))
	first := max(0, min(m.scroll, len(lines)-height))
	if m.active == profile {
		first = max(0, m.form.index-height+1)
	}

	info := ""
	if len(lines) > height {
		info = paint(dim, fmt.Sprintf("%d–%d / %d", first+1, first+height, len(lines)))
	}
	rows := frame(title, info, lines[first:first+height], w, height+2, true)
	return m.centered(append(rows, footer))
}
