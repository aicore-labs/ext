package manifest

import (
	"strings"
	"testing"
)

func TestValidRange(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{">=0.6.0 <1.0.0", true},
		{">=3.12,<3.16", true},
		{"^0.6.0", true},
		{"~1.2", true},
		{"*", true},
		{"1.2.3", true},
		{"", false},
		{">=", false},
		{"abc", false},
		{">= 1.0.0", false},
		{"=>1.0.0", false},
	}
	for _, testCase := range cases {
		if got := ValidRange(testCase.value); got != testCase.want {
			t.Fatalf("ValidRange(%q) = %v, want %v", testCase.value, got, testCase.want)
		}
	}
}

func TestSlugAndToolName(t *testing.T) {
	first := ToolName("com.example.stock", "chart.select")
	second := ToolName("com.example.stock", "chart.select")
	if first != second {
		t.Fatalf("tool name must be stable: %q vs %q", first, second)
	}
	if !strings.HasPrefix(first, "ext__") {
		t.Fatalf("tool name prefix: %q", first)
	}
	if len(first) > 64 {
		t.Fatalf("tool name too long: %q", first)
	}

	sameClean := ToolName("com.example.a", "x")
	otherClean := ToolName("com-example-a", "x")
	if sameClean == otherClean {
		t.Fatalf("different ids must not collide: %q", sameClean)
	}
}
