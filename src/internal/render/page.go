// Package render lays out a styled TUIML document as lines of terminal cells
// (spec sections 3 and 4).
//
// A laid-out page is a tree of panes. A pane is a scrollable area with its
// own lines. The page itself is the root pane; every box of a flex or grid,
// and every table with a height, is a pane placed at a fixed position in the
// lines of its parent.
package render

import (
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// Glyph is one character on the page. It takes W terminal cells.
type Glyph struct {
	R     rune
	Comb  []rune // combining characters drawn with R
	W     int
	Style tcell.Style
	Focus int // 1-based index into Page.Focusables, or 0
	// Label is the 1-based index of the control a label glyph is for, or 0.
	Label int
	// Field marks the text area of an input or textarea; Cursor marks the
	// cell where its text cursor is.
	Field, Cursor bool
	// Table is the table a glyph belongs to, or nil. CellRow and CellCol
	// are the 1-based row and column of its cell, or 0. Selected marks the
	// table's selection. In a selectable table, Focus is the table's; in
	// other tables it is that of a link or control in the cell, if any.
	Table            *dom.Node
	CellRow, CellCol int
	Selected         bool

	keep  bool      // part of an inline control; never a place to wrap
	ids   []string  // ids of inline elements that start at this glyph
	label *dom.Node // label element the glyph is in
}

// Line is one row of a pane.
type Line struct {
	Glyphs  []Glyph
	Anchors []string    // ids of block elements that start on this line
	Panes   []Placement // child panes whose top row is this line
}

// Placement puts a child pane at a column of a line.
type Placement struct {
	Pane *Pane
	Col  int
}

// Width returns the width of the line in cells.
func (ln Line) Width() int { return glyphsWidth(ln.Glyphs) }

// String returns the characters of the line.
func (ln Line) String() string {
	var b strings.Builder
	for _, g := range ln.Glyphs {
		b.WriteRune(g.R)
		for _, c := range g.Comb {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// Pane is a scrollable area of the page.
type Pane struct {
	Lines      []Line
	Background tcell.Style // style of the rows below the content
	Width      int
	Height     int // height of the visible area
	Scroll     int // first visible line

	// Frame is the iframe element whose embedded document is shown in the
	// pane, or nil. Such a pane has no lines: the user agent draws the
	// embedded document over it.
	Frame *dom.Node

	Parent   *Pane
	Top      int // line of the parent where the pane starts
	Left     int // column of the parent where the pane starts
	Children []*Pane
}

// MaxScroll returns the largest useful scroll offset.
func (p *Pane) MaxScroll() int { return max(len(p.Lines)-p.Height, 0) }

// Scrollable reports whether the content is taller than the pane.
func (p *Pane) Scrollable() bool { return len(p.Lines) > p.Height }

// SetScroll scrolls to line s, within limits.
func (p *Pane) SetScroll(s int) { p.Scroll = min(max(s, 0), p.MaxScroll()) }

// Visible reports whether a line of the pane is visible, taking the scroll
// offsets and sizes of all enclosing panes into account.
func (p *Pane) Visible(line int) bool {
	r := line - p.Scroll
	if r < 0 || r >= p.Height {
		return false
	}
	return p.Parent == nil || p.Parent.Visible(p.Top+r)
}

// Reveal scrolls the pane and its ancestors as little as possible so that
// lines first to last are visible, or at least first if they do not fit.
func (p *Pane) Reveal(first, last int) {
	if last-first >= p.Height {
		last = first + p.Height - 1
	}
	switch {
	case first < p.Scroll:
		p.SetScroll(first)
	case last >= p.Scroll+p.Height:
		p.SetScroll(last - p.Height + 1)
	}
	if p.Parent != nil {
		top := p.Top + max(first-p.Scroll, 0)
		bottom := p.Top + min(last-p.Scroll, p.Height-1)
		p.Parent.Reveal(top, bottom)
	}
}

// ScrollTo puts line at the top of the pane, or as close as it gets, and
// does the same in the enclosing panes.
func (p *Pane) ScrollTo(line int) {
	p.SetScroll(line)
	if p.Parent != nil {
		p.Parent.ScrollTo(p.Top + max(line-p.Scroll, 0))
	}
}

// Rect is a rectangle of screen cells.
type Rect struct {
	X, Y, W, H int
}

// Contains reports whether the cell x, y is inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

func (r Rect) intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.X+r.W, o.X+o.W), min(r.Y+r.H, o.Y+o.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// Draw draws the visible part of the pane and its children. The top-left
// corner of the pane's visible area is at x, y, and nothing is drawn outside
// clip. set is called for each cell to draw; a wide glyph is passed once,
// for its first cell. visit, if not nil, is called for each pane drawn with
// the screen area it covers.
func (p *Pane) Draw(x, y int, clip Rect, set func(x, y int, g Glyph), visit func(p *Pane, x, y int, area Rect)) {
	area := Rect{x, y, p.Width, p.Height}.intersect(clip)
	if area.W == 0 {
		return
	}
	if visit != nil {
		visit(p, x, y, area)
	}
	blank := Glyph{R: ' ', W: 1, Style: p.Background}
	for row := area.Y; row < area.Y+area.H; row++ {
		for col := area.X; col < area.X+area.W; col++ {
			set(col, row, blank)
		}
		i := p.Scroll + row - y
		if i < 0 || i >= len(p.Lines) {
			continue
		}
		cx := x
		for _, g := range p.Lines[i].Glyphs {
			if cx >= area.X+area.W {
				break
			}
			if cx >= area.X && cx+g.W <= area.X+area.W {
				set(cx, row, g)
			}
			cx += g.W
		}
	}
	for _, c := range p.Children {
		c.Draw(x+c.Left, y+c.Top-p.Scroll, area, set, visit)
	}
}

// Location is a line in a pane.
type Location struct {
	Pane *Pane
	Line int
}

// Focusable is a link or form control that can have the focus (spec 9.1),
// or an iframe, whose embedded document's focusable elements take its place
// in the focus order.
type Focusable struct {
	Node *dom.Node
	Pane *Pane // pane it is in, or nil if it has no glyphs; for an iframe, its frame pane
	Line int   // first line of it in its pane
}

// Page is a laid-out document.
type Page struct {
	Root       *Pane
	Panes      []*Pane             // all panes in document order, Root first
	Focusables []Focusable         // in document order
	Anchors    map[string]Location // element id → where the element starts
}

// FocusLines returns the first and last line of focusable i (0-based) in its
// pane, or -1, -1 if it has no glyphs.
func (p *Page) FocusLines(i int) (first, last int) {
	first, last = -1, -1
	pane := p.Focusables[i].Pane
	if pane == nil {
		return first, last
	}
	for n := p.Focusables[i].Line; n < len(pane.Lines); n++ {
		found := false
		for _, g := range pane.Lines[n].Glyphs {
			if g.Focus == i+1 {
				found = true
				break
			}
		}
		if !found && first >= 0 {
			break
		}
		if found {
			if first < 0 {
				first = n
			}
			last = n
		}
	}
	return first, last
}

// Text returns the lines of the root pane as plain strings without trailing
// spaces. Child panes are not included; see Snapshot.
func (p *Page) Text() []string {
	out := make([]string, len(p.Root.Lines))
	for i, ln := range p.Root.Lines {
		out[i] = strings.TrimRight(ln.String(), " ")
	}
	return out
}

// Snapshot returns the whole page as plain strings without trailing spaces,
// with child panes drawn at their scroll offsets.
func (p *Page) Snapshot() []string {
	root := p.Root
	saved := root.Height
	root.Height = len(root.Lines)
	defer func() { root.Height = saved }()

	grid := make([][]rune, len(root.Lines))
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", root.Width))
	}
	root.Draw(0, 0, Rect{0, 0, root.Width, len(root.Lines)}, func(x, y int, g Glyph) {
		grid[y][x] = g.R
		for k := 1; k < g.W && x+k < len(grid[y]); k++ {
			grid[y][x+k] = 0
		}
	}, nil)
	out := make([]string, len(grid))
	for i, row := range grid {
		out[i] = strings.TrimRight(strings.ReplaceAll(string(row), "\x00", ""), " ")
	}
	return out
}

// Layout lays out the body of doc for a viewport of width × height cells.
// The height is used for flex, grid and iframe elements without a height
// (spec section 4.4). Form controls are drawn from forms, which may be nil;
// Layout updates the controls' scroll offsets so that their cursors are
// visible.
func Layout(doc *dom.Document, styles style.Styles, forms *form.State, width, height int) *Page {
	width, height = max(width, 1), max(height, 1)
	if forms == nil {
		forms = form.New(doc)
	}
	l := &layouter{doc: doc, styles: styles, forms: forms, height: height}
	lines, _ := l.block(doc.Body, width)
	root := &Pane{
		Lines:      lines,
		Background: fillStyle(styles.Of(doc.Body)),
		Width:      width,
		Height:     height,
	}
	page := &Page{Root: root, Focusables: l.focusables, Anchors: map[string]Location{}}
	for i := range page.Focusables {
		page.Focusables[i].Line = -1
	}
	page.index(root, nil)
	page.resolveLabels(doc, forms)
	return page
}

// index links the pane tree together and records where links and anchors
// are.
func (p *Page) index(pane, parent *Pane) {
	pane.Parent = parent
	p.Panes = append(p.Panes, pane)
	if pane.Frame != nil {
		for i, f := range p.Focusables {
			if f.Node == pane.Frame && f.Pane == nil {
				p.Focusables[i].Pane, p.Focusables[i].Line = pane, 0
				break
			}
		}
	}
	for n, ln := range pane.Lines {
		for _, id := range ln.Anchors {
			p.setAnchor(id, pane, n)
		}
		for _, g := range ln.Glyphs {
			for _, id := range g.ids {
				p.setAnchor(id, pane, n)
			}
			if g.Focus > 0 && p.Focusables[g.Focus-1].Pane == nil {
				p.Focusables[g.Focus-1].Pane = pane
				p.Focusables[g.Focus-1].Line = n
			}
		}
		for _, pl := range ln.Panes {
			pl.Pane.Top, pl.Pane.Left = n, pl.Col
			pane.Children = append(pane.Children, pl.Pane)
			p.index(pl.Pane, pane)
		}
	}
}

// setAnchor records where id is; the first element with an id owns it (spec
// section 3.1).
func (p *Page) setAnchor(id string, pane *Pane, line int) {
	if _, ok := p.Anchors[id]; !ok {
		p.Anchors[id] = Location{Pane: pane, Line: line}
	}
}

// resolveLabels sets Glyph.Label for the glyphs of label elements (spec
// section 8.2: a label is for the control named by its for attribute, or
// else the first control inside it).
func (p *Page) resolveLabels(doc *dom.Document, forms *form.State) {
	index := map[*dom.Node]int{}
	for i, f := range p.Focusables {
		index[f.Node] = i + 1
	}
	targets := map[*dom.Node]int{}
	target := func(label *dom.Node) int {
		t, ok := targets[label]
		if !ok {
			t = index[forms.LabelTarget(doc, label)]
			targets[label] = t
		}
		return t
	}
	for _, pane := range p.Panes {
		for _, ln := range pane.Lines {
			for i := range ln.Glyphs {
				if g := &ln.Glyphs[i]; g.label != nil {
					g.Label = target(g.label)
				}
			}
		}
	}
}

type layouter struct {
	doc        *dom.Document
	styles     style.Styles
	forms      *form.State
	height     int // viewport height
	focusables []Focusable
	measuring  bool // laying content out only to measure it; see measure
}

func (l *layouter) addFocusable(n *dom.Node) int {
	l.focusables = append(l.focusables, Focusable{Node: n})
	return len(l.focusables)
}
