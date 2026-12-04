package manifest

import (
	"regexp"
	"strings"
)

var (
	versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	loosePattern   = regexp.MustCompile(`^\d+(\.\d+)?(\.\d+)?(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
)

// ValidVersion 判断是否为完整的 SemVer 版本号（扩展自身版本必须完整）。
func ValidVersion(value string) bool {
	return versionPattern.MatchString(value)
}

// ValidRange 判断是否为合法的版本范围。
//
// 支持空白或逗号分隔的多个条件，条件可带 >、>=、<、<=、=、^、~ 前缀，
// 也允许部分版本（例如 Python 的 >=3.12,<3.16）与全通配 *。
func ValidRange(value string) bool {
	fields := strings.Fields(strings.ReplaceAll(value, ",", " "))
	if len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		if field == "*" {
			continue
		}
		rest := strings.TrimLeft(field, "<>=^~")
		if rest == "" || rest == field && !startsWithDigit(field) {
			return false
		}
		operator := field[:len(field)-len(rest)]
		switch operator {
		case "", ">", ">=", "<", "<=", "=", "^", "~":
		default:
			return false
		}
		if !loosePattern.MatchString(rest) {
			return false
		}
	}
	return true
}

func startsWithDigit(value string) bool {
	if value == "" {
		return false
	}
	return value[0] >= '0' && value[0] <= '9'
}
