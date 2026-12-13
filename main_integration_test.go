//go:build integration && go1.27

package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/frnimh/esdev/internal/config"
)

// Route the real CLI transport over httptest's in-memory network.
func TestQuery(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PROD_ES_KEY", "demo")
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Settings: config.Settings{Layout: config.Side, EnterSends: true}, Connections: []config.Connection{
		{Name: "dev", Host: "localhost", Port: 9200},
		{Name: "prod-elk", Host: "example.com", Port: 9243, UseTLS: true, APIKeyEnv: "PROD_ES_KEY"},
	}}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name                            string
		args                            []string
		stdin, method, path, body, kind string
		status, exit                    int
	}{
		{"long flags", []string{"--cluster", "prod-elk", "--", "query", "GET", "/_cluster/health?pretty"}, "", "GET", "/_cluster/health?pretty", "", "", 200, 0},
		{"multiline GET", []string{"-c", "prod-elk", "-q", "GET", "/metrics-*/_search", "{\n  \"size\": 0\n}"}, "", "GET", "/metrics-*/_search", "{\n  \"size\": 0\n}", "application/json", 200, 0},
		{"stdin", []string{"-c", "prod-elk", "--query", "POST", "/_bulk", "-"}, "{}\n{}", "POST", "/_bulk", "{}\n{}\n", "application/x-ndjson", 200, 0},
		{"error body", []string{"-c", "prod-elk", "query", "GET /missing"}, "", "GET", "/missing", "", "", 404, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			const reply = `{"ok":true}`
			srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Host != "example.com:9243" || r.TLS == nil || r.Method != test.method || r.RequestURI != test.path {
					t.Errorf("unexpected request %s %s %s", r.Host, r.Method, r.RequestURI)
				}
				if r.Header.Get("Authorization") != "ApiKey demo" {
					t.Error("wrong credentials")
				}
				b, err := io.ReadAll(r.Body)
				if err != nil || string(b) != test.body || r.Header.Get("Content-Type") != test.kind {
					t.Errorf("body %q, type %s, err %v", b, r.Header.Get("Content-Type"), err)
				}
				w.WriteHeader(test.status)
				io.WriteString(w, reply)
			}))
			old := http.DefaultTransport
			http.DefaultTransport = srv.Client().Transport
			defer func() { http.DefaultTransport = old }()
			var out, diagnostics bytes.Buffer
			code := run(test.args, strings.NewReader(test.stdin), &out, &diagnostics)
			if code != test.exit || out.String() != reply || (diagnostics.Len() == 0) != (test.exit == 0) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diagnostics.String())
			}
		})
	}
}
