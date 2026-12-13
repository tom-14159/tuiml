package render

import (
	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
	"github.com/tom-14159/tuiml/src/internal/style"
)

// measure runs f, which lays content out only to measure it, and then
// undoes what laying out changes: it drops the focusable elements found
// and restores the scroll offsets of the controls. While measuring,
// content is not aligned.
func (l *layouter) measure(f func()) {
	focusables := len(l.focusables)
	controls := l.forms.Controls()
	saved := make([]form.Control, len(controls))
	for i, c := range controls {
		saved[i] = *c
	}
	measuring := l.measuring
	l.measuring = true
	f()
	l.measuring = measuring
	for i, c := range controls {
		*c = saved[i]
	}
	l.focusables = l.focusables[:focusables]
}

// prefWidth returns the width a box needs to show its content without
// wrapping, at most limit (spec section 4.3).
func (l *layouter) prefWidth(ch boxChild, limit int) int {
	w := 0
	l.measure(func() {
		if ch.node == nil {
			w = linesWidth(l.inline(ch.text, ch.text[0].Parent, max(limit, 1), false))
			return
		}
		w = l.nodeWidth(ch.node, limit)
	})
	return min(w, limit)
}

// nodeWidth returns the width element n needs to show its content without
// wrapping, border and padding included.
func (l *layouter) nodeWidth(n *dom.Node, limit int) int {
	st := l.styles.Of(n)
	frame := frameWidth(st)
	inner := max(limit-frame, 1)
	switch n.Name {
	case "flex", "iframe":
		return frame
	case "grid":
		plan := l.planGrid(n, l.boxChildren(n), inner)
		cols, _ := n.Attr("columns")
		for _, t := range parseTracks(cols) {
			if !t.auto && t.shares > 0 {
				return frame
			}
		}
		return frame + sum(plan.widths)
	}
	if st.Display == style.DisplayInline || !hasFullWidthLines(l.styles, n) {
		return frame + linesWidth(l.boxContent(n, inner))
	}
	// Bordered boxes inside are as wide as the space they get: measure
	// the blocks inside one by one instead.
	w := 0
	var run []*dom.Node
	flush := func() {
		if len(run) > 0 {
			w = max(w, linesWidth(l.inline(run, n, inner, n.Name == "pre")))
			run = nil
		}
	}
	for _, c := range n.Children {
		if c.Type == dom.ElementNode {
			cst := l.styles.Of(c)
			if skipped(c, cst) {
				continue
			}
			if cst.Display == style.DisplayBlock {
				flush()
				w = max(w, l.nodeWidth(c, inner))
				continue
			}
		}
		run = append(run, c)
	}
	flush()
	return frame + w
}

// hasFullWidthLines reports whether an element inside n is drawn across
// all the width it gets, whatever its content: a box with a border, a
// rule, or a flex, grid or iframe.
func hasFullWidthLines(styles style.Styles, n *dom.Node) bool {
	for _, c := range n.Children {
		if c.Type != dom.ElementNode {
			continue
		}
		st := styles.Of(c)
		if skipped(c, st) {
			continue
		}
		switch {
		case st.Border != style.BorderNone,
			c.Name == "hr", c.Name == "flex", c.Name == "grid", c.Name == "iframe":
			return true
		case hasFullWidthLines(styles, c):
			return true
		}
	}
	return false
}

// prefHeight returns the number of lines a box needs to show its content at
// the given width (spec section 4.3).
func (l *layouter) prefHeight(ch boxChild, width int) int {
	h := 0
	l.measure(func() {
		if ch.node == nil {
			h = len(l.inline(ch.text, ch.text[0].Parent, max(width, 1), false))
			return
		}
		n := ch.node
		st := l.styles.Of(n)
		frame := frameHeight(st)
		switch n.Name {
		case "flex", "iframe":
			h = frame
		case "grid":
			h = frame
			if gh, ok := l.gridHeight(n, width); ok {
				h = gh
			}
		case "table":
			h = frame + len(l.table(n, innerWidth(st, width), -1))
		default:
			h = frame + len(l.boxContent(n, innerWidth(st, width)))
		}
	})
	return h
}

// linesWidth returns the width of the widest line, without trailing
// spaces.
func linesWidth(lines []Line) int {
	w := 0
	for _, ln := range lines {
		gs := ln.Glyphs
		for len(gs) > 0 && gs[len(gs)-1].R == ' ' && len(gs[len(gs)-1].Comb) == 0 {
			gs = gs[:len(gs)-1]
		}
		w = max(w, glyphsWidth(gs))
	}
	return w
}

// frameWidth returns the cells border and padding take horizontally.
func frameWidth(st *style.Style) int {
	b := 0
	if st.Border != style.BorderNone {
		b = 2
	}
	return b + st.Padding[1] + st.Padding[3]
}

// frameHeight returns the lines border and padding take vertically.
func frameHeight(st *style.Style) int {
	b := 0
	if st.Border != style.BorderNone {
		b = 2
	}
	return b + st.Padding[0] + st.Padding[2]
}
