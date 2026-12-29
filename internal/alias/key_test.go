package alias

import (
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/require"
)

func TestKeyMatchesSimpleFold(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		next := unicode.SimpleFold(r)
		if next == r {
			continue
		}
		require.Equal(t, Key(string(r)), Key(string(next)), "case pair %U and %U", r, next)
	}
	for _, s := range []string{"i", "İ", "ı", "I", "Σ", "σ", "ς", "S", "ſ", "K", "k", "개발", "DEV", "dev"} {
		require.True(t, strings.EqualFold(s, Key(s)))
	}
}
