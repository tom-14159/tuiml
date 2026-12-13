package render

import "github.com/tom-14159/tuiml/src/internal/style"

func isSpaceGlyph(g Glyph) bool { return g.R == ' ' && !g.keep }

// wrapGlyphs splits a glyph sequence into lines of at most width cells. Hard
// breaks always end a line. pre keeps spaces at the start and end of lines.
func wrapGlyphs(glyphs []Glyph, width int, mode style.Wrap, pre bool) []Line {
	var paras [][]Glyph
	start := 0
	for i, g := range glyphs {
		if g.R == breakRune {
			paras = append(paras, glyphs[start:i])
			start = i + 1
		}
	}
	paras = append(paras, glyphs[start:])

	var lines []Line
	for i, p := range paras {
		var pl []Line
		switch mode {
		case style.WrapNone:
			if !pre {
				p = trimSpaces(p)
			}
			if len(p) > 0 {
				pl = []Line{{Glyphs: truncate(p, width, false)}}
			}
		case style.WrapChar:
			pl = wrapChars(p, width, pre)
		default:
			pl = wrapWords(p, width, pre)
		}
		// An empty paragraph between two breaks is an empty line; one at
		// the very end is nothing.
		if len(pl) == 0 && i < len(paras)-1 {
			pl = []Line{{}}
		}
		lines = append(lines, pl...)
	}
	return lines
}

func wrapWords(p []Glyph, width int, pre bool) []Line {
	var (
		lines   []Line
		cur     []Glyph
		w       int
		pending []Glyph // spaces before the next word
		first   = true
	)
	emit := func() {
		lines = append(lines, Line{Glyphs: cur})
		cur, w, pending, first = nil, 0, nil, false
	}
	for i := 0; i < len(p); {
		j := i
		if isSpaceGlyph(p[i]) {
			for j < len(p) && isSpaceGlyph(p[j]) {
				j++
			}
			if w > 0 || (pre && first) {
				pending = append(pending, p[i:j]...)
			}
			i = j
			continue
		}
		for j < len(p) && !isSpaceGlyph(p[j]) {
			j++
		}
		word := p[i:j]
		i = j

		ww, sw := glyphsWidth(word), glyphsWidth(pending)
		if w+sw+ww <= width {
			cur = append(cur, pending...)
			cur = append(cur, word...)
			w += sw + ww
			pending = nil
			continue
		}
		if w > 0 {
			emit()
		}
		pending = nil
		if ww <= width || word[0].keep {
			// A control wider than the line is not split; it is cut at
			// the edge instead.
			cur = append(cur, word...)
			w = ww
			continue
		}
		// The word is longer than a line: break it at the width.
		for _, g := range word {
			if w+g.W > width && w > 0 {
				emit()
			}
			cur = append(cur, g)
			w += g.W
		}
	}
	if w > 0 {
		emit()
	}
	return lines
}

func wrapChars(p []Glyph, width int, pre bool) []Line {
	var lines []Line
	var cur []Glyph
	w := 0
	first := true
	emit := func() {
		if !pre {
			cur = trimSpaces(cur)
		}
		lines = append(lines, Line{Glyphs: cur})
		cur, w, first = nil, 0, false
	}
	for _, g := range p {
		if w+g.W > width && w > 0 {
			emit()
		}
		if w == 0 && isSpaceGlyph(g) && !(pre && first) {
			continue
		}
		cur = append(cur, g)
		w += g.W
	}
	if w > 0 {
		emit()
	}
	return lines
}

func trimSpaces(gs []Glyph) []Glyph {
	for len(gs) > 0 && isSpaceGlyph(gs[0]) {
		gs = gs[1:]
	}
	for len(gs) > 0 && isSpaceGlyph(gs[len(gs)-1]) {
		gs = gs[:len(gs)-1]
	}
	return gs
}
