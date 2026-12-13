package browser

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestArrowsMoveFocus(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.tuiml": `<p><button id=b1>one</button> <a id=l href=x>link</a> <input type=checkbox id=c>
<p><input id=t value=ab> <select id=s><option>a<option>b</select>
<p><textarea id=ta rows=2></textarea> <button id=b2>two</button>`,
	})
	h.open("a.tuiml")
	h.expectFocus("b1")

	steps := []struct {
		key  tcell.Key
		want string
	}{
		{tcell.KeyUp, "b1"}, // nothing before it
		{tcell.KeyRight, "l"},
		{tcell.KeyDown, "c"},
		{tcell.KeyLeft, "l"},
		{tcell.KeyUp, "b1"},
		{tcell.KeyDown, "l"},
		{tcell.KeyDown, "c"},
		{tcell.KeyRight, "t"},
		// A text field keeps Left and Right, not Up and Down.
		{tcell.KeyLeft, "t"},
		{tcell.KeyLeft, "t"},
		{tcell.KeyRight, "t"},
		{0, "t"}, // check the cursor
		{tcell.KeyDown, "s"},
		{tcell.KeyUp, "t"},
		{tcell.KeyDown, "s"},
		{tcell.KeyRight, "ta"},
		// A textarea keeps all arrows; only Tab leaves it.
		{tcell.KeyDown, "ta"},
		{tcell.KeyRight, "ta"},
		{tcell.KeyUp, "ta"},
		{tcell.KeyLeft, "ta"},
		{tcell.KeyTab, "b2"},
		{tcell.KeyUp, "ta"},
	}
	for i, s := range steps {
		if s.key == 0 {
			// Left, Left, Right moved the cursor in the field.
			if c := h.control("t"); c.Value != "ab" || c.Cursor != 1 {
				t.Errorf("text field = %q, cursor %d; want \"ab\", 1", c.Value, c.Cursor)
			}
			continue
		}
		h.key(s.key, 0)
		if got := h.focusID(); got != s.want {
			t.Fatalf("step %d (%s): focus on #%s, want #%s", i, tcell.KeyNames[s.key], got, s.want)
		}
	}
}

func TestArrowsScrollToFocus(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.tuiml": "<a id=a href=x>a</a><pre>\n1\n2\n3\n4\n5\n6\n7\n8</pre><a id=b href=y>b</a>",
	})
	h.open("a.tuiml")
	scroll := func() int { return h.b.view.page().Root.Scroll }

	// Down scrolls a line at a time until the next element is on screen,
	// then focuses it.
	for i := 1; i <= 4; i++ {
		h.key(tcell.KeyDown, 0)
		if scroll() != i || h.focusID() != "a" {
			t.Fatalf("Down %d: scroll %d, focus #%s", i, scroll(), h.focusID())
		}
	}
	h.key(tcell.KeyDown, 0)
	if scroll() != 4 || h.focusID() != "b" {
		t.Fatalf("Down 5: scroll %d, focus #%s", scroll(), h.focusID())
	}

	// At the end, Down scrolls no further.
	h.key(tcell.KeyDown, 0)
	if scroll() != 4 || h.focusID() != "b" {
		t.Fatalf("Down 6: scroll %d, focus #%s", scroll(), h.focusID())
	}

	// Up works the same way back.
	for i := 3; i >= 0; i-- {
		h.key(tcell.KeyUp, 0)
		if scroll() != i || h.focusID() != "b" {
			t.Fatalf("Up to %d: scroll %d, focus #%s", i, scroll(), h.focusID())
		}
	}
	h.key(tcell.KeyUp, 0)
	if scroll() != 0 || h.focusID() != "a" {
		t.Fatalf("last Up: scroll %d, focus #%s", scroll(), h.focusID())
	}
}

func TestArrowsLeaveTables(t *testing.T) {
	page := func(mode string) string {
		return `<button id=b1>b1</button>
<table id=t selectable=` + mode + `><tr><td>a<td>b<tr><td>c<td>d</table>
<button id=b2>b2</button>`
	}
	tests := []struct {
		mode  string
		steps []tcell.Key
		want  []string // focus after each step; "t r,c" also checks the selection
	}{
		{"row",
			[]tcell.Key{tcell.KeyDown, tcell.KeyDown, tcell.KeyDown, tcell.KeyUp, tcell.KeyUp, tcell.KeyUp, tcell.KeyRight, tcell.KeyRight, tcell.KeyLeft},
			[]string{"t 0,0", "t 1,0", "b2", "t 1,0", "t 0,0", "b1", "t 0,0", "b2", "t 0,0"}},
		{"column",
			[]tcell.Key{tcell.KeyRight, tcell.KeyRight, tcell.KeyDown, tcell.KeyUp, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp},
			[]string{"t 0,0", "t 0,1", "b2", "t 0,1", "t 0,0", "b1", "t 0,0", "b1"}},
		{"cell",
			[]tcell.Key{tcell.KeyRight, tcell.KeyRight, tcell.KeyDown, tcell.KeyRight, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyDown, tcell.KeyDown, tcell.KeyDown},
			[]string{"t 0,0", "t 0,1", "t 1,1", "b2", "t 1,1", "t 1,0", "b1", "t 1,0", "b2", "b2"}},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			h := newHarness(t, map[string]string{"a.tuiml": page(tt.mode)})
			h.open("a.tuiml")
			h.expectFocus("b1")
			for i, k := range tt.steps {
				h.key(k, 0)
				got := h.focusID()
				if got == "t" {
					c := h.control("t")
					got = fmt.Sprintf("t %d,%d", c.Row, c.Col)
				}
				if got != tt.want[i] {
					t.Fatalf("step %d (%s): got %q, want %q", i, tcell.KeyNames[k], got, tt.want[i])
				}
			}
		})
	}
}

func TestGridForm(t *testing.T) {
	h := newHarness(t, map[string]string{
		"f.tuiml": `<form><grid columns="auto *">
<label for=a>Name</label> <input id=a size=6>
<label for=b>Long label</label> <input id=b size=6>
</grid></form><p><a id=l href=x>after</a>`,
	})
	h.open("f.tuiml")
	h.expectRow(1, "Name      [      ]")
	h.expectRow(2, "Long label[      ]")
	h.expectRow(3, "after")
	h.expectFocus("a")
	h.typeText("Zed")
	h.key(tcell.KeyDown, 0)
	h.expectFocus("b")
	h.expectRow(1, "Name      [Zed   ]")

	// Clicking a label focuses its input.
	h.click(0, 1)
	h.expectFocus("a")
}

func TestTableCellFocus(t *testing.T) {
	h := newHarness(t, map[string]string{
		"t.tuiml": `<title>T</title><table>
<tr><th>Name<th>Value
<tr><td><a id=a href=a.tuiml>alpha</a><td><input id=i>
<tr><td><a id=b href=b.tuiml>beta</a><td>2
</table>`,
		"a.tuiml": `<title>A</title>`,
		"b.tuiml": `<title>B</title>`,
	})
	h.open("t.tuiml")
	h.expectFocus("a")
	h.expectRow(3, "beta   2")
	// The focused link shows the focus, like outside a table.
	_, _, st, _ := h.screen.GetContent(0, 2)
	if _, _, attrs := st.Decompose(); attrs&tcell.AttrReverse == 0 {
		t.Error("the focused link in a cell is not highlighted")
	}

	// Tab reaches the input in a cell, which takes typing.
	h.key(tcell.KeyTab, 0)
	h.expectFocus("i")
	h.typeText("xy")
	if got := h.control("i").Value; got != "xy" {
		t.Errorf("input value %q, want %q", got, "xy")
	}

	// Down leaves the input for the next link; Enter follows it.
	h.key(tcell.KeyDown, 0)
	h.expectFocus("b")
	h.key(tcell.KeyEnter, 0)
	h.expectRow(0, "B")

	// Clicking a link in a cell follows it.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.click(0, 2)
	h.expectRow(0, "A")
}
