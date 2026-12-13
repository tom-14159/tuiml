// Package parser turns TUIML source into a document tree, following section 5
// of the TUIML spec. Parsing never fails: malformed markup is repaired, and
// each problem is reported as a Diagnostic.
package parser

import (
	"fmt"
	"strings"

	"github.com/tom-14159/tuiml/src/internal/dom"
)

// Diagnostic describes a problem found in the source.
type Diagnostic struct {
	Pos     dom.Pos
	Message string
}

// String returns the diagnostic as "line:col: message".
func (d Diagnostic) String() string {
	return d.Pos.String() + ": " + d.Message
}

// optionalEnd lists elements whose end tag may be left out without a
// diagnostic.
var optionalEnd = map[string]bool{
	"tuiml": true, "head": true, "body": true,
	"p": true, "li": true, "option": true, "tr": true, "td": true, "th": true,
}

// boundaryElements stop the search for a matching end tag (spec section 5.2).
var boundaryElements = map[string]bool{
	"body": true, "form": true, "dialog": true, "table": true,
	"iframe": true, "flex": true, "grid": true,
}

// Parse parses a TUIML document. The returned document always has a root and
// a body.
func Parse(src []byte) (*dom.Document, []Diagnostic) {
	p := &parser{}
	p.tok = newTokenizer(normalize(src), p.diag)
	root := dom.NewElement("tuiml", nil, dom.Pos{Line: 1, Col: 1})
	root.Implied = true
	p.doc = &dom.Document{Root: root}
	p.stack = []*dom.Node{root}

	for {
		tok, ok := p.tok.next()
		if !ok {
			break
		}
		switch tok.kind {
		case textToken:
			p.text(tok)
		case startTagToken:
			p.startTag(tok)
		case endTagToken:
			p.endTag(tok)
		case declToken:
			p.decl(tok)
		}
	}
	p.finish()
	return p.doc, p.diags
}

// normalize applies the encoding and line ending rules of spec section 1.1.
func normalize(src []byte) string {
	s := strings.TrimPrefix(string(src), "\uFEFF")
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

type parser struct {
	tok        *tokenizer
	doc        *dom.Document
	stack      []*dom.Node // open elements; stack[0] is the root
	diags      []Diagnostic
	sawContent bool // anything other than comments and whitespace seen yet
}

func (p *parser) diag(pos dom.Pos, format string, args ...any) {
	p.diags = append(p.diags, Diagnostic{Pos: pos, Message: fmt.Sprintf(format, args...)})
}

func (p *parser) current() *dom.Node { return p.stack[len(p.stack)-1] }

func (p *parser) push(n *dom.Node) { p.stack = append(p.stack, n) }

// closeTo pops stack[i] and everything above it. If explicit, stack[i] is
// closed by its own end tag; any other popped element that needs an end tag
// gets a diagnostic.
func (p *parser) closeTo(i int, pos dom.Pos, explicit bool) {
	for k := len(p.stack) - 1; k >= i; k-- {
		n := p.stack[k]
		if (explicit && k == i) || n.Implied || optionalEnd[n.Name] {
			continue
		}
		p.diag(pos, "<%s> opened at %s was not closed", n.Name, n.Pos)
	}
	p.stack = p.stack[:i]
}

func (p *parser) isBoundary(i int) bool {
	n := p.stack[i]
	if boundaryElements[n.Name] {
		return true
	}
	return n.Parent != nil && (n.Parent.Name == "flex" || n.Parent.Name == "grid")
}

// closeImplied closes the nearest open element that matches, searching from
// the top of the stack. The search gives up at an element that matches stop
// and, unless crossBoundaries is set, at a boundary element.
func (p *parser) closeImplied(pos dom.Pos, match, stop func(*dom.Node) bool, crossBoundaries bool) {
	for i := len(p.stack) - 1; i > 0; i-- {
		n := p.stack[i]
		if match(n) {
			p.closeTo(i, pos, false)
			return
		}
		if (stop != nil && stop(n)) || (!crossBoundaries && p.isBoundary(i)) {
			return
		}
	}
}

func named(names ...string) func(*dom.Node) bool {
	return func(n *dom.Node) bool {
		for _, name := range names {
			if n.Name == name {
				return true
			}
		}
		return false
	}
}

func (p *parser) text(tok token) {
	cur := p.current()
	ws := isWhitespace(tok.text)
	if p.doc.Body == nil && (cur == p.doc.Root || cur == p.doc.Head) {
		if ws {
			return
		}
		p.startBody(tok.pos, nil, true)
		cur = p.current()
	}
	if !ws {
		p.sawContent = true
	}
	if cur.Name == "table" || cur.Name == "tr" {
		if ws {
			return
		}
		p.tableFixups("", tok.pos)
		cur = p.current()
	}
	if last := cur.LastChild(); last != nil && last.Type == dom.TextNode {
		last.Text += tok.text
		return
	}
	cur.AppendChild(dom.NewText(tok.text, tok.pos))
}

func (p *parser) startTag(tok token) {
	p.sawContent = true
	switch tok.name {
	case "tuiml":
		mergeAttrs(p.doc.Root, tok.attrs)
		return
	case "head":
		if p.doc.Head == nil && p.doc.Body == nil {
			head := dom.NewElement("head", tok.attrs, tok.pos)
			p.doc.Root.AppendChild(head)
			p.doc.Head = head
			p.push(head)
			return
		}
		p.diag(tok.pos, "unexpected <head> ignored")
		return
	case "body":
		if p.doc.Body == nil {
			p.startBody(tok.pos, tok.attrs, false)
			return
		}
		mergeAttrs(p.doc.Body, tok.attrs)
		p.diag(tok.pos, "unexpected <body> ignored")
		return
	}

	if p.doc.Body == nil {
		if dom.IsMetadata(tok.name) {
			p.reopenHead(tok.pos)
		} else {
			p.startBody(tok.pos, nil, true)
		}
	}

	if tok.name == "form" && p.isOpen("form") {
		p.diag(tok.pos, "nested <form> ignored")
		return
	}
	p.impliedEndTags(tok.name, tok.pos)
	p.tableFixups(tok.name, tok.pos)

	el := dom.NewElement(tok.name, tok.attrs, tok.pos)
	p.current().AppendChild(el)
	if !dom.IsVoid(tok.name) && !tok.selfClosing {
		p.push(el)
	}
}

// reopenHead makes head the current element, creating it if needed, so that
// leading metadata elements go into it (spec section 5.5).
func (p *parser) reopenHead(pos dom.Pos) {
	p.closeTo(1, pos, false)
	if p.doc.Head == nil {
		head := dom.NewElement("head", nil, pos)
		head.Implied = true
		p.doc.Root.AppendChild(head)
		p.doc.Head = head
	}
	p.push(p.doc.Head)
}

func (p *parser) startBody(pos dom.Pos, attrs []dom.Attr, implied bool) {
	p.closeTo(1, pos, false)
	body := dom.NewElement("body", attrs, pos)
	body.Implied = implied
	p.doc.Root.AppendChild(body)
	p.doc.Body = body
	p.push(body)
}

func (p *parser) isOpen(name string) bool {
	for _, n := range p.stack {
		if n.Name == name {
			return true
		}
	}
	return false
}

// impliedEndTags closes open elements before a start tag (spec section 5.3).
func (p *parser) impliedEndTags(name string, pos dom.Pos) {
	if dom.IsBlock(name) {
		p.closeImplied(pos, named("p"), nil, false)
	}
	switch {
	case name == "li":
		p.closeImplied(pos, named("li"), named("ul", "ol"), false)
	case name == "option":
		p.closeImplied(pos, named("option"), named("select"), false)
	case name == "a":
		p.closeImplied(pos, named("a"), nil, false)
	case dom.IsHeading(name):
		p.closeImplied(pos, func(n *dom.Node) bool { return dom.IsHeading(n.Name) }, nil, false)
	case name == "td" || name == "th":
		p.closeImplied(pos, named("td", "th"), named("table"), false)
	case name == "tr":
		p.closeImplied(pos, named("tr"), named("table"), false)
	case name == "dialog":
		p.closeImplied(pos, named("dialog"), nil, true)
	}
}

// tableFixups inserts implied tr and td elements before content that would
// otherwise go directly into a table or row (spec section 5.4). name is the
// element about to be inserted, or "" for text.
func (p *parser) tableFixups(name string, pos dom.Pos) {
	switch p.current().Name {
	case "table":
		if name == "tr" {
			return
		}
		p.pushImplied("tr", pos)
		if name == "td" || name == "th" {
			return
		}
		p.pushImplied("td", pos)
	case "tr":
		if name == "td" || name == "th" {
			return
		}
		p.pushImplied("td", pos)
	}
}

func (p *parser) pushImplied(name string, pos dom.Pos) {
	el := dom.NewElement(name, nil, pos)
	el.Implied = true
	p.current().AppendChild(el)
	p.push(el)
}

func (p *parser) endTag(tok token) {
	p.sawContent = true
	switch {
	case dom.IsVoid(tok.name):
		p.diag(tok.pos, "end tag </%s> of a void element ignored", tok.name)
		return
	case tok.name == "tuiml" || tok.name == "body":
		return
	case tok.name == "head":
		for i, n := range p.stack {
			if n == p.doc.Head {
				p.closeTo(i, tok.pos, true)
				return
			}
		}
		p.diag(tok.pos, "stray end tag </head> ignored")
		return
	}
	// The end tag of a boundary element may close other boundary elements
	// whose end tags are missing; any other end tag stops at the nearest one.
	passBoundaries := boundaryElements[tok.name]
	for i := len(p.stack) - 1; i > 0; i-- {
		n := p.stack[i]
		if n.Name == tok.name {
			p.closeTo(i, tok.pos, true)
			return
		}
		if n == p.doc.Body || (!passBoundaries && p.isBoundary(i)) {
			break
		}
	}
	p.diag(tok.pos, "stray end tag </%s> ignored", tok.name)
}

func (p *parser) decl(tok token) {
	if p.sawContent {
		p.diag(tok.pos, "misplaced <!tuiml> declaration ignored")
		return
	}
	p.sawContent = true
	p.doc.Declared = true
	p.doc.Version = tok.text
}

func (p *parser) finish() {
	eof := p.tok.pos(len(p.tok.src))
	if p.doc.Body == nil {
		p.startBody(eof, nil, true)
	}
	p.closeTo(1, eof, false)
}

func mergeAttrs(n *dom.Node, attrs []dom.Attr) {
	for _, a := range attrs {
		if !n.HasAttr(a.Name) {
			n.Attrs = append(n.Attrs, a)
		}
	}
}

func isWhitespace(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isSpace(s[i]) {
			return false
		}
	}
	return true
}
