package browser

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/tom-14159/tuiml/src/internal/action"
	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/form"
)

// openDialog opens dialog d of frame f on top of the frame's other dialogs,
// or moves it to the top if it is already open, and focuses its initial
// element (spec section 3.9).
func (v *pageView) openDialog(f *frame, d *dom.Node) {
	v.popup = nil
	for i, l := range f.layers[1:] {
		if l.dialog == d {
			f.layers = append(append(f.layers[:i+1:i+1], f.layers[i+2:]...), l)
			v.localFocus(f, l.focus)
			return
		}
	}
	l := &layer{dialog: d, focus: -1, back: f.top().focusedNode(), init: true}
	f.layers = append(f.layers, l)
	if f.width > 0 {
		v.layout(f, l)
		f.link()
	}
}

// closeDialog closes dialog d of frame f if it is open. If it was the
// topmost one, the focus returns to the element that had it when d opened,
// or else goes to the first focusable element of the new top layer.
func (v *pageView) closeDialog(f *frame, d *dom.Node) {
	for i, l := range f.layers[1:] {
		if l.dialog != d {
			continue
		}
		wasTop := l == f.top()
		f.layers = append(f.layers[:i+1:i+1], f.layers[i+2:]...)
		if !wasTop {
			return
		}
		v.popup = nil
		if f.top().page == nil {
			return
		}
		j := f.top().index(l.back)
		if j < 0 {
			j = f.initialFocus(false)
		}
		v.localFocus(f, j)
		v.reveal = true
		return
	}
}

// runActions runs the onclick actions of element n of frame f (spec
// section 9.4) and reports the ones that cannot run. It returns false if
// an action quit the browser, so nothing else should run.
func (v *pageView) runActions(f *frame, n *dom.Node) bool {
	src, ok := n.Attr("onclick")
	if !ok {
		return true
	}
	actions, problems := action.Parse(src)
	defer func() {
		if len(problems) > 0 && v.onMessage != nil {
			v.onMessage(strings.Join(problems, "; "))
		}
	}()
	for _, a := range actions {
		if a.Name == "quit" {
			if v.onQuit != nil {
				v.onQuit()
			}
			return false
		}
		if p := v.runAction(f, n, a); p != "" {
			problems = append(problems, p)
		}
	}
	return true
}

// runAction runs one action of element n of frame f; ids are looked up in
// the frame's document. It returns a description of the problem if the
// action cannot run.
func (v *pageView) runAction(f *frame, n *dom.Node, a action.Action) string {
	var target *dom.Node
	if a.Target != "" {
		target = f.doc.dom.ByID(a.Target)
		if target == nil {
			return fmt.Sprintf("action %s ignored: no element with id %q", a, a.Target)
		}
	}
	switch a.Name {
	case "open", "close":
		if target == nil {
			// close(): the enclosing dialog, or the topmost one.
			if target = n.Closest("dialog"); target == nil {
				target = f.top().dialog
			}
			if target == nil {
				return ""
			}
		}
		if !target.IsElement("dialog") {
			return fmt.Sprintf("action %s ignored: #%s is not a dialog", a, a.Target)
		}
		if a.Name == "open" {
			v.openDialog(f, target)
		} else {
			v.closeDialog(f, target)
		}
	case "focus":
		v.focusNode(f, target)
	}
	return ""
}

// accessKey handles event if it is an access key (spec section 9.3), and
// reports whether it was. The keys of the focused document are tried
// first, then those of the documents that contain it.
func (v *pageView) accessKey(event *tcell.EventKey) bool {
	editing := false
	if c := v.focusedControl(); c != nil && c.Editable() {
		editing = true
	}
	for f := v.focusFrame(); f != nil; f = f.parent {
		if v.accessKeyIn(f, event, editing) {
			return true
		}
	}
	return false
}

// accessKeyIn handles event if it is the access key of an element in the
// top layer of frame f.
func (v *pageView) accessKeyIn(f *frame, event *tcell.EventKey, editing bool) bool {
	t := f.top()
	scope := t.dialog
	if scope == nil {
		scope = f.doc.dom.Body
	}
	if scope == nil || t.page == nil {
		return false
	}
	var found *dom.Node
	viaLabel := false
	var walk func(n *dom.Node) bool
	walk = func(n *dom.Node) bool {
		for _, el := range n.Children {
			if el.Type != dom.ElementNode || el.IsElement("dialog") {
				continue
			}
			if spec, ok := el.Attr("accesskey"); ok {
				if k, ok := parseAccessKey(spec); ok && !(editing && k.plain()) && k.matches(event) {
					target := el
					if el.IsElement("label") {
						target = f.doc.forms.LabelTarget(f.doc.dom, el)
					}
					if t.index(target) >= 0 && !target.IsElement("iframe") {
						found, viaLabel = target, target != el
						return true
					}
				}
			}
			if walk(el) {
				return true
			}
		}
		return false
	}
	if !walk(scope) {
		return false
	}
	v.setFocus(f, t.index(found))
	v.reveal = true
	if viaLabel {
		return true // a label only focuses its control
	}
	switch c := f.doc.forms.Control(found); {
	case c == nil, c.Kind == form.Submit, c.Kind == form.Reset, c.Kind == form.Button,
		c.Kind == form.Checkbox, c.Kind == form.Radio:
		v.activate()
	}
	return true
}
