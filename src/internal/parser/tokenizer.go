package parser

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/tom-14159/tuiml/src/internal/dom"
)

type tokenKind int

const (
	textToken tokenKind = iota
	startTagToken
	endTagToken
	declToken
)

type token struct {
	kind        tokenKind
	name        string // lowercase tag name
	attrs       []dom.Attr
	selfClosing bool
	text        string // decoded text, or the version of a declaration
	pos         dom.Pos
}

// tokenizer splits a normalized document into tokens (spec section 5.1).
// Comments and bogus declarations are skipped.
type tokenizer struct {
	src   string
	i     int
	lines []int  // byte offset where each line starts
	raw   string // raw text element whose content comes next, if any
	diag  func(pos dom.Pos, format string, args ...any)
}

func newTokenizer(src string, diag func(dom.Pos, string, ...any)) *tokenizer {
	lines := []int{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			lines = append(lines, i+1)
		}
	}
	return &tokenizer{src: src, lines: lines, diag: diag}
}

// pos converts a byte offset to a line and column.
func (t *tokenizer) pos(off int) dom.Pos {
	line := sort.Search(len(t.lines), func(i int) bool { return t.lines[i] > off }) - 1
	col := utf8.RuneCountInString(t.src[t.lines[line]:off]) + 1
	return dom.Pos{Line: line + 1, Col: col}
}

// next returns the next token, or false at the end of the input.
func (t *tokenizer) next() (token, bool) {
	for t.i < len(t.src) {
		if t.raw != "" {
			if tok, ok := t.rawText(); ok {
				return tok, true
			}
			continue
		}
		if t.src[t.i] == '<' && t.startsMarkup(t.i) {
			if tok, ok := t.markup(); ok {
				return tok, true
			}
			continue
		}
		return t.text(), true
	}
	return token{}, false
}

// startsMarkup reports whether the '<' at offset i starts a tag, comment or
// declaration.
func (t *tokenizer) startsMarkup(i int) bool {
	rest := t.src[i+1:]
	if rest == "" {
		return false
	}
	switch c := rest[0]; {
	case isLetter(c), c == '!':
		return true
	case c == '/':
		return len(rest) > 1 && (isLetter(rest[1]) || rest[1] == '>')
	}
	return false
}

func (t *tokenizer) text() token {
	start := t.i
	j := start + 1 // the first byte is text even if it is a '<'
	for j < len(t.src) && (t.src[j] != '<' || !t.startsMarkup(j)) {
		j++
	}
	t.i = j
	return token{kind: textToken, text: decodeRefs(t.src[start:j]), pos: t.pos(start)}
}

// markup reads a tag, comment or declaration. It returns false for markup
// that produces no token.
func (t *tokenizer) markup() (token, bool) {
	s, start := t.src, t.i
	switch {
	case strings.HasPrefix(s[start:], "<!--"):
		end := strings.Index(s[start+4:], "-->")
		if end < 0 {
			t.diag(t.pos(start), "unterminated comment")
			t.i = len(s)
		} else {
			t.i = start + 4 + end + 3
		}
		return token{}, false

	case s[start+1] == '!':
		var body string
		end := strings.IndexByte(s[start:], '>')
		if end < 0 {
			body, t.i = s[start+2:], len(s)
		} else {
			body, t.i = s[start+2:start+end], start+end+1
		}
		isDecl := len(body) >= 5 && strings.EqualFold(body[:5], "tuiml") &&
			(len(body) == 5 || isSpace(body[5]))
		switch {
		case end < 0:
			t.diag(t.pos(start), "unterminated declaration ignored")
		case isDecl:
			return token{kind: declToken, text: strings.TrimSpace(body[5:]), pos: t.pos(start)}, true
		default:
			t.diag(t.pos(start), "unknown declaration ignored")
		}
		return token{}, false

	case s[start+1] == '/':
		if s[start+2] == '>' {
			t.diag(t.pos(start), "empty end tag </> ignored")
			t.i = start + 3
			return token{}, false
		}
		name, j := readName(s, start+2)
		end := strings.IndexByte(s[j:], '>')
		if end < 0 {
			return t.unterminated(start), true
		}
		t.i = j + end + 1
		return token{kind: endTagToken, name: strings.ToLower(name), pos: t.pos(start)}, true

	default:
		return t.startTag(start), true
	}
}

func (t *tokenizer) startTag(start int) token {
	s := t.src
	name, j := readName(s, start+1)
	tok := token{kind: startTagToken, name: strings.ToLower(name), pos: t.pos(start)}
	for {
		j = skipSpace(s, j)
		if j >= len(s) {
			return t.unterminated(start)
		}
		switch {
		case s[j] == '>':
			t.i = j + 1
			if dom.IsRawText(tok.name) {
				t.raw = tok.name
			}
			return tok
		case s[j] == '/' && j+1 < len(s) && s[j+1] == '>':
			t.i = j + 2
			tok.selfClosing = true
			return tok
		case s[j] == '/':
			j++
			continue
		case s[j] == '=':
			t.diag(t.pos(j), "unexpected '=' in tag ignored")
			j++
			continue
		}

		nameStart := j
		for j < len(s) && !isSpace(s[j]) && s[j] != '=' && s[j] != '>' && s[j] != '/' {
			j++
		}
		attrName := s[nameStart:j]
		value := ""
		if k := skipSpace(s, j); k < len(s) && s[k] == '=' {
			k = skipSpace(s, k+1)
			if k >= len(s) {
				return t.unterminated(start)
			}
			if q := s[k]; q == '"' || q == '\'' {
				end := strings.IndexByte(s[k+1:], q)
				if end < 0 {
					return t.unterminated(start)
				}
				value = decodeRefs(s[k+1 : k+1+end])
				j = k + 1 + end + 1
			} else {
				end := k
				for end < len(s) && !isSpace(s[end]) && s[end] != '>' {
					end++
				}
				value = decodeRefs(s[k:end])
				j = end
			}
		}

		if !isValidName(attrName) {
			t.diag(t.pos(nameStart), "invalid attribute name %q ignored", attrName)
			continue
		}
		attrName = strings.ToLower(attrName)
		if hasAttr(tok.attrs, attrName) {
			t.diag(t.pos(nameStart), "duplicate attribute %q ignored", attrName)
			continue
		}
		tok.attrs = append(tok.attrs, dom.Attr{Name: attrName, Value: value})
	}
}

// unterminated handles a tag that reaches the end of the input: the rest of
// the input is text.
func (t *tokenizer) unterminated(start int) token {
	t.diag(t.pos(start), "unterminated tag treated as text")
	t.i = len(t.src)
	return token{kind: textToken, text: decodeRefs(t.src[start:]), pos: t.pos(start)}
}

// rawText reads the content of a raw text element, up to its end tag.
func (t *tokenizer) rawText() (token, bool) {
	name := t.raw
	t.raw = ""
	start := t.i
	end := findRawEnd(t.src, start, name)
	t.i = end
	if end == start {
		return token{}, false
	}
	text := t.src[start:end]
	if name == "textarea" {
		text = decodeRefs(text)
	}
	return token{kind: textToken, text: text, pos: t.pos(start)}, true
}

// findRawEnd returns the offset of the end tag of the named raw text element,
// or the length of src if there is none.
func findRawEnd(src string, from int, name string) int {
	for i := from; ; {
		k := strings.Index(src[i:], "</")
		if k < 0 {
			return len(src)
		}
		k += i
		j := k + 2
		if j+len(name) <= len(src) && strings.EqualFold(src[j:j+len(name)], name) {
			e := j + len(name)
			if e == len(src) || isSpace(src[e]) || src[e] == '/' || src[e] == '>' {
				return k
			}
		}
		i = j
	}
}

func readName(s string, i int) (string, int) {
	start := i
	for i < len(s) && isNameChar(s[i]) {
		i++
	}
	return s[start:i], i
}

func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isNameChar(c byte) bool {
	return isLetter(c) || c >= '0' && c <= '9' || c == '-' || c == '_'
}

func isValidName(s string) bool {
	if s == "" || !isLetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isNameChar(s[i]) {
			return false
		}
	}
	return true
}

func hasAttr(attrs []dom.Attr, name string) bool {
	for _, a := range attrs {
		if a.Name == name {
			return true
		}
	}
	return false
}
