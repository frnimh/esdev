package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/frnimh/esdev/internal/config"
	"github.com/frnimh/esdev/internal/elastic"
	"github.com/frnimh/esdev/internal/tui"
)

const usage = `esdev — Elasticsearch dev console

  esdev                                Choose a cluster
  esdev -c NAME                        Open its console
  esdev -c NAME -q METHOD /path [BODY] Send a request, then exit
  esdev --cluster NAME -- query METHOD /path [BODY]

  -c, --cluster NAME    Cluster name from ~/.config/esdev/config.json
  -q, --query           Run a single request (also accepts 'query')
  -h, --help            Show help

Quote paths containing shell wildcards, ? or &. Use - to read the body from stdin.
  esdev -c prod-elk -q GET '/_cluster/health?pretty'
  esdev -c prod-elk -q POST '/logs-*/_search' - < search.json
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, in io.Reader, out, errOut io.Writer) int {
	fail := func(code int, err error) int { fmt.Fprintln(errOut, "esdev:", err); return code }
	var cluster string
	var query bool
	flags := flag.NewFlagSet("esdev", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&cluster, "c", "", "")
	flags.StringVar(&cluster, "cluster", "", "")
	flags.BoolVar(&query, "q", false, "")
	flags.BoolVar(&query, "query", false, "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, usage)
			return 0
		}
		return fail(2, err)
	}
	args = flags.Args()
	if len(args) > 0 && args[0] == "query" {
		query = true
		args = args[1:]
	}
	if !query && len(args) != 0 {
		return fail(2, errors.New("expected -q METHOD /path [BODY]"))
	}
	var req elastic.Request
	if query {
		var err error
		req, err = parseQuery(args, in)
		if err != nil {
			return fail(2, err)
		}
	}
	path, err := config.Path()
	if err != nil {
		return fail(1, err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		return fail(1, fmt.Errorf("%s: %w", path, err))
	}
	index := -1
	if cluster != "" {
		index = cfg.Index(cluster)
		if index < 0 {
			return fail(2, fmt.Errorf("unknown cluster %q in %s", cluster, path))
		}
	}
	if !query {
		if err := tui.Run(path, cfg, index); err != nil {
			return fail(1, err)
		}
		return 0
	}
	if index < 0 {
		if len(cfg.Connections) != 1 {
			return fail(2, errors.New("choose a cluster with -c NAME"))
		}
		index = 0
	}
	client, err := elastic.New(cfg.Connections[index])
	if err != nil {
		return fail(1, err)
	}
	defer client.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	resp, err := client.Do(ctx, req)
	if err != nil {
		return fail(1, err)
	}
	defer resp.Body.Close()
	if _, err = io.Copy(out, resp.Body); err != nil {
		return fail(1, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fail(1, fmt.Errorf("HTTP %s", resp.Status))
	}
	if req.Method == "HEAD" {
		fmt.Fprintln(errOut, resp.Status)
	}
	return 0
}

func parseQuery(args []string, in io.Reader) (elastic.Request, error) {
	if len(args) == 1 {
		return elastic.Parse(args[0])
	}
	if len(args) < 2 || len(args) > 3 {
		return elastic.Request{}, errors.New("expected METHOD /path [BODY]")
	}
	input := args[0] + " " + args[1]
	if len(args) == 3 {
		body := args[2]
		if body == "-" {
			b, err := io.ReadAll(in)
			if err != nil {
				return elastic.Request{}, err
			}
			body = string(b)
		}
		input += "\n" + strings.TrimSpace(body)
	}
	return elastic.Parse(input)
}
