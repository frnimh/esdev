//go:build integration && go1.27

package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"esdev/internal/config"
)

func TestConsoleSession(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != "localhost:9200" {
			t.Errorf("request %v", r)
		}
		fmt.Fprintf(w, `{"path":%q,"ok":true}`, r.RequestURI)
	}))
	old := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = old }()
	m := testModel(t)
	m.cfg.Settings.Layout = config.Terminal
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	for _, path := range []string{"/one", "/two"} {
		m.Update(tea.PasteMsg{Content: "GET " + path})
		_, send := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if send == nil {
			t.Fatal("missing HTTP command")
		}
		m.Update(send())
		if len(m.editor.text) > 0 {
			t.Fatal("terminal did not open a new prompt")
		}
	}
	view := ansi.Strip(m.View().Content)
	for _, path := range []string{"/one", "/two"} {
		if !strings.Contains(view, `"path": "`+path+`"`) {
			t.Fatal(view)
		}
	}
	m.key(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if string(m.editor.text) != "GET /two" {
		t.Fatal("history did not recall last query")
	}
	m.key(tea.KeyPressMsg{Code: tea.KeyEscape, Mod: tea.ModAlt})
	if m.active != quit {
		t.Fatal("expected quit dialog after fast double escape")
	}
}
