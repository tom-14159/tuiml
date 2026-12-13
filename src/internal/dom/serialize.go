package dom

import (
	"strconv"
	"strings"
)

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attrEscaper = strings.NewReplacer("&", "&amp;", `"`, "&quot;")
)

// Serialize returns n as TUIML markup. Every non-void element gets an end tag
// and every attribute value is double-quoted, so parsing the result gives the
// same tree.
func Serialize(n *Node) string {
	var b strings.Builder
	writeNode(&b, n)
	return b.String()
}

// SerializeChildren returns the children of n as TUIML markup.
func SerializeChildren(n *Node) string {
	var b strings.Builder
	for _, c := range n.Children {
		writeNode(&b, c)
	}
	return b.String()
}

func writeNode(b *strings.Builder, n *Node) {
	if n.Type == TextNode {
		if n.Parent != nil && n.Parent.Name == "style" {
			b.WriteString(n.Text)
		} else {
			b.WriteString(textEscaper.Replace(n.Text))
		}
		return
	}
	b.WriteByte('<')
	b.WriteString(n.Name)
	writeAttrs(b, n.Attrs)
	b.WriteByte('>')
	if IsVoid(n.Name) {
		return
	}
	for _, c := range n.Children {
		writeNode(b, c)
	}
	b.WriteString("</")
	b.WriteString(n.Name)
	b.WriteByte('>')
}

func writeAttrs(b *strings.Builder, attrs []Attr) {
	for _, a := range attrs {
		b.WriteByte(' ')
		b.WriteString(a.Name)
		if a.Value != "" {
			b.WriteString(`="`)
			b.WriteString(attrEscaper.Replace(a.Value))
			b.WriteByte('"')
		}
	}
}

// Dump returns an indented outline of the tree rooted at n, one node per
// line, for debugging. Elements the parser created on its own are marked
// "(implied)".
func Dump(n *Node) string {
	var b strings.Builder
	dump(&b, n, 0)
	return b.String()
}

func dump(b *strings.Builder, n *Node, depth int) {
	b.WriteString(strings.Repeat("  ", depth))
	if n.Type == TextNode {
		b.WriteString(strconv.Quote(n.Text))
		b.WriteByte('\n')
		return
	}
	b.WriteByte('<')
	b.WriteString(n.Name)
	writeAttrs(b, n.Attrs)
	b.WriteByte('>')
	if n.Implied {
		b.WriteString(" (implied)")
	}
	b.WriteByte('\n')
	for _, c := range n.Children {
		dump(b, c, depth+1)
	}
}
