// Package dom defines the TUIML document tree.
package dom

import (
	"fmt"
	"strings"
)

// NodeType says what kind of node a Node is.
type NodeType int

// Node types.
const (
	ElementNode NodeType = iota + 1
	TextNode
)

// Pos is a position in the source document. Line and Col are 1-based; Col
// counts characters, not bytes.
type Pos struct {
	Line, Col int
}

// String returns the position as "line:col".
func (p Pos) String() string {
	return fmt.Sprintf("%d:%d", p.Line, p.Col)
}

// Attr is an element attribute. Name is lowercase. Value is decoded; a boolean
// attribute has an empty value.
type Attr struct {
	Name, Value string
}

// Node is an element or a text node.
type Node struct {
	Type     NodeType
	Name     string // lowercase element name; empty for text nodes
	Attrs    []Attr // in source order, without duplicates
	Text     string // content of a text node
	Parent   *Node
	Children []*Node
	Pos      Pos  // where the node starts in the source
	Implied  bool // created by the parser without a start tag in the source
}

// Document is a parsed TUIML document.
type Document struct {
	Root     *Node  // the tuiml element; always present
	Head     *Node  // the head element, or nil if the document has none
	Body     *Node  // the body element; always present
	Declared bool   // the document starts with a <!tuiml> declaration
	Version  string // version given in the declaration, if any
}

// NewElement returns an element node.
func NewElement(name string, attrs []Attr, pos Pos) *Node {
	return &Node{Type: ElementNode, Name: name, Attrs: attrs, Pos: pos}
}

// NewText returns a text node.
func NewText(text string, pos Pos) *Node {
	return &Node{Type: TextNode, Text: text, Pos: pos}
}

// AppendChild adds c as the last child of n.
func (n *Node) AppendChild(c *Node) {
	c.Parent = n
	n.Children = append(n.Children, c)
}

// LastChild returns the last child of n, or nil if n has no children.
func (n *Node) LastChild() *Node {
	if len(n.Children) == 0 {
		return nil
	}
	return n.Children[len(n.Children)-1]
}

// Attr returns the value of the named attribute and whether it is present.
func (n *Node) Attr(name string) (string, bool) {
	for _, a := range n.Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// HasAttr reports whether the named attribute is present.
func (n *Node) HasAttr(name string) bool {
	_, ok := n.Attr(name)
	return ok
}

// IsElement reports whether n is an element with the given name.
func (n *Node) IsElement(name string) bool {
	return n.Type == ElementNode && n.Name == name
}

// TextContent returns the text of n and all its descendants.
func TextContent(n *Node) string {
	if n.Type == TextNode {
		return n.Text
	}
	var b strings.Builder
	var walk func(*Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if c.Type == TextNode {
				b.WriteString(c.Text)
			} else {
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

// Title returns the text of the document's first title element with
// whitespace collapsed, or "" if there is none.
func (d *Document) Title() string {
	var find func(*Node) *Node
	find = func(n *Node) *Node {
		if n.IsElement("title") {
			return n
		}
		for _, c := range n.Children {
			if t := find(c); t != nil {
				return t
			}
		}
		return nil
	}
	if t := find(d.Root); t != nil {
		return strings.Join(strings.Fields(TextContent(t)), " ")
	}
	return ""
}

// ByID returns the element that owns id: the first element in document
// order with that id (spec section 3.1), or nil.
func (d *Document) ByID(id string) *Node {
	if id == "" {
		return nil
	}
	var find func(*Node) *Node
	find = func(n *Node) *Node {
		if v, ok := n.Attr("id"); ok && v == id && n.Type == ElementNode {
			return n
		}
		for _, c := range n.Children {
			if f := find(c); f != nil {
				return f
			}
		}
		return nil
	}
	return find(d.Root)
}

// Closest returns n or its nearest ancestor that is an element with the
// given name, or nil.
func (n *Node) Closest(name string) *Node {
	for ; n != nil; n = n.Parent {
		if n.IsElement(name) {
			return n
		}
	}
	return nil
}
