package browser

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (h *harness) runeKey(r rune, mod tcell.ModMask) {
	h.b.Root().InputHandler()(tcell.NewEventKey(tcell.KeyRune, r, mod), func(tview.Primitive) {})
	h.draw()
}

// focusID returns the id of the focused element.
func (h *harness) focusID() string {
	id := ""
	if n := h.b.view.focusedNode(); n != nil {
		id, _ = n.Attr("id")
	}
	return id
}

// expectFocus checks the id of the focused element.
func (h *harness) expectFocus(want string) {
	h.t.Helper()
	if got := h.focusID(); got != want {
		h.t.Errorf("focus on #%s, want #%s\nscreen:\n%s", got, want, h.screenText())
	}
}

// openDialogs returns the ids of the open dialogs, bottom to top.
func (h *harness) openDialogs() string {
	var ids []string
	for _, l := range h.dialogFrame().layers[1:] {
		id, _ := l.dialog.Attr("id")
		ids = append(ids, id)
	}
	return strings.Join(ids, " ")
}

func (h *harness) expectDialogs(want string) {
	h.t.Helper()
	if got := h.openDialogs(); got != want {
		h.t.Errorf("open dialogs %q, want %q\nscreen:\n%s", got, want, h.screenText())
	}
}

const dialogPage = `<title>D</title>
<p><button id=opener onclick="open(#dlg)">Open</button>
<a id=link href="other.tuiml">other</a>
<button id=bad onclick="open(#link); bogus(); focus(#nowhere)">Bad</button>
<dialog id=dlg title="Hi" width=20>
<p>Name <input id=name>
<p><button id=ok onclick="close()">OK</button>
<button id=more onclick="open(#second); focus(#yes)">More</button>
</dialog>
<dialog id=second persistent width=16>
<p><button id=no onclick="close()">No</button> <button id=yes onclick="close(#dlg); close()">Yes</button>
</dialog>
`

func TestDialogs(t *testing.T) {
	h := newHarness(t, map[string]string{"d.tuiml": dialogPage})
	h.open("d.tuiml")
	h.expectDialogs("")
	h.expectFocus("opener")

	// Opening focuses the first focusable element of the dialog, which is
	// drawn centered over the page.
	h.key(tcell.KeyEnter, 0)
	h.expectDialogs("dlg")
	h.expectFocus("name")
	h.expectRow(2, "╭─Hi───────────────╮")
	h.typeText("ab")
	if got := h.control("name").Value; got != "ab" {
		t.Errorf("name = %q", got)
	}

	// The focus stays in the dialog.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.expectFocus("more")

	// A persistent dialog on top; focus(#yes) after open focuses inside it.
	h.key(tcell.KeyEnter, 0)
	h.expectDialogs("dlg second")
	h.expectFocus("yes")
	h.key(tcell.KeyEscape, 0)
	h.expectDialogs("dlg second")

	// close() closes the dialog the button is in; focus goes back.
	h.key(tcell.KeyBacktab, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectDialogs("dlg")
	h.expectFocus("more")

	// Escape closes the topmost dialog and focus returns to the opener.
	h.key(tcell.KeyEscape, 0)
	h.expectDialogs("")
	h.expectFocus("opener")
	if strings.Contains(h.screenText(), "Hi") {
		t.Errorf("dialog still drawn:\n%s", h.screenText())
	}

	// Closing a lower dialog keeps the focus in the topmost one; closing
	// the last one returns to the page.
	h.key(tcell.KeyEnter, 0)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.key(tcell.KeyEnter, 0) // Yes: close(#dlg); close()
	h.expectDialogs("")
	h.expectFocus("opener")

	// Invalid actions are reported and skipped.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.expectFocus("bad")
	h.key(tcell.KeyEnter, 0)
	h.expectDialogs("")
	h.expectStatus(`action "bogus()" ignored: unknown action "bogus"; ` +
		`action open(#link) ignored: #link is not a dialog; ` +
		`action focus(#nowhere) ignored: no element with id "nowhere"`)
}

func TestDialogOpenAtLoad(t *testing.T) {
	h := newHarness(t, map[string]string{
		"d.tuiml": `<p><a id=a href="#x">a</a>
<dialog id=one open><button id=b1>One</button></dialog>
<dialog id=two open><button id=b2>Two</button> <button id=b3 autofocus onclick="close()">Close</button></dialog>`,
	})
	h.open("d.tuiml")
	h.expectDialogs("one two")
	h.expectFocus("b3")

	// Input goes to the topmost dialog only: a click on the page does
	// nothing.
	h.b.view.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(0, 1, tcell.Button1, 0), func(tview.Primitive) {})
	h.expectDialogs("one two")

	h.key(tcell.KeyEnter, 0)
	h.expectDialogs("one")
	h.expectFocus("b1")
	h.key(tcell.KeyEscape, 0)
	h.expectDialogs("")
	h.expectFocus("a")

	// Reloading opens them again.
	h.key(tcell.KeyF5, 0)
	h.expectDialogs("one two")
}

func TestAccessKeys(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.tuiml": `<title>A</title><p><a href="b.tuiml" accesskey="Alt+b">B</a>
<p><label accesskey="n" for=name>Name</label> <input id=name>
<p><input type=checkbox id=cb accesskey="c"> <button id=dlg accesskey=F2 onclick="open(#d)">Dialog</button>
<dialog id=d><button id=in accesskey="Alt+b">In</button> <button id=x>X</button></dialog>`,
		"b.tuiml": `<title>B</title>`,
	})
	h.open("a.tuiml")

	// A checkbox is focused and toggled.
	h.runeKey('c', 0)
	h.expectFocus("cb")
	if !h.control("cb").Checked {
		t.Error("checkbox not checked")
	}

	// A label focuses its control. Then plain characters are typed.
	h.runeKey('n', 0)
	h.expectFocus("name")
	h.runeKey('c', 0)
	h.expectFocus("name")
	if got := h.control("name").Value; got != "c" || !h.control("cb").Checked {
		t.Errorf("name = %q, checked = %v", got, h.control("cb").Checked)
	}

	// Only the access keys of the topmost dialog work.
	h.key(tcell.KeyF2, 0)
	h.expectDialogs("d")
	h.key(tcell.KeyTab, 0)
	h.expectFocus("x")
	h.runeKey('b', tcell.ModAlt)
	h.expectFocus("in")
	h.runeKey('c', 0)
	h.expectFocus("in")
	h.expectRow(0, "A")

	// After closing it, Alt+b follows the link.
	h.key(tcell.KeyEscape, 0)
	h.expectFocus("dlg")
	h.runeKey('b', tcell.ModAlt)
	h.expectRow(0, "B")
}

// dialogFrame returns the innermost frame with an open dialog, or the top
// frame.
func (h *harness) dialogFrame() *frame {
	var found *frame
	var walk func(f *frame)
	walk = func(f *frame) {
		if len(f.layers) > 1 {
			found = f
		}
		for _, c := range f.frames {
			walk(c)
		}
	}
	walk(h.b.view.root)
	if found == nil {
		return h.b.view.root
	}
	return found
}

func TestQuitAction(t *testing.T) {
	h := newHarness(t, map[string]string{
		"q.tuiml": `<title>Q</title><p><a id=q href="other.tuiml" onclick="quit(); open(#d)">quit</a>
<button id=bad onclick="quit(#x)">bad</button>
<dialog id=d>d</dialog>`,
	})
	quits := 0
	h.b.quit = func() { quits++ }
	h.open("q.tuiml")

	// quit() stops the browser; neither later actions nor the default
	// action run.
	h.key(tcell.KeyEnter, 0)
	if quits != 1 {
		t.Errorf("quit called %d times, want 1", quits)
	}
	h.expectRow(0, "Q")
	h.expectDialogs("")

	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	if quits != 1 {
		t.Errorf("quit(#x) quit the browser")
	}
	h.expectStatus(`action "quit(#x)" ignored: quit takes no target`)

	// Ctrl+Q uses the same function.
	h.key(tcell.KeyCtrlQ, 0)
	if quits != 2 {
		t.Errorf("Ctrl+Q: quit called %d times, want 2", quits)
	}
}
