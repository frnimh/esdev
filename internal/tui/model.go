package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/config"
	"github.com/frnimh/esdev/internal/elastic"
)

type panel int

const (
	none panel = iota
	settings
	help
	details
	quit
	profile
	remove
)

type exchange struct {
	query, meta, body string
}

type model struct {
	ctx            context.Context
	path           string
	cfg            config.Config
	w, h           int
	selected       int
	client         *elastic.Client
	active         panel
	message        string
	escape         bool
	choice, scroll int
	form           connectionForm

	editor        editBuffer
	history       []string
	historyPos    int
	draft         string
	responseFocus bool
	records       []exchange
	output        []string
	offset        int
	requestCancel context.CancelFunc
	requestID     int
	detailsCancel context.CancelFunc
	detailsID     int
	summary       elastic.Details
}

func Run(path string, cfg config.Config, index int) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &model{ctx: ctx, path: path, cfg: cfg, w: 80, h: 24}
	if index >= 0 {
		m.selected = index
		m.connect()
	}
	_, err := tea.NewProgram(m).Run()
	if m.client != nil {
		m.client.Close()
	}
	return err
}
func (m *model) Init() tea.Cmd { return nil }

type resultMsg struct {
	id     int
	text   string
	result elastic.Result
}
type detailsMsg struct {
	id      int
	details elastic.Details
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.reflow()
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			m.mouse(msg.X, msg.Y, 0)
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.mouse(msg.X, msg.Y, -3)
		case tea.MouseWheelDown:
			m.mouse(msg.X, msg.Y, 3)
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	case tea.PasteMsg:
		m.escape = false
		if m.active == profile {
			m.form.paste(single(msg.Content))
		} else if m.active == none && m.client != nil {
			m.responseFocus = false
			m.editor.insert(clean(msg.Content))
			m.offset = 0
		}
	case resultMsg:
		if msg.id != m.requestID || m.requestCancel == nil {
			return m, nil
		}
		m.requestCancel()
		m.requestCancel = nil
		m.receive(msg.text, msg.result)
	case detailsMsg:
		if msg.id == m.detailsID && m.detailsCancel != nil {
			m.detailsCancel()
			m.detailsCancel = nil
			m.summary = msg.details
		}
	}
	return m, nil
}

func (m *model) connect() {
	if len(m.cfg.Connections) == 0 {
		m.openForm(false)
		return
	}
	client, err := elastic.New(m.cfg.Connections[m.selected])
	if err != nil {
		m.message = err.Error()
		return
	}
	m.client = client
	m.message = ""
}

func (m *model) disconnect() {
	m.cancel()
	m.client.Close()
	m.client = nil
	m.editor = editBuffer{}
	m.history = nil
	m.historyPos = 0
	m.draft = ""
	m.records = nil
	m.output = nil
	m.offset = 0
	m.responseFocus = false
	m.message = ""
}

func (m *model) cancel() {
	if m.requestCancel != nil {
		m.requestCancel()
		m.requestCancel = nil
		m.message = "Request cancelled"
	}
}

func (m *model) send() tea.Cmd {
	if m.requestCancel != nil {
		m.message = "Request in progress · Ctrl+C cancels"
		return nil
	}
	var text string
	if m.terminal() {
		text = string(m.editor.text)
	} else {
		m.editor.scrolled = false
		text = m.editor.request()
	}
	req, err := elastic.Parse(text)
	if err != nil {
		m.message = err.Error()
		return nil
	}
	if len(m.history) == 0 || text != m.history[len(m.history)-1] {
		m.history = append(m.history, text)
		if len(m.history) > 100 {
			m.history = m.history[1:]
		}
	}
	m.historyPos = len(m.history)
	m.draft = ""
	m.requestID++
	ctx, cancel := context.WithCancel(m.ctx)
	m.requestCancel = cancel
	client, id := m.client, m.requestID
	return func() tea.Msg { return resultMsg{id, text, client.Run(ctx, req)} }
}

func (m *model) receive(text string, res elastic.Result) {
	item := exchange{query: text}
	if res.Err != nil {
		item.meta = paint(rose, "Request failed")
		item.body = paint(rose, clean(res.Err.Error()))
	} else {
		color := green
		if res.Code >= 300 {
			color = rose
		}
		item.meta = paint(color, single(res.Status)) + paint(dim, fmt.Sprintf("  %s  %d B", res.Duration.Round(time.Millisecond), len(res.Data)))
		item.body = format(res.Data)
		if res.Truncated {
			item.meta = paint(gold, "Truncated · ") + item.meta
			item.body += "\n" + paint(gold, "Preview ends at 1 MiB. Use -q for the full body.")
		}
	}
	m.records = append(m.records, item)
	total := 0
	for i := len(m.records) - 1; i >= 0; i-- {
		total += len(m.records[i].body) + len(m.records[i].query)
		if i < len(m.records)-1 && (total > 4<<20 || len(m.records)-i > 50) {
			m.records = append([]exchange(nil), m.records[i+1:]...)
			break
		}
	}
	if m.terminal() && text == string(m.editor.text) {
		m.editor.set("")
	}
	m.offset = 0
	m.reflow()
}

func (m *model) terminal() bool { return m.cfg.Settings.Layout == config.Terminal }

func (m *model) reflow() {
	m.output = nil
	width := m.w - 4
	if m.cfg.Settings.Layout == config.Side {
		width = m.w - m.w/2 - 4
	}
	if width <= 0 {
		return
	}
	add := func(s string) {
		for _, line := range strings.Split(ansi.Hardwrap(s, width, true), "\n") {
			m.output = append(m.output, " "+line+reset)
		}
	}
	for i, r := range m.records {
		if m.terminal() {
			add(paint(mint, "❯  ") + strings.ReplaceAll(r.query, "\n", "\n   "))
			add(r.meta)
		} else if i != len(m.records)-1 {
			continue
		}
		add(r.body)
		if m.terminal() {
			add("")
		}
	}
	m.offset = min(m.offset, m.maxOffset())
}

func (m *model) showDetails() tea.Cmd {
	if len(m.cfg.Connections) == 0 {
		return nil
	}
	if m.detailsCancel != nil {
		m.detailsCancel()
	}
	m.active = details
	m.scroll = 0
	ctx, cancel := context.WithCancel(m.ctx)
	m.detailsCancel = cancel
	m.detailsID++
	id, c := m.detailsID, m.cfg.Connections[m.selected]
	return func() tea.Msg {
		client, err := elastic.New(c)
		if err != nil {
			return detailsMsg{id, elastic.Details{HealthErr: err, NodesErr: err}}
		}
		defer client.Close()
		return detailsMsg{id, client.Details(ctx)}
	}
}

func shortcut(k tea.KeyPressMsg) string {
	if k.Code == tea.KeyEnter || k.Code == tea.KeyKpEnter {
		k.Code = tea.KeyEnter
		if k.Mod&tea.ModShift != 0 {
			return "shift+enter"
		}
		if k.Mod&(tea.ModCtrl|tea.ModSuper|tea.ModMeta) != 0 {
			return "ctrl+enter"
		}
	}
	if k.Mod&(tea.ModSuper|tea.ModMeta) != 0 {
		k.Mod &^= tea.ModSuper | tea.ModMeta
		k.Mod |= tea.ModCtrl
	}
	return k.Keystroke()
}

func (m *model) key(k tea.KeyPressMsg) tea.Cmd {
	key := shortcut(k)
	if key == "ctrl+q" || key == "f10" {
		return tea.Quit
	}
	m.message = ""
	// A fast double Escape can be decoded as an Alt-modified Escape.
	if key == "alt+esc" {
		key = "esc"
		m.escape = m.active == none
	}
	if key != "esc" {
		m.escape = false
	}
	if m.active != none {
		return m.panelKey(key, k.Text)
	}
	switch key {
	case "esc":
		if m.escape {
			m.escape = false
			m.active = quit
		} else {
			m.escape = true
			m.message = "Press Esc again to quit"
		}
	case "ctrl+s", "f3":
		m.active = settings
		m.choice = 0
	case "ctrl+h", "f1":
		m.active = help
		m.scroll = 0
	case "ctrl+d", "f4":
		return m.showDetails()
	case "ctrl+c":
		m.cancel()
	default:
		if m.client == nil {
			m.pickerKey(key)
		} else {
			return m.consoleKey(key, k.Text)
		}
	}
	return nil
}

func (m *model) pickerKey(key string) {
	n := len(m.cfg.Connections)
	switch key {
	case "up", "k":
		m.selected = max(0, m.selected-1)
	case "down", "j":
		m.selected = max(0, min(n-1, m.selected+1))
	case "enter":
		m.connect()
	case "a":
		m.openForm(false)
	case "e":
		if n > 0 {
			m.openForm(true)
		}
	case "d":
		if n > 0 {
			m.active = remove
		}
	}
}

func (m *model) consoleKey(key, text string) tea.Cmd {
	switch key {
	case "ctrl+k", "f2":
		m.disconnect()
	case "tab":
		m.responseFocus = !m.responseFocus
	case "pgup":
		m.move(-m.page())
	case "pgdown":
		m.move(m.page())
	case "ctrl+p", "ctrl+n":
		if m.historyPos == len(m.history) {
			m.draft = string(m.editor.text)
		}
		if key == "ctrl+p" {
			m.historyPos = max(0, m.historyPos-1)
		} else {
			m.historyPos = min(len(m.history), m.historyPos+1)
		}
		if m.historyPos == len(m.history) {
			m.editor.set(m.draft)
		} else {
			m.editor.set(m.history[m.historyPos])
		}
		m.responseFocus = false
		m.offset = 0
	case "ctrl+l":
		m.records = nil
		m.output = nil
		m.offset = 0
	default:
		if m.responseFocus {
			switch key {
			case "up", "k":
				m.move(-1)
			case "down", "j":
				m.move(1)
			case "home":
				m.move(-len(m.output))
			case "end":
				m.move(len(m.output))
			}
			return nil
		}
		m.offset = 0
		switch key {
		case "enter", "ctrl+enter":
			if (key == "enter") == m.cfg.Settings.EnterSends {
				return m.send()
			}
			m.editor.insert("\n")
		case "shift+enter", "alt+enter", "ctrl+j":
			m.editor.insert("\n")
		case "f5":
			return m.send()
		default:
			m.editor.key(key, text)
		}
	}
	return nil
}

func (m *model) page() int {
	if m.cfg.Settings.Layout == config.Stack {
		return max(1, (m.h-3)-(m.h-3)/2-2)
	}
	return max(1, m.h-5)
}
func (m *model) maxOffset() int {
	if m.terminal() {
		view := m.editor.layout(max(10, m.w-2), m.page(), true)
		return max(0, len(m.output)+view.limit-view.first-m.page())
	}
	return max(0, len(m.output)-m.page())
}
func (m *model) move(n int) {
	if m.terminal() {
		n = -n
	}
	m.offset = max(0, min(m.maxOffset(), m.offset+n))
}
