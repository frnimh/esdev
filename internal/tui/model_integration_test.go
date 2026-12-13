//go:build integration && go1.27

package tui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/config"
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

func TestSendOnlyRequestAtCursor(t *testing.T) {
	const path = "/metrics-elasticsearch.stack_monitoring.*/_search"
	const body = `{
  "size": 1,
  "sort": [
    {
      "@timestamp": "desc"
    }
  ],
  "_source": [
    "@timestamp",
    "agent.type",
    "agent.version",
    "host.name",
    "data_stream"
  ]
}`
	const search = "GET " + path + "\n" + body
	const health = "GET /_cluster/health?pretty"
	for _, layout := range []string{config.Side, config.Stack} {
		t.Run(layout, func(t *testing.T) {
			type request struct{ method, path, body string }
			calls := make(chan request, 4)
			srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				calls <- request{r.Method, r.RequestURI, string(b)}
				fmt.Fprint(w, `{"ok":true}`)
			}))
			old := http.DefaultTransport
			http.DefaultTransport = srv.Client().Transport
			defer func() { http.DefaultTransport = old }()
			m := testModel(t)
			m.w, m.h = 120, 48
			m.cfg.Settings.Layout = layout
			m.connect()
			send := func(mod tea.KeyMod, want request) {
				t.Helper()
				_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: mod})
				if cmd == nil {
					t.Fatalf("no request sent: %s", m.message)
				}
				m.Update(cmd())
				if len(calls) != 1 {
					t.Fatalf("got %d requests: %s", len(calls), ansi.Strip(m.View().Content))
				}
				if got := <-calls; got != want {
					t.Fatalf("got %+v, want %+v", got, want)
				}
			}
			m.Update(tea.PasteMsg{Content: search})
			send(0, request{"GET", path, body})
			for range 2 {
				m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
			}
			m.Update(tea.PasteMsg{Content: health})
			send(0, request{"GET", "/_cluster/health?pretty", ""})
			m.Update(tea.MouseClickMsg{X: 5 + 10, Y: 2 + 2, Button: tea.MouseLeft})
			if m.editor.text[m.editor.pos] != '1' {
				t.Fatalf("click missed size field: %d", m.editor.pos)
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
			m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
			m.cfg.Settings.EnterSends = false
			send(tea.ModCtrl, request{"GET", path, strings.Replace(body, "1", "2", 1)})
			if got := string(m.editor.text); got != strings.Replace(search, "1", "2", 1)+"\n\n"+health {
				t.Fatalf("editor content changed: %q", got)
			}
			m.Update(tea.MouseClickMsg{X: 5 + 7, Y: 2 + strings.Count(search, "\n") + 2, Button: tea.MouseLeft})
			send(tea.ModCtrl, request{"GET", "/_cluster/health?pretty", ""})
		})
	}
}
