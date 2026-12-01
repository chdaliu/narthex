# Narthex — Agent Guide (English)

This document is for AI agents / developers working in the Narthex codebase: how to understand the architecture, reproduce the build, verify changes and follow the conventions.

## 1. What Narthex is

Narthex is a **super lightweight** local web dashboard: after entering a password, it launches and stops local apps (ComfyUI servers, opencode/mdBook/GitVelo/VS Code/VSCodium web) keyed by app type, with one-click start/stop, live status and memory, and one-click access to their web UIs. Core constraints:

- **Minimal footprint**: a single static Go binary with the frontend and assets embedded via `go:embed`; ~10 MB idle memory
- **Minimal dependencies**: the server binary only links `golang.org/x/crypto` (argon2id); **any new server dependency must be justified in this document**. The optional native client lives in the separate `client/` module and uses Wails v3; it is not imported by `cmd/narthex`.
- **Native client**: `client/` builds the same `web/*` dashboard with Wails v3.1 for desktop (macOS/Linux/Windows) and mobile (iOS/Android). The dashboard is served by the Wails asset handler, and `/api/*` is proxied to the selected server with a Go cookie jar so the webview never sees the server session cookie. Desktop builds **set up and host** the service (in-process or headless launchd) and can also log in to other servers; mobile and Windows builds are **login-only** remote clients.
- **Keyed by kind**: each built-in app type (`comfyui` / `opencode` / `mdbook` / `gitvelo` / `vscode` / `vscodium` / `deepseek`) has at most one card; `Kind` is their identity. `custom` cards are identified by `ID` and may be repeated; they store their own program/command/port/install config (see §7 kind semantics)
- **App detection at startup**: apps that are not installed are never shown (the `apps` field of `/api/meta` reports installed state)

## 2. Architecture and data flow

```
Browser (embedded web/*)
   │  HTTP + session cookie
   ▼
internal/server  routing + auth middleware + static files
   │
   ▼
internal/api    Service (mutex-protected State)
   │  ├─ auth: login rate limit → argon2id verify → HMAC session
   │  └─ procman.Backend interface (the ONLY exit for process operations):
   │        Manager: Start dispatches by kind and spawns the instance
   │        process (Setpgid process group)
   ▼
internal/store   atomic JSON writes: config.json / state.json
                 instance logs → logs/<cardID>.log

client/ (Wails v3 asset handler)
   │  serves web/* dashboard, connection manager
   ▼  /api/* and /uploads/* proxy (Go cookie jar)
selected Narthex server (remote profile) or internal/engine (desktop local profile)
```

Key flows:

- **Create a card**: `api.HandleCreateCard` → kind is known → the app is installed (`err.appNotFound`) → the kind is not duplicated (`err.duplicateKind`); default name/icon per kind (ComfyUI→palette, opencode→terminal, mdbook→book-open, gitvelo→git-branch, vscode→code, vscodium→code, deepseek→sparkles); an mdBook card additionally requires `dir` to be one of the projects recognized under `mdbook.dirs` (`err.mdbookNoProject`)
- **Start a card**: `api.HandleStartCard` → `Backend.Start(StartSpec)` (the spec carries the card, dir and effective `Launch` config); the comfyui code dir is resolved at start time by `procman.DetectComfyUIInstalls` and the desktop's shared model paths config (`--extra-model-paths-config`), shared/per-install input-output dirs (`--input-directory`/`--output-directory`) and extra launch args (e.g. `--enable-manager`) are passed through by `procman.comfyLaunchArgs`; the opencode/GitVelo/VS Code/VSCodium working dir is `os.UserHomeDir()`; the mdBook working dir is the project directory stored on the card → spawn (cwd = the relevant dir, `Setpgid: true`, logs to `<LogDir>/<id>.log`) → record `pid/port/startedAt` in state; the opencode process carries its basic-auth password via the `OPENCODE_SERVER_PASSWORD` env var, the GitVelo process runs `gitvelo serve --host <gitvelo.hostname> --port <n>` with its own login, and the VS Code/VSCodium process carries its connection token via `--connection-token`
- **Status refresh**: the frontend polls `GET /api/cards` every 5 s; the server calls `Backend.Status(kind, pid, port)` per card (kill 0 + TCP health check + RSS)
- **Stop**: `Backend.Stop(pid)` → SIGTERM to the process group, then SIGKILL after a 5 s grace period
- **Session expiry / stale tabs**: API responses are `Cache-Control: no-store`; the frontend revalidates `GET /api/session` on focus/visibility/bfcache restore and drops to the login page with a `login.sessionExpired` notice when the session is invalid; app tabs are served directly by each app, so a stopped app shows the browser's own connection error rather than a Narthex page
- **Direct app URLs**: Narthex does **not** reverse-proxy managed apps. `api.instanceURL` returns the app's own `http://<host>:<port>/` URL (through `Config.InternalAddress` when set, else the request host). mdBook opens its own port; GitVelo opens its own port with GitVelo's login; opencode opens its own port with basic auth. DeepSeek Harness defaults to `deepseek.hostname=0.0.0.0`, which is resolved to a concrete LAN IPv4 because dsh rejects wildcards; its card URL includes dsh's per-process `?token=` (parsed from the card log after the offset recorded before each spawn, cached in memory, shown on the card); the token changes on every start.
- **Restart recovery**: state.json persists pid/port; instances are lazily re-associated after a restart and dead processes show as "stopped"; when the desktop app is already running (single-instance handoff), `appProcessRunning` (pgrep) reports it as running
- **Password/username change**: `narthex passwd` and `narthex reset-auth` re-hash with argon2id and **rotate `sessionSecret`** (every issued session becomes invalid), re-**encrypting** the stored username with the new key (see `secretbox`); serve reads the config at startup, so restart serve after a CLI change; changing the account from the top-bar "Account" page (`/api/account`) updates memory and disk directly and takes effect immediately

## 3. File map

| Path | Responsibility |
|---|---|
| `cmd/narthex/main.go` | Entrypoint: serve / setup / passwd / reset-auth / autostart subcommands and flags; `serve` delegates bootstrap to `internal/engine`, prints first-run credentials, detected apps and LAN URLs; `cmdAutostart`; wires `svc.Restart` (auto-start installed+loaded → `autostart.Restart` via launchd kickstart, else `restart.Self` re-exec in place) |
| `internal/engine/engine.go` | Shared serve bootstrap: config load/first-run/secret generation, `store.LoadState`, `procman.Manager`, `api.Service`, `server.Server`, listener binding (the desktop client binds the configured hostname/port), `Info` for CLI printing, `SessionToken` for the in-process client, `ErrAlreadyRunning` detection. Exposes `DetectedApps`/`ResolveFromDir`/`DataDirFor` |
| `internal/account/account.go` | Username decrypt/encrypt and session-secret rotation helpers shared by the CLI, API and engine |
| `internal/api/launch.go` | One-time browser hand-off tickets (`POST /api/launch`, public `GET /api/launch/claim`) |
| `client/` | Separate Go module (`narthex/client`): Wails v3 app, asset handler/proxy, profiles, encrypted session store, connection manager UI, platform local-engine stubs |
| `client/main.go` | Wails app options (desktop + mobile), window, bootstrap before first paint |
| `client/manager.go`/`api.go`/`proxy.go` | Profile selection, manager API, CSRF token, reverse proxy and header/cookie rewriting, `/__client/` UI |
| `client/local_service.go` | Local-service state, setup result types, LAN URL and port helpers |
| `client/local_desktop.go` | Desktop setup/reconfigure, start/stop/restart, launchd autostart and auto-session; binds the configured hostname (127.0.0.1 or 0.0.0.0) |
| `client/serve_desktop.go` | Headless `serve` mode used by launchd: starts `internal/engine` without the Wails UI |
| `client/local_mobile.go` | Login-only stubs: setup/autostart/engine are unavailable on mobile/Windows |
| `client/frontend/dist/` | Connection manager: local-service setup/management, remote server login, dashboard badge, client i18n |
| `internal/api/service.go` | `Service` struct (State + mutex), login/session/meta/settings/account handlers, CardView status assembly (via Backend); detection seams; `HandleMeta` returns `apps` and `lanUrls`; `instanceURL` returns the app's own port (`Config.InternalAddress` wins over request host), with `?tkn=` for VS Code/VSCodium and `?token=` for DeepSeek Harness; `CardView.APIURL` exposes opencode's direct endpoint; `deepseekTokenLocked` parses/caches the token; `IsLoopback`; `Restart`/`RestartDelay`/`BootID`, `HandleRestart`, `HandleSession`; `Shutdown` cancels installs/updates |
| `internal/api/handlers.go` | Card CRUD, start/stop, reorder; `appInstalled`; default names/icons; `installDir` (mdBook uses the card `dir`); `HandlePatchCard` edits name/icon/background, custom launch config and update; card views refresh live status per poll |
| `internal/api/mdbook.go` | `HandleMdbookProjects` (GET: configured dirs + recognized books) and `HandleMdbookCreate` (POST: `mdbook init` in a configured dir, with name/existence validation) |
| `internal/api/uploads.go` | Background upload/delete/enumeration, extension whitelist, upload storage dir |
| `internal/api/autostart.go` | `HandleAutostart`: GET (status) / POST (install/uninstall) for the user-level serve launchd job; the status response carries `brewManaged` (a `brew services` job for narthex is installed), which makes POST install answer 409 (`err.autostartBrewManaged`) and the frontend disable the toggle — uninstall stays allowed for cleanup |
| `internal/api/json.go` | JSON read/write helpers; every API response is written with `Cache-Control: no-store` so auth state is never replayed from cache |
| `internal/auth/password.go` | argon2id hash/verify, random password generation |
| `internal/auth/session.go` | HMAC-SHA256 stateless sessions (Sign/Verify; TTL comes from config) |
| `internal/auth/ratelimit.go` | In-memory fixed-window limiter (with Reset) |
| `internal/autostart/autostart.go` | macOS launchd install/uninstall/status/restart for `narthex serve` only; pure helpers (`Label`/`PlistPath`/`Render`) plus side-effectful `Install`/`Uninstall`/`Status`/`Restart` (`launchctl kickstart -k`) with package-level function-variable seams (`fnBootstrap`/`fnKickstart` etc.) for tests; non-darwin returns `ErrUnsupportedOS`; `BrewManaged` reports an installed `brew services` job (`homebrew.mxcl.narthex` plist in the user LaunchAgents or root LaunchDaemons scope — plist existence, not process ancestry, because the conflict to prevent is the enabled state) |
| `internal/restart/restart.go` | `Self()`: resolves `os.Executable()` (`EvalSymlinks`+`Abs`) and re-execs it in place with `syscall.Exec`, preserving argv/env (the non-launchd fallback); `execve` is a test seam |
| `internal/i18n/i18n.go` | CLI/API message catalogs (en / zh-CN / zh-TW), `T(lang, key)` with en fallback |
| `internal/procman/backend.go` | `Backend` interface (`Start(StartSpec)`/`Stop`/`Status(kind, pid, port)`) and `Status` struct; `StartSpec` carries the card, working dir and effective `Launch` config |
| `internal/procman/lookpath.go` | CLI lookup: `lookPath` probes well-known Homebrew bin dirs (`/opt/homebrew/bin`, `/usr/local/bin`, plus the linuxbrew dirs on Linux) when `exec.LookPath` misses — serve launched by launchd (`brew services`/built-in autostart) only gets the system dirs on PATH, and without the fallback every CLI kind would report as not installed; `childPathEnv` appends those existing dirs to a spawned child's `PATH` (existing entries keep their order, so the no-open shim stays first) — Node-shebang CLIs (`#!/usr/bin/env node`) otherwise start and die with `env: node: No such file or directory` |
| `internal/procman/launch.go` | Unified launch registry: every kind maps to a `prepare` function producing a `PreparedLaunch` (path/args/env/dir/port, optional `OnExit`/`AfterStart`/`Cleanup`); `Manager.Start` owns spawn/log/process-group handling |
| `internal/procman/manager.go` | `Manager` fields/log/process primitives: `spawn` (process group + logs + `childPathEnv` PATH injection + optional exit callbacks), `Stop` (SIGTERM→SIGKILL), `Status` (Alive + TCP health check), `Alive`, `FreePort`/`freePortIn` |
| `internal/procman/app.go` | `.app` detection (`detectAppBundle`: env override + `/Applications` + `~/Applications`) |
| `internal/procman/comfyui.go` | ComfyUI server launch (`main.py --port --listen`, python resolved from `standalone-env`/`.venv`/PATH), `comfyLaunchArgs` (passes through the desktop's shared model config `--extra-model-paths-config`, shared/per-install input-output dirs and `launchArgs`), `DetectComfyUIInstalls` (code dirs from `installations.json`, overridable via `NARTHEX_COMFY_DESKTOP_DIR`), `DetectComfyUIApp` (`Comfy Desktop.app`, overridable via `NARTHEX_COMFY_APP_DIR`) |
| `internal/procman/opencode.go` | opencode web launch: `opencode serve --port --hostname` on v2 / `opencode web --port --hostname` on v1 (the subcommand is picked from `opencode --version`; v2 removed `web`), cwd = project dir, `OPENCODE_SERVER_PASSWORD` injected for basic auth; `DetectOpencode` (looks up `opencode` on PATH, overridable via `NARTHEX_OPENCODE_BIN`) |
| `internal/procman/mdbook.go` | mdBook launch: `mdbook serve --port --hostname`, cwd = book project dir; `DetectMdbook` (looks up `mdbook` on PATH, overridable via `NARTHEX_MDBOOK_BIN`); `DetectMdbookProjects` (one-level scan of configured dirs for `book.toml`); `CreateMdbookProject`/`ValidBookName` (`mdbook init --force --ignore none`, non-interactive) |
| `internal/procman/gitvelo.go` | GitVelo web launch: spawns `gitvelo serve --host <configured> --port <n>` (GitVelo's own login), cwd = user home; `DetectGitvelo` (PATH / `NARTHEX_GITVELO_BIN`) |
| `internal/procman/vscode.go` | VS Code/VSCodium web launch: `<code|codium> serve-web --host --port --connection-token --server-data-dir --accept-server-license-terms` via `startCodeServe`, cwd = user home, child PATH shadowed with the no-open dir; `seedMachineSettings` merges a configured JSON file's missing keys into `<server-data-dir>/data/Machine/settings.json` (existing keys win); `DetectVSCode` (looks up `code`, overridable via `NARTHEX_VSCODE_BIN`), `DetectVSCodium` (looks up `codium`, overridable via `NARTHEX_VSCODIUM_BIN`) — two independent kinds, each with its own server data dir (`VscodeDataDir`/`VscodiumDataDir`) and machine settings file (`VscodeMachineSettingsFile`/`VscodiumMachineSettingsFile`) |
| `internal/procman/deepseek.go` | DeepSeek Harness web launch: `dsh --profile web --patch <config>/logs/dsh-web.patch.yml --host <DeepseekBindHost> --port <n> --no-open` (cwd = user home); the generated overlay disables the adaptive `directory-picker` row and mounts `dsh-host-directory-picker-browse` + its client surface, so "Add workspace" uses the in-app browser instead of an OS-native chooser on the host display; `DetectDeepseek` resolves `NARTHEX_DEEPSEEK_BIN`, then `dsh` on PATH, then the CLI bundled in `DeepSeek Harness.app` (`/Applications` or `~/Applications`; `NARTHEX_DEEPSEEK_APP_DIR` is the exclusive bundle override); `DeepseekToken` parses the printed `dsh web: ...?token=` line after a recorded log offset |
| `internal/procman/probe.go` | TCP health check, memory (macOS `ps` / Linux `/proc`) |
| `internal/server/server.go` | Routes (Go 1.22+ method patterns), auth middleware, `go:embed` static files + cache headers (long/`immutable` for uploads, long for background presets), uploads |
| `internal/secretbox/secretbox.go` | Username encryption at rest: AES-256-GCM, key derived from `sessionSecret` via HMAC-SHA256; `Encrypt`/`Decrypt`/`DeriveKey` |
| `internal/store/store.go` | Config/State structs (host/port ranges; no gateway ports or proxy modes), atomic writes, config dir; `ExpandPath`; `LoadState` dedupes by kind and drops unknown kinds |
| `internal/termios/*` | Echo-off password input (unix termios + fallback for other OSes) |
| `web/web.go` | `//go:embed` of the whole frontend |
| `web/index.html`, `app.css`, `app.js` | Single-page frontend: login/dashboard/cards/modals, glassmorphism + responsive; add-card modal lists all kinds and greys out unavailable ones; mdBook project step; shared background; opencode copyable "API" row; edit modal exposes read-only launch fields for built-in presets and editable fields for custom cards; drag reorder; settings "Restart Narthex" button |
| `web/i18n.js` | Client message catalog (en/zh-CN/zh-TW), `t()`, `applyI18n()`, `data-i18n` handling |
| `web/assets/icons/*.svg` | 38 Lucide icons (ISC) |
| `web/assets/backgrounds/*.jpg` | 8 background photos (picsum/Unsplash) |
| `scripts/download-assets.sh` | Downloads assets (committed to the repo, offline builds work) |
| `scripts/smoke-test.sh` | End-to-end smoke: local flow + passwd/account rotation + comfyui/opencode/gitvelo/deepseek/mdbook/vscode/vscodium card lifecycles + mdbook projects API + autostart status/error paths incl. `brewManaged` (fake .app bundles and fake CLIs, never touches real apps) |

## 4. Requirements

- Go ≥ 1.26 (`go.mod` declares `go 1.26`)
- Client builds additionally need the Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`); iOS needs Xcode, Android needs a JDK + Android SDK/NDK
- At runtime: the managed apps (`Comfy Desktop.app` installed in `/Applications` or `~/Applications`, or pointed to via `NARTHEX_COMFY_APP_DIR`; the `opencode` CLI on PATH, or pointed to via `NARTHEX_OPENCODE_BIN`; the `mdbook` CLI on PATH + a non-empty `mdbook.dirs`, or pointed to via `NARTHEX_MDBOOK_BIN`; the `gitvelo` CLI on PATH, or pointed to via `NARTHEX_GITVELO_BIN`; the `code` CLI on PATH, or pointed to via `NARTHEX_VSCODE_BIN`; the `codium` CLI on PATH, or pointed to via `NARTHEX_VSCODIUM_BIN`; the `dsh` CLI on PATH, or the `DeepSeek Harness.app` bundle installed by the cask, pointed to via `NARTHEX_DEEPSEEK_BIN`/`NARTHEX_DEEPSEEK_APP_DIR`); not needed for build or tests
- macOS (development) or Linux; test scripts need `bash`, `curl`, `python3`
- serve launched by launchd (`brew services` or the built-in autostart job) runs with only `/usr/bin:/bin:/usr/sbin:/sbin` on PATH; the CLI kinds (opencode/mdbook/gitvelo/vscode/vscodium/deepseek) and the ComfyUI python resolve through `procman.lookPath`, which falls back to well-known Homebrew bin directories when PATH misses — no dependence on the user's shell PATH. Spawned children additionally get those existing dirs appended to their `PATH` by `procman.childPathEnv` (`spawn`), because lookPath's fallback does not help a CLI that shells out to its own interpreter (a Node-shebang CLI)

## 5. Reproduction (from scratch to working)

```bash
git clone <repo> && cd Narthex
go mod tidy              # fetches golang.org/x/crypto only
make build               # → build/narthex (single binary, no other files needed)
./build/narthex setup      # interactive password → ~/.config/narthex/config.json
./build/narthex serve      # → http://127.0.0.1:9090
```

Non-interactive: `./build/narthex setup --random --force` (prints the random password); the login username defaults to `narthex` and can be set with `--username`.
Account changes: `./build/narthex passwd` or `reset-auth` (rotates sessionSecret; restart serve afterwards).
serve prints `detected apps: ...` at startup; only detected apps can be added as cards in the UI.

Client:

```bash
make client                    # wails3 build in client/ → client/bin/Narthex
make client-test               # client module unit + e2e tests
cd client && wails3 task ios:run       # iOS simulator
cd client && wails3 task android:run   # Android (JDK/NDK)
```

The client is a separate module: run `go test ./...` inside `client/` (the root `go test ./...` intentionally skips it).

## 6. Verification checklist (run after any change)

1. `gofmt -l .` prints nothing
2. `go vet ./...` clean
3. `go test ./...` passes: auth, secretbox, i18n, procman (lifecycle/health/memory/opencode/mdbook/gitvelo direct launch/vscode/vscodium/deepseek token parsing), store (defaults/normalization/atomic round-trip/dedupe), autostart, restart, and api (fake-Backend auth/CRUD/lifecycle/meta/internal-address/direct URLs for all kinds/mdbook projects/session bootId/restart/launch tickets)
4. `make smoke` prints `SMOKE OK`: local flow + password/account rotation + comfyui/opencode/gitvelo/deepseek/mdbook/vscode/vscodium lifecycles + mdbook projects + autostart error paths + restart auth
5. `cd client && go test ./...` and `make client` (Wails build) pass after client changes; the client tests cover asset routing, header/cookie rewriting, CSRF, profiles, local setup/reconfigure (LAN, generated/kept password, busy port), login API, the in-process engine and a real login/start/launch end-to-end flow
6. Frontend changes need manual verification: login page, card CRUD, start/stop, add modal availability, shared background, direct open URLs (opencode basic auth, GitVelo login, DSH token), opencode API row, ≤768px mobile layout

## 7. Conventions (must follow)

- **Dependency rule**: the server module allows only `golang.org/x/crypto` (official). Any new server dependency must be justified here; prefer stdlib implementations (see the hand-rolled `internal/termios` echo-off input). The `client/` module is the only place Wails v3 is allowed; never import it from `cmd/narthex`/`internal/*`.
- **Client proxy boundary**: the Wails webview must never hold the server session cookie. `client/proxy.go` strips `Cookie`/`Set-Cookie`, stores cookies in the Go jar, rewrites `Origin`/`Sec-Fetch-Site`/`Host`, and records rotated cookies encrypted. Client POST endpoints require the per-launch `X-Narthex-Client` token. Keep this boundary when adding client routes.
- **Client i18n**: the connection manager has its own `client/i18n.go` catalog (all three languages in one map per key). The dashboard continues to use `web/i18n.js`; add new manager copy to `clientMessages`, not to the server catalogs.
- **Client launch links**: "Open" links go through `POST /api/launch` → claim URL, which redirects to the app's direct URL. Never put the dashboard password in a URL.
- **Mobile**: iOS/Android builds are **login-only**; do not expose local-service setup/process management there. Windows builds are login-only too (server process groups are Unix-only).
- **Desktop setup**: `SetupLocal` writes the server config (port, hostname, username, password hash, session secret) before starting the engine; a blank password keeps an existing hash and is generated only on first setup. LAN mode sets `0.0.0.0`; loopback mode sets `127.0.0.1`. Never auto-create a random local service on first launch — show the setup flow instead.
- **Client autostart**: the macOS job runs the client binary itself in headless `serve` mode (`client/serve_desktop.go`), so launchd can keep the service alive without a GUI. The embedded service sets `DisableAutostart` (dashboard toggle would install a CLI job) and `Restart` nil; the manager owns the job. Linux currently has no autostart integration (button hidden); use systemd or keep the client open.
- **Comment discipline**: no decorative comments; comment only the "why"
- **State file format**: `Card` field changes in state.json are breaking — new fields must be `omitempty` or have backward-compatible defaults handled in `store.LoadState`; never rename existing JSON fields
- **API changes**: all `/api/*` endpoints (except login/session/logout) must stay behind auth; register new endpoints in the protected mux in `internal/server/server.go` and keep the frontend in sync
- **Concurrency**: every handler that reads/writes `Service.State` must hold `s.mu` first; process operations (Start/Stop) run under the lock to prevent concurrent start/stop of the same card
- **Single exit for process operations**: all start/stop/status calls must go through the `procman.Backend` interface; never call `os/exec` or the `procman` internals directly from the api/server layers
- **Account changes must rotate**: `passwd`/`reset-auth`/`/api/account` must rotate `sessionSecret` along with `passwordHash` and **re-encrypt** `usernameEnc` (the two are coupled, see `secretbox`); changing only the hash is a defect
- **Username is ciphertext-only**: never store the username in plaintext in the config; always `secretbox.Encrypt` for new/changed accounts and read via `account.ResolveUsername`/`secretbox.Decrypt` (or `account.RotateSecret` for changes); the username lives decrypted only in memory (`api.Service.Username`)
- **Settings semantics**: `POST /api/settings` applies fields one by one — empty `language`/`pageBackground` means "not set"; `slogan` is a `*string` (`nil` = no change, `""` = hide, non-empty ≤80); `internalAddress` is a `*string` (`nil` = no change, `""` = clear, ≤253); a nil slogan resolves to the localized default per language.
- **Internal network address**: when `Config.InternalAddress` is set, card "Open" URLs (`api.instanceURL`) use it instead of the request host; the address may include a port (`net.SplitHostPort` decides: with a port it is used verbatim, otherwise the card port is appended); the frontend Settings input shows the current access host as its placeholder (`window.location.host`) and saves on a debounced input (see `web/app.js`)
- **i18n rule**: every user-visible string (CLI, API errors, frontend) must go through `i18n.T`/`t()`; hardcoded strings are a defect. The `internal/i18n` completeness test fails on any missing translation (all three languages must be present)
- **Upload safety**: `/api/uploads` accepts only jpg/png/webp, ≤15 MB, random hex filenames; the `/uploads/` static handler must reject path traversal and unknown extensions (see `server.uploadsHandler` and `api.UploadExt`)
- **Adding a language**: fill every key in the three `internal/i18n` maps → fill the three dicts in `web/i18n.js` → add the language to the `i18n.Parse` whitelist → add an option to the language dropdown in `index.html` → update both docs
- **Kind semantics**: built-in cards are identified by `Kind`, one per kind at most; `custom` cards are identified by `ID` and may be repeated. Creation requires the app installed and the kind new; custom cards carry `Card.Custom` (program/command/port/install) and skip detection. Built-in cards store no path (mdBook stores its book project in `Card.Dir`).
- **ComfyUI server launch**: go through `procman.startComfyUI` (spawn `<python> main.py --port <n> --listen <host>`, cwd = install code dir, Setpgid); `procman.comfyLaunchArgs` fills in the desktop-parity args from the matching `installations.json` record — shared model config `--extra-model-paths-config` (per-install `instance-model-paths/<id>.yaml`, falling back to `shared_model_paths.yaml`), `--input-directory`/`--output-directory` (from `settings.json`, or the record's fields when `useSharedInput/Output=false`) and the record's `launchArgs`; a code dir with no matching record gets no desktop args; `appInstalled` requires both `DetectComfyUIApp()` and `DetectComfyUIInstalls()` to be non-empty; the listen address and port range come from `Config.ComfyUI` (`0.0.0.0` by default for LAN access)
- **opencode web launch**: `procman.startOpencode`; `appInstalled` requires `DetectOpencode()`; `OPENCODE_SERVER_PASSWORD` is mandatory because the server binds `0.0.0.0`; generated/persisted and shown on the card. The card opens the direct port and the browser handles opencode's basic auth; `CardView.APIURL` is the same direct endpoint for `opencode attach`/SDK.
- **mdBook server launch**: `procman.startMdbook`; requires the CLI and a non-empty `mdbook.dirs`; card creation needs a recognized `dir`; new books via `CreateMdbookProject`. The card opens the book on mdBook's own port.
- **GitVelo web launch**: `procman.startGitvelo` spawns `gitvelo serve --host <Config.Gitvelo.Hostname> --port <n>` with GitVelo's own login; the card opens that direct port. No `--no-auth` mode.
- **VS Code web launch**: go through `procman.startVSCode` (spawn `code serve-web --host <h> --port <n> --connection-token <t> --server-data-dir <d> --accept-server-license-terms --disable-telemetry`, cwd = user home, Setpgid, child PATH shadowed with the no-open dir); `appInstalled` requires `DetectVSCode()` to be non-empty; **`--connection-token` is mandatory** — the server binds `0.0.0.0`, and without a token it is unsecured on the LAN. The token is generated on first serve, persisted in `Config.Vscode.ConnectionToken`, and surfaced on the card via `CardView.Password` (no username); the card's "Open" URL embeds it as `?tkn=` via `api.instanceURL`/`api.codeToken`, because the server answers 403 without the token (the browser sets the auth cookie on first load). `--server-data-dir` comes from `Config.Vscode.DataDir` (default `<config>/vscode-data`, `~/` expanded) and pins server-side state: browser *user* settings live in the browser (IndexedDB) and can be evicted (private windows, Safari ITP), so durable settings go to the server-side Machine settings; when `Config.Vscode.MachineSettingsFile` is set, its keys are seeded into `<data-dir>/data/Machine/settings.json` (missing keys only; Remote Settings edits win). Point `DataDir` at another server's dir (e.g. `~/.vscodium-server`) to share server-side state with a manually launched instance. The listen address and port range come from `Config.Vscode` (`0.0.0.0` / `[4700, 4899]` by default)
- **VSCodium web launch**: go through `procman.startVSCodium` (spawn `codium serve-web --host <h> --port <n> --connection-token <t> --server-data-dir <d> --accept-server-license-terms --disable-telemetry`, cwd = user home, Setpgid, child PATH shadowed with the no-open dir); `appInstalled` requires `DetectVSCodium()` to be non-empty; the token is generated on first serve, persisted in `Config.Vscodium.ConnectionToken`, and surfaced on the card via `CardView.Password` (no username); its "Open" URL carries the token the same way. It is a fully independent kind from VS Code (own config, own token, own port pick, own `--server-data-dir` from `Config.Vscodium.DataDir`, own `Config.Vscodium.MachineSettingsFile`), so both can run at the same time. Listen address and port range come from `Config.Vscodium` (`0.0.0.0` / `[4700, 4899]` by default, a free port is picked at start)
- **DeepSeek Harness web launch**: `procman.prepareDeepseek` binds `DeepseekBindHost(Config.Deepseek.Hostname)` (default `0.0.0.0`, resolved to a concrete LAN IPv4 because dsh rejects wildcards); the card URL carries the per-process `?token=` parsed from the log after the recorded offset (`procman.DeepseekToken`, cached, never persisted) and the token is shown on the card. It changes every start.
- **Custom cards**: identified by ID and repeatable. `ExecMode` is `args` or `shell`; `{port}`/`{host}` expand and `PORT`/`NARTHEX_HOST` are injected. `PortMode` is `auto`, `fixed` or `none`; the card opens the app's direct URL (none = no URL). Install commands run serially via `/bin/sh`; update commands are per-card. Unsafe cross-origin mutations are rejected via `Origin`/`Sec-Fetch-Site`.
- **Port rules**: comfyui [4100, 4299]; opencode [4300, 4499]; mdbook [4500, 4699]; gitvelo [5400, 5599]; vscode [4700, 4899]; vscodium [4700, 4899]; deepseek [4900, 5099]; custom [5600, 5799]; never hardcode. Health checks dial loopback for wildcard binds and the concrete host for named/LAN binds.

## 8. Common extension points

- **Add a managed app**: add a detection function and launch branch in `procman`, a kind constant in `store`, default name/icon in `api.kindLabel`/`defaultIcon`, and extend `ALL_KINDS` plus the `modal.kind<kind>Desc` copy. The card opens the app's direct port.
- **Add client surfaces**: the connection manager is plain HTML/CSS/JS under `client/frontend/dist/`; serve it through `client/proxy.go` (`/__client/`) and add manager strings to `client/i18n.go`. Dashboard-only integration goes into `client/frontend/dist/badge.js` (injected by `injectClientScripts`), not into `web/app.js`.
- **Add assets**: drop files into `web/assets/` and rebuild (embed picks them up automatically); the `/api/meta` endpoint lists icons/backgrounds at runtime
- **Docs**: update the root `README.md` (English) and `docs/README.zh-CN.md` (Chinese) in pairs; `docs/agents/AGENTS.*` likewise. The root `AGENTS.md` is a pointer only

## 9. Known limitations

- Only instances started by Narthex are managed; services started externally on the same port are not in card state
- Memory is the process RSS, not the sum of child processes
- Sessions are stateless signed cookies; a signature stays valid up to 30 days after logout by default (configurable via `sessionTTLHours`; accepted tradeoff — rotate `sessionSecret` if immediate invalidation is needed)
- A password change requires restarting `narthex serve` (sessionSecret/passwordHash are read into memory at startup); account changes from the UI (`/api/account`) take effect immediately without a restart
- The ComfyUI server is started directly via `python main.py` and is independent of the ComfyUI Desktop window; if the user runs the desktop app too, its embedded server (8000–9000 range) is not managed by Narthex
- The mobile client is login-only and cannot manage local apps; it always connects to a Narthex server running on a computer. The system browser that opens a card is a different process from the client, so the client uses the one-time launch hand-off instead of sharing cookies
- Desktop setup autostart is macOS-only today; Linux users must use systemd or keep the client open. The in-window service stops when the client quits unless autostart is enabled
- Managed apps are opened directly on their own ports; remote devices must be able to reach those ports. DeepSeek Harness defaults to a wildcard that is resolved to a concrete LAN IP (or loopback if none exists); set `deepseek.hostname` explicitly when the automatic choice is not the right interface.
