package service

import "strings"

func escapeLikePattern(s string) string {
	// Escape characters that have special meaning in LIKE/ILIKE patterns.
	// We use `ESCAPE '\\'` in SQL, so a single backslash escapes `%` and `_`.
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
