package render

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tom-14159/tuiml/src/internal/parser"
	"github.com/tom-14159/tuiml/src/internal/style"
)

func layoutSize(t *testing.T, src string, width, height int) *Page {
	t.Helper()
	doc, _ := parser.Parse([]byte(src))
	return Layout(doc, style.Compute(doc), nil, width, height)
}

func TestBoxLayout(t *testing.T) {
	tests := []struct {
		name          string
		src           string
		width, height int
		want          []string
	}{
		{"flex row", `<flex><div size=3>ab</div><div>cd</div><div size=2*>ef</div></flex>`, 12, 2,
			[]string{"ab cd ef"}},
		{"flex column", `<flex direction=column><div size=1>a</div><div>b</div></flex>`, 4, 3,
			[]string{"a", "b"}},
		{"flex fills viewport", `<flex direction=column><div>a</div><div>b</div></flex>`, 4, 4,
			[]string{"a", "", "b", ""}},
		{"flex height attribute", `<flex height=2 direction=column><div>a</div><div>b</div></flex>after`, 6, 10,
			[]string{"a", "b", "after"}},
		{"flex wraps text in box", `<flex><div size=3>abc def</div><div>x</div></flex>`, 6, 2,
			[]string{"abcx", "def"}},
		{"anonymous box", `<flex>text <div size=2>d</div></flex>`, 8, 1, []string{"text  d"}},
		{"fixed sizes shrink", `<flex><div size=3>aaa</div><div size=3>bbb</div><div>c</div></flex>`, 4, 1,
			[]string{"aaab"}},
		{"border and title", `<flex><div style="border: single" title="T" size=5>a</div><div>b</div></flex>`, 7, 3,
			[]string{"┌─T─┐b", "│a  │", "└───┘"}},
		{"padding", `<flex><div style="padding: 0 1">a</div></flex>`, 4, 1, []string{" a"}},
		{"content scrolls inside box", `<flex direction=column><div size=2>1<br>2<br>3</div><div>x</div></flex>`, 3, 3,
			[]string{"1", "2", "x"}},
		{"nested flex", `<flex direction=column><div size=1>h</div><flex><div size=2>l</div><div>r</div></flex></flex>`, 4, 2,
			[]string{"h", "l r"}},
		{"grid", `<grid rows="1 * 1" columns="2 *">
			<div colspan=2>header</div><div>m</div><div>content</div><div colspan=2>footer</div></grid>`, 10, 4,
			[]string{"header", "m content", "", "footer"}},
		{"grid explicit position", `<grid rows="1 1" columns="2 2"><div row=1 col=1>d</div><div>a</div></grid>`, 4, 2,
			[]string{"a", "  d"}},
		{"grid overlap not rendered", `<grid columns="2 2"><div row=0 col=0 colspan=2>a</div><div row=0 col=1>x</div></grid>`, 4, 1,
			[]string{"a"}},
		{"grid child too large not rendered", `<grid columns="2"><div colspan=2>x</div>y</grid>`, 4, 1,
			[]string{"y"}},
		{"table with height scrolls", `<table height=2><tr><td>1<tr><td>2<tr><td>3</table>after`, 5, 10,
			[]string{"1", "2", "after"}},
		{"flex in bordered div", `<div style="border: single"><flex height=1><div>a</div><div>b</div></flex></div>`, 6, 5,
			[]string{"┌────┐", "│a b │", "└────┘"}},
		{"flex in list item", `<ul><li><flex height=1><div>a</div><div>b</div></flex></ul>`, 6, 5,
			[]string{"• a b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := layoutSize(t, tt.src, tt.width, tt.height).Snapshot()
			for len(got) > 0 && got[len(got)-1] == "" && len(got) > len(tt.want) {
				got = got[:len(got)-1]
			}
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestPaneScrolling(t *testing.T) {
	p := layoutSize(t, `<flex direction=column><div id=top size=2>1<br>2<br><a href=x>3</a><br>4</div><div>x</div></flex>`, 3, 3)
	if len(p.Panes) != 3 {
		t.Fatalf("%d panes, want 3 (root and two boxes)", len(p.Panes))
	}
	box := p.Panes[1]
	if !box.Scrollable() || box.MaxScroll() != 2 {
		t.Fatalf("box scrollable %v, max scroll %d; want true, 2", box.Scrollable(), box.MaxScroll())
	}
	link := p.Focusables[0]
	if link.Pane != box || link.Line != 2 {
		t.Fatalf("link in pane %p line %d, want box line 2", link.Pane, link.Line)
	}
	if box.Visible(2) {
		t.Error("line 3 visible before scrolling")
	}
	box.Reveal(2, 2)
	if box.Scroll != 1 || !box.Visible(2) {
		t.Errorf("after Reveal: scroll %d, visible %v", box.Scroll, box.Visible(2))
	}
	if got := strings.Join(p.Snapshot(), "|"); got != "2|3|x" {
		t.Errorf("snapshot %q, want %q", got, "2|3|x")
	}
	if loc := p.Anchors["top"]; loc.Pane != p.Root || loc.Line != 0 {
		t.Errorf("anchor top at %+v, want root line 0", loc)
	}
}

func TestRevealThroughParents(t *testing.T) {
	// A box below the viewport: revealing a line in it scrolls the page.
	p := layoutSize(t, `<p>1<p>2<p>3<flex height=2><div>a<br>b<br>c</div></flex>`, 5, 3)
	box := p.Panes[1]
	if box.Visible(2) {
		t.Fatal("c visible at start")
	}
	box.Reveal(2, 2)
	if !box.Visible(2) {
		t.Errorf("c not visible: page scroll %d, box scroll %d", p.Root.Scroll, box.Scroll)
	}
	box.ScrollTo(0)
	// The page cannot scroll past its end, so the box ends up as high as
	// the page can scroll.
	if p.Root.Scroll != min(box.Top, p.Root.MaxScroll()) || box.Scroll != 0 {
		t.Errorf("ScrollTo: page scroll %d (box top %d), box scroll %d", p.Root.Scroll, box.Top, box.Scroll)
	}
}

func TestAllocate(t *testing.T) {
	tests := []struct {
		total int
		sizes []size
		want  []int
	}{
		{10, []size{{cells: 3}, {shares: 1}, {shares: 1}}, []int{3, 4, 3}},
		{10, []size{{shares: 1}, {shares: 2}}, []int{4, 6}},
		{5, []size{{cells: 3}, {cells: 3}, {shares: 1}}, []int{3, 2, 0}},
		{0, []size{{shares: 1}}, []int{0}},
	}
	for _, tt := range tests {
		got := allocate(tt.total, tt.sizes)
		if fmt.Sprint(got) != fmt.Sprint(tt.want) {
			t.Errorf("allocate(%d, %v) = %v, want %v", tt.total, tt.sizes, got, tt.want)
		}
	}
}
