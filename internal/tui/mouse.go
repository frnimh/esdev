package tui

import "github.com/frnimh/esdev/internal/config"

// Dimensions include the outer frame. The first editor cell is at (5, 2)
// after the title, border, and four-column gutter.
func (m *model) editorSize() (int, int) {
	w, h := m.w, m.h-3
	switch m.cfg.Settings.Layout {
	case config.Side:
		w /= 2
	case config.Stack:
		h /= 2
	}
	return w, h
}

func (m *model) mouse(x, y, wheel int) {
	if m.active != none || m.client == nil || m.w < 40 || m.h < 10 {
		return
	}
	if x < 0 || x >= m.w || y < 1 || y >= m.h-2 {
		return
	}
	m.escape = false
	m.message = ""
	w, h := m.editorSize()
	inEditor := x < w && y <= h
	if wheel != 0 && (!inEditor || m.terminal()) {
		m.move(wheel)
		return
	}
	if !inEditor {
		m.responseFocus = true
		return
	}
	if x == 0 || x == w-1 || y == 1 || y == h {
		return
	}
	b := &m.editor
	view := b.layout(w-2, h-2, m.terminal())
	if wheel != 0 {
		b.top = max(0, min(view.first+wheel, len(view.rows)-(h-2)))
		b.scrolled = true
		return
	}
	row := y - 2
	if m.terminal() {
		// The current prompt follows any transcript rows that fit on screen.
		start := max(0, len(m.output)+view.limit-view.first-m.offset-(h-2))
		row -= len(m.output) - start
		if row < 0 {
			m.responseFocus = true
			return
		}
	}
	m.responseFocus = false
	if row >= view.limit-view.first {
		return
	}
	b.top = view.first
	b.scrolled = false
	clicked := view.rows[view.first+row]
	b.pos = min(len(b.text), clicked.position(max(0, x-1-gutter)))
	// The trailing caret cell is padding, never the start of the next line.
	if b.pos > clicked.start && b.text[b.pos-1] == '\n' {
		b.pos--
	}
}
