package browser

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// handlerTransport answers requests with a handler, without a network.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body == nil {
		r.Body = http.NoBody
	}
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	resp := rec.Result()
	resp.Request = r
	return resp, nil
}

func newWebHarness(t *testing.T, handler http.Handler) *harness {
	t.Helper()
	h := newHarness(t, nil)
	h.b.loader = newLoader(WebMode)
	h.b.loader.client.Transport = handlerTransport{handler}
	h.updates = make(chan func(), 16)
	h.b.run = func(f func()) { h.updates <- f }
	return h
}

// openURL opens raw and waits for it to load.
func (h *harness) openURL(raw string) {
	h.t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		h.t.Fatal(err)
	}
	h.b.Open(u)
	h.draw()
	if h.b.loading != nil {
		h.wait()
	}
}

// wait runs what the next background load reports.
func (h *harness) wait() {
	h.t.Helper()
	select {
	case f := <-h.updates:
		f()
		h.draw()
	case <-time.After(5 * time.Second):
		h.t.Fatal("nothing loaded")
	}
}

func (h *harness) expectText(want string) {
	h.t.Helper()
	if !strings.Contains(h.screenText(), want) {
		h.t.Errorf("screen does not show %q:\n%s", want, h.screenText())
	}
}

// testSite is a small web site. It records the headers of requests.
type testSite struct {
	mu      sync.Mutex
	headers []http.Header
}

func (s *testSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.headers = append(s.headers, r.Header.Clone())
	s.mu.Unlock()
	page := func(src string) {
		w.Header().Set("Content-Type", "text/tuiml; charset=utf-8")
		io.WriteString(w, src)
	}
	switch r.URL.Path {
	case "/":
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "1"})
		page(`<title>Home</title><p>Welcome`)
	case "/plain":
		w.Header().Set("Content-Type", "text/plain")
		io.WriteString(w, "a <b> & c\nline 2")
	case "/old":
		http.Redirect(w, r, "/new", http.StatusMovedPermanently)
	case "/loop":
		http.Redirect(w, r, "/loop", http.StatusFound)
	case "/away":
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	case "/new":
		page(`<title>New</title><p id=x>X`)
	case "/missing":
		w.Header().Set("Content-Type", "text/tuiml")
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `<title>Not found</title>`)
	case "/empty":
		w.WriteHeader(http.StatusNotFound)
	case "/image":
		w.Header().Set("Content-Type", "image/png")
		io.WriteString(w, "PNG")
	case "/a.tuiml", "/b.tuiml", "/c.tuiml", "/page", "/page.html", "/x.bin":
		types := map[string]string{"/a.tuiml": "application/octet-stream", "/b.tuiml": "text/html; charset=utf-8",
			"/c.tuiml": "text/plain", "/page": "text/html", "/page.html": "text/html", "/x.bin": "application/octet-stream"}
		w.Header().Set("Content-Type", types[r.URL.Path])
		io.WriteString(w, `<title>Guessed</title>`)
	case "/guess":
		http.Redirect(w, r, "/a.tuiml", http.StatusFound)
	case "/untyped":
		w.Header()["Content-Type"] = nil // no sniffing either
		io.WriteString(w, `<title>Untyped</title>`)
	case "/form":
		page(`<title>Form</title>
<form method=post action="/echo"><input name=q value="a b"><input type=submit name=go value=Send></form>
<form action="/echo#r"><input name=w value=x><button>Get</button></form>`)
	case "/echo":
		body, _ := io.ReadAll(r.Body)
		page(fmt.Sprintf(`<title>Echo</title><p id=r>%s %s %s %s`, r.Method, r.URL.RawQuery, body, r.Header.Get("Content-Type")))
	case "/frame":
		page(`<title>Frame</title><iframe src="/inner" height=2></iframe><a href="/inner" target=_top>top</a>`)
	case "/inner":
		page(`<a href="/new">go</a>`)
	default:
		http.NotFound(w, r)
	}
}

func TestWebMode(t *testing.T) {
	site := &testSite{}
	h := newWebHarness(t, site)

	h.b.Open(&url.URL{Scheme: "http", Host: "test", Path: "/"})
	h.draw()
	h.expectStatus("Loading http://test/ … (Escape stops)")
	h.wait()
	h.expectRow(0, "Home")
	h.expectRow(1, "Welcome")
	h.expectStatus("http://test/")

	tests := []struct {
		url, title, text, status string
	}{
		{"http://test/plain", "http://test/plain", "a <b> & c", ""},
		{"http://test/old#x", "New", "X", "http://test/new#x"},
		{"http://test/missing", "Not found", "", ""},
		{"http://test/untyped", "Untyped", "", ""},
		// Servers that do not know .tuiml send other types.
		{"http://test/a.tuiml", "Guessed", "", ""},
		{"http://test/b.tuiml", "Guessed", "", ""},
		{"http://test/c.tuiml", "Guessed", "", ""},
		{"http://test/guess", "Guessed", "", "http://test/a.tuiml"},
		{"http://test/page", "Error", "documents of type text/html cannot be", ""},
		{"http://test/page.html", "Error", "documents of type text/html cannot be", ""},
		{"http://test/x.bin", "Error", "application/octet-stream cannot be shown", ""},
		{"http://test/empty", "Error", "the server answered 404 Not Found", ""},
		{"http://test/image", "Error", "documents of type image/png cannot be", ""},
		{"http://test/loop", "Error", "stopped after 10 redirects", ""},
		{"http://test/away", "Error", "file: URLs cannot be opened in web", ""},
		{"file:///etc/passwd", "Error", "file: URLs cannot be opened in web", ""},
	}
	for _, tt := range tests {
		h.openURL(tt.url)
		h.expectRow(0, tt.title)
		if tt.text != "" {
			h.expectText(tt.text)
		}
		if tt.status != "" {
			h.expectStatus(tt.status)
		}
	}

	// Requests carry Accept and User-Agent, and never cookies or Referer.
	site.mu.Lock()
	defer site.mu.Unlock()
	for _, hd := range site.headers {
		if hd.Get("Accept") != "text/tuiml, text/plain;q=0.5" || hd.Get("User-Agent") != "tuiml/0.1" {
			t.Errorf("headers %v", hd)
		}
		if hd.Get("Cookie") != "" || hd.Get("Referer") != "" {
			t.Errorf("cookie or referer sent: %v", hd)
		}
	}
}

func TestWebHistoryAndStop(t *testing.T) {
	h := newWebHarness(t, &testSite{})
	h.openURL("http://test/")
	h.openURL("http://test/new")
	h.expectRow(0, "New")

	// Back and Forward show the documents kept in the history.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(0, "Home")
	if h.b.loading != nil {
		t.Error("going back loads the page again")
	}

	// Escape stops a load; what it loads is not shown.
	h.b.Open(&url.URL{Scheme: "http", Host: "test", Path: "/plain"})
	h.key(tcell.KeyEscape, 0)
	h.expectStatus("Stopped.")
	h.wait()
	h.expectRow(0, "Home")

	h.key(tcell.KeyRight, tcell.ModAlt)
	h.expectRow(0, "New")
}

func TestWebForms(t *testing.T) {
	h := newWebHarness(t, &testSite{})
	h.openURL("http://test/form")
	h.expectFocus("")

	// Enter in a text field moves the focus to the submit button; post
	// sends the data as the body.
	h.key(tcell.KeyEnter, 0)
	if h.b.loading != nil {
		t.Fatal("Enter in a text field sent the form")
	}
	h.key(tcell.KeyEnter, 0)
	h.wait()
	h.expectRow(0, "Echo")
	h.expectRow(1, "POST q=a+b&go=Send")
	h.expectRow(2, "application/x-www-form-urlencoded")

	// Reloading asks before sending the form again.
	h.key(tcell.KeyF5, 0)
	h.expectStatus("This page is the result of a form. Press F5 again to send the form again.")
	if h.b.loading != nil {
		t.Fatal("form sent again without asking")
	}
	h.key(tcell.KeyF5, 0)
	h.wait()
	h.expectRow(1, "POST q=a+b&go=Send")

	// get puts the data in the query.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(0, "Form")
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.expectFocus("")
	h.key(tcell.KeyEnter, 0)
	h.wait()
	h.expectRow(1, "GET w=x")
	h.expectStatus("http://test/echo?w=x#r")
}

func TestWebIframes(t *testing.T) {
	h := newWebHarness(t, &testSite{})
	h.openURL("http://test/frame")
	h.expectRow(1, "Loading …")
	h.wait() // the iframe
	h.expectRow(1, "go")

	// A link in the iframe loads in the background, in the iframe.
	h.key(tcell.KeyBacktab, 0)
	h.expectFocus("")
	h.key(tcell.KeyEnter, 0)
	h.expectRow(1, "Loading …")
	h.wait()
	h.expectRow(0, "Frame")
	h.expectRow(1, "X")

	// target=_top loads in the whole page.
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.wait()
	h.expectRow(0, "http://test/inner")
	h.expectRow(1, "go")

	// Loads for a document that is no longer shown are dropped.
	h.key(tcell.KeyLeft, tcell.ModAlt)
	h.expectRow(0, "Frame")
	h.expectRow(1, "Loading …")
	h.key(tcell.KeyRight, tcell.ModAlt)
	h.wait() // the iframe of the page left
	h.expectRow(0, "http://test/inner")
	h.expectRow(1, "go")
}
