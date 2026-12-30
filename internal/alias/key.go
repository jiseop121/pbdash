// Package alias provides map keys for case-insensitive PocketBase aliases.
package alias

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Key gives equal keys exactly when strings.EqualFold matches. Lowercasing
// alone merges i with İ and fails to match the two lowercase sigmas.
func Key(name string) string {
	return strings.Map(foldRune, name)
}

func foldRune(r rune) rune {
	// Choose one representative of the Unicode simple-fold cycle. Keep ASCII
	// keys lowercase so the common case does not need a new string.
	if r < utf8.RuneSelf {
		return unicode.ToLower(r)
	}
	first := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		first = min(first, next)
	}
	if first < utf8.RuneSelf {
		return unicode.ToLower(first)
	}
	return first
}
