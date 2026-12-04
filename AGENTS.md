# AGENTS.md

Boilerplate for starting Go projects. One module (`github.com/ahobsonsayers/browserfull`) with four packages: `cmd/browserfull` (urfave/cli/v3 cli), `server` (chi + oapi-codegen API), `frontend` (React app embedded into the binary), `worker` (deletable example). Each of `frontend/`, `worker/` and `server/` can be removed; the README has the exact deletion steps.

## Commands

- `task install` — `go mod download`. The frontend installs separately with `task fe:install` (`bun install`); no task installs for you.
- `task format` — gofumpt. The frontend formats separately with `task fe:format` (`bunx vp fmt`).
- `task lint` — golangci-lint `--fix`. The frontend lints separately with `task fe:lint` (`bunx vp check --fix`).
- `task lint:ci` — golangci-lint without fixes, and the frontend's `task fe:lint:ci` (`bunx vp check`) does the same. CI runs these, so unformatted or unlinted code fails there instead of being rewritten.
- `task test` — `go test ./...`; one test: `go test ./server -run TestHealth`; `task test:clean` clears the test cache first.
- `task generate` (alias `gen`) — regenerates `server/server.gen.go`.
- `task build` — writes `./bin/browserfull`; it depends on `fe:build`, so the binary embeds the current `frontend/dist`.
- `task run -- greet`, `task run:server`, `task run:worker -- --period 200ms`, `task docker:build`, `task docker:run`.
- `task fe:dev` — Vite on :5173, proxying `/api` to :8080; run `task run:server` alongside it.

## API server

- Routes mount under `/api`, so the schema path `/health` is `GET /api/health`. `server/middleware.go` sets `spec.Servers` to `/api` before request validation (oapi-codegen issue 1123); validation rejects every request without it.
- Adding an endpoint: edit `schema/openapi.yaml` → `task generate` → implement the method on `Server` in `server/server.go`. It is a strict server, so every generated operation must be implemented.
- Never edit `server/server.gen.go` (marked `linguist-generated` in `.gitattributes`); call `GetSpec()`, not deprecated `GetSwagger()`.
- `task generate` must run from the repo root: oapi-codegen resolves `output` against the process cwd, and `-o` is ignored when the config sets `output`.
- The SPA catch-all `router.Handle("/*", …)` is registered last, so any new non-API route must go before it.

## Frontend

- Tasks live in `frontend/Taskfile.yaml`, included as `fe:` with `dir: ./frontend`. `frontend/package.json` has no `scripts`: the Taskfile calls `bunx vp …` directly.
- Toolchain is Vite+ (`vite-plus`): `vp check` = Oxfmt format check + Oxlint + type check, `vp build` = Vite/Rolldown. `fe:build` also runs `bunx tsc`, because `vp build` alone does not type check.
- `frontend/dist/.gitkeep` is committed because `//go:embed all:dist` needs the directory to exist; the build output is gitignored.

## Toolchain quirks

- golangci-lint, oapi-codegen and gofumpt are `tool` directives in go.mod — run them with `go tool <name>`, never `go install`.
- `go get -u ./...` does not bump the golangci-lint tool; use `go get github.com/golangci/golangci-lint/v2@latest` plus `go mod tidy`.
- Go version is pinned in three places — bump together: go.mod `go`, Dockerfile `FROM golang:X`, `.golangci.yaml` `run.go`. CI reads `go-version-file: go.mod`.
- Lint config is strict (revive and gocritic enable-all): line length 120, function length 50 statements, cyclomatic 12, unused method receivers must be nameless (`func (Server) GetHealth(...)`), `//nolint` takes no space after the slashes, tests use `require` for errors and `assert` only for plain value checks (testifylint).
- `go tool golangci-lint` may fail to link with cgo on new Xcode SDKs; `CGO_ENABLED=0 go tool golangci-lint run ./...` bypasses it. CI is unaffected.
- `go test ./...` also walks the one Go package inside `frontend/node_modules` after a bun install — harmless, it just prints as `[no test files]`.

## Worker example

- The command is `work` (`task run:worker -- --period 200ms`); replace `(*Worker).Process` with real work.
- `Stop()` only cancels after `Start` stored `w.cancel`, and `WaitUntilStopped()` returns immediately while the WaitGroup counter is 0, so neither proves the worker started. `runWorker` avoids both: it uses `signal.NotifyContext` and blocks on `w.Start(ctx)`, so a signal cancels the context and `Start` returns.
- `worker/` is a deletable example: delete it and the `work` command in `cmd/browserfull/main.go`.

## Docker and CI

- Final image is `gcr.io/distroless/static-debian13:nonroot` with `USER nonroot:nonroot`, so `{{.Config.User}}` is the string `nonroot:nonroot`, not a numeric UID. Keep it non-root.
- `compose.yaml` runs `arranhs/browserfull:latest` and binds `127.0.0.1:8080`.
- Workflows: `pull-request.yaml` on PRs, `main.yaml` on main (lint-test, then build-push with `develop` + sha tags), `release.yaml` (tag + release, then build-push with `latest` + the new tag). `lint-test.yaml` has three jobs: `lint` (`task lint:ci`), `test` (`task test`), `frontend` (`task fe:lint:ci` then `task fe:build`).
- `.github/dependabot.yaml` covers two ecosystems (gomod, github-actions), weekly, one grouped PR each.

## How this repo is used

- New projects rename `browserfull` throughout; the README First steps use `git grep` + `sed`.
- Downstream repos pull updates by squash merging a `boilerplate` remote with `--allow-unrelated-histories` (README "Update a project with the latest boilerplate changes"). Taking the boilerplate `go.mod` wholesale loses project dependencies — merge it instead.
- `docs/superpowers/`, `scratch/` and `bin/` are gitignored, so specs and plans written to `docs/superpowers/` are not tracked.
