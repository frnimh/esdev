// Package config stores the shared console preferences and cluster profiles.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

const (
	Side     = "side-by-side"
	Stack    = "stacked"
	Terminal = "terminal"
)

type Settings struct {
	Layout     string `json:"layout"`
	EnterSends bool   `json:"enter_sends"`
}

type TLS struct {
	CAFile     string `json:"ca_file,omitempty"`
	CertFile   string `json:"cert_file,omitempty"`
	KeyFile    string `json:"key_file,omitempty"`
	ServerName string `json:"server_name,omitempty"`
	SkipVerify bool   `json:"insecure_skip_verify,omitempty"`
}

type Connection struct {
	ID          int    `json:"id,omitempty"`
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"`
	PasswordEnv string `json:"password_env,omitempty"`
	APIKeyEnv   string `json:"api_key_env,omitempty"`
	BearerEnv   string `json:"bearer_token_env,omitempty"`
	UseTLS      bool   `json:"use_tls,omitempty"`
	TLS         *TLS   `json:"tls_config,omitempty"`
	ReadOnly    bool   `json:"read_only,omitempty"`
	Flavor      string `json:"flavor,omitempty"`
	Group       string `json:"group,omitempty"`
	Color       string `json:"color,omitempty"`
	Created     string `json:"created_at,omitempty"`
	Updated     string `json:"updated_at,omitempty"`
}

func (c Connection) URL() string {
	scheme := "http"
	if c.UseTLS {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (c Connection) Validate() error {
	if strings.TrimSpace(c.Name) == "" || strings.IndexFunc(c.Name, unicode.IsControl) >= 0 {
		return errors.New("enter a cluster name")
	}
	if c.Host == "" || strings.ContainsAny(c.Host, "/@?#\\%[]") || strings.IndexFunc(c.Host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 || (strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil) {
		return errors.New("enter a hostname or IP without scheme or port")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port must be 1–65535")
	}
	if c.Password != "" && c.PasswordEnv != "" {
		return errors.New("choose a single password source")
	}
	if (c.Password != "" || c.PasswordEnv != "") && c.Username == "" {
		return errors.New("password requires a username")
	}
	n := 0
	for _, s := range []string{c.Username, c.APIKeyEnv, c.BearerEnv} {
		if s != "" {
			n++
		}
	}
	if n > 1 {
		return errors.New("choose only one authentication method")
	}
	if c.TLS != nil && (c.TLS.CertFile == "") != (c.TLS.KeyFile == "") {
		return errors.New("provide both TLS certificate and key")
	}
	return nil
}

type Config struct {
	Connections []Connection
	Settings    Settings
	// Keep other top-level data, such as es-tui groups and favorites, intact.
	fields map[string]json.RawMessage
}

func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "esdev", "config.json"), nil
}

func Load(path string) (Config, error) {
	cfg := Config{Settings: Settings{Layout: Side, EnterSends: true}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg.Connections = []Connection{{ID: 1, Name: "local", Host: "localhost", Port: 9200}}
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err = json.Unmarshal(data, &cfg.fields); err != nil {
		return cfg, err
	}
	if raw, ok := cfg.fields["settings"]; ok {
		if err = json.Unmarshal(raw, &cfg.Settings); err != nil {
			return cfg, err
		}
	}
	if cfg.Settings.Layout != Side && cfg.Settings.Layout != Stack && cfg.Settings.Layout != Terminal {
		return cfg, fmt.Errorf("unknown layout %q", cfg.Settings.Layout)
	}
	if err = json.Unmarshal(cfg.fields["connections"], &cfg.Connections); err != nil {
		return cfg, fmt.Errorf("expected connections array: %w", err)
	}
	// Fail explicitly instead of dropping credentials on the next settings save.
	var profiles []map[string]json.RawMessage
	if err = json.Unmarshal(cfg.fields["connections"], &profiles); err != nil {
		return cfg, err
	}
	seen := map[string]bool{}
	for i := range cfg.Connections {
		c := &cfg.Connections[i]
		for _, field := range []string{"api_key", "bearer_token"} {
			if v := string(profiles[i][field]); v != "" && v != `""` && v != "null" {
				return cfg, fmt.Errorf("%s: use %s_env with an environment variable name instead of %s", c.Name, field, field)
			}
		}
		if c.Port == 0 {
			c.Port = 9200
		}
		if err := c.Validate(); err != nil {
			return cfg, fmt.Errorf("connection %d: %w", i+1, err)
		}
		if seen[c.Name] {
			return cfg, fmt.Errorf("duplicate cluster %q", c.Name)
		}
		seen[c.Name] = true
	}
	return cfg, nil
}

func (cfg Config) Index(name string) int {
	for i, c := range cfg.Connections {
		if c.Name == name {
			return i
		}
	}
	return -1
}

// Save writes a private temporary file and atomically replaces the old file.
func (cfg Config) Save(path string) error {
	fields := map[string]json.RawMessage{}
	for k, v := range cfg.fields {
		fields[k] = v
	}
	var err error
	if fields["connections"], err = json.Marshal(cfg.Connections); err != nil {
		return err
	}
	if fields["settings"], err = json.Marshal(cfg.Settings); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
