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
