package render

import (
	"strings"
	"testing"
)

func TestGridAutoSizes(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"form", `<form><grid columns="auto *">
<label for=a>Label</label> <input id=a size=5>
<label for=b>Long label</label> <input id=b size=5>
</grid></form><p>after`,
			"Label     [     ]|Long label[     ]|after"},
		{"right-aligned labels", `<style>label { align: right; }</style><grid columns="auto *">
<label>ab</label><div>x</div><label>abcd</label><div>y</div></grid>`,
			"  abx|abcdy"},
		{"auto row wraps at its column width", `<grid columns="3 *"><div>aaa bbb</div><div>x</div></grid><p>z`,
			"aaax|bbb|z"},
		{"bordered box", `<grid columns="auto *"><div style="border: single">ab</div><div>x</div></grid>`,
			"┌──┐x|│ab│|└──┘"},
		{"padding counts", `<grid columns="auto auto"><div style="padding: 0 1">a</div><div>b</div></grid>`,
			" a b"},
		{"spans do not count", `<grid columns="auto auto"><div colspan=2>wide</div><div>a</div><div>b</div></grid>`,
			"wi|de|ab"},
		{"added rows after declared ones", `<grid rows="1" columns="2 2"><div>a</div><div>b</div><div>c</div></grid><p>z`,
			"a b|c|z"},
		{"explicit position adds rows", `<grid columns="2 2"><div row=1 col=1>d</div><div>a</div></grid>`,
			"a|  d"},
		{"nested grid", `<grid columns="auto *"><grid columns="auto auto"><div>ab</div><div>c</div></grid><div>x</div></grid>`,
			"abcx"},
		{"fixed rows", `<grid rows="1 1" columns="*"><div>a</div><div>b</div></grid><p>z`,
			"a|b|z"},
		{"star row fills the viewport", `<grid rows="*" columns="*"><div>a</div></grid>`,
			"a|||"},
		{"height attribute wins", `<grid columns="*" height=3><div>a</div></grid><p>z`,
			"a|||z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := layoutSize(t, tt.src, 20, 4)
			if got := strings.Join(p.Snapshot(), "|"); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestGridMeasuringHasNoSideEffects(t *testing.T) {
	p := layoutSize(t, `<grid columns="auto *">
<label for=a>A</label> <input id=a>
<label for=b>B</label> <a id=b href=x>link</a>
</grid>`, 20, 4)
	if len(p.Focusables) != 2 {
		t.Fatalf("%d focusables, want 2", len(p.Focusables))
	}
	for i, f := range p.Focusables {
		if f.Pane == nil {
			t.Errorf("focusable %d (%s) has no pane", i, f.Node.Name)
		}
	}
}
