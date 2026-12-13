package form

import (
	"fmt"
	"testing"

	"github.com/tom-14159/tuiml/src/internal/dom"
	"github.com/tom-14159/tuiml/src/internal/parser"
)

func parse(t *testing.T, src string) (*dom.Document, *State) {
	t.Helper()
	doc, _ := parser.Parse([]byte(src))
	return doc, New(doc)
}

func byID(n *dom.Node, id string) *dom.Node {
	if v, _ := n.Attr("id"); v == id && n.Type == dom.ElementNode {
		return n
	}
	for _, c := range n.Children {
		if f := byID(c, id); f != nil {
			return f
		}
	}
	return nil
}

const signup = `<form id=f>
  <input id=user name=user value="Bob">
  <input id=pw type=password name=pw>
  <input type=hidden name=h value=x>
  <input id=news type=checkbox name=news>
  <input id=free type=radio name=plan value=free checked>
  <input id=pro type=radio name=plan value=pro>
  <select id=country name=country><option value=sk>Slovakia<option selected>Czechia</select>
  <textarea id=bio name=bio>
Hi &amp; bye</textarea>
  <input name=off value=1 disabled>
  <input value=no-name>
  <button id=go name=action value=go>Go</button>
  <button name=other value=x>Other</button>
</form>
<input id=outside name=outside value=1>`

func TestInitialState(t *testing.T) {
	doc, s := parse(t, signup)
	c := func(id string) *Control { return s.Control(byID(doc.Root, id)) }
	tests := []struct {
		id    string
		kind  Kind
		check bool
	}{
		{"user", Text, c("user").Value == "Bob" && c("user").Cursor == 0},
		{"pw", Password, c("pw").Value == ""},
		{"news", Checkbox, !c("news").Checked && c("news").Value == "on"},
		{"free", Radio, c("free").Checked},
		{"country", Select, c("country").Selected == 1 && c("country").Label() == "Czechia"},
		{"bio", TextArea, c("bio").Value == "Hi & bye"},
		{"go", Submit, c("go").Label() == "Go"},
	}
	for _, tt := range tests {
		ctl := c(tt.id)
		if ctl == nil {
			t.Fatalf("no control %q", tt.id)
		}
		if ctl.Kind != tt.kind || !tt.check {
			t.Errorf("%s: kind %v, state %+v", tt.id, ctl.Kind, *ctl)
		}
	}
	if f := byID(doc.Root, "f"); c("user").Form != f || c("outside").Form != nil {
		t.Error("wrong form association")
	}
}

func TestDataSet(t *testing.T) {
	doc, s := parse(t, signup)
	f := byID(doc.Root, "f")
	s.Activate(s.Control(byID(doc.Root, "news")))
	s.Activate(s.Control(byID(doc.Root, "pro")))
	got := Encode(s.DataSet(f, byID(doc.Root, "go")))
	want := "user=Bob&pw=&h=x&news=on&plan=pro&country=Czechia&bio=Hi+%26+bye&action=go"
	if got != want {
		t.Errorf("data set\n got %s\nwant %s", got, want)
	}
	if free := s.Control(byID(doc.Root, "free")); free.Checked {
		t.Error("checking pro did not uncheck free")
	}
	s.Reset(f)
	if got := Encode(s.DataSet(f, nil)); got != "user=Bob&pw=&h=x&plan=free&country=Czechia&bio=Hi+%26+bye" {
		t.Errorf("after reset: %s", got)
	}
}

func TestRequired(t *testing.T) {
	doc, s := parse(t, `<form id=f>
		<input id=a name=a required value=x>
		<input id=b type=checkbox name=b required>
		<input id=c type=radio name=c required><input id=c2 type=radio name=c>
		<select id=d name=d required><option value="">Choose<option>One</select>
		</form>`)
	f := byID(doc.Root, "f")
	for _, id := range []string{"b", "c", "d"} {
		missing := s.MissingRequired(f)
		if missing == nil || missing.Node != byID(doc.Root, id) {
			t.Fatalf("missing = %v, want %s", missing, id)
		}
		switch id {
		case "b":
			s.Activate(missing)
		case "c":
			s.Activate(s.Control(byID(doc.Root, "c2")))
		case "d":
			missing.Selected = 1
		}
	}
	if m := s.MissingRequired(f); m != nil {
		t.Errorf("still missing %v", m.Node.Name)
	}
}

func TestEditing(t *testing.T) {
	doc, s := parse(t, `<input id=t value="ab" maxlength=4><input id=n type=number>
		<textarea id=x>one
two
three</textarea>`)
	txt := s.Control(byID(doc.Root, "t"))
	txt.MoveToEnd()
	txt.Left()
	txt.Insert('X')
	txt.Insert('Y')
	if txt.Insert('Z') || txt.Value != "aXYb" || txt.Cursor != 3 {
		t.Errorf("insert: %q cursor %d", txt.Value, txt.Cursor)
	}
	txt.Backspace()
	txt.Delete()
	txt.Home()
	txt.Delete()
	if txt.Value != "X" || txt.Cursor != 0 {
		t.Errorf("delete: %q cursor %d", txt.Value, txt.Cursor)
	}
	if txt.Insert('\n') {
		t.Error("newline accepted in single-line input")
	}

	num := s.Control(byID(doc.Root, "n"))
	for _, r := range "1a-2.5" {
		num.Insert(r)
	}
	if num.Value != "1-2.5" {
		t.Errorf("number: %q", num.Value)
	}

	ta := s.Control(byID(doc.Root, "x"))
	ta.MoveToEnd() // line 2, column 5
	ta.Up(1)
	if r, c := ta.CursorRowCol(); r != 1 || c != 3 {
		t.Errorf("up: row %d col %d", r, c)
	}
	ta.End()
	ta.Insert('\n')
	ta.Insert('!')
	ta.Up(-5)
	ta.Home()
	if got := fmt.Sprint(ta.CursorRowCol()); ta.Value != "one\ntwo\n!\nthree" || got != "3 0" {
		t.Errorf("textarea: %q, cursor %s", ta.Value, got)
	}
}

func TestTableData(t *testing.T) {
	doc, s := parse(t, `<form id=f>
<table name=row selectable><tr><th>H<tr><td>a<tr value=b-value><td>b</table>
<table name=col selectable=column><tr><td>x<td value=y-value selected>y</table>
<table name=cell selectable=cell><tr><td>1<td>2<tr><td>3<td>4</table>
<table name=plain><tr><td>p</table>
</form>`)
	f := byID(doc.Root, "f")
	if got := Encode(s.DataSet(f, nil)); got != "row=1&col=y-value&cell=0%2C0" {
		t.Errorf("data set %s", got)
	}
	var tables []*Control
	for _, c := range s.Controls() {
		if c.Kind == Table {
			tables = append(tables, c)
		}
	}
	tables[0].Move(5, 0)
	tables[1].Move(0, -1)
	tables[2].Move(1, 1)
	if got := Encode(s.DataSet(f, nil)); got != "row=b-value&col=0&cell=1%2C1" {
		t.Errorf("after moving: %s", got)
	}
	if tables[0].FixedRows != 1 || tables[2].FixedRows != 0 {
		t.Errorf("fixed rows %d, %d", tables[0].FixedRows, tables[2].FixedRows)
	}
	if tables[3].Focusable() {
		t.Error("a table without selectable is focusable")
	}
	s.Reset(f)
	if got := Encode(s.DataSet(f, nil)); got != "row=1&col=y-value&cell=0%2C0" {
		t.Errorf("after reset: %s", got)
	}
}
