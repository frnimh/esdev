# esdev

A Go console for sending Elasticsearch REST requests directly from the terminal.
Use the cluster picker and interactive editor, or send one request from a shell
script. Both paths use the same connection profiles.

## Screenshots

**Request editor and response**

![esdev request editor and response pane](screenshots/devui.png)

<details>
<summary>Cluster picker, profiles, and other screens</summary>

**Cluster picker**

![Cluster picker](screenshots/home.png)

**New cluster profile**

![New cluster profile form](screenshots/new.png)

**Cluster details**

![Cluster health and node details](screenshots/details.png)

**Settings**

![Layout and keyboard settings](screenshots/settings.png)

**Help**

![Keyboard shortcut help](screenshots/help.png)

</details>

## Start

With Go 1.26 or newer, run these commands from the project directory.

```sh
make install
esdev
```

This installs `esdev` under `~/.local/bin` and creates the alias `esddev` if
that name is free. Put the directory on your PATH or choose another with
`make install BINDIR="$HOME/go/bin"`. To try it locally, use `go run .` or
`make build && ./esdev`.

You can also install from GitHub with Go.

```sh
go install github.com/frnimh/esdev@latest
esdev
```

This requires a release newer than `v1.0.5`.

The picker starts with `local` at `http://localhost:9200`. Use ↑/↓ to select,
**Enter** to open, **a** to add, **e** to edit, or **d** to remove a profile.
Removing a profile only changes your local configuration.
In the form, use Tab to advance, Space to toggle, Ctrl+U to clear a field,
Esc to save, or Ctrl+C to cancel. A request runs only when you send it or
open cluster details.

## Work with multiple requests

Start with a method and path. Put an optional body on subsequent lines. Paste
the full block, or use Shift+Enter or Ctrl+J for new lines. In side-by-side
and stacked layouts, start each request on its own line. Blank lines between
requests are optional.

```http
GET /metrics-elasticsearch.stack_monitoring.*/_search
{
  "size": 1,
  "sort": [{"@timestamp": "desc"}]
}

GET /_cluster/health?pretty
```

Click on a character or use the arrow keys to position the cursor. The ▶
marks the active request. The pane title shows its starting line, even when
the header has scrolled out of view. Press **Enter** to send just that request.
For example, click inside `"sort"` to run the search, or anywhere on the
health line to send only the health check. Both stay in the editor.

The mouse wheel scrolls the pane under the pointer. Clicking the response
focuses it for keyboard scrolling. Click the editor to resume editing.
Terminal mode uses one request per prompt.

Open **Settings** to choose a layout. Side by side puts the editor on the
left and the response on the right. Stacked puts the editor above the
response. Terminal appends each request and response above the next prompt.
The second setting swaps Enter and Ctrl+Enter.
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

Use **Ctrl** on macOS too. Some terminal emulators send a plain Enter event
for all Enter combinations. Use Ctrl+J for a new line and F5 to send in
those terminals. When entering a request with a body in a new terminal, check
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

Choose one authentication method per cluster. For basic auth, enter the
username and password directly in the profile. The form masks the password.
Saving writes it in **plain text** to the local JSON file (mode `0600`).
Keep that file private. Existing environment-based credentials still work.
For fields ending in `_env`, enter the name of the environment variable.

| Method | Fields |
| --- | --- |
| Basic | `username` and either `password` or `password_env` |
| API key | `api_key_env` holding the encoded key without the ApiKey prefix |
| Bearer | `bearer_token_env` holding the token without the Bearer prefix |

Use `use_tls: true` for HTTPS. The optional `tls_config` object accepts
`ca_file`, `cert_file`, `key_file`, `server_name` and `insecure_skip_verify`.
For a self-signed certificate, supply a trusted CA file or enable **Allow
insecure** in the cluster form. This toggle enables HTTPS and sets
`tls_config.insecure_skip_verify` to true for this cluster. It disables
certificate and hostname verification. It defaults to off.
A client certificate requires its matching key. `read_only: true` allows only
GET and HEAD, including GET with a search body. Use cluster permissions to enforce access.

The TUI previews the first 1 MiB per response, highlights JSON and displays
plain text for CAT tables. Use the CLI for the full body. History stays in
memory for the session (100 queries and up to 50 recent response pairs with
a 4 MiB target). Switching clusters clears it.

## Releases

Push a version tag from a commit that includes the release workflow.

```sh
git tag -a v1.0.0 -m "Release v1.0.0"
git push origin v1.0.0
```

GitHub Actions runs the tests and publishes binaries for Linux, Windows, and
macOS (`darwin`) on AMD64 and ARM64. Download the matching binary and its
SHA-256 checksum from the release. On Linux and macOS, make the downloaded
binary executable with `chmod +x` before running it.

## Tests

`go test ./...` runs unit tests. Use `make test` with Go 1.27 or newer for
vet, race detection and HTTP integration tests. Integration tests use
Go's in-memory HTTP server and require no Elasticsearch service.
