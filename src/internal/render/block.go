package render

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// borderChars holds horizontal, vertical, top-left, top-right, bottom-left
// and bottom-right characters for each border kind.
var borderChars = map[style.Border][6]rune{
	style.BorderSingle:  {'─', '│', '┌', '┐', '└', '┘'},
	style.BorderDouble:  {'═', '║', '╔', '╗', '╚', '╝'},
	style.BorderRounded: {'─', '│', '╭', '╮', '╰', '╯'},
	style.BorderThick:   {'━', '┃', '┏', '┓', '┗', '┛'},
}

func hasBox(st *style.Style) bool {
	return st.Border != style.BorderNone || st.Padding != [4]int{}
}

func innerWidth(st *style.Style, width int) int {
	b := 0
	if st.Border != style.BorderNone {
		b = 2
	}
	return max(width-b-st.Padding[1]-st.Padding[3], 1)
}

// block lays out a block element at the given width. It returns its lines,
// all exactly width cells wide, and whether a blank line should follow it.
func (l *layouter) block(n *dom.Node, width int) ([]Line, bool) {
	st := l.styles.Of(n)
	if n.Name == "flex" || n.Name == "grid" {
		lines := l.boxLayout(n, width, l.flowHeight(n, width))
		if id, _ := n.Attr("id"); id != "" && len(lines) > 0 {
			lines[0].Anchors = append([]string{id}, lines[0].Anchors...)
		}
		return lines, false
	}

	inner := innerWidth(st, width)
	lines, gap := l.content(n, inner)
	boxed := hasBox(st)
	if boxed {
		gap = false // a blank line inside a box does not leak out of it
	}
	if n.Name == "p" || dom.IsHeading(n.Name) {
		gap = true
	}
	if len(lines) == 0 && !boxed {
		return nil, false
	}
	lines = l.box(n, st, lines, width)
	if id, _ := n.Attr("id"); id != "" && len(lines) > 0 {
		lines[0].Anchors = append([]string{id}, lines[0].Anchors...)
	}
	return lines, gap
}

// content lays out what is inside an element's border and padding, at the
// given width. It returns whether a blank line is owed after the content.
func (l *layouter) content(n *dom.Node, width int) ([]Line, bool) {
	st := l.styles.Of(n)
	switch n.Name {
	case "hr":
		return []Line{{Glyphs: repeat('─', width, textStyle(st))}}, false
	case "table":
		return l.table(n, width, intAttr(n, "height", -1)), false
	case "textarea":
		return l.textarea(n, width), false
	case "iframe":
		return l.frame(n, width, intAttr(n, "height", l.height), fillStyle(st)), false
	case "pre":
		return l.inline(n.Children, n, width, true), false
	case "flex", "grid":
		return l.boxLayout(n, width, l.flowHeight(n, width)), false
	case "blockquote":
		lines, gap := l.contents(n, max(width-2, 1))
		for i := range lines {
			lines[i].Glyphs = append(spaces(2, fillStyle(st)), lines[i].Glyphs...)
			lines[i].Panes = shiftPanes(lines[i].Panes, 2)
		}
		return lines, gap
	}
	return l.contents(n, width)
}

// frame returns h blank lines of width w that hold an empty pane for the
// embedded document of iframe n (spec section 3.8), and puts the iframe in
// the focus order.
func (l *layouter) frame(n *dom.Node, w, h int, fill tcell.Style) []Line {
	l.addFocusable(n)
	lines := blankLines(max(h, 1), w, fill)
	lines[0].Panes = []Placement{{Pane: &Pane{Background: fill, Width: w, Height: max(h, 1), Frame: n}}}
	return lines
}

// contents lays out the children of a block: runs of inline content become
// wrapped lines and block children are stacked. It returns whether a blank
// line is still owed after the last child.
func (l *layouter) contents(n *dom.Node, width int) ([]Line, bool) {
	var (
		out    []Line
		gap    bool
		inline []*dom.Node
	)
	add := func(lines []Line, gapAfter bool) {
		if len(lines) == 0 {
			return
		}
		if gap && len(out) > 0 {
			out = append(out, Line{})
		}
		out = append(out, lines...)
		gap = gapAfter
	}
	flush := func() {
		if len(inline) > 0 {
			add(l.inline(inline, n, width, false), false)
			inline = nil
		}
	}

	list := newListMarkers(n)
	for _, c := range n.Children {
		if c.Type == dom.ElementNode {
			st := l.styles.Of(c)
			if skipped(c, st) {
				continue
			}
			if st.Display == style.DisplayBlock {
				flush()
				if list != nil && c.Name == "li" {
					add(l.listItem(c, width, list))
				} else {
					add(l.block(c, width))
				}
				continue
			}
		}
		inline = append(inline, c)
	}
	flush()
	return out, gap
}

// inline lays out inline nodes as wrapped lines in container's style.
func (l *layouter) inline(nodes []*dom.Node, container *dom.Node, width int, pre bool) []Line {
	st := l.styles.Of(container)
	b := newInline(l, pre)
	for _, n := range nodes {
		b.node(n, 0)
	}
	lines := wrapGlyphs(b.glyphs, width, st.Wrap, pre)
	if st.Align != style.AlignLeft && !l.measuring {
		// Measured content is not aligned, so that it shows its own width.
		for i := range lines {
			lines[i].Glyphs = align(lines[i].Glyphs, width, st.Align, fillStyle(st))
		}
	}
	return lines
}

// listMarkers numbers the items of a ul or ol.
type listMarkers struct {
	ordered bool
	next    int
	width   int
}

func newListMarkers(n *dom.Node) *listMarkers {
	switch n.Name {
	case "ul":
		return &listMarkers{width: 2}
	case "ol":
		start := intAttr(n, "start", 1)
		count := 0
		for _, c := range n.Children {
			if c.IsElement("li") {
				count++
			}
		}
		last := start + max(count-1, 0)
		return &listMarkers{ordered: true, next: start, width: len(fmt.Sprint(last)) + 2}
	}
	return nil
}

func (m *listMarkers) marker() string {
	if !m.ordered {
		return "• "
	}
	s := fmt.Sprintf("%*d. ", m.width-2, m.next)
	m.next++
	return s
}

func (l *layouter) listItem(li *dom.Node, width int, m *listMarkers) ([]Line, bool) {
	st := l.styles.Of(li)
	marker := textGlyphs(m.marker(), textStyle(st))
	lines, gap := l.block(li, max(width-m.width, 1))
	if len(lines) == 0 {
		lines = []Line{{Glyphs: spaces(width-m.width, fillStyle(st))}}
	}
	for i := range lines {
		prefix := marker
		if i > 0 {
			prefix = spaces(m.width, fillStyle(st))
		}
		lines[i].Glyphs = append(append([]Glyph{}, prefix...), lines[i].Glyphs...)
		lines[i].Panes = shiftPanes(lines[i].Panes, m.width)
	}
	return lines, gap
}

// box pads lines to the element's inner width and adds its padding and
// border, so that every line is exactly width cells wide.
func (l *layouter) box(n *dom.Node, st *style.Style, lines []Line, width int) []Line {
	fill := fillStyle(st)
	pt, pr, pb, pl := st.Padding[0], st.Padding[1], st.Padding[2], st.Padding[3]
	inner := innerWidth(st, width)
	bw := width
	if st.Border != style.BorderNone {
		bw = max(width-2, 0)
	}

	out := make([]Line, 0, len(lines)+pt+pb+2)
	for i := 0; i < pt; i++ {
		out = append(out, Line{Glyphs: spaces(bw, fill)})
	}
	for _, ln := range lines {
		gs := make([]Glyph, 0, bw)
		gs = append(gs, spaces(pl, fill)...)
		gs = append(gs, fit(ln.Glyphs, inner, fill)...)
		gs = append(gs, spaces(pr, fill)...)
		out = append(out, Line{Glyphs: gs, Anchors: ln.Anchors, Panes: shiftPanes(ln.Panes, pl)})
	}
	for i := 0; i < pb; i++ {
		out = append(out, Line{Glyphs: spaces(bw, fill)})
	}

	chars, ok := borderChars[st.Border]
	if !ok {
		return out
	}
	bs := fill
	if st.HasBorderColor {
		bs = bs.Foreground(toColor(st.BorderColor))
	}
	h := chars[0]
	top := []Glyph{{R: chars[2], W: 1, Style: bs}}
	if title, _ := n.Attr("title"); title != "" && bw > 2 {
		top = append(top, Glyph{R: h, W: 1, Style: bs})
		top = append(top, truncate(textGlyphs(collapse(title), bs), bw-2, true)...)
	}
	top = append(top, repeat(h, bw-glyphsWidth(top)+1, bs)...)
	top = append(top, Glyph{R: chars[3], W: 1, Style: bs})

	bordered := make([]Line, 0, len(out)+2)
	bordered = append(bordered, Line{Glyphs: top})
	side := Glyph{R: chars[1], W: 1, Style: bs}
	for _, ln := range out {
		gs := make([]Glyph, 0, width)
		gs = append(gs, side)
		gs = append(gs, ln.Glyphs...)
		gs = append(gs, side)
		bordered = append(bordered, Line{Glyphs: gs, Anchors: ln.Anchors, Panes: shiftPanes(ln.Panes, 1)})
	}
	bottom := []Glyph{{R: chars[4], W: 1, Style: bs}}
	bottom = append(bottom, repeat(h, bw, bs)...)
	bottom = append(bottom, Glyph{R: chars[5], W: 1, Style: bs})
	return append(bordered, Line{Glyphs: bottom})
}

// textarea draws a textarea as a framed box of rows × cols cells showing the
// part of the text around the cursor.
func (l *layouter) textarea(n *dom.Node, width int) []Line {
	st := l.styles.Of(n)
	ts, fill := textStyle(st), fillStyle(st)
	c := l.forms.Control(n)
	cols := min(intAttr(n, "cols", 40), max(width-2, 1))
	rows := max(intAttr(n, "rows", 4), 1)
	focus := 0
	switch {
	case c.Disabled():
		ts = ts.Dim(true)
	case c.Focusable():
		focus = l.addFocusable(n)
	}

	var lines []Line
	ph, hasPH := n.Attr("placeholder")
	if c.Value == "" && hasPH && ph != "" {
		lines = append(lines, Line{Glyphs: markField(fit(textGlyphs(ph, ts.Dim(true)), cols, fill), 0)})
		for len(lines) < rows {
			lines = append(lines, Line{Glyphs: markField(spaces(cols, fill), -1)})
		}
	} else {
		row, col := c.CursorRowCol()
		c.Top = min(max(c.Top, row-rows+1), row)
		c.Offset = min(max(c.Offset, col-cols+1), col)
		texts := strings.Split(c.Value, "\n")
		for r := c.Top; r < c.Top+rows; r++ {
			var gs []Glyph
			if r < len(texts) {
				if runes := []rune(texts[r]); c.Offset < len(runes) {
					gs = truncate(fieldGlyphs(runes[c.Offset:], ts), cols, false)
				}
			}
			cursor := -1
			if r == row {
				cursor = col - c.Offset
			}
			lines = append(lines, Line{Glyphs: markField(fit(gs, cols, fill), cursor)})
		}
	}
	frame := &style.Style{Color: st.Color, Background: st.Background, Border: style.BorderSingle}
	out := l.box(n, frame, lines, cols+2)
	for _, ln := range out {
		for i := range ln.Glyphs {
			ln.Glyphs[i].Focus = focus
		}
	}
	return out
}

// distribute adds extra cells to the sizes with shares, in proportion to the
// shares. Cells left over from rounding go to the first ones.
func distribute(sizes, shares []int, extra int) {
	total := 0
	for _, s := range shares {
		total += s
	}
	if extra <= 0 || total == 0 {
		return
	}
	given := 0
	for i, s := range shares {
		add := extra * s / total
		sizes[i] += add
		given += add
	}
	for i := 0; given < extra; i = (i + 1) % len(shares) {
		if shares[i] > 0 {
			sizes[i]++
			given++
		}
	}
}
