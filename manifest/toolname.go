package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Slug 把扩展 ID 转换为工具命名空间片段。
//
// 保留小写字母与数字，其余字符折叠为单个下划线，截断后追加 6 位短哈希，
// 保证不同 ID 清洗后不会碰撞。
func Slug(id string) string {
	builder := strings.Builder{}
	lastUnderscore := false
	for _, char := range strings.ToLower(id) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
			lastUnderscore = false
		case !lastUnderscore:
			builder.WriteRune('_')
			lastUnderscore = true
		}
		if builder.Len() >= 24 {
			break
		}
	}

	cleaned := strings.Trim(builder.String(), "_")
	if cleaned == "" {
		cleaned = "ext"
	}
	sum := sha256.Sum256([]byte(id))
	return cleaned + "_" + hex.EncodeToString(sum[:3])
}

// ToolName 返回扩展工具在 Agent 侧的全局名称。
//
// 名称是画布持久化契约：只随扩展 ID 与工具名变化，不受显示名影响。
func ToolName(extensionID, toolName string) string {
	return "ext__" + Slug(extensionID) + "__" + toolName
}
