package browser

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/render"
)

// pageView shows a laid-out document and lets the user scroll it, move the
// focus between links and controls, and use the controls. The page and each
// box in it scroll vertically. Embedded documents are drawn in their
// iframes, and open dialogs on top of their document; only the topmost
// dialog of a document gets input.
//
// The focus is a path: each frame's top layer has a focused element, and
// when that is an iframe, the focus continues in the embedded document.
type pageView struct {
	*tview.Box

	root   *frame // nil before the first document
	dirty  bool   // the form state changed; lay out again before drawing
	reveal bool   // scroll to the focused element at the next draw

	// Set by the last Draw: the screen position of the first cell of the
	// focused element.
	focusX, focusY int

	popup *popup // open select list, if any

	// Called when the user activates a link or submits a form, when the
	// focus moves (with nil when nothing has the focus), and with problems
	// the user should know about, such as invalid actions.
	onFollow  func(f *frame, link *dom.Node)
	onSubmit  func(f *frame, form, submitter *dom.Node)
	onFocus   func(f *frame, n *dom.Node)
	onMessage func(text string)
	onQuit    func() // called by the quit() action
	// onLoad loads a document into an embedded frame, at once or later.
	onLoad func(f *frame, req request)
}

// popup is the open option list of a select.
type popup struct {
	ctrl  *form.Control
	index int // highlighted option
	top   int // first option shown
	area  render.Rect
}

func newPageView() *pageView {
	return &pageView{Box: tview.NewBox()}
}

// setDocument shows doc. If fragment is not empty the view scrolls to the
// element with that id; otherwise it shows the top of the page. Dialogs
// with the open attribute open.
func (v *pageView) setDocument(doc *document, fragment string) {
	v.root = newFrame(doc, nil, nil, fragment)
	v.popup = nil
}

// restore shows the top document at a saved scroll offset and focus, and
// closes its dialogs.
func (v *pageView) restore(scroll, focus int) {
	p := v.root.pending
	load := p != nil && p.load
	v.root.pending = &position{scroll: scroll, focus: focus, load: load}
}

// showFragment scrolls to the element with the given id in frame f, and
// closes the frame's dialogs.
func (v *pageView) showFragment(f *frame, fragment string) {
	f.pending = &position{fragment: fragment, focus: -1}
}

// navigate loads the document asked for in the embedded frame f.
// Navigations inside an iframe are not added to the history (spec section
// 3.8).
func (v *pageView) navigate(f *frame, req request) {
	if !req.post && req.url.Fragment != "" && sameDocument(f.doc.url, req.url) {
		v.showFragment(f, req.url.Fragment)
		return
	}
	v.popup = nil
	v.load(f.parent, f, req)
}

// load loads the document asked for into frame c, embedded in frame f,
// unless f must not embed it.
func (v *pageView) load(f, c *frame, req request) {
	if err := f.check(req.url); err != nil {
		c.seq++
		c.reset(newDocument(withoutFragment(req.url), errorPage(req.url, err)), "")
		return
	}
	if v.onLoad != nil {
		v.onLoad(c, req)
	}
}

// child returns the frame of iframe element n of frame f, loading its
// document the first time.
func (v *pageView) child(f *frame, n *dom.Node) *frame {
	if c, ok := f.frames[n]; ok {
		return c
	}
	c := newFrame(newDocument(blank, nil), f, n, "")
	f.frames[n] = c
	src, _ := n.Attr("src")
	if strings.TrimSpace(src) == "" {
		return c
	}
	u, err := resolve(f.doc.url, src)
	if err != nil {
		u = &url.URL{Opaque: src}
		c.reset(newDocument(u, errorPage(u, fmt.Errorf("invalid URL: %w", err))), "")
		return c
	}
	v.load(f, c, get(u))
	return c
}

// position returns the scroll offset of the top document and its focus.
func (v *pageView) position() (scroll, focus int) {
	if v.root == nil {
		return 0, -1
	}
	main := v.root.layers[0]
	if main.page == nil {
		if p := v.root.pending; p != nil {
			return p.scroll, p.focus
		}
		return 0, -1
	}
	return main.page.Root.Scroll, main.focus
}

// page returns the laid-out top document, or nil before the first draw.
func (v *pageView) page() *render.Page {
	if v.root == nil {
		return nil
	}
	return v.root.layers[0].page
}

// focusNode focuses element n of frame f, if it can have the focus, and
// scrolls to it.
func (v *pageView) focusNode(f *frame, n *dom.Node) {
	if i := f.top().index(n); i >= 0 {
		v.setFocus(f, i)
		v.reveal = true
	}
}

// focusFrame returns the frame that has the focus: the end of the focus
// path.
func (v *pageView) focusFrame() *frame {
	f := v.root
	for {
		n := f.top().focusedNode()
		if n == nil || !n.IsElement("iframe") || f.frames[n] == nil {
			return f
		}
		f = f.frames[n]
	}
}

// focused returns the frame that has the focus and the element in it that
// has the focus, or nil.
func (v *pageView) focused() (*frame, *dom.Node) {
	f := v.focusFrame()
	return f, f.top().focusedNode()
}

// focusedNode returns the element that has the focus, or nil.
func (v *pageView) focusedNode() *dom.Node {
	_, n := v.focused()
	return n
}

// focusedControl returns the control that has the focus, or nil.
func (v *pageView) focusedControl() *form.Control {
	f, n := v.focused()
	if n == nil {
		return nil
	}
	return f.doc.forms.Control(n)
}

// setFocus focuses element i of frame f's top layer, or nothing in f if i
// is -1, and moves the focus path to f.
func (v *pageView) setFocus(f *frame, i int) {
	for c := f; c.parent != nil; c = c.parent {
		pt := c.parent.top()
		if j := pt.index(c.node); j >= 0 {
			pt.focus = j
		}
	}
	v.localFocus(f, i)
}

// localFocus focuses element i of frame f's top layer, without moving the
// focus path to f.
func (v *pageView) localFocus(f *frame, i int) {
	t := f.top()
	if i != t.focus && i >= 0 {
		if c := f.doc.forms.Control(t.page.Focusables[i].Node); c != nil && c.Editable() {
			c.MoveToEnd()
			v.dirty = true
		}
	}
	t.focus = i
	if v.onFocus == nil {
		return
	}
	// Report the change if f is on the focus path.
	for c := v.root; ; {
		if c == f {
			v.onFocus(v.focused())
			return
		}
		n := c.top().focusedNode()
		if n == nil || c.frames[n] == nil {
			return
		}
		c = c.frames[n]
	}
}

// Draw draws the documents and their open dialogs.
func (v *pageView) Draw(screen tcell.Screen) {
	v.DrawForSubclass(screen, v)
	x, y, w, h := v.GetInnerRect()
	if v.root == nil || w <= 0 || h <= 0 {
		return
	}
	v.restyle()
	v.layoutFrame(v.root, w, h)
	if v.restyle() || v.dirty {
		// Layout moved the focus, or focusing a text control moved its
		// cursor.
		v.layoutFrame(v.root, w, h)
	}
	if v.reveal {
		v.reveal = false
		if f := v.focusFrame(); f.top().focus >= 0 {
			f.top().scrollToSelection(f.top().focus)
		}
	}

	v.focusX, v.focusY = -1, -1
	cursor := [2]int{-1, -1}
	view := render.Rect{X: x, Y: y, W: w, H: h}
	v.drawFrame(screen, v.root, x, y, view, v.focusFrame(), false, &cursor)

	if v.popup != nil {
		v.drawPopup(screen, view)
	}
	if cursor[0] >= 0 && v.popup == nil && v.HasFocus() {
		screen.ShowCursor(cursor[0], cursor[1])
	} else {
		screen.HideCursor()
	}
}

// restyle computes the styles of the documents whose styles depend on the
// focus again, if it moved (spec section 6.3). In each document the focus
// is on the element on the focus path, which is an iframe if the focus is
// in its document; documents off the path have no focus. It reports
// whether any styles changed; then everything is laid out again.
func (v *pageView) restyle() bool {
	path := map[*frame]*dom.Node{}
	for f := v.root; f != nil; {
		n := f.top().focusedNode()
		path[f] = n
		f = f.frames[n]
	}
	changed := false
	var walk func(f *frame)
	walk = func(f *frame) {
		d := f.doc
		if focus := path[f]; d.cascade.Dynamic() && focus != d.focus {
			d.styles, d.focus = d.cascade.Compute(d.dom, focus), focus
			changed = true
		}
		for _, c := range f.frames {
			walk(c)
		}
	}
	walk(v.root)
	if changed {
		v.dirty, v.reveal = true, true
	}
	return changed
}

// layoutFrame lays out frame f for w × h cells if needed, and the frames
// embedded in it, and then applies its pending position. With force, it
// lays out everything again.
func (v *pageView) layoutFrame(f *frame, w, h int) {
	force := v.dirty
	if f == v.root {
		v.dirty = false
	}
	v.layoutTree(f, w, h, force)
}

func (v *pageView) layoutTree(f *frame, w, h int, force bool) {
	if force || f.needsLayout(w, h) {
		f.width, f.height = w, h
		for _, l := range f.layers {
			v.layout(f, l)
		}
	}
	v.layoutChildren(f, force)
	if f.pending != nil {
		v.applyPending(f)
		v.layoutChildren(f, force) // dialogs may have opened
	}
}

func (v *pageView) layoutChildren(f *frame, force bool) {
	for _, l := range f.layers {
		if l.page == nil {
			continue
		}
		for _, p := range l.page.Panes {
			if p.Frame == nil {
				continue
			}
			c := v.child(f, p.Frame)
			c.pane = p
			v.layoutTree(c, p.Width, p.Height, force)
			c.link()
		}
	}
}

// layout lays out one layer of frame f, keeping the scroll offsets of its
// panes. A newly opened dialog gets its initial focus.
func (v *pageView) layout(f *frame, l *layer) {
	old := l.page
	d := f.doc
	if l.dialog == nil {
		l.page = render.Layout(d.dom, d.styles, d.forms, f.width, f.height)
	} else {
		l.page = render.LayoutDialog(d.dom, d.styles, d.forms, l.dialog, f.width, f.height)
	}
	if l.focus >= len(l.page.Focusables) {
		l.focus = -1
	}
	if old != nil && len(old.Panes) == len(l.page.Panes) {
		for i, p := range l.page.Panes {
			p.SetScroll(old.Panes[i].Scroll)
		}
	}
	if l.init {
		l.init = false
		if l == f.top() {
			v.layoutChildren(f, false) // iframes in the dialog
			v.localFocus(f, f.initialFocus(true))
		}
	}
}

// changed records that the form state changed.
func (v *pageView) changed() {
	v.dirty, v.reveal = true, true
}

// applyPending scrolls and focuses as requested by setDocument, restore or
// showFragment (spec section 9.1), after closing all dialogs of the frame.
// A document that was just loaded then opens its dialogs that have the
// open attribute (spec section 3.9).
func (v *pageView) applyPending(f *frame) {
	p := f.pending
	f.pending = nil
	f.layers = f.layers[:1]
	v.popup = nil
	main := f.layers[0]
	if p.fragment == "" {
		main.page.Root.SetScroll(p.scroll)
		if p.focus >= 0 && p.focus < len(main.page.Focusables) {
			v.localFocus(f, p.focus)
			if !main.visible(p.focus) {
				main.scrollToFocus(p.focus)
			}
		} else {
			v.localFocus(f, f.initialFocus(true))
		}
	} else {
		if loc, ok := main.page.Anchors[p.fragment]; ok {
			loc.Pane.ScrollTo(loc.Line)
		}
		if i := main.index(f.doc.dom.ByID(p.fragment)); i >= 0 {
			v.localFocus(f, i)
		} else if main.focus < 0 {
			v.localFocus(f, f.initialFocus(true))
		}
	}
	if p.load {
		for _, d := range openDialogs(f.doc.dom) {
			v.openDialog(f, d)
		}
	}
}

// openDialogs returns the dialogs with the open attribute, in document order.
func openDialogs(doc *dom.Document) []*dom.Node {
	var dialogs []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		for _, c := range n.Children {
			if c.IsElement("dialog") && c.HasAttr("open") && !c.HasAttr("hidden") {
				dialogs = append(dialogs, c)
			}
			walk(c)
		}
	}
	if doc.Root != nil {
		walk(doc.Root)
	}
	return dialogs
}

// drawFrame draws the layers of frame f with the top-left corner at x, y,
// and inside each layer the frames embedded in it. Only the focused
// element of the focused frame is highlighted. Layers under a dialog are
// dimmed.
func (v *pageView) drawFrame(screen tcell.Screen, f *frame, x, y int, clip render.Rect, focused *frame, dimAll bool, cursor *[2]int) {
	t := f.top()
	for _, l := range f.layers {
		l.rect = render.Rect{X: x, Y: y, W: f.width, H: f.height}
		if l.dialog != nil {
			pw, ph := l.page.Root.Width, l.page.Root.Height
			l.rect = render.Rect{X: x + (f.width-pw)/2, Y: y + (f.height-ph)/2, W: pw, H: ph}
		}
		focus := 0
		if f == focused && l == t {
			focus = l.focus + 1
		}
		dim := dimAll || l != t
		var frames []drawnPane
		l.drawn = l.drawn[:0]
		l.page.Root.Draw(l.rect.X, l.rect.Y, clip,
			func(cx, cy int, g render.Glyph) {
				st := g.Style
				switch {
				case dim:
					st = st.Dim(true)
				case selection(l.page, g):
					// A table shows its selection, not the focus.
					if g.Selected && focus > 0 && g.Focus == focus {
						st = st.Reverse(true)
					} else if g.Selected {
						st = st.Underline(true)
					}
				case focus > 0 && g.Focus == focus:
					if v.focusX < 0 {
						v.focusX, v.focusY = cx, cy
					}
					if g.Field {
						st = st.Underline(true)
						if g.Cursor {
							cursor[0], cursor[1] = cx, cy
						}
					} else {
						st = st.Reverse(true)
					}
				}
				screen.SetContent(cx, cy, g.R, g.Comb, st)
			},
			func(p *render.Pane, px, py int, area render.Rect) {
				d := drawnPane{p, px, py, area}
				l.drawn = append(l.drawn, d)
				if p.Frame != nil {
					frames = append(frames, d)
				}
			})
		for _, d := range frames {
			if c := f.frames[d.pane.Frame]; c != nil {
				v.drawFrame(screen, c, d.x, d.y, d.area, focused, dim, cursor)
			}
		}
	}
}

// scrollTarget returns the pane that keys scroll: the innermost scrollable
// pane around the focused element, or around the content of the focused
// document, across the documents that contain it.
func (v *pageView) scrollTarget() *render.Pane {
	f := v.focusFrame()
	t := f.top()
	start := t.contentPane()
	if t.focus >= 0 {
		start = t.page.Focusables[t.focus].Pane
	}
	for p := start; p != nil; p = p.Parent {
		if p.Scrollable() {
			return p
		}
	}
	return start
}

// nextFocus returns the element to focus after (dir 1) or before (dir -1)
// the focused one. If the focused element is off screen, it is the first
// or last element on screen instead.
func (v *pageView) nextFocus(dir int) (focusEntry, bool) {
	all := v.root.entries(nil)
	visible := func(e focusEntry) bool { return e.f.top().visible(e.i) }
	from := -1
	if f, n := v.focused(); n != nil {
		for k, e := range all {
			if e.f == f && e.i == f.top().focus {
				from = k
			}
		}
	}
	if from < 0 || !visible(all[from]) {
		for k := range all {
			i := k
			if dir < 0 {
				i = len(all) - 1 - k
			}
			if visible(all[i]) {
				return all[i], true
			}
		}
	}
	switch {
	case from >= 0 && from+dir >= 0 && from+dir < len(all):
		return all[from+dir], true
	case from < 0 && dir > 0 && len(all) > 0:
		return all[0], true
	case from < 0 && dir < 0 && len(all) > 0:
		return all[len(all)-1], true
	}
	return focusEntry{}, false
}

// moveFocus focuses the next (dir 1) or previous (dir -1) element and
// scrolls to it.
func (v *pageView) moveFocus(dir int) {
	if e, ok := v.nextFocus(dir); ok {
		v.setFocus(e.f, e.i)
		e.f.top().scrollToFocus(e.i)
	}
}

// arrow handles Up (dir -1) and Down (dir 1) when the focused element does
// not use them: it focuses the previous or next element if that is on
// screen, and otherwise scrolls one line towards it. If there is nothing
// left to scroll, it focuses the element anyway.
func (v *pageView) arrow(dir int) {
	e, ok := v.nextFocus(dir)
	if ok && e.f.top().visible(e.i) {
		v.setFocus(e.f, e.i)
		return
	}
	target := v.scrollTarget()
	before := target.Scroll
	target.SetScroll(before + dir)
	if target.Scroll == before && ok {
		v.setFocus(e.f, e.i)
		e.f.top().scrollToFocus(e.i)
	}
}

// activate activates the focused element (spec section 9.2): it runs the
// element's actions, then its default action.
func (v *pageView) activate() {
	f, n := v.focused()
	if n == nil {
		return
	}
	c := f.doc.forms.Control(n)
	actor := n // the element whose actions run (spec section 9.4)
	if c != nil {
		switch c.Kind {
		case form.Table:
			actor = c.SelectedElement()
		case form.Checkbox, form.Radio, form.Reset, form.Button, form.Submit:
		default:
			actor = nil
		}
	}
	if actor != nil && !v.runActions(f, actor) {
		return
	}
	if c == nil {
		if v.onFollow != nil {
			v.onFollow(f, n)
		}
		return
	}
	switch c.Kind {
	case form.Table:
		if actor != nil && v.onFollow != nil {
			v.onFollow(f, actor)
		}
	case form.Checkbox, form.Radio:
		f.doc.forms.Activate(c)
		v.changed()
	case form.Reset:
		if c.Form != nil {
			f.doc.forms.Reset(c.Form)
			v.changed()
		}
	case form.Select:
		if len(c.Options) > 0 {
			v.popup = &popup{ctrl: c, index: max(c.Selected, 0)}
		}
	case form.Submit:
		if c.Form != nil && v.onSubmit != nil {
			v.onSubmit(f, c.Form, n)
		}
	}
}

// InputHandler handles keys for scrolling, focus, links and controls.
func (v *pageView) InputHandler() func(event *tcell.EventKey, setFocus func(p tview.Primitive)) {
	return v.WrapInputHandler(func(event *tcell.EventKey, _ func(p tview.Primitive)) {
		if v.root == nil || v.root.top().page == nil {
			return
		}
		if v.popup != nil {
			v.popupKey(event)
			return
		}
		if event.Key() == tcell.KeyEscape {
			v.escape()
			return
		}
		if v.accessKey(event) {
			return
		}
		c := v.focusedControl()
		if c != nil && c.Editable() && v.editKey(c, event) {
			v.changed()
			return
		}
		if c != nil && c.Kind == form.Table && v.tableKey(c, event) {
			v.changed()
			return
		}
		target := v.scrollTarget()
		page := max(target.Height-1, 1)
		switch event.Key() {
		case tcell.KeyUp:
			v.arrow(-1)
		case tcell.KeyDown:
			v.arrow(1)
		case tcell.KeyLeft:
			v.moveFocus(-1)
		case tcell.KeyRight:
			v.moveFocus(1)
		case tcell.KeyPgUp:
			target.SetScroll(target.Scroll - page)
		case tcell.KeyPgDn:
			target.SetScroll(target.Scroll + page)
		case tcell.KeyHome:
			target.SetScroll(0)
		case tcell.KeyEnd:
			target.SetScroll(target.MaxScroll())
		case tcell.KeyTab:
			v.moveFocus(1)
		case tcell.KeyBacktab:
			v.moveFocus(-1)
		case tcell.KeyEnter:
			v.activate()
		case tcell.KeyRune:
			if event.Rune() != ' ' {
				break
			}
			if v.focusedNode() != nil {
				v.activate()
			} else {
				target.SetScroll(target.Scroll + page)
			}
		}
	})
}

// escape closes the topmost dialog of the focused document, or else of the
// nearest document that contains it and has one, unless it is persistent.
func (v *pageView) escape() {
	for f := v.focusFrame(); f != nil; f = f.parent {
		if d := f.top().dialog; d != nil {
			if !d.HasAttr("persistent") {
				v.closeDialog(f, d)
			}
			return
		}
	}
}

// editKey handles a key in a text control. It returns false for keys that
// are not editing keys.
func (v *pageView) editKey(c *form.Control, event *tcell.EventKey) bool {
	area := c.Kind == form.TextArea
	rows := 1
	if area {
		rows = max(intAttr(c.Node, "rows", 4)-1, 1)
	}
	switch event.Key() {
	case tcell.KeyRune:
		c.Insert(event.Rune())
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		c.Backspace()
	case tcell.KeyDelete:
		c.Delete()
	case tcell.KeyLeft:
		c.Left()
	case tcell.KeyRight:
		c.Right()
	case tcell.KeyHome:
		c.Home()
	case tcell.KeyEnd:
		c.End()
	case tcell.KeyEnter:
		if !area {
			v.moveFocus(1) // a form is sent only by its submit buttons
			return true
		}
		c.Insert('\n')
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
		if !area {
			return false // moves the focus
		}
		n := 1
		if k := event.Key(); k == tcell.KeyPgUp || k == tcell.KeyPgDn {
			n = rows
		}
		if k := event.Key(); k == tcell.KeyDown || k == tcell.KeyPgDn {
			n = -n
		}
		c.Up(n)
	default:
		return false
	}
	return true
}

// tableKey moves the selection of a table. It returns false for keys that
// do not, including an arrow key that cannot move the selection any
// further, so that it moves the focus out of the table.
func (v *pageView) tableKey(c *form.Control, event *tcell.EventKey) bool {
	page := c.PageRows - 1
	if page < 1 {
		page = max(v.focusFrame().height-2, 1)
	}
	all := len(c.Rows) + c.NumCols()
	arrow := func(dr, dc int) bool {
		row, col := c.Row, c.Col
		c.Move(dr, dc)
		return c.Row != row || c.Col != col
	}
	switch event.Key() {
	case tcell.KeyUp:
		return arrow(-1, 0)
	case tcell.KeyDown:
		return arrow(1, 0)
	case tcell.KeyLeft:
		return arrow(0, -1)
	case tcell.KeyRight:
		return arrow(0, 1)
	case tcell.KeyPgUp:
		c.Move(-page, 0)
	case tcell.KeyPgDn:
		c.Move(page, 0)
	case tcell.KeyHome:
		c.Move(-all, -all)
	case tcell.KeyEnd:
		c.Move(all, all)
	default:
		return false
	}
	return true
}

// popupKey handles a key while a select list is open.
func (v *pageView) popupKey(event *tcell.EventKey) {
	p := v.popup
	last := len(p.ctrl.Options) - 1
	switch event.Key() {
	case tcell.KeyUp:
		p.index = max(p.index-1, 0)
	case tcell.KeyDown:
		p.index = min(p.index+1, last)
	case tcell.KeyHome, tcell.KeyPgUp:
		p.index = 0
	case tcell.KeyEnd, tcell.KeyPgDn:
		p.index = last
	case tcell.KeyEnter:
		v.choose(p.index)
	case tcell.KeyEscape, tcell.KeyTab, tcell.KeyBacktab:
		v.popup = nil
	case tcell.KeyRune:
		if event.Rune() == ' ' {
			v.choose(p.index)
		}
	}
}

func (v *pageView) choose(i int) {
	v.popup.ctrl.Selected = i
	v.popup = nil
	v.changed()
}

// drawPopup draws the open select list below (or above) the select.
func (v *pageView) drawPopup(screen tcell.Screen, bounds render.Rect) {
	p := v.popup
	labels := make([]string, len(p.ctrl.Options))
	width := 0
	for i, o := range p.ctrl.Options {
		labels[i] = o.Label
		width = max(width, tview.TaggedStringWidth(tview.Escape(o.Label)))
	}
	w := min(width+4, bounds.W)
	h := min(len(labels)+2, bounds.H)
	x, y := v.focusX, v.focusY+1
	if x < 0 {
		x, y = bounds.X, bounds.Y
	}
	if y+h > bounds.Y+bounds.H {
		y = max(v.focusY-h, bounds.Y)
	}
	x = max(min(x, bounds.X+bounds.W-w), bounds.X)
	p.area = render.Rect{X: x, Y: y, W: w, H: h}

	rows := h - 2
	p.top = min(max(p.top, p.index-rows+1), p.index)
	st := tcell.StyleDefault
	border := []rune{'┌', '┐', '└', '┘', '─', '│'}
	for col := x; col < x+w; col++ {
		screen.SetContent(col, y, border[4], nil, st)
		screen.SetContent(col, y+h-1, border[4], nil, st)
	}
	screen.SetContent(x, y, border[0], nil, st)
	screen.SetContent(x+w-1, y, border[1], nil, st)
	screen.SetContent(x, y+h-1, border[2], nil, st)
	screen.SetContent(x+w-1, y+h-1, border[3], nil, st)
	for r := 0; r < rows; r++ {
		row := y + 1 + r
		screen.SetContent(x, row, border[5], nil, st)
		screen.SetContent(x+w-1, row, border[5], nil, st)
		line := st
		if p.top+r == p.index {
			line = st.Reverse(true)
		}
		for col := x + 1; col < x+w-1; col++ {
			screen.SetContent(col, row, ' ', nil, line)
		}
		if i := p.top + r; i < len(labels) {
			tview.PrintSimple(screen, " "+tview.Escape(labels[i]), x+1, row)
			if i == p.index {
				for col := x + 1; col < x+w-1; col++ {
					m, c, s, _ := screen.GetContent(col, row)
					screen.SetContent(col, row, m, c, s.Reverse(true))
				}
			}
		}
	}
}

// MouseHandler scrolls the pane under the pointer with the wheel, and
// focuses and activates what is clicked.
func (v *pageView) MouseHandler() func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(p tview.Primitive)) (bool, tview.Primitive) {
	return v.WrapMouseHandler(func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(p tview.Primitive)) (bool, tview.Primitive) {
		x, y := event.Position()
		if !v.InRect(x, y) || v.root == nil || v.root.top().page == nil {
			return false, nil
		}
		if v.popup != nil {
			if action == tview.MouseLeftClick {
				if p := v.popup; p.area.Contains(x, y) {
					if i := p.top + y - p.area.Y - 1; y > p.area.Y && i < len(p.ctrl.Options) {
						v.choose(i)
					}
				} else {
					v.popup = nil
				}
			}
			return true, nil
		}
		f := v.frameAt(x, y)
		if f == nil {
			// Outside the topmost dialog: the rest of the document is inert.
			return true, nil
		}
		t := f.top()
		switch action {
		case tview.MouseScrollUp, tview.MouseScrollDown:
			n := 3
			if action == tview.MouseScrollUp {
				n = -3
			}
			if g, ok := glyphAt(t, x, y); ok && g.Table != nil {
				if c := f.doc.forms.Control(g.Table); c != nil {
					c.Top += n
					v.dirty = true
					return true, nil
				}
			}
			for p := paneAt(t, x, y); p != nil; p = p.Parent {
				if p.Scrollable() {
					p.SetScroll(p.Scroll + n)
					break
				}
			}
		case tview.MouseLeftClick:
			setFocus(v)
			i := focusAt(t, x, y)
			if i < 0 {
				return true, nil
			}
			if g, _ := glyphAt(t, x, y); selection(t.page, g) {
				v.clickTable(f, i, g)
				return true, nil
			}
			v.setFocus(f, i)
			if c := v.focusedControl(); c == nil || !c.Editable() {
				v.activate()
			}
		default:
			return false, nil
		}
		return true, nil
	})
}

// frameAt returns the innermost frame drawn at screen position x, y, or nil
// if a dialog blocks that position.
func (v *pageView) frameAt(x, y int) *frame {
	f := v.root
	for {
		t := f.top()
		if !t.rect.Contains(x, y) {
			return nil
		}
		p := paneAt(t, x, y)
		if p == nil || p.Frame == nil || f.frames[p.Frame] == nil {
			return f
		}
		f = f.frames[p.Frame]
	}
}

// paneAt returns the innermost pane of layer l drawn at screen position
// x, y.
func paneAt(l *layer, x, y int) *render.Pane {
	for i := len(l.drawn) - 1; i >= 0; i-- {
		if l.drawn[i].area.Contains(x, y) {
			return l.drawn[i].pane
		}
	}
	return nil
}

// glyphAt returns the glyph of layer l drawn at screen position x, y.
func glyphAt(l *layer, x, y int) (render.Glyph, bool) {
	for i := len(l.drawn) - 1; i >= 0; i-- {
		d := l.drawn[i]
		if !d.area.Contains(x, y) {
			continue
		}
		line := d.pane.Scroll + y - d.y
		if line < 0 || line >= len(d.pane.Lines) {
			return render.Glyph{}, false
		}
		cx := d.x
		for _, g := range d.pane.Lines[line].Glyphs {
			if x >= cx && x < cx+g.W {
				return g, true
			}
			cx += g.W
		}
		return render.Glyph{}, false
	}
	return render.Glyph{}, false
}

// focusAt returns the focusable element of layer l at screen position x, y,
// or that a label there is for, or -1.
func focusAt(l *layer, x, y int) int {
	g, ok := glyphAt(l, x, y)
	switch {
	case !ok:
		return -1
	case g.Focus > 0:
		return g.Focus - 1
	}
	return g.Label - 1
}

// selection reports whether glyph g of page belongs to a table that is
// shown with its selection: a table, but not a link or control in a cell of
// a table that is not selectable.
func selection(page *render.Page, g render.Glyph) bool {
	return g.Table != nil && (g.Focus == 0 || page.Focusables[g.Focus-1].Node == g.Table)
}

// clickTable focuses table i of frame f and selects the clicked cell.
// Clicking what is already selected activates it.
func (v *pageView) clickTable(f *frame, i int, g render.Glyph) {
	v.setFocus(f, i)
	c := v.focusedControl()
	if c == nil || g.CellRow == 0 {
		return
	}
	row, col := g.CellRow-1, g.CellCol-1
	if col < 0 {
		col = c.Col // a separator: keep the column
	}
	if c.IsSelected(row, col) {
		v.activate()
		return
	}
	if c.SelectCell(row, col) {
		v.changed()
	}
}

func intAttr(n *dom.Node, name string, def int) int {
	v, ok := n.Attr(name)
	if !ok {
		return def
	}
	i := 0
	for _, r := range v {
		if r < '0' || r > '9' {
			return def
		}
		i = i*10 + int(r-'0')
	}
	return i
}
