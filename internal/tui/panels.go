package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/frnimh/esdev/internal/config"
)

func (m *model) save(cfg config.Config) bool {
	if err := cfg.Save(m.path); err != nil {
		m.message = "Could not save: " + err.Error()
		return false
	}
	m.cfg = cfg
	return true
}

func (m *model) panelKey(key, text string) tea.Cmd {
	switch m.active {
	case quit:
		switch key {
		case "y", "enter":
			return tea.Quit
		case "n", "esc":
			m.active = none
		}
	case remove:
		switch key {
		case "y":
			cfg := m.cfg
			cfg.Connections = slices.Delete(slices.Clone(cfg.Connections), m.selected, m.selected+1)
			if m.save(cfg) {
				m.selected = max(0, min(m.selected, len(cfg.Connections)-1))
				m.active = none
			}
		case "n", "esc":
			m.active = none
		}
	case profile:
		m.formKey(key, text)
	case settings:
		switch key {
		case "esc", "ctrl+s", "f3":
			if m.save(m.cfg) {
				m.active = none
				m.offset = 0
				m.responseFocus = false
				m.reflow()
				m.message = "Settings saved"
			}
		case "up", "down", "tab", "shift+tab":
			m.choice = 1 - m.choice
		case "left", "right", "space", "enter":
			if m.choice == 0 {
				layouts := []string{config.Side, config.Stack, config.Terminal}
				step := 1
				if key == "left" {
					step = -1
				}
				index := slices.Index(layouts, m.cfg.Settings.Layout)
				m.cfg.Settings.Layout = layouts[(index+step+len(layouts))%len(layouts)]
			} else {
				m.cfg.Settings.EnterSends = !m.cfg.Settings.EnterSends
			}
		}
	case help, details:
		limit := max(0, len(m.panelLines())-max(1, m.h-4))
		m.scroll = min(m.scroll, limit)
		switch key {
		case "esc":
			if m.detailsCancel != nil {
				m.detailsCancel()
				m.detailsCancel = nil
			}
			m.active = none
		case "r":
			if m.active == details {
				return m.showDetails()
			}
		case "up", "k":
			m.scroll = max(0, m.scroll-1)
		case "down", "j":
			m.scroll = min(limit, m.scroll+1)
		case "pgup":
			m.scroll = max(0, m.scroll-m.page())
		case "pgdown":
			m.scroll = min(limit, m.scroll+m.page())
		}
	}
	return nil
}

const (
	nameField = iota
	hostField
	portField
	tlsField
	insecureField
	readonlyField
	userField
	passField
	passEnvField
	apiField
	bearerField
	caField
	certField
	keyField
	fieldCount
)

var labels = [fieldCount]string{"Name", "Host", "Port", "TLS", "Allow insecure", "Read only", "Username", "Password", "Password env", "API key env", "Bearer env", "CA file", "Client cert", "Client key"}

type connectionForm struct {
	editing bool
	index   int
	fields  [fieldCount]editBuffer
}

func (m *model) openForm(edit bool) {
	c := config.Connection{Port: 9200}
	if edit {
		c = m.cfg.Connections[m.selected]
	}
	opts := config.TLS{}
	if c.TLS != nil {
		opts = *c.TLS
	}
	m.active = profile
	m.form = connectionForm{editing: edit}
	values := [fieldCount]string{c.Name, c.Host, strconv.Itoa(c.Port), strconv.FormatBool(c.UseTLS), strconv.FormatBool(opts.SkipVerify), strconv.FormatBool(c.ReadOnly), c.Username, c.Password, c.PasswordEnv, c.APIKeyEnv, c.BearerEnv, opts.CAFile, opts.CertFile, opts.KeyFile}
	for i, s := range values {
		if i != passField {
			s = single(s)
		}
		m.form.fields[i].set(s)
	}
}
func (f *connectionForm) toggle() bool {
	return f.index == tlsField || f.index == insecureField || f.index == readonlyField
}
func (f *connectionForm) paste(s string) {
	if !f.toggle() {
		f.fields[f.index].insert(s)
	}
}
func (f *connectionForm) value(i int) string { return strings.TrimSpace(string(f.fields[i].text)) }

func (m *model) formKey(key, text string) {
	f := &m.form
	b := &f.fields[f.index]
	switch key {
	case "esc", "ctrl+s", "f3":
		m.saveForm()
	case "ctrl+c":
		m.active = none
	case "down", "tab", "enter":
		f.index = (f.index + 1) % fieldCount
	case "up", "shift+tab":
		f.index = (f.index + fieldCount - 1) % fieldCount
	default:
		if f.toggle() {
			if key == "space" || key == "left" || key == "right" {
				enabled := f.value(f.index) != "true"
				b.set(strconv.FormatBool(enabled))
				if f.index == insecureField && enabled {
					f.fields[tlsField].set("true")
				}
				if f.index == tlsField && !enabled {
					f.fields[insecureField].set("false")
				}
			}
		} else {
			b.key(key, text)
		}
	}
}

func (m *model) saveForm() {
	f := &m.form
	cfg := m.cfg
	cfg.Connections = slices.Clone(cfg.Connections)
	c := config.Connection{ID: 1}
	if f.editing {
		c = cfg.Connections[m.selected]
	} else {
		for _, other := range cfg.Connections {
			c.ID = max(c.ID, other.ID+1)
		}
	}
	c.Name = f.value(nameField)
	c.Host = f.value(hostField)
	c.Port, _ = strconv.Atoi(f.value(portField))
	c.UseTLS = f.value(tlsField) == "true"
	c.ReadOnly = f.value(readonlyField) == "true"
	c.Username = f.value(userField)
	c.Password = string(f.fields[passField].text)
	c.PasswordEnv = f.value(passEnvField)
	c.APIKeyEnv = f.value(apiField)
	c.BearerEnv = f.value(bearerField)
	opts := config.TLS{}
	if c.TLS != nil {
		opts = *c.TLS
	}
	opts.SkipVerify = f.value(insecureField) == "true"
	opts.CAFile = f.value(caField)
	opts.CertFile = f.value(certField)
	opts.KeyFile = f.value(keyField)
	c.TLS = nil
	if opts != (config.TLS{}) {
		c.TLS = &opts
	}
	if err := c.Validate(); err != nil {
		m.message = err.Error()
		return
	}
	if i := cfg.Index(c.Name); i >= 0 && (!f.editing || i != m.selected) {
		m.message = "Cluster name already exists"
		return
	}
	index := m.selected
	if f.editing {
		cfg.Connections[index] = c
	} else {
		index = len(cfg.Connections)
		cfg.Connections = append(cfg.Connections, c)
	}
	if m.save(cfg) {
		m.active = none
		m.selected = index
		m.message = "Cluster saved"
	}
}

func (m *model) panelLines() []string {
	switch m.active {
	case quit:
		return []string{" Quit esdev?", "", " " + hint("Enter / y", "Quit") + "    " + hint("Esc / n", "Stay")}
	case remove:
		return []string{" Remove " + m.cfg.Connections[m.selected].Name + " from esdev?", " " + paint(dim, "The Elasticsearch cluster is unaffected."), "", " " + hint("y", "Remove") + "    " + hint("Esc / n", "Keep")}
	case profile:
		lines := []string{}
		for i, label := range labels {
			b := m.form.fields[i]
			if i == passField {
				b.text = []rune(strings.Repeat("•", len(b.text)))
			}
			val := string(b.text)
			lead := "  "
			if i == m.form.index {
				lead = paint(mint, "› ")
				if !m.form.toggle() {
					val = b.cursor()
					width := min(m.w-4, 86) - 20
					if start := ansi.StringWidth(string(b.text[:b.pos])) - width + 3; start > 0 {
						val = "…" + ansi.TruncateLeft(val, start, "")
					}
				} else {
					val = paint(mint, "◂ "+val+" ▸")
				}
			}
			lines = append(lines, lead+pad(label, 16)+val)
		}
		note := "  Password is stored in plain text in config.json."
		if m.form.index == insecureField {
			note = "  Allow insecure skips TLS certificate verification."
		}
		if m.form.index >= passEnvField && m.form.index <= bearerField {
			note = "  Env fields take environment variable names."
		}
		return append(lines, "", paint(dim, note))
	case settings:
		layout := map[string]string{config.Side: "Side by side", config.Stack: "Stacked", config.Terminal: "Terminal"}[m.cfg.Settings.Layout]
		send, newline := m.enterKeys()
		rows := []string{"Layout         " + layout, "Send request   " + send}
		for i, r := range rows {
			rows[i] = "   " + r
			if i == m.choice {
				rows[i] = paint(mint, " › "+r+"  ◂ ▸")
			}
		}
		return []string{"  Applies to all clusters", "", rows[0], rows[1], "", "  New line       " + newline + " or Shift+Enter", "  " + paint(dim, "F5 sends  ·  Ctrl+J inserts a new line")}
	case help:
		send, newline := m.enterKeys()
		return []string{
			paint(mint, "  CONSOLE"),
			"  Click or move the cursor to select a request.",
			"  In split layouts, ▶ marks the request to send.",
			"  Mouse wheel            Scroll the pane under the pointer",
			"  " + pad(send+" / F5", 23) + "Send request", "  " + pad(newline, 23) + "New line",
			"  Shift+Enter / Ctrl+J   Always insert a new line",
			"  Tab                    Focus response or editor",
			"  PgUp / PgDn            Scroll output",
			"  Ctrl+P / Ctrl+N        Previous / next query",
			"  Ctrl+U / Ctrl+L        Clear input / output",
			"  Ctrl+C                 Cancel request",
			"  " + pad("Ctrl+K / F2", 23) + "Return to clusters and clear session",
			"", paint(mint, "  WORKSPACE"),
			"  " + pad("Ctrl+S / F3", 23) + "Settings",
			"  " + pad("Ctrl+D / F4", 23) + "Cluster details",
			"  " + pad("Ctrl+H / F1", 23) + "Help",
			"  " + pad("Ctrl+Q / F10", 23) + "Quit immediately",
			"  Esc                    Save and close a panel",
			"  Esc twice              Confirm quit",
			"", paint(mint, "  EXAMPLE"), "  GET /logs-*/_search", `  {"size": 5, "query": {"match_all": {}}}`,
		}
	case details:
		if m.detailsCancel != nil {
			return []string{paint(dim, "  Fetching cluster health and nodes…")}
		}
		return m.detailLines()
	}
	return nil
}

func (m *model) detailLines() []string {
	d := m.summary
	h := d.Health
	lines := []string{}
	if d.HealthErr != nil {
		lines = append(lines, paint(rose, " Health · "+single(d.HealthErr.Error())))
	} else {
		color := map[string]string{"green": green, "yellow": gold, "red": rose}[h.Status]
		if color == "" {
			color = dim
		}
		lines = append(lines, " "+paint(color, "● "+strings.ToUpper(single(h.Status)))+"   "+paint(bold, single(h.Name)),
			fmt.Sprintf(" Nodes   %d total   %d data   %d pending tasks", h.Nodes, h.DataNodes, h.Pending),
			fmt.Sprintf(" Shards  %d active   %d unassigned   %d relocating", h.Active, h.Unassigned, h.Relocating))
	}
	lines = append(lines, "")
	if d.NodesErr != nil {
		return append(lines, paint(rose, " Nodes · "+single(d.NodesErr.Error())))
	}
	w := max(8, min(m.w-4, 86)-38)
	lines = append(lines, paint(dim, "   "+pad("NODE", w)+"ROLES         CPU%  HEAP%  RAM%"))
	for _, n := range d.Nodes {
		lead := "   "
		if n.Master == "*" {
			lead = paint(gold, " ★ ")
		}
		lines = append(lines, lead+pad(single(n.Name), w)+pad(single(n.Role), 14)+fmt.Sprintf("%4s  %5s  %4s", single(n.CPU), single(n.Heap), single(n.RAM)))
	}
	return lines
}
