# Narthex — Lightweight App Launcher

[中文文档](docs/README.zh-CN.md) · [Agent Guide](docs/agents/)

After entering a username and password, launch and stop your local apps (**ComfyUI servers**, **opencode web**, **mdBook docs**, **GitVelo web**, **VS Code/VSCodium web**, **DeepSeek Harness web**) from the web and jump straight to their web UIs. The same dashboard is available as a **Wails v3 desktop/mobile client**: the desktop app sets up and hosts the service locally, while phones (which never host a service) log in to a Narthex server over the LAN. Each app type has at most one card, identified by its type: live status, memory usage, one-click start/stop, configurable icon and background. The UI is a minimalist glassmorphism design (translucent panels over a background image) and adapts to any screen size.

## Features

- **Super lightweight**: single static binary with the frontend and assets embedded via `go:embed`; ~10 MB idle memory; zero server dependencies except `golang.org/x/crypto` (the optional Wails client lives in a separate Go module)
- **Native client (Wails v3)**: desktop (macOS/Linux/Windows) and mobile (iOS/Android). Desktop sets up/hosts the local service (port, LAN, credentials, optional autostart) and can also log in to other servers; mobile is login-only. The dashboard runs inside the client while API calls are proxied to the selected server; card "Open" uses a one-time hand-off so the system browser receives a session without exposing credentials
- **Card management**: editable icons (38 Lucide icons) and backgrounds (8 free photos); one card per built-in app type (`comfyui` / `opencode` / `mdbook` / `gitvelo` / `vscode` / `vscodium` / `deepseek`), plus any number of **custom** cards; no paths involved (except the mdBook card, which points at a book project directory, and custom cards, which carry their own program/command)
- **Built-in presets**: built-in cards run through the same launch pipeline as custom cards, but their program/command/port/proxy configuration is a **read-only preset** (shown in the detail popup). The edit modal only shows what those cards allow — name, icon, background, the proxy/gateway settings those kinds already supported, and the update command; install actions are custom-only. The API rejects attempts to change locked launch fields
- **One-click update**: every card can store an update command (default `brew upgrade `), shown in the detail popup and runnable with one click. Updating a running card asks for confirmation; output goes to `logs/<cardID>-update.log`
- **App detection**: the installed apps are detected at startup; **apps that are not installed are not shown** — no add entry, no create/start
  - `comfyui` cards start a **ComfyUI server** (`python main.py --port <n> --listen 0.0.0.0`); the code directory and interpreter are resolved from ComfyUI Desktop's install records (`installations.json`, overridable via `NARTHEX_COMFY_DESKTOP_DIR`). The server mirrors the desktop app's storage: the shared model paths config (`--extra-model-paths-config`, so models downloaded by the desktop app are visible without re-downloading), the shared or per-install input/output directories, and the instance's extra launch args (e.g. `--enable-manager`) are passed through. The port is picked from a configurable range (default 4100–4299) and the server listens on `0.0.0.0` for **LAN access** — the "Open" button is `http://127.0.0.1:<port>/` locally and `http://<dashboard host>:<port>/` from other devices
  - `opencode` cards start the **opencode web UI** (`opencode serve --port <n> --hostname 0.0.0.0`; opencode v2 removed the `web` subcommand, so v1 CLIs are still launched as `opencode web --port <n> --hostname 0.0.0.0`) — AI coding in the browser. The port is picked from a configurable range (default 4300–4499) and the server listens on `0.0.0.0` for **LAN access**. Because the server binds a non-loopback address, a **random password is generated once and persisted** (`OPENCODE_SERVER_PASSWORD`, username `opencode`); the **username, password and direct API address are shown in the card detail popup and can be copied by clicking**, and printed on first serve startup. Browsers never talk to opencode directly: the **"Open" URL points at a narthex gateway** (a fixed port, `opencode.gatewayPort` default 4399, gated by your narthex session; a free port is used when it is occupied) that injects the basic-auth credentials server-side — no native auth prompt, and no blank page from opencode's `crossorigin` asset bug. The gateway listener stays bound for the **whole serve lifetime**, so a stale opencode tab always gets a response (login redirect, or a localized "opencode is not running" page that returns you to the dashboard) instead of a connection-refused blank page; it only proxies while the opencode card is running. The card's **"API" row** is the direct `http://<host>:<port>/` endpoint (same password), so remote clients such as `opencode attach http://<host>:<port> --password <pw>` or the SDK keep working. Starting the card does **not open a browser on the host** — use the "Open" button
  - `mdbook` cards serve an **mdBook documentation project** (`mdbook serve --port <n> --hostname 0.0.0.0`); the kind appears only when the **`mdbook` CLI is installed and `mdbook.dirs` is configured**. Picking the kind lists the books found one level deep under each configured directory (a book is a directory containing `book.toml`); a new book can be created there too (`mdbook init`). The chosen project directory is stored on the card. The book is **proxied same-origin under `/mdbook/`** on the dashboard listener (gated by your narthex session), so it is reachable through the same host, port and reverse proxy/tunnel as the dashboard — no extra port to expose
  - `gitvelo` cards start the **GitVelo web service** (`gitvelo serve --no-auth --host 127.0.0.1 --port <n>`) — a Git client in the browser. The kind appears when the **`gitvelo` CLI** is installed. By default the server runs with its own login disabled on loopback and the **"Open" URL points at the narthex gateway** (`gitvelo.gatewayPort`, default 26101, session-gated; a free port is used when it is occupied), so opening the card needs **no GitVelo account** and no unauthenticated port is exposed. The card's **reverse-proxy toggle** switches to direct mode: the server then binds `gitvelo.hostname` (default `0.0.0.0`) with its own login and opens on its own port. Because the toggle changes the spawn arguments, it can only be switched while the card is **stopped**. In direct mode, sign in with your GitVelo web account (GitVelo prints a generated initial password to `logs/<cardID>.log` on first start if none is configured)
  - `vscode` cards start the **VS Code web server** (`code serve-web --host 0.0.0.0 --port <n> --server-data-dir <dir>`). The kind appears when the **`code` CLI** is installed. Because the server binds a non-loopback address, a **random connection token is generated once and persisted** (`vscode.connectionToken`); the token is shown in the card detail popup and copied by clicking, and the "Open" URL carries it (`?tkn=`) so the browser authenticates on first load. No folder is selected up front — the browser lets you pick a folder from the server's filesystem
  - `vscodium` cards start the **VSCodium web server** (`codium serve-web --host 0.0.0.0 --port <n> --server-data-dir <dir>`), an independent kind from VS Code so both can run at the same time. The kind appears when the **`codium` CLI** is installed; its token is generated and persisted separately (`vscodium.connectionToken`), and its "Open" URL carries it the same way. `--server-data-dir` pins **server-side** data; to make settings survive different browsers, private windows or Safari's storage eviction, put them in the **server-side Machine settings** — set `vscode.machineSettingsFile`/`vscodium.machineSettingsFile` to a JSON seed file (its missing keys are filled into `<server-data-dir>/data/Machine/settings.json`; existing keys win) and/or use **Preferences → Open Remote Settings**. Note: browser *user* settings are **not** stored server-side and can be evicted (see the FAQ)
  - `deepseek` cards start the **DeepSeek Harness web UI** (`dsh --profile web --patch <config>/logs/dsh-web.patch.yml --host 127.0.0.1 --port <n> --no-open`) — a plugin-based AI agent in the browser. The kind appears when the **`dsh` CLI** is on PATH or the **DeepSeek Harness desktop app** is installed by the Homebrew cask (the app's bundled CLI is used automatically). dsh rejects wildcard binds, so the server always listens on loopback behind the **narthex gateway** (`deepseek.gatewayPort`, default 26102, session-gated; a free port is used when it is occupied). The overlay pins the **in-app directory browser** for workspace selection (the adaptive picker would otherwise open an OS-native chooser on the host display, which a browser session cannot reach). dsh requires a random per-process launch token; the gateway reads it from the card log and injects it server-side, so the "Open" button never shows the app's login page and the token never reaches the browser. The gateway listener stays bound for the whole serve lifetime, so a stale tab gets a login redirect or the localized "DeepSeek Harness is not running" page instead of a blank connection error
  - **`custom` cards** launch any local program. The add-card flow asks for the program path (absolute/`~/` or a bare name looked up on PATH and `custom.pathDirs`), a launch command (arguments mode or a full `/bin/sh` command), an optional working directory, and a port mode (`auto`, `fixed`, or `none`). `{port}`/`{host}` placeholders and `PORT`/`NARTHEX_HOST` env vars are provided. A custom card can be opened directly, proxied same-origin at `/custom/<id>/`, or served on a dedicated gateway port (root-absolute apps need the gateway mode). **Path mode shares the Narthex origin** and therefore can access the dashboard session/API — only use it for trusted apps. Each custom card can also enable an install command (default `brew install `), run manually or automatically when the program is missing at start; install output is written to `logs/<cardID>-install.log`
  - `comfyui` is detected in `/Applications` and `~/Applications` (overridable via `NARTHEX_COMFY_APP_DIR`); `opencode` is detected by the `opencode` CLI on PATH (overridable via `NARTHEX_OPENCODE_BIN`); `mdbook` by the `mdbook` CLI (overridable via `NARTHEX_MDBOOK_BIN`); `gitvelo` by the `gitvelo` CLI (overridable via `NARTHEX_GITVELO_BIN`); VS Code by the `code` CLI (overridable via `NARTHEX_VSCODE_BIN`); VSCodium by the `codium` CLI (overridable via `NARTHEX_VSCODIUM_BIN`); DeepSeek Harness by the `dsh` CLI (overridable via `NARTHEX_DEEPSEEK_BIN`) or the cask-installed `DeepSeek Harness.app` (bundle overridable via `NARTHEX_DEEPSEEK_APP_DIR`)
- **Instance management**: instance processes are managed by narthex (own process group, whole-tree termination); status dot + health check (TCP) + memory (RSS) + uptime; instances re-associate after a narthex restart
- **Password change**: `narthex passwd` resets the password and rotates the session key, invalidating every session at once
- **Account management**: the username (default `narthex`) and password can be changed on the top-bar "Account" page or via `reset-auth`; the username is stored **encrypted (AES-256-GCM)** in the config, and only the argon2id hash of the password is ever stored
- **Trilingual UI**: en (default) / Simplified Chinese / Traditional Chinese; switch via a startup flag or an in-page dropdown, CLI prompts included
- **Security**: argon2id password hashing, HMAC-signed session cookies (30 days by default, configurable via `sessionTTLHours`), login rate limiting (5/min, reset on success); listens on `0.0.0.0` by default for external access
- **Responsive**: adaptive card grid; single column with larger touch targets on mobile

## Requirements

- Go ≥ 1.26 (build only)
- The apps you manage must be installed locally:
- `comfyui` cards need **ComfyUI Desktop** (`/Applications/Comfy Desktop.app` or a user-level install, overridable via `NARTHEX_COMFY_APP_DIR`) with at least one **installed ComfyUI instance** (`installations.json`; the support dir is overridable via `NARTHEX_COMFY_DESKTOP_DIR`)
- `opencode` cards need the **opencode CLI** on PATH (overridable via `NARTHEX_OPENCODE_BIN`)
- `mdbook` cards need the **mdbook CLI** on PATH (overridable via `NARTHEX_MDBOOK_BIN`) **and** at least one directory configured in `mdbook.dirs`
- `gitvelo` cards need the **`gitvelo` CLI** on PATH (overridable via `NARTHEX_GITVELO_BIN`)
- `vscode` cards need the **VS Code (`code`) CLI** on PATH (overridable via `NARTHEX_VSCODE_BIN`)
- `vscodium` cards need the **VSCodium (`codium`) CLI** on PATH (overridable via `NARTHEX_VSCODIUM_BIN`)
- `deepseek` cards need the **DeepSeek Harness `dsh` CLI** on PATH, or the **DeepSeek Harness** desktop app (`brew install --cask deepseek-harness`; the bundled CLI is detected automatically, bundle overridable via `NARTHEX_DEEPSEEK_APP_DIR`)
- macOS or Linux (memory: `ps` on macOS, `/proc/<pid>/status` on Linux)
- Optional native client: Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`), Go ≥ 1.26; iOS builds need Xcode, Android builds need a JDK + Android SDK/NDK, Linux builds need the GTK/WebKit development packages required by Wails

## Installation

**Homebrew (macOS)** — prebuilt arm64/amd64 binaries; no Go toolchain needed, upgrades via `brew upgrade`:

```bash
brew install chdaliu/tap/narthex  # taps chdaliu/tap automatically
```

> Tap repository: [github.com/chdaliu/homebrew-tap](https://github.com/chdaliu/homebrew-tap); the master `Formula/narthex.rb` lives in this repo's [Formula/](Formula/) and is synced there after each release. After a `brew upgrade`, re-run `narthex autostart install` — the launchd job points at the old Cellar path (see [Auto-start](#auto-start)).

**Build from source**:

```bash
make build            # builds build/narthex
./build/narthex serve   # starts the dashboard at http://127.0.0.1:9090
```

**No manual setup needed on first run**: when no config is found, `serve` creates one automatically with a **random password** (printed to the terminal); the username defaults to `narthex`. You can also initialize manually:

```bash
./build/narthex setup   # sets the password interactively, writes ~/.config/narthex/config.json
./build/narthex serve   # starts the dashboard at http://127.0.0.1:9090
```

Open `http://127.0.0.1:9090` in a browser and enter the username (`narthex`) and password.

### setup flags

| Flag | Description |
|---|---|
| `--config <path>` | Config file path (default `~/.config/narthex/config.json`) |
| `--password <pw>` | Set the password non-interactively |
| `--random` | Generate a random password and print it |
| `--force` | Overwrite an existing config |
| `--username <name>` | Login username (default `narthex`), stored encrypted in the config |

### serve flags

| Flag | Description |
|---|---|
| `--config <path>` | Config file path |
| `--port <n>` | Override the configured listen port |
| `--hostname <h>` | Override the listen address (`0.0.0.0` for LAN access) |
| `--lang <lang>` | Language for this run: `en` (default) / `zh-CN` / `zh-TW`, overrides the config value |

At startup the detected apps are printed, e.g. `detected apps: ComfyUI, opencode, MdBook, GitVelo, VS Code, VSCodium, DeepSeek Harness`; apps that are not installed never appear in the UI.

> To keep it running: use `narthex autostart install` (macOS launchd) — see [Auto-start](#auto-start). On Linux use systemd or `nohup ./build/narthex serve &`.
> Starting twice: if a narthex is already listening on the port, serve prints "already running" and exits cleanly instead of failing.

### Language switching

- **Startup flag**: `narthex serve --lang zh-TW` (all subcommands accept `--lang`; `setup` writes the chosen language into the config)
- **In-page switcher**: the dropdown on the right of the top bar (English / 简体中文 / 繁體中文) applies instantly and persists to the config, no refresh needed
- Default is **en**; CLI prompts (setup/passwd/serve) are localized the same way

### Changing the account (username / password)

```bash
./build/narthex passwd           # prompts for the new password
./build/narthex passwd --random  # generates and prints a random password
./build/narthex reset-auth --username myname --password newpass  # reset username and password in one go
```

Changing the password also **rotates `sessionSecret`**, so every logged-in session is invalidated immediately; restart `narthex serve` for it to take effect.

The login username and password can also be changed on the dedicated top-bar "Account" page (current password required). Any account change rotates the session key and **re-encrypts** the stored username with the new key.

## Desktop and mobile client (Wails v3)

The native client lives in [`client/`](client/) as a **separate Go module** (so the server binary keeps its minimal dependency set). It reuses the exact dashboard UI from `web/`, serves it through the Wails asset server, and proxies `/api/*`, `/uploads/*` and same-origin app paths to the selected Narthex server. The session cookie is held by the client's Go cookie jar, never by the webview.

- **Desktop** (macOS/Linux): **sets up and hosts the Narthex service** on this computer — choose port, LAN access, dashboard username/password and optional start-at-login, then start/stop/restart it. The same desktop app can also **log in to other servers**. Windows builds are login-only because the server manages processes with Unix process groups.
- **Mobile** (iOS/Android): **login-only, never hosts a service**. It logs in to a Narthex server running on a desktop and then manages that server's apps with the full dashboard.
- **Profiles**: add any number of servers, switch without restarting, use a self-signed HTTPS certificate if needed. Adding a server opens a login form; a saved session skips it.
- **Open with a real browser**: the client asks the server for a one-time `/api/launch` ticket and opens the claim URL in the system browser. The browser gets a short-lived session cookie and is redirected to the running app, so gateway-protected apps (opencode, GitVelo, DeepSeek Harness) open without a second login and the dashboard password is never placed in a URL.
- **Sessions at rest**: cookies are stored per profile in `<config>/client-sessions.json`, encrypted with a random key in `<config>/client.key` (mode 0600).
- **First run**: the desktop client shows the setup flow instead of silently creating a random service. "Set up local service" configures the server (port, LAN, credentials, optional autostart) and shows the generated password once; "Add a server" logs in to an existing Narthex server. If a `narthex serve` is already listening on the configured port, the client detects it and asks for its password instead of starting a second manager.
- **Start at login**: on macOS the manager installs a launchd job that runs the same client binary in headless `serve` mode, so the service keeps running (and LAN clients can connect) after the window is closed. The embedded in-window service is used when autostart is off. On Linux there is no autostart integration yet: run `client/bin/Narthex serve --config ~/.config/narthex/config.json` under systemd, or keep the client open.
- **Connection manager**: open it any time from the server button in the bottom-left corner (or from a fresh launch with no active profile).

Build the client (requires the **Wails v3 CLI** and Go ≥ 1.26; install it with `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`):

```bash
make client          # -> client/bin/Narthex (host platform)
make client-test     # client module tests (proxy, sessions, e2e hand-off)
```

Mobile builds use the Wails v3 task scaffolding:

```bash
cd client
wails3 task ios:run       # iOS simulator (Xcode required)
wails3 task ios:package   # simulator .app; see client/build/ios/Taskfile.yml for device builds
wails3 task android:run   # Android (JDK + Android SDK/NDK required)
```

The client binary doubles as the service launcher: `client/bin/Narthex serve --config ~/.config/narthex/config.json` runs the Narthex server headlessly (this is exactly what the macOS autostart job executes).

The client stores its profiles in `~/.config/narthex/client.json` (or `$XDG_CONFIG_HOME/narthex/client.json`); mobile builds use the app private storage instead. Remote servers must be reachable over the network; bind Narthex with `--hostname 0.0.0.0` (the default) and allow the dashboard port through the firewall.

## Auto-start

`narthex autostart` installs a macOS launchd job so narthex starts automatically — no hand-edited plist required:

```bash
narthex autostart install                # serve at login (user-level LaunchAgent)
narthex autostart status                 # show the install state
narthex autostart uninstall              # remove the job
```

The job points at the current binary (`os.Executable()`), so reinstall after you move or rebuild the binary. Flags: `--config <path>` (default `~/.config/narthex/config.json`) and `--lang`. Logs go to `~/.config/narthex/serve.log`.

The **Settings** modal in the dashboard also has a "Start at login" switch for the user-level serve job (one click, no terminal).

**Homebrew services alternative**: when narthex was installed via the tap, `brew services start narthex` is an equivalent auto-start mechanism. The two must not run at once — narthex detects the brew job (the `homebrew.mxcl.narthex` plist in `~/Library/LaunchAgents` or `/Library/LaunchDaemons`) and yields: the dashboard's start-at-login switch disables itself with a hint, `narthex autostart install` refuses with an error, and `POST /api/autostart` install returns 409. Uninstalling the built-in job stays allowed for cleanup. To switch back to the built-in autostart, run `brew services stop narthex` first. Under this launch method serve runs with launchd's minimal `PATH` (`/usr/bin:/bin:/usr/sbin:/sbin`); CLI detection still works because it falls back to the well-known Homebrew bin directories (`/opt/homebrew/bin`, `/usr/local/bin`).

> Linux note: `narthex autostart` returns a "macOS only" message; use systemd or `nohup` instead.

## Usage

1. **Add a card**: click "Add card" → choose the app (**ComfyUI** / **opencode** / **MdBook** / **GitVelo** / **VS Code** / **VSCodium** / **DeepSeek Harness** / **Custom**) → set the name/icon/background → create. All app types are listed; the ones that cannot be added are greyed out with the reason (not installed, ComfyUI Desktop without a managed instance, mdbook without a configured book directory, or a built-in type that already has a card). **Custom** can be added any number of times; it first asks for the program/command/port/proxy/install config. No paths, no search for built-in apps — the app bundle is auto-detected at start time (the **MdBook** kind first asks you to pick one of the books found under `mdbook.dirs`, or create a new one there; that directory is stored on the card)
2. **Start/stop**: click "Start" or "Stop" on a card; starting instances show "Starting…" and become a green status dot with memory usage and uptime once ready
3. **Open**: click "Open" to open the web UI in a new tab. **ComfyUI**, **VS Code** and **VSCodium** open `http://<host>:<port>/` directly (the VS Code/VSCodium links carry their connection token as `?tkn=` so the browser authenticates automatically); **opencode**, **GitVelo** (with the proxy on) and **DeepSeek Harness** go through their narthex gateway so they open with no additional prompt; **mdBook** opens the same-origin `/mdbook/` path on the dashboard (no extra port, works through a single-port reverse proxy/tunnel) — its card's edit modal has a **reverse-proxy toggle** that switches the "Open" URL to the app's own direct port instead (GitVelo's toggle changes how the server is spawned, so it can only be flipped while the card is stopped). ComfyUI/VS Code/VSCodium listen on `0.0.0.0`, so other devices reach them through the same hostname as the dashboard. If an **internal network address** is configured in Settings, their jump address uses it instead (see [Configuration](#configuration)).
4. **Card details**: clicking a card opens a detail popup showing whatever it has — status, type, uptime, memory, port, directory and URL, plus the credentials: the **opencode card** shows the web login username, password and direct API address (username `opencode`), and the **VS Code / VSCodium cards** show their connection tokens; click any credential row to copy it. Credentials, edit and delete are not shown on the card face — the popup carries the **Edit** and **Delete** actions.
5. **Edit**: change the name, icon or background from the card detail popup; the **opencode, GitVelo and DeepSeek Harness cards** also edit their **gateway port** (the fixed local port behind the "Open" address — a free port is used while it is occupied, and changing it rebinds the gateway immediately), and the **mdBook/opencode/GitVelo cards** have a **reverse-proxy toggle** (on: open through the narthex proxy; off: open the app's own direct URL); deleting a card stops the app first
6. **Settings**: the top-bar "Settings" button → language / page background (incl. upload) / slogan (toggle and custom text) / **internal network address** / start-at-login toggle (macOS); all apply instantly
   - **Internal network address**: once set, card "Open" buttons jump to this host (IP or hostname, may include a port) instead of the address you reached Narthex from; leave empty to keep the current access address (the field's placeholder shows the current address)
7. **Account**: the top-bar "Account" button → a dedicated page to change the username and password (current password required); saving invalidates sessions on other devices
8. **Background import**:
   - **Page background**: the background picker in Settings → pick a preset or upload a local image (jpg/png/webp, up to 15 MB); applies instantly
   - **Card background**: the "+" button at the end of the background picker in the add/edit card modal uploads an image and selects it automatically
   - Uploads are stored in `~/.config/narthex/uploads/` and can be deleted from the pickers
9. **Reorder**: drag a card to a new position to rearrange the grid — works with both mouse and touch (on touch, press and hold briefly until the card lifts, then drag); the new order is saved immediately and restored on the next visit

## Configuration

`~/.config/narthex/config.json`:

```json
{
  "hostname": "0.0.0.0",
  "port": 9090,
  "sessionSecret": "<auto-generated>",
  "passwordHash": "argon2id$v=19$m=65536,t=3,p=2$…",
  "usernameEnc": "<AES-256-GCM encrypted username>",
  "language": "en",
  "sessionTTLHours": 720,
  "pageBackground": "bg-05",
  "slogan": "From nothing, to nothing.",
  "internalAddress": "",
  "comfyui": { "hostname": "0.0.0.0", "portRange": [4100, 4299] },
  "opencode": { "hostname": "0.0.0.0", "portRange": [4300, 4499], "gatewayPort": 4399, "password": "<auto-generated>" },
  "mdbook": { "hostname": "0.0.0.0", "portRange": [4500, 4699], "dirs": ["~/books"] },
  "gitvelo": { "hostname": "0.0.0.0", "portRange": [5400, 5599], "gatewayPort": 26101 },
  "vscode": { "hostname": "0.0.0.0", "portRange": [4700, 4899], "connectionToken": "<auto-generated>", "machineSettingsFile": "vscode-machine.json" },
  "vscodium": { "hostname": "0.0.0.0", "portRange": [4700, 4899], "connectionToken": "<auto-generated>", "machineSettingsFile": "vscodium-machine.json" },
  "deepseek": { "portRange": [4900, 5099], "gatewayPort": 26102 },
  "custom": {
    "hostname": "0.0.0.0",
    "portRange": [5600, 5799],
    "gatewayPortRange": [26200, 26299],
    "pathDirs": ["~/.local/bin", "~/go/bin"]
  }
}
```

- `hostname`: dashboard listen address, `0.0.0.0` by default (external access); set `127.0.0.1` for local-only use
- `passwordHash`: argon2id hash of the password (one-way; the plaintext password is never stored)
- `usernameEnc`: the login username encrypted with AES-256-GCM; the key is derived from `sessionSecret` via HMAC-SHA256 — this deters casual config browsing, not an attacker who holds the whole file; the two must rotate together (handled automatically when changing the password or username)
- `language`: UI and CLI language (`en`/`zh-CN`/`zh-TW`, default `en`); the `--lang` flag wins
- `sessionTTLHours`: session validity in hours (default 720 = 30 days)
- `pageBackground`: page background (a preset id like `bg-05` or an uploaded image id)
- `slogan`: top bar slogan; unset shows the localized default (en/zh-CN/zh-TW), `""` hides it, custom text up to 80 characters (editable in the Settings modal)
- `internalAddress`: the internal network address (host IP or hostname, may include a port); when set, card "Open" URLs use it instead of the address you reached Narthex from, so other devices can reach the services over the internal network; leave empty to keep the current access address (editable in the Settings modal)
- `comfyui.hostname`: ComfyUI server listen address, `0.0.0.0` by default (LAN access; set `127.0.0.1` for local-only)
- `comfyui.portRange`: the range ComfyUI server ports are picked from, default [4100, 4299]
- `opencode.hostname`: opencode web listen address, `0.0.0.0` by default (LAN access; set `127.0.0.1` for local-only; the narthex gateway binds the same address)
- `opencode.portRange`: the range opencode web ports are picked from, default [4300, 4499]
- `opencode.gatewayPort`: the fixed local port the narthex opencode gateway binds (the card "Open" address), default 4399; when it is occupied a free port is used instead. Editable in the opencode card's edit modal (applies immediately)
- `opencode.password`: the opencode web basic-auth password, auto-generated and persisted on first serve; shown in the opencode card detail popup. Change it in the config to rotate (restart the instance afterwards)
- `mdbook.hostname`: the internal mdBook server listen address, `0.0.0.0` by default; the browser always reaches the book through the same-origin `/mdbook/` proxy on the dashboard, so this only affects direct access to the backing server
- `mdbook.portRange`: the range the internal mdBook server ports are picked from, default [4500, 4699]
- `mdbook.dirs`: directories under which mdBook projects (directories containing `book.toml`) are recognized and new books are created; while empty, the mdBook card kind is hidden entirely
- `gitvelo.hostname`: the GitVelo server listen address in **direct** mode (reverse proxy off), default `0.0.0.0`; with the proxy on the server always binds `127.0.0.1` and runs `--no-auth`, so this setting does not apply
- `gitvelo.portRange`: the range the internal GitVelo server ports are picked from, default [5400, 5599]
- `gitvelo.gatewayPort`: fixed local port of the narthex GitVelo gateway (the "Open" address when the proxy is on), default 26101; a free port is used when it is occupied, and the value can be changed in the card's edit modal
- `vscode.hostname`: VS Code web server listen address, `0.0.0.0` by default (LAN access; set `127.0.0.1` for local-only)
- `vscode.portRange`: the range the VS Code web server ports are picked from, default [4700, 4899] (a free port is picked at start)
- `vscode.connectionToken`: the connection token the VS Code web UI asks for in the browser, auto-generated and persisted on first serve; shown on the VS Code card. Change it in the config to rotate (restart the instance afterwards)
- `vscodium.hostname` / `vscodium.portRange` / `vscodium.connectionToken`: the same three knobs for the **VSCodium** card, fully independent from `vscode` so both can run at the same time
- `vscode.dataDir` / `vscodium.dataDir`: override the **server data directory** (`--server-data-dir`); empty uses `<config>/vscode-data` / `<config>/vscodium-data`, and a leading `~/` is expanded. Point it at another server's dir — for example `~/.vscodium-server`, the default of a manually launched `codium serve-web` — to **share server-side state** (Machine settings, global state, extension metadata) between Narthex and that instance. Don't run two servers on the same data dir at the same time
- `vscode.machineSettingsFile` / `vscodium.machineSettingsFile`: path to a JSON file whose keys are **seeded into the server-side Machine settings** (`<server-data-dir>/data/Machine/settings.json`, i.e. `~/.config/narthex/vscode-data/data/Machine/…`) when the card starts. Only keys **missing** from the target are added, so settings edited later through **Preferences → Open Remote Settings** are preserved (strict JSON, no comments). Relative paths resolve against the config directory. This is the supported way to persist settings across browsers/private windows — browser *user* settings are not stored server-side. Some application-scope settings (themes, …) cannot live in Machine settings
- `deepseek.portRange`: the range the internal `dsh web` port is picked from, default [4900, 5099] (the server always binds loopback; reach it through the gateway)
- `deepseek.gatewayPort`: fixed local port of the narthex DeepSeek Harness gateway (the "Open" address), default 26102; a free port is used when it is occupied, and the value can be changed in the card's edit modal
- `custom.hostname`: the host proposed to custom programs via `{host}` in direct mode, `0.0.0.0` by default
- `custom.portRange`: the range auto-assigned custom app ports are picked from, default [5600, 5799]
- `custom.gatewayPortRange`: the range per-card custom gateway ports are picked from, default [26200, 26299]
- `custom.pathDirs`: extra directories used for bare program-name lookups and prepended to the child `PATH` (e.g. `~/.local/bin`, `~/go/bin`); a leading `~/` is expanded
- Data files: state `state.json` (cards by app type, one per type), per-instance logs `logs/<cardID>.log`, uploads `uploads/`, and the VS Code/VSCodium server data (`vscode-data/` / `vscodium-data/`, set via `--server-data-dir`, including the seeded `data/Machine/settings.json`) live next to the config

## External access (on by default)

Narthex listens on **`0.0.0.0`** by default, so the dashboard is reachable from other devices out of the box:

- From this machine: `http://127.0.0.1:9090`
- From the LAN/internet: `http://<machine IP>:9090` (e.g. `http://192.168.1.100:9090`)
- `narthex serve` prints the detected LAN address(es) at startup, and **Settings → LAN access** lists them — use one of those from another device or in a reverse proxy/tunnel (the `0.0.0.0` listen address is not visitable)

Some apps are served **through narthex itself**, so they work behind a single exposed port (a reverse proxy or tunnel that only forwards the dashboard): **mdBook** is proxied same-origin at `/mdbook/`, and **opencode** / **GitVelo** / **DeepSeek Harness** through their gateways (`opencode.gatewayPort` default 4399, `gitvelo.gatewayPort` default 26101, `deepseek.gatewayPort` default 26102). ComfyUI, VS Code and VSCodium are opened on their own ports, so a single-port proxy must forward those too (or set an **internal network address** that reaches them). The mdBook/opencode/GitVelo cards have a per-card **reverse-proxy toggle**: turn it off to open the app's own direct port instead (useful when the proxy path is not wanted, e.g. to debug the backing server; for GitVelo this also switches its server to its own login and requires the card to be stopped).

**For local-only use, tighten it up**:

```bash
narthex serve --hostname 127.0.0.1              # for this run
# or config.json → "hostname": "127.0.0.1"      # persistent
```

**Security warnings** (also printed at startup):

- Over plain HTTP the password travels **unencrypted**; for public exposure, put an HTTPS reverse proxy (Caddy/Nginx) in front of port 9090
- The managed apps are launched locally for local use
- macOS may prompt "allow incoming connections" on the first LAN access — allow `narthex`; on Linux open the port in the firewall
- Once exposed, the login rate limit (5/min) and a strong password are the last line of defense

## API summary

| Method | Path | Description |
|---|---|---|
| POST | `/api/login` | Username + password login, sets session cookie |
| POST | `/api/logout` | Log out |
| GET | `/api/session` | Whether the session is valid, plus the UI language (the login page renders accordingly) |
| POST | `/api/account` | Change username/password (current password required), rotates the session key |
| GET | `/api/cards` | Card list (with running/healthy/memoryKB/uptime/url) |
| POST | `/api/cards` | Create a card (`kind`: `comfyui`/`opencode`/`mdbook`/`gitvelo`/`vscode`/`vscodium`/`deepseek`/`custom`; 400 when the app is not installed, 409 on duplicate built-in kind; `mdbook` also requires `dir`, a recognized project; `custom` carries the `custom` object and may be repeated) |
| POST | `/api/cards/reorder` | Persist card order (`{ids:[...]}` in the desired order; unknown/duplicate IDs ignored, unmentioned cards keep their relative order at the end) |
| PATCH | `/api/cards/{id}` | Edit name/icon/background; for mdbook/opencode/gitvelo, `{proxy:bool}` toggles the reverse proxy (false = open the app's direct URL). A running GitVelo card rejects the toggle with 409 because it changes the spawn arguments |
| DELETE | `/api/cards/{id}` | Delete (stops the app first) |
| POST | `/api/cards/{id}/start` | Start the app (bundle auto-detected at start time) |
| POST | `/api/cards/{id}/stop` | Stop the app |
| POST | `/api/cards/{id}/install` | Run a custom card's install command (202, asynchronous) |
| GET | `/api/cards/{id}/install` | Install status and output tail |
| POST | `/api/cards/{id}/install/cancel` | Cancel a running install |
| POST | `/api/cards/{id}/update` | Run a card's update command (202, asynchronous; allowed while running) |
| GET | `/api/cards/{id}/update` | Update status and output tail |
| POST | `/api/cards/{id}/update/cancel` | Cancel a running update |
| GET | `/api/meta` | Icon/background presets (incl. uploads), detected apps (`apps` with installed/label) and current settings (incl. `internalAddress`) |
| GET | `/api/mdbook/projects` | List the configured `mdbook.dirs` and the recognized book projects under them (`{dirs, projects:[{name,path}]}`) |
| POST | `/api/mdbook/projects` | Create a new book in a configured directory (`{dir, name}` → runs `mdbook init`) |
| GET | `/mdbook/...` | Same-origin reverse proxy to the running mdBook server (session-gated; `/mdbook/` maps to the book root, `/__livereload` streams live reload) |
| POST | `/api/settings` | Update settings: `language` / `pageBackground` / `slogan` / `internalAddress` / `gatewayPort` / `gitveloGatewayPort` / `deepseekGatewayPort`, persisted to the config |
| GET | `/api/autostart` | Report the macOS launchd auto-start state for `narthex serve` (`{supported, installed, loaded, label, plistPath}`) |
| POST | `/api/autostart` | Install (`{action:"install"}`) or uninstall (`{action:"uninstall"}`) the user-level serve job |
| POST | `/api/restart` | Restart the narthex process (launchd `kickstart -k` when auto-start is installed, otherwise re-exec in place) so a freshly built binary takes effect; running cards stay up. Poll `GET /api/session` for a changed `bootId` to detect the new process |
| POST | `/api/launch` | Mint a single-use browser hand-off for a running card (`{"cardId":"..."}`); used by the native client |
| GET | `/api/launch/claim?ticket=...` | Unauthenticated ticket exchange: sets the session cookie and redirects to the card's app |
| POST | `/api/uploads` | Upload a background image (multipart `file`, jpg/png/webp ≤15 MB) |
| DELETE | `/api/uploads/{id}` | Delete an uploaded image |
| GET | `/uploads/<file>` | Serve uploaded images (static) |

All endpoints except login/session/logout require the session cookie; `/uploads/` is public static content (random filenames).

## FAQ

- **`http://0.0.0.0:9090` opens a blank page?** `0.0.0.0` is the server-side listen address, not a visitable URL; Firefox and some other browsers refuse it. Use `http://127.0.0.1:9090` (this machine) or `http://<LAN IP>:9090` (other devices, e.g. `http://192.168.0.102:9090`)
- **Blank page from another device?** Most likely the macOS firewall is blocking: System Settings → Network → Firewall, allow incoming connections for `narthex`; on Linux open the port
- **An app type can't be added?** The add dialog lists **every** type; the ones you cannot add are greyed out with the reason. To make one selectable: the desktop app (`Comfy Desktop.app`) must be installed in `/Applications` or `~/Applications` (or point `NARTHEX_COMFY_APP_DIR` at it) **with at least one managed ComfyUI instance**; `opencode` needs the `opencode` CLI on PATH (or `NARTHEX_OPENCODE_BIN`); `mdbook` needs the `mdbook` CLI on PATH (or `NARTHEX_MDBOOK_BIN`) **and** a non-empty `mdbook.dirs` in the config; GitVelo needs the `gitvelo` CLI on PATH (or `NARTHEX_GITVELO_BIN`); VS Code needs `code` on PATH (or `NARTHEX_VSCODE_BIN`); VSCodium needs `codium` on PATH (or `NARTHEX_VSCODIUM_BIN`); DeepSeek Harness needs `dsh` on PATH (or `NARTHEX_DEEPSEEK_BIN`) or the cask-installed app (or `NARTHEX_DEEPSEEK_APP_DIR`). Each type has **one card**, so a type that already has a card shows "Already has a card"
- **ComfyUI card won't start?** **ComfyUI Desktop** must be installed with at least one installed instance (code dir containing `main.py`, resolved from `installations.json`; overridable via `NARTHEX_COMFY_DESKTOP_DIR`). Narthex starts a ComfyUI **server** (`python main.py --port <n> --listen 0.0.0.0`), passing the desktop's shared model paths config, input/output directories and extra launch args so the models you download in the desktop app show up here without re-downloading; the port is picked from `comfyui.portRange` (default 4100–4299). "Open" is `http://127.0.0.1:<port>/` locally and `http://<dashboard host>:<port>/` from other devices
- **opencode card won't start?** The **opencode CLI** must be installed (`which opencode`, or set `NARTHEX_OPENCODE_BIN`). Narthex runs `opencode serve --port <n> --hostname 0.0.0.0` on opencode v2 (v1 CLIs, which still serve the web UI from `web`, run `opencode web --port <n> --hostname 0.0.0.0` instead) in your home directory; the port is picked from `opencode.portRange` (default 4300–4499). The **"Open" button goes through the narthex gateway**, which injects the card's credentials server-side, so it should open with no auth prompt and no blank page; the gateway binds `opencode.gatewayPort` (default 4399) and falls back to a free port when it is occupied. The card detail popup's **"API" row** is the direct endpoint for remote clients (`opencode attach http://<host>:<port> --password <shown password>`, or the SDK)
- **mdBook card won't start?** The **mdbook CLI** must be installed (`which mdbook`, or set `NARTHEX_MDBOOK_BIN`) and at least one directory configured in `mdbook.dirs`. The card points at a book project (a directory containing `book.toml`) picked or created in the add-card flow. Narthex runs `mdbook serve --port <n> --hostname 0.0.0.0` in the project directory; the port is picked from `mdbook.portRange` (default 4500–4699). The book is **proxied same-origin under `/mdbook/`** on the dashboard (session-gated), so the "Open" button works through the same host/port/reverse proxy as the dashboard. If the book fails to build, the card stays "Starting…" — check `logs/<cardID>.log`
- **GitVelo card won't start?** The **`gitvelo` CLI** must be installed (`which gitvelo`, or set `NARTHEX_GITVELO_BIN`). With the reverse proxy on (default) Narthex runs `gitvelo serve --no-auth --host 127.0.0.1 --port <n>` (port from `gitvelo.portRange`, default 5400–5599) and the "Open" button goes through the narthex gateway (`gitvelo.gatewayPort`, default 26101), so no GitVelo login is needed and the unauthenticated port stays on loopback. With the proxy off it runs `gitvelo serve --host <gitvelo.hostname> --port <n>` and opens the direct port, where GitVelo's own login applies — set the account with `gitvelo web passwd`, or read the generated initial password from `logs/<cardID>.log` on first start. Stop the card before flipping the proxy toggle
- **VS Code card won't start?** The **VS Code (`code`) CLI** must be installed (or set `NARTHEX_VSCODE_BIN`). Narthex runs `code serve-web --host 0.0.0.0 --port <n> --connection-token <token> --server-data-dir <config>/vscode-data` in your home directory; the port is picked from `vscode.portRange` (default 4700–4899). **Enter the connection token shown in the card detail popup** in the browser to connect
- **VSCodium card won't start?** Same as VS Code, but with the **`codium` CLI** (or `NARTHEX_VSCODIUM_BIN`): Narthex runs `codium serve-web --host 0.0.0.0 --port <n> --connection-token <token> --server-data-dir <config>/vscodium-data`; the port is picked from `vscodium.portRange` (default 4700–4899). It is an independent kind, so it can run alongside a VS Code card
- **DeepSeek Harness card won't start?** Install it with `brew install --cask deepseek-harness` (the app bundles the `dsh` CLI), or put `dsh` on PATH (or set `NARTHEX_DEEPSEEK_BIN`). Narthex runs `dsh --profile web --patch <config>/logs/dsh-web.patch.yml --host 127.0.0.1 --port <n> --no-open`; dsh rejects wildcard binds, so the card always opens through the narthex gateway (`deepseek.gatewayPort`, default 26102, port from `deepseek.portRange` default 4900–5099). The patch pins the **in-app directory browser** for "Add workspace" instead of the OS-native chooser, which a browser session cannot reach. The gateway reads dsh's random per-process launch token from `logs/<cardID>.log` and injects it server-side, so the app's own "Connect to this Host" page is skipped and the token is not exposed. If the page still asks for a token, wait for the instance to finish starting and reload; check `logs/<cardID>.log` for the `dsh web:` line. After `brew upgrade --cask deepseek-harness`, restart the card
- **VS Code/VSCodium settings don't save (even in a normal window; e.g. Safari)?** The web version of VS Code stores **user settings in the browser** (IndexedDB, database `vscode-web-db`), keyed by origin, and browsers may discard it — private windows block it, Safari evicts script-writable storage (ITP 7-day cap/eviction) and can silently drop IndexedDB writes. So the default Settings UI is not a durable store. To persist, save to the **server-side Machine settings**: either set `vscode.machineSettingsFile`/`vscodium.machineSettingsFile` to a JSON seed file, or use **Preferences → Open Remote Settings** (writes `<config>/vscode-data/data/Machine/settings.json`). Machine settings survive any browser and window mode; note that some application-scope settings (themes, …) can only be set in User settings and therefore cannot be persisted this way. Also keep the **origin stable** — opening the card from a different hostname/IP (or a changed port) is a different browser origin with separate storage
- **Settings → Restart didn't pick up my changes?** Run `make build` (or `go build`) first: restart re-executes the binary at the same path (or kickstarts the launchd job). If you started Narthex with `make run`/`go run`, restart re-runs that temporary binary instead — run `./build/narthex serve` so the button reloads your build

## Security notes

- Listens on `0.0.0.0` by default; a security warning is printed at startup — for local-only use switch back to `127.0.0.1` (see above)
- Passwords travel in plaintext over HTTP; put an HTTPS reverse proxy (Caddy/Nginx) in front of the dashboard for public access
- The username is stored encrypted and the password only as an argon2id hash — a leaked config file does not directly expose either in plaintext; still, anyone holding the full config can decrypt the username, so protect `~/.config/narthex` like you would the password itself
- Forgot the password? Run `./build/narthex setup --force`, or `./build/narthex reset-auth` (can also reset the username); for a regular change use `./build/narthex passwd` (rotates the session key)

## Testing

```bash
go test ./...            # server unit tests
make smoke               # end-to-end server smoke test (fake .app bundles; never touches real apps)
make client-test         # Wails client tests (proxy, sessions, launch hand-off, local engine)
make client              # build the Wails client (requires the Wails v3 CLI)
```

## Asset sources

- Icons: [Lucide](https://lucide.dev), ISC license (38 icons)
- Backgrounds: [Lorem Picsum](https://picsum.photos) (photos from Unsplash, free to use)
- Assets are committed to the repository, so builds work offline; refresh with `scripts/download-assets.sh`

## Layout

```
cmd/narthex/       entrypoint (serve / setup / passwd / reset-auth / autostart subcommands)
internal/api/      HTTP handlers and card business logic
internal/auth/     argon2id passwords, HMAC sessions, rate limiting
internal/autostart/  macOS launchd install/uninstall/status (serve)
internal/i18n/     CLI/API message catalogs (en / zh-CN / zh-TW)
internal/gateway/  opencode + mdBook reverse proxies
internal/procman/  Backend abstraction, local instance lifecycle (ComfyUI server, opencode/mdBook/VS Code/VSCodium/DeepSeek Harness web), install & .app detection
internal/secretbox/  username encryption at rest (AES-256-GCM, key derived from sessionSecret)
internal/server/   routing, auth middleware, static files
internal/engine/   shared serve bootstrap (config, backend, gateways, listener) for CLI and desktop client
internal/account/  username encryption + session-secret rotation helpers
client/            Wails v3 desktop/mobile client (separate Go module; asset proxy, profiles, manager UI)
internal/store/    config and state persistence
internal/termios/  echo-off password input
web/               embedded frontend (HTML/CSS/JS/i18n.js + icons/backgrounds)
scripts/           asset download, smoke test
docs/              user and agent documentation
```
