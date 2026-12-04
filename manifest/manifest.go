// Package manifest 定义扩展包描述文件的结构、默认值与校验规则。
//
// manifest.json 是扩展与宿主之间的唯一契约：宿主只信任通过校验的清单，
// 并把归一化后的默认值持久化，避免运行时到处判断零值。
package manifest

// 扩展形态与 UI 来源枚举。
const (
	KindUI = "ui"

	UITypeRemote  = "remote"
	UITypeBundled = "bundled"
	UITypeServed  = "served"

	UILoadServer = "server"
	UILoadInline = "inline"

	ModeEmbedded = "embedded"
	ModeWindow   = "window"

	ChromeStandard = "standard"
	ChromeMinimal  = "minimal"
)

// Manifest 是一个扩展包的完整描述。
type Manifest struct {
	SchemaVersion int         `json:"schemaVersion"`
	Kind          string      `json:"kind"`
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Version       string      `json:"version"`
	Description   string      `json:"description,omitempty"`
	Author        *Author     `json:"author,omitempty"`
	License       string      `json:"license,omitempty"`
	Homepage      string      `json:"homepage,omitempty"`
	Icon          string      `json:"icon,omitempty"`
	Engines       Engines     `json:"engines"`
	Platforms     []string    `json:"platforms,omitempty"`
	Runtime       *Runtime    `json:"runtime,omitempty"`
	UI            UI          `json:"ui"`
	Process       *Process    `json:"process,omitempty"`
	Service       *Service    `json:"service,omitempty"`
	Agent         Agent       `json:"agent,omitempty"`
	Permissions   Permissions `json:"permissions"`
	Settings      []Setting   `json:"settings,omitempty"`
}

// Author 是作者信息。
type Author struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

// Engines 声明扩展兼容的宿主版本范围。
type Engines struct {
	AgentStudio string `json:"agentStudio"`
}

// Runtime 声明扩展进程所需的运行时。
type Runtime struct {
	Kind       string `json:"kind"`
	Constraint string `json:"constraint,omitempty"`
}

// UI 描述扩展界面如何加载。
type UI struct {
	Type             string      `json:"type"`
	URL              string      `json:"url,omitempty"`
	Load             string      `json:"load,omitempty"`
	Entry            string      `json:"entry,omitempty"`
	AllowedOrigins   []string    `json:"allowedOrigins,omitempty"`
	Protocol         int         `json:"protocol"`
	DefaultMode      string      `json:"defaultMode,omitempty"`
	AllowPopout      *bool       `json:"allowPopout,omitempty"`
	Chrome           string      `json:"chrome,omitempty"`
	KeepAlive        bool        `json:"keepAlive,omitempty"`
	StatePersistence *bool       `json:"statePersistence,omitempty"`
	Sidebar          *Sidebar    `json:"sidebar,omitempty"`
	Window           *WindowSize `json:"window,omitempty"`
	DevURL           string      `json:"devUrl,omitempty"`
}

// PopoutAllowed 返回是否允许弹出独立窗口；未声明时默认为 true。
func (u UI) PopoutAllowed() bool {
	return u.AllowPopout == nil || *u.AllowPopout
}

// PersistsState 返回是否启用 getState/setState；未声明时默认为 true。
func (u UI) PersistsState() bool {
	return u.StatePersistence == nil || *u.StatePersistence
}

// Sidebar 描述侧边栏入口。
type Sidebar struct {
	Group  string `json:"group,omitempty"`
	Order  int    `json:"order,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// WindowSize 描述独立窗口尺寸。
type WindowSize struct {
	Width     int `json:"width,omitempty"`
	Height    int `json:"height,omitempty"`
	MinWidth  int `json:"minWidth,omitempty"`
	MinHeight int `json:"minHeight,omitempty"`
}

// Process 描述扩展进程的启动方式。
type Process struct {
	Mode               string            `json:"mode"`
	Entry              string            `json:"entry"`
	Args               []string          `json:"args,omitempty"`
	Env                map[string]string `json:"env,omitempty"`
	Cwd                string            `json:"cwd,omitempty"`
	Start              string            `json:"start,omitempty"`
	Background         bool              `json:"background,omitempty"`
	Prewarm            bool              `json:"prewarm,omitempty"`
	IdleTimeoutMinutes int               `json:"idleTimeoutMinutes,omitempty"`
	StopTimeoutSeconds int               `json:"stopTimeoutSeconds,omitempty"`
	Restart            Restart           `json:"restart,omitempty"`
	Bridge             Bridge            `json:"bridge,omitempty"`
}

// Restart 描述进程重启策略。
type Restart struct {
	Policy     string `json:"policy,omitempty"`
	MaxRetries int    `json:"maxRetries,omitempty"`
	BackoffMs  int    `json:"backoffMs,omitempty"`
}

// Bridge 描述 UI 与进程之间的方法白名单与限额。
type Bridge struct {
	Methods          map[string]Method         `json:"methods,omitempty"`
	Events           []string                  `json:"events,omitempty"`
	EventSchemas     map[string]map[string]any `json:"eventSchemas,omitempty"`
	MaxConcurrent    int                       `json:"maxConcurrent,omitempty"`
	MaxRequestBytes  int                       `json:"maxRequestBytes,omitempty"`
	MaxResponseBytes int                       `json:"maxResponseBytes,omitempty"`
}

// Method 描述单个桥接方法的超时与可选的入参/返回 JSON Schema。
type Method struct {
	TimeoutMs    int            `json:"timeoutMs,omitempty"`
	ParamsSchema map[string]any `json:"paramsSchema,omitempty"`
	ResultSchema map[string]any `json:"resultSchema,omitempty"`
}

// Service 描述扩展提供的本地直连服务。
type Service struct {
	Transport   string `json:"transport"`
	Path        string `json:"path,omitempty"`
	Auth        string `json:"auth,omitempty"`
	Bind        string `json:"bind,omitempty"`
	MaxClients  int    `json:"maxClients,omitempty"`
	ReadyMethod string `json:"readyMethod,omitempty"`
}

// Agent 描述扩展向 Agent 暴露的工具。
type Agent struct {
	Tools []Tool `json:"tools,omitempty"`
}

// Tool 是一个扩展工具声明。
type Tool struct {
	Name           string         `json:"name"`
	DisplayName    string         `json:"displayName"`
	Description    string         `json:"description"`
	InputSchema    map[string]any `json:"inputSchema"`
	OutputSchema   map[string]any `json:"outputSchema,omitempty"`
	Dangerous      bool           `json:"dangerous,omitempty"`
	Handler        Handler        `json:"handler"`
	TimeoutMs      int            `json:"timeoutMs,omitempty"`
	RequiresUIOpen *bool          `json:"requiresUiOpen,omitempty"`
	// AutoOpen 表示 UI 未打开时自动弹出独立窗口并等待就绪；仅 ui handler 可用。
	AutoOpen bool `json:"autoOpen,omitempty"`
}

// RequiresUI 返回 UI 工具是否要求界面已打开；未声明时默认为 true。
func (t Tool) RequiresUI() bool {
	return t.RequiresUIOpen == nil || *t.RequiresUIOpen
}

// Handler 描述工具的执行位置。
type Handler struct {
	Kind   string `json:"kind"`
	Method string `json:"method"`
	Target string `json:"target,omitempty"`
}

// Permissions 声明扩展可用的宿主能力。
type Permissions struct {
	AgentTools     bool     `json:"agentTools,omitempty"`
	Network        []string `json:"network,omitempty"`
	OpenExternal   bool     `json:"openExternal,omitempty"`
	Notifications  bool     `json:"notifications,omitempty"`
	Popups         bool     `json:"popups,omitempty"`
	ClipboardWrite bool     `json:"clipboardWrite,omitempty"`
	Storage        string   `json:"storage,omitempty"`
	// Camera 允许扩展 UI 请求摄像头（iframe 的 allow="camera" 由它决定）。
	Camera bool `json:"camera,omitempty"`
	// LLM 允许扩展使用宿主配置的模型；具体可用模型由宿主按扩展授权。
	LLM bool `json:"llm,omitempty"`
}

// Setting 是一个扩展设置项。
type Setting struct {
	Key         string          `json:"key"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Type        string          `json:"type"`
	Required    bool            `json:"required,omitempty"`
	Default     any             `json:"default,omitempty"`
	Min         *float64        `json:"min,omitempty"`
	Max         *float64        `json:"max,omitempty"`
	Options     []SettingOption `json:"options,omitempty"`
	Env         string          `json:"env,omitempty"`
}

// SettingOption 是 select 类型设置的一个选项。
type SettingOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
