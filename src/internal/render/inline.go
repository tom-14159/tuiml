package render

import (
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// breakRune marks a hard line break in a glyph sequence.
const breakRune = '\n'

// inlineBuilder turns inline content into a glyph sequence, collapsing
// whitespace outside preformatted text (spec section 3.5).
type inlineBuilder struct {
	l       *layouter
	glyphs  []Glyph
	pre     bool      // keep whitespace and line breaks
	oneLine bool      // line breaks become spaces (table cells)
	noLinks bool      // links are not focusable (table cells)
	space   bool      // at a line start or after a collapsible space
	col     int       // cells since the last break, for tab stops
	started bool      // any text seen yet
	ids     []string  // ids waiting for the next glyph
	label   *dom.Node // label element being laid out, if any
	button  bool      // a button's label: controls inside are left out
}

func newInline(l *layouter, pre bool) *inlineBuilder {
	return &inlineBuilder{l: l, pre: pre, space: true}
}

func (b *inlineBuilder) add(g Glyph) {
	if b.label != nil && g.Focus == 0 {
		g.label = b.label
	}
	if len(b.ids) > 0 {
		g.ids, b.ids = b.ids, nil
	}
	b.glyphs = append(b.glyphs, g)
	b.col += g.W
}

func (b *inlineBuilder) lineBreak(st tcell.Style) {
	if b.oneLine {
		b.collapsibleSpace(st, 0)
		return
	}
	b.glyphs = append(b.glyphs, Glyph{R: breakRune})
	b.space, b.col = true, 0
}

// softBreak ends the current line, if anything is on it.
func (b *inlineBuilder) softBreak(st tcell.Style) {
	if n := len(b.glyphs); n > 0 && b.glyphs[n-1].R != breakRune {
		b.lineBreak(st)
	}
}

func (b *inlineBuilder) collapsibleSpace(st tcell.Style, link int) {
	if !b.space {
		b.add(Glyph{R: ' ', W: 1, Style: st, Focus: link})
		b.space = true
	}
}

func (b *inlineBuilder) node(n *dom.Node, link int) {
	if n.Type == dom.TextNode {
		b.text(n, link)
	} else {
		b.element(n, link)
	}
}

func (b *inlineBuilder) children(n *dom.Node, link int) {
	for _, c := range n.Children {
		b.node(c, link)
	}
}

func (b *inlineBuilder) text(n *dom.Node, link int) {
	st := textStyle(b.l.styles.Of(n))
	for _, r := range n.Text {
		first := !b.started
		b.started = true
		switch {
		case b.pre && r == '\n':
			if !first { // a line break right after <pre> is ignored
				b.lineBreak(st)
			}
		case b.pre && r == '\t':
			for n := 8 - b.col%8; n > 0; n-- {
				b.add(Glyph{R: ' ', W: 1, Style: st, Focus: link})
			}
		case !b.pre && (r == ' ' || r == '\t' || r == '\n'):
			b.collapsibleSpace(st, link)
		default:
			w := runeWidth(r)
			if w == 0 {
				if last := len(b.glyphs) - 1; r >= 0x20 && last >= 0 && b.glyphs[last].R != breakRune {
					b.glyphs[last].Comb = append(b.glyphs[last].Comb, r)
				}
				continue
			}
			b.add(Glyph{R: r, W: w, Style: st, Focus: link})
			b.space = false
		}
	}
}

func (b *inlineBuilder) element(n *dom.Node, link int) {
	st := b.l.styles.Of(n)
	if skipped(n, st) {
		return
	}
	if id, _ := n.Attr("id"); id != "" {
		b.ids = append(b.ids, id)
	}
	switch n.Name {
	case "br":
		b.lineBreak(textStyle(st))
		return
	case "a":
		if !b.noLinks && (n.HasAttr("href") || n.HasAttr("onclick")) {
			link = b.l.addFocusable(n)
		}
	case "input", "button", "select", "textarea":
		if !b.button {
			b.control(n, st)
		}
		return
	case "label":
		outer := b.label
		b.label = n
		defer func() { b.label = outer }()
	}
	block := st.Display == style.DisplayBlock
	if block {
		b.softBreak(textStyle(st))
	}
	b.children(n, link)
	if block {
		b.softBreak(textStyle(st))
	}
}

// control draws an inline form control from its state (spec section 8).
func (b *inlineBuilder) control(n *dom.Node, st *style.Style) {
	c := b.l.forms.Control(n)
	if c == nil || c.Kind == form.Hidden {
		return
	}
	ts := textStyle(st)
	focus := 0
	switch {
	case c.Disabled():
		ts = ts.Dim(true)
	case c.Focusable() && !b.noLinks:
		focus = b.l.addFocusable(n)
	}
	var gs []Glyph
	plain := func(s string) { gs = append(gs, textGlyphs(s, ts)...) }
	switch {
	case c.Kind == form.Checkbox:
		plain(map[bool]string{true: "[x]", false: "[ ]"}[c.Checked])
	case c.Kind == form.Radio:
		plain(map[bool]string{true: "(•)", false: "( )"}[c.Checked])
	case c.Kind == form.Select:
		plain("[" + c.Label() + " ▾]")
	case c.SingleLine():
		plain("[")
		gs = append(gs, textField(c, intAttr(n, "size", 20), ts)...)
		plain("]")
	case c.Kind == form.TextArea:
		// A textarea inside inline content shows its first line.
		first, _, _ := strings.Cut(c.Value, "\n")
		plain("[")
		gs = append(gs, fit(textGlyphs(first, ts), intAttr(n, "cols", 40), ts)...)
		plain("]")
	case n.Name == "button":
		plain("[ ")
		gs = append(gs, b.buttonLabel(n, c.Disabled())...)
		plain(" ]")
	default:
		plain("[ " + c.Label() + " ]")
	}
	for _, g := range gs {
		g.keep, g.Focus = true, focus
		b.add(g)
	}
	b.space = false
}

// buttonLabel lays out the content of a button element on one line, with
// the styles of the elements in it (spec section 8.1). Links in it are
// plain text and controls in it are left out.
func (b *inlineBuilder) buttonLabel(n *dom.Node, disabled bool) []Glyph {
	lb := newInline(b.l, false)
	lb.oneLine, lb.noLinks, lb.button = true, true, true
	lb.children(n, 0)
	gs := trimSpaces(lb.glyphs)
	if disabled {
		for i := range gs {
			gs[i].Style = gs[i].Style.Dim(true)
		}
	}
	return gs
}

// textField returns the text area of a single-line control: size cells
// showing the part of the value around the cursor.
func textField(c *form.Control, size int, ts tcell.Style) []Glyph {
	if c.Value == "" {
		if ph, ok := c.Node.Attr("placeholder"); ok && ph != "" {
			gs := fit(textGlyphs(ph, ts.Dim(true)), size, ts)
			return markField(gs, 0)
		}
	}
	runes := []rune(c.Value)
	if c.Kind == form.Password {
		for i := range runes {
			runes[i] = '*'
		}
	}
	c.Offset = window(runes, c.Cursor, c.Offset, size)
	gs := truncate(fieldGlyphs(runes[c.Offset:], ts), size, false)
	return markField(fit(gs, size, ts), c.Cursor-c.Offset)
}

// window returns the first character to show so that the cursor is inside a
// field of size cells.
func window(runes []rune, cursor, offset, size int) int {
	offset = min(offset, cursor)
	for offset < cursor && glyphsWidth(fieldGlyphs(runes[offset:cursor], tcell.StyleDefault)) >= size {
		offset++
	}
	return offset
}

// fieldGlyphs returns one glyph per character, so that cursor positions map
// to glyphs. Characters that take no cells are shown as "?".
func fieldGlyphs(runes []rune, st tcell.Style) []Glyph {
	gs := make([]Glyph, len(runes))
	for i, r := range runes {
		w := runeWidth(r)
		if w == 0 {
			r, w = '?', 1
		}
		gs[i] = Glyph{R: r, W: w, Style: st}
	}
	return gs
}

// markField marks glyphs as a text field with the cursor at index cursor.
func markField(gs []Glyph, cursor int) []Glyph {
	for i := range gs {
		gs[i].Field = true
		gs[i].Cursor = i == cursor
	}
	return gs
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func intAttr(n *dom.Node, name string, def int) int {
	v, ok := n.Attr(name)
	if !ok {
		return def
	}
	i, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || i < 0 {
		return def
	}
	return i
}

// skipped reports whether an element is not rendered in flow at all.
func skipped(n *dom.Node, st *style.Style) bool {
	return n.HasAttr("hidden") || st.Display == style.DisplayNone || n.Name == "dialog"
}
