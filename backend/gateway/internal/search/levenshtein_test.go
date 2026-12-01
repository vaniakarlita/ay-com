package search

import "testing"

func TestDamerauLevenshtein(t *testing.T) {
	tests := []struct {
		s1       string
		s2       string
		expected int
	}{
		{"", "", 0},
		{"a", "", 1},
		{"", "abc", 3},
		{"same", "same", 0},
		{"Same", "same", 0},
		{"ab", "ba", 1},
		{"ca", "abc", 2},
		{"kitten", "sitting", 3},
		{"hello", "hlelo", 1},
		{"aycom", "aycom", 0},
		{"adrian", "adriann", 1},
		{"adrian", "ardian", 1},
	}

	for _, tt := range tests {
		dist := DamerauLevenshtein(tt.s1, tt.s2)
		if dist != tt.expected {
			t.Errorf("DamerauLevenshtein(%q, %q) = %d; want %d", tt.s1, tt.s2, dist, tt.expected)
		}
	}
}
