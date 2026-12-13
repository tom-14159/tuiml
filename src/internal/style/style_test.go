package style

import (
	"testing"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/parser"
)

func TestParseDeclarations(t *testing.T) {
	var s Style
	for _, d := range ParseDeclarations(`COLOR: Bright-Red; background:#102030; text: bold underline;
		align: center; wrap: char; border: rounded; border-color: green; padding: 1 2; display: none;
		bogus: 1; color: purple; padding: 1 2 3`) {
		d.apply(&s)
	}
	want := Style{
		Color:          Color{ColorNamed, 9},
		Background:     Color{ColorRGB, 0x102030},
		Text:           Bold | Underline,
		Align:          AlignCenter,
		Wrap:           WrapChar,
		Border:         BorderRounded,
		BorderColor:    Color{ColorNamed, 2},
		HasBorderColor: true,
		Padding:        [4]int{1, 2, 1, 2},
		Display:        DisplayNone,
	}
	if s != want {
		t.Errorf("got  %+v\nwant %+v", s, want)
	}
}

func TestParseSheet(t *testing.T) {
	sheet := ParseSheet(`/* c */ h1, .a { color: red } p:hover { color: red }
		#x p.b.c#y em {} a > b {} * {} button:FOCUS {} .a:focus-within :focus {}
		a: {} a:focus:hover {}`)
	var got []string
	for _, r := range sheet.Rules {
		got = append(got, describe(r.Selector))
	}
	want := []string{"h1", ".a", "#x p.b.c#y em", "*", "button:focus", ".a:focus-within *:focus"}
	if len(got) != len(want) {
		t.Fatalf("rules %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rule %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func describe(s Selector) string {
	out := ""
	for i, simple := range s {
		if i > 0 {
			out += " "
		}
		out += simple.Type
		for _, c := range simple.Classes {
			out += "." + c
		}
		if simple.ID != "" {
			out += "#" + simple.ID
		}
		if out == "" || out[len(out)-1] == ' ' {
			out += "*"
		}
		for _, st := range simple.States {
			out += map[State]string{Focus: ":focus", FocusWithin: ":focus-within"}[st]
		}
	}
	return out
}

// find returns the first element with the given id.
func find(n *dom.Node, id string) *dom.Node {
	if v, _ := n.Attr("id"); v == id && n.Type == dom.ElementNode {
		return n
	}
	for _, c := range n.Children {
		if f := find(c, id); f != nil {
			return f
		}
	}
	return nil
}

func TestCompute(t *testing.T) {
	doc, _ := parser.Parse([]byte(`
<style>
  p { color: red; }
  .note { color: green; border: single; }
  p.note { color: yellow; }
  #menu a { color: magenta; }
  div p { background: blue; }
  em { color: white; }
</style>
<p id=plain>x <em id=em>y</em> <b id=b>z</b>
<p id=note class="big note">x
<div id=menu><span><a id=link href=x>l</a></span></div>
<div><p id=inner style="color: cyan">x</p></div>
<span id=span>s</span>
<a id=bare href=x>a</a>
`))
	styles := Compute(doc)
	tests := []struct {
		id    string
		check func(*Style) bool
	}{
		{"plain", func(s *Style) bool { return s.Color == Color{ColorNamed, 1} && s.Display == DisplayBlock }},
		{"em", func(s *Style) bool { return s.Color == Color{ColorNamed, 7} && s.Text == Italic }},
		{"b", func(s *Style) bool { return s.Color == Color{ColorNamed, 1} && s.Text == Bold }},
		{"note", func(s *Style) bool { return s.Color == Color{ColorNamed, 3} && s.Border == BorderSingle }},
		{"link", func(s *Style) bool { return s.Color == Color{ColorNamed, 5} && s.Text == Underline }},
		{"bare", func(s *Style) bool { return s.Color == Color{ColorNamed, 4} }},
		{"inner", func(s *Style) bool {
			return s.Color == Color{ColorNamed, 6} && s.Background == Color{ColorNamed, 4}
		}},
		{"span", func(s *Style) bool { return s.Display == DisplayInline && s.Border == BorderNone }},
	}
	for _, tt := range tests {
		n := find(doc.Root, tt.id)
		if n == nil {
			t.Fatalf("no element %q", tt.id)
		}
		if st := styles.Of(n); !tt.check(st) {
			t.Errorf("#%s: unexpected style %+v", tt.id, *st)
		}
	}
	if st := styles.Of(doc.Head); st.Display != DisplayNone {
		t.Errorf("head display = %v, want none", st.Display)
	}
}

func TestFocusSelectors(t *testing.T) {
	doc, _ := parser.Parse([]byte(`
<style>
  a:focus { color: red; }
  .panel:focus-within { border: single; }
  :focus { text: bold; }
  #menu :focus { color: green; }
</style>
<div id=menu class=panel><a id=one href=x>1</a></div>
<div id=other class=panel><a id=two href=x>2</a></div>
`))
	c := NewCascade(doc)
	if !c.Dynamic() {
		t.Fatal("cascade with :focus rules is not dynamic")
	}
	if NewCascade(&dom.Document{Root: dom.NewElement("tuiml", nil, dom.Pos{})}).Dynamic() {
		t.Error("cascade without :focus rules is dynamic")
	}
	one, two := find(doc.Root, "one"), find(doc.Root, "two")
	menu, other := find(doc.Root, "menu"), find(doc.Root, "other")

	tests := []struct {
		focus *dom.Node
		n     *dom.Node
		color Color
		text  TextAttr
		box   Border
	}{
		{nil, one, Color{ColorNamed, 4}, Underline, BorderNone},
		{nil, menu, Color{}, 0, BorderNone},
		// #menu :focus is more specific than a:focus.
		{one, one, Color{ColorNamed, 2}, Bold, BorderNone},
		{one, menu, Color{}, 0, BorderSingle},
		{one, other, Color{}, 0, BorderNone},
		{one, two, Color{ColorNamed, 4}, Underline, BorderNone},
		{two, two, Color{ColorNamed, 1}, Bold, BorderNone},
		{two, other, Color{}, 0, BorderSingle},
	}
	for i, tt := range tests {
		st := c.Compute(doc, tt.focus).Of(tt.n)
		if st.Color != tt.color || st.Text != tt.text || st.Border != tt.box {
			t.Errorf("%d: color %v text %v border %v; want %v %v %v",
				i, st.Color, st.Text, st.Border, tt.color, tt.text, tt.box)
		}
	}
}
