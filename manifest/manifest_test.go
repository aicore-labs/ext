package manifest

import (
	"errors"
	"strings"
	"testing"
)

func TestParseFullManifestAppliesDefaults(t *testing.T) {
	raw := `{
	  "schemaVersion": 1,
	  "kind": "ui",
	  "id": "com.example.stock",
	  "name": "股票盯盘",
	  "version": "1.2.0",
	  "engines": {"agentStudio": ">=0.6.0 <1.0.0"},
	  "runtime": {"kind": "python", "constraint": ">=3.12,<3.16"},
	  "ui": {"type": "bundled", "load": "server", "entry": "ui/index.html", "protocol": 1},
	  "process": {"mode": "worker", "entry": "server.py"},
	  "agent": {"tools": [
	    {"name": "watch.add", "displayName": "添加自选", "description": "加入自选",
	     "inputSchema": {"type": "object"}, "handler": {"kind": "process", "method": "watch.add"}}
	  ]},
	  "permissions": {"agentTools": true}
	}`

	item, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if item.UI.DefaultMode != ModeEmbedded || item.UI.Chrome != ChromeStandard {
		t.Fatalf("ui defaults not applied: %+v", item.UI)
	}
	if item.UI.Sidebar == nil || item.UI.Sidebar.Group != "扩展" {
		t.Fatalf("sidebar default not applied: %+v", item.UI.Sidebar)
	}
	if item.UI.Window == nil || item.UI.Window.Width != 1100 {
		t.Fatalf("window defaults not applied: %+v", item.UI.Window)
	}
	if item.Process.IdleTimeoutMinutes != 10 || item.Process.StopTimeoutSeconds != 5 {
		t.Fatalf("process defaults not applied: %+v", item.Process)
	}
	if item.Process.Restart.Policy != RestartOnFailure || item.Process.Bridge.MaxConcurrent != 8 {
		t.Fatalf("restart/bridge defaults not applied: %+v", item.Process)
	}
	if item.Permissions.Storage != StorageProcess {
		t.Fatalf("storage default = %q, want process", item.Permissions.Storage)
	}
	if item.Agent.Tools[0].TimeoutMs != 30000 {
		t.Fatalf("tool timeout = %d, want 30000", item.Agent.Tools[0].TimeoutMs)
	}
	if item.Agent.Tools[0].Handler.Method != "watch.add" {
		t.Fatalf("unexpected handler: %+v", item.Agent.Tools[0].Handler)
	}
}

func TestParseUIOnlyDefaultsStorageToHost(t *testing.T) {
	raw := `{
	  "schemaVersion": 1, "kind": "ui", "id": "static.panel", "name": "轻量面板",
	  "version": "0.1.0", "engines": {"agentStudio": ">=0.6.0"},
	  "ui": {"type": "bundled", "load": "inline", "entry": "index.html", "protocol": 1},
	  "permissions": {}
	}`
	item, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if item.Permissions.Storage != StorageHost {
		t.Fatalf("storage = %q, want host", item.Permissions.Storage)
	}
	if !item.UI.PopoutAllowed() || !item.UI.PersistsState() {
		t.Fatalf("boolean defaults should be true")
	}
}

func TestParseRejectsUnknownField(t *testing.T) {
	raw := `{
	  "schemaVersion": 1, "kind": "ui", "id": "com.example.x", "name": "X",
	  "version": "1.0.0", "engines": {"agentStudio": ">=0.6.0"}, "unexpected": 1,
	  "ui": {"type": "bundled", "load": "server", "entry": "index.html", "protocol": 1},
	  "permissions": {}
	}`
	if _, err := Parse([]byte(raw)); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("want unknown field error, got %v", err)
	}
}

func TestParseRejectsTrailingContent(t *testing.T) {
	raw := `{"schemaVersion":1}{"schemaVersion":2}`
	if _, err := Parse([]byte(raw)); err == nil {
		t.Fatalf("want trailing content error")
	}
}

func TestValidateTableDriven(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Manifest)
		wantErr string
	}{
		{
			name:    "schema version must be one",
			mutate:  func(m *Manifest) { m.SchemaVersion = 2 },
			wantErr: "schemaVersion",
		},
		{
			name:    "kind must be ui",
			mutate:  func(m *Manifest) { m.Kind = "process" },
			wantErr: "kind",
		},
		{
			name:    "id must match pattern",
			mutate:  func(m *Manifest) { m.ID = "Com.Example" },
			wantErr: "id must match",
		},
		{
			name:    "version must be semver",
			mutate:  func(m *Manifest) { m.Version = "1.2" },
			wantErr: "version",
		},
		{
			name:    "engines required",
			mutate:  func(m *Manifest) { m.Engines.AgentStudio = "" },
			wantErr: "engines.agentStudio",
		},
		{
			name:    "remote ui cannot declare process",
			mutate:  func(m *Manifest) { m.UI.Type = UITypeRemote; m.UI.URL = "https://app.example.com" },
			wantErr: "does not allow process",
		},
		{
			name: "bundled ui requires safe entry",
			mutate: func(m *Manifest) {
				m.UI.Entry = "../escape.html"
			},
			wantErr: "ui.entry",
		},
		{
			name: "bundled ui requires known load",
			mutate: func(m *Manifest) {
				m.UI.Load = "iframe"
			},
			wantErr: "ui.load",
		},
		{
			name: "bundled ui process must be worker",
			mutate: func(m *Manifest) {
				m.Process.Mode = ModeServer
			},
			wantErr: "process.mode",
		},
		{
			name: "served ui requires process",
			mutate: func(m *Manifest) {
				m.UI.Type = UITypeServed
				m.UI.URL = "http://127.0.0.1:${PORT}/"
				m.Process = nil
			},
			wantErr: "served requires process",
		},
		{
			name: "served ui url requires port template",
			mutate: func(m *Manifest) {
				m.UI.Type = UITypeServed
				m.UI.URL = "http://127.0.0.1:8000/"
				m.Process.Mode = ModeServer
			},
			wantErr: "${PORT}",
		},
		{
			name: "protocol must be one",
			mutate: func(m *Manifest) {
				m.UI.Protocol = 2
			},
			wantErr: "ui.protocol",
		},
		{
			name: "default mode enum",
			mutate: func(m *Manifest) {
				m.UI.DefaultMode = "float"
			},
			wantErr: "ui.defaultMode",
		},
		{
			name: "python runtime requires constraint",
			mutate: func(m *Manifest) {
				m.Runtime.Constraint = ""
			},
			wantErr: "runtime.constraint",
		},
		{
			name: "binary runtime requires platforms",
			mutate: func(m *Manifest) {
				m.Runtime.Kind = RuntimeBinary
			},
			wantErr: "platforms is required",
		},
		{
			name: "platform format",
			mutate: func(m *Manifest) {
				m.Runtime.Kind = RuntimeBinary
				m.Platforms = []string{"windows"}
			},
			wantErr: "platforms entry",
		},
		{
			name: "process start enum",
			mutate: func(m *Manifest) {
				m.Process.Start = "eager"
			},
			wantErr: "process.start",
		},
		{
			name: "restart policy enum",
			mutate: func(m *Manifest) {
				m.Process.Restart.Policy = "sometimes"
			},
			wantErr: "restart.policy",
		},
		{
			name: "service requires process",
			mutate: func(m *Manifest) {
				m.Process = nil
				m.Service = &Service{Transport: TransportWebSocket}
				m.Service.Path = "/"
				m.Service.Auth = ServiceAuthToken
				m.Service.Bind = ServiceBindLocal
			},
			wantErr: "service requires process",
		},
		{
			name: "service transport enum",
			mutate: func(m *Manifest) {
				m.Service = &Service{Transport: "quic"}
				m.Service.Path = "/"
				m.Service.Auth = ServiceAuthToken
				m.Service.Bind = ServiceBindLocal
			},
			wantErr: "service.transport",
		},
		{
			name: "service path must be absolute",
			mutate: func(m *Manifest) {
				m.Service = &Service{Transport: TransportWebSocket}
				m.Service.Path = "quotes"
				m.Service.Auth = ServiceAuthToken
				m.Service.Bind = ServiceBindLocal
			},
			wantErr: "service.path",
		},
		{
			name: "duplicate tool names",
			mutate: func(m *Manifest) {
				m.Agent.Tools = append(m.Agent.Tools, m.Agent.Tools[0])
			},
			wantErr: "duplicate name",
		},
		{
			name: "tool input schema required",
			mutate: func(m *Manifest) {
				m.Agent.Tools[0].InputSchema = nil
			},
			wantErr: "inputSchema",
		},
		{
			name: "process handler rejects target",
			mutate: func(m *Manifest) {
				m.Agent.Tools[0].Handler.Target = TargetAny
			},
			wantErr: "handler.target",
		},
		{
			name: "ui handler target enum",
			mutate: func(m *Manifest) {
				m.Agent.Tools[0].Handler.Kind = HandlerUI
				m.Agent.Tools[0].Handler.Target = "screen"
			},
			wantErr: "handler.target",
		},
		{
			name: "handler kind enum",
			mutate: func(m *Manifest) {
				m.Agent.Tools[0].Handler.Kind = "wasm"
			},
			wantErr: "handler.kind",
		},
		{
			name: "permissions storage enum",
			mutate: func(m *Manifest) {
				m.Permissions.Storage = "cloud"
			},
			wantErr: "permissions.storage",
		},
		{
			name: "permissions network accepts websocket origins",
			mutate: func(m *Manifest) {
				m.Permissions.Network = []string{"ws://127.0.0.1:*", "wss://stream.example.com"}
			},
		},
		{
			name: "permissions network rejects unsupported scheme",
			mutate: func(m *Manifest) {
				m.Permissions.Network = []string{"ftp://example.com"}
			},
			wantErr: "permissions.network",
		},
		{
			name: "settings duplicate key",
			mutate: func(m *Manifest) {
				m.Settings = []Setting{
					{Key: "A", Title: "A", Type: SettingString},
					{Key: "A", Title: "B", Type: SettingString},
				}
			},
			wantErr: "duplicate key",
		},
		{
			name: "select requires options",
			mutate: func(m *Manifest) {
				m.Settings = []Setting{{Key: "A", Title: "A", Type: SettingSelect}}
			},
			wantErr: "requires options",
		},
		{
			name: "setting min greater than max",
			mutate: func(m *Manifest) {
				low, high := 10.0, 1.0
				m.Settings = []Setting{{Key: "N", Title: "N", Type: SettingNumber, Min: &low, Max: &high}}
			},
			wantErr: "min is greater than max",
		},
		{
			name: "setting env pattern",
			mutate: func(m *Manifest) {
				m.Settings = []Setting{{Key: "K", Title: "K", Type: SettingSecret, Env: "1BAD"}}
			},
			wantErr: "environment variable",
		},
		{
			name: "valid served manifest",
			mutate: func(m *Manifest) {
				m.UI.Type = UITypeServed
				m.UI.URL = "http://127.0.0.1:${PORT}/"
				m.UI.Load = ""
				m.UI.Entry = ""
				m.Process.Mode = ModeServer
				m.Service = &Service{Transport: TransportHTTP, Path: "/api/ws"}
				m.Service.Auth = ServiceAuthToken
				m.Service.Bind = ServiceBindLocal
			},
		},
		{
			name: "served ui requires service",
			mutate: func(m *Manifest) {
				m.UI.Type = UITypeServed
				m.UI.URL = "http://127.0.0.1:${PORT}/"
				m.UI.Load = ""
				m.UI.Entry = ""
				m.Process.Mode = ModeServer
			},
			wantErr: "served requires service",
		},
		{
			name: "valid remote manifest",
			mutate: func(m *Manifest) {
				m.UI = UI{Type: UITypeRemote, URL: "https://app.example.com", Protocol: 1}
				m.Normalize()
				m.Process = nil
				m.Runtime = nil
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			item := baseManifest()
			testCase.mutate(&item)
			err := item.Validate()
			if testCase.wantErr == "" {
				if err != nil {
					t.Fatalf("want valid, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("want error containing %q, got nil", testCase.wantErr)
			}
			if !strings.Contains(err.Error(), testCase.wantErr) {
				t.Fatalf("want error containing %q, got %v", testCase.wantErr, err)
			}
		})
	}
}

func TestValidationErrorAggregatesProblems(t *testing.T) {
	item := baseManifest()
	item.SchemaVersion = 3
	item.Kind = "other"
	err := item.Validate()
	if err == nil {
		t.Fatalf("want validation error")
	}
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("want *ValidationError, got %T", err)
	}
	if len(validation.Problems) < 2 {
		t.Fatalf("want multiple problems, got %v", validation.Problems)
	}
}
