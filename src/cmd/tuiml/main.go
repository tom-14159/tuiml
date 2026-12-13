// Command tuiml is a terminal browser for TUIML documents.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"

	"github.com/rivo/tview"
	"github.com/spf13/pflag"

	"github.com/tom-14159/tuiml/src/internal/browser"
	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/parser"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := pflag.NewFlagSet("tuiml", pflag.ContinueOnError)
	flags.SetOutput(stderr)
	dump := flags.Bool("dump", false, "print the parsed document tree and diagnostics instead of showing the page")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: tuiml [flags] FILE|URL\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	arg := flags.Arg(0)
	u, mode, err := browser.Target(arg)
	if err != nil {
		fmt.Fprintf(stderr, "tuiml: %v\n", err)
		return 1
	}

	if !*dump {
		return browse(u, mode, stderr)
	}
	data, err := browser.Fetch(context.Background(), u, mode)
	if err != nil {
		fmt.Fprintf(stderr, "tuiml: %s: %v\n", arg, err)
		return 1
	}
	doc, diags := parser.Parse(data)

	fmt.Fprint(stdout, dom.Dump(doc.Root))
	for _, d := range diags {
		fmt.Fprintf(stderr, "%s:%s\n", arg, d)
	}
	return 0
}

// browse runs the browser on u until the user quits.
func browse(u *url.URL, mode browser.Mode, stderr io.Writer) int {
	app := tview.NewApplication().EnableMouse(true)
	b := browser.New(app, mode)
	b.Open(u)
	if err := app.SetRoot(b.Root(), true).Run(); err != nil {
		fmt.Fprintf(stderr, "tuiml: %v\n", err)
		return 1
	}
	return 0
}
