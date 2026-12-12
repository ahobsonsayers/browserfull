# Browserfull — Agent Guidance

A Go HTTP server (chi) that launches browser sessions through the `agent-browser` CLI and proxies their CDP WebSocket. It also reverse-proxies the agent-browser dashboard on the same port.

## Documentation maintenance

For any code or config change, review `README.md` and this file and update them if needed. Endpoint or behavior changes also require updating `skills/browserfull/` (and its references).

## Commands (Taskfile first)

Use `task <task>` for common operations. Tools are declared in the `go.mod` `tool` directive, so always invoke them as `go tool <tool>` — never install them globally.

- `task run` — run the server (`go run ./cmd/browserfull`)
- `task test` / `task test:clean` — run tests (clean clears the cache first)
- `task lint` — `golangci-lint run --fix ./...`
- `task format` — `gofumpt -l -w .`
- `task generate` (`task gen`) — regenerate `server/server.gen.go` from `openapi.yaml`
- `task build` — binary to `./bin/browserfull`; `task build:docker` / `task run:docker`

`task test` is not hermetic: `TestAgentBrowserLaunch` and `TestListSessions` launch real browsers, so `agent-browser` and a browser must be on `$PATH`. They are slow. For a focused run (no task exists): `go test ./internal/proxy -run TestNewUpgrader`.

## Architecture

```
cmd/browserfull/       urfave/cli/v3 CLI; the root command loads config and calls server.Start
server/                generated strict server + handlers (connect.go, sessions.go, health.go)
server/server.go       Server holds agentbrowser client + config; ServerOverrides adds raw-ResponseWriter handlers
server/server.gen.go   GENERATED from openapi.yaml — never edit by hand
server/serve.go        newRouter builds the chi tree; Start launches the dashboard and serves until the context is cancelled
server/middleware.go   OpenAPI request validation + httplog request logger (includes the recoverer)
internal/agentbrowser  thin wrapper over the agent-browser CLI (launch, close, list, session metadata, dashboard)
internal/config        env config + validation
internal/proxy         CDP WebSocket proxy; dashboard HTTP reverse proxy
scripts/entrypoint.sh  starts Xvfb :99 in the Docker image, then execs the server
```

## HTTP API and codegen

- `openapi.yaml` is the source of truth. Edit it, then run `task generate`; do not hand-edit `server/server.gen.go`.
- A normal endpoint is a method on `Server` named after the generated `operationId`. A WebSocket endpoint must be overridden on `ServerOverrides`, because it needs the raw `http.ResponseWriter`.
- WebSocket upgrades only work over HTTP GET (RFC 6455). Keep `/connect` routes declared as `get`; a POST yields 405 before the handler runs.
- `sessionName` must match `^[a-zA-Z0-9_-]+$`. This is enforced by the OpenAPI validation middleware, not by handler code.
- Both `/connect` endpoints take `?extensions=name1,name2`, loaded in addition to `BROWSERFULL_DEFAULT_EXTENSIONS`. Names resolve only against `<DataDir>/extensions/`, so a client cannot point the browser at an arbitrary path; unknown names are logged and skipped. Extensions are launch-time only.
- Use `server.GetSpec()`; `GetSwagger()` is deprecated.
- The API routes are registered before the dashboard proxy, but `/api/*`, `/_next/*`, and `/favicon*` are reserved for the dashboard. `TestNoPathCollisionWithDashboard` fails if an API path uses those prefixes.

## Dashboard proxy

The agent-browser dashboard binds to loopback on port 4848 (hardcoded as the proxy target in `internal/proxy/dashboard.go`, not configurable). Browserfull serves it on the main port for `/`, `/_next/*`, `/api/*`, and `/favicon.ico`; every other path 404s. Requests are rewritten to the loopback origin because the dashboard rejects non-loopback Host, Origin and Referer without a token.

## `internal/agentbrowser`

- `New` calls `exec.LookPath("agent-browser")`; the server will not start without the CLI on `$PATH`.
- `runCmd` is the single exec helper. It creates `<DataDir>/config.json` if missing, then sets `AGENT_BROWSER_CONFIG=<DataDir>/config.json` and `AGENT_BROWSER_SOCKET_DIR=<DataDir>`.
- Session metadata is read from `<DataDir>/<session>.{pid,engine,stream,version}` files, not from CLI JSON. The CDP URL comes from `agent-browser get cdp-url --json`, parsed with `gjson` at `data.cdpUrl`.
- Use `gjson` for all CLI JSON parsing; check `Result.Type` / `IsArray()` instead of unmarshalling into structs.
- `Launch` drops headed mode and logs a line when `DISPLAY` is unset, because Chrome refuses to start without one.
- `Launch` appends one `--extension <path>` per entry in `LaunchOptions.ExtensionPaths`. Each path must be an unpacked extension folder with a `manifest.json`.
- `Launch` appends `--profile <path>` when `LaunchOptions.ProfilePath` is set. Without it agent-browser uses a fresh temporary profile per launch.

## Configuration

Loaded from `BROWSERFULL_*` env vars via `go-envconfig` (`internal/config/config.go`):

- `BROWSERFULL_PORT` — default `8080`
- `BROWSERFULL_DATA_DIR` — default `$HOME/.browserfull` (`os.Expand` in the default tag makes `$HOME` work)
- `BROWSERFULL_ALLOWED_ORIGINS` — comma-separated WebSocket origin hostnames; `*` disables origin checking
- `BROWSERFULL_BROWSER_EXECUTABLE_PATH` — optional browser binary passed to agent-browser
- `BROWSERFULL_DEFAULT_HEADED` — default `false`; per-request `?headed=` overrides it at launch time only
- `BROWSERFULL_DEFAULT_EXTENSIONS` — comma-separated extension folder names under `<DataDir>/extensions/`, loaded into every session. `Validate()` resolves each name at startup, so a typo stops the server instead of breaking connects
- `BROWSERFULL_PERSIST_PROFILES` — default `false`; when true each session gets `<DataDir>/profiles/<session>` as its browser profile, so cookies and logins survive a close

`Config.Headed`, `Config.ExtensionPaths` and `Config.ProfilePath` turn the configured defaults plus request params into the launch values; `ExtensionPaths` logs and skips names that do not resolve.

`main` calls `godotenv.Load()` before flag parsing, so a `.env` file in the working directory is loaded automatically (it is gitignored). `Load()` only reads the environment and does not validate; the CLI then overrides `Port` when `--port` is set and calls `Validate`, so a flag wins over its env var.

## Docker image

- Bundles `agent-browser` (npm) and clearcote (open-source stealth Chromium). Both are pinned by the top-of-file `ARG AGENT_BROWSER_VERSION` / `ARG CLEARCOTE_VERSION`; the nightly `update.yaml` workflow bumps them. Never use `latest` or a floating tag.
- `BROWSERFULL_BROWSER_EXECUTABLE_PATH=/opt/clearcote/chrome` makes clearcote the default browser; `BROWSERFULL_DATA_DIR=/data`.
- Runs Xvfb on `:99` so `?headed=true` works without a host display; if Xvfb fails to start, the entrypoint unsets `DISPLAY` so launches fall back to headless. `AGENT_BROWSER_ARGS=--test-type` suppresses the infobar that `--no-sandbox` raises in a headed window.

## Conventions

- Formatter: `gofumpt` with `extra-rules: true`. Line limit 120 chars; functions limited to 50 statements.
- Assign errors before checking them; never use inline `if err := f(); err != nil`.
- Tests use testify. Use `require` for error checks (halt immediately); `assert` is fine for non-critical value checks.
- `revive`'s `exported` rule has every `disable-checks-on-*` option set, so exported doc comments are not enforced. Do not assume a lint failure here.
- Integration test paths: macOS limits Unix socket paths to 103 chars. That test uses `os.MkdirTemp("", "")` and a `time.Now().UnixNano()` session name; do not switch it to `t.TempDir()` or a UUID.

## CI and release

- PRs: lint + `task test` (installs `agent-browser` with npm first) via `.github/workflows/lint-test.yaml`.
- `main`: pushes and the nightly 03:00 UTC run build and push `arranhs/browserfull` tagged `latest`, `develop`, the commit SHA, and `<app-version>-ab<agent-browser>-cc<clearcote>`. The build passes `skip-arm-build: true` because clearcote publishes amd64-only images, so the arm64 leg fails with `no match for platform in manifest`; drop the flag once clearcote ships arm64.
- `update.yaml` runs nightly at 02:00 UTC and bumps both Dockerfile ARGs on `main`. A `GITHUB_TOKEN` push does not trigger `main.yaml`, hence the one-hour gap.
- Releases are manual workflow dispatch: tag + GitHub release, then the same Docker build. App version is the release input, else the commit's exact tag, else `dev-<short sha>`.

## Skills

`skills/browserfull/SKILL.md` tells agents how to use a running Browserfull server (connect URL, sessions, close). It intentionally delegates all browser command knowledge to the `agent-browser` or `browser-use` skill. Keep it in sync with endpoint and behavior changes.
