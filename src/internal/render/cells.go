package render

import (
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tom-14159/tuiml/src/internal/style"
)

var widthCache sync.Map

// runeWidth returns the number of cells r takes: 0 for combining and control
// characters, 2 for wide characters, else 1.
func runeWidth(r rune) int {
	if r < 0x7f {
		if r < 0x20 {
			return 0
		}
		return 1
	}
	if w, ok := widthCache.Load(r); ok {
		return w.(int)
	}
	w := tview.TaggedStringWidth(tview.Escape(string(r)))
	widthCache.Store(r, w)
	return w
}

func glyphsWidth(gs []Glyph) int {
	w := 0
	for _, g := range gs {
		w += g.W
	}
	return w
}

// textGlyphs converts s to glyphs, dropping control characters.
func textGlyphs(s string, st tcell.Style) []Glyph {
	var gs []Glyph
	for _, r := range s {
		if unicode.IsControl(r) {
			continue // never sent to the terminal
		}
		w := runeWidth(r)
		switch {
		case w > 0:
			gs = append(gs, Glyph{R: r, W: w, Style: st})
		case len(gs) > 0:
			gs[len(gs)-1].Comb = append(gs[len(gs)-1].Comb, r)
		}
	}
	return gs
}

func repeat(r rune, n int, st tcell.Style) []Glyph {
	gs := make([]Glyph, 0, max(n, 0))
	for i := 0; i < n; i++ {
		gs = append(gs, Glyph{R: r, W: 1, Style: st})
	}
	return gs
}

func spaces(n int, st tcell.Style) []Glyph { return repeat(' ', n, st) }

// truncate cuts gs to at most width cells. If ellipsis is set and something
// was cut, the last cell becomes "…".
func truncate(gs []Glyph, width int, ellipsis bool) []Glyph {
	w := 0
	for i, g := range gs {
		if w+g.W > width {
			out := gs[:i:i]
			if ellipsis && width > 0 {
				for glyphsWidth(out) > width-1 {
					out = out[:len(out)-1]
				}
				out = append(out, Glyph{R: '…', W: 1, Style: g.Style})
			}
			return out
		}
		w += g.W
	}
	return gs
}

// fit truncates or pads gs to exactly width cells.
func fit(gs []Glyph, width int, fill tcell.Style) []Glyph {
	gs = truncate(gs, width, false)
	out := make([]Glyph, 0, width)
	out = append(out, gs...)
	return append(out, spaces(width-glyphsWidth(gs), fill)...)
}

// align pads gs on the left for center or right alignment within width.
func align(gs []Glyph, width int, a style.Align, fill tcell.Style) []Glyph {
	pad := width - glyphsWidth(gs)
	switch {
	case pad <= 0 || a == style.AlignLeft:
		return gs
	case a == style.AlignCenter:
		pad /= 2
	}
	return append(spaces(pad, fill), gs...)
}

func toColor(c style.Color) tcell.Color {
	switch c.Kind {
	case style.ColorNamed:
		return tcell.PaletteColor(int(c.Value))
	case style.ColorRGB:
		return tcell.NewHexColor(int32(c.Value))
	}
	return tcell.ColorDefault
}

// fillStyle is the style for empty cells of an element: its colors without
// text attributes.
func fillStyle(st *style.Style) tcell.Style {
	return tcell.StyleDefault.Foreground(toColor(st.Color)).Background(toColor(st.Background))
}

// textStyle is the style for the text of an element.
func textStyle(st *style.Style) tcell.Style {
	a := st.Text
	return fillStyle(st).
		Bold(a&style.Bold != 0).
		Dim(a&style.Dim != 0).
		Italic(a&style.Italic != 0).
		Underline(a&style.Underline != 0).
		StrikeThrough(a&style.Strike != 0).
		Reverse(a&style.Reverse != 0).
		Blink(a&style.Blink != 0)
}

// size is a length in the size syntax of spec section 4.1.
type size struct {
	cells  int // fixed size, when shares is 0
	shares int // proportional size
}

// parseSize parses "N", "*" or "N*".
func parseSize(s string) (size, bool) {
	s = strings.TrimSpace(s)
	if n, ok := strings.CutSuffix(s, "*"); ok {
		if n == "" {
			return size{shares: 1}, true
		}
		v, err := strconv.Atoi(n)
		if err != nil || v < 1 {
			return size{}, false
		}
		return size{shares: v}, true
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return size{}, false
	}
	return size{cells: v}, true
}
