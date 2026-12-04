package manifest

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MaxSchemaBytes 是单个 JSON Schema 片段序列化后的上限。
const MaxSchemaBytes = 32 * 1024

// validateSchema 校验一个可选的 JSON Schema 片段。
//
// 规则只覆盖代码生成需要的部分：必须是非空对象、声明字符串 type、
// 序列化后不超过 32 KiB。校验失败时返回 false，避免继续做尺寸判断。
func validateSchema(label string, schema map[string]any, add func(string, ...any)) bool {
	if schema == nil {
		return true
	}
	if len(schema) == 0 {
		add("%s must be a non-empty JSON object", label)
		return false
	}
	encoded, err := json.Marshal(schema)
	if err != nil {
		add("%s cannot be encoded as JSON: %v", label, err)
		return false
	}
	if len(encoded) > MaxSchemaBytes {
		add("%s exceeds the %d byte schema limit", label, MaxSchemaBytes)
		return false
	}
	kind, ok := schema["type"].(string)
	if !ok || strings.TrimSpace(kind) == "" {
		add(`%s must declare a string "type"`, label)
		return false
	}
	return true
}

// validateBridgeSchemas 校验桥接方法的入参/返回 Schema 与事件 Schema。
//
// 调用方保证 process 非空；eventSchemas 的 key 必须已在 bridge.events 中声明。
func (m Manifest) validateBridgeSchemas(process *Process, add func(string, ...any)) {
	for name, method := range process.Bridge.Methods {
		label := fmt.Sprintf("process.bridge.methods[%s]", name)
		validateSchema(label+".paramsSchema", method.ParamsSchema, add)
		validateSchema(label+".resultSchema", method.ResultSchema, add)
	}

	declared := make(map[string]struct{}, len(process.Bridge.Events))
	for _, event := range process.Bridge.Events {
		declared[event] = struct{}{}
	}
	for name, schema := range process.Bridge.EventSchemas {
		label := fmt.Sprintf("process.bridge.eventSchemas[%s]", name)
		if strings.TrimSpace(name) == "" {
			add("process.bridge.eventSchemas contains an empty event name")
		}
		if _, ok := declared[name]; !ok {
			add("%s is not declared in process.bridge.events", label)
		}
		validateSchema(label, schema, add)
	}
}
