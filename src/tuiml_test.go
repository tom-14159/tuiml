package tuiml

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestServe(t *testing.T) {
	tests := []struct {
		name    string
		handler Handler
		want    string // the document, or the error
	}{
		{"render", func(b *Browser, method, url string, params Params) {
			b.Render("<p>" + method + " " + url + " " + params.Get("q"))
		}, "<p>POST /find a"},
		{"last render wins", func(b *Browser, _, _ string, _ Params) {
			b.Render("<p>one")
			b.Render("<p>two")
		}, "<p>two"},
		{"empty document", func(b *Browser, _, _ string, _ Params) {
			b.Render("")
		}, ""},
		{"no render", func(*Browser, string, string, Params) {},
			"error: the application did not render a document"},
		{"panic", func(*Browser, string, string, Params) { panic("boom") },
			"error: the application failed: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBrowser(tt.handler)
			doc, err := b.serve(context.Background(), "POST", "/find", url.Values{"q": {"a", "b"}})
			got := string(doc)
			if err != nil {
				got = "error: " + err.Error()
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if b.response != nil {
				t.Error("the response is still set after the handler")
			}
		})
	}
}

func TestParams(t *testing.T) {
	p := Params{url.Values{"color[]": {"red", "blue"}, "agree": {""}}}
	if got := p.Get("color[]"); got != "red" {
		t.Errorf("Get = %q, want the first value", got)
	}
	if got := p.Get("missing"); got != "" {
		t.Errorf("Get of a missing name = %q", got)
	}
	all := p.GetAll("color[]")
	if strings.Join(all, ",") != "red,blue" {
		t.Errorf("GetAll = %q", all)
	}
	all[0] = "changed"
	if p.Get("color[]") != "red" {
		t.Error("changing the result of GetAll changed the params")
	}
	if p.GetAll("missing") != nil {
		t.Error("GetAll of a missing name is not nil")
	}
	if !p.Exists("agree") || p.Exists("missing") {
		t.Error("Exists is wrong")
	}
	var zero Params
	if zero.Get("x") != "" || zero.GetAll("x") != nil || zero.Exists("x") {
		t.Error("the zero Params is not empty")
	}
}

func TestRenderOutsideHandler(t *testing.T) {
	b := NewBrowser(func(*Browser, string, string, Params) {})
	b.Render("<p>not running") // does nothing

	var shown []string
	b.update = func(doc []byte) { shown = append(shown, string(doc)) }
	b.Render("<p>update")
	if strings.Join(shown, "|") != "<p>update" {
		t.Errorf("shown %q", shown)
	}
}

// TestRun runs the browser on a simulated screen: the handler answers the
// first request, and Render from another goroutine updates the page.
func TestRun(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(30, 5)
	app := tview.NewApplication().SetScreen(screen)

	b := NewBrowser(func(b *Browser, method, url string, _ Params) {
		b.Render("<title>Start</title><p>" + method + " " + url)
	})
	done := make(chan error, 1)
	go func() { done <- b.run(app, "init.tuiml") }()

	// shown reads the screen on the goroutine of the user interface, which
	// draws on it.
	shown := func() (text string) {
		app.QueueUpdate(func() { text = screenText(screen) }) // waits for it
		return text
	}
	waitFor := func(want string) {
		t.Helper()
		var text string
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if text = shown(); strings.Contains(text, want) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("screen does not show %q:\n%s", want, text)
	}
	waitFor("GET /init.tuiml")
	b.Render("<title>Start</title><p>Updated")
	waitFor("Updated")

	app.Stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if b.update != nil {
		t.Error("Render still updates after Run returned")
	}
}

func screenText(s tcell.SimulationScreen) string {
	cells, w, h := s.GetContents()
	var sb strings.Builder
	for y := range h {
		for x := range w {
			if r := cells[y*w+x].Runes; len(r) > 0 {
				sb.WriteRune(r[0])
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}
