package api

import (
	"strings"
	"unicode"
)

// Printable removes control characters from text written by other users. They
// could otherwise send escape sequences to the terminal.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// PrintableLine is like Printable, for text that must stay on one line.
func PrintableLine(s string) string { return strings.ReplaceAll(Printable(s), "\n", " ") }
