package render

import (
	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// LayoutDialog lays out a dialog element (spec section 3.9) for a viewport
// of width × height cells. The root pane of the returned page is the
// dialog's frame, as large as the dialog; its content is a child pane that
// scrolls when it does not fit.
func LayoutDialog(doc *dom.Document, styles style.Styles, forms *form.State, n *dom.Node, width, height int) *Page {
	width, height = max(width, 1), max(height, 1)
	if forms == nil {
		forms = form.New(doc)
	}
	l := &layouter{doc: doc, styles: styles, forms: forms, height: height}
	st := styles.Of(n)
	fill := fillStyle(st)
	b := 0
	if st.Border != style.BorderNone {
		b = 1
	}
	frameW := 2*b + st.Padding[1] + st.Padding[3]
	frameH := 2*b + st.Padding[0] + st.Padding[2]

	w := min(max(intAttr(n, "width", min(60, width-4)), frameW+1), width)
	iw := max(w-frameW, 1)
	content, _ := l.contents(n, iw)
	h := min(max(intAttr(n, "height", min(len(content)+frameH, height-2)), frameH+1), height)
	ih := h - frameH

	lines := l.box(n, st, paneLines(content, iw, ih, fill), w)
	root := &Pane{Lines: lines, Background: fill, Width: w, Height: h}
	page := &Page{Root: root, Focusables: l.focusables, Anchors: map[string]Location{}}
	for i := range page.Focusables {
		page.Focusables[i].Line = -1
	}
	page.index(root, nil)
	page.resolveLabels(doc, forms)
	return page
}
