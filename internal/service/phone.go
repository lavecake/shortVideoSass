package service

import "strings"

// NormalizeCNPhone normalizes a CN phone number into an "E.164-ish" format used by this MVP.
//
// Current rules:
// - "13800138000"  -> "+8613800138000"
// - "+8613800138000" stays as-is
// - otherwise returns trimmed input as-is
//
// Replace with a proper E.164 normalizer when integrating an SMS provider.
func NormalizeCNPhone(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return ""
	}
	if len(s) == 11 && s[0] == '1' {
		return "+86" + s
	}
	if strings.HasPrefix(s, "+86") {
		return s
	}
	return s
}
