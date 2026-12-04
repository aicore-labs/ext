package manifest

// 进程启动策略与重启策略枚举。
const (
	StartLazy       = "lazy"
	StartOnEnable   = "on-enable"
	StartOnAppStart = "on-app-start"

	RestartOnFailure = "on-failure"
	RestartAlways    = "always"
	RestartNever     = "never"

	ModeWorker = "worker"
	ModeServer = "server"

	RuntimePython = "python"
	RuntimeNode   = "node"
	RuntimeBinary = "binary"
	RuntimeSystem = "system"

	StorageProcess = "process"
	StorageHost    = "host"

	HandlerProcess = "process"
	HandlerUI      = "ui"

	TargetActive = "active"
	TargetMain   = "main"
	TargetAny    = "any"

	TransportWebSocket = "websocket"
	TransportHTTP      = "http"
	TransportMJPEG     = "mjpeg"
	TransportWebRTC    = "webrtc"

	ServiceAuthToken = "token"
	ServiceBindLocal = "loopback"

	SettingString  = "string"
	SettingNumber  = "number"
	SettingBoolean = "boolean"
	SettingSecret  = "secret"
	SettingSelect  = "select"
)

// Normalize 填充文档约定的默认值。
//
// 只处理“缺省即默认”的字段，不修正非法值；非法值留给 Validate 报错，
// 这样可以避免把用户写错的枚举悄悄改成合法值。
func (m *Manifest) Normalize() {
	m.UI.Protocol = normalizeInt(m.UI.Protocol, 1)
	if m.UI.DefaultMode == "" {
		m.UI.DefaultMode = ModeEmbedded
	}
	if m.UI.Chrome == "" {
		m.UI.Chrome = ChromeStandard
	}
	if m.UI.Sidebar == nil {
		m.UI.Sidebar = &Sidebar{}
	}
	if m.UI.Sidebar.Group == "" {
		m.UI.Sidebar.Group = "扩展"
	}
	if m.UI.Window == nil {
		m.UI.Window = &WindowSize{}
	}
	window := m.UI.Window
	window.Width = normalizeInt(window.Width, 1100)
	window.Height = normalizeInt(window.Height, 760)
	window.MinWidth = normalizeInt(window.MinWidth, 720)
	window.MinHeight = normalizeInt(window.MinHeight, 520)

	if m.Process != nil {
		normalizeProcess(m.Process)
	}
	if m.Service != nil {
		normalizeService(m.Service)
	}
	for index := range m.Agent.Tools {
		tool := &m.Agent.Tools[index]
		if tool.Handler.Target == "" && tool.Handler.Kind == HandlerUI {
			tool.Handler.Target = TargetActive
		}
		tool.TimeoutMs = normalizeInt(tool.TimeoutMs, 30000)
	}
	if m.Permissions.Storage == "" {
		if m.Process != nil {
			m.Permissions.Storage = StorageProcess
		} else {
			m.Permissions.Storage = StorageHost
		}
	}
}

func normalizeProcess(process *Process) {
	if process.Start == "" {
		process.Start = StartLazy
	}
	process.IdleTimeoutMinutes = normalizeInt(process.IdleTimeoutMinutes, 10)
	process.StopTimeoutSeconds = normalizeInt(process.StopTimeoutSeconds, 5)
	process.Restart.Policy = normalizeText(process.Restart.Policy, RestartOnFailure)
	process.Restart.MaxRetries = normalizeInt(process.Restart.MaxRetries, 5)
	process.Restart.BackoffMs = normalizeInt(process.Restart.BackoffMs, 500)
	process.Bridge.MaxConcurrent = normalizeInt(process.Bridge.MaxConcurrent, 8)
	process.Bridge.MaxRequestBytes = normalizeInt(process.Bridge.MaxRequestBytes, 1048576)
	process.Bridge.MaxResponseBytes = normalizeInt(process.Bridge.MaxResponseBytes, 4194304)
	if process.Args == nil {
		process.Args = []string{}
	}
	if process.Env == nil {
		process.Env = map[string]string{}
	}
}

func normalizeService(service *Service) {
	if service.Path == "" {
		service.Path = "/"
	}
	service.Auth = normalizeText(service.Auth, ServiceAuthToken)
	service.Bind = normalizeText(service.Bind, ServiceBindLocal)
	service.MaxClients = normalizeInt(service.MaxClients, 4)
	service.ReadyMethod = normalizeText(service.ReadyMethod, "service.ready")
}

func normalizeInt(value, fallback int) int {
	if value == 0 {
		return fallback
	}
	return value
}

func normalizeText(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
