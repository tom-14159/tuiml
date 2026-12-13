package style

import (
	"strings"

	"github.com/tom-14159/tuiml/src/internal/dom"
)

// Sheet is a parsed style sheet.
type Sheet struct {
	Rules []Rule
}

// Rule is one selector with its declarations. A rule written with several
// comma-separated selectors becomes several rules.
type Rule struct {
	Selector Selector
	Decls    []Declaration
}

// Selector is a list of simple selectors joined by the descendant
// combinator. The last one matches the element itself.
type Selector []Simple

// Simple is a simple selector such as "p", "*", ".note", "p.warn#main" or
// "button:focus".
type Simple struct {
	Type    string // element name, or "" for any element
	ID      string
	Classes []string
	States  []State
}

// State is a state pseudo-class (spec section 6.3).
type State int

const (
	// Focus is :focus, the element that has the focus.
	Focus State = iota + 1
	// FocusWithin is :focus-within, the element that has the focus and its
	// ancestors.
	FocusWithin
)

var states = map[string]State{"focus": Focus, "focus-within": FocusWithin}

// Dynamic reports whether the selector depends on the state of the user
// interface.
func (s Selector) Dynamic() bool {
	for _, simple := range s {
		if len(simple.States) > 0 {
			return true
		}
	}
	return false
}

// Specificity returns the number of ids, classes and type names in the
// selector, packed so that larger values win.
func (s Selector) Specificity() int {
	ids, classes, types := 0, 0, 0
	for _, simple := range s {
		if simple.ID != "" {
			ids++
		}
		classes += len(simple.Classes) + len(simple.States)
		if simple.Type != "" {
			types++
		}
	}
	return ids<<16 | classes<<8 | types
}

// ParseSheet parses the content of a style element (spec section 6.3).
// Rules with a selector it does not understand are skipped.
func ParseSheet(src string) *Sheet {
	src = stripComments(src)
	sheet := &Sheet{}
	for {
		open := strings.IndexByte(src, '{')
		if open < 0 {
			return sheet
		}
		selectors := src[:open]
		rest := src[open+1:]
		body, after, _ := strings.Cut(rest, "}")
		src = after

		parsed, ok := parseSelectors(selectors)
		if !ok {
			continue
		}
		decls := ParseDeclarations(body)
		for _, sel := range parsed {
			sheet.Rules = append(sheet.Rules, Rule{Selector: sel, Decls: decls})
		}
	}
}

func stripComments(s string) string {
	var b strings.Builder
	for {
		start := strings.Index(s, "/*")
		if start < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:start])
		end := strings.Index(s[start+2:], "*/")
		if end < 0 {
			return b.String()
		}
		b.WriteByte(' ')
		s = s[start+2+end+2:]
	}
}

func parseSelectors(src string) ([]Selector, bool) {
	var sels []Selector
	for _, part := range strings.Split(src, ",") {
		words := strings.Fields(part)
		if len(words) == 0 {
			return nil, false
		}
		sel := make(Selector, 0, len(words))
		for _, w := range words {
			simple, ok := parseSimple(w)
			if !ok {
				return nil, false
			}
			sel = append(sel, simple)
		}
		sels = append(sels, sel)
	}
	return sels, true
}

// parseSimple parses a simple selector: an optional type name or "*",
// followed by any number of ".class", at most one "#id" and any number of
// state pseudo-classes such as ":focus".
func parseSimple(s string) (Simple, bool) {
	var simple Simple
	name, rest := readIdent(s)
	switch {
	case name != "":
		simple.Type = strings.ToLower(name)
	case strings.HasPrefix(rest, "*"):
		rest = rest[1:]
	}
	for rest != "" {
		prefix := rest[0]
		var ident string
		ident, rest = readIdent(rest[1:])
		if ident == "" {
			return Simple{}, false
		}
		switch prefix {
		case '.':
			simple.Classes = append(simple.Classes, ident)
		case '#':
			if simple.ID != "" {
				return Simple{}, false
			}
			simple.ID = ident
		case ':':
			st, ok := states[strings.ToLower(ident)]
			if !ok {
				return Simple{}, false
			}
			simple.States = append(simple.States, st)
		default:
			return Simple{}, false
		}
	}
	return simple, true
}

func readIdent(s string) (string, string) {
	i := 0
	for i < len(s) {
		c := s[i]
		if c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 {
			i++
			continue
		}
		break
	}
	return s[:i], s[i:]
}

// Matches reports whether the selector matches element n while focus, which
// may be nil, has the focus.
func (s Selector) Matches(n, focus *dom.Node) bool {
	if len(s) == 0 || !s[len(s)-1].matches(n, focus) {
		return false
	}
	// Match the remaining simple selectors against ancestors, right to left.
	// Taking the nearest matching ancestor each time is correct because the
	// only combinator is the descendant combinator.
	i := len(s) - 2
	for a := n.Parent; a != nil && i >= 0; a = a.Parent {
		if s[i].matches(a, focus) {
			i--
		}
	}
	return i < 0
}

func (s Simple) matches(n, focus *dom.Node) bool {
	if n.Type != dom.ElementNode {
		return false
	}
	for _, st := range s.States {
		switch {
		case st == Focus && n != focus:
			return false
		case st == FocusWithin && !contains(n, focus):
			return false
		}
	}
	if s.Type != "" && s.Type != n.Name {
		return false
	}
	if s.ID != "" {
		if id, _ := n.Attr("id"); id != s.ID {
			return false
		}
	}
	if len(s.Classes) > 0 {
		class, _ := n.Attr("class")
		have := strings.Fields(class)
		for _, c := range s.Classes {
			if !hasString(have, c) {
				return false
			}
		}
	}
	return true
}

// contains reports whether d is n or a descendant of n.
func contains(n, d *dom.Node) bool {
	for ; d != nil; d = d.Parent {
		if d == n {
			return true
		}
	}
	return false
}

func hasString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
