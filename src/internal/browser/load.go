package browser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Mode says which URLs the browser loads (spec section 7.2).
type Mode int

const (
	// FileMode loads file: URLs.
	FileMode Mode = iota
	// WebMode loads http: and https: URLs.
	WebMode
	// AppMode loads app: URLs from the application that embeds the
	// browser, through a Source.
	AppMode
)

func (m Mode) String() string {
	switch m {
	case WebMode:
		return "web"
	case AppMode:
		return "app"
	}
	return "file"
}

// Source answers the requests of the browser in app mode: it returns the
// document for the path of an app: URL. The parameters are those of the
// form data, for a POST, followed by those of the query (spec section 7.6).
type Source func(ctx context.Context, method, path string, params url.Values) ([]byte, error)

// appBase is the URL that app: URLs are resolved against.
var appBase = &url.URL{Scheme: "app", Path: "/"}

// AppURL returns the app: URL of ref, which is resolved against app:/.
func AppURL(ref string) (*url.URL, error) { return resolve(appBase, ref) }

const (
	maxRedirects = 10
	maxBodySize  = 10 << 20
	loadTimeout  = 30 * time.Second
)

// FileURL returns the file: URL of a local path.
func FileURL(path string) (*url.URL, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return &url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}, nil
}

// request asks for a document: a GET of url, or a POST of form data.
type request struct {
	url  *url.URL // may have a fragment, which is not sent
	post bool
	data string // encoded form data for a POST
}

func get(u *url.URL) request { return request{url: u} }

// loader loads documents in one mode.
type loader struct {
	mode   Mode
	client *http.Client
	source Source // in app mode
}

func newLoader(mode Mode) *loader {
	l := &loader{mode: mode}
	l.client = &http.Client{
		Timeout: loadTimeout,
		// No cookie jar: cookies are neither stored nor sent (spec 7.4).
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			req.Header.Del("Referer") // added by the client; not sent (spec 7.4)
			return l.allowed(req.URL)
		},
	}
	return l
}

// async reports whether loading req may take long enough that it should
// not block the user interface.
func (l *loader) async(req request) bool { return req.url.Scheme != "file" }

// allowed returns an error if u cannot be loaded in the loader's mode.
func (l *loader) allowed(u *url.URL) error {
	switch {
	case l.mode == FileMode && u.Scheme == "file":
		return nil
	case l.mode == WebMode && (u.Scheme == "http" || u.Scheme == "https"):
		return nil
	case l.mode == AppMode && u.Scheme == "app":
		return nil
	case u.Scheme == "":
		return fmt.Errorf("URLs without a scheme cannot be opened in %s mode", l.mode)
	}
	return fmt.Errorf("%s: URLs cannot be opened in %s mode", u.Scheme, l.mode)
}

// load loads the document asked for, or an error page instead. It returns
// the fragment to show: the one of the last redirect that had one, else
// the one of the request (spec section 7.4).
func (l *loader) load(ctx context.Context, req request) (*document, string) {
	data, final, err := l.fetch(ctx, req)
	if err != nil {
		return newDocument(withoutFragment(req.url), errorPage(req.url, err)), req.url.Fragment
	}
	fragment := req.url.Fragment
	if final.Fragment != "" {
		fragment = final.Fragment
	}
	return newDocument(withoutFragment(final), data), fragment
}

func (l *loader) fetch(ctx context.Context, req request) ([]byte, *url.URL, error) {
	if err := l.allowed(req.url); err != nil {
		return nil, nil, err
	}
	switch req.url.Scheme {
	case "file":
		data, err := loadFile(req.url)
		return data, req.url, err
	case "app":
		data, err := l.fetchApp(ctx, req)
		return data, req.url, err
	}
	return l.fetchHTTP(ctx, req)
}

// fetchApp asks the source for a document.
func (l *loader) fetchApp(ctx context.Context, req request) ([]byte, error) {
	if l.source == nil {
		return nil, errors.New("no application answers app: URLs")
	}
	method, params := http.MethodGet, url.Values{}
	if req.post {
		method = http.MethodPost
		data, err := url.ParseQuery(req.data)
		if err != nil {
			return nil, fmt.Errorf("invalid form data: %w", err)
		}
		params = data
	}
	for name, values := range req.url.Query() {
		params[name] = append(params[name], values...)
	}
	return l.source(ctx, method, req.url.Path, params)
}

// loadFile reads the document at a file: URL (spec section 7.3); the query
// is ignored.
func loadFile(u *url.URL) ([]byte, error) {
	if u.Host != "" && u.Host != "localhost" {
		return nil, errors.New("file URLs on other hosts are not supported")
	}
	return os.ReadFile(filepath.FromSlash(u.Path))
}

// fetchHTTP sends an HTTP request and turns the response into document
// source (spec sections 7.4 and 7.5). It returns the URL of the response.
func (l *loader) fetchHTTP(ctx context.Context, req request) ([]byte, *url.URL, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if req.post {
		method, body = http.MethodPost, strings.NewReader(req.data)
	}
	hr, err := http.NewRequestWithContext(ctx, method, withoutFragment(req.url).String(), body)
	if err != nil {
		return nil, nil, err
	}
	hr.Header.Set("Accept", "text/tuiml, text/plain;q=0.5")
	hr.Header.Set("User-Agent", "tuiml/0.1")
	if req.post {
		hr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := l.client.Do(hr)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err // the error page shows the URL already
		}
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize+1))
	if err != nil {
		return nil, nil, fmt.Errorf("reading the response: %w", err)
	}
	if len(data) > maxBodySize {
		return nil, nil, fmt.Errorf("the document is larger than %d MiB", maxBodySize>>20)
	}
	if resp.StatusCode >= 300 && len(bytes.TrimSpace(data)) == 0 {
		return nil, nil, fmt.Errorf("the server answered %s", resp.Status)
	}
	final := resp.Request.URL
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		return data, final, nil
	}
	media, _, err := mime.ParseMediaType(ct)
	switch {
	case err != nil:
		return nil, nil, fmt.Errorf("invalid content type %q", ct)
	case media == "text/tuiml":
		return data, final, nil
	case strings.HasSuffix(final.Path, ".tuiml") && guessable[media]:
		return data, final, nil
	case media == "text/plain":
		return plainPage(data), final, nil
	}
	return nil, nil, fmt.Errorf("documents of type %s cannot be shown", media)
}

// guessable holds the media types that servers which do not know the
// .tuiml extension send for TUIML documents (spec section 7.5).
var guessable = map[string]bool{
	"application/octet-stream": true,
	"text/html":                true,
	"text/plain":               true,
}

func withoutFragment(u *url.URL) *url.URL {
	c := *u
	c.Fragment, c.RawFragment = "", ""
	return &c
}

var markupEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// plainPage returns a document that shows text as the content of a pre
// element.
func plainPage(text []byte) []byte {
	return []byte("<pre>\n" + markupEscaper.Replace(string(text)) + "</pre>")
}

// errorPage returns a document explaining why u could not be loaded.
func errorPage(u *url.URL, err error) []byte {
	return []byte(fmt.Sprintf(`<!tuiml>
<title>Error</title>
<style>h1 { color: red; }</style>
<h1>Cannot open page</h1>
<p><code>%s</code>
<p>%s
<p>Press Alt+Left to go back.
`, markupEscaper.Replace(u.String()), markupEscaper.Replace(err.Error())))
}

// Target returns the URL to open for a command-line argument and the mode
// it selects: an http: or https: URL selects web mode, and anything else is
// a file path, which selects file mode.
func Target(arg string) (*url.URL, Mode, error) {
	if u, err := url.Parse(arg); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		if u.Host == "" {
			return nil, WebMode, fmt.Errorf("%s: URL without a host", arg)
		}
		return u, WebMode, nil
	}
	u, err := FileURL(arg)
	return u, FileMode, err
}

// Fetch returns the source of the document at u as the browser would show
// it, or an error if it cannot be loaded in the mode.
func Fetch(ctx context.Context, u *url.URL, mode Mode) ([]byte, error) {
	data, _, err := newLoader(mode).fetch(ctx, get(u))
	return data, err
}
