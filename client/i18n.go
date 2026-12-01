package main

// The client has its own tiny catalog so it can render before any server is
// selected. Each entry always carries all three languages, which keeps the
// catalog complete by construction.

const (
	langEN   = "en"
	langZHCN = "zh-CN"
	langZHTW = "zh-TW"
)

func normalizeLang(s string) string {
	switch s {
	case langZHCN, langZHTW:
		return s
	default:
		return langEN
	}
}

func knownLang(s string) bool {
	return s == langEN || s == langZHCN || s == langZHTW
}

// clientStrings returns the full key/value set for one language, falling
// back to English.
func clientStrings(lang string) map[string]string {
	lang = normalizeLang(lang)
	out := make(map[string]string, len(clientMessages))
	for key, tr := range clientMessages {
		out[key] = tr[lang]
	}
	return out
}

var clientMessages = map[string]map[string]string{
	"subtitle": {
		langEN:   "Manage one Narthex server's services from this device.",
		langZHCN: "在此设备上管理一个 Narthex 服务端的应用服务。",
		langZHTW: "在此裝置上管理一個 Narthex 伺服器的應用服務。",
	},
	"servers": {
		langEN:   "Servers",
		langZHCN: "服务端",
		langZHTW: "伺服器",
	},
	"addServer": {
		langEN:   "Add a server",
		langZHCN: "添加服务端",
		langZHTW: "新增伺服器",
	},
	"name": {
		langEN:   "Name",
		langZHCN: "名称",
		langZHTW: "名稱",
	},
	"namePlaceholder": {
		langEN:   "Home Mac",
		langZHCN: "家里的 Mac",
		langZHTW: "家裡的 Mac",
	},
	"url": {
		langEN:   "Server URL",
		langZHCN: "服务端地址",
		langZHTW: "伺服器位址",
	},
	"urlPlaceholder": {
		langEN:   "http://192.168.1.10:9090",
		langZHCN: "http://192.168.1.10:9090",
		langZHTW: "http://192.168.1.10:9090",
	},
	"insecure": {
		langEN:   "Allow a self-signed HTTPS certificate",
		langZHCN: "允许自签名 HTTPS 证书",
		langZHTW: "允許自簽 HTTPS 憑證",
	},
	"connect": {
		langEN:   "Connect",
		langZHCN: "连接",
		langZHTW: "連線",
	},
	"saveConnect": {
		langEN:   "Save and connect",
		langZHCN: "保存并连接",
		langZHTW: "儲存並連線",
	},
	"active": {
		langEN:   "Active",
		langZHCN: "当前",
		langZHTW: "目前",
	},
	"online": {
		langEN:   "Online",
		langZHCN: "在线",
		langZHTW: "線上",
	},
	"offline": {
		langEN:   "Offline",
		langZHCN: "离线",
		langZHTW: "離線",
	},
	"delete": {
		langEN:   "Delete",
		langZHCN: "删除",
		langZHTW: "刪除",
	},
	"deleteConfirm": {
		langEN:   "Remove this server?",
		langZHCN: "移除此服务端?",
		langZHTW: "移除此伺服器?",
	},
	"localDevice": {
		langEN:   "This device",
		langZHCN: "本机",
		langZHTW: "本機",
	},
	"localHint": {
		langEN:   "Run the Narthex service here and manage this computer's apps.",
		langZHCN: "在本机运行 Narthex 服务,管理这台电脑上的应用。",
		langZHTW: "在本機執行 Narthex 服務,管理這台電腦上的應用。",
	},
	"startLocal": {
		langEN:   "Start local service",
		langZHCN: "启动本地服务",
		langZHTW: "啟動本機服務",
	},
	"stopLocal": {
		langEN:   "Stop local service",
		langZHCN: "停止本地服务",
		langZHTW: "停止本機服務",
	},
	"running": {
		langEN:   "Running",
		langZHCN: "运行中",
		langZHTW: "執行中",
	},
	"stopped": {
		langEN:   "Stopped",
		langZHCN: "已停止",
		langZHTW: "已停止",
	},
	"password": {
		langEN:   "Dashboard password",
		langZHCN: "面板密码",
		langZHTW: "面板密碼",
	},
	"passwordHint": {
		langEN:   "Use this password if you open the dashboard in a browser.",
		langZHCN: "在浏览器中直接打开面板时使用此密码。",
		langZHTW: "在瀏覽器中直接開啟面板時使用此密碼。",
	},
	"switchServer": {
		langEN:   "Switch server",
		langZHCN: "切换服务端",
		langZHTW: "切換伺服器",
	},
	"back": {
		langEN:   "Back to dashboard",
		langZHCN: "返回面板",
		langZHTW: "返回面板",
	},
	"forget": {
		langEN:   "Forget saved login",
		langZHCN: "清除已保存登录",
		langZHTW: "清除已儲存登入",
	},
	"forgotten": {
		langEN:   "Saved login removed.",
		langZHCN: "已清除保存的登录。",
		langZHTW: "已清除儲存的登入。",
	},
	"mobileSubtitle": {
		langEN:   "Log in to a Narthex server to manage its services.",
		langZHCN: "登录 Narthex 服务端以管理其应用服务。",
		langZHTW: "登入 Narthex 伺服器以管理其應用服務。",
	},
	"localService": {
		langEN:   "Local service",
		langZHCN: "本地服务",
		langZHTW: "本機服務",
	},
	"localServiceHint": {
		langEN:   "Host the Narthex service on this computer so phones and other computers can log in while it is running. Keep the client open or enable start at login.",
		langZHCN: "在这台电脑上运行 Narthex 服务,手机和其它电脑可在服务运行时登录。请保持客户端开启,或启用登录自启。",
		langZHTW: "在這台電腦上執行 Narthex 服務,手機和其它電腦可在服務執行時登入。請保持用戶端開啟,或啟用登入自啟。",
	},
	"setupLocal": {
		langEN:   "Set up local service",
		langZHCN: "搭建本地服务",
		langZHTW: "架設本機服務",
	},
	"setupTitle": {
		langEN:   "Set up the Narthex service",
		langZHCN: "搭建 Narthex 服务",
		langZHTW: "架設 Narthex 服務",
	},
	"setupHint": {
		langEN:   "Choose where the service listens and the dashboard credentials. The service data is kept in the Narthex config directory.",
		langZHCN: "选择服务监听范围与面板账号密码。服务数据保存在 Narthex 配置目录中。",
		langZHTW: "選擇服務監聽範圍與面板帳號密碼。服務資料保存在 Narthex 設定目錄中。",
	},
	"port": {
		langEN:   "Port",
		langZHCN: "端口",
		langZHTW: "連接埠",
	},
	"lanAccess": {
		langEN:   "Allow devices on the local network",
		langZHCN: "允许局域网设备访问",
		langZHTW: "允許區域網路裝置存取",
	},
	"lanWarning": {
		langEN:   "LAN access uses plain HTTP; only use it on a network you trust.",
		langZHCN: "局域网访问使用明文 HTTP,请仅在可信网络中使用。",
		langZHTW: "區域網路存取使用明文 HTTP,請僅在可信網路中使用。",
	},
	"lanHint": {
		langEN:   "Other devices can log in at one of these addresses:",
		langZHCN: "其它设备可通过以下地址登录:",
		langZHTW: "其它裝置可透過以下位址登入:",
	},
	"username": {
		langEN:   "Username",
		langZHCN: "用户名",
		langZHTW: "使用者名稱",
	},
	"passwordHintNew": {
		langEN:   "Leave blank to generate a password.",
		langZHCN: "留空则自动生成密码。",
		langZHTW: "留空則自動產生密碼。",
	},
	"passwordHintKeep": {
		langEN:   "Leave blank to keep the current password.",
		langZHCN: "留空则保持当前密码。",
		langZHTW: "留空則保持目前密碼。",
	},
	"startAtLogin": {
		langEN:   "Start the service at login",
		langZHCN: "登录时自动启动服务",
		langZHTW: "登入時自動啟動服務",
	},
	"createAndStart": {
		langEN:   "Create and start",
		langZHCN: "创建并启动",
		langZHTW: "建立並啟動",
	},
	"reconfigure": {
		langEN:   "Reconfigure",
		langZHCN: "重新配置",
		langZHTW: "重新設定",
	},
	"start": {
		langEN:   "Start",
		langZHCN: "启动",
		langZHTW: "啟動",
	},
	"stop": {
		langEN:   "Stop",
		langZHCN: "停止",
		langZHTW: "停止",
	},
	"restart": {
		langEN:   "Restart",
		langZHCN: "重启",
		langZHTW: "重新啟動",
	},
	"openDashboard": {
		langEN:   "Open dashboard",
		langZHCN: "打开面板",
		langZHTW: "開啟面板",
	},
	"serviceRunning": {
		langEN:   "Running",
		langZHCN: "运行中",
		langZHTW: "執行中",
	},
	"serviceStopped": {
		langEN:   "Stopped",
		langZHCN: "已停止",
		langZHTW: "已停止",
	},
	"serviceExternal": {
		langEN:   "Running in the background",
		langZHCN: "后台运行中",
		langZHTW: "背景執行中",
	},
	"serviceURL": {
		langEN:   "Service URL",
		langZHCN: "服务地址",
		langZHTW: "服務位址",
	},
	"lanAddresses": {
		langEN:   "LAN addresses",
		langZHCN: "局域网地址",
		langZHTW: "區域網路位址",
	},
	"credentialsHint": {
		langEN:   "Use this password in the dashboard login page, including from other devices.",
		langZHCN: "在面板登录页使用此密码,其它设备也一样。",
		langZHTW: "在面板登入頁使用此密碼,其它裝置也一樣。",
	},
	"setupSuccess": {
		langEN:   "Local service is ready.",
		langZHCN: "本地服务已就绪。",
		langZHTW: "本機服務已就緒。",
	},
	"loginTitle": {
		langEN:   "Log in to this server",
		langZHCN: "登录此服务端",
		langZHTW: "登入此伺服器",
	},
	"loginHint": {
		langEN:   "Enter the dashboard username and password of the selected server.",
		langZHCN: "输入所选服务端的面板用户名与密码。",
		langZHTW: "輸入所選伺服器的面板使用者名稱與密碼。",
	},
	"logIn": {
		langEN:   "Log in",
		langZHCN: "登录",
		langZHTW: "登入",
	},
	"loginFailed": {
		langEN:   "Login failed.",
		langZHCN: "登录失败。",
		langZHTW: "登入失敗。",
	},
	"loginUnsupported": {
		langEN:   "This server does not use a dashboard login.",
		langZHCN: "此服务端不使用面板登录。",
		langZHTW: "此伺服器不使用面板登入。",
	},
	"setupFirst": {
		langEN:   "Set up the local service first.",
		langZHCN: "请先搭建本地服务。",
		langZHTW: "請先架設本機服務。",
	},
	"stopServiceFirst": {
		langEN:   "Stop the running local service before reconfiguring it.",
		langZHCN: "请先停止正在运行的本地服务再重新配置。",
		langZHTW: "請先停止正在執行的本機服務再重新設定。",
	},
	"externalService": {
		langEN:   "The service is running outside the client; stop it from its process manager first.",
		langZHCN: "服务由客户端外部启动,请先在它的进程管理器中停止。",
		langZHTW: "服務由用戶端外部啟動,請先在它的程序管理器中停止。",
	},
	"invalidPort": {
		langEN:   "Enter a port between 1 and 65535.",
		langZHCN: "请输入 1 到 65535 之间的端口。",
		langZHTW: "請輸入 1 到 65535 之間的連接埠。",
	},
	"invalidUsername": {
		langEN:   "Enter a username of at most 32 characters.",
		langZHCN: "请输入不超过 32 个字符的用户名。",
		langZHTW: "請輸入不超過 32 個字元的使用者名稱。",
	},
	"passwordTooShort": {
		langEN:   "The password must be at least 6 characters.",
		langZHCN: "密码至少需要 6 个字符。",
		langZHTW: "密碼至少需要 6 個字元。",
	},
	"portBusy": {
		langEN:   "That port is already in use.",
		langZHCN: "该端口已被占用。",
		langZHTW: "該連接埠已被佔用。",
	},
	"autostartUnsupported": {
		langEN:   "Start at login is currently supported on macOS only.",
		langZHCN: "登录自启目前仅支持 macOS。",
		langZHTW: "登入自啟目前僅支援 macOS。",
	},
	"autostartBrewManaged": {
		langEN:   "A Homebrew service is already managing Narthex.",
		langZHCN: "Homebrew 服务已在管理 Narthex。",
		langZHTW: "Homebrew 服務已在管理 Narthex。",
	},
	"serviceStartFailed": {
		langEN:   "The service was installed but did not become ready.",
		langZHCN: "服务已安装但未能就绪。",
		langZHTW: "服務已安裝但未能就緒。",
	},
	"copy": {
		langEN:   "Copy",
		langZHCN: "复制",
		langZHTW: "複製",
	},
	"copied": {
		langEN:   "Copied.",
		langZHCN: "已复制。",
		langZHTW: "已複製。",
	},
	"close": {
		langEN:   "Close",
		langZHCN: "关闭",
		langZHTW: "關閉",
	},
	"cancel": {
		langEN:   "Cancel",
		langZHCN: "取消",
		langZHTW: "取消",
	},
	"alreadyAdded": {
		langEN:   "This server is already added.",
		langZHCN: "该服务端已添加。",
		langZHTW: "該伺服器已新增。",
	},
	"error": {
		langEN:   "Something went wrong.",
		langZHCN: "操作失败。",
		langZHTW: "操作失敗。",
	},
	"invalidURL": {
		langEN:   "Enter a valid http:// or https:// URL.",
		langZHCN: "请输入有效的 http:// 或 https:// 地址。",
		langZHTW: "請輸入有效的 http:// 或 https:// 位址。",
	},
	"unreachable": {
		langEN:   "The server cannot be reached.",
		langZHCN: "无法连接该服务端。",
		langZHTW: "無法連線該伺服器。",
	},
	"noActive": {
		langEN:   "Choose a server first.",
		langZHCN: "请先选择一个服务端。",
		langZHTW: "請先選擇一個伺服器。",
	},
	"openUnavailable": {
		langEN:   "This service cannot be opened right now.",
		langZHCN: "暂时无法打开此服务。",
		langZHTW: "暫時無法開啟此服務。",
	},
	"language": {
		langEN:   "Language",
		langZHCN: "语言",
		langZHTW: "語言",
	},
	"version": {
		langEN:   "Version",
		langZHCN: "版本",
		langZHTW: "版本",
	},
	"localUnsupported": {
		langEN:   "The local service is only available on desktop.",
		langZHCN: "本地服务仅在桌面端可用。",
		langZHTW: "本機服務僅在桌面端可用。",
	},
	"serverRunning": {
		langEN:   "A Narthex server is already running on this computer. Connect to it with its dashboard password.",
		langZHCN: "本机已有 Narthex 服务在运行,请用其面板密码连接。",
		langZHTW: "本機已有 Narthex 服務在執行,請用其面板密碼連線。",
	},
	"noServers": {
		langEN:   "No servers yet. Add the URL of a Narthex server to begin.",
		langZHCN: "还没有服务端。添加一个 Narthex 服务端地址开始。",
		langZHTW: "還沒有伺服器。新增一個 Narthex 伺服器位址開始。",
	},
	"saved": {
		langEN:   "Saved.",
		langZHCN: "已保存。",
		langZHTW: "已儲存。",
	},
	"removed": {
		langEN:   "Removed.",
		langZHCN: "已移除。",
		langZHTW: "已移除。",
	},
	"loading": {
		langEN:   "Loading…",
		langZHCN: "加载中…",
		langZHTW: "載入中…",
	},
	"badge": {
		langEN:   "Servers",
		langZHCN: "服务端",
		langZHTW: "伺服器",
	},
}
