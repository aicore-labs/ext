package manifest

import (
	"strconv"
	"strings"
)

type semverParts struct {
	major int
	minor int
	patch int
}

// SatisfiesRange 判断 version 是否满足 SemVer 范围表达式。
//
// 支持空格或逗号分隔的多个条件，操作符 >、>=、<、<=、=、^、~ 与通配 *；
// 操作数允许省略 patch（例如 >=3.12）。非法输入返回 false。
func SatisfiesRange(version, constraint string) bool {
	current, ok := parseSemver(version)
	if !ok {
		return false
	}
	fields := strings.Fields(strings.ReplaceAll(constraint, ",", " "))
	if len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		if field == "*" {
			continue
		}
		rest := strings.TrimLeft(field, "<>=^~")
		if rest == "" {
			return false
		}
		operator := field[:len(field)-len(rest)]
		operand, ok := parseSemver(rest)
		if !ok {
			return false
		}
		if !satisfiesOne(current, operator, operand, versionPrecision(rest)) {
			return false
		}
	}
	return true
}

func satisfiesOne(current semverParts, operator string, operand semverParts, precision int) bool {
	comparison := compareParts(current, operand)
	switch operator {
	case "", "=":
		return comparison == 0
	case ">":
		return comparison > 0
	case ">=":
		return comparison >= 0
	case "<":
		return comparison < 0
	case "<=":
		return comparison <= 0
	case "^":
		upper := caretUpper(operand)
		return comparison >= 0 && compareParts(current, upper) < 0
	case "~":
		upper := tildeUpper(operand, precision)
		return comparison >= 0 && compareParts(current, upper) < 0
	default:
		return false
	}
}

func caretUpper(operand semverParts) semverParts {
	switch {
	case operand.major > 0:
		return semverParts{major: operand.major + 1}
	case operand.minor > 0:
		return semverParts{minor: operand.minor + 1}
	default:
		return semverParts{patch: operand.patch + 1}
	}
}

func tildeUpper(operand semverParts, precision int) semverParts {
	if precision >= 2 {
		return semverParts{major: operand.major, minor: operand.minor + 1}
	}
	return semverParts{major: operand.major + 1}
}

func parseSemver(value string) (semverParts, bool) {
	value = strings.TrimSpace(value)
	if index := strings.IndexAny(value, "-+"); index >= 0 {
		value = value[:index]
	}
	segments := strings.Split(value, ".")
	if len(segments) == 0 || len(segments) > 3 {
		return semverParts{}, false
	}
	numbers := make([]int, len(segments))
	for index, segment := range segments {
		if segment == "" {
			return semverParts{}, false
		}
		number, err := strconv.Atoi(segment)
		if err != nil || number < 0 {
			return semverParts{}, false
		}
		numbers[index] = number
	}

	parts := semverParts{major: numbers[0]}
	if len(numbers) > 1 {
		parts.minor = numbers[1]
	}
	if len(numbers) > 2 {
		parts.patch = numbers[2]
	}
	return parts, true
}

func versionPrecision(value string) int {
	value = strings.TrimSpace(value)
	if index := strings.IndexAny(value, "-+"); index >= 0 {
		value = value[:index]
	}
	return strings.Count(value, ".") + 1
}

func compareParts(left, right semverParts) int {
	switch {
	case left.major != right.major:
		if left.major < right.major {
			return -1
		}
		return 1
	case left.minor != right.minor:
		if left.minor < right.minor {
			return -1
		}
		return 1
	case left.patch != right.patch:
		if left.patch < right.patch {
			return -1
		}
		return 1
	default:
		return 0
	}
}
