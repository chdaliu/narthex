# Narthex — Agent 指南(中文)

本文档面向在 Narthex 代码库中工作的 AI Agent / 开发者:如何理解架构、复现构建、验证改动、遵守约定。

## 1. 项目定位

Narthex 是一个**超级轻量**的本地 Web 仪表盘:输入密码后,以「应用类型」为单位管理本机的应用(ComfyUI 服务器、opencode/mdBook/GitVelo/VS Code/VSCodium web),一键启动/停止并直达其网页界面。核心约束:

- **极低资源占用**:单一 Go 静态二进制,前端与素材 `go:embed` 内嵌,空闲内存 ~10 MB
- **最小依赖**:服务端仅链接 `golang.org/x/crypto`(argon2id);**新增服务端依赖必须在此文档说明理由**。可选的 Wails 客户端位于独立 module `client/`,不会被 `cmd/narthex` 导入
- **原生客户端**:`client/` 用 Wails v3.1 构建桌面(macOS/Linux/Windows)与移动端(iOS/Android)版本,复用同一套 `web/*` 面板。面板由 Wails 资源处理器提供,`/api/*` 经 Go 代理转发到所选服务端,会话 Cookie 只存在 Go cookie jar 中;桌面端负责**搭建并托管**服务(进程内或 launchd 无界面 `serve`),也可登录其它服务端;移动端与 Windows 仅作**登录型**远程客户端
- **按 kind 管理**:每个内置应用类型(`comfyui` / `opencode` / `mdbook` / `gitvelo` / `vscode` / `vscodium` / `deepseek`)至多一张卡片,`Kind` 为唯一标识。`custom` 自定义卡片以 `ID` 为唯一标识且可重复创建,保存自己的程序/命令/端口/安装配置(见 §7 kind 语义)
- **启动时检测应用**:未安装的应用不出现在界面(meta 的 `apps` 报告 installed 状态)

## 2. 架构与数据流

```
浏览器(web/* 内嵌)
   │  HTTP + 会话 Cookie
   ▼
internal/server  路由 + 鉴权中间件 + 静态文件
   │
   ▼
internal/api     Service(互斥锁保护 State)
   │  ├─ auth:登录限速 → argon2id 校验 → HMAC 会话
   │  └─ procman.Backend 接口(进程操作的唯一出口):
   │        Manager:Start 按 kind 分发并 spawn 实例进程(Setpgid 独立进程组)
   ▼
internal/store   原子写 JSON:config.json / state.json
                实例日志 → logs/<cardID>.log

client/(Wails v3 资源处理器)
   │  提供 web/* 面板与连接管理器
   ▼  /api/*、/uploads/* 代理(Go cookie jar)
远程服务端配置,或桌面端的 internal/engine 本地配置
```

关键流程:

- **添加卡片**:`api.HandleCreateCard` → kind 合法 → 应用已安装(`err.appNotFound`)→ kind 未重复(`err.duplicateKind`);默认名/图标按 kind(ComfyUI→palette, opencode→terminal, mdbook→book-open, gitvelo→git-branch, vscode→code, vscodium→code, deepseek→sparkles);mdBook 卡片额外要求 `dir` 属于 `mdbook.dirs` 下识别到的项目(`err.mdbookNoProject`)
- **启动卡片**:`api.HandleStartCard` → `Backend.Start(StartSpec)`(spec 携带卡片、目录与生效的 `Launch` 配置);comfyui 目录/解释器由 `procman.DetectComfyUIInstalls` 解析并透传桌面端模型/输入输出/额外参数;opencode/GitVelo/VS Code/VSCodium cwd=用户主目录,mdBook cwd=卡片项目目录 → spawn(`Setpgid`,日志 `<LogDir>/<id>.log`)→ 记录 `pid/port/startedAt`;opencode 用 `OPENCODE_SERVER_PASSWORD`,GitVelo 以 `--host <gitvelo.hostname>` 启动并保留自带登录,VS Code/VSCodium 用 `--connection-token`
- **状态刷新**:前端每 5 秒 `GET /api/cards`;服务端对每个卡片调 `Backend.Status(kind, pid, port)`(kill 0 + TCP 健康检查 + RSS)
- **停止**:`Backend.Stop(pid)` → 进程组 SIGTERM,5 秒宽限后 SIGKILL
- **会话失效/陈旧标签页**:API 响应带 `no-store`;前端在 focus/visibility/bfcache 时重新校验 `/api/session`,失效回登录页。应用由各自端口直接提供,停止后是浏览器自身的连接错误页
- **应用直连 URL**:Narthex **不再反向代理**受管应用。`api.instanceURL` 返回应用自身 `http://<host>:<port>/`(`Config.InternalAddress` 优先,否则请求主机);mdBook/GitVelo/opencode 打开各自端口;DeepSeek Harness 默认 `deepseek.hostname=0.0.0.0`,因 dsh 拒绝通配会解析为具体局域网 IPv4;卡片 URL 追加 dsh 每次启动的 `?token=`(从卡片日志偏移解析、内存缓存、卡片展示)
- **客户端打开交接**:原生客户端无法把 Go cookie jar 共享给系统浏览器,因此 `POST /api/launch` 为运行中的卡片生成一次性、2 分钟有效的票据;客户端用系统浏览器打开 `GET /api/launch/claim?ticket=...`,领取端点写入普通会话 Cookie 并重定向到卡片 URL。票据存于 `Service.launchTickets`(一次性,创建/领取时清理过期项),不落盘
- **重启恢复**:state.json 持久化 pid/port,重启后按存活检测懒恢复;进程已死则显示「已停止」;桌面应用已在运行(单实例移交)时,`appProcessRunning`(pgrep)兜底识别
- **改密码/改用户名**:`narthex passwd` 与 `narthex reset-auth` 重算 argon2id 哈希并**旋转 `sessionSecret`**(所有已签发会话失效),同时用新密钥**重新加密**存储的用户名(见 `secretbox`);serve 启动时读取配置,故 CLI 修改需重启 serve 生效;顶栏「账号」页面(`/api/account`)修改则直接更新内存与磁盘,立即生效

## 3. 文件地图

| 路径 | 职责 |
|---|---|
| `cmd/narthex/main.go` | 入口:serve/setup/passwd/reset-auth/autostart;`serve` 委托 `internal/engine`,打印首次凭据、检测应用与局域网地址;`cmdAutostart`;注入 `svc.Restart` |
| `internal/engine/engine.go` | 共享 serve 启动流程:配置/首次运行/密钥、`store.LoadState`、`procman.Manager`、`api.Service`、`server.Server`、监听绑定、`Info`、`SessionToken`、`ErrAlreadyRunning`;导出 `DetectedApps`/`ResolveFromDir`/`DataDirFor` |
| `internal/account/account.go` | CLI、API 与 engine 共用的用户名加解密与会话密钥轮转辅助 |
| `internal/api/launch.go` | 一次性浏览器交接票据(`POST /api/launch`、公开 `GET /api/launch/claim`) |
| `client/` | 独立 Go module(`narthex/client`):Wails v3 应用、资源处理器/代理、配置、加密会话存储、连接管理器 UI、平台本地引擎桩 |
| `client/manager.go`/`api.go`/`proxy.go` | 配置选择、管理器 API、CSRF 令牌、服务端 API 代理与请求头/Cookie 改写、`/__client/` UI |
| `client/local_service.go` | 本地服务状态、搭建结果类型、局域网地址与端口辅助 |
| `client/local_desktop.go` | 桌面端搭建/重配、启停/重启、launchd 自启与自动会话;按配置绑定 127.0.0.1 或 0.0.0.0 |
| `client/serve_desktop.go` | launchd 使用的无界面 `serve` 模式:不启动 Wails UI,直接运行 `internal/engine` |
| `client/local_mobile.go` | 登录型桩:移动端/Windows 不提供搭建、自启或本地引擎 |
| `client/frontend/dist/` | 连接管理器:本地服务搭建/管理、远程服务端登录、注入面板的 badge、客户端 i18n 文案 |
| `internal/api/service.go` | `Service`、登录/会话/meta/settings/account、CardView;`HandleMeta` 返回 `apps` 与 `lanUrls`;`instanceURL` 返回应用自身端口(`InternalAddress` 优先,VS Code 系 `?tkn=`,DSH `?token=`);`CardView.APIURL` 暴露 opencode 直连;`deepseekTokenLocked`;`Restart`/`BootID`/`HandleRestart`/`HandleSession`;`Shutdown` 取消安装/更新 |
| `internal/api/handlers.go` | 卡片 CRUD/启停/排序;`appInstalled`;默认名/图标;`HandlePatchCard` 编辑名称/图标/背景、自定义启动配置与更新;轮询刷新状态 |
| `internal/api/mdbook.go` | `HandleMdbookProjects`(GET:配置目录 + 识别到的书籍)与 `HandleMdbookCreate`(POST:在配置目录下执行 `mdbook init`,含名称/存在性校验) |
| `internal/api/uploads.go` | 背景图上传/删除/枚举、扩展名白名单、上传静态目录 |
| `internal/api/autostart.go` | `HandleAutostart`:GET(状态)/ POST(install/uninstall)用户级 serve launchd 任务;状态响应带 `brewManaged`(已安装 narthex 的 `brew services` 任务),此时 POST install 返回 409(`err.autostartBrewManaged`)、前端禁用开关——uninstall 保留可用于清理 |
| `internal/api/json.go` | JSON 读写辅助;所有 API 响应都带 `Cache-Control: no-store`,避免鉴权状态被缓存重放 |
| `internal/auth/password.go` | argon2id 哈希/校验、随机密码生成 |
| `internal/auth/session.go` | HMAC-SHA256 无状态会话(Sign/Verify;TTL 由配置决定) |
| `internal/auth/ratelimit.go` | 内存固定窗口限速(含 Reset) |
| `internal/autostart/autostart.go` | macOS launchd 安装/卸载/查询/重启(用户级 serve);纯函数 `Label`/`PlistPath`/`Render` 加副作用 `Install`/`Uninstall`/`Status`/`Restart`(`launchctl kickstart -k`),通过包级函数变量接缝(`fnBootstrap`/`fnKickstart` 等)便于测试;非 darwin 返回 `ErrUnsupportedOS`;`BrewManaged` 检测已安装的 `brew services` 任务(`homebrew.mxcl.narthex` plist,查用户 LaunchAgents 与根 LaunchDaemons 两个作用域——用 plist 存在性而非进程溯源,因为要防的冲突是「已启用」状态) |
| `internal/restart/restart.go` | `Self()`:解析 `os.Executable()`(`EvalSymlinks`+`Abs`)后以保留 argv/env 的 `syscall.Exec` 原地重执行(非 launchd 场景的回退);`execve` 为测试接缝 |
| `internal/i18n/i18n.go` | CLI/API 消息目录(en / zh-CN / zh-TW),`T(lang, key)` 翻译 + en 回退 |
| `internal/procman/backend.go` | `Backend` 接口与 `Status`;`StartSpec` 携带卡片、工作目录与 `Launch` 配置 |
| `internal/procman/lookpath.go` | CLI 探测:`lookPath` 在 `exec.LookPath` 未命中时回退已知 Homebrew bin 目录(`/opt/homebrew/bin`、`/usr/local/bin`,Linux 追加 linuxbrew 目录)——launchd 启动的 serve(`brew services`/内置自启)PATH 只有系统目录,没有回退时所有 CLI kind 都会误报未安装;`childPathEnv` 把这些真实存在的目录追加到子进程 `PATH`(既有条目顺序不变,no-open 仍在最前)——否则 `#!/usr/bin/env node` 这类 Node-shebang CLI 会启动即报 `env: node: No such file or directory` |
| `internal/procman/launch.go` | 统一启动注册表:每个 kind 映射到一个 `prepare` 函数,生成 `PreparedLaunch`(path/args/env/dir/port,可选 `OnExit`/`AfterStart`/`Cleanup`);`Manager.Start` 统一负责 spawn/日志/进程组 |
| `internal/procman/manager.go` | `Manager` 字段/日志/进程原语:`spawn`(进程组+日志+`childPathEnv` PATH 注入+可选退出回调)、`Stop`(SIGTERM→SIGKILL)、`Status`(Alive + TCP 健康检查)、`Alive`、`FreePort`/`freePortIn` |
| `internal/procman/app.go` | `.app` 检测(`detectAppBundle`:env 覆盖 + `/Applications` + `~/Applications`) |
| `internal/procman/comfyui.go` | ComfyUI 服务器启动(`main.py --port --listen`,python 解析 `standalone-env`/`.venv`/PATH)、`comfyLaunchArgs`(透传桌面端共享模型配置 `--extra-model-paths-config`、共享/实例输入输出目录、`launchArgs`)、`DetectComfyUIInstalls`(从 `installations.json` 解析代码目录,`NARTHEX_COMFY_DESKTOP_DIR` 可覆盖)、`DetectComfyUIApp`(`Comfy Desktop.app`,`NARTHEX_COMFY_APP_DIR` 可覆盖) |
| `internal/procman/opencode.go` | opencode web 启动:v2 为 `opencode serve --port --hostname`,v1 为 `opencode web --port --hostname`(按 `opencode --version` 选择子命令,v2 移除了 `web`),cwd=项目目录,`OPENCODE_SERVER_PASSWORD` 注入 basic-auth;`DetectOpencode`(PATH 查找 `opencode`,`NARTHEX_OPENCODE_BIN` 可覆盖) |
| `internal/procman/mdbook.go` | mdBook 启动:`mdbook serve --port --hostname`,cwd=书籍项目目录;`DetectMdbook`(PATH 查找 `mdbook`,`NARTHEX_MDBOOK_BIN` 可覆盖);`DetectMdbookProjects`(对配置目录做一层扫描识别 `book.toml`);`CreateMdbookProject`/`ValidBookName`(`mdbook init --force --ignore none`,非交互) |
| `internal/procman/gitvelo.go` | GitVelo 启动:`gitvelo serve --host <配置> --port <n>`(自带登录),cwd=用户主目录;`DetectGitvelo`(PATH/`NARTHEX_GITVELO_BIN`) |
| `internal/procman/vscode.go` | VS Code/VSCodium web 启动:`<code|codium> serve-web --host --port --connection-token --server-data-dir --accept-server-license-terms`(经 `startCodeServe`),cwd=用户主目录,子进程 PATH 前置 no-open 目录;`seedMachineSettings` 把配置的 JSON 文件中缺失的键补齐到 `<server-data-dir>/data/Machine/settings.json`(已有键不覆盖);`DetectVSCode`(PATH 查找 `code`,`NARTHEX_VSCODE_BIN` 可覆盖)、`DetectVSCodium`(PATH 查找 `codium`,`NARTHEX_VSCODIUM_BIN` 可覆盖)——两个独立类型,各有独立服务端数据目录(`VscodeDataDir`/`VscodiumDataDir`)与 Machine 设置文件(`VscodeMachineSettingsFile`/`VscodiumMachineSettingsFile`) |
| `internal/procman/deepseek.go` | DeepSeek Harness web 启动:`dsh --profile web --patch <配置>/logs/dsh-web.patch.yml --host <DeepseekBindHost> --port <n> --no-open`(cwd=用户主目录);生成的补丁禁用自适应 `directory-picker` 行并挂载 `dsh-host-directory-picker-browse` 及其客户端界面,使「添加工作区」使用应用内浏览器而不是宿主机屏幕上的系统原生选择器;`DetectDeepseek` 依次解析 `NARTHEX_DEEPSEEK_BIN`、PATH 上的 `dsh`、`DeepSeek Harness.app` 内置 CLI(`/Applications` 或 `~/Applications`;`NARTHEX_DEEPSEEK_APP_DIR` 为独占的应用包覆盖);`DeepseekToken` 从记录的日志偏移之后解析 `dsh web: ...?token=` |
| `internal/procman/probe.go` | TCP 健康检查、内存(macOS `ps` / Linux `/proc`) |
| `internal/server/server.go` | 路由、鉴权中间件、`go:embed` 静态资源与上传缓存 |
| `internal/secretbox/secretbox.go` | 用户名静态加密:AES-256-GCM,密钥由 `sessionSecret` 经 HMAC-SHA256 派生;`Encrypt`/`Decrypt`/`DeriveKey` |
| `internal/store/store.go` | 配置/状态结构(端口范围,不含网关端口/代理模式)、原子写、配置目录;`ExpandPath`;`LoadState` 去重 |
| `internal/termios/*` | 无回显密码读取(unix termios + 其他平台回退) |
| `web/web.go` | `//go:embed` 前端全部资产 |
| `web/index.html`、`app.css`、`app.js` | 单页前端:登录/仪表盘/卡片/弹窗;添加类型与 mdBook 项目步骤;共享背景;opencode 可复制 API 行;内置只读/自定义可编辑;拖拽排序;设置重启按钮 |
| `web/i18n.js` | 前端消息目录(en/zh-CN/zh-TW)、`t()`、`applyI18n()`、`data-i18n` 应用 |
| `web/assets/icons/*.svg` | 38 个 Lucide 图标(ISC) |
| `web/assets/backgrounds/*.jpg` | 8 张背景图(picsum/Unsplash) |
| `scripts/download-assets.sh` | 下载素材(已提交仓库,构建离线可用) |
| `scripts/smoke-test.sh` | 端到端冒烟:local/passwd/账号轮转 + comfyui/opencode/gitvelo/deepseek/mdbook/vscode/vscodium 生命周期 + mdbook projects + autostart 错误路径(假 .app/CLI,不触碰真实应用) |

## 4. 环境要求

- Go ≥ 1.26(`go.mod` 声明 `go 1.26`)
- 运行时:被管理的应用(`Comfy Desktop.app` 位于 `/Applications` 或 `~/Applications`,或经 `NARTHEX_COMFY_APP_DIR` 指定;`opencode` CLI 位于 PATH,或经 `NARTHEX_OPENCODE_BIN` 指定;`mdbook` CLI 位于 PATH 且 `mdbook.dirs` 非空,或经 `NARTHEX_MDBOOK_BIN` 指定;`gitvelo` CLI 位于 PATH,或经 `NARTHEX_GITVELO_BIN` 指定;`code` CLI 位于 PATH,或经 `NARTHEX_VSCODE_BIN` 指定;`codium` CLI 位于 PATH,或经 `NARTHEX_VSCODIUM_BIN` 指定;`dsh` CLI 位于 PATH,或 cask 安装的 `DeepSeek Harness.app`(经 `NARTHEX_DEEPSEEK_BIN`/`NARTHEX_DEEPSEEK_APP_DIR` 指定));构建与测试不需要
- macOS(开发环境)或 Linux;测试脚本依赖 `bash`、`curl`、`python3`
- serve 由 launchd(`brew services`/内置自启)启动时 PATH 只有 `/usr/bin:/bin:/usr/sbin:/sbin`;CLI 类应用(opencode/mdbook/gitvelo/vscode/vscodium/deepseek)与 ComfyUI python 均经 `procman.lookPath` 解析,PATH 未命中时回退已知 Homebrew bin 目录,不依赖用户 shell 的 PATH;被 spawn 的子进程还会经 `procman.childPathEnv` 追加这些真实存在的目录——lookPath 的回退救不了「CLI 再去调用自己的解释器」的情况(Node-shebang CLI 的 `#!/usr/bin/env node`)

## 5. 复现步骤(从零到可用)

```bash
git clone <repo> && cd Narthex
go mod tidy              # 仅拉取 golang.org/x/crypto
make build               # → build/narthex(单一二进制,无需其他文件)
./build/narthex setup      # 交互式设置密码 → ~/.config/narthex/config.json
./build/narthex serve      # → http://127.0.0.1:9090
```

非交互: `./build/narthex setup --random --force`(打印随机密码);登录用户名默认 `narthex`,可用 `--username` 指定。
改密码/用户名:`./build/narthex passwd` 或 `reset-auth`(旋转 sessionSecret,重启 serve 生效)。
serve 启动时打印 `detected apps: ...`,只有检测到的应用才能在界面添加卡片。

## 6. 验证清单(改动后必须执行)

1. `gofmt -l .` 无输出
2. `go vet ./...` 无警告
3. `go test ./...` 全过:auth、secretbox、i18n、procman(生命周期/健康/opencode/mdbook/gitvelo 直连/vscode·vscodium/deepseek 令牌)、store、autostart、restart,以及 api(鉴权/CRUD/meta/内部地址/各 kind 直连 URL/mdbook projects/会话 bootId/restart/launch 票据)
4. `make smoke` 输出 `SMOKE OK`:local 全流程 + 密码/账号轮转 + 各应用卡片生命周期 + mdbook projects + autostart 错误路径 + restart 鉴权
5. 客户端改动需执行 `cd client && go test ./...` 与 `make client`(Wails 构建);测试覆盖资源路由、请求头/Cookie 改写、CSRF、配置、本地搭建/重配(局域网、生成/保留密码、端口占用)、登录 API、进程内引擎,以及真实登录/启动/交接的端到端流程
6. 前端改动需人工验证:登录页、卡片增删改、启停、添加弹窗可用性、共享背景、应用直连打开(opencode basic auth/GitVelo 登录/DSH 令牌)、opencode API 行、≤768px 移动端布局

## 7. 约定(必须遵守)

- **依赖铁律**:服务端 module 仅允许 `golang.org/x/crypto`(官方)。新增服务端依赖前须在本节更新理由;优先标准库实现(参考 `internal/termios` 自实现无回显读取)。`client/` module 是唯一允许使用 Wails v3 的位置;禁止从 `cmd/narthex`/`internal/*` 导入
- **客户端代理边界**:Wails webview 不得持有服务端会话 Cookie;`client/proxy.go` 剥离 Cookie、Go jar 保存、改写 Origin/Sec-Fetch-Site/Host;客户端 POST 校验 `X-Narthex-Client`
- **客户端 i18n**:连接管理器使用 `client/i18n.go` 自带的三语目录;面板仍使用 `web/i18n.js`。新增管理器文案写入 `clientMessages`,不要污染服务端目录
- **客户端打开链接**:「打开」走 `POST /api/launch` → claim URL,重定向到应用直连 URL;不要把面板密码放进 URL
- **移动端**:iOS/Android 仅**登录**,不得暴露本地服务搭建/进程管理;Windows 构建同样仅登录(服务端进程组依赖 Unix)
- **桌面搭建**:`SetupLocal` 先写入服务端配置(端口、hostname、用户名、密码哈希、会话密钥)再启动 engine;密码留空表示保留已有哈希,仅在首次搭建时生成。局域网模式写 `0.0.0.0`,仅本机写 `127.0.0.1`。首次启动不得静默创建随机本地服务,应显示搭建流程
- **客户端自启**:macOS 任务运行客户端二进制自身的无界面 `serve` 模式(`client/serve_desktop.go`),因此 launchd 可在无 GUI 时维持服务。嵌入服务设置 `AutostartDisabled`(面板开关会错误地安装 CLI 任务)且 `Restart` 为 nil;自启由管理器负责。Linux 暂未集成自启(按钮隐藏),使用 systemd 或保持客户端开启
- **无注释噪音**:代码不加装饰性注释,只写解释「为什么」的注释
- **状态文件格式**:`state.json` 的 `Card` 字段变更属破坏性变更——新字段必须带 `omitempty` 或有向后兼容的默认值处理(`store.LoadState` 内);不要重命名已有 JSON 字段
- **API 变更**:所有 `/api/*`(除 login/session/logout)必须保持鉴权;新增端点注册在 `internal/server/server.go` 的 protected mux;前端与之同步
- **并发**:所有读写 `Service.State` 的处理器必须先 `s.mu.Lock()`;进程操作(Start/Stop)在持锁状态下执行,避免同卡片并发启停
- **进程操作唯一出口**:任何启动/停止/状态查询必须走 `procman.Backend` 接口,禁止在 api/server 层直接调 `os/exec` 或 `procman` 包内函数
- **改密码必轮转**:`passwd`/`reset-auth`/`/api/account` 必须同时旋转 `sessionSecret` 并**重新加密** `usernameEnc`(两者耦合,见 `secretbox`);只改 `passwordHash` 不改 secret 会被视为缺陷
- **用户名只存密文**:配置中禁止明文用户名;新账号/改账号一律 `secretbox.Encrypt`,读取走 `account.ResolveUsername`/`secretbox.Decrypt`(变更走 `account.RotateSecret`);用户名仅解密后驻留内存(api.Service.Username)
- **settings 语义**:`POST /api/settings` 逐字段应用——`language`/`pageBackground` 空串不改;`slogan` 为 `*string`(`nil` 不改,`""` 关闭,≤80);`internalAddress` 为 `*string`(`nil` 不改,空串清除,≤253);未设置 slogan 按当前语言回退
- **内部组网地址**:`Config.InternalAddress` 配置后,卡片「打开」URL(`api.instanceURL`)优先使用该地址代替请求主机;地址可含端口(经 `net.SplitHostPort` 判断,带端口则原样使用、不带端口则拼接卡片端口);前端「设置」弹窗的输入框占位符显示当前访问主机(`window.location.host`),输入防抖保存(见 `web/app.js`)
- **i18n 铁律**:所有用户可见文案(CLI、API 错误、前端)必须经 `i18n.T`/`t()`,禁止硬编码;`internal/i18n` 的完整性单测会自动发现缺译(三种语言必须齐全)
- **上传安全**:`/api/uploads` 仅接受 jpg/png/webp、≤15MB、文件名随机 hex;`/uploads/` 静态服务必须拒绝路径穿越与未知扩展名(见 `server.uploadsHandler` 与 `api.UploadExt`)
- **新增语言步骤**:在 `internal/i18n` 三个语言 map 补齐全部 key → `web/i18n.js` 三字典补齐 → `i18n.Parse` 常量白名单加入新语言 → `index.html` 语言下拉加选项 → 双语文档更新
- **kind 语义**:内置卡片以 `Kind` 为唯一标识(`comfyui`/`opencode`/`mdbook`/`gitvelo`/`vscode`/`vscodium`/`deepseek`),每类至多一张;`custom` 自定义卡片以 `ID` 为唯一标识且可重复。创建时校验内置应用已安装(400 `err.appNotFound`)与 kind 未重复(409 `err.duplicateKind`);自定义卡片携带 `Card.Custom`(程序/命令/端口/代理/安装)并跳过应用检测。内置卡片**不存储路径**,安装目录在启动时由检测函数解析(**例外**:mdBook 卡片将所选书籍项目存入 `Card.Dir`,创建时须通过 `mdbook.dirs` 下检测到的项目校验)
- **comfyui 服务器启动**:经 `procman.startComfyUI`(spawn `<python> main.py --port <n> --listen <host>`,cwd=安装代码目录,Setpgid),参数由 `procman.comfyLaunchArgs` 按 `installations.json` 中匹配的实例记录补齐——共享模型配置 `--extra-model-paths-config`(优先 `instance-model-paths/<id>.yaml`,回退 `shared_model_paths.yaml`)、`--input-directory`/`--output-directory`(读 `settings.json`,`useSharedInput/Output=false` 时用实例字段)、实例 `launchArgs`;代码目录无匹配记录时不加任何桌面参数;`appInstalled` 要求 `DetectComfyUIApp()` 与 `DetectComfyUIInstalls()` 均非空;监听地址与端口范围来自 `Config.ComfyUI`(`0.0.0.0` 默认,局域网可访问)
- **opencode web 启动**:`procman.startOpencode`;要求 CLI 已安装;**必须设置 `OPENCODE_SERVER_PASSWORD`**(监听 `0.0.0.0`);密码生成持久化并展示;卡片打开直连端口,basic auth 由浏览器处理;`CardView.APIURL` 为同一端点
- **mdBook 服务器启动**:`procman.startMdbook`;要求 CLI 与 `mdbook.dirs`;卡片 `dir` 必须属于识别项目;新建书籍经 `CreateMdbookProject`;卡片打开 mdBook 自身端口
- **GitVelo web 启动**:`procman.startGitvelo` 运行 `gitvelo serve --host <gitvelo.hostname> --port <n>` 并保留自带登录,卡片打开直连端口;不再有 `--no-auth` 模式
- **VS Code web 启动**:经 `procman.startVSCode`(spawn `code serve-web --host <h> --port <n> --connection-token <t> --server-data-dir <d> --accept-server-license-terms --disable-telemetry`,cwd=用户主目录,Setpgid,子进程 PATH 前置 no-open 目录);`appInstalled` 要求 `DetectVSCode()` 非空;**必须带 `--connection-token`**——服务绑定 `0.0.0.0`,无令牌即局域网裸奔。令牌首次 serve 时生成并持久化到 `Config.Vscode.ConnectionToken`,经 `CardView.Password` 展示在卡片上(无用户名);卡片「打开」URL 经 `api.instanceURL`/`api.codeToken` 内嵌令牌(`?tkn=`),因为无令牌时服务端返回 403(浏览器首次加载时种下认证 Cookie)。`--server-data-dir` 来自 `Config.Vscode.DataDir`(默认 `<配置目录>/vscode-data`,会展开 `~/`)并固定服务端数据:浏览器*用户*设置存在浏览器(IndexedDB)且可能被淘汰(隐私窗口、Safari ITP),所以需要持久的设置应写入服务端 Machine 设置;设置 `Config.Vscode.MachineSettingsFile` 后,其键会在启动前补齐到 `<data-dir>/data/Machine/settings.json`(仅补缺失键,远程设置的改动优先)。把 `DataDir` 指向另一个服务端的目录(如 `~/.vscodium-server`)可与手动启动的实例共用服务端状态。监听地址与端口范围来自 `Config.Vscode`(`0.0.0.0`/`[4700, 4899]` 默认)
- **VSCodium web 启动**:经 `procman.startVSCodium`(spawn `codium serve-web --host <h> --port <n> --connection-token <t> --server-data-dir <d> --accept-server-license-terms --disable-telemetry`,cwd=用户主目录,Setpgid,子进程 PATH 前置 no-open 目录);`appInstalled` 要求 `DetectVSCodium()` 非空;令牌首次 serve 时生成并持久化到 `Config.Vscodium.ConnectionToken`,经 `CardView.Password` 展示在卡片上(无用户名),「打开」URL 同样携带令牌。它与 VS Code 是完全独立的类型(独立配置/令牌/端口分配/`--server-data-dir` 取自 `Config.Vscodium.DataDir`/`Config.Vscodium.MachineSettingsFile`),可同时运行。监听地址与端口范围来自 `Config.Vscodium`(`0.0.0.0`/`[4700, 4899]` 默认,启动时自动挑空闲端口)
- **DeepSeek Harness web 启动**:`procman.prepareDeepseek` 绑定 `DeepseekBindHost(Config.Deepseek.Hostname)`(默认 `0.0.0.0`,因 dsh 拒绝通配会解析为具体局域网 IPv4);卡片 URL 携带日志中解析的每次启动令牌(`?token=`,缓存不落盘),并在卡片展示;令牌每次启动变化
- **自定义卡片**:`ExecMode` 为 `args`/`shell`;`{port}`/`{host}` 与 `PORT`/`NARTHEX_HOST`;`PortMode` 为 `auto`/`fixed`/`none`;卡片打开应用直连 URL(none 无 URL);安装命令串行执行;更新命令;拒绝不安全跨源写请求。
- **端口约定**:comfyui [4100,4299]、opencode [4300,4499]、mdbook [4500,4699]、gitvelo [5400,5599]、vscode [4700,4899]、vscodium [4700,4899]、deepseek [4900,5099]、custom [5600,5799];禁止写死;健康检查对通配绑定拨测回环,对具体/局域网绑定拨测该地址

## 8. 常见扩展点

- **新增受管应用**:在 `procman` 增加检测与启动分支、`store` 增加 kind 常量、`api.kindLabel`/`defaultIcon`、前端 `ALL_KINDS` 与 `modal.kind<kind>Desc`;卡片打开应用自身端口
- **新增客户端界面**:连接管理器是 `client/frontend/dist/` 下的纯 HTML/CSS/JS,经 `client/proxy.go` 的 `/__client/` 提供;管理器文案加入 `client/i18n.go`。仅面板需要的集成写进 `client/frontend/dist/badge.js`(由 `injectClientScripts` 注入),不要改 `web/app.js`
- **新增素材**:加入 `web/assets/`,重新 build(embed 自动包含);图标/背景清单由 `/api/meta` 运行时读取
- **中/英文文档**:改根 `README.md`(英文)与 `docs/README.zh-CN.md`(中文)成对更新;`docs/agents/AGENTS.*` 同理;根 `AGENTS.md` 仅做指针

## 9. 已知限制

- 只管理由 Narthex 启动的实例进程;外部自行启动的同端口服务不在卡片状态内
- 内存值取进程 RSS,不含子进程总和
- 会话为无状态签名 Cookie,注销后 30 天(默认,`sessionTTLHours` 可调)内签名仍有效(属可接受的权衡;如需立即失效可旋转 `sessionSecret`)
- 改密码后需重启 `narthex serve` 才生效(sessionSecret/passwordHash 启动时读入内存);页面内改账号(`/api/account`)即时生效无需重启
- ComfyUI 服务器由 Narthex 直接以 `python main.py` 启动,与 ComfyUI Desktop 窗口相互独立;若用户同时运行桌面应用,其内嵌服务器端口(8000–9000 区间)不受 Narthex 管理
- 受管应用均直接打开自身端口,其它设备必须能访问这些端口;DeepSeek Harness 默认通配地址会解析为具体局域网 IP(无则回环);自动选择不合适时请显式设置 `deepseek.hostname`
- 移动端仅登录,不能托管本机应用;系统浏览器与客户端是不同进程,因此「打开」使用一次性交接而不是共享 Cookie
- 桌面端登录自启目前仅 macOS 支持;Linux 需使用 systemd 或保持客户端开启。未开启自启时,客户端退出会同时停止窗口内服务
