package manifest

import "testing"

func TestSatisfiesRange(t *testing.T) {
	cases := []struct {
		name       string
		version    string
		constraint string
		want       bool
	}{
		{"engine lower", "0.6.0", ">=0.6.0 <1.0.0", true},
		{"engine upper", "1.0.0", ">=0.6.0 <1.0.0", false},
		{"engine inside", "0.9.9", ">=0.6.0 <1.0.0", true},
		{"two part range", "3.12.4", ">=3.12,<3.16", true},
		{"two part range upper", "3.16.0", ">=3.12,<3.16", false},
		{"caret minor", "0.6.5", "^0.6.0", true},
		{"caret minor upper", "0.7.0", "^0.6.0", false},
		{"caret patch", "0.0.3", "^0.0.3", true},
		{"caret patch upper", "0.0.4", "^0.0.3", false},
		{"tilde two parts", "1.2.9", "~1.2", true},
		{"tilde two parts upper", "1.3.0", "~1.2", false},
		{"tilde one part", "1.9.0", "~1", true},
		{"tilde one part upper", "2.0.0", "~1", false},
		{"exact", "1.2.3", "1.2.3", true},
		{"exact mismatch", "1.2.4", "1.2.3", false},
		{"wildcard", "9.9.9", "*", true},
		{"empty constraint", "1.0.0", "", false},
		{"invalid version", "v1", ">=1.0.0", false},
		{"invalid operand", "1.0.0", ">=abc", false},
		{"space after operator", "1.0.0", ">= 1.0.0", false},
		{"prerelease version", "1.2.3-beta.1", ">=1.2.0", true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := SatisfiesRange(testCase.version, testCase.constraint); got != testCase.want {
				t.Fatalf("SatisfiesRange(%q, %q) = %v, want %v",
					testCase.version, testCase.constraint, got, testCase.want)
			}
		})
	}
}
