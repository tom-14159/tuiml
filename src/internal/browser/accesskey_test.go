package browser

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestParseAccessKey(t *testing.T) {
	rune_ := func(r rune, m tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(tcell.KeyRune, r, m) }
	key := func(k tcell.Key, m tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(k, 0, m) }
	tests := []struct {
		spec  string
		ok    bool
		event *tcell.EventKey
		match bool
	}{
		{"s", true, rune_('s', 0), true},
		{"s", true, rune_('S', 0), false},
		{"S", true, rune_('S', tcell.ModShift), true},
		{"s", true, rune_('s', tcell.ModAlt), false},
		{"Alt+s", true, rune_('s', tcell.ModAlt), true},
		{"alt+S", true, rune_('S', tcell.ModAlt), true},
		{"Ctrl+S", true, key(tcell.KeyCtrlS, tcell.ModCtrl), true},
		{"Ctrl+s", true, key(tcell.KeyCtrlD, tcell.ModCtrl), false},
		{"Ctrl+i", true, key(tcell.KeyTab, 0), false},
		{"F1", true, key(tcell.KeyF1, 0), true},
		{"Shift+F2", true, key(tcell.KeyF2, tcell.ModShift), true},
		{"Shift+F2", true, key(tcell.KeyF2, 0), false},
		{"+", true, rune_('+', 0), true},
		{"Alt++", true, rune_('+', tcell.ModAlt), true},
		{"Shift+s", false, nil, false},
		{"Ctrl+1", false, nil, false},
		{"Meta+s", false, nil, false},
		{"F13", false, nil, false},
		{"", false, nil, false},
	}
	for _, tt := range tests {
		k, ok := parseAccessKey(tt.spec)
		if ok != tt.ok {
			t.Errorf("parseAccessKey(%q) ok = %v", tt.spec, ok)
			continue
		}
		if ok && k.matches(tt.event) != tt.match {
			t.Errorf("%q matches %v = %v, want %v", tt.spec, tt.event.Name(), !tt.match, tt.match)
		}
	}
}
