package render

import (
	"strings"
	"testing"

	"github.com/tom-14159/tuiml/src/internal/parser"
	"github.com/tom-14159/tuiml/src/internal/style"
)

func TestLayoutDialog(t *testing.T) {
	doc, _ := parser.Parse([]byte(`<p>page <a href=x>link</a>
<dialog id=d title="Sure?" width=16><p>Really delete?<p><button>No</button> <button>Yes</button></dialog>`))
	styles := style.Compute(doc)
	main := Layout(doc, styles, nil, 40, 10)
	if len(main.Focusables) != 1 {
		t.Errorf("page has %d focusables, want 1 (dialog content is not in the page)", len(main.Focusables))
	}
	p := LayoutDialog(doc, styles, nil, doc.ByID("d"), 40, 10)
	want := []string{
		"╭─Sure?────────╮",
		"│ Really       │",
		"│ delete?      │",
		"│              │",
		"│ [ No ]       │",
		"│ [ Yes ]      │",
		"╰──────────────╯",
	}
	if got := p.Snapshot(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(p.Focusables) != 2 || p.Root.Width != 16 || p.Root.Height != 7 {
		t.Errorf("%d focusables, size %d×%d", len(p.Focusables), p.Root.Width, p.Root.Height)
	}

	// A dialog taller than the viewport is cut to it and its content scrolls.
	p = LayoutDialog(doc, styles, nil, doc.ByID("d"), 40, 5)
	if p.Root.Height != 3 || !p.Root.Children[0].Scrollable() {
		t.Errorf("height %d, content scrollable %v", p.Root.Height, p.Root.Children[0].Scrollable())
	}
}
