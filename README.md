# Browserfull

A browser-as-a-service server. Ask it for a session and it starts a real Chromium, then gives you a CDP WebSocket you can drive with any automation tool.

Use it when your automation runs on a server with no desktop, when you want one container to serve several separate browsers, or when you need a browser that looks like a normal one.

## Features

- **One URL per browser.** Hit `ws://host:8080/connect/<name>` and you get a CDP connection. The browser launches on first use.
- **Real Chromium, not a simulated browser.** The image bundles [Fortress](https://github.com/tiliondev/fortress), a stealth Chromium build that corrects the fingerprint inside the engine.
- **Headed when you need it.** Add `?headed=true` to run with a visible window. The image includes a virtual display.
- **Many sessions at once.** Each session name is a separate browser, so one container can serve a whole fleet.
- **Live dashboard.** Open the server root to watch sessions and their pages in real time.

## Quick start

Run the published image:

```bash
docker run --rm -p 8080:8080 arranhs/browserfull
```

Then open <http://localhost:8080> for the dashboard, or connect to:

```
ws://localhost:8080/connect/my-session
```

## Connect a browser

Point any CDP client at `ws://localhost:8080/connect/<session-name>`. The first connection launches the browser; connections with the same name reuse it.

### agent-browser

```bash
agent-browser connect "ws://localhost:8080/connect/my-session"
agent-browser snapshot
```

### Playwright

```js
import { chromium } from "playwright";

const browser = await chromium.connectOverCDP(
  "ws://localhost:8080/connect/my-session",
);
const page = await browser.newPage();
await page.goto("https://example.com");
console.log(await page.title());
```

Puppeteer and any other CDP client work the same way.

> [!TIP]
> Add `?headed=true` to the connect URL to run the browser with a visible window. This needs a display; the Docker image provides one. The choice applies only when the session launches.

## Sessions

A session name can contain letters, numbers, `_`, and `-`. Use a new name for a new browser, or reuse a name to reconnect.

```bash
# List active sessions
curl http://localhost:8080/sessions

# Close one
curl -X DELETE http://localhost:8080/sessions/my-session
```

> [!IMPORTANT]
> Close sessions with `DELETE /sessions/<name>`. Closing your CDP connection, or running `agent-browser close`, does not end the browser on the server.

Each launch uses a fresh temporary profile, so Fortress mints a new machine identity (GPU, screen, timezone, fonts) every time.

Related Fortress environment variables pass straight through:

- `TILION_LICENSE_KEY` activates v3.
- `TILION_SEED` pins one identity for every launch.
- `TILION_TZ` and `TILION_LANG` override the persona derived from the egress IP.
- `TILION_EPHEMERAL=1` stops the identity being saved to the profile.

## Browser engine

The image runs [Fortress](https://github.com/tiliondev/fortress), a stealth Chromium fork. Fortress v3 needs a licence key. Without one it still runs, on the public first-generation engine, and prints one warning.

Pass a key when you start the container:

```bash
docker run --rm -p 8080:8080 -e TILION_LICENSE_KEY=<key> arranhs/browserfull
```

Or use the device flow inside a running container, from an interactive terminal:

```bash
docker exec -it <container> /opt/tilion/tilion-activate
```

The device flow saves the key to `~/.tilion/license.jwt`. That file lives inside the container, so pass `TILION_LICENSE_KEY` or mount `$HOME` (`/browserfull`) if the container is recreated.

Fortress is licensed under the Fortress Source Available License 1.1. The licence and third-party notices ship in the image under `/opt/tilion/licenses/`. Read them before redistributing the image.

## API

| Method   | Path                      | What it does                                       |
| -------- | ------------------------- | -------------------------------------------------- |
| `GET`    | `/connect`                | Connect to a new, randomly named session           |
| `GET`    | `/connect/{sessionName}`  | Connect to a named session, launching it if needed |
| `GET`    | `/sessions`               | List active session names                          |
| `DELETE` | `/sessions/{sessionName}` | Close a session                                    |
| `GET`    | `/health`                 | Health check                                       |

Both connect endpoints accept `?headed=true|false` and `?extensions=name1,name2`.

## Extensions

Sessions can load Chrome extensions. Put each extension **unpacked** in `<data dir>/extensions/<name>/` — the folder that holds `manifest.json` (a `manifest.json` MUST be present):

```
~/.browserfull/extensions/
├── ublock-origin/
└── grammarly/
```

`BROWSERFULL_DEFAULT_EXTENSIONS` loads extensions into every session; `?extensions=name1,name2` adds them for one session. Unknown names are skipped with a log line. Like `?headed`, extensions apply when the session launches.

With Docker, mount the folder:

```bash
docker run --rm -p 8080:8080 -v "$PWD/extensions:/data/extensions" arranhs/browserfull
```

<details>
<summary>Where to get an extension</summary>

Open-source ones (uBlock Origin, for example) ship on GitHub: download a release or clone the repo, and copy the folder that holds `manifest.json`.

For everything else, copy the extension from a Chrome profile that already has it installed:

```bash
# Linux: ~/.config/google-chrome/Default/Extensions
# macOS: ~/Library/Application Support/Google/Chrome/Default/Extensions
cp -r ~/.config/google-chrome/Default/Extensions/<extension-id>/<version> \
  ~/.browserfull/extensions/<name>
```

The extension ID and version are the folder names under `Default/Extensions/`.

If you have a `.crx`, unpack it. `unzip` warns "extra bytes at beginning" and exits 1 because of the CRX header; the files still extract:

```bash
mkdir -p ~/.browserfull/extensions/<name>
unzip -oq extension.crx -d ~/.browserfull/extensions/<name>
```

Either way, check that `<name>/manifest.json` exists. Extensions need a local Chromium-based browser, so they do not work with remote CDP targets or Lightpanda.

</details>

## Configuration

Set these environment variables on the container:

| Variable                              | Default              | What it does                                               |
| ------------------------------------- | -------------------- | ---------------------------------------------------------- |
| `BROWSERFULL_PORT`                    | `8080`               | HTTP listen port                                           |
| `BROWSERFULL_DATA_DIR`                | `$HOME/.browserfull` | Session metadata and agent-browser config                  |
| `BROWSERFULL_ALLOWED_ORIGINS`         | _none_               | Comma-separated WebSocket origin hostnames; `*` allows all |
| `BROWSERFULL_BROWSER_EXECUTABLE_PATH` | _auto_               | Browser binary to launch                                   |
| `BROWSERFULL_DEFAULT_HEADED`          | `false`              | Start sessions with a visible window                       |
| `BROWSERFULL_DEFAULT_EXTENSIONS`      | _none_               | Comma-separated extension names to load in every session   |

The Docker image already sets `BROWSERFULL_DATA_DIR=/data`, `BROWSERFULL_ALLOWED_ORIGINS=*`, and `BROWSERFULL_BROWSER_EXECUTABLE_PATH=/opt/tilion/tilion`, so it works out of the box.

Example with a custom port:

```bash
docker run --rm -p 9090:9090 -e BROWSERFULL_PORT=9090 arranhs/browserfull
```

## How it works

```
Your CDP client ──WS──▶ Browserfull ──WS──▶ agent-browser ──▶ Chromium
```

Browserfull is a thin HTTP and WebSocket layer over `agent-browser`. A connect request launches a browser, then proxies your WebSocket straight through to its CDP endpoint.

## Run from source

You need Go 1.27+, [`agent-browser`](https://agent-browser.dev/) on your `PATH`, and a browser (`agent-browser install` downloads one).

```bash
go run ./cmd/browserfull
```

For development tasks and project structure, see [`AGENTS.md`](AGENTS.md) and the [`Taskfile`](Taskfile.yaml).

## Learn more

- [Agent skill](skills/browserfull/SKILL.md) — how AI agents should use a Browserfull server
- [agent-browser docs](https://agent-browser.dev/) — the browser runner underneath
- [Fortress](https://github.com/tiliondev/fortress) — the bundled stealth Chromium
