# TUIML

TUIML (TUI Markup Language) is an HTML-like markup language for documents and
applications in a text terminal. This repository holds its specification and
`tuiml`, a terminal browser for it written in Go.

```tuiml
<title>Hello</title>
<h1>Hello, TUIML</h1>
<p>Text wraps to the terminal width. <a href="next.tuiml">Links</a>,
forms, tables, dialogs and <b>flex</b>/<b>grid</b> layouts work too.
```

## The browser

Requires Go 1.24 or later.

```sh
go install github.com/tom-14159/tuiml/src/cmd/tuiml@latest
tuiml page.tuiml                          # a local file
tuiml https://example.com/index.tuiml     # over HTTP
```

To try the examples from a clone, run `make build` and then
`bin/tuiml docs/examples/hello.tuiml`.

## Embedding in a Go program

The browser can also run inside your own program, which answers every link
and form with a TUIML document:

```go
import "github.com/tom-14159/tuiml/src" // package tuiml

func handler(b *tuiml.Browser, method, url string, params tuiml.Params) {
	b.Render(`<title>Hi</title><p>You asked for ` + url)
}

func main() {
	tuiml.NewBrowser(handler).Run("init.tuiml")
}
```

## Documentation

- [Specification](docs/spec/tuiml.md): the language (version 0.1, draft)
- [Browser](docs/browser.md): usage, modes and keys
- [Embedding](docs/embedding.md): the Go API
- [Examples](docs/examples/)
- [AGENTS.md](AGENTS.md): the guide for contributors, people and AI agents alike

## License

[MIT](LICENSE)
