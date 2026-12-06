package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var (
	idPattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)
	toolNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	envPattern      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	platformPattern = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9]+$`)
)

// ValidationError 汇总 manifest 的全部结构问题。
type ValidationError struct {
	Problems []string
}

// Error 实现 error。
func (e *ValidationError) Error() string {
	return "invalid manifest: " + strings.Join(e.Problems, "; ")
}

// Parse 解码、归一化并校验 manifest。
//
// 未知字段会被拒绝，避免拼写错误被静默忽略。
func Parse(data []byte) (Manifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var item Manifest
	if err := decoder.Decode(&item); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := ensureEOF(decoder); err != nil {
		return Manifest{}, err
	}

	item.Normalize()
	if err := item.Validate(); err != nil {
		return Manifest{}, err
	}
	return item, nil
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("decode manifest: unexpected trailing content")
		}
		return fmt.Errorf("decode manifest: %w", err)
	}
	return nil
}

// Validate 校验 manifest 的必填字段、枚举与跨字段约束。
func (m Manifest) Validate() error {
	problems := make([]string, 0, 8)
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	if m.SchemaVersion != 1 {
		add("schemaVersion must be 1, got %d", m.SchemaVersion)
	}
	if m.Kind != KindUI {
		add("kind must be %q, got %q", KindUI, m.Kind)
	}
	if !idPattern.MatchString(m.ID) {
		add("id must match %s, got %q", idPattern.String(), m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		add("name is required")
	}
	if !ValidVersion(m.Version) {
		add("version must be SemVer, got %q", m.Version)
	}
	if m.Engines.AgentStudio == "" {
		add("engines.agentStudio is required")
	} else if !ValidRange(m.Engines.AgentStudio) {
		add("engines.agentStudio is not a valid range: %q", m.Engines.AgentStudio)
	}

	m.validateUI(add)
	m.validateProcess(add)
	m.validateService(add)
	m.validateAgent(add)
	m.validatePermissions(add)
	m.validateSettings(add)

	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

func (m Manifest) validateUI(add func(string, ...any)) {
	switch m.UI.Type {
	case UITypeRemote:
		if !strings.HasPrefix(m.UI.URL, "https://") {
			add("ui.url must be an https URL when ui.type=remote")
		}
		if m.Process != nil {
			add("ui.type=remote does not allow process")
		}
	case UITypeBundled:
		if !safeRelativePath(m.UI.Entry) {
			add("ui.entry must be a safe package-relative path when ui.type=bundled")
		}
		if m.UI.Load != UILoadServer && m.UI.Load != UILoadInline {
			add("ui.load must be %q or %q when ui.type=bundled", UILoadServer, UILoadInline)
		}
		if m.Process != nil && m.Process.Mode != ModeWorker {
			add("process.mode must be %q when ui.type=bundled", ModeWorker)
		}
	case UITypeServed:
		if m.Process == nil {
			add("ui.type=served requires process")
		} else if m.Process.Mode != ModeServer {
			add("process.mode must be %q when ui.type=served", ModeServer)
		}
		if m.Service == nil {
			add("ui.type=served requires service")
		}
		if !strings.Contains(m.UI.URL, "${PORT}") {
			add("ui.url must contain ${PORT} when ui.type=served")
		}
	default:
		add("ui.type must be one of %q, %q, %q", UITypeRemote, UITypeBundled, UITypeServed)
	}

	if m.UI.Protocol != 1 {
		add("ui.protocol must be 1, got %d", m.UI.Protocol)
	}
	if m.UI.DefaultMode != ModeEmbedded && m.UI.DefaultMode != ModeWindow {
		add("ui.defaultMode must be %q or %q", ModeEmbedded, ModeWindow)
	}
	if m.UI.Chrome != ChromeStandard && m.UI.Chrome != ChromeMinimal {
		add("ui.chrome must be %q or %q", ChromeStandard, ChromeMinimal)
	}
	if m.UI.DevURL != "" && !isHTTPURL(m.UI.DevURL) {
		add("ui.devUrl must be an http(s) URL")
	}
	for _, origin := range m.UI.AllowedOrigins {
		if !isHTTPURL(origin) {
			add("ui.allowedOrigins contains invalid origin %q", origin)
		}
	}
	if m.UI.Window != nil {
		if m.UI.Window.Width < 0 || m.UI.Window.Height < 0 ||
			m.UI.Window.MinWidth < 0 || m.UI.Window.MinHeight < 0 {
			add("ui.window sizes must not be negative")
		}
	}
}

func (m Manifest) validateProcess(add func(string, ...any)) {
	process := m.Process
	if process == nil {
		return
	}
	if process.Mode != ModeWorker && process.Mode != ModeServer {
		add("process.mode must be %q or %q", ModeWorker, ModeServer)
	}
	if !safeRelativePath(process.Entry) {
		add("process.entry must be a safe package-relative path")
	}
	if m.Runtime == nil {
		add("runtime is required when process is declared")
	} else {
		if m.Runtime.Kind != RuntimePython && m.Runtime.Kind != RuntimeNode &&
			m.Runtime.Kind != RuntimeBinary && m.Runtime.Kind != RuntimeSystem {
			add("runtime.kind must be python, node, binary or system")
		}
		if (m.Runtime.Kind == RuntimePython || m.Runtime.Kind == RuntimeNode) &&
			!ValidRange(m.Runtime.Constraint) {
			add("runtime.constraint is required for %s runtime", m.Runtime.Kind)
		}
		if m.Runtime.Kind == RuntimeBinary && len(m.Platforms) == 0 {
			add("platforms is required for binary runtime")
		}
	}
	for _, platform := range m.Platforms {
		if !platformPattern.MatchString(platform) {
			add("platforms entry %q must be <os>/<arch>", platform)
		}
	}
	if process.IdleTimeoutMinutes < 0 {
		add("process.idleTimeoutMinutes must not be negative")
	}
	if process.StopTimeoutSeconds < 0 {
		add("process.stopTimeoutSeconds must not be negative")
	}
	switch process.Start {
	case StartLazy, StartOnEnable, StartOnAppStart:
	default:
		add("process.start must be lazy, on-enable or on-app-start")
	}
	switch process.Restart.Policy {
	case RestartOnFailure, RestartAlways, RestartNever:
	default:
		add("process.restart.policy must be on-failure, always or never")
	}
	if process.Restart.MaxRetries < 0 {
		add("process.restart.maxRetries must not be negative")
	}
	if process.Restart.BackoffMs < 0 {
		add("process.restart.backoffMs must not be negative")
	}
	if process.Bridge.MaxConcurrent < 0 ||
		process.Bridge.MaxRequestBytes < 0 ||
		process.Bridge.MaxResponseBytes < 0 {
		add("process.bridge limits must not be negative")
	}
	for name, method := range process.Bridge.Methods {
		if strings.TrimSpace(name) == "" {
			add("process.bridge.methods contains an empty method name")
		}
		if method.TimeoutMs < 0 {
			add("process.bridge.methods[%s].timeoutMs must not be negative", name)
		}
	}
	m.validateBridgeSchemas(process, add)
}

func (m Manifest) validateService(add func(string, ...any)) {
	service := m.Service
	if service == nil {
		return
	}
	if m.Process == nil {
		add("service requires process")
	}
	switch service.Transport {
	case TransportWebSocket, TransportHTTP, TransportMJPEG, TransportWebRTC:
	default:
		add("service.transport must be websocket, http, mjpeg or webrtc")
	}
	if !strings.HasPrefix(service.Path, "/") {
		add("service.path must start with /")
	}
	if service.Auth != ServiceAuthToken {
		add("service.auth must be %q", ServiceAuthToken)
	}
	if service.Bind != ServiceBindLocal {
		add("service.bind must be %q", ServiceBindLocal)
	}
	if service.MaxClients < 0 {
		add("service.maxClients must not be negative")
	}
}

func (m Manifest) validateAgent(add func(string, ...any)) {
	seen := make(map[string]struct{}, len(m.Agent.Tools))
	for index, tool := range m.Agent.Tools {
		label := tool.Name
		if label == "" {
			label = fmt.Sprintf("#%d", index)
		}
		if !toolNamePattern.MatchString(tool.Name) {
			add("agent.tools[%s].name is invalid", label)
		}
		if _, exists := seen[tool.Name]; exists {
			add("agent.tools contains duplicate name %q", tool.Name)
		}
		seen[tool.Name] = struct{}{}
		if strings.TrimSpace(tool.DisplayName) == "" {
			add("agent.tools[%s].displayName is required", label)
		}
		if strings.TrimSpace(tool.Description) == "" {
			add("agent.tools[%s].description is required", label)
		}
		if tool.InputSchema == nil {
			add("agent.tools[%s].inputSchema is required", label)
		}
		if len(ToolName(m.ID, tool.Name)) > 64 {
			add("agent.tools[%s] exceeds the 64 character tool name limit", label)
		}
		if tool.TimeoutMs < 0 {
			add("agent.tools[%s].timeoutMs must not be negative", label)
		}
		validateSchema(fmt.Sprintf("agent.tools[%s].outputSchema", label), tool.OutputSchema, add)

		switch tool.Handler.Kind {
		case HandlerProcess:
			if tool.Handler.Target != "" {
				add("agent.tools[%s].handler.target is only valid for ui handlers", label)
			}
			if tool.AutoOpen {
				add("agent.tools[%s].autoOpen is only valid for ui handlers", label)
			}
		case HandlerUI:
			switch tool.Handler.Target {
			case TargetActive, TargetMain, TargetAny:
			default:
				add("agent.tools[%s].handler.target must be active, main or any", label)
			}
			if tool.AutoOpen {
				if !tool.RequiresUI() {
					add("agent.tools[%s].autoOpen requires requiresUiOpen", label)
				}
				if !m.Permissions.Popups {
					add("agent.tools[%s].autoOpen requires permissions.popups", label)
				}
			}
		default:
			add("agent.tools[%s].handler.kind must be process or ui", label)
		}
		if strings.TrimSpace(tool.Handler.Method) == "" {
			add("agent.tools[%s].handler.method is required", label)
		}
	}
}

func (m Manifest) validatePermissions(add func(string, ...any)) {
	switch m.Permissions.Storage {
	case "", StorageProcess, StorageHost:
	default:
		add("permissions.storage must be process or host")
	}
	for _, origin := range m.Permissions.Network {
		if !isConnectSource(origin) {
			add("permissions.network contains invalid origin %q", origin)
		}
	}
}

func (m Manifest) validateSettings(add func(string, ...any)) {
	seen := make(map[string]struct{}, len(m.Settings))
	for index, setting := range m.Settings {
		label := setting.Key
		if label == "" {
			label = fmt.Sprintf("#%d", index)
		}
		if !toolNamePattern.MatchString(setting.Key) {
			add("settings[%s].key is invalid", label)
		}
		if _, exists := seen[setting.Key]; exists {
			add("settings contains duplicate key %q", setting.Key)
		}
		seen[setting.Key] = struct{}{}
		if strings.TrimSpace(setting.Title) == "" {
			add("settings[%s].title is required", label)
		}
		switch setting.Type {
		case SettingString, SettingNumber, SettingBoolean, SettingSecret:
		case SettingSelect:
			if len(setting.Options) == 0 {
				add("settings[%s] of type select requires options", label)
			}
		default:
			add("settings[%s].type must be string, number, boolean, secret or select", label)
		}
		if setting.Min != nil && setting.Max != nil && *setting.Min > *setting.Max {
			add("settings[%s].min is greater than max", label)
		}
		if setting.Env != "" && !envPattern.MatchString(setting.Env) {
			add("settings[%s].env is not a valid environment variable name", label)
		}
	}
}
