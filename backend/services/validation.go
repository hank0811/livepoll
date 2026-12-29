package services

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// cleanLine trims text, removes control characters and collapses whitespace,
// so "  A \n B " and "A B" are treated as the same option.
func cleanLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// length counts characters as people see them, not bytes.
func length(s string) int { return utf8.RuneCountInString(s) }
