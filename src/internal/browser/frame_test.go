package browser

import (
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (h *harness) click(x, y int) {
	h.b.view.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(x, y, tcell.Button1, 0), func(tview.Primitive) {})
	h.draw()
}

func TestIframes(t *testing.T) {
	h := newHarness(t, map[string]string{
		"outer.tuiml": `<title>Outer</title><a id=o1 href="#x">one</a>
<iframe src="inner.tuiml" height=2></iframe>
<a id=o2 href="#y">two</a>`,
		"inner.tuiml": `<title>Inner</title><a id=i1 href="next.tuiml">in1</a> <a id=i2 href="inner.tuiml" target=_top>top</a>`,
		"next.tuiml":  `<p>Next <a id=n1 href="inner.tuiml">back</a>`,
	})
	h.open("outer.tuiml")
	h.expectRow(1, "one")
	h.expectRow(2, "in1 top")
	h.expectRow(4, "two")
	h.expectFocus("o1")

	// The focusable elements of the embedded document take the place of
	// the iframe in the focus order.
	h.key(tcell.KeyTab, 0)
	h.expectFocus("i1")
	h.expectStatus("file://" + filepath.ToSlash(filepath.Join(h.dir, "next.tuiml")))
	h.key(tcell.KeyTab, 0)
	h.expectFocus("i2")
	h.key(tcell.KeyTab, 0)
	h.expectFocus("o2")
	h.key(tcell.KeyBacktab, 0)
	h.key(tcell.KeyBacktab, 0)
	h.expectFocus("i1")

	// A link navigates its iframe, without a history entry; the focus
	// stays in the iframe.
	h.key(tcell.KeyEnter, 0)
	h.expectRow(0, "Outer")
	h.expectRow(2, "Next back")
	h.expectFocus("n1")
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(2, "Next back")

	// Clicking works inside iframes too.
	h.click(5, 2)
	h.expectRow(2, "in1 top")
	h.expectFocus("i1")

	// target=_top navigates the top-level document.
	h.click(4, 2)
	h.expectRow(0, "Inner")
	h.expectRow(1, "in1 top")
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(0, "Outer")
	h.expectRow(2, "in1 top")
}

func TestIframeErrors(t *testing.T) {
	h := newHarness(t, map[string]string{
		"self.tuiml": `<p>Self<iframe src="self.tuiml#a" height=2></iframe><iframe src="missing.tuiml" height=1></iframe>`,
	})
	h.open("self.tuiml")
	h.expectRow(1, "Self")
	h.expectRow(3, "Cannot open page")
	h.expectRow(5, "Cannot open page")
}

func TestIframeDialogs(t *testing.T) {
	h := newHarness(t, map[string]string{
		"outer.tuiml": `<title>Outer</title><a id=o1 href="#x">one</a>
<iframe src="inner.tuiml" height=4></iframe>
<a id=o2 href="#y">two</a>`,
		"inner.tuiml": `<button id=opener onclick="open(#d)">dlg</button>
<dialog id=d width=9><button id=x onclick="close()">x</button></dialog>`,
	})
	h.open("outer.tuiml")
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectDialogs("d")
	h.expectFocus("x")
	h.expectRow(2, "[ dlg ]        ╭───────╮")

	// The dialog blocks only its iframe.
	h.key(tcell.KeyTab, 0)
	h.expectFocus("o2")
	h.key(tcell.KeyEscape, 0)
	h.key(tcell.KeyBacktab, 0)
	h.expectFocus("x")
	h.key(tcell.KeyEscape, 0)
	h.expectFocus("opener")
	h.expectRow(2, "[ dlg ]")
}

func TestIframeScrolling(t *testing.T) {
	h := newHarness(t, map[string]string{
		"outer.tuiml": `<a id=o1 href="#x">one</a><pre>
1
2
3
4</pre><iframe src="inner.tuiml" height=3></iframe>`,
		"inner.tuiml": `<pre>a
b</pre><a id=i1 href="#z">in</a><pre>c
d
e</pre>`,
	})
	h.open("outer.tuiml")
	h.expectFocus("o1")

	// Focusing an element of the embedded document scrolls the outer page
	// to show it.
	h.key(tcell.KeyTab, 0)
	h.expectFocus("i1")
	if s := h.b.view.page().Root.Scroll; s != 2 {
		t.Errorf("outer scroll = %d, want 2\n%s", s, h.screenText())
	}
	h.expectRow(6, "in")

	// Scrolling keys scroll the innermost scrollable pane around the
	// focus: the embedded page.
	h.key(tcell.KeyDown, 0)
	h.expectRow(4, "b")
	h.expectRow(5, "in")
	h.expectRow(6, "c")
}
