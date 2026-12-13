package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/config"
	"github.com/frnimh/esdev/internal/elastic"
)

func testModel(t *testing.T) *model {
	t.Helper()
	path := filepath.Join(t.TempDir(), "esdev", "config.json")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m := &model{ctx: t.Context(), path: path, cfg: cfg, w: 90, h: 25}
	t.Cleanup(func() {
		if m.client != nil {
			m.disconnect()
		}
	})
	return m
}

func TestEnter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		mod        tea.KeyMod
		swap, send bool
	}{
		{"plain", 0, false, true}, {"shift", tea.ModShift, false, false}, {"control", tea.ModCtrl, false, false}, {"command", tea.ModSuper, false, false},
		{"plain swapped", 0, true, false}, {"shift swapped", tea.ModShift, true, false}, {"control swapped", tea.ModCtrl, true, true}, {"command swapped", tea.ModSuper, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := testModel(t)
			m.connect()
			m.cfg.Settings.EnterSends = !tc.swap
			m.Update(tea.PasteMsg{Content: "GET /_search"})
			_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tc.mod})
			if (cmd != nil) != tc.send || strings.HasSuffix(string(m.editor.text), "\n") == tc.send {
				t.Fatalf("send %v, input %q", cmd != nil, string(m.editor.text))
			}
		})
	}
}

func TestPanels(t *testing.T) {
	t.Parallel()
	m := testModel(t)
	press := func(code rune, mod tea.KeyMod) tea.Cmd { return m.key(tea.KeyPressMsg{Code: code, Mod: mod}) }
	press('s', tea.ModSuper)
	press(tea.KeyRight, 0)
	press(tea.KeyDown, 0)
	press(tea.KeyEnter, 0)
	press(tea.KeyEscape, 0)
	cfg, err := config.Load(m.path)
	if err != nil {
		t.Fatal(err)
	}
	if m.active != none || cfg.Settings.Layout != config.Stack || cfg.Settings.EnterSends {
		t.Fatalf("settings: %+v", cfg)
	}
	press(tea.KeyEnter, 0)
	press('h', tea.ModCtrl)
	if !strings.Contains(m.View().Content, "Help") {
		t.Fatal("missing help")
	}
	press(tea.KeyEscape, 0)
	if press('d', tea.ModSuper) == nil || m.active != details {
		t.Fatal("missing details")
	}
	press(tea.KeyEscape, 0)
	press(tea.KeyEscape, 0)
	if m.active != none {
		t.Fatal("quit too early")
	}
	press(tea.KeyEscape, 0)
	if m.active != quit {
		t.Fatal("expected quit confirmation")
	}
	press(tea.KeyEscape, 0)
	if m.active != none || press('q', tea.ModCtrl) == nil {
		t.Fatal("expected direct quit")
	}
}

func TestProfile(t *testing.T) {
	t.Parallel()
	m := testModel(t)
	m.pickerKey("a")
	m.Update(tea.PasteMsg{Content: "new"})
	m.formKey("tab", "")
	m.Update(tea.PasteMsg{Content: "example.com"})
	m.formKey("esc", "")
	cfg, err := config.Load(m.path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Index("new") != 1 || cfg.Connections[1].Host != "example.com" {
		t.Fatal(cfg)
	}
	m.connect()
	m.editor.set("GET /")
	m.send()
	m.disconnect()
	m.Update(resultMsg{id: m.requestID, text: "GET /", result: elastic.Result{Data: []byte("late result")}})
	if len(m.records) > 0 || len(m.history) > 0 || len(m.editor.text) > 0 {
		t.Fatal("request leaked between clusters")
	}
}

func TestLayout(t *testing.T) {
	t.Parallel()
	for _, layout := range []string{config.Side, config.Stack, config.Terminal} {
		t.Run(layout, func(t *testing.T) {
			t.Parallel()
			m := testModel(t)
			m.cfg.Settings.Layout = layout
			m.connect()
			for _, q := range []string{"GET /one", "GET /two"} {
				m.editor.set(q)
				m.receive(q, elastic.Result{Code: 200, Data: []byte(`{"ok":true,"number":9007199254740993}`), Status: "200 OK"})
			}
			output := ansi.Strip(m.View().Content)
			if !strings.Contains(output, "9007199254740993") || !strings.Contains(output, "GET /two") {
				t.Fatal(output)
			}
			if layout == config.Terminal {
				if !strings.Contains(output, "GET /one") || len(m.editor.text) != 0 {
					t.Fatal(output)
				}
			} else {
				if strings.Contains(output, "GET /one") {
					t.Fatal(output)
				}
				sameRow := strings.Contains(strings.Split(output, "\n")[1], "Response")
				if sameRow != (layout == config.Side) {
					t.Fatal(output)
				}
			}
			for _, size := range []tea.WindowSizeMsg{{Width: 40, Height: 10}, {Width: 85, Height: 21}, {Width: 100, Height: 32}} {
				m.Update(size)
				m.move(-100)
				m.move(100)
				for _, p := range []panel{none, help, details, settings, quit} {
					m.active = p
					rows := strings.Split(m.View().Content, "\n")
					if len(rows) > size.Height {
						t.Fatalf("too many rows %d", len(rows))
					}
					for _, line := range rows {
						if ansi.StringWidth(line) > size.Width {
							t.Fatal(line)
						}
					}
				}
			}
		})
	}
}

func TestSanitize(t *testing.T) {
	t.Parallel()
	if strings.Contains(format([]byte("\x1b]52;test\a")), "\x1b") {
		t.Fatal("untrusted control sequence")
	}
	if got := format([]byte(`{"a":3}`)); ansi.Strip(got) == got {
		t.Fatal("expected highlighted JSON")
	}
}

func TestPasswordAndInsecureTLS(t *testing.T) {
	t.Parallel()
	m := testModel(t)
	m.openForm(true)
	m.form.index = insecureField
	m.formKey("space", "")
	m.form.index = userField
	m.formKey("u", "user")
	m.formKey("tab", "")
	const password = " padded-secret! "
	m.Update(tea.PasteMsg{Content: password})
	for range 2 {
		if v := ansi.Strip(m.View().Content); strings.Contains(v, "padded-secret") || !strings.Contains(v, "•••") {
			t.Fatal("password was not masked")
		}
		m.formKey("tab", "")
	}
	m.formKey("esc", "")
	cfg, err := config.Load(m.path)
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Connections[0]
	if c.Username != "user" || c.Password != password || !c.UseTLS || c.TLS == nil || !c.TLS.SkipVerify {
		t.Fatal("profile did not persist")
	}
	m.openForm(true)
	m.form.index = insecureField
	m.formKey("space", "")
	m.formKey("esc", "")
	c = m.cfg.Connections[0]
	if !c.UseTLS || c.TLS != nil && c.TLS.SkipVerify || c.Password != password {
		t.Fatal("unexpected changes after re-enabling verification")
	}
}

func TestControlShortcuts(t *testing.T) {
	t.Parallel()
	m := testModel(t)
	m.connect()
	for _, p := range []panel{none, settings, help} {
		m.active = p
		v := ansi.Strip(m.View().Content)
		if strings.Contains(v, "Cmd+") || !strings.Contains(v, "Ctrl+Enter") {
			t.Fatalf("wrong shortcuts: %s", v)
		}
	}
}
