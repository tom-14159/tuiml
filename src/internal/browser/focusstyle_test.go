package browser

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// colorAt returns the foreground color drawn at x, y.
func (h *harness) colorAt(x, y int) tcell.Color {
	_, _, st, _ := h.screen.GetContent(x, y)
	fg, _, _ := st.Decompose()
	return fg
}

func TestFocusStyles(t *testing.T) {
	h := newHarness(t, map[string]string{
		"a.tuiml": `<style>.panel:focus-within { border: single; } a:focus { color: red; }</style>
<a id=o href=x>out</a>
<div class=panel><a id=i href=y>in</a></div>`,
	})
	h.open("a.tuiml")
	h.expectFocus("o")
	h.expectRow(1, "out")
	h.expectRow(2, "in")
	if c := h.colorAt(0, 1); c != tcell.ColorMaroon {
		t.Errorf("focused link color %v, want red", c)
	}

	// Moving the focus into the panel gives it a border, and the layout
	// changes.
	h.key(tcell.KeyTab, 0)
	h.expectFocus("i")
	h.expectRow(2, "┌"+strings.Repeat("─", width-2)+"┐")
	h.expectRow(3, "│in"+strings.Repeat(" ", width-4)+"│")
	if c := h.colorAt(0, 1); c == tcell.ColorMaroon {
		t.Error("link that lost the focus is still red")
	}
	if c := h.colorAt(1, 3); c != tcell.ColorMaroon {
		t.Errorf("focused link color %v, want red", c)
	}

	h.key(tcell.KeyBacktab, 0)
	h.expectRow(2, "in")
}

func TestFocusStylesInIframes(t *testing.T) {
	h := newHarness(t, map[string]string{
		"outer.tuiml": `<style>iframe:focus { border: double; }</style><a id=o href=x>o</a>
<iframe src="inner.tuiml" height=1></iframe>`,
		"inner.tuiml": `<style>a:focus { color: green; }</style><a id=i href=y>i</a>`,
	})
	h.open("outer.tuiml")
	h.expectRow(2, "i")
	if c := h.colorAt(0, 2); c == tcell.ColorGreen {
		t.Error("link in an iframe without the focus matches :focus")
	}

	// An iframe has the focus while the focus is in its document.
	h.key(tcell.KeyTab, 0)
	h.expectFocus("i")
	h.expectRow(2, "╔"+strings.Repeat("═", width-2)+"╗")
	h.expectRow(3, "║i"+strings.Repeat(" ", width-3)+"║")
	if c := h.colorAt(1, 3); c != tcell.ColorGreen {
		t.Errorf("focused link in iframe color %v, want green", c)
	}

	h.key(tcell.KeyBacktab, 0)
	h.expectRow(2, "i")
	if c := h.colorAt(0, 2); c == tcell.ColorGreen {
		t.Error("link still green after the focus left the iframe")
	}
}
