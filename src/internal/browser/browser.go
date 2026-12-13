// Package browser is the TUIML browser: it loads documents, keeps the
// history and shows pages.
package browser

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/parser"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// Browser shows TUIML documents with a title bar and a status bar.
type Browser struct {
	app    *tview.Application
	root   *tview.Flex
	title  *tview.TextView
	view   *pageView
	status *tview.TextView
	diags  *tview.TextView

	loader *loader
	// run runs f on the goroutine of the user interface and redraws. Loads
	// that do not block report back through it.
	run func(f func())

	history []*entry
	current int       // index into history, -1 before the first page
	doc     *document // the document shown

	loading context.CancelFunc // stops the top-level load in progress, if any
	seq     int                // counts top-level loads; only the latest one is shown
	// frames is the context of iframe loads for the document shown; it is
	// canceled when another document is shown.
	frames       context.Context
	cancelFrames context.CancelFunc
	repost       bool // F5 was pressed once on the result of a post

	quit func() // stops the browser; app.Stop, replaced in tests
}

type entry struct {
	url    *url.URL // with the fragment shown
	req    request  // what loaded doc, for reloading
	doc    *document
	scroll int
	focus  int
}

type document struct {
	url     *url.URL // without fragment
	dom     *dom.Document
	cascade *style.Cascade
	styles  style.Styles
	focus   *dom.Node // the element that had the focus when styles were computed
	forms   *form.State
	diags   []parser.Diagnostic
}

// New returns a browser that runs in app and loads the URLs of a mode.
func New(app *tview.Application, mode Mode) *Browser {
	b := &Browser{
		app:     app,
		title:   tview.NewTextView().SetDynamicColors(false).SetTextAlign(tview.AlignCenter),
		view:    newPageView(),
		status:  tview.NewTextView().SetDynamicColors(false),
		diags:   tview.NewTextView().SetDynamicColors(false).SetTextAlign(tview.AlignRight),
		loader:  newLoader(mode),
		current: -1,
	}
	b.quit = app.Stop
	b.run = func(f func()) { app.QueueUpdateDraw(f) }
	b.view.SetBackgroundColor(tcell.ColorDefault)
	b.frames, b.cancelFrames = context.WithCancel(context.Background())
	bar := tcell.StyleDefault.Foreground(tcell.ColorWhite).Background(tcell.ColorNavy)
	for _, tv := range []*tview.TextView{b.title, b.status, b.diags} {
		tv.SetTextStyle(bar).SetBackgroundColor(tcell.ColorNavy)
		tv.SetWrap(false)
	}
	statusBar := tview.NewFlex().
		AddItem(b.status, 0, 1, false).
		AddItem(b.diags, 16, 0, false)
	b.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(b.title, 1, 0, false).
		AddItem(b.view, 0, 1, true).
		AddItem(statusBar, 1, 0, false)
	b.root.SetBackgroundColor(tcell.ColorDefault)

	b.view.onFollow = b.follow
	b.view.onSubmit = b.submit
	b.view.onFocus = b.showFocus
	b.view.onMessage = b.setStatus
	b.view.onQuit = func() { b.quit() }
	b.view.onLoad = b.loadFrame
	b.root.SetInputCapture(b.keys)
	return b
}

// Root returns the primitive to use as the application root.
func (b *Browser) Root() tview.Primitive { return b.root }

// SetSource sets the source of documents in app mode.
func (b *Browser) SetSource(s Source) { b.loader.source = s }

// Show replaces the document of the page shown with one parsed from data.
// The page keeps its URL, its place in the history, its scroll position
// and the focus, as far as the new document allows. Before the first page
// is shown, Show does nothing.
func (b *Browser) Show(data []byte) {
	if b.current < 0 {
		return
	}
	b.saveState()
	b.replace(b.history[b.current], newDocument(b.doc.url, data))
}

// replace shows doc instead of the document of history entry e, which is
// the current one.
func (b *Browser) replace(e *entry, doc *document) {
	old := e.doc
	for _, h := range b.history {
		if h.doc == old {
			h.doc = doc
		}
	}
	b.show(doc, "")
	b.view.restore(e.scroll, e.focus)
}

// Open navigates to u and adds it to the history.
func (b *Browser) Open(u *url.URL) { b.open(get(u)) }

// open loads the document asked for as the top-level document and adds it
// to the history. A link to a fragment of the document shown only scrolls.
func (b *Browser) open(req request) {
	b.repost = false
	if !req.post && b.doc != nil && req.url.Fragment != "" && sameDocument(b.doc.url, req.url) {
		b.cancelLoad()
		b.saveState()
		b.push(&entry{url: req.url, req: b.history[b.current].req, doc: b.doc, focus: -1})
		b.view.showFragment(b.view.root, req.url.Fragment)
		b.setStatus(display(req.url))
		return
	}
	b.load(req, func(doc *document, fragment string) {
		b.saveState()
		u := *doc.url
		u.Fragment = fragment
		b.push(&entry{url: &u, req: req, doc: doc, focus: -1})
		b.show(doc, fragment)
	})
}

// load loads a top-level document and calls done with it on the goroutine
// of the user interface. Loading a file is done at once; other loads run
// in the background, and a newer load or cancelLoad drops them.
func (b *Browser) load(req request, done func(doc *document, fragment string)) {
	b.cancelLoad()
	if !b.loader.async(req) {
		done(b.loader.load(context.Background(), req))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.loading = cancel
	seq := b.seq
	b.setStatus("Loading " + display(withoutFragment(req.url)) + " … (Escape stops)")
	go func() {
		doc, fragment := b.loader.load(ctx, req)
		b.run(func() {
			if seq != b.seq {
				return // stopped, or another load started
			}
			b.loading = nil
			cancel()
			done(doc, fragment)
		})
	}()
}

// cancelLoad stops the top-level load in progress, if any.
func (b *Browser) cancelLoad() {
	b.seq++
	if b.loading != nil {
		b.loading()
		b.loading = nil
	}
}

// loadFrame loads the document of an iframe (spec section 3.8). The frame
// is empty until the document arrives.
func (b *Browser) loadFrame(f *frame, req request) {
	f.seq++
	if !b.loader.async(req) {
		f.reset(b.loader.load(context.Background(), req))
		return
	}
	f.reset(newDocument(withoutFragment(req.url), []byte("<p>Loading …")), "")
	seq, ctx := f.seq, b.frames
	go func() {
		doc, fragment := b.loader.load(ctx, req)
		b.run(func() {
			if f.seq == seq && ctx.Err() == nil {
				f.reset(doc, fragment)
			}
		})
	}()
}

func (b *Browser) push(e *entry) {
	b.history = append(b.history[:b.current+1], e)
	b.current = len(b.history) - 1
}

// Back goes to the previous page in the history.
func (b *Browser) Back() { b.move(-1) }

// Forward goes to the next page in the history.
func (b *Browser) Forward() { b.move(1) }

// Reload loads the current page again from its source. The result of a
// form sent with post is only sent again if Reload is called twice in a
// row.
func (b *Browser) Reload() {
	if b.current < 0 {
		return
	}
	e := b.history[b.current]
	if e.req.post && !b.repost {
		b.repost = true
		b.setStatus("This page is the result of a form. Press F5 again to send the form again.")
		return
	}
	b.repost = false
	b.saveState()
	b.load(e.req, func(doc *document, _ string) { b.replace(e, doc) })
}

// move goes delta entries back or forward in the history. Entries keep
// their documents, so nothing is loaded again.
func (b *Browser) move(delta int) {
	i := b.current + delta
	if i < 0 || i >= len(b.history) {
		return
	}
	b.cancelLoad()
	b.repost = false
	b.saveState()
	b.current = i
	e := b.history[i]
	if e.doc != b.doc {
		b.show(e.doc, "")
	} else {
		b.setStatus(display(e.url))
	}
	b.view.restore(e.scroll, e.focus)
}

func (b *Browser) saveState() {
	if b.current >= 0 {
		e := b.history[b.current]
		e.scroll, e.focus = b.view.position()
	}
}

// show displays doc as the top-level document, at the fragment or at the
// top.
func (b *Browser) show(doc *document, fragment string) {
	b.cancelFrames()
	b.frames, b.cancelFrames = context.WithCancel(context.Background())
	b.doc = doc
	b.view.setDocument(doc, fragment)
	b.updateBars()
}

// newDocument parses the document at u from data.
func newDocument(u *url.URL, data []byte) *document {
	doc, diags := parser.Parse(data)
	cascade := style.NewCascade(doc)
	return &document{
		url:     u,
		dom:     doc,
		cascade: cascade,
		styles:  cascade.Compute(doc, nil),
		forms:   form.New(doc),
		diags:   diags,
	}
}

func (b *Browser) updateBars() {
	title := b.doc.dom.Title()
	if title == "" {
		title = display(b.doc.url)
	}
	b.title.SetText(clean(title))
	b.setStatus(display(b.history[b.current].url))
	switch n := len(b.doc.diags); n {
	case 0:
		b.diags.SetText("")
	case 1:
		b.diags.SetText("1 problem ")
	default:
		b.diags.SetText(fmt.Sprintf("%d problems ", n))
	}
}

func (b *Browser) setStatus(text string) { b.status.SetText(clean(text)) }

// display returns u as shown to the user: app: URLs without the scheme,
// since in app mode all URLs have it.
func display(u *url.URL) string {
	if u.Scheme == "app" {
		c := *u
		c.Scheme = ""
		return c.String()
	}
	return u.String()
}

// clean removes control characters, which documents must not send to the
// terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// follow navigates to the target of a link, or of a table row or cell, in
// frame f.
func (b *Browser) follow(f *frame, link *dom.Node) {
	href, _ := link.Attr("href")
	if href == "" {
		return
	}
	target, err := resolve(f.doc.url, href)
	if err != nil {
		b.setStatus(fmt.Sprintf("Invalid link %q: %v", href, err))
		return
	}
	b.navigate(f, link, get(target))
}

// navigate loads req in frame f itself, or as the top-level document if f
// is the top frame or el, the link or form that asks for it, says
// target="_top" (spec section 3.8).
func (b *Browser) navigate(f *frame, el *dom.Node, req request) {
	where, _ := el.Attr("target")
	if f.parent == nil || strings.TrimSpace(where) == "_top" {
		b.open(req)
		return
	}
	b.view.navigate(f, req)
}

// submit submits a form of frame f (spec section 8.4).
func (b *Browser) submit(f *frame, formNode, submitter *dom.Node) {
	forms := f.doc.forms
	if c := forms.MissingRequired(formNode); c != nil {
		b.view.focusNode(f, c.Node)
		b.setStatus("Please fill in this field.")
		return
	}
	data := forms.DataSet(formNode, submitter)
	if b.loader.mode == FileMode {
		values := "values"
		if len(data) == 1 {
			values = "value"
		}
		b.setStatus(fmt.Sprintf("Form not sent: forms do nothing in file mode (%d %s).", len(data), values))
		return
	}
	action, _ := formNode.Attr("action")
	target, err := resolve(f.doc.url, action)
	if err != nil {
		b.setStatus(fmt.Sprintf("Invalid form action %q: %v", action, err))
		return
	}
	req := request{url: target}
	if method, _ := formNode.Attr("method"); strings.EqualFold(strings.TrimSpace(method), "post") {
		req.post, req.data = true, form.Encode(data)
	} else {
		target.RawQuery = form.Encode(data)
	}
	b.navigate(f, formNode, req)
}

// resolve resolves href against the URL of a document.
func resolve(base *url.URL, href string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return nil, err
	}
	return base.ResolveReference(ref), nil
}

// showFocus shows the target of the focused link in the status bar, or
// the page URL.
func (b *Browser) showFocus(f *frame, n *dom.Node) {
	if b.doc == nil || b.loading != nil {
		return
	}
	text := display(b.history[b.current].url)
	if n != nil && n.Name == "a" {
		if href, _ := n.Attr("href"); href != "" {
			if target, err := resolve(f.doc.url, href); err == nil {
				text = display(target)
			}
		}
	}
	b.setStatus(text)
}

// keys handles browser commands. See docs/browser.md.
func (b *Browser) keys(event *tcell.EventKey) *tcell.EventKey {
	switch {
	case event.Key() == tcell.KeyCtrlQ:
		b.quit()
	case event.Key() == tcell.KeyEscape && b.loading != nil:
		b.cancelLoad()
		b.setStatus("Stopped.")
	case event.Key() == tcell.KeyLeft && event.Modifiers()&tcell.ModAlt != 0:
		b.Back()
	case event.Key() == tcell.KeyRight && event.Modifiers()&tcell.ModAlt != 0:
		b.Forward()
	case event.Key() == tcell.KeyF5, event.Key() == tcell.KeyCtrlR:
		b.Reload()
	default:
		if event.Key() != tcell.KeyF5 {
			b.repost = false
		}
		return event
	}
	return nil
}
