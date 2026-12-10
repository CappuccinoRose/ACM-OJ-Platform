package judge

import "testing"

func TestOutputsEqualIgnoresLineTrailingWhitespaceAndFinalBlankLines(t *testing.T) {
	cases := []struct {
		name     string
		actual   string
		expected string
		equal    bool
	}{
		{"identical", "1\n2\n", "1\n2\n", true},
		{"trailing spaces", "1  \n2\t\r\n", "1\n2", true},
		{"missing final newline", "1\n2", "1\n2\n\n", true},
		{"internal blank line", "1\n\n2", "1\n2", false},
		{"value difference", "1\n3\n", "1\n2\n", false},
		{"internal spaces", "1 2\n", "12\n", false},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := OutputsEqual(item.actual, item.expected); got != item.equal {
				t.Fatalf("OutputsEqual(%q,%q)=%v want %v", item.actual, item.expected, got, item.equal)
			}
		})
	}
}
