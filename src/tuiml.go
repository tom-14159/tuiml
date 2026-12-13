// Package tuiml embeds the TUIML browser in a Go application. The
// application answers the requests of the browser, such as following a
// link or sending a form, with TUIML documents:
//
//	func handler(b *tuiml.Browser, method, url string, params tuiml.Params) {
//		b.Render(`<title>Hello</title><p>You asked for ` + url)
//	}
//
//	func main() {
//		if err := tuiml.NewBrowser(handler).Run("init.tuiml"); err != nil {
//			log.Fatal(err)
//		}
//	}
//
// See docs/embedding.md.
package tuiml

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sync"

	"github.com/rivo/tview"

	"github.com/tom-14159/tuiml/src/internal/browser"
)

// Handler answers a request of the browser by calling b.Render with a
// TUIML document.
//
// The method is GET, or POST for a form with method="post". The url is the
// path of the requested URL, such as "/init.tuiml"; relative links resolve
// against it as usual. The params hold the form data, for a POST, and the
// query of the URL.
//
// The browser calls the handler on a goroutine of its own, one request at
// a time, so a slow handler does not block the screen; the user can press
// Escape to stop waiting for it. If the handler does not call Render, or
// panics, the browser shows an error page.
type Handler func(b *Browser, method, url string, params Params)

// Params are the parameters of a request: name-value pairs from the form
// data, for a POST, followed by those of the query of the URL. A name can
// occur more than once, for example for checkboxes that share it.
type Params struct {
	values url.Values
}

// Get returns the first value of name, or "" if there is none.
func (p Params) Get(name string) string { return p.values.Get(name) }

// GetAll returns all values of name in order, or nil if there are none.
func (p Params) GetAll(name string) []string {
	return slices.Clone(p.values[name])
}

// Exists reports whether name occurs, even with an empty value. An
// unchecked checkbox, for example, is not sent.
func (p Params) Exists(name string) bool { return p.values.Has(name) }

// Browser is a TUIML browser whose documents come from a Handler.
type Browser struct {
	handler Handler

	handling sync.Mutex // held while the handler runs: one request at a time

	mu       sync.Mutex
	response *response // of the request being handled, if any
	// update replaces the page shown with doc while the browser runs; it
	// is called with mu held and does not block.
	update  func(doc []byte)
	pending *[]byte // the document update shows next, if any
}

// response is the answer of the handler to a request.
type response struct {
	doc      []byte
	rendered bool
}

// NewBrowser returns a browser that asks h for its documents.
func NewBrowser(h Handler) *Browser {
	return &Browser{handler: h}
}

// Run shows the document at start, a URL relative to the root "/", and
// runs the browser in the terminal until the user quits.
func (b *Browser) Run(start string) error {
	return b.run(tview.NewApplication().EnableMouse(true), start)
}

// run runs the browser in app.
func (b *Browser) run(app *tview.Application, start string) error {
	u, err := browser.AppURL(start)
	if err != nil {
		return fmt.Errorf("invalid start URL %q: %w", start, err)
	}
	inner := browser.New(app, browser.AppMode)
	inner.SetSource(b.serve)

	b.mu.Lock()
	if b.update != nil {
		b.mu.Unlock()
		return errors.New("the browser is running already")
	}
	b.update = func(doc []byte) {
		// Only the latest document is shown; one goroutine hands it to the
		// user interface, which may be busy.
		scheduled := b.pending != nil
		b.pending = &doc
		if scheduled {
			return
		}
		go app.QueueUpdateDraw(func() {
			b.mu.Lock()
			doc := b.pending
			b.pending = nil
			b.mu.Unlock()
			if doc != nil {
				inner.Show(*doc)
			}
		})
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.update, b.pending = nil, nil
		b.mu.Unlock()
	}()

	inner.Open(u)
	return app.SetRoot(inner.Root(), true).Run()
}

// Render shows doc, a TUIML document.
//
// While the handler runs, Render answers the request being handled, even
// when called from another goroutine; if it is called more than once, the
// last document wins. Called at any other
// time, from any goroutine, it replaces the document of the page shown,
// which keeps its URL, scroll position and focus where it can: use this to
// update a page, for example on a timer. Such updates do not wait for the
// screen; if several arrive before it is redrawn, only the last one is
// shown. Render does nothing while the browser is not running.
func (b *Browser) Render(doc string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.response != nil:
		b.response.doc, b.response.rendered = []byte(doc), true
	case b.update != nil:
		b.update([]byte(doc))
	}
}

// serve answers a request of the browser with the handler.
func (b *Browser) serve(_ context.Context, method, path string, params url.Values) (doc []byte, err error) {
	b.handling.Lock()
	defer b.handling.Unlock()

	r := &response{}
	b.mu.Lock()
	b.response = r
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.response = nil
		b.mu.Unlock()
		if p := recover(); p != nil {
			doc, err = nil, fmt.Errorf("the application failed: %v", p)
		}
	}()

	b.handler(b, method, path, Params{params})

	b.mu.Lock()
	defer b.mu.Unlock()
	if !r.rendered {
		return nil, errors.New("the application did not render a document")
	}
	return r.doc, nil
}
