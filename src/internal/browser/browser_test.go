package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tom-14159/tuiml/src/internal/form"
)

const width, height = 40, 8

type harness struct {
	t       *testing.T
	screen  tcell.SimulationScreen
	b       *Browser
	dir     string
	updates chan func() // what background loads report, in web mode
}

func newHarness(t *testing.T, files map[string]string) *harness {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(width, height)

	b := New(tview.NewApplication(), FileMode)
	b.Root().SetRect(0, 0, width, height)
	b.view.Focus(nil)
	return &harness{t: t, screen: screen, b: b, dir: dir}
}

func (h *harness) open(name string) {
	u, err := FileURL(filepath.Join(h.dir, name))
	if err != nil {
		h.t.Fatal(err)
	}
	h.b.Open(u)
	h.draw()
}

func (h *harness) draw() {
	h.screen.Clear()
	h.b.Root().Draw(h.screen)
}

func (h *harness) key(k tcell.Key, mod tcell.ModMask) {
	h.b.Root().InputHandler()(tcell.NewEventKey(k, 0, mod), func(tview.Primitive) {})
	h.draw()
}

// row returns the text on a screen row without trailing spaces.
func (h *harness) row(y int) string {
	var b strings.Builder
	for x := 0; x < width; x++ {
		r, _, _, _ := h.screen.GetContent(x, y)
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ")
}

func (h *harness) screenText() string {
	var rows []string
	for y := 0; y < height; y++ {
		rows = append(rows, h.row(y))
	}
	return strings.Join(rows, "\n")
}

func (h *harness) expectRow(y int, want string) {
	h.t.Helper()
	if got := strings.TrimSpace(h.row(y)); got != want {
		h.t.Errorf("row %d = %q, want %q\nscreen:\n%s", y, got, want, h.screenText())
	}
}

func (h *harness) expectStatus(want string) {
	h.t.Helper()
	if got := h.b.status.GetText(true); got != want {
		h.t.Errorf("status = %q, want %q", got, want)
	}
}

func TestNavigation(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.tuiml": `<title>Page A</title><p>Start <a href="b.tuiml#end">to B</a> <a href="missing.tuiml">broken</a>`,
		"b.tuiml": `<title>Page B</title><p>B top<p>1<p>2<p>3<p>4<p id=end>B end`,
	})
	h.open("a.tuiml")
	h.expectRow(0, "Page A")
	h.expectRow(1, "Start to B broken")
	h.expectStatus("file://" + filepath.ToSlash(filepath.Join(h.dir, "b.tuiml#end")))

	// The first link has the focus; Enter follows it and the page scrolls
	// to the fragment.
	h.key(tcell.KeyEnter, 0)
	h.expectRow(0, "Page B")
	if !strings.Contains(h.screenText(), "B end") || strings.Contains(h.screenText(), "B top") {
		t.Errorf("not scrolled to #end:\n%s", h.screenText())
	}

	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(0, "Page A")

	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectRow(0, "Error")
	if !strings.Contains(h.screenText(), "Cannot open page") {
		t.Errorf("no error page:\n%s", h.screenText())
	}

	// Back restores the focus on the second link.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectStatus("file://" + filepath.ToSlash(filepath.Join(h.dir, "missing.tuiml")))

	h.key(tcell.KeyRight, tcell.ModAlt)
	h.expectRow(0, "Error")
}

func TestScrolling(t *testing.T) {
	h := newHarness(t, map[string]string{
		"long.tuiml": `<pre>
1
2
3
4
5
6
7
8
9
</pre>`,
	})
	h.open("long.tuiml")
	h.expectRow(1, "1")
	h.key(tcell.KeyDown, 0)
	h.expectRow(1, "2")
	h.key(tcell.KeyEnd, 0)
	h.expectRow(height-2, "9")
	h.key(tcell.KeyHome, 0)
	h.expectRow(1, "1")
	// The page is 9 lines and the view 6: Page Down stops at the end.
	h.key(tcell.KeyPgDn, 0)
	h.expectRow(1, "4")
}

func TestFocusFollowsScroll(t *testing.T) {
	h := newHarness(t, map[string]string{
		"links.tuiml": `<a href=1>one</a><pre>



</pre><a href=2>two</a><pre>



</pre><a href=3>three</a>`,
	})
	h.open("links.tuiml")
	// Scroll the first link off screen; Tab then goes to the first link
	// on screen instead of the next one in order.
	h.key(tcell.KeyEnd, 0)
	h.key(tcell.KeyTab, 0)
	_, focus := h.b.view.position()
	if focus != 1 {
		t.Errorf("focus = %d, want 1\n%s", focus, h.screenText())
	}
	h.key(tcell.KeyTab, 0)
	if _, focus = h.b.view.position(); focus != 2 {
		t.Errorf("focus = %d, want 2", focus)
	}
	if !strings.Contains(h.screenText(), "three") {
		t.Errorf("focused link not visible:\n%s", h.screenText())
	}
}

func TestBoxes(t *testing.T) {
	h := newHarness(t, map[string]string{
		"app.tuiml": `<title>App</title>
<flex>
  <div id=menu size=10><a href=a.tuiml>one</a><br><a href=b.tuiml>two</a><br><a href=c.tuiml>three</a><br>
    <a href=d.tuiml>four</a><br><a href=e.tuiml>five</a><br><a href=f.tuiml>six</a><br><a href=g.tuiml>seven</a></div>
  <div id=main>1<br>2<br>3<br>4<br>5<br>6<br>7<br>8<br>9</div>
</flex>`,
		"g.tuiml": `<title>Seven</title>`,
	})
	h.open("app.tuiml")
	// The flex fills the 6-row view; both boxes scroll on their own.
	h.expectRow(1, "one       1")
	h.expectRow(6, "six       6")

	// Tabbing to the last link scrolls the menu box, not the page.
	for i := 0; i < 6; i++ {
		h.key(tcell.KeyTab, 0)
	}
	h.expectRow(6, "seven     6")
	h.expectRow(1, "two       1")
	if s := h.b.view.page().Root.Scroll; s != 0 {
		t.Errorf("page scrolled to %d", s)
	}

	// Arrow keys scroll the box that holds the focus.
	h.key(tcell.KeyHome, 0)
	h.expectRow(1, "one       1")

	// The mouse wheel scrolls the box under the pointer.
	wheel := tcell.NewEventMouse(12, 3, tcell.WheelDown, 0)
	h.b.view.MouseHandler()(tview.MouseScrollDown, wheel, func(tview.Primitive) {})
	h.draw()
	h.expectRow(1, "one       4")

	// Clicking a link in a box follows it.
	h.key(tcell.KeyEnd, 0)
	click := tcell.NewEventMouse(1, 6, tcell.Button1, 0)
	h.b.view.MouseHandler()(tview.MouseLeftClick, click, func(tview.Primitive) {})
	h.draw()
	h.expectRow(0, "Seven")
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.b.Root().InputHandler()(tcell.NewEventKey(tcell.KeyRune, r, 0), func(tview.Primitive) {})
	}
	h.draw()
}

func (h *harness) control(id string) *form.Control {
	h.t.Helper()
	for _, c := range h.b.doc.forms.Controls() {
		if v, _ := c.Node.Attr("id"); v == id {
			return c
		}
	}
	h.t.Fatalf("no control %q", id)
	return nil
}

func TestForms(t *testing.T) {
	h := newHarness(t, map[string]string{
		"form.tuiml": `<title>Form</title><form>
<label for=name>Name</label> <input id=name size=6 required autofocus><br>
<label><input id=ok type=checkbox> OK</label> <input id=r1 type=radio name=r checked><input id=r2 type=radio name=r><br>
<select id=sel><option>One<option>Two<option>Three</select> <button>Send</button> <button type=reset>Clear</button>
</form>`,
	})
	h.open("form.tuiml")
	h.expectRow(1, "Name [      ]")

	// Enter in a text field moves the focus on instead of sending the form.
	h.key(tcell.KeyEnter, 0)
	h.expectFocus("ok")
	h.key(tcell.KeyBacktab, 0)
	h.expectFocus("name")

	h.typeText("Hello world")
	h.expectRow(1, "Name [world ]")
	if x, y, visible := h.screen.GetCursor(); !visible || x != 11 || y != 1 {
		t.Errorf("cursor at %d,%d (visible %v), want 11,1", x, y, visible)
	}
	h.key(tcell.KeyHome, 0)
	h.key(tcell.KeyDelete, 0)
	h.expectRow(1, "Name [ello w]")
	if got := h.control("name").Value; got != "ello world" {
		t.Errorf("value %q", got)
	}

	// Space toggles the checkbox; clicking its label toggles it back.
	h.key(tcell.KeyTab, 0)
	h.typeText(" ")
	h.expectRow(2, "[x] OK (•)( )")
	click := tcell.NewEventMouse(5, 2, tcell.Button1, 0)
	h.b.view.MouseHandler()(tview.MouseLeftClick, click, func(tview.Primitive) {})
	h.draw()
	if h.control("ok").Checked {
		t.Error("clicking the label did not toggle the checkbox")
	}

	// Enter on a radio button checks it and unchecks the other.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	if !h.control("r2").Checked || h.control("r1").Checked {
		t.Error("radio group not updated")
	}

	// The select opens a list; Down and Enter choose an option.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	if !strings.Contains(h.screenText(), "│ Three") {
		t.Errorf("no option list:\n%s", h.screenText())
	}
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectRow(3, "[Three ▾] [ Send ] [ Clear ]")

	// Submitting does nothing in file mode.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectStatus("Form not sent: forms do nothing in file mode (1 value).")

	// Reset restores the initial values.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectRow(1, "Name [      ]")
	h.expectRow(3, "[One ▾] [ Send ] [ Clear ]")
	if !h.control("r1").Checked {
		t.Error("reset did not check r1")
	}

	// Submitting with the required field empty focuses it.
	h.key(tcell.KeyBacktab, 0)
	h.key(tcell.KeyEnter, 0)
	h.expectStatus("Please fill in this field.")
	h.expectFocus("name")
}

func TestTextarea(t *testing.T) {
	h := newHarness(t, map[string]string{
		"ta.tuiml": `<textarea rows=2 cols=6>ab</textarea>`,
	})
	h.open("ta.tuiml")
	h.typeText("c")
	h.key(tcell.KeyEnter, 0)
	h.typeText("de")
	h.key(tcell.KeyEnter, 0)
	h.typeText("f")
	h.expectRow(2, "│de    │")
	h.expectRow(3, "│f     │")
	h.key(tcell.KeyUp, 0)
	h.key(tcell.KeyUp, 0)
	h.expectRow(2, "│abc   │")
	if got := h.control("").Value; got != "abc\nde\nf" {
		t.Errorf("value %q", got)
	}
}

func TestTables(t *testing.T) {
	h := newHarness(t, map[string]string{
		"t.tuiml": `<title>Files</title>
<table selectable height=3 lines>
<tr><th>Name<th>Size
<tr href=a.tuiml><td>a<td>1
<tr href=b.tuiml><td>b<td>2
<tr href=c.tuiml><td>c<td>3
</table>`,
		"b.tuiml": `<title>B</title>`,
		"c.tuiml": `<title>C</title>`,
	})
	h.open("t.tuiml")
	h.expectRow(1, "Name │ Size")
	h.expectRow(3, "a    │ 1")

	h.key(tcell.KeyDown, 0)
	h.expectRow(3, "b    │ 2")
	h.key(tcell.KeyEnter, 0)
	h.expectRow(0, "B")

	// Going back shows the page as it was left, with its selection. The
	// wheel scrolls the table by three rows; the header stays.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(3, "b    │ 2")
	wheel := tcell.NewEventMouse(1, 3, tcell.WheelDown, 0)
	h.b.view.MouseHandler()(tview.MouseScrollDown, wheel, func(tview.Primitive) {})
	h.draw()
	h.expectRow(1, "Name │ Size")
	h.expectRow(3, "c    │ 3")

	// Clicking a row selects it; clicking it again follows its link.
	click := tcell.NewEventMouse(1, 3, tcell.Button1, 0)
	h.b.view.MouseHandler()(tview.MouseLeftClick, click, func(tview.Primitive) {})
	h.draw()
	h.expectRow(0, "Files")
	h.b.view.MouseHandler()(tview.MouseLeftClick, click, func(tview.Primitive) {})
	h.draw()
	h.expectRow(0, "C")
}
