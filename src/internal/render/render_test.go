package render

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/parser"
	"github.com/tom-14159/tuiml/src/internal/style"
)

func layout(t *testing.T, src string, width int) *Page {
	t.Helper()
	doc, _ := parser.Parse([]byte(src))
	return Layout(doc, style.Compute(doc), nil, width, 10)
}

func TestLayoutText(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		width int
		want  string // lines joined with "|"
	}{
		{"collapse whitespace", "  a \n\t b  ", 20, "a b"},
		{"wrap words", "one two three four", 9, "one two|three|four"},
		{"long word broken", "abcdefghij", 4, "abcd|efgh|ij"},
		{"styles do not split words", "<b>bo</b>ld text", 4, "bold|text"},
		{"br", "a<br>b<br><br>c<br>", 10, "a|b||c"},
		{"paragraph gaps", "<p>a<p>b", 10, "a||b"},
		{"heading gap", "<h1>T</h1>text", 10, "T||text"},
		{"no gap after last", "<div><p>a</div><div>b</div>", 10, "a||b"},
		{"empty p adds nothing", "<p></p><p>a", 10, "a"},
		{"block in inline", "a<div>b</div>c", 10, "a|b|c"},
		{"pre", "<pre>\n  a   b\n\tc\n</pre>x", 20, "  a   b|        c|x"},
		{"pre truncates", "<pre>abcdef</pre>", 4, "abcd"},
		{"wrap char", `<p style="wrap: char">ab cd</p>`, 3, "ab|cd"},
		{"align center", `<p style="align: center">ab</p>`, 6, "  ab"},
		{"align right", `<p style="align: right">ab</p>`, 6, "    ab"},
		{"ul", "<ul><li>a<li>b c d</ul>", 5, "• a|• b c|  d"},
		{"ol", "<ol start=9><li>a<li>b</ol>", 10, " 9. a|10. b"},
		{"nested list", "<ul><li>a<ul><li>b</ul></ul>", 10, "• a|  • b"},
		{"blockquote", "<blockquote>a b</blockquote>", 3, "  a|  b"},
		{"hr", "a<hr>b", 3, "a|───|b"},
		{"border with title", `<div style="border: single" title="T">ab</div>`, 6, "┌─T──┐|│ab  │|└────┘"},
		{"padding", `<div style="padding: 1 2">a</div>`, 6, "|  a|"},
		{"hidden", "a<div hidden>b</div><span hidden>c</span>", 10, "a"},
		{"display none", `<p style="display: none">a</p>b`, 10, "b"},
		{"display inline", `<p style="display: inline">a</p> b`, 10, "a b"},
		{"dialog not in flow", "a<dialog open>b</dialog>", 10, "a"},
		{"wide characters", "日本語", 4, "日本|語"},
		{"combining", "éx", 10, "éx"},
		{"controls", `<input value=ab size=3> <input type=checkbox checked> <button>Go now</button>`, 30,
			"[ab ] [x] [ Go now ]"},
		{"controls do not wrap inside", `x <button>Go now</button>`, 11, "x|[ Go now ]"},
		{"wide control is not split", `<button>Go now</button>`, 6, "[ Go n"},
		{"table", "<table><tr><th>A<th>Bb<tr><td>ccc<td>d</table>", 20, "A    Bb|ccc  d"},
		{"table lines", "<table lines><tr><th>A<th>B<tr><td>c<td>d</table>", 20, "A │ B|──┼──|c │ d"},
		{"table star column", `<table><tr><td width="*">a<td>b</table>`, 6, "a    b"},
		{"table fixed column", `<table><tr><td width="3">abcdef<td>b</table>`, 20, "ab…  b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Join(layout(t, tt.src, tt.width).Text(), "|")
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestLinesFillWidth(t *testing.T) {
	p := layout(t, `<p>short<div style="border: rounded; padding: 0 1">x</div><ul><li>a</ul>`, 12)
	for i, ln := range p.Root.Lines {
		if w := ln.Width(); w != 0 && w != 12 {
			t.Errorf("line %d %q is %d cells wide, want 12", i, ln.String(), w)
		}
	}
}

func TestLinksAndAnchors(t *testing.T) {
	p := layout(t, `<p id=top>Go to <a href="a.tuiml">the first page</a>.
<p><a href=b.tuiml id=second>second</a> <a>not a link</a> <a onclick="open(#d)">action</a>
<h2 id=end>End</h2>`, 12)
	if len(p.Focusables) != 3 {
		t.Fatalf("%d links, want 3", len(p.Focusables))
	}
	wantLines := []int{0, 3, 4}
	for i, l := range p.Focusables {
		if l.Pane != p.Root || l.Line != wantLines[i] {
			t.Errorf("link %d on line %d, want %d", i, l.Line, wantLines[i])
		}
	}
	if first, last := p.FocusLines(0); first != 0 || last != 1 {
		t.Errorf("link 0 spans lines %d–%d, want 0–1", first, last)
	}
	for id, want := range map[string]int{"top": 0, "second": 3, "end": 6} {
		if got, ok := p.Anchors[id]; !ok || got.Pane != p.Root || got.Line != want {
			t.Errorf("anchor %q at %+v (%v), want line %d", id, got, ok, want)
		}
	}
}

func TestStyles(t *testing.T) {
	p := layout(t, `<style>p { color: red; background: #102030 } b { text: bold }</style><p>a<b>b</b>`, 4)
	ln := p.Root.Lines[0]
	fg, bg, attrs := ln.Glyphs[0].Style.Decompose()
	if fg != tcell.PaletteColor(1) || bg != tcell.NewHexColor(0x102030) || attrs&tcell.AttrBold != 0 {
		t.Errorf("a: fg %v bg %v attrs %v", fg, bg, attrs)
	}
	if _, _, attrs := ln.Glyphs[1].Style.Decompose(); attrs&tcell.AttrBold == 0 {
		t.Error("b is not bold")
	}
	// The rest of the line is filled with the paragraph's background.
	if _, bg, _ := ln.Glyphs[3].Style.Decompose(); bg != tcell.NewHexColor(0x102030) {
		t.Errorf("fill background %v", bg)
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		in   string
		want size
		ok   bool
	}{
		{"3", size{cells: 3}, true},
		{"0", size{}, true},
		{"*", size{shares: 1}, true},
		{"2*", size{shares: 2}, true},
		{"0*", size{}, false},
		{"-1", size{}, false},
		{"x", size{}, false},
	}
	for _, tt := range tests {
		got, ok := parseSize(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("parseSize(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestControls(t *testing.T) {
	doc, _ := parser.Parse([]byte(`<form>
<label for=name>Name:</label> <input id=name value="abcdefgh" size=4>
<label><input type=checkbox id=cb> Check</label>
<input type=password value=secret size=8> <input disabled value=off size=3>
<input type=hidden value=h> <select id=sel><option>One<option selected>Two</select>
<button>Go</button>
<textarea id=ta rows=2 cols=4>line one
two
three</textarea>
</form>`))
	forms := form.New(doc)
	p := Layout(doc, style.Compute(doc), forms, 40, 10)

	var names []string
	for _, f := range p.Focusables {
		names = append(names, f.Node.Name)
	}
	if got := strings.Join(names, " "); got != "input input input select button textarea" {
		t.Errorf("focusables: %s", got)
	}
	want := []string{
		"Name: [abcd] [ ] Check [******  ] [off]",
		"[Two ▾] [ Go ]",
		"┌────┐",
		"│line│",
		"│two │",
		"└────┘",
	}
	if got := p.Text(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The cursor is on the first character of the name field.
	line := p.Root.Lines[0]
	cursor := -1
	col := 0
	for _, g := range line.Glyphs {
		if g.Cursor && g.Focus == 1 {
			cursor = col
		}
		col += g.W
	}
	if cursor != 7 {
		t.Errorf("name cursor at column %d, want 7", cursor)
	}
	// Moving the cursor to the end scrolls the field.
	forms.Controls()[0].MoveToEnd()
	p = Layout(doc, style.Compute(doc), forms, 40, 10)
	if got := p.Text()[0]; !strings.HasPrefix(got, "Name: [fgh ]") {
		t.Errorf("after MoveToEnd: %q", got)
	}
	// Label glyphs point at their controls.
	if g := line.Glyphs[0]; g.Label != 1 {
		t.Errorf("label for=name points at %d, want 1", g.Label)
	}
	if g := line.Glyphs[17]; g.R != 'C' || g.Label != 2 {
		t.Errorf("wrapping label glyph %q points at %d, want 2", g.R, g.Label)
	}
}

func TestTextareaCursor(t *testing.T) {
	doc, _ := parser.Parse([]byte(`<textarea rows=2 cols=3>abcdef
x</textarea>`))
	forms := form.New(doc)
	ta := forms.Controls()[0]
	ta.End() // line 0, column 6
	p := Layout(doc, style.Compute(doc), forms, 20, 10)
	if got := strings.Join(p.Text(), "|"); got != "┌───┐|│ef │|│   │|└───┘" {
		t.Errorf("got %q", got)
	}
	if ta.Offset != 4 || ta.Top != 0 {
		t.Errorf("offset %d top %d, want 4, 0", ta.Offset, ta.Top)
	}
}

func TestControlCharacters(t *testing.T) {
	// C0 and C1 controls, such as ESC and CSI, never reach the terminal.
	gs := textGlyphs("a\x1b[31mb\u009b1mc\u0085dé", tcell.StyleDefault)
	var b strings.Builder
	for _, g := range gs {
		b.WriteRune(g.R)
		for _, c := range g.Comb {
			b.WriteRune(c)
		}
	}
	if got := b.String(); got != "a[31mb1mcdé" {
		t.Errorf("text = %q", got)
	}
}

func TestButtonContent(t *testing.T) {
	doc, _ := parser.Parse([]byte(`<button id=s> <u>S</u>ave
<b>all</b> <a href=x>now</a><input value=no> </button>
<button disabled><i>Off</i></button> <input type=submit value=Send>`))
	forms := form.New(doc)
	p := Layout(doc, style.Compute(doc), forms, 40, 10)
	if got, want := p.Text()[0], "[ Save all now ] [ Off ] [ Send ]"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(p.Focusables) != 2 {
		t.Errorf("%d focusables, want 2: links and controls in a button are not focusable", len(p.Focusables))
	}
	gs := p.Root.Lines[0].Glyphs
	attrs := func(i int) tcell.AttrMask {
		_, _, a := gs[i].Style.Decompose()
		return a
	}
	tests := []struct {
		i    int
		r    rune
		want tcell.AttrMask
	}{
		{2, 'S', tcell.AttrUnderline},
		{3, 'a', 0},
		{7, 'a', tcell.AttrBold},
		{19, 'O', tcell.AttrItalic | tcell.AttrDim},
	}
	for _, tt := range tests {
		if gs[tt.i].R != tt.r || attrs(tt.i) != tt.want {
			t.Errorf("glyph %d: %q with attributes %v, want %q with %v", tt.i, gs[tt.i].R, attrs(tt.i), tt.r, tt.want)
		}
		if gs[tt.i].Focus != 1 && tt.i < 16 {
			t.Errorf("glyph %d: focus %d, want 1", tt.i, gs[tt.i].Focus)
		}
	}
}
