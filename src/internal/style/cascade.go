package style

import (
	"sort"

	"github.com/tom-14159/tuiml/src/internal/dom"
)

// defaultSheetSource is the default style sheet of spec section 6.4.
const defaultSheetSource = `
head, title, style, meta { display: none; }
h1, h2, h3, h4, h5, h6, b, strong, th { text: bold; }
h1 { text: bold underline; }
i, em { text: italic; }
u { text: underline; }
s { text: strike; }
code, kbd { color: cyan; }
a { color: blue; text: underline; }
pre { wrap: none; }
dialog { border: rounded; padding: 0 1; }
`

var defaultSheet = ParseSheet(defaultSheetSource)

// Styles maps each element of a document to its computed style.
type Styles map[*dom.Node]*Style

// Of returns the style of n. For a text node it returns the style of its
// parent.
func (s Styles) Of(n *dom.Node) *Style {
	if n.Type == dom.TextNode {
		n = n.Parent
	}
	if st, ok := s[n]; ok {
		return st
	}
	return &Style{}
}

// Compute computes the style of every element in doc while nothing has the
// focus.
func Compute(doc *dom.Document) Styles {
	return NewCascade(doc).Compute(doc, nil)
}

// Cascade holds the rules that apply to a document, in the order they
// apply.
type Cascade struct {
	rules   []*Rule
	dynamic bool
}

// NewCascade collects the rules of the default style sheet and of the
// document's style elements in document order, and orders them by
// precedence (spec section 6.3).
func NewCascade(doc *dom.Document) *Cascade {
	sheets := []*Sheet{defaultSheet}
	collectSheets(doc.Root, &sheets)

	type ranked struct {
		rule        *Rule
		origin      int // 0 for the default style sheet
		specificity int
		order       int
	}
	var rules []ranked
	order := 0
	for i, sheet := range sheets {
		origin := min(i, 1)
		for j := range sheet.Rules {
			r := &sheet.Rules[j]
			rules = append(rules, ranked{r, origin, r.Selector.Specificity(), order})
			order++
		}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		a, b := rules[i], rules[j]
		if a.origin != b.origin {
			return a.origin < b.origin
		}
		if a.specificity != b.specificity {
			return a.specificity < b.specificity
		}
		return a.order < b.order
	})
	c := &Cascade{rules: make([]*Rule, len(rules))}
	for i, r := range rules {
		c.rules[i] = r.rule
		c.dynamic = c.dynamic || r.rule.Selector.Dynamic()
	}
	return c
}

// Dynamic reports whether styles depend on the focus, so that they must be
// computed again when it moves.
func (c *Cascade) Dynamic() bool { return c.dynamic }

// Compute computes the style of every element in doc while focus, which may
// be nil, has the focus: the rules in order, then style attributes.
func (c *Cascade) Compute(doc *dom.Document, focus *dom.Node) Styles {
	styles := Styles{}
	compute(doc.Root, &Style{}, c.rules, focus, styles)
	return styles
}

func collectSheets(n *dom.Node, sheets *[]*Sheet) {
	if n.IsElement("style") {
		text := ""
		for _, c := range n.Children {
			if c.Type == dom.TextNode {
				text += c.Text
			}
		}
		*sheets = append(*sheets, ParseSheet(text))
		return
	}
	for _, c := range n.Children {
		collectSheets(c, sheets)
	}
}

func compute(n *dom.Node, parent *Style, rules []*Rule, focus *dom.Node, styles Styles) {
	if n.Type != dom.ElementNode {
		return
	}
	display := DisplayInline
	if dom.IsBlock(n.Name) {
		display = DisplayBlock
	}
	st := parent.inherit(display)
	for _, r := range rules {
		if r.Selector.Matches(n, focus) {
			for _, d := range r.Decls {
				d.apply(&st)
			}
		}
	}
	if attr, ok := n.Attr("style"); ok {
		for _, d := range ParseDeclarations(attr) {
			d.apply(&st)
		}
	}
	styles[n] = &st
	for _, c := range n.Children {
		compute(c, &st, rules, focus, styles)
	}
}
