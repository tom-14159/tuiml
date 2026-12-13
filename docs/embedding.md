# Embedding the browser in a Go application

The Go package `tuiml` (`github.com/tom-14159/tuiml/src`) runs the TUIML browser inside your own
program. Instead of reading files or talking to a web server, the browser
asks your program for each document: your handler answers every link
followed and form sent with a TUIML document. This is the browser's
**app mode** (spec section 7.6).

```go
package main

import (
	"html"
	"log"

	"github.com/tom-14159/tuiml/src" // package tuiml
)

func handler(b *tuiml.Browser, method, url string, params tuiml.Params) {
	switch url {
	case "/init.tuiml":
		b.Render(`<title>Hello</title>
<form method=post action=greet>
<label>Name <input name=name autofocus></label> <button>Greet</button>
</form>`)
	case "/greet":
		b.Render(`<p>Hello, ` + html.EscapeString(params.Get("name")) + `!`)
	default:
		b.Render(`<title>Not found</title><p>No page at ` + html.EscapeString(url))
	}
}

func main() {
	if err := tuiml.NewBrowser(handler).Run("init.tuiml"); err != nil {
		log.Fatal(err)
	}
}
```

The module is `github.com/tom-14159/tuiml/src`: Go code lives in the
repository's `src/` directory, and the package in it is named `tuiml`. Add it
to your module with:

```sh
go get github.com/tom-14159/tuiml/src
```

Its releases are tagged with the directory as a prefix, such as `src/v0.1.0`.

## API

- `NewBrowser(h Handler) *Browser` returns a browser that asks `h` for its
  documents.
- `(*Browser) Run(start string) error` shows the document at `start` and runs
  the browser in the terminal until the user quits, with Ctrl+Q or a
  `quit()` action. It returns an error if the terminal cannot be used.
- `(*Browser) Render(doc string)` shows a TUIML document (see below).
- `Handler` is `func(b *Browser, method, url string, params Params)`.
- `Params` holds the parameters of a request (see below).

## Requests

URLs in app mode look like paths. `Run("init.tuiml")` asks for
`/init.tuiml`. Relative links and form actions resolve against the URL of
the page they are on, so a link `list?page=2` on `/init.tuiml` asks for
`/list`. The status bar shows URLs the same way.

The handler gets:

- `method`: `GET`, or `POST` for a form with `method="post"`.
- `url`: the path, such as `/list`, without the query or the fragment.
- `params`: the parameters of the request: the form data, for a `POST`,
  followed by the query of the URL. A name can occur more than once, for
  example for checkboxes that share it:

  ```go
  name := params.Get("name")          // the first value, or ""
  colors := params.GetAll("color[]")  // all values in order, or nil
  agreed := params.Exists("agree")    // whether the name occurs at all
  ```

  Since the form data comes first, `Get` prefers it to the query, as
  `net/http` does. `Exists` is true for a name with an empty value too;
  an unchecked checkbox is not sent at all. Names have no special syntax:
  `color[]` is just a name.

The handler must call `Render` with the document to show. If it does not,
or if it panics, the browser shows an error page instead. Iframes ask the
handler for their documents in the same way, and so do F5 (reload) and a
form sent again.

The handler runs on a goroutine of its own, not on the goroutine that
draws the screen, so a slow handler does not freeze the browser: the status
bar says what is loading, and Escape stops waiting for it. Requests are
handled one at a time.

Only `app:` URLs can be opened: a link to an `http:` URL or a file shows an
error page.

## Updating the page shown

`Render` called while no handler is running, from any goroutine, replaces
the document of the page shown. The page keeps its URL, its history entry,
its scroll position and the focus, where the new document allows. Form
controls show the values of the new document, so text the user typed and
your program does not render again is lost. Use it for pages that change on
their own:

```go
case "/clock":
	b.Render(clock())
	go func() {
		for range time.Tick(time.Second) {
			b.Render(clock())
		}
	}()
```

Such updates do not wait for the screen to be redrawn; if several arrive
before it is, only the last one is shown. Note that while a handler is
running, every call of `Render` answers its request, even one from another
goroutine.

`Render` does nothing while the browser is not running.

## Templates

Use `html/template` to build pages. It escapes every value it puts into a
page as for HTML, and TUIML decodes the same character references in text,
attribute values and `textarea` (spec sections 2.4 and 2.6). A title such as
`Live <at> "Leeds"` then shows as typed, and data from users cannot add
markup of its own: a link, a button with `onclick="quit()"`, or a form that
posts to your program.

Two of its HTML rules need care:

- It escapes a `<!tuiml>` declaration, which then shows as text. The
  declaration is optional, so leave it out, or pass it in as a trusted
  value:

  ```go
  tmpl := template.Must(template.New("page").Parse(`{{.Decl}}
  <title>{{.Title}}</title>`))
  tmpl.Execute(w, map[string]any{
  	"Decl":  template.HTML("<!tuiml 0.1>"),
  	"Title": title,
  })
  ```

- It treats attributes whose names start with `on` as JavaScript, so
  values in `onclick` are escaped for JavaScript: with an `ID` of 3,
  `onclick="open(#d{{.ID}})"` becomes `open(#d 3 )`. Keep template actions out of `onclick`; static
  actions such as `onclick="open(#confirm)"` are left as they are.

`text/template` has neither problem, but it escapes nothing: a `<` in a
value starts an element. Use it only for values you trust, or pipe every
value through its `html` function (`{{.Title | html}}`), knowing that a
value you forget is not escaped.
