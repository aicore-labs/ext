package manifest

import (
	"path"
	"strings"
)

// safeRelativePath 判断包内相对路径是否安全。
//
// 只接受正斜杠分隔的相对路径：拒绝绝对路径、盘符、.. 段、NUL 与反斜杠，
// 避免解包或静态宿主阶段出现路径穿越。
func safeRelativePath(value string) bool {
	if value == "" || strings.ContainsRune(value, 0) || strings.Contains(value, `\`) {
		return false
	}
	if strings.HasPrefix(value, "/") || strings.Contains(value, ":") {
		return false
	}
	cleaned := path.Clean(value)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return false
	}
	for _, segment := range strings.Split(cleaned, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}

// isHTTPURL 判断是否为 http/https 绝对地址。
func isHTTPURL(value string) bool {
	return strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://")
}

// isConnectSource 判断是否为可写入 CSP connect-src 的 http(s)/ws(s) 来源。
func isConnectSource(value string) bool {
	return isHTTPURL(value) ||
		strings.HasPrefix(value, "wss://") ||
		strings.HasPrefix(value, "ws://")
}
