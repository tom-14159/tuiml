package render

import (
	"strings"
	"testing"

	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/parser"
	"github.com/tom-14159/tuiml/src/internal/style"
)

func tableLayout(t *testing.T, src string, w, h int) (*Page, *form.Control, func() *Page) {
	t.Helper()
	doc, _ := parser.Parse([]byte(src))
	forms := form.New(doc)
	styles := style.Compute(doc)
	var tbl *form.Control
	for _, c := range forms.Controls() {
		if c.Kind == form.Table {
			tbl = c
		}
	}
	relayout := func() *Page { return Layout(doc, styles, forms, w, h) }
	return relayout(), tbl, relayout
}

// selection returns the text of the selected glyphs on each line.
func selection(p *Page) string {
	var parts []string
	for _, ln := range p.Root.Lines {
		var b strings.Builder
		for _, g := range ln.Glyphs {
			if g.Selected {
				b.WriteRune(g.R)
			}
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "|")
}

const rows = `<tr><th>N<th>V
<tr><td>a<td>1
<tr><td>b<td>2
<tr selected><td>c<td>3
<tr><td>d<td>4
<tr><td>e<td>5</table>`

func TestTableSelection(t *testing.T) {
	p, c, relayout := tableLayout(t, `<table selectable>`+rows, 20, 10)
	if len(p.Focusables) != 1 || c.Row != 3 {
		t.Fatalf("focusables %d, selected row %d", len(p.Focusables), c.Row)
	}
	if got := selection(p); got != "c  3" {
		t.Errorf("selection %q", got)
	}
	c.Move(-5, 0) // stops below the header row
	if got := selection(relayout()); got != "a  1" {
		t.Errorf("after moving up: %q", got)
	}

	p, c, _ = tableLayout(t, `<table selectable=column>`+rows, 20, 10)
	if got := selection(p); got != "a|b|c|d|e" {
		t.Errorf("column selection %q", got)
	}
	if el := c.SelectedElement(); el.Name != "th" {
		t.Errorf("column mode activates %s, want the first row's th", el.Name)
	}

	p, c, relayout = tableLayout(t, `<table selectable=cell>`+rows, 20, 10)
	c.Move(1, 1)
	if got := selection(relayout()); got != "2" {
		t.Errorf("cell selection %q", got)
	}
	if p.Root.Lines[1].Glyphs[0].CellRow != 2 || p.Root.Lines[1].Glyphs[0].CellCol != 1 {
		t.Error("glyphs do not know their cell")
	}
}

func TestTableScrolling(t *testing.T) {
	p, c, relayout := tableLayout(t, `<table selectable height=3 lines>`+rows, 20, 10)
	if got := strings.Join(p.Text(), "|"); got != "N │ V|──┼──|c │ 3" {
		t.Errorf("got %q", got)
	}
	c.Move(-1, 0)
	if got := strings.Join(relayout().Text(), "|"); got != "N │ V|──┼──|b │ 2" {
		t.Errorf("after moving up: %q", got)
	}
	if c.PageRows != 1 {
		t.Errorf("page rows %d, want 1", c.PageRows)
	}
}

func TestTableBox(t *testing.T) {
	p, c, relayout := tableLayout(t, `<flex><table selectable>`+rows+`</flex>`, 10, 3)
	if got := strings.Join(p.Snapshot(), "|"); got != "N  V|b  2|c  3" {
		t.Errorf("got %q", got)
	}
	c.Move(2, 0)
	if got := strings.Join(relayout().Snapshot(), "|"); got != "N  V|d  4|e  5" {
		t.Errorf("after moving down: %q", got)
	}
}

func TestTableHorizontalScrolling(t *testing.T) {
	src := `<table selectable=cell fixed-columns=1>
<tr><td>k<td>aaaa<td>bbbb<td>cccc
<tr><td>l<td>dddd<td>eeee<td>ffff</table>`
	p, c, relayout := tableLayout(t, src, 10, 10)
	if got := strings.Join(p.Text(), "|"); got != "k  aaaa  b|l  dddd  e" {
		t.Errorf("got %q", got)
	}
	c.Move(0, 2)
	if got := strings.Join(relayout().Text(), "|"); got != "k  cccc|l  ffff" {
		t.Errorf("after moving right: %q", got)
	}
	c.Move(0, -1)
	if got := strings.Join(relayout().Text(), "|"); got != "k  bbbb  c|l  eeee  f" {
		t.Errorf("after moving left: %q", got)
	}
}

func TestTableCellFocusables(t *testing.T) {
	const cells = `<tr><th>Name<th>Size
<tr><td><a id=a href=a.tuiml>a</a><td><input id=i value=1>
</table>`
	ids := func(p *Page) string {
		var parts []string
		for _, f := range p.Focusables {
			id, _ := f.Node.Attr("id")
			if f.Pane == nil {
				id += "(no pane)"
			}
			parts = append(parts, id)
		}
		return strings.Join(parts, " ")
	}

	// In a table that is not selectable, links and controls in the cells
	// are focusable like anywhere else.
	p, _, _ := tableLayout(t, `<table id=t>`+cells, 30, 10)
	if got := ids(p); got != "a i" {
		t.Errorf("focusables %q, want %q", got, "a i")
	}
	// In a selectable table, only the table is.
	p, _, _ = tableLayout(t, `<table id=t selectable>`+cells, 30, 10)
	if got := ids(p); got != "t" {
		t.Errorf("selectable: focusables %q, want %q", got, "t")
	}
}
