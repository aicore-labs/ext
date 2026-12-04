package manifest

// baseManifest 返回一份已归一化、可通过校验的完整 manifest，
// 供校验类测试按场景逐项篡改。
func baseManifest() Manifest {
	item := Manifest{
		SchemaVersion: 1,
		Kind:          KindUI,
		ID:            "com.example.stock",
		Name:          "股票盯盘",
		Version:       "1.2.0",
		Engines:       Engines{AgentStudio: ">=0.6.0 <1.0.0"},
		UI: UI{
			Type:     UITypeBundled,
			Load:     UILoadServer,
			Entry:    "ui/index.html",
			Protocol: 1,
		},
		Process: &Process{
			Mode:  ModeWorker,
			Entry: "server.py",
		},
		Runtime:     &Runtime{Kind: RuntimePython, Constraint: ">=3.12,<3.16"},
		Permissions: Permissions{AgentTools: true},
		Agent: Agent{Tools: []Tool{{
			Name:        "watch.add",
			DisplayName: "添加自选",
			Description: "把一只股票加入自选列表",
			InputSchema: map[string]any{"type": "object"},
			Handler:     Handler{Kind: HandlerProcess, Method: "watch.add"},
		}}},
	}
	item.Normalize()
	return item
}
