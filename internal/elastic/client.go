// Package elastic runs Elasticsearch REST requests against a single configured origin.
package elastic

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/frnimh/esdev/internal/config"
)

type Request struct {
	Method, Path, Body string
}

func supportedMethod(method string) bool {
	switch strings.ToUpper(method) {
	case "GET", "HEAD", "PUT", "POST", "DELETE", "PATCH", "OPTIONS":
		return true
	}
	return false
}

// StartsRequest also recognizes unfinished headers and mistyped verbs so they
// cannot accidentally become part of the preceding request's body.
func StartsRequest(line string) bool {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}
	if supportedMethod(fields[0]) {
		return true
	}
	if len(fields) < 2 || !strings.HasPrefix(fields[1], "/") {
		return false
	}
	for _, ch := range fields[0] {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z') {
			return false
		}
	}
	return true
}

func Parse(input string) (Request, error) {
	line, body, _ := strings.Cut(strings.TrimSpace(input), "\n")
	fields := strings.Fields(line)
	if len(fields) != 2 {
		return Request{}, errors.New("use METHOD /path with an optional body on the next line")
	}
	r := Request{strings.ToUpper(fields[0]), fields[1], body}
	if !supportedMethod(r.Method) {
		return Request{}, fmt.Errorf("unknown method %q", r.Method)
	}
	if !strings.HasPrefix(r.Path, "/") || strings.HasPrefix(r.Path, "//") || strings.ContainsAny(r.Path, "#\\") {
		return Request{}, errors.New("use a cluster path starting with /")
	}
	if _, err := url.ParseRequestURI(r.Path); err != nil {
		return Request{}, err
	}
	return r, nil
}

type Client struct {
	http    *http.Client
	profile config.Connection
	auth    string
}

func New(c config.Connection) (*Client, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if opts := c.TLS; c.UseTLS && opts != nil {
		tc := &tls.Config{ServerName: opts.ServerName, InsecureSkipVerify: opts.SkipVerify}
		if opts.CAFile != "" {
			data, err := os.ReadFile(opts.CAFile)
			if err != nil {
				return nil, err
			}
			tc.RootCAs = x509.NewCertPool()
			if !tc.RootCAs.AppendCertsFromPEM(data) {
				return nil, errors.New("invalid CA file")
			}
		}
		if opts.CertFile != "" {
			cert, err := tls.LoadX509KeyPair(opts.CertFile, opts.KeyFile)
			if err != nil {
				return nil, err
			}
			tc.Certificates = []tls.Certificate{cert}
		}
		tr.TLSClientConfig = tc
	}
	auth := c.Password
	for _, key := range []string{c.PasswordEnv, c.APIKeyEnv, c.BearerEnv} {
		if key != "" {
			auth = os.Getenv(key)
			if auth == "" {
				return nil, fmt.Errorf("set environment variable %s for %s", key, c.Name)
			}
		}
	}
	return &Client{http: &http.Client{Transport: tr, Timeout: 60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, profile: c, auth: auth}, nil
}

func (c *Client) Close() { c.http.CloseIdleConnections() }

func (c *Client) Do(ctx context.Context, r Request) (*http.Response, error) {
	p := c.profile
	if p.ReadOnly && r.Method != "GET" && r.Method != "HEAD" {
		return nil, errors.New("read-only cluster allows GET and HEAD only")
	}
	kind := "application/json"
	path, _, _ := strings.Cut(r.Path, "?")
	if strings.HasSuffix(path, "/_bulk") || strings.HasSuffix(path, "/_msearch") || strings.HasSuffix(path, "/_msearch/template") {
		kind = "application/x-ndjson"
		if r.Body != "" && !strings.HasSuffix(r.Body, "\n") {
			r.Body += "\n"
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, p.URL()+r.Path, strings.NewReader(r.Body))
	if err != nil {
		return nil, err
	}
	if r.Body != "" {
		req.Header.Set("Content-Type", kind)
	}
	switch {
	case p.Username != "":
		req.SetBasicAuth(p.Username, c.auth)
	case p.APIKeyEnv != "":
		req.Header.Set("Authorization", "ApiKey "+c.auth)
	case p.BearerEnv != "":
		req.Header.Set("Authorization", "Bearer "+c.auth)
	}
	return c.http.Do(req)
}

type Result struct {
	Status    string
	Code      int
	Duration  time.Duration
	Data      []byte
	Truncated bool
	Err       error
}

// Run bounds the in-memory preview. The CLI streams the full body via Do.
func (c *Client) Run(ctx context.Context, r Request) Result {
	const limit = 1 << 20
	start := time.Now()
	resp, err := c.Do(ctx, r)
	if err != nil {
		return Result{Err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	return Result{Status: resp.Status, Code: resp.StatusCode, Duration: time.Since(start), Data: data[:min(len(data), limit)], Truncated: len(data) > limit, Err: err}
}
