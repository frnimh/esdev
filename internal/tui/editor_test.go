package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/config"
)

func TestRequest(t *testing.T) {
	t.Parallel()
	const first = `POST /_msearch
{}
{"query":{"match":{"title":"GET /fake"}}}

{}
{"size":3}`
	const second = "get /_cat/indices?v"
	const third = "DELETE /old"
	const all = first + "\n" + second + "\n\n" + third
	for _, tc := range []struct{ name, marker, want string }{
		{"first header", "POST", first}, {"first body", "GET /fake", first}, {"body after blank", "size", first},
		{"lowercase header", "get /", second}, {"last header", "/old", third},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var b editBuffer
			b.set(all)
			b.pos = strings.Index(all, tc.marker)
			if got := b.request(); got != tc.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestClickWrappedAndScrolledText(t *testing.T) {
	t.Parallel()
	for _, layout := range []string{config.Stack, config.Side} {
		t.Run(layout, func(t *testing.T) {
			t.Parallel()
			m := testModel(t)
			m.w, m.h = 50, 16
			m.cfg.Settings.Layout = layout
			m.connect()
			m.editor.set("GET /" + strings.Repeat("a", 47) + "界x\n" + strings.Repeat("GET /other\n", 22) + "GET /last")
			if m.View().MouseMode == tea.MouseModeNone {
				t.Fatal("mouse disabled")
			}
			for range 15 {
				m.Update(tea.MouseWheelMsg{X: 5, Y: 3, Button: tea.MouseWheelUp})
			}
			rows := strings.Split(ansi.Strip(m.View().Content), "\n")
			for y, row := range rows {
				before, _, found := strings.Cut(row, "界x")
				if !found {
					continue
				}
				x := ansi.StringWidth(before)
				m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
				if got := m.editor.text[m.editor.pos]; got != '界' {
					t.Fatalf("wide character click got %q", got)
				}
				m.Update(tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft})
				if got := m.editor.text[m.editor.pos]; got != 'x' {
					t.Fatalf("click after wide character got %q", got)
				}
				if !strings.HasSuffix(m.editor.request(), "界x") {
					t.Fatal("wrong request")
				}
				return
			}
			t.Fatalf("target missing from %v", rows)
		})
	}
}

func TestKeyboardSelection(t *testing.T) {
	t.Parallel()
	m := testModel(t)
	m.connect()
	const search = "POST /logs/_search\n{}"
	m.Update(tea.PasteMsg{Content: search + "\nGET /_cluster/health"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.editor.request() != search {
		t.Fatal("up did not select the search body")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.editor.request() != "GET /_cluster/health" {
		t.Fatal("down did not select health")
	}
	m.Update(tea.PasteMsg{Content: "\nGTE /typo"})
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil {
		t.Fatal("invalid verb must not submit previous request")
	}
}
