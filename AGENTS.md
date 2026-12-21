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
scripts/entrypoint.sh  starts Xvfb :99, drops stale pid files, then execs the server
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
- `runCmd` is the single exec helper. It creates `<DataDir>/config.json` if missing, then sets `AGENT_BROWSER_CONFIG=<DataDir>/config.json` and `AGENT_BROWSER_SOCKET_DIR=<DataDir>`, and passes `BROWSERFULL_BROWSER_EXECUTABLE_PATH` as `AGENT_BROWSER_EXECUTABLE_PATH` when set.
- Session metadata is read from `<DataDir>/<session>.{pid,engine,stream,version}` files, not from CLI JSON. The CDP URL comes from `agent-browser get cdp-url --json`, parsed with `gjson` at `data.cdpUrl`.
- `agent-browser` never deletes session files. `Client.Prune` removes every `<session>.*` file whose pid is not alive, keeps `dashboard.*` and `config.json`, and runs once at startup and after each `Close`. There is no periodic sweep yet (issue #3).
- Use `gjson` for all CLI JSON parsing; check `Result.Type` / `IsArray()` instead of unmarshalling into structs.
- `Launch` drops headed mode and logs a line when `DISPLAY` is unset, because Chrome refuses to start without one.
- `Launch` appends one `--extension <path>` per entry in `LaunchOptions.ExtensionPaths`. Each path must be an unpacked extension folder with a `manifest.json`.

## Configuration

Loaded from `BROWSERFULL_*` env vars via `go-envconfig` (`internal/config/config.go`):

- `BROWSERFULL_PORT` — default `8080`
- `BROWSERFULL_DATA_DIR` — default `$HOME/.browserfull` (`os.Expand` in the default tag makes `$HOME` work)
- `BROWSERFULL_ALLOWED_ORIGINS` — comma-separated WebSocket origin hostnames; `*` disables origin checking
- `BROWSERFULL_BROWSER_EXECUTABLE_PATH` — optional browser binary passed to agent-browser
- `BROWSERFULL_DEFAULT_HEADED` — default `false`; per-request `?headed=` overrides it at launch time only
- `BROWSERFULL_DEFAULT_EXTENSIONS` — comma-separated extension folder names under `<DataDir>/extensions/`, loaded into every session. `Validate()` resolves each name at startup, so a typo stops the server instead of breaking connects

`Config.Headed` and `Config.ExtensionPaths` turn the configured defaults plus the request params into the launch values; `ExtensionPaths` logs and skips names that do not resolve.

`main` calls `godotenv.Load()` before flag parsing, so a `.env` file in the working directory is loaded automatically (it is gitignored). `Load()` only reads the environment and does not validate; the CLI then overrides `Port` when `--port` is set and calls `Validate`, so a flag wins over its env var.

## Docker image

- Bundles `agent-browser` (npm) and Fortress (stealth Chromium). Pins live at the top of the Dockerfile: `ARG AGENT_BROWSER_VERSION`, `ARG FORTRESS_VERSION`. The nightly `update.yaml` workflow bumps them. Do not replace either pin with `latest`.
- The Fortress stage downloads the release tarball for the target architecture from `dpkg --print-architecture` (`amd64` maps to `x64`), strips `chrome`, trims locales to `en-US`, and fetches `LICENSE`, `NOTICE` and `LICENSE-BSD-LEGACY` into `/opt/tilion/licenses/`. It is an intermediate stage, so separate layers are fine and apt lists need no cleanup.
- Dockerfile continuations: 4 spaces for chained commands, 8 spaces for arguments nested under one command.
- `BROWSERFULL_BROWSER_EXECUTABLE_PATH=/opt/tilion/tilion` points at the Fortress launcher; `BROWSERFULL_DATA_DIR=/data`.
- The image installs `curl` because the Fortress launcher derives the persona timezone from the egress IP, and `python3` for the `tilion-activate` device flow. `TILION_LICENSE_KEY` is the runtime activation path; never bake a key into the image.
- `HOME=/browserfull` and `XDG_CACHE_HOME=/browserfull/.cache` are owned by the `browser` user, because the launcher writes `~/.tilion` and a fontconfig cache.
- Runs Xvfb on `:99` so `?headed=true` works without a host display; if Xvfb fails to start, the entrypoint unsets `DISPLAY` so launches fall back to headless. `AGENT_BROWSER_ARGS=--test-type` suppresses the infobar from `--no-sandbox`; agent-browser adds `--enable-unsafe-swiftshader` itself for the launcher's SwiftShader path.

## Conventions

- Formatter: `task format` runs `go tool gofumpt -l -w .`; `.golangci.yaml` enables the gofumpt formatter with `group-params: true`. Revive limits: 120 chars per line, 50 statements per function, cyclomatic 12.
- Assign errors before checking them; never use inline `if err := f(); err != nil`.
- Tests use testify. Use `require` for error checks (halt immediately); `assert` is fine for non-critical value checks.
- `revive`'s `exported` rule has every `disable-checks-on-*` option set, so exported doc comments are not enforced. Do not assume a lint failure here.
- Integration test paths: macOS limits Unix socket paths to 103 chars. That test uses `os.MkdirTemp("", "")` and a `time.Now().UnixNano()` session name; do not switch it to `t.TempDir()` or a UUID.

## CI and release

- PRs: lint + `task test` (installs `agent-browser` with npm first) via `.github/workflows/lint-test.yaml`.
- `main`: pushes and the nightly 03:00 UTC run build and push `arranhs/browserfull` tagged `latest`, `develop`, the commit SHA, and `<app-version>-ab<agent-browser>-ft<fortress>` for both amd64 and arm64.
- `update.yaml` runs nightly at 02:00 UTC and bumps the Dockerfile ARGs on `main`: agent-browser, then Fortress from the GitHub release tag. The jobs are chained because each one pushes. A `GITHUB_TOKEN` push does not trigger `main.yaml`, hence the one-hour gap.
- Releases are manual workflow dispatch (`release.yaml`): it creates a tag from commit messages or the default bump, creates the GitHub release, then calls the same Docker build with that tag as `app-version`. `build-push.yaml` uses its `app-version` input, else the commit's exact tag, else `dev-<short sha>`.

## Skills

`skills/browserfull/SKILL.md` tells agents how to use a running Browserfull server (connect URL, sessions, close). It intentionally delegates all browser command knowledge to the `agent-browser` or `browser-use` skill. Keep it in sync with endpoint and behavior changes.
