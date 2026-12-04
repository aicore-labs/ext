package manifest

import (
	"strings"
	"testing"
)

func TestParseAcceptsManifestWithSchemas(t *testing.T) {
	raw := `{
	  "schemaVersion": 1, "kind": "ui", "id": "com.example.stock", "name": "股票盯盘",
	  "version": "1.2.0", "engines": {"agentStudio": ">=0.6.0"},
	  "runtime": {"kind": "python", "constraint": ">=3.12,<3.16"},
	  "ui": {"type": "bundled", "load": "server", "entry": "ui/index.html", "protocol": 1},
	  "process": {"mode": "worker", "entry": "server.py", "bridge": {
	    "methods": {
	      "watch.add": {
	        "timeoutMs": 5000,
	        "paramsSchema": {"type": "object", "properties": {"symbol": {"type": "string"}}},
	        "resultSchema": {"type": "object", "properties": {"ok": {"type": "boolean"}}}
	      }
	    },
	    "events": ["watch.changed"],
	    "eventSchemas": {"watch.changed": {"type": "object"}}
	  }},
	  "agent": {"tools": [{
	    "name": "watch.add", "displayName": "添加自选", "description": "加入自选",
	    "inputSchema": {"type": "object"},
	    "outputSchema": {"type": "object", "properties": {"count": {"type": "integer"}}},
	    "handler": {"kind": "process", "method": "watch.add"}
	  }]},
	  "permissions": {"agentTools": true}
	}`
	item, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	method := item.Process.Bridge.Methods["watch.add"]
	if method.ParamsSchema["type"] != "object" || method.ResultSchema["type"] != "object" {
		t.Fatalf("method schemas not decoded: %+v", method)
	}
	if item.Process.Bridge.EventSchemas["watch.changed"]["type"] != "object" {
		t.Fatalf("event schema not decoded: %+v", item.Process.Bridge.EventSchemas)
	}
	if item.Agent.Tools[0].OutputSchema["type"] != "object" {
		t.Fatalf("tool output schema not decoded: %+v", item.Agent.Tools[0])
	}
}

func TestParseRejectsNonObjectSchema(t *testing.T) {
	const prefix = `{
	  "schemaVersion": 1, "kind": "ui", "id": "com.example.stock", "name": "股票盯盘",
	  "version": "1.2.0", "engines": {"agentStudio": ">=0.6.0"},
	  "runtime": {"kind": "python", "constraint": ">=3.12,<3.16"},
	  "ui": {"type": "bundled", "load": "server", "entry": "ui/index.html", "protocol": 1},
	  "process": {"mode": "worker", "entry": "server.py", "bridge": {
	    "methods": {"echo": {"timeoutMs": 1000`

	cases := []struct {
		name    string
		process string
	}{
		{
			name:    "params schema is a string",
			process: `, "paramsSchema": "string"}}}, "events": []}`,
		},
		{
			name:    "result schema is an array",
			process: `, "resultSchema": []}}}, "events": []}`,
		},
		{
			name:    "event schema is a number",
			process: `}}}, "events": ["done"], "eventSchemas": {"done": 3}}`,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			document := prefix + testCase.process + `}, "permissions": {}}`
			if _, err := Parse([]byte(document)); err == nil {
				t.Fatalf("non-object schema was accepted")
			}
		})
	}
}

// TestValidateSchemaConstraints 覆盖四个新 Schema 字段的校验规则。
func TestValidateSchemaConstraints(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Manifest)
		wantErr string
	}{
		{
			name: "valid manifest with schemas",
			mutate: func(m *Manifest) {
				m.Process.Bridge.Methods = map[string]Method{
					"echo": {
						TimeoutMs:    1000,
						ParamsSchema: map[string]any{"type": "object"},
						ResultSchema: map[string]any{"type": "string"},
					},
				}
				m.Process.Bridge.Events = []string{"hello.done"}
				m.Process.Bridge.EventSchemas = map[string]map[string]any{
					"hello.done": {"type": "object"},
				}
				m.Agent.Tools[0].OutputSchema = map[string]any{"type": "object"}
			},
		},
		{
			name: "params schema must declare a type",
			mutate: func(m *Manifest) {
				m.Process.Bridge.Methods = map[string]Method{
					"echo": {ParamsSchema: map[string]any{"properties": map[string]any{}}},
				}
			},
			wantErr: "paramsSchema",
		},
		{
			name: "params schema must not be empty",
			mutate: func(m *Manifest) {
				m.Process.Bridge.Methods = map[string]Method{
					"echo": {ParamsSchema: map[string]any{}},
				}
			},
			wantErr: "non-empty",
		},
		{
			name: "schema size is capped",
			mutate: func(m *Manifest) {
				m.Process.Bridge.Methods = map[string]Method{
					"echo": {ResultSchema: map[string]any{
						"type":        "object",
						"description": strings.Repeat("x", MaxSchemaBytes),
					}},
				}
			},
			wantErr: "schema limit",
		},
		{
			name: "event schema must be a declared event",
			mutate: func(m *Manifest) {
				m.Process.Bridge.Events = []string{"watch.changed"}
				m.Process.Bridge.EventSchemas = map[string]map[string]any{
					"hello.done": {"type": "object"},
				}
			},
			wantErr: "eventSchemas",
		},
		{
			name: "event schema type must be a string",
			mutate: func(m *Manifest) {
				m.Process.Bridge.Events = []string{"hello.done"}
				m.Process.Bridge.EventSchemas = map[string]map[string]any{
					"hello.done": {"type": 1},
				}
			},
			wantErr: "string \"type\"",
		},
		{
			name: "output schema type must be a string",
			mutate: func(m *Manifest) {
				m.Agent.Tools[0].OutputSchema = map[string]any{"type": []any{"object"}}
			},
			wantErr: "outputSchema",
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
