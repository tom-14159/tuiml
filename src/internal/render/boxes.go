package render

import (
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// canvas is a fixed-size grid of cells used to compose box layouts.
type canvas struct {
	w, h    int
	cells   [][]Glyph // a wide glyph is followed by a cell with W == 0
	panes   [][]Placement
	anchors [][]string
}

func newCanvas(w, h int, fill tcell.Style) *canvas {
	c := &canvas{
		w: w, h: h,
		cells:   make([][]Glyph, h),
		panes:   make([][]Placement, h),
		anchors: make([][]string, h),
	}
	for i := range c.cells {
		c.cells[i] = spaces(w, fill)
	}
	return c
}

// put copies lines into the rectangle at row, col of size w × h, clipping
// them to it.
func (c *canvas) put(row, col, w, h int, lines []Line) {
	right := min(col+w, c.w)
	for i, ln := range lines {
		y := row + i
		if i >= h || y >= c.h {
			return
		}
		if y < 0 {
			continue
		}
		cells := c.cells[y]
		x := col
		for _, g := range ln.Glyphs {
			if x+g.W > right {
				break
			}
			cells[x] = g
			for k := 1; k < g.W; k++ {
				cells[x+k] = Glyph{}
			}
			x += g.W
		}
		// Do not leave half of a wide glyph at either edge.
		if col > 0 && cells[col-1].W > 1 {
			cells[col-1] = Glyph{R: ' ', W: 1, Style: cells[col-1].Style}
		}
		if x < c.w && cells[x].W == 0 {
			cells[x] = Glyph{R: ' ', W: 1, Style: cells[x-1].Style}
		}
		for _, p := range ln.Panes {
			if p.Col < w {
				c.panes[y] = append(c.panes[y], Placement{Pane: p.Pane, Col: p.Col + col})
			}
		}
		c.anchors[y] = append(c.anchors[y], ln.Anchors...)
	}
}

func (c *canvas) lines() []Line {
	out := make([]Line, c.h)
	for y, cells := range c.cells {
		gs := make([]Glyph, 0, len(cells))
		for _, g := range cells {
			if g.W > 0 {
				gs = append(gs, g)
			}
		}
		out[y] = Line{Glyphs: gs, Anchors: c.anchors[y], Panes: c.panes[y]}
	}
	return out
}

func blankLines(n, w int, fill tcell.Style) []Line {
	lines := make([]Line, max(n, 0))
	for i := range lines {
		lines[i] = Line{Glyphs: spaces(w, fill)}
	}
	return lines
}

// paneLines returns h blank lines of width w that hold a pane showing
// content.
func paneLines(content []Line, w, h int, fill tcell.Style) []Line {
	for i := range content {
		content[i].Glyphs = fit(content[i].Glyphs, w, fill)
	}
	lines := blankLines(h, w, fill)
	if len(lines) > 0 {
		pane := &Pane{Lines: content, Background: fill, Width: w, Height: h}
		lines[0].Panes = []Placement{{Pane: pane}}
	}
	return lines
}

// boxChild is a child of a flex or grid: an element, or a run of text in an
// anonymous box (spec section 4.1).
type boxChild struct {
	node *dom.Node
	text []*dom.Node
}

func (l *layouter) boxChildren(n *dom.Node) []boxChild {
	var out []boxChild
	var run []*dom.Node
	flush := func() {
		for _, t := range run {
			if !isBlank(t.Text) {
				out = append(out, boxChild{text: run})
				break
			}
		}
		run = nil
	}
	for _, c := range n.Children {
		if c.Type == dom.TextNode {
			run = append(run, c)
			continue
		}
		if skipped(c, l.styles.Of(c)) {
			continue
		}
		flush()
		out = append(out, boxChild{node: c})
	}
	flush()
	return out
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

// boxLayout lays out a flex or grid element filling w × h cells.
func (l *layouter) boxLayout(n *dom.Node, w, h int) []Line {
	st := l.styles.Of(n)
	fill := fillStyle(st)
	c := newCanvas(w, h, fill)
	b := 0
	if st.Border != style.BorderNone {
		b = 1
	}
	iw := w - 2*b - st.Padding[1] - st.Padding[3]
	ih := h - 2*b - st.Padding[0] - st.Padding[2]
	c.put(0, 0, w, h, l.box(n, st, blankLines(ih, max(iw, 0), fill), w))
	if iw <= 0 || ih <= 0 {
		return c.lines()
	}
	inner := Rect{b + st.Padding[3], b + st.Padding[0], iw, ih}
	children := l.boxChildren(n)
	if n.Name == "grid" {
		l.grid(c, n, inner, children)
	} else {
		l.flex(c, n, inner, children)
	}
	return c.lines()
}

// flex places the children of a flex element (spec section 4.2).
func (l *layouter) flex(c *canvas, n *dom.Node, inner Rect, children []boxChild) {
	column := false
	if dir, _ := n.Attr("direction"); strings.EqualFold(strings.TrimSpace(dir), "column") {
		column = true
	}
	sizes := make([]size, len(children))
	for i, ch := range children {
		sizes[i] = size{shares: 1}
		if ch.node != nil {
			if v, ok := ch.node.Attr("size"); ok {
				if sz, ok := parseSize(v); ok {
					sizes[i] = sz
				}
			}
		}
	}
	main := inner.W
	if column {
		main = inner.H
	}
	pos := 0
	for i, cells := range allocate(main, sizes) {
		r := Rect{inner.X + pos, inner.Y, cells, inner.H}
		if column {
			r = Rect{inner.X, inner.Y + pos, inner.W, cells}
		}
		pos += cells
		l.placeBox(c, children[i], r, cells == 0)
	}
}

// track is the size of a grid row or column: a size, or auto.
type track struct {
	size
	auto bool
}

// parseTracks parses the sizes of grid rows or columns. Invalid sizes
// count as "*".
func parseTracks(s string) []track {
	var tracks []track
	for _, f := range strings.Fields(s) {
		if strings.EqualFold(f, "auto") {
			tracks = append(tracks, track{auto: true})
			continue
		}
		sz, ok := parseSize(f)
		if !ok {
			sz = size{shares: 1}
		}
		tracks = append(tracks, track{size: sz})
	}
	return tracks
}

// maxGridRows limits the rows a grid adds for its children.
const maxGridRows = 1000

// gridItem is a child of a grid placed in its cells.
type gridItem struct {
	ch               boxChild
	row, col, rs, cs int
}

// gridPlan is a grid with its children placed, its columns sized for a
// width, and auto rows turned into fixed sizes.
type gridPlan struct {
	items  []gridItem
	widths []int
	rows   []size
}

// natural returns the height of the rows, if they are all fixed or auto.
func (p gridPlan) natural() (int, bool) {
	h := 0
	for _, r := range p.rows {
		if r.shares > 0 {
			return 0, false
		}
		h += r.cells
	}
	return h, true
}

// planGrid places the children of grid n and sizes its columns for an
// inner width w (spec section 4.3).
func (l *layouter) planGrid(n *dom.Node, children []boxChild, w int) gridPlan {
	colsAttr, _ := n.Attr("columns")
	cols := parseTracks(colsAttr)
	if len(cols) == 0 {
		cols = []track{{size: size{shares: 1}}}
	}
	rowsAttr, _ := n.Attr("rows")
	rows := parseTracks(rowsAttr)
	nc := len(cols)

	var taken [][]bool
	grow := func(nr int) bool {
		if nr > maxGridRows {
			return false
		}
		for len(rows) < nr {
			rows = append(rows, track{auto: true})
		}
		for len(taken) < nr {
			taken = append(taken, make([]bool, nc))
		}
		return true
	}
	grow(len(rows))
	fits := func(r, c, rs, cs int) bool {
		if r < 0 || c < 0 || c+cs > nc || !grow(r+rs) {
			return false
		}
		for i := r; i < r+rs; i++ {
			for j := c; j < c+cs; j++ {
				if taken[i][j] {
					return false
				}
			}
		}
		return true
	}

	var plan gridPlan
	cursor := 0
	for _, ch := range children {
		it := gridItem{ch: ch, row: -1, col: -1, rs: 1, cs: 1}
		explicit := false
		if ch.node != nil {
			it.rs = max(intAttr(ch.node, "rowspan", 1), 1)
			it.cs = max(intAttr(ch.node, "colspan", 1), 1)
			r, rok := ch.node.Attr("row")
			c, cok := ch.node.Attr("col")
			if rok && cok {
				explicit = true
				it.row, it.col = atoi(r, -1), atoi(c, -1)
			}
		}
		placed := false
		switch {
		case explicit:
			placed = fits(it.row, it.col, it.rs, it.cs)
		case it.cs <= nc:
			for p := cursor; p/nc < maxGridRows; p++ {
				if fits(p/nc, p%nc, it.rs, it.cs) {
					it.row, it.col, placed = p/nc, p%nc, true
					cursor = p + it.cs
					break
				}
			}
		}
		if !placed {
			continue
		}
		for i := it.row; i < it.row+it.rs; i++ {
			for j := it.col; j < it.col+it.cs; j++ {
				taken[i][j] = true
			}
		}
		plan.items = append(plan.items, it)
	}

	sizes := make([]size, nc)
	for j, t := range cols {
		sizes[j] = t.size
		if t.auto {
			cells := 0
			for _, it := range plan.items {
				if it.col == j && it.cs == 1 {
					cells = max(cells, l.prefWidth(it.ch, w))
				}
			}
			sizes[j] = size{cells: cells}
		}
	}
	plan.widths = allocate(w, sizes)

	plan.rows = make([]size, len(rows))
	for i, t := range rows {
		plan.rows[i] = t.size
		if t.auto {
			cells := 0
			for _, it := range plan.items {
				if it.row == i && it.rs == 1 {
					cells = max(cells, l.prefHeight(it.ch, sum(plan.widths[it.col:it.col+it.cs])))
				}
			}
			plan.rows[i] = size{cells: cells}
		}
	}
	return plan
}

// grid places the children of a grid element (spec section 4.3).
func (l *layouter) grid(c *canvas, n *dom.Node, inner Rect, children []boxChild) {
	plan := l.planGrid(n, children, inner.W)
	heights := allocate(inner.H, plan.rows)
	for _, it := range plan.items {
		r := Rect{inner.X + sum(plan.widths[:it.col]), inner.Y + sum(heights[:it.row]),
			sum(plan.widths[it.col : it.col+it.cs]), sum(heights[it.row : it.row+it.rs])}
		l.placeBox(c, it.ch, r, false)
	}
}

// flowHeight returns the height of a flex or grid element in flow layout
// at the given width (spec section 4.4): its height attribute, else the
// height of its rows for a grid whose rows are all fixed or auto, else the
// viewport height.
func (l *layouter) flowHeight(n *dom.Node, width int) int {
	if h := intAttr(n, "height", -1); h >= 0 {
		return h
	}
	if n.Name == "grid" {
		if h, ok := l.gridHeight(n, width); ok {
			return h
		}
	}
	return l.height
}

// gridHeight returns the height of grid n at the given width, border and
// padding included, if its rows are all fixed or auto.
func (l *layouter) gridHeight(n *dom.Node, width int) (int, bool) {
	st := l.styles.Of(n)
	plan := l.planGrid(n, l.boxChildren(n), max(width-frameWidth(st), 0))
	h, ok := plan.natural()
	return h + frameHeight(st), ok
}

// boxContent lays out the content of a box element at the given width. An
// inline element, such as an input or a link, is the inline content of its
// own box (spec section 4.1).
func (l *layouter) boxContent(n *dom.Node, width int) []Line {
	if l.styles.Of(n).Display == style.DisplayInline {
		return l.inline([]*dom.Node{n}, n, width, false)
	}
	lines, _ := l.content(n, width)
	return lines
}

// placeBox draws one box of a flex or grid into its rectangle: its border
// and padding, and a pane for its content.
func (l *layouter) placeBox(c *canvas, ch boxChild, r Rect, empty bool) {
	if ch.node != nil {
		if id, _ := ch.node.Attr("id"); id != "" && r.Y < c.h {
			c.anchors[r.Y] = append(c.anchors[r.Y], id)
		}
	}
	if empty || r.W <= 0 || r.H <= 0 {
		return
	}
	if ch.node == nil {
		parent := ch.text[0].Parent
		fill := fillStyle(l.styles.Of(parent))
		c.put(r.Y, r.X, r.W, r.H, paneLines(l.inline(ch.text, parent, r.W, false), r.W, r.H, fill))
		return
	}
	n := ch.node
	if n.Name == "flex" || n.Name == "grid" {
		c.put(r.Y, r.X, r.W, r.H, l.boxLayout(n, r.W, r.H))
		return
	}
	st := l.styles.Of(n)
	fill := fillStyle(st)
	b := 0
	if st.Border != style.BorderNone {
		b = 1
	}
	iw := r.W - 2*b - st.Padding[1] - st.Padding[3]
	ih := r.H - 2*b - st.Padding[0] - st.Padding[2]
	var inner []Line
	switch {
	case iw <= 0 || ih <= 0:
	case n.Name == "table":
		// A table fills its box and scrolls on its own (spec 4.1).
		inner = l.table(n, iw, ih)
		for i := range inner {
			inner[i].Glyphs = fit(inner[i].Glyphs, iw, fill)
		}
	case n.Name == "iframe":
		inner = l.frame(n, iw, ih, fill)
	default:
		inner = paneLines(l.boxContent(n, iw), iw, ih, fill)
	}
	c.put(r.Y, r.X, r.W, r.H, l.box(n, st, inner, r.W))
}

// allocate divides total cells between sizes (spec section 4.1): fixed sizes
// first, then shares of what is left. Without enough room for the fixed
// sizes, later ones are shrunk.
func allocate(total int, sizes []size) []int {
	out := make([]int, len(sizes))
	shares := make([]int, len(sizes))
	left := max(total, 0)
	for i, s := range sizes {
		if s.shares > 0 {
			shares[i] = s.shares
			continue
		}
		out[i] = min(s.cells, left)
		left -= out[i]
	}
	distribute(out, shares, left)
	return out
}

func parseSizes(s string) []size {
	var sizes []size
	for _, f := range strings.Fields(s) {
		sz, ok := parseSize(f)
		if !ok {
			sz = size{shares: 1}
		}
		sizes = append(sizes, sz)
	}
	if len(sizes) == 0 {
		sizes = []size{{shares: 1}}
	}
	return sizes
}

func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func atoi(s string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return v
}

// shiftPanes moves placements k columns to the right.
func shiftPanes(ps []Placement, k int) []Placement {
	if len(ps) == 0 || k == 0 {
		return ps
	}
	out := make([]Placement, len(ps))
	for i, p := range ps {
		out[i] = Placement{Pane: p.Pane, Col: p.Col + k}
	}
	return out
}
