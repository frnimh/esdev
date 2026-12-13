package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"help", []string{"-h"}, 0},
		{"missing query", []string{"-q"}, 2},
		{"missing path", []string{"--query", "GET"}, 2},
		{"unknown flag", []string{"-unknown"}, 2},
		{"unknown cluster", []string{"-c", "other", "-q", "GET", "/"}, 2},
		{"extra body", []string{"-q", "POST", "/", "{}", "{}"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			got := run(tc.args, strings.NewReader(""), &out, &diag)
			if got != tc.code || (got != 0 && (out.Len() != 0 || diag.Len() == 0)) || (got == 0 && !strings.Contains(out.String(), "--cluster")) {
				t.Fatalf("got %d, out %q, err %q", got, out.String(), diag.String())
			}
		})
	}
}
