# esdev

A Go console for sending Elasticsearch REST requests directly from the terminal.
Use the cluster picker and interactive editor, or send one request from a shell
script. Both paths use the same connection profiles.

## Start

With Go 1.26 or newer, run these commands from the project directory.

```sh
make install
esdev
```

This installs `esdev` under `~/.local/bin` and creates the alias `esddev` if
that name is free. Put the directory on your PATH or choose another with
`make install BINDIR="$HOME/go/bin"`. To try it locally, use `go run .` or
`make build && ./esdev`. Standard `go install .` also installs `esdev`.

The picker starts with `local` at `http://localhost:9200`. Use ↑/↓ to select,
**Enter** to open, **a** to add, **e** to edit, or **d** to remove a profile.
Removing a profile only changes your local configuration.
In the form, use Tab to advance, Space to toggle, Ctrl+U to clear a field,
Esc to save, or Ctrl+C to cancel. A request runs only when you send it or
open cluster details.

## Write a request

Start with a method and path. Put an optional body on subsequent lines. Paste
the full block, or press Shift+Enter after the first line. Enter sends the
whole editor as one request by default.

```http
GET /metrics-elasticsearch.stack_monitoring.*/_search
{
  "size": 1,
  "sort": [{"@timestamp": "desc"}]
}
```

Open **Settings** to choose a layout. Side by side puts the editor on the
left and the response on the right. Stacked puts the editor above the
response. Terminal appends each request and response above the next prompt.
The second setting swaps Enter and Ctrl+Enter (Cmd+Enter on macOS).
Select a row with ↑/↓, change it with ←/→, and press Esc to save globally.

| Action | Shortcut | Alternative |
| --- | --- | --- |
| Send by default | Enter | F5 always sends |
| New line by default | Ctrl+Enter | Shift+Enter, Ctrl+J or Alt+Enter always insert a line |
| Settings | Ctrl+S | F3 |
| Help | Ctrl+H | F1 |
| Cluster details | Ctrl+D | F4, then **r** to refresh |
| Return to picker and clear the session | Ctrl+K | F2 |
| Quit immediately | Ctrl+Q | F10 |
| Save and close a panel | Esc | Press twice in the console or picker to confirm quitting |
| Focus editor or output | Tab | PgUp/PgDn scroll from either pane |
| Scroll focused output | ↑/↓ | Home/End jump |
| Previous or next request | Ctrl+P / Ctrl+N | |
| Clear input or output | Ctrl+U / Ctrl+L | |
| Cancel an in-flight HTTP request | Ctrl+C | |

On macOS, use **Cmd** for the menu shortcuts and modified Enter. Ctrl also
works. Some terminal emulators intercept Cmd+Q, Cmd+H or Cmd+D, or send a
plain Enter event for all Enter combinations. Use the alternatives above if
that happens. When entering a request with a body in a new terminal, check
modified Enter on a blank line first. Bracketed paste inserts text without
sending it. Cancelling an HTTP request does not undo work on the server.

Cluster details use `/_cluster/health` and `/_cat/nodes`. They show health,
shard counts, pending tasks, roles, CPU, heap and RAM percentages. A star
marks the elected master. If a call is denied, the other result still appears.

## Shell commands

Quote paths containing `?`, `*` or `&` so your shell passes them unchanged.

```sh
esdev -c prod-elk                                # interactive
esdev --cluster prod-elk -- query GET '/_cluster/health?pretty'
esdev -c prod-elk -q GET '/_cat/indices?v&s=store.size:desc'
esdev -c prod-elk -q GET '/metrics-elasticsearch.stack_monitoring.*/_search' '
{
  "size": 0,
  "query": {"range": {"@timestamp": {"gte": "now-15m"}}}
}'
esdev -c prod-elk --query GET '/logs-*/_search' - < search.json
```

With a single profile you can omit `-c`. Use `-` for a body on stdin.
The CLI streams the raw response to stdout including Elasticsearch error
bodies. Diagnostics and HEAD status go to stderr. Exit codes are 0 for 2xx,
1 for request or configuration failure, and 2 for usage or selection errors.
Requests time out after 60 seconds. Bulk and multi-search bodies use NDJSON
with a final newline.

## Configuration

Esc in Settings or saving a profile writes `~/.config/esdev/config.json`
with private file permissions. See [config.example.json](config.example.json)
for a local cluster and a sample production profile. Change the example host
and set the referenced environment variable before connecting. The connection
fields follow the [es-tui configuration](https://github.com/davidbudnick/es-tui#configuration).
Use a unique name, a hostname or IP without a scheme, and a port (default 9200).
`settings.layout` accepts `side-by-side`, `stacked`, or `terminal`.
`settings.enter_sends` defaults to true.

Choose one authentication method per cluster. Enter the **environment variable
name** in the form or JSON. Supply its value to the process via your shell or
secret manager.

| Method | Fields |
| --- | --- |
| Basic | `username` and `password_env` |
| API key | `api_key_env` holding the encoded key without the ApiKey prefix |
| Bearer | `bearer_token_env` holding the token without the Bearer prefix |

Use `use_tls: true` for HTTPS. The optional `tls_config` object accepts
`ca_file`, `cert_file`, `key_file`, `server_name` and `insecure_skip_verify`.
Leave certificate verification enabled. A client certificate requires its
matching key. `read_only: true` allows only GET and HEAD, including GET with
a search body. Use cluster permissions to enforce access.

The TUI previews the first 1 MiB per response, highlights JSON and displays
plain text for CAT tables. Use the CLI for the full body. History stays in
memory for the session (100 queries and up to 50 recent response pairs with
a 4 MiB target). Switching clusters clears it.

## Tests

`go test ./...` runs unit tests. Use `make test` with Go 1.27 or newer for
vet, race detection and HTTP integration tests. Integration tests use
Go's in-memory HTTP server and require no Elasticsearch service.
