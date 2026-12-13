package elastic

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/frnimh/esdev/internal/config"
)

func TestParse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, query string
		want        Request
	}{
		{"simple", "get /_cluster/health?pretty", Request{"GET", "/_cluster/health?pretty", ""}},
		{"multiline", "POST /a-*/_search\r\n{\n  \"size\": 0\n}\n", Request{"POST", "/a-*/_search", "{\n  \"size\": 0\n}"}},
		{"scheme", "GET https://other.example.com", Request{}},
		{"authority", "GET //other.example.com", Request{}},
		{"unknown", "FORWARD /", Request{}},
		{"malformed", "GET /x y", Request{}},
		{"empty", "", Request{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(tc.query)
			if got != tc.want || (err != nil) != (tc.want.Method == "") {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRun(t *testing.T) {
	t.Setenv("TEST_ES_SECRET", "demo")
	for _, tc := range []struct {
		name    string
		profile config.Connection
		auth    string
	}{
		{"stored password", config.Connection{Username: "user", Password: "demo"}, "Basic dXNlcjpkZW1v"},
		{"basic", config.Connection{Username: "user", PasswordEnv: "TEST_ES_SECRET"}, "Basic dXNlcjpkZW1v"},
		{"bearer", config.Connection{BearerEnv: "TEST_ES_SECRET"}, "Bearer demo"},
		{"api key", config.Connection{APIKeyEnv: "TEST_ES_SECRET"}, "ApiKey demo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.profile
			p.Name, p.Host, p.Port, p.ReadOnly = "local", "localhost", 9200, true
			c, err := New(p)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.Header.Get("Authorization") != tc.auth {
					t.Errorf("unexpected request %v", r)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 1<<20+1)))}, nil
			})
			if _, err = c.Do(t.Context(), Request{Method: "DELETE", Path: "/x"}); err == nil {
				t.Fatal("expected read-only error")
			}
			res := c.Run(t.Context(), Request{Method: "GET", Path: "/"})
			if res.Err != nil || len(res.Data) != 1<<20 || !res.Truncated {
				t.Fatalf("preview %d bytes, %v", len(res.Data), res.Err)
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	t.Parallel()
	c, err := New(config.Connection{Name: "local", Host: "localhost", Port: 9200})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if res := c.Run(ctx, Request{Method: "GET", Path: "/"}); res.Err == nil {
		t.Error("expected cancellation")
	}
}

func TestAllowInsecureIsPerCluster(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		allow bool
	}{{"self signed", true}, {"verified", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := New(config.Connection{Name: "test", Host: "localhost", Port: 9200, UseTLS: true, TLS: &config.TLS{SkipVerify: tc.allow}})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			tr := c.http.Transport.(*http.Transport)
			if tr.TLSClientConfig.InsecureSkipVerify != tc.allow {
				t.Fatal("wrong TLS verification setting")
			}
		})
	}
}
