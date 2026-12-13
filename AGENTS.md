# AGENTS.md

Guidelines for AI coding agents (and humans) working on this Go project.

## Project overview

This project is a terminal browser for **TUIML** (TUI Markup Language), a markup
language for describing text-based user interfaces. TUIML is new: we define it
here, alongside the browser that renders it.

- The TUIML specification lives in `docs/spec/` and is the source of truth for the
  language. The browser implements the spec; it does not define it.
- Any change to TUIML syntax or semantics updates the spec first (or in the same
  change), with examples. Code that disagrees with the spec is a bug in one of them;
  resolve it explicitly rather than letting them drift.
- Keep the spec implementation-neutral: describe what a document means, not how
  tview renders it.
- Example `.tuiml` documents live in `docs/examples/` and double as test fixtures.

## Project layout

```
Makefile            # entry point for all common tasks (build, test, lint, ...)
AGENTS.md
docs/               # project documentation (Markdown)
src/                # Go module github.com/tom-14159/tuiml/src: go.mod, go.sum, all Go code
  tuiml.go          # package tuiml: the API for embedding the browser (docs/embedding.md)
  cmd/tuiml/main.go # browser entry point: flag parsing and wiring only
  internal/         # private application code (preferred default):
    dom/            #   document tree, element categories, serialization
    parser/         #   TUIML source -> dom tree (spec section 5)
    style/          #   style sheets and the cascade (spec section 6)
    form/           #   form control state, submission data (spec section 8)
    action/         #   onclick action lists (spec section 9.4)
    render/         #   layout: dom tree + styles -> lines of terminal cells
    browser/        #   tview app: page view, navigation, history, keys
  testdata/         # fixtures used by tests
```

- All Go code lives under `src/`; nothing Go-related goes in the repository root.
- All documentation lives under `docs/`; only `AGENTS.md`, a short `README.md` and `LICENSE` stay in the root.
  The browser's usage and keys are in `docs/browser.md`; keep it up to date.
- Inside `src/`, only create directories when they are needed.
- One package per directory; the package name matches the directory name.
- Package names are short, lowercase, single words (no `util`, `common`, `helpers`).

## Build, test, lint

Use the root `Makefile` rather than calling `go` directly, so everyone runs the same commands:

```sh
make build    # build bin/tuiml
make test     # go test -race ./...
make vet      # go vet ./...
make fmt      # gofmt -w .
make lint     # vet + check formatting (+ golangci-lint if installed)
make tidy     # go mod tidy
make clean    # remove bin/
```

The Makefile targets run inside `src/` (for example `cd src && go test ./...`). When you add a common task, add it as a Makefile target and list it here.

Run `make test` and `make lint` before considering a change done.

`bin/tuiml --dump FILE|URL` prints the parsed tree and parser diagnostics, which is
handy when checking parser behavior against the spec.

## Code style

- Code must be `gofmt`-formatted (`goimports` for import grouping: stdlib, third-party, local).
- Follow [Effective Go](https://go.dev/doc/effective_go) and the [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments).
- Names: `MixedCaps`, no underscores; acronyms keep a consistent case (`ID`, `URL`, `HTTPServer`).
- Keep exported API small; unexport anything that doesn't need to be public.
- Every exported identifier has a doc comment starting with its name.
- Prefer small interfaces defined where they are consumed; accept interfaces, return concrete types.
- Avoid global mutable state and `init()` side effects.
- Avoid premature abstraction; simple, explicit code beats clever code.

## Errors

- Return errors, don't panic (except for truly unrecoverable programmer errors).
- Wrap with context: `fmt.Errorf("loading config: %w", err)`.
- Error strings are lowercase and have no trailing punctuation.
- Check errors with `errors.Is` / `errors.As`, never by string comparison.
- Handle each error once: either log it or return it, not both.

## Concurrency

- Pass `context.Context` as the first parameter to functions that do I/O or may block.
- Every goroutine has a clear owner and a way to stop.
- Prefer channels for ownership transfer, mutexes for protecting shared state.
- Run tests with `-race` when touching concurrent code.

## Testing

- Tests live next to the code in `_test.go` files.
- Prefer table-driven tests with `t.Run` subtests.
- Use the standard `testing` package; add helpers with `t.Helper()`.
- Tests must be deterministic: no reliance on wall-clock timing, network, or test order.
- Add or update tests with every behavior change or bug fix.

## Dependencies

The approved third-party modules are:

- [`github.com/rivo/tview`](https://github.com/rivo/tview): widgets and layout.
- [`github.com/gdamore/tcell/v2`](https://github.com/gdamore/tcell): terminal handling, keys, colors and styles.
- [`github.com/spf13/pflag`](https://github.com/spf13/pflag): POSIX/GNU-style command-line flags. Use it instead of the standard `flag` package.

Rules:

- Prefer the standard library otherwise; ask before adding any other module.
- Keep `dom`, `parser`, `style`, `form` and `action` free of tview/tcell imports so they can be tested
  without a terminal. Only `render` and `browser` depend on tview and tcell.
- Test rendering with `tcell.NewSimulationScreen` instead of a real terminal.
- Keep `src/go.mod` and `src/go.sum` tidy (`go mod tidy` in `src/`) and commit both.

## Documentation

- Put user and developer docs in `docs/` as Markdown.
- When a change affects behavior, configuration or usage, update the relevant file in `docs/` in the same change.

## Commits

- Small, focused commits with imperative subject lines (e.g. "Add config loader").
- Don't commit generated binaries, secrets, or editor files.

## Releases

The module lives in `src/`, so release tags carry that prefix: `src/v0.1.0`,
not `v0.1.0` (a plain tag is not seen by the Go tools).
