package browser

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// accessKey is a parsed accesskey attribute (spec section 9.3).
type accessKey struct {
	ctrl, alt, shift bool
	r                rune // a character, or 0
	fn               int  // 1–12 for F1–F12, or 0
}

// parseAccessKey parses a key such as "s", "Alt+s", "Ctrl+S" or "Shift+F2".
func parseAccessKey(s string) (accessKey, bool) {
	s = strings.TrimSpace(s)
	var k accessKey
	key := s
	if i := strings.LastIndex(s[:max(len(s)-1, 0)], "+"); i >= 0 {
		key = s[i+1:]
		for _, m := range strings.Split(s[:i], "+") {
			switch strings.ToLower(strings.TrimSpace(m)) {
			case "ctrl":
				k.ctrl = true
			case "alt":
				k.alt = true
			case "shift":
				k.shift = true
			default:
				return accessKey{}, false
			}
		}
	}
	if utf8.RuneCountInString(key) == 1 {
		k.r, _ = utf8.DecodeRuneInString(key)
		// Shift is only allowed with function keys; Ctrl only with letters,
		// whose case does not matter then.
		if k.shift || (k.ctrl && !unicode.IsLetter(k.r)) {
			return accessKey{}, false
		}
		if k.ctrl {
			k.r = unicode.ToLower(k.r)
		}
		return k, true
	}
	if len(key) >= 2 && (key[0] == 'F' || key[0] == 'f') {
		if n, err := strconv.Atoi(key[1:]); err == nil && n >= 1 && n <= 12 {
			k.fn = n
			return k, true
		}
	}
	return accessKey{}, false
}

// plain reports whether the key is a character without modifiers, which
// does not work while a text control has the focus.
func (k accessKey) plain() bool { return k.r != 0 && !k.ctrl && !k.alt }

// matches reports whether event is this key. Keys that terminals cannot tell
// apart from others, such as Ctrl+I (Tab), never match.
func (k accessKey) matches(event *tcell.EventKey) bool {
	mods := event.Modifiers()
	ctrl, alt, shift := mods&tcell.ModCtrl != 0, mods&tcell.ModAlt != 0, mods&tcell.ModShift != 0
	switch {
	case k.fn > 0:
		return event.Key() == tcell.KeyF1+tcell.Key(k.fn-1) && ctrl == k.ctrl && alt == k.alt && shift == k.shift
	case k.ctrl:
		if k.r < 'a' || k.r > 'z' || strings.ContainsRune("himj", k.r) {
			return false
		}
		return event.Key() == tcell.KeyCtrlA+tcell.Key(k.r-'a') && alt == k.alt
	}
	return event.Key() == tcell.KeyRune && event.Rune() == k.r && alt == k.alt && !ctrl
}
