package browser

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// testApp answers app: requests and records them.
type testApp struct {
	mu       sync.Mutex
	requests []string
}

func (a *testApp) serve(_ context.Context, method, path string, params url.Values) ([]byte, error) {
	var names []string
	for name, values := range params {
		names = append(names, name+"="+strings.Join(values, ","))
	}
	sort.Strings(names)
	req := strings.TrimSpace(method + " " + path + " " + strings.Join(names, " "))
	a.mu.Lock()
	a.requests = append(a.requests, req)
	a.mu.Unlock()
	switch path {
	case "/init.tuiml":
		return []byte(`<title>Init</title><a id=l href="list?page=2">list</a>
<form method=post action="save?id=7&name=Query"><input id=n name=name value=Ann><button>Save</button></form>
<a href="http://example.com/">web</a>`), nil
	case "/list":
		return []byte(`<title>List</title><p>Page ` + params.Get("page") + `<iframe src="part" height=1></iframe>`), nil
	case "/part":
		return []byte(`<p>Part`), nil
	case "/save":
		return []byte(`<title>Saved</title><p>Saved ` + params.Get("name")), nil
	}
	return nil, fmt.Errorf("no page at %s", path)
}

func (a *testApp) last() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.requests[len(a.requests)-1]
}

func newAppHarness(t *testing.T, a *testApp) *harness {
	t.Helper()
	h := newHarness(t, nil)
	h.b.loader = newLoader(AppMode)
	h.b.SetSource(a.serve)
	h.updates = make(chan func(), 16)
	h.b.run = func(f func()) { h.updates <- f }
	return h
}

func TestAppMode(t *testing.T) {
	a := &testApp{}
	h := newAppHarness(t, a)
	u, err := AppURL("init.tuiml")
	if err != nil {
		t.Fatal(err)
	}
	h.b.Open(u)
	h.wait()
	h.expectRow(0, "Init")
	h.expectStatus("/list?page=2") // the focused link, without the scheme
	if got := a.last(); got != "GET /init.tuiml" {
		t.Errorf("request %q", got)
	}

	// A link: the parameters come from the query; the iframe is asked for
	// too.
	h.key(tcell.KeyEnter, 0)
	h.wait()
	h.expectRow(1, "Page 2")
	h.wait()
	h.expectText("Part")
	if got := a.last(); got != "GET /part" {
		t.Errorf("iframe request %q", got)
	}

	// A form sent with post: the parameters of the form, then those of the
	// query.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(0, "Init")
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.expectFocus("")
	h.key(tcell.KeyEnter, 0)
	h.wait()
	h.expectRow(1, "Saved Ann")
	if got := a.last(); got != "POST /save id=7 name=Ann,Query" {
		t.Errorf("post request %q", got)
	}

	// Other schemes are not allowed, and errors of the application show an
	// error page.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.wait()
	h.expectText("http: URLs cannot be opened in app mode")
	u, _ = AppURL("/nowhere")
	h.b.Open(u)
	h.wait()
	h.expectText("no page at /nowhere")
}

func TestAppShow(t *testing.T) {
	h := newAppHarness(t, &testApp{})
	h.b.Show([]byte(`<p>Too early`)) // nothing shown yet: ignored
	u, _ := AppURL("init.tuiml")
	h.b.Open(u)
	h.wait()
	h.key(tcell.KeyTab, 0)
	h.expectFocus("n")

	// Show replaces the document of the page, which keeps its URL, its
	// place in the history and the focus.
	h.b.Show([]byte(`<title>Init 2</title><a id=l href="list">list</a> <input id=n>`))
	h.draw()
	h.expectRow(0, "Init 2")
	h.expectStatus("/init.tuiml")
	h.expectFocus("n")
	if len(h.b.history) != 1 {
		t.Errorf("%d history entries, want 1", len(h.b.history))
	}
}
