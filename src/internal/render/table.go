package render

import (
	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// table lays out a table (spec section 3.7) at the given width. With a
// height of 0 or more it fills exactly that many lines: the fixed rows stay
// at the top and the others scroll. With a negative height it shows all
// rows. Columns that do not fit scroll sideways, behind the fixed columns.
// The table's scroll offsets are kept in its form control.
func (l *layouter) table(n *dom.Node, width, height int) []Line {
	c := l.forms.Control(n)
	if c == nil || len(c.Cells) == 0 {
		return nil
	}
	st := l.styles.Of(n)
	fill := fillStyle(st)
	// A selectable table takes the focus as a whole; in other tables, links
	// and controls in the cells take it (spec section 3.7).
	selectable := c.Selectable()
	focus := 0
	if c.Focusable() {
		focus = l.addFocusable(n)
	}

	type cell struct {
		glyphs []Glyph
		st     *style.Style
	}
	rows := make([][]cell, len(c.Cells))
	for r, tds := range c.Cells {
		for _, td := range tds {
			b := newInline(l, false)
			b.oneLine, b.noLinks = true, selectable
			b.children(td, 0)
			rows[r] = append(rows[r], cell{trimSpaces(b.glyphs), l.styles.Of(td)})
		}
	}
	ncols := c.NumCols()
	if ncols == 0 {
		return nil
	}

	// Column widths: as wide as the widest cell, unless the first row says
	// otherwise.
	widths := make([]int, ncols)
	for _, row := range rows {
		for j, cl := range row {
			widths[j] = max(widths[j], glyphsWidth(cl.glyphs))
		}
	}
	shares := make([]int, ncols)
	fixedWidth := make([]bool, ncols)
	for j, td := range c.Cells[0] {
		if v, ok := td.Attr("width"); ok {
			if sz, ok := parseSize(v); ok {
				if sz.shares > 0 {
					shares[j] = sz.shares
				} else {
					widths[j], fixedWidth[j] = sz.cells, true
				}
			}
		}
	}

	sep := textGlyphs("  ", fill)
	if n.HasAttr("lines") {
		sep = textGlyphs(" │ ", fill)
	}
	sepW := len(sep)
	fixedCols := min(c.FixedCols, ncols)

	// Horizontal scrolling.
	total := sum(widths) + sepW*(ncols-1)
	if total <= width {
		distribute(widths, shares, width-total)
		c.FirstCol = fixedCols
	} else {
		fits := func(first, col int) bool {
			x := 0
			for j := 0; j < fixedCols; j++ {
				x += widths[j] + sepW
			}
			for j := first; j <= col; j++ {
				x += widths[j] + sepW
			}
			return x-sepW <= width
		}
		if c.Follow && c.Mode != form.SelectRows && c.Col >= fixedCols {
			c.FirstCol = min(c.FirstCol, c.Col)
			for c.FirstCol < c.Col && !fits(c.FirstCol, c.Col) {
				c.FirstCol++
			}
		}
		c.FirstCol = min(max(c.FirstCol, fixedCols), ncols-1)
	}
	var cols []int
	used := 0
	for j := 0; j < ncols && used < width; j++ {
		if j >= fixedCols && j < c.FirstCol {
			continue
		}
		cols = append(cols, j)
		used += widths[j] + sepW
	}

	// Vertical scrolling.
	fixedRows := min(c.FixedRows, len(rows))
	rule := n.HasAttr("lines") && fixedRows > 0 && fixedRows < len(rows)
	headerLines := fixedRows
	if rule {
		headerLines++
	}
	body := len(rows) - fixedRows
	if height < 0 {
		c.Top = fixedRows
	} else {
		body = max(height-headerLines, 0)
		if c.Follow && c.Mode != form.SelectColumns && c.Row >= fixedRows {
			c.Top = min(c.Top, c.Row)
			c.Top = max(c.Top, c.Row-body+1)
		}
		c.Top = min(max(c.Top, fixedRows), max(fixedRows, len(rows)-body))
	}
	c.PageRows, c.Follow = body, false

	mark := func(gs []Glyph, row, col int, selected bool) []Glyph {
		for i := range gs {
			gs[i].Table = n
			if selectable {
				gs[i].Focus = focus
			}
			gs[i].CellRow, gs[i].CellCol = row, col
			gs[i].Selected = selected
		}
		return gs
	}
	rowLine := func(r int) Line {
		var gs []Glyph
		for k, j := range cols {
			if k > 0 {
				s := append([]Glyph(nil), sep...)
				gs = append(gs, mark(s, r+1, 0, c.Mode == form.SelectRows && c.IsSelected(r, j))...)
			}
			if j >= len(rows[r]) {
				gs = append(gs, mark(spaces(widths[j], fill), r+1, 0, false)...)
				continue
			}
			cl := rows[r][j]
			cf := fillStyle(cl.st)
			text := truncate(cl.glyphs, widths[j], fixedWidth[j])
			cellGs := fit(align(text, widths[j], cl.st.Align, cf), widths[j], cf)
			gs = append(gs, mark(cellGs, r+1, j+1, c.IsSelected(r, j))...)
		}
		return Line{Glyphs: truncate(gs, width, false)}
	}

	var out []Line
	for r := 0; r < fixedRows; r++ {
		out = append(out, rowLine(r))
	}
	if rule {
		var gs []Glyph
		for k, j := range cols {
			if k > 0 {
				gs = append(gs, textGlyphs("─┼─", fill)...)
			}
			gs = append(gs, repeat('─', widths[j], fill)...)
		}
		out = append(out, Line{Glyphs: mark(truncate(gs, width, false), 0, 0, false)})
	}
	for r := c.Top; r < len(rows) && r < c.Top+body; r++ {
		out = append(out, rowLine(r))
	}
	for height >= 0 && len(out) < height {
		out = append(out, Line{Glyphs: mark(spaces(width, fill), 0, 0, false)})
	}
	return out
}
