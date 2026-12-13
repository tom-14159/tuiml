package render

import (
	"strings"
	"testing"
)

func TestIframePanes(t *testing.T) {
	tests := []struct {
		name string
		src  string
		// want size of the frame pane, its position in the root pane, and
		// the root pane's text
		w, h, top, left int
		text            string
	}{
		{"flow default height", `<a href=x>a</a><iframe src=f></iframe><a href=y>b</a>`,
			12, 4, 1, 0, "a|||||b"},
		{"flow with height and border", `<iframe src=f height=1 style="border: single" title=T></iframe>`,
			10, 1, 1, 1, "┌─T────────┐|│          │|└──────────┘"},
		{"grid cell", `<grid columns="4 *" rows="2"><p>x<iframe src=f></iframe></grid>`,
			8, 2, 0, 4, "x|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := layoutSize(t, tt.src, 12, 4)
			var frame *Pane
			for _, pane := range p.Panes {
				if pane.Frame != nil {
					frame = pane
				}
			}
			if frame == nil {
				t.Fatal("no frame pane")
			}
			if frame.Width != tt.w || frame.Height != tt.h {
				t.Errorf("frame size %d×%d, want %d×%d", frame.Width, frame.Height, tt.w, tt.h)
			}
			if frame.Top != tt.top || frame.Left != tt.left {
				t.Errorf("frame at %d,%d, want %d,%d", frame.Top, frame.Left, tt.top, tt.left)
			}
			if got := strings.Join(p.Snapshot(), "|"); got != tt.text {
				t.Errorf("text %q, want %q", got, tt.text)
			}
			// The iframe is in the focus order, with its pane.
			found := false
			for _, f := range p.Focusables {
				if f.Node == frame.Frame {
					found = f.Pane == frame
				}
			}
			if !found {
				t.Error("iframe not focusable at its pane")
			}
		})
	}
}
