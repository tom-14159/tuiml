package browser

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/render"
)

// maxFrameDepth is how deeply iframes nest; the spec asks for at least 3.
const maxFrameDepth = 5

// frame is a document in the view: the top-level document, or the document
// embedded by an iframe (spec section 3.8). Each frame has its own control
// state, focus and dialogs.
type frame struct {
	doc    *document
	parent *frame
	node   *dom.Node    // iframe element in the parent's document; nil for the top
	pane   *render.Pane // the iframe's pane in the parent, set by layout
	depth  int          // 0 for the top

	// layers[0] is the page, the others are the open dialogs, topmost last.
	layers []*layer
	frames map[*dom.Node]*frame // embedded documents by iframe element

	width, height int // size the layers were laid out for
	seq           int // counts loads of the frame; only the latest one is shown

	// What to show once the page is laid out: a fragment to scroll to, or a
	// saved position to restore.
	pending *position
}

// layer is the page of a frame or one of its open dialogs.
type layer struct {
	dialog *dom.Node // nil for the page
	page   *render.Page
	focus  int       // index into page.Focusables, or -1
	back   *dom.Node // what had the focus when the dialog opened
	init   bool      // focus the initial element once laid out

	// Set by the last Draw: where the layer was drawn, and its panes,
	// parents before children.
	rect  render.Rect
	drawn []drawnPane
}

type position struct {
	fragment string
	scroll   int
	focus    int
	load     bool // the document was just loaded: open its open dialogs
}

type drawnPane struct {
	pane *render.Pane
	x, y int // screen position of the pane's first visible line
	area render.Rect
}

var blank = &url.URL{Scheme: "about", Opaque: "blank"}

func newFrame(doc *document, parent *frame, node *dom.Node, fragment string) *frame {
	f := &frame{doc: doc, parent: parent, node: node}
	if parent != nil {
		f.depth = parent.depth + 1
	}
	f.reset(doc, fragment)
	return f
}

// reset shows doc in the frame, closing its dialogs and dropping its
// embedded documents.
func (f *frame) reset(doc *document, fragment string) {
	f.doc = doc
	f.layers = []*layer{{focus: -1}}
	f.frames = map[*dom.Node]*frame{}
	f.width, f.height = 0, 0
	f.pending = &position{fragment: fragment, focus: -1, load: true}
}

// top returns the layer that gets input: the topmost dialog, or the page.
func (f *frame) top() *layer { return f.layers[len(f.layers)-1] }

// check returns an error if f must not embed the document at u: if that
// is the document of f or of a frame containing it, or if iframes would
// nest too deeply (spec section 3.8).
func (f *frame) check(u *url.URL) error {
	if f.depth+1 > maxFrameDepth {
		return fmt.Errorf("iframes nest more than %d deep", maxFrameDepth)
	}
	for a := f; a != nil; a = a.parent {
		if sameDocument(a.doc.url, u) {
			return errors.New("a document cannot embed itself")
		}
	}
	return nil
}

// sameDocument reports whether a and b differ at most in their fragments.
func sameDocument(a, b *url.URL) bool {
	x, y := *a, *b
	x.Fragment, x.RawFragment = "", ""
	y.Fragment, y.RawFragment = "", ""
	return x.String() == y.String()
}

// needsLayout reports whether a layer has not been laid out at the frame's
// size w × h.
func (f *frame) needsLayout(w, h int) bool {
	if f.width != w || f.height != h {
		return true
	}
	for _, l := range f.layers {
		if l.page == nil {
			return true
		}
	}
	return false
}

// link makes the frame's panes children of its iframe's pane, so that
// visibility and scrolling work across documents. Dialogs are centered on
// the iframe.
func (f *frame) link() {
	for _, l := range f.layers {
		if l.page == nil {
			continue
		}
		root := l.page.Root
		root.Parent = f.pane
		root.Top, root.Left = 0, 0
		if l.dialog != nil {
			root.Top, root.Left = (f.height-root.Height)/2, (f.width-root.Width)/2
		}
	}
}

// index returns the index of element n in the focus order of the layer, or
// -1 if it cannot have the focus there.
func (l *layer) index(n *dom.Node) int {
	if l.page == nil || n == nil {
		return -1
	}
	for i, f := range l.page.Focusables {
		if f.Node == n && f.Pane != nil {
			return i
		}
	}
	return -1
}

// focusedNode returns the element of the layer that has the focus, or nil.
func (l *layer) focusedNode() *dom.Node {
	if l.page == nil || l.focus < 0 || l.focus >= len(l.page.Focusables) {
		return nil
	}
	return l.page.Focusables[l.focus].Node
}

func (l *layer) visible(i int) bool {
	f := l.page.Focusables[i]
	if f.Pane == nil {
		return false
	}
	first, last := l.page.FocusLines(i)
	return f.Pane.Visible(first) || f.Pane.Visible(last)
}

// scrollToFocus scrolls as little as possible to show element i.
func (l *layer) scrollToFocus(i int) {
	if first, last := l.page.FocusLines(i); first >= 0 {
		l.page.Focusables[i].Pane.Reveal(first, last)
	}
}

// scrollToSelection scrolls to show element i; for a table, its selection.
func (l *layer) scrollToSelection(i int) {
	f := l.page.Focusables[i]
	if f.Pane != nil {
		first, last := -1, -1
		for n, ln := range f.Pane.Lines {
			for _, g := range ln.Glyphs {
				if g.Table == f.Node && g.Selected {
					if first < 0 {
						first = n
					}
					last = n
					break
				}
			}
		}
		if first >= 0 {
			if !f.Pane.Visible(first) || !f.Pane.Visible(last) {
				f.Pane.Reveal(first, last)
			}
			return
		}
	}
	if !l.visible(i) {
		l.scrollToFocus(i)
	}
}

// contentPane returns the pane that scrolls the layer's content: the page,
// or the content pane inside a dialog's frame.
func (l *layer) contentPane() *render.Pane {
	if l.dialog != nil {
		for _, p := range l.page.Panes {
			if p.Parent == l.page.Root {
				return p
			}
		}
	}
	return l.page.Root
}

// focusEntry is an element in the focus order of the view.
type focusEntry struct {
	f *frame
	i int // index into f.top().page.Focusables
}

// entries appends the focus order of frame f (spec section 9.1): the
// focusable elements of its top layer, with the focus order of each
// embedded document in place of its iframe.
func (f *frame) entries(out []focusEntry) []focusEntry {
	t := f.top()
	if t.page == nil {
		return out
	}
	for i, fc := range t.page.Focusables {
		if fc.Pane == nil {
			continue
		}
		if fc.Node.IsElement("iframe") {
			if c := f.frames[fc.Node]; c != nil {
				out = c.entries(out)
			}
			continue
		}
		out = append(out, focusEntry{f, i})
	}
	return out
}

// initialFocus returns the element of the top layer to focus first: the
// first element with autofocus if auto is set, else the first focusable
// element, or -1. An iframe counts if its document has something to focus.
func (f *frame) initialFocus(auto bool) int {
	t := f.top()
	first := -1
	for i, fc := range t.page.Focusables {
		if fc.Pane == nil {
			continue
		}
		if fc.Node.IsElement("iframe") {
			if c := f.frames[fc.Node]; c == nil || len(c.entries(nil)) == 0 {
				continue
			}
		}
		if !auto || fc.Node.HasAttr("autofocus") {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}
