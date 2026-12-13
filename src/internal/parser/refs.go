package parser

import (
	"strings"
	"unicode/utf8"
)

var namedRefs = map[string]rune{
	"amp":  '&',
	"lt":   '<',
	"gt":   '>',
	"quot": '"',
	"apos": '\'',
	"nbsp": '\u00a0',
}

// decodeRefs decodes character references (spec section 2.4). References
// that are not recognized are left as they are.
func decodeRefs(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '&' {
			if r, n, ok := parseRef(s[i:]); ok {
				b.WriteRune(r)
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// parseRef parses the reference at the start of s, which begins with '&'. It
// returns the character and the length of the reference.
func parseRef(s string) (rune, int, bool) {
	if len(s) < 3 {
		return 0, 0, false
	}
	if s[1] != '#' {
		semi := strings.IndexByte(s, ';')
		if semi < 0 {
			return 0, 0, false
		}
		r, ok := namedRefs[s[1:semi]]
		return r, semi + 1, ok
	}

	i, base := 2, 10
	if s[2] == 'x' || s[2] == 'X' {
		i, base = 3, 16
	}
	start := i
	v := 0
	for ; i < len(s); i++ {
		d := digitValue(s[i], base)
		if d < 0 {
			break
		}
		if v <= utf8.MaxRune {
			v = v*base + d
		}
	}
	if i == start || i >= len(s) || s[i] != ';' {
		return 0, 0, false
	}
	r := rune(v)
	if v == 0 || v > utf8.MaxRune || r >= 0xD800 && r <= 0xDFFF {
		r = utf8.RuneError
	}
	return r, i + 1, true
}

func digitValue(c byte, base int) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case base == 16 && c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case base == 16 && c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}
