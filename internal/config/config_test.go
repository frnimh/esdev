package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, input string
		invalid     bool
	}{
		{"missing", "", false},
		{"empty", `{"connections":[]}`, false},
		{"duplicate", `{"connections":[{"name":"a","host":"a"},{"name":"a","host":"b"}]}`, true},
		{"url", `{"connections":[{"name":"a","host":"http://a"}]}`, true},
		{"local password", `{"connections":[{"name":"a","host":"a","username":"u","password":"do-not-print"}]}`, false},
		{"two passwords", `{"connections":[{"name":"a","host":"a","username":"u","password":"do-not-print","password_env":"A"}]}`, true},
		{"missing username", `{"connections":[{"name":"a","host":"a","password":"do-not-print"}]}`, true},
		{"bad layout", `{"connections":[],"settings":{"layout":"verticalish"}}`, true},
		{"truncated", `{"connect`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "config.json")
			if tc.input != "" {
				if err := os.WriteFile(path, []byte(tc.input), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := Load(path)
			if (err != nil) != tc.invalid || err != nil && strings.Contains(err.Error(), "do-not-print") {
				t.Fatalf("Load error %v", err)
			}
			if !tc.invalid && (cfg.Settings.Layout != Side || !cfg.Settings.EnterSends) {
				t.Fatalf("defaults: %+v", cfg)
			}
			if tc.input == "" && cfg.Connections[0].URL() != "http://localhost:9200" {
				t.Error("wrong default")
			}
		})
	}
}
func TestSave(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"groups":[{"name":"dev"}],"connections":[{"name":"x","host":"::1","use_tls":true,"tls_config":{"ca_file":"/tmp/ca.pem"}}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Settings = Settings{Layout: Terminal, EnterSends: false}
	if err = cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 || got.Settings != cfg.Settings || got.Connections[0].URL() != "https://[::1]:9200" || got.Connections[0].TLS.CAFile != "/tmp/ca.pem" || got.fields["groups"] == nil {
		t.Fatalf("save: %+v", got)
	}
}
