# Repository Guidelines

## Project Structure

- `main.go` handles CLI arguments, one-shot queries, and TUI startup.
- `internal/tui/` contains the Bubble Tea model, request editor, rendering, and keyboard and mouse handling.
- `internal/elastic/` handles HTTP requests, authentication, TLS, and cluster details. `internal/config/` loads, validates, and saves cluster profiles and settings.
- Tests live alongside the code they exercise. `README.md` documents usage, `config.example.json` shows sample profiles, and `screenshots/` contains README images.

## Build and Development

Use Go 1.26 or newer for development and Go 1.27 or newer for the full integration suite.

- `make build` builds `./esdev`. Run it to launch the cluster picker, or use `go run .` for a quick local check.
- `make install` installs the binary in `~/.local/bin` by default. Override the destination with `BINDIR`.
- `go test ./...` runs unit tests. `make test` runs `go vet` and the unit and integration suites with race detection.

## Coding Style

Run `gofmt` on changed Go files and use its tab indentation. Follow Go naming conventions with short lowercase package names and MixedCaps identifiers. Use descriptive names for new behavior. Keep terminal input and rendering in the TUI package, and share Elasticsearch request logic between the CLI and TUI.

## Testing

Use Go's standard `testing` package and name tests `TestBehavior` in `*_test.go` files. Put HTTP integration tests in `*_integration_test.go` with the `integration && go1.27` build constraint. Use an in-memory `httptest` server so tests run without a live cluster. Add regression tests for changed behavior. The repository has no fixed coverage threshold.

## Commits and Pull Requests

Git history uses informal subjects without a required prefix. Write a short, imperative subject such as `Fix request selection in stacked layout`. In pull requests, summarize the behavior change and list the checks you ran. Link related issues when available and include screenshots for visible TUI changes. Use placeholder credentials in examples and screenshots.
