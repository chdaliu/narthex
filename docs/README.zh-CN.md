# Narthex — 轻量应用启动面板

输入用户名与密码后,在 Web 端一键启动/停止本机的应用(**ComfyUI 服务器**、**opencode web**、**mdBook 文档**、**GitVelo Web**、**VS Code/VSCodium web**、**DeepSeek Harness web**)并直达其网页界面。同一套面板也以 **Wails v3 桌面/移动客户端**提供:桌面端可搭建并托管本地服务,手机(不在手机上托管服务)通过局域网登录 Narthex 服务端。每类应用最多一张卡片,以应用类型为唯一标识:可查看运行状态与内存占用,一键启动/停止;卡片图标与背景可编辑。界面为简约玻璃拟态设计(透明 + 背景图),适配各种设备屏幕。

## 特性

- **超级轻量**:单一静态二进制,前端与素材经 `go:embed` 内嵌,空闲内存 ~10 MB;服务端除 `golang.org/x/crypto` 外零依赖(可选 Wails 客户端是独立 Go module)
- **原生客户端(Wails v3)**:桌面(macOS/Linux/Windows)与移动端(iOS/Android)。桌面端负责搭建/托管本地服务(端口、局域网、账号密码、可选自启),也可登录其它服务端;移动端仅登录。客户端内嵌同一套面板,API 经客户端代理到所选服务端;卡片「打开」使用一次性交接,让系统浏览器获得会话而无需在 URL 中暴露凭据
- **卡片管理**:图标(38 个 Lucide 图标)与背景(8 张免费图片)可编辑;每个内置应用类型(`comfyui` / `opencode` / `mdbook` / `gitvelo` / `vscode` / `vscodium` / `deepseek`)一张卡片,并支持任意数量的**自定义**卡片(仅 mdBook 卡片含项目目录,自定义卡片保存自己的程序与命令)
- **内置预设**:内置卡片与自定义卡片走同一套启动管线,但程序/命令/端口/反代配置是**只读预设**(在详情弹窗中展示)。编辑弹窗只显示该类型允许修改的项——名称、图标、背景、该类型原本就支持的反代/网关设置以及更新命令;安装功能仅自定义卡可用。API 会拒绝修改被锁定的启动字段
- **一键更新**:所有卡片都可保存更新命令(默认 `brew upgrade `),在详情弹窗中显示并可一键执行。运行中的卡片会先二次确认;输出写入 `logs/<卡片ID>-update.log`
- **应用检测**:启动时自动检测已安装的应用;**未安装的不显示**添加入口,无法创建/启动对应卡片
  - `comfyui` 卡片启动 **ComfyUI 服务器**(`python main.py --port <n> --listen 0.0.0.0`),代码目录与解释器从 ComfyUI Desktop 的安装记录解析(`installations.json`,可用 `NARTHEX_COMFY_DESKTOP_DIR` 覆盖);服务器沿用桌面端的存储:透传共享模型路径配置(`--extra-model-paths-config`,因此在桌面端下载的模型无需重新下载即可见)、共享或实例各自的输入/输出目录,以及实例的额外启动参数(如 `--enable-manager`);端口在可配置范围(默认 4100–4299)内自动分配,监听 `0.0.0.0` **支持局域网访问**——「打开」按钮本机为 `http://127.0.0.1:<port>/`,其它设备为 `http://<面板主机>:<port>/`
  - `opencode` 卡片启动 **opencode web 界面**(`opencode serve --port <n> --hostname 0.0.0.0`;opencode v2 移除了 `web` 子命令,v1 CLI 仍以 `opencode web --port <n> --hostname 0.0.0.0` 启动),在浏览器中进行 AI 编程;端口在可配置范围(默认 4300–4499)内自动分配,监听 `0.0.0.0` **支持局域网访问**。因服务绑定非回环地址,首次启动会**自动生成并持久化一个随机密码**(`OPENCODE_SERVER_PASSWORD`,用户名 `opencode`),**用户名、密码与直连 API 地址都显示在卡片详情弹窗中、可点击复制**,serve 首次生成时也会打印。浏览器不直连 opencode:**「打开」URL 指向 narthex 网关**(固定端口 `opencode.gatewayPort`,默认 4399,凭 narthex 会话鉴权;被占用时自动改用空闲端口),由服务端注入 basic-auth 凭据——既无原生弹框,也不会因 opencode 的 `crossorigin` 资源缺陷而白屏。网关监听在整个 serve 生命周期内绑定,因此陈旧的 opencode 标签页总能得到响应(会话失效时重定向登录页,或本地化的「opencode 未运行」页并跳回面板),而不会连接被拒白屏;仅在 opencode 卡片运行时才进行代理。卡片详情弹窗中的 **「API」行**是直连 `http://<主机>:<端口>/` 端点(同一密码),因此 `opencode attach http://<主机>:<端口> --password <密码>`、SDK 等远程客户端可继续使用;启动时**不会在宿主机自动弹出浏览器**——通过「打开」按钮进入
  - `mdbook` 卡片启动 **mdBook 文档服务器**(`mdbook serve --port <n> --hostname 0.0.0.0`);该类型仅在 **`mdbook` CLI 已安装且配置了 `mdbook.dirs`** 时显示。选择该类型后,会列出各配置目录下**一层深度**内识别到的书籍项目(含 `book.toml` 的目录),也可在配置目录下**新建书籍**(`mdbook init`);所选项目目录存入卡片。书籍在面板监听上以**同源 `/mdbook/` 路径反向代理**(经 narthex 会话鉴权),因此与面板同一主机/端口/反向代理即可访问——无需额外暴露端口
  - `gitvelo` 卡片启动 **GitVelo Web 服务**(`gitvelo serve --no-auth --host 127.0.0.1 --port <n>`)——在浏览器中管理 Git 仓库;该类型在 **`gitvelo` CLI** 已安装时显示。默认关闭 GitVelo 自带登录、仅监听回环地址,「打开」URL 指向 **narthex 网关**(固定端口 `gitvelo.gatewayPort`,默认 26101,凭 narthex 会话鉴权;被占用时自动改用空闲端口),因此打开卡片**无需输入 GitVelo 账号密码**,无鉴权的端口也不会暴露到网络。卡片编辑弹窗中的**反向代理开关**可切换到直连模式:服务改为监听 `gitvelo.hostname`(默认 `0.0.0.0`)并使用 GitVelo 自带登录,「打开」直连其端口。由于该开关会改变服务启动方式,**只能在卡片停止时切换**。直连模式请使用你的 GitVelo Web 账号登录(若尚未设置,首次启动生成的初始密码会打印到 `logs/<卡片ID>.log`,也可用 `gitvelo web passwd` 设置)
  - `vscode` 卡片启动 **VS Code Web 服务器**(`code serve-web --host 0.0.0.0 --port <n> --server-data-dir <目录>`);该类型在 **`code` CLI** 已安装时显示。因服务绑定非回环地址,首次启动会**自动生成并持久化一个连接令牌**(`vscode.connectionToken`),**显示在卡片上、可点击复制**,且「打开」URL 会带上令牌(`?tkn=`),首次加载浏览器即自动认证;不预先选择文件夹,浏览器中可浏览服务器文件系统打开文件夹
  - `vscodium` 卡片启动 **VSCodium Web 服务器**(`codium serve-web --host 0.0.0.0 --port <n> --server-data-dir <目录>`),与 VS Code 相互独立,两者可同时建卡运行;该类型在 **`codium` CLI** 已安装时显示,令牌独立生成并持久化(`vscodium.connectionToken`),「打开」URL 同样携带令牌。`--server-data-dir` 固定**服务端**数据;要跨浏览器/隐私窗口/Safari 存储淘汰地保存设置,请写入**服务端 Machine 设置**——把 `vscode.machineSettingsFile`/`vscodium.machineSettingsFile` 指向一个 JSON 种子文件(其缺失的键会补进 `<server-data-dir>/data/Machine/settings.json`,目标已有键不覆盖),或使用 **Preferences → Open Remote Settings**。注意:浏览器*用户*设置不存在服务端,可能被淘汰(见常见问题)
  - `deepseek` 卡片启动 **DeepSeek Harness Web 界面**(`dsh --profile web --patch <配置>/logs/dsh-web.patch.yml --host 127.0.0.1 --port <n> --no-open`)——在浏览器中使用基于插件的 AI 智能体。该类型在 PATH 中存在 **`dsh` CLI**,或通过 Homebrew cask 安装了 **DeepSeek Harness 桌面应用**时显示(自动使用应用内置的 CLI)。dsh 拒绝通配绑定,因此服务始终监听回环地址并置于 **narthex 网关**之后(`deepseek.gatewayPort`,默认 26102,凭 narthex 会话鉴权;被占用时自动改用空闲端口)。补丁把工作区选择固定为**应用内目录浏览器**(自适应选择器原本会在宿主机屏幕上打开系统原生对话框,浏览器会话无法可靠触达)。dsh 每次启动都会生成随机令牌;网关从卡片日志中读取并**服务端注入**,因此「打开」不会出现应用自身的登录页,令牌也不会暴露给浏览器。网关监听在整个 serve 生命周期内绑定,陈旧标签页会得到登录重定向或本地化的「DeepSeek Harness 未运行」页面,而不是连接被拒白屏
  - **`custom` 自定义卡片**可启动任意本地程序。添加时填写程序路径(绝对路径/`~/` 或直接从 PATH 与 `custom.pathDirs` 查找的命令名)、启动方式(参数模式或完整 `/bin/sh` 命令)、可选工作目录与端口模式(`auto` / `fixed` / `none`)。命令支持 `{port}` / `{host}` 占位符,并注入 `PORT` / `NARTHEX_HOST` 环境变量。卡片可直连打开、经面板同源 `/custom/<id>/` 反向代理,或使用独立网关端口(使用根绝对路径的应用应选独立网关)。**同源子路径模式会与 Narthex 共享 Origin**,可访问面板登录态与 API,仅应对可信应用使用。自定义卡还可启用安装命令(默认 `brew install `),支持手动安装或启动时检测不到程序自动安装,输出写入 `logs/<卡片ID>-install.log`
  - `comfyui` 检测位置:`/Applications` 与 `~/Applications`,可用 `NARTHEX_COMFY_APP_DIR` 覆盖;`opencode` 通过 PATH 检测 `opencode` CLI(可用 `NARTHEX_OPENCODE_BIN` 覆盖);`mdbook` 通过 PATH 检测 `mdbook` CLI(可用 `NARTHEX_MDBOOK_BIN` 覆盖);`gitvelo` 通过 PATH 检测 `gitvelo` CLI(可用 `NARTHEX_GITVELO_BIN` 覆盖);`vscode` 通过 PATH 检测 `code` CLI(可用 `NARTHEX_VSCODE_BIN` 覆盖);`vscodium` 通过 PATH 检测 `codium` CLI(可用 `NARTHEX_VSCODIUM_BIN` 覆盖);`deepseek` 通过 PATH 检测 `dsh` CLI(可用 `NARTHEX_DEEPSEEK_BIN` 覆盖),或检测 cask 安装的 `DeepSeek Harness.app`(可用 `NARTHEX_DEEPSEEK_APP_DIR` 覆盖应用目录)
- **实例管理**:实例进程由 Narthex 托管(独立进程组,可整树终止);状态灯 + 健康检查(TCP)+ 运行时长 + 内存(RSS);Narthex 重启后自动重新关联
- **改密码**:`narthex passwd` 重设密码并轮转会话密钥,所有会话即刻失效
- **账号管理**:顶栏「账号」独立页面或 `reset-auth` 命令可修改用户名(登录名,默认 `narthex`)与密码;用户名在配置中以 AES-256-GCM **加密存储**,密码仅存 argon2id 哈希
- **三语界面**:en(默认)/ 简体中文 / 繁體中文,启动参数或页面内下拉一键切换,CLI 提示同步三语
- **安全**:argon2id 密码哈希、HMAC 签名会话 Cookie(默认 30 天,可配置 `sessionTTLHours`)、登录限速(5 次/分钟,成功即重置)
- **响应式**:卡片网格自适应,移动端单列大触控区

## 环境要求

- Go ≥ 1.26(仅构建需要)
- 被管理应用的安装位置:
  - `comfyui` 卡片需要已安装 **ComfyUI Desktop**(`/Applications/Comfy Desktop.app` 或用户级安装,可用 `NARTHEX_COMFY_APP_DIR` 覆盖),且桌面应用里有至少一个**已安装的 ComfyUI 实例**(`installations.json`,支持目录可用 `NARTHEX_COMFY_DESKTOP_DIR` 覆盖)
- `opencode` 卡片需要已安装 **opencode CLI**(位于 PATH,可用 `NARTHEX_OPENCODE_BIN` 覆盖)
- `mdbook` 卡片需要已安装 **mdbook CLI**(位于 PATH,可用 `NARTHEX_MDBOOK_BIN` 覆盖),且配置中 `mdbook.dirs` 非空
- `gitvelo` 卡片需要已安装 **`gitvelo` CLI**(位于 PATH,可用 `NARTHEX_GITVELO_BIN` 覆盖)
- `vscode` 卡片需要已安装 **VS Code(`code`)CLI**(位于 PATH,可用 `NARTHEX_VSCODE_BIN` 覆盖)
- `vscodium` 卡片需要已安装 **VSCodium(`codium`)CLI**(位于 PATH,可用 `NARTHEX_VSCODIUM_BIN` 覆盖)
- `deepseek` 卡片需要已安装 **DeepSeek Harness 的 `dsh` CLI**(位于 PATH),或 **DeepSeek Harness 桌面应用**(`brew install --cask deepseek-harness`,自动使用应用内置 CLI;可用 `NARTHEX_DEEPSEEK_APP_DIR` 覆盖应用目录)
- macOS 或 Linux(内存读取:macOS 用 `ps`,Linux 用 `/proc/<pid>/status`)
- 可选原生客户端:Wails v3 CLI(`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`)、Go ≥ 1.26;iOS 构建需 Xcode,Android 构建需 JDK 与 Android SDK/NDK,Linux 构建需 Wails 要求的 GTK/WebKit 开发包

## 安装

**Homebrew(仅 macOS)**——预编译 arm64/amd64 二进制,无需 Go 工具链,`brew upgrade` 升级:

```bash
brew install chdaliu/tap/narthex  # 自动添加 chdaliu/tap tap
```

> Tap 仓库:[github.com/chdaliu/homebrew-tap](https://github.com/chdaliu/homebrew-tap);`Formula/narthex.rb` 的母本在本仓库 [Formula/](Formula/) 目录,每次发版后同步过去。`brew upgrade` 后需重跑一次 `narthex autostart install`——launchd 任务指向旧 Cellar 路径(见[开机自启](#开机自启))。

**从源码构建**:

```bash
make build            # 构建 build/narthex
./build/narthex serve   # 启动,默认 http://127.0.0.1:9090
```

**首次运行无需手动 setup**:若未找到配置,`serve` 会自动生成一份并设置**随机密码**(打印在终端),用户名默认 `narthex`。也可以先手动初始化:

```bash
./build/narthex setup   # 交互式设置密码,生成 ~/.config/narthex/config.json
./build/narthex serve   # 启动,默认 http://127.0.0.1:9090
```

浏览器打开 `http://127.0.0.1:9090`,输入用户名(`narthex`)与密码即可。

### setup 选项

| 选项 | 说明 |
|---|---|
| `--config <path>` | 配置文件路径(默认 `~/.config/narthex/config.json`) |
| `--password <pw>` | 非交互式设置密码 |
| `--random` | 生成随机密码并打印 |
| `--force` | 覆盖已有配置 |
| `--username <name>` | 登录用户名(默认 `narthex`),加密写入配置 |

### serve 选项

| 选项 | 说明 |
|---|---|
| `--config <path>` | 配置文件路径 |
| `--port <n>` | 覆盖配置中的监听端口 |
| `--hostname <h>` | 覆盖监听地址(`0.0.0.0` 供局域网访问) |
| `--lang <lang>` | 本次运行的语言:`en`(默认)/`zh-CN`/`zh-TW`,覆盖配置值 |

启动时会打印检测到的应用,例如 `detected apps: ComfyUI, opencode, MdBook, GitVelo, VS Code, VSCodium, DeepSeek Harness`;未安装的应用不会显示在界面中。

> 常驻运行:macOS 用 `narthex autostart install`(launchd),见[开机自启](#开机自启);Linux 用 systemd 或 `nohup ./build/narthex serve &`。
> 重复启动:若端口上已有 narthex 在运行,serve 会提示「已在运行」并正常退出,不会报错。

### 语言切换

- **启动参数**:`narthex serve --lang zh-TW`(所有子命令均支持 `--lang`;`setup` 会把所选语言写入配置)
- **页面内切换**:顶栏右侧语言下拉(English / 简体中文 / 繁體中文),选择后立即生效并写回配置,无需刷新
- 默认 **en**;命令行提示信息(setup/passwd/serve)同样三语

### 修改账号(用户名 / 密码)

```bash
./build/narthex passwd           # 交互式输入新密码
./build/narthex passwd --random  # 生成随机密码并打印
./build/narthex reset-auth --username myname --password newpass  # 一键重设用户名与密码
```

修改密码会同时**旋转 `sessionSecret`**,所有已登录会话即刻失效;需重启 `narthex serve` 生效。

登录用户名与密码也可以在顶栏「账号」页面中修改(需输入当前密码),修改同样轮转会话密钥,且会用新密钥**重新加密**存储的用户名。

## 桌面与移动客户端(Wails v3)

原生客户端位于 [`client/`](client/),是**独立 Go module**,因此服务端二进制保持最小依赖。它复用 `web/` 中的同一套面板,经 Wails 资源服务器提供页面,并把 `/api/*`、`/uploads/*` 与同源应用路径代理到所选 Narthex 服务端;会话 Cookie 保存在客户端的 Go cookie jar 中,不进入 webview。

- **桌面端**(macOS/Linux):**在本机搭建并托管 Narthex 服务**——配置端口、是否允许局域网访问、面板用户名密码与可选登录自启,并可启动/停止/重启;同一个桌面客户端也可**登录其它服务端**。Windows 构建仅支持登录(服务端依赖 Unix 进程组管理)。
- **移动端**(iOS/Android):**仅登录,不在手机上托管服务**;登录桌面电脑上的 Narthex 服务端后,通过完整面板管理其应用。
- **多服务端**:可添加任意数量的服务端并即时切换;支持自签名 HTTPS 证书;添加服务端后进入登录表单,已保存会话则直接进入。
- **用真实浏览器打开**:客户端向服务端申请一次性 `/api/launch` 票据,在系统浏览器打开领取 URL;浏览器获得短时会话 Cookie 后重定向到运行中的应用,因此 opencode、GitVelo、DeepSeek Harness 等网关应用无需二次登录,面板密码也不会出现在 URL 中。
- **会话落盘加密**:每个配置的 Cookie 存于 `<配置目录>/client-sessions.json`,由 `<配置目录>/client.key`(0600)派生的密钥加密。
- **首次运行**:桌面端不再静默创建随机服务,而是显示搭建流程。「搭建本地服务」配置端口、局域网、账号密码与可选自启,并显示一次自动生成的密码;「添加服务端」登录已有 Narthex 服务端。若配置端口已有 `narthex serve`,客户端会检测到并要求输入其密码,不会启动第二个管理器。
- **登录自启**:macOS 上由管理器安装 launchd 任务,以无界面 `serve` 模式运行同一个客户端二进制;关闭窗口后服务与局域网访问继续。未开启自启时则使用窗口内的进程内服务。Linux 暂未集成自启:可用 systemd 运行 `client/bin/Narthex serve --config ~/.config/narthex/config.json`,或保持客户端开启。
- **连接管理器**:随时点击左下角服务端按钮打开;没有活动配置的新启动也会进入该页面。

构建客户端(需要 **Wails v3 CLI** 与 Go ≥ 1.26;可运行 `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`):

```bash
make client          # -> client/bin/Narthex(当前平台)
make client-test     # 客户端 module 测试(代理、会话、端到端交接)
```

移动端使用 Wails v3 任务脚手架:

```bash
cd client
wails3 task ios:run       # iOS 模拟器(需 Xcode)
wails3 task ios:package   # 模拟器 .app;真机签名见 client/build/ios/Taskfile.yml
wails3 task android:run   # Android(需 JDK 与 Android SDK/NDK)
```

客户端二进制同时也可作为服务启动器:`client/bin/Narthex serve --config ~/.config/narthex/config.json` 以无界面方式运行 Narthex 服务(macOS 自启任务执行的就是这个模式)。

客户端配置存放在 `~/.config/narthex/client.json`(或 `$XDG_CONFIG_HOME/narthex/client.json`);移动端使用应用私有存储。远程服务端需网络可达:以 `--hostname 0.0.0.0` 绑定(默认值),并在防火墙放行面板端口。

## 开机自启

`narthex autostart` 在 macOS 上安装 launchd 任务,让 narthex 开机/登录时自动启动,无需手写 plist。在需要自启的机器上:

```bash
narthex autostart install                # serve 登录时自启(用户级 LaunchAgent)
narthex autostart status                 # 查看安装状态
narthex autostart uninstall              # 卸载
```

launchd 任务指向当前二进制(`os.Executable()`),移动或重新构建二进制后需重装一次。参数:`--config <path>`(默认 `~/.config/narthex/config.json`)、`--lang`。日志写入 `~/.config/narthex/serve.log`。

面板「设置」弹窗也有「登录时自启」开关,一键管理用户级 serve 任务。

**Homebrew services 备选**:经 tap 安装的 narthex 也可用 `brew services start narthex` 自启,两者不可同时运行——narthex 会检测 brew 的任务(`~/Library/LaunchAgents` 或 `/Library/LaunchDaemons` 下的 `homebrew.mxcl.narthex` plist)并主动让位:面板自启开关自动禁用并提示,`narthex autostart install` 拒绝执行并报错,`POST /api/autostart` 的 install 返回 409;内置任务的卸载不受影响(便于清理)。想切回内置自启,先运行 `brew services stop narthex`。该方式下 serve 运行在 launchd 的极简 `PATH`(`/usr/bin:/bin:/usr/sbin:/sbin`)中;CLI 检测会回退常见的 Homebrew bin 目录(`/opt/homebrew/bin`、`/usr/local/bin`),应用识别不受影响。

> Linux:`narthex autostart` 会返回「仅支持 macOS」提示,请改用 systemd 或 `nohup`。

## 使用

1. **添加卡片**:点击「添加卡片」→ 选择应用(**ComfyUI** / **opencode** / **MdBook** / **GitVelo** / **VS Code** / **VSCodium** / **DeepSeek Harness** / **自定义**)→ 设置名称/图标/背景 → 创建。所有类型都会列出,不可添加的会置灰并显示原因(未安装、已装 ComfyUI Desktop 但无可用实例、已装 mdbook 但未配置书籍目录、或内置类型已建卡片)。**自定义**类型可重复添加,并会先填写程序/命令/端口/代理/安装配置。内置应用没有路径、没有搜索——应用目录由后台自动检测(**MdBook** 类型会先让你在 `mdbook.dirs` 下选择书籍项目,或新建一本;所选目录存入卡片)
2. **启动/停止**:卡片上点「启动」或「停止」;启动中的实例显示「启动中…」,就绪后显示绿色状态灯、内存占用与运行时长
3. **打开**:点「打开」在新标签打开网页界面。**ComfyUI**/**VS Code**/**VSCodium** 直连 `http://<主机>:<端口>/`(VS Code / VSCodium 的链接会带上连接令牌 `?tkn=`,浏览器自动认证);**opencode**、开启反代的 **GitVelo** 与 **DeepSeek Harness** 走各自的 narthex 网关,无需额外提示即可打开;**mdBook** 打开面板同源的 `/mdbook/` 路径(无需额外端口,单端口反向代理/隧道即可用)——其卡片编辑弹窗带有**反向代理开关**,关闭后「打开」URL 改用应用自身的直连端口(GitVelo 的开关会改变服务启动方式,只能在卡片停止时切换)。ComfyUI/VS Code/VSCodium 均监听 `0.0.0.0`,其它设备可用面板的同一主机名直达;若在「设置」里配置了**内部组网地址**,其跳转地址改用该地址(详见[配置](#配置))。
4. **卡片详情**:点击卡片弹出详情,有什么显示什么——状态、类型、运行时长、内存、端口、目录与地址,以及凭据:**opencode 卡片显示网页登录的用户名、密码与直连 API 地址**(用户名 `opencode`),**VS Code / VSCodium 卡片显示连接令牌**,点击任意一行即可复制。凭据、编辑与删除不再显示在卡片正面——弹窗中提供**编辑**与**删除**操作。
5. **编辑**:在卡片详情弹窗中改名称、图标、背景;**opencode / GitVelo / DeepSeek Harness 卡片**还可编辑**网关端口**(「打开」地址所用的固定本地端口;被占用时自动改用空闲端口,修改后网关立即重新绑定);**mdBook/opencode/GitVelo 卡片**带有**反向代理开关**(开启:通过 narthex 代理访问;关闭:打开应用自身的直连地址);删除卡片会先停止应用
6. **设置**:顶栏「设置」→ 语言 / 页面背景(含上传)/ 标语(开关与自定义)/ **内部组网地址** / 登录时自启开关(macOS)全部即时生效
   - **内部组网地址**:配置后,卡片「打开」按钮的跳转地址改用该主机(IP 或域名,可含端口),而不是访问面板所用的地址;留空则沿用当前访问地址(输入框占位符会显示当前地址)
7. **账号**:顶栏「账号」→ 独立页面修改用户名与密码(需当前密码),保存后其它设备会话失效
8. **背景导入**:
   - **页面背景**:顶栏「背景」按钮 → 选择预设或上传本地图片(jpg/png/webp,≤15MB)即生效
   - **卡片背景**:添加/编辑卡片弹窗的背景选择器末尾「＋」上传,导入后自动选中
   - 导入的图片存于 `~/.config/narthex/uploads/`,可在选择器中删除
9. **拖拽排序**:拖动卡片到新位置即可重排网格——鼠标与触摸屏均支持(触摸时长按片刻,卡片浮起后再拖动);新顺序立即保存,下次访问保持不变

## 配置

`~/.config/narthex/config.json`:

```json
{
  "hostname": "0.0.0.0",
  "port": 9090,
  "sessionSecret": "<自动生成>",
  "passwordHash": "argon2id$v=19$m=65536,t=3,p=2$…",
  "usernameEnc": "<AES-256-GCM 加密的用户名>",
  "language": "en",
  "sessionTTLHours": 720,
  "pageBackground": "bg-05",
  "slogan": "万物始于无,亦终于无",
  "internalAddress": "",
  "comfyui": { "hostname": "0.0.0.0", "portRange": [4100, 4299] },
  "opencode": { "hostname": "0.0.0.0", "portRange": [4300, 4499], "gatewayPort": 4399, "password": "<自动生成>" },
  "mdbook": { "hostname": "0.0.0.0", "portRange": [4500, 4699], "dirs": ["~/books"] },
  "gitvelo": { "hostname": "0.0.0.0", "portRange": [5400, 5599], "gatewayPort": 26101 },
  "vscode": { "hostname": "0.0.0.0", "portRange": [4700, 4899], "connectionToken": "<自动生成>", "machineSettingsFile": "vscode-machine.json" },
  "vscodium": { "hostname": "0.0.0.0", "portRange": [4700, 4899], "connectionToken": "<自动生成>", "machineSettingsFile": "vscodium-machine.json" },
  "deepseek": { "portRange": [4900, 5099], "gatewayPort": 26102 },
  "custom": {
    "hostname": "0.0.0.0",
    "portRange": [5600, 5799],
    "gatewayPortRange": [26200, 26299],
    "pathDirs": ["~/.local/bin", "~/go/bin"]
  }
}
```

- `hostname`:面板监听地址,默认 `0.0.0.0`(外网可访问);仅本机使用改为 `127.0.0.1`
- `passwordHash`:密码的 argon2id 哈希(单向,明文密码永不落盘)
- `usernameEnc`:登录用户名的 AES-256-GCM 密文,密钥由 `sessionSecret` 经 HMAC-SHA256 派生——只防随手翻看配置文件,不防拿到整个文件的人;两者须同步轮转(改密码/用户名时会自动处理)
- `language`:界面与 CLI 语言(`en`/`zh-CN`/`zh-TW`,默认 `en`);`--lang` 参数优先
- `sessionTTLHours`:登录会话有效期(小时,默认 720 = 30 天)
- `pageBackground`:页面背景(预设名如 `bg-05`,或导入图片 id)
- `slogan`:顶栏标语;未设置时随界面语言显示默认文案(en/zh-CN/zh-TW),`""` 表示关闭,自定义最长 80 字符(可在「设置」弹窗调整)
- `internalAddress`:内部组网地址(主机 IP 或域名,可含端口);配置后卡片「打开」URL 使用它代替访问面板所用的地址,便于其它设备经内部网络直达服务;留空则沿用当前访问地址(可在「设置」弹窗调整)
- `comfyui.hostname`:ComfyUI 服务器监听地址,默认 `0.0.0.0`(局域网可访问;仅本机用改 `127.0.0.1`)
- `comfyui.portRange`:ComfyUI 服务器端口分配范围,默认 [4100, 4299]
- `opencode.hostname`:opencode web 监听地址,默认 `0.0.0.0`(局域网可访问;仅本机用改 `127.0.0.1`;narthex 网关绑定同一地址)
- `opencode.portRange`:opencode web 端口分配范围,默认 [4300, 4499]
- `opencode.gatewayPort`:narthex opencode 网关(卡片「打开」地址)绑定的固定本地端口,默认 4399;被占用时自动改用空闲端口。可在 opencode 卡片的编辑弹窗修改(即时生效)
- `opencode.password`:opencode web 的 basic-auth 密码,首次 serve 自动生成并持久化;显示在 opencode 卡片详情弹窗中,可在浏览器中手动修改(修改后需重启对应实例)
- `mdbook.hostname`:内部 mdBook 服务器监听地址,默认 `0.0.0.0`;浏览器始终通过面板同源的 `/mdbook/` 代理访问书籍,该地址仅影响对后端服务的直连
- `mdbook.portRange`:内部 mdBook 服务器端口分配范围,默认 [4500, 4699]
- `mdbook.dirs`:识别 mdBook 项目(含 `book.toml` 的目录)并在其下新建书籍的目录列表;为空时 mdBook 卡片类型整体隐藏
- `gitvelo.hostname`:GitVelo 服务器在**直连模式**(关闭反向代理)下的监听地址,默认 `0.0.0.0`;开启反代时服务始终绑定 `127.0.0.1` 并以 `--no-auth` 启动,该配置不生效
- `gitvelo.portRange`:内部 GitVelo 服务器端口分配范围,默认 [5400, 5599]
- `gitvelo.gatewayPort`:narthex GitVelo 网关(开启反代时卡片「打开」地址)的固定本地端口,默认 26101;被占用时自动改用空闲端口,可在 GitVelo 卡片的编辑弹窗修改
- `vscode.hostname`:VS Code Web 服务器监听地址,默认 `0.0.0.0`(局域网可访问;仅本机用改 `127.0.0.1`)
- `vscode.portRange`:VS Code Web 服务器端口分配范围,默认 [4700, 4899](启动时自动挑空闲端口)
- `vscode.connectionToken`:浏览器访问 VS Code Web 界面时所需的连接令牌,首次 serve 自动生成并持久化;显示在 VS Code 卡片上,可在配置中修改(修改后需重启对应实例)
- `vscodium.hostname` / `vscodium.portRange` / `vscodium.connectionToken`:同上三个配置项,但作用于 **VSCodium** 卡片,与 `vscode` 完全独立,可同时运行
- `vscode.dataDir` / `vscodium.dataDir`:覆盖**服务端数据目录**(`--server-data-dir`);留空用 `<配置目录>/vscode-data` / `vscodium-data`,以 `~/` 开头会展开为用户主目录。可指向另一个服务端的目录——例如手动运行 `codium serve-web` 的默认目录 `~/.vscodium-server`——从而在 Narthex 与该实例之间**共用服务端状态**(Machine 设置、global state、扩展元数据)。不要让两个服务端同时使用同一个数据目录
- `vscode.machineSettingsFile` / `vscodium.machineSettingsFile`:指向一个 JSON 文件,卡片启动时把其中的键**补齐到服务端 Machine 设置**(`<server-data-dir>/data/Machine/settings.json`,即 `~/.config/narthex/vscode-data/data/Machine/…`)。**只补目标缺失的键**,你在 **Preferences → Open Remote Settings** 里改过的键不会被覆盖(严格 JSON,不支持注释);相对路径相对配置目录解析。这是跨浏览器/隐私窗口持久化设置的受支持方式——浏览器*用户*设置不存在服务端。部分应用级设置(主题等)无法写入 Machine
- `deepseek.portRange`:内部 `dsh web` 端口分配范围,默认 [4900, 5099](服务始终绑定回环地址,经网关访问)
- `deepseek.gatewayPort`:narthex DeepSeek Harness 网关(「打开」地址)的固定本地端口,默认 26102;被占用时自动改用空闲端口,可在卡片编辑弹窗修改
- `custom.hostname`:直连模式下通过 `{host}` 占位符提供给自定义程序的监听地址,默认 `0.0.0.0`
- `custom.portRange`:自定义卡片自动分配端口时的范围,默认 [5600, 5799]
- `custom.gatewayPortRange`:自定义卡片独立网关端口的分配范围,默认 [26200, 26299]
- `custom.pathDirs`:裸命令名查找与子进程 `PATH` 前置的额外目录(如 `~/.local/bin`、`~/go/bin`),支持 `~/` 展开
- 数据文件:状态 `state.json`(内置类型每类至多一张,自定义卡片可多张)、每实例日志 `logs/<cardID>.log`、导入图片 `uploads/`,以及 VS Code/VSCodium 的服务端数据(`vscode-data/` / `vscodium-data/`,由 `--server-data-dir` 指定,含补齐的 `data/Machine/settings.json`)均与配置同目录

## 外部访问(默认开启)

默认监听 **`0.0.0.0`**,面板可直接从其它设备访问:

- 本机访问:`http://127.0.0.1:9090`
- 局域网/外网访问:`http://<本机 IP>:9090`(如 `http://192.168.1.100:9090`)
- `narthex serve` 启动时会打印检测到的局域网地址,「设置 → 局域网访问」也会列出这些地址——其它设备、反向代理或内网穿透请使用它(`0.0.0.0` 是监听地址,不能直接访问)

部分应用**经 narthex 自身代理**,因此只需暴露单一端口(只转发面板的反向代理/隧道)即可访问:**mdBook** 以同源 `/mdbook/` 代理,**opencode** / **GitVelo** / **DeepSeek Harness** 走各自的网关(`opencode.gatewayPort` 默认 4399,`gitvelo.gatewayPort` 默认 26101,`deepseek.gatewayPort` 默认 26102)。ComfyUI、VS Code、VSCodium 在各自端口打开,单端口代理需一并转发这些端口(或配置可达它们的**内部组网地址**)。mdBook/opencode/GitVelo 卡片带有每卡**反向代理开关**:关闭后改为打开应用自身的直连端口(GitVelo 关闭后还会改用其自带登录,需先停止卡片才能切换)。

**只在本机使用时,建议收紧**:

```bash
narthex serve --hostname 127.0.0.1           # 临时
# 或 config.json → "hostname": "127.0.0.1"    # 持久
```

**安全警告**(启动时也会打印):

- HTTP 下密码以**明文传输**;外网暴露务必在前面加 HTTPS 反向代理(Caddy/Nginx),代理 9090 端口
- 被管理的桌面应用由本机启动、供本机使用
- macOS 首次局域网访问可能弹出「允许传入连接」,需允许 `narthex`;Linux 注意放行端口
- 暴露后登录限速(5 次/分钟)与强密码是最后防线

## API 摘要

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/login` | 用户名 + 密码登录,下发会话 Cookie |
| POST | `/api/logout` | 退出 |
| GET | `/api/session` | 会话是否有效 + 界面语言(登录页据此显示语言) |
| POST | `/api/account` | 修改用户名/密码(需当前密码),轮转会话密钥 |
| GET | `/api/cards` | 卡片列表(含 running/healthy/memoryKB/uptime/url) |
| POST | `/api/cards` | 创建卡片(`kind`: `comfyui`/`opencode`/`mdbook`/`gitvelo`/`vscode`/`vscodium`/`deepseek`/`custom`;应用未安装 400,内置类型同类重复 409;`mdbook` 还需 `dir` 指向可识别项目;`custom` 携带 `custom` 对象且可重复创建) |
| POST | `/api/cards/reorder` | 持久化卡片顺序(`{ids:[...]}` 按目标顺序;未知/重复 ID 忽略,未列出的卡片保持相对顺序并置于末尾) |
| PATCH | `/api/cards/{id}` | 编辑名称/图标/背景;对 mdbook/opencode/gitvelo 可用 `{proxy:bool}` 切换反向代理(false = 打开应用直连地址);GitVelo 运行中切换会返回 409(启动方式随之改变) |
| DELETE | `/api/cards/{id}` | 删除(先停应用) |
| POST | `/api/cards/{id}/start` | 启动应用(目录启动时自动检测) |
| POST | `/api/cards/{id}/stop` | 停止应用 |
| POST | `/api/cards/{id}/install` | 执行自定义卡片的安装命令(202,异步) |
| GET | `/api/cards/{id}/install` | 查询安装状态与输出末尾 |
| POST | `/api/cards/{id}/install/cancel` | 取消正在运行的安装 |
| POST | `/api/cards/{id}/update` | 执行卡片的更新命令(202,异步;允许运行中执行) |
| GET | `/api/cards/{id}/update` | 查询更新状态与输出末尾 |
| POST | `/api/cards/{id}/update/cancel` | 取消正在运行的更新 |
| GET | `/api/meta` | 图标/背景(预设+导入)、检测到的应用(`apps`,含 installed/label)与当前设置(含 `internalAddress`) |
| GET | `/api/mdbook/projects` | 列出配置的 `mdbook.dirs` 及其下识别到的书籍项目(`{dirs, projects:[{name,path}]}`) |
| POST | `/api/mdbook/projects` | 在配置目录下新建书籍(`{dir, name}`,执行 `mdbook init`) |
| GET | `/mdbook/...` | 到运行中 mdBook 服务器的同源反向代理(经会话鉴权;`/mdbook/` 映射到书籍根,`/__livereload` 提供实时刷新) |
| POST | `/api/settings` | 修改设置:`language` / `pageBackground` / `slogan` / `internalAddress` / `gatewayPort` / `gitveloGatewayPort` / `deepseekGatewayPort`,写回配置 |
| GET | `/api/autostart` | 查询 `narthex serve` 的 macOS launchd 自启状态(`{supported, installed, loaded, label, plistPath}`) |
| POST | `/api/autostart` | 安装(`{action:"install"}`)或卸载(`{action:"uninstall"}`)用户级 serve 自启任务 |
| POST | `/api/restart` | 重启 narthex 进程(已装自启时用 launchd `kickstart -k`,否则原地重执行),让新构建的二进制生效;正在运行的卡片不受影响。轮询 `GET /api/session` 的 `bootId` 变化即可确认新进程 |
| POST | `/api/launch` | 为运行中的卡片生成一次性浏览器交接(`{"cardId":"..."}`),供原生客户端使用 |
| GET | `/api/launch/claim?ticket=...` | 免鉴权的一次性票据兑换:写入会话 Cookie 并重定向到卡片应用 |
| POST | `/api/uploads` | 上传背景图片(multipart `file`,jpg/png/webp ≤15MB) |
| DELETE | `/api/uploads/{id}` | 删除导入图片 |
| GET | `/uploads/<file>` | 访问导入图片(静态) |

除 login/session/logout 外均需会话 Cookie;`/uploads/` 为公开静态文件(随机文件名)。

## 常见问题

- **浏览器输入 `http://0.0.0.0:9090` 打不开/空白?**`0.0.0.0` 是服务端监听地址,不是访问地址;Firefox 等浏览器会直接拒绝它。请用 `http://127.0.0.1:9090`(本机)或 `http://<本机局域网 IP>:9090`(其它设备,如 `http://192.168.0.102:9090`)
- **其它设备访问空白?** 大概率是 macOS 防火墙未放行:系统设置 → 网络 → 防火墙,允许 `narthex` 传入连接;Linux 放行对应端口
- **某类应用无法添加?** 添加弹窗会列出**所有**类型,不能添加的会置灰并显示原因。想让它可选:`Comfy Desktop.app` 需已安装且位于 `/Applications` 或 `~/Applications`(或通过 `NARTHEX_COMFY_APP_DIR` 指定)**且至少有一个可用的 ComfyUI 实例**;`opencode` 需要 `opencode` CLI 在 PATH 中(或用 `NARTHEX_OPENCODE_BIN` 指定);`mdbook` 需要 `mdbook` CLI 在 PATH 中(或用 `NARTHEX_MDBOOK_BIN` 指定)**且 `mdbook.dirs` 非空**;`gitvelo` 需要 `gitvelo` CLI 在 PATH 中(或用 `NARTHEX_GITVELO_BIN` 指定);`vscode` 需要 `code` 在 PATH 中(或用 `NARTHEX_VSCODE_BIN` 指定);`vscodium` 需要 `codium` 在 PATH 中(或用 `NARTHEX_VSCODIUM_BIN` 指定);`deepseek` 需要 `dsh` 在 PATH 中(或用 `NARTHEX_DEEPSEEK_BIN` 指定),或安装 cask 应用(或用 `NARTHEX_DEEPSEEK_APP_DIR` 指定应用目录)。每类应用**只有一张卡片**,已建卡片的类型会显示「已添加卡片」
- **ComfyUI 卡片启动失败?** 需要已安装 **ComfyUI Desktop** 且其中至少有一个已安装实例(代码目录含 `main.py`,由 `installations.json` 解析;`NARTHEX_COMFY_DESKTOP_DIR` 可覆盖)。启动的是 ComfyUI **服务器**(`python main.py --port <n> --listen 0.0.0.0`),并透传桌面端的共享模型路径配置、输入/输出目录与额外启动参数,因此在桌面端下载的模型立即可见、无需重新下载;端口在 `comfyui.portRange`(默认 4100–4299)内自动分配;「打开」按钮本机为 `http://127.0.0.1:<端口>/`,其它设备用 `http://<面板主机>:<端口>/`。需要浏览器能访问的 API/队列请在 ComfyUI 界面中确认已就绪
- **opencode 卡片启动失败?** 需要已安装 **opencode CLI**(`which opencode`,或设置 `NARTHEX_OPENCODE_BIN`)。opencode v2 启动的是 `opencode serve --port <n> --hostname 0.0.0.0`(v1 CLI 的 web 界面仍由 `web` 子命令提供,启动 `opencode web --port <n> --hostname 0.0.0.0`),在用户主目录下运行;端口在 `opencode.portRange`(默认 4300–4499)内自动分配。**「打开」按钮走 narthex 网关**,凭据由服务端注入,打开时不应再出现认证提示或白屏;网关绑定 `opencode.gatewayPort`(默认 4399),被占用时回退到空闲端口。卡片详情弹窗中的 **「API」行**是供远程客户端直连的端点(`opencode attach http://<主机>:<端口> --password <弹窗中的密码>`,或 SDK 使用)
- **mdBook 卡片启动失败?** 需要已安装 **mdbook CLI**(`which mdbook`,或设置 `NARTHEX_MDBOOK_BIN`)且配置了 `mdbook.dirs`。卡片指向添加流程中选定/新建的书籍项目(含 `book.toml` 的目录)。启动的是 `mdbook serve --port <n> --hostname 0.0.0.0`,在项目目录下运行;端口在 `mdbook.portRange`(默认 4500–4699)内自动分配。书籍在面板上以**同源 `/mdbook/` 反向代理**(经会话鉴权),因此「打开」按钮与面板同一主机/端口/反向代理即可用。若书籍构建失败,卡片会一直停留在「启动中…」——请查看 `logs/<cardID>.log`
- **GitVelo 卡片启动失败?** 需要已安装 **`gitvelo` CLI**(`which gitvelo`,或设置 `NARTHEX_GITVELO_BIN`)。开启反向代理(默认)时运行 `gitvelo serve --no-auth --host 127.0.0.1 --port <n>`(端口来自 `gitvelo.portRange`,默认 5400–5599),「打开」经 narthex 网关(`gitvelo.gatewayPort`,默认 26101),因此**无需 GitVelo 登录**,无鉴权端口也只在回环地址。关闭反向代理时运行 `gitvelo serve --host <gitvelo.hostname> --port <n>` 并直连其端口,此时使用 GitVelo 自带登录——可用 `gitvelo web passwd` 设置账号,或首次启动后从 `logs/<卡片ID>.log` 读取生成的初始密码。切换反代前请先停止卡片
- **VS Code 卡片启动失败?** 需要已安装 **VS Code(`code`)CLI**(或设置 `NARTHEX_VSCODE_BIN`)。启动的是 `code serve-web --host 0.0.0.0 --port <n> --connection-token <token> --server-data-dir <配置目录>/vscode-data`,在用户主目录下运行;端口在 `vscode.portRange`(默认 4700–4899)内自动分配。**浏览器访问时输入卡片上显示的连接令牌**即可连接
- **VSCodium 卡片启动失败?** 与 VS Code 相同,但使用 **`codium` CLI**(或 `NARTHEX_VSCODIUM_BIN`):启动 `codium serve-web --host 0.0.0.0 --port <n> --connection-token <token> --server-data-dir <配置>/vscodium-data`;端口在 `vscodium.portRange`(默认 4700–4899)内自动分配。它是独立类型,可与 VS Code 卡片同时运行
- **DeepSeek Harness 卡片启动失败?** 用 `brew install --cask deepseek-harness` 安装(应用内置 `dsh` CLI),或把 `dsh` 放进 PATH(或设置 `NARTHEX_DEEPSEEK_BIN`)。Narthex 运行 `dsh --profile web --patch <配置>/logs/dsh-web.patch.yml --host 127.0.0.1 --port <n> --no-open`;dsh 拒绝通配绑定,因此卡片始终经 narthex 网关打开(`deepseek.gatewayPort` 默认 26102,内部端口来自 `deepseek.portRange`,默认 4900–5099)。补丁把「添加工作区」固定为**应用内目录浏览器**,而不是浏览器会话无法触达的系统原生对话框。网关从 `logs/<卡片ID>.log` 读取 dsh 每次启动的随机令牌并在服务端注入,因此跳过应用自带的「连接到此 Host」页面,令牌也不会暴露。若页面仍要求输入令牌,等实例启动完成后刷新即可;可在 `logs/<卡片ID>.log` 中查找 `dsh web:` 行。执行 `brew upgrade --cask deepseek-harness` 后请重启卡片
- **VS Code/VSCodium 设置保存不上(普通窗口也一样,例如 Safari)?** VS Code Web 把**用户设置存在浏览器**(IndexedDB,数据库 `vscode-web-db`),按 origin 隔离,且浏览器可能丢弃它:隐私窗口直接禁止;Safari 会因 ITP(7 天无交互上限/淘汰)清除脚本可写存储,并存在 IndexedDB 静默丢写的问题。因此默认设置界面不是可靠的持久化存储。要持久请保存到**服务端 Machine 设置**:把 `vscode.machineSettingsFile`/`vscodium.machineSettingsFile` 指向 JSON 种子文件,或用 **Preferences → Open Remote Settings**(写入 `<配置>/vscode-data/data/Machine/settings.json`)。Machine 设置跨浏览器/窗口模式保留;注意部分应用级设置(主题等)只能在用户设置里改,无法这样持久化。另外请保持 **origin 稳定**——从不同主机名/IP 打开(或端口变化)属于不同 origin,存储也各自独立
- **设置里的「重启」没有加载新改动?** 先 `make build`(或 `go build`):重启会重执行同一路径下的二进制(或对 launchd 任务执行 kickstart)。如果你是用 `make run`/`go run` 启动的,重启只会重跑那份临时二进制——请改用 `./build/narthex serve`,这样按钮重载的才是你构建的版本

## 安全说明

- 默认监听 `0.0.0.0`,服务启动时会打印安全警告;仅本机使用建议改回 `127.0.0.1`(见上文)
- HTTP 明文传输密码;公网访问请在面板前加 HTTPS 反向代理(Caddy/Nginx)
- 用户名在配置中加密存储,密码为 argon2id 单向哈希——配置文件落盘泄露不会直接暴露明文密码;但拿到整个配置文件即可自行解密用户名,请像保护密码一样保护 `~/.config/narthex`
- 忘记密码:重新运行 `./build/narthex setup --force`,或 `./build/narthex reset-auth`(可一并重设用户名);正常修改密码请用 `./build/narthex passwd`(会轮转会话密钥)

## 测试

```bash
go test ./...            # 服务端单元测试
make smoke               # 服务端端到端冒烟测试(使用假的 .app 假体,不触碰真实应用)
make client-test         # Wails 客户端测试(代理、会话、启动交接、本地引擎)
make client              # 构建 Wails 客户端(需 Wails v3 CLI)
```

## 素材来源

- 图标:[Lucide](https://lucide.dev),ISC 许可证
- 背景图:[Lorem Picsum](https://picsum.photos)(来自 Unsplash,可免费使用)
- 素材已提交进仓库,构建离线可用;刷新素材运行 `scripts/download-assets.sh`

## 目录结构

```
cmd/narthex/       入口(serve / setup / passwd / reset-auth / autostart 子命令)
internal/api/      HTTP 处理器与卡片业务逻辑
internal/auth/     argon2id 密码、HMAC 会话、限速
internal/autostart/  macOS launchd 安装/卸载/查询(serve)
internal/i18n/     CLI/API 消息目录(en / zh-CN / zh-TW)
internal/procman/  Backend 抽象、本地实例生命周期(ComfyUI 服务器,opencode/mdBook/VS Code/VSCodium/DeepSeek Harness web)、.app 检测
internal/secretbox/ 用户名静态加密(AES-256-GCM,密钥派生自 sessionSecret)
internal/server/   路由、鉴权中间件、静态文件
internal/engine/   共享 serve 启动流程(配置、后端、网关、监听),CLI 与桌面客户端共用
internal/account/  用户名加密 + 会话密钥轮转辅助
client/            Wails v3 桌面/移动客户端(独立 Go module;资源代理、配置、管理器 UI)
internal/store/    配置与状态持久化
internal/termios/  无回显密码读取
web/               内嵌前端(HTML/CSS/JS/i18n.js + 图标/背景)
scripts/           素材下载、冒烟测试
docs/              用户与 Agent 文档
```