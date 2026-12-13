// Package form holds the state of form controls (spec section 8): current
// values, checked boxes, chosen options and text cursors. The document tree
// keeps the initial values.
package form

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tom-14159/tuiml/src/internal/dom"
)

// Kind is the kind of a control.
type Kind int

// Control kinds.
const (
	Text Kind = iota
	Password
	Number
	Checkbox
	Radio
	Hidden
	Submit
	Reset
	Button // a button that only runs its actions
	Select
	TextArea
	Table // any table; a selectable one with a name is submitted (spec 8.3)
)

// TableMode says what the user selects in a table (spec section 3.7).
type TableMode int

// Table selection modes.
const (
	NotSelectable TableMode = iota
	SelectRows
	SelectColumns
	SelectCells
)

// Option is one choice of a select.
type Option struct {
	Node  *dom.Node
	Label string
	Value string
}

// Control is the state of one form control.
type Control struct {
	Node     *dom.Node
	Form     *dom.Node // the form the control belongs to, or nil
	Kind     Kind
	Name     string
	Value    string // text of text controls and textareas
	Checked  bool
	Selected int // index into Options, or -1
	Options  []Option
	Cursor   int // text cursor, in characters; starts at 0
	Offset   int // first visible character (single-line) or column (textarea)
	Top      int // first visible line of a textarea, or first scrollable row shown of a table

	// Tables only.
	Mode      TableMode
	Rows      []*dom.Node   // tr elements
	Cells     [][]*dom.Node // td and th elements of each row
	FixedRows int
	FixedCols int
	Row, Col  int  // selected row and column, or -1
	FirstCol  int  // first scrollable column shown
	PageRows  int  // scrollable rows that fit, as last laid out
	Follow    bool // the selection moved; scroll to show it

	initRow, initCol int
	initValue        string
	initChecked      bool
	initSelected     int
}

// State holds the controls of a document.
type State struct {
	controls []*Control
	byNode   map[*dom.Node]*Control
}

// New creates the state of all controls in doc from their initial values.
func New(doc *dom.Document) *State {
	s := &State{byNode: map[*dom.Node]*Control{}}
	var walk func(n, form *dom.Node)
	walk = func(n, form *dom.Node) {
		if n.IsElement("form") {
			form = n
		}
		if c := newControl(n, form); c != nil {
			s.controls = append(s.controls, c)
			s.byNode[n] = c
		}
		for _, ch := range n.Children {
			walk(ch, form)
		}
	}
	walk(doc.Root, nil)
	return s
}

func newControl(n, form *dom.Node) *Control {
	if n.Type != dom.ElementNode {
		return nil
	}
	c := &Control{Node: n, Form: form, Selected: -1}
	c.Name, _ = n.Attr("name")
	value, _ := n.Attr("value")
	typ, _ := n.Attr("type")
	typ = strings.ToLower(strings.TrimSpace(typ))
	switch n.Name {
	case "input":
		switch typ {
		case "password":
			c.Kind = Password
		case "number":
			c.Kind = Number
		case "checkbox":
			c.Kind = Checkbox
		case "radio":
			c.Kind = Radio
		case "hidden":
			c.Kind = Hidden
		case "submit":
			c.Kind = Submit
		case "reset":
			c.Kind = Reset
		default:
			c.Kind = Text
		}
		c.Value = value
		c.Checked = n.HasAttr("checked")
	case "textarea":
		c.Kind = TextArea
		c.Value = strings.TrimPrefix(dom.TextContent(n), "\n")
	case "button":
		switch typ {
		case "reset":
			c.Kind = Reset
		case "button":
			c.Kind = Button
		default:
			c.Kind = Submit
		}
		c.Value = value
	case "table":
		c.Kind = Table
		initTable(c)
		return c
	case "select":
		c.Kind = Select
		c.Options = options(n)
		for i, o := range c.Options {
			if o.Node.HasAttr("selected") {
				c.Selected = i
				break
			}
		}
		if c.Selected < 0 && len(c.Options) > 0 {
			c.Selected = 0
		}
	default:
		return nil
	}
	if c.Kind == Checkbox || c.Kind == Radio {
		if _, ok := n.Attr("value"); !ok {
			c.Value = "on"
		}
	}
	c.initValue, c.initChecked, c.initSelected = c.Value, c.Checked, c.Selected
	return c
}

func initTable(c *Control) {
	n := c.Node
	for _, tr := range n.Children {
		if !tr.IsElement("tr") || tr.HasAttr("hidden") {
			continue
		}
		var cells []*dom.Node
		for _, td := range tr.Children {
			if td.IsElement("td") || td.IsElement("th") {
				cells = append(cells, td)
			}
		}
		c.Rows = append(c.Rows, tr)
		c.Cells = append(c.Cells, cells)
	}
	c.FixedRows = intAttr(n, "fixed-rows", headerRows(c.Cells))
	c.FixedCols = intAttr(n, "fixed-columns", 0)
	c.Top, c.FirstCol = c.FixedRows, c.FixedCols
	c.Row, c.Col = -1, -1

	mode, ok := n.Attr("selectable")
	if !ok {
		return
	}
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "column":
		c.Mode = SelectColumns
	case "cell":
		c.Mode = SelectCells
	default:
		c.Mode = SelectRows
	}
	c.Row, c.Col = c.firstSelected()
	c.initRow, c.initCol = c.Row, c.Col
	c.Follow = true
}

// headerRows counts the leading rows that contain only th cells.
func headerRows(rows [][]*dom.Node) int {
	n := 0
	for _, cells := range rows {
		if len(cells) == 0 {
			break
		}
		for _, td := range cells {
			if !td.IsElement("th") {
				return n
			}
		}
		n++
	}
	return n
}

// firstSelected returns the initial selection (spec section 3.7).
func (c *Control) firstSelected() (row, col int) {
	for r, cells := range c.Cells {
		if r < c.FixedRows && c.Mode != SelectColumns {
			continue
		}
		switch c.Mode {
		case SelectRows:
			if c.Rows[r].HasAttr("selected") {
				return r, c.FixedCols
			}
		case SelectCells, SelectColumns:
			for k, td := range cells {
				if k >= c.FixedCols && td.HasAttr("selected") {
					return max(r, c.FixedRows), k
				}
			}
		}
		if c.Mode == SelectColumns {
			break // only the first row counts
		}
	}
	if c.FixedRows >= len(c.Rows) || c.FixedCols >= c.NumCols() {
		return -1, -1
	}
	return c.FixedRows, c.FixedCols
}

// NumCols returns the number of columns: the length of the longest row.
func (c *Control) NumCols() int {
	n := 0
	for _, cells := range c.Cells {
		n = max(n, len(cells))
	}
	return n
}

// Selectable reports whether the control is a table with a selection.
func (c *Control) Selectable() bool { return c.Kind == Table && c.Mode != NotSelectable && c.Row >= 0 }

// Move moves the table selection by dr rows and dc columns, within the
// rows and columns that are not fixed.
func (c *Control) Move(dr, dc int) {
	if !c.Selectable() {
		return
	}
	if c.Mode != SelectColumns {
		c.Row = min(max(c.Row+dr, c.FixedRows), len(c.Rows)-1)
	}
	if c.Mode != SelectRows {
		last := c.NumCols() - 1
		if c.Mode == SelectCells {
			last = len(c.Cells[c.Row]) - 1
		}
		c.Col = min(max(c.Col+dc, c.FixedCols), max(last, c.FixedCols))
	}
	c.Follow = true
}

// SelectCell selects the row, column or cell at row, col, as the mode
// allows. It returns false if that is not possible, for example in a fixed
// row.
func (c *Control) SelectCell(row, col int) bool {
	if !c.Selectable() || row < 0 || row >= len(c.Rows) || col < 0 {
		return false
	}
	switch c.Mode {
	case SelectRows:
		if row < c.FixedRows {
			return false
		}
		c.Row = row
	case SelectColumns:
		if col < c.FixedCols || col >= c.NumCols() {
			return false
		}
		c.Col = col
	case SelectCells:
		if row < c.FixedRows || col < c.FixedCols || col >= len(c.Cells[row]) {
			return false
		}
		c.Row, c.Col = row, col
	}
	c.Follow = true
	return true
}

// IsSelected reports whether the cell at row, col is part of the selection.
func (c *Control) IsSelected(row, col int) bool {
	if !c.Selectable() {
		return false
	}
	switch c.Mode {
	case SelectRows:
		return row == c.Row
	case SelectColumns:
		return col == c.Col && row >= c.FixedRows
	}
	return row == c.Row && col == c.Col
}

// SelectedElement returns the element that activating the table activates:
// the selected tr, the selected cell, or the cell in the first row of the
// selected column (spec section 3.7). It returns nil if there is none.
func (c *Control) SelectedElement() *dom.Node {
	if !c.Selectable() {
		return nil
	}
	switch c.Mode {
	case SelectRows:
		return c.Rows[c.Row]
	case SelectColumns:
		if len(c.Cells) > 0 && c.Col < len(c.Cells[0]) {
			return c.Cells[0][c.Col]
		}
		return nil
	}
	if c.Col < len(c.Cells[c.Row]) {
		return c.Cells[c.Row][c.Col]
	}
	return nil
}

// tableValue returns the submitted value of a selectable table (spec 8.3).
func (c *Control) tableValue() string {
	if el := c.SelectedElement(); el != nil {
		if v, ok := el.Attr("value"); ok {
			return v
		}
	}
	switch c.Mode {
	case SelectRows:
		return strconv.Itoa(c.Row)
	case SelectColumns:
		return strconv.Itoa(c.Col)
	}
	return strconv.Itoa(c.Row) + "," + strconv.Itoa(c.Col)
}

func intAttr(n *dom.Node, name string, def int) int {
	v, ok := n.Attr(name)
	if !ok {
		return def
	}
	i, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || i < 0 {
		return def
	}
	return i
}

func options(sel *dom.Node) []Option {
	var out []Option
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		for _, c := range n.Children {
			if c.IsElement("option") {
				label := strings.Join(strings.Fields(dom.TextContent(c)), " ")
				value, ok := c.Attr("value")
				if !ok {
					value = label
				}
				out = append(out, Option{Node: c, Label: label, Value: value})
			}
			walk(c)
		}
	}
	walk(sel)
	return out
}

// Control returns the state of the control element n, or nil.
func (s *State) Control(n *dom.Node) *Control {
	if s == nil {
		return nil
	}
	return s.byNode[n]
}

// Controls returns all controls in document order.
func (s *State) Controls() []*Control { return s.controls }

// Disabled reports whether the control is disabled.
func (c *Control) Disabled() bool { return c.Node.HasAttr("disabled") }

// Focusable reports whether the control can have the focus (spec 9.1).
func (c *Control) Focusable() bool {
	if c.Kind == Table {
		return c.Selectable() && !c.Node.HasAttr("hidden")
	}
	return c.Kind != Hidden && !c.Disabled() && !c.Node.HasAttr("hidden")
}

// SingleLine reports whether the control is a single-line text control.
func (c *Control) SingleLine() bool {
	return c.Kind == Text || c.Kind == Password || c.Kind == Number
}

// Editable reports whether the user can type into the control.
func (c *Control) Editable() bool { return c.SingleLine() || c.Kind == TextArea }

// Label returns the text shown for a button, or the chosen option of a
// select.
func (c *Control) Label() string {
	switch c.Kind {
	case Select:
		if c.Selected >= 0 && c.Selected < len(c.Options) {
			return c.Options[c.Selected].Label
		}
		return ""
	case Submit, Reset, Button:
		if c.Node.Name == "button" {
			return strings.Join(strings.Fields(dom.TextContent(c.Node)), " ")
		}
		if c.Value != "" {
			return c.Value
		}
		if c.Kind == Reset {
			return "Reset"
		}
		return "Submit"
	}
	return c.Value
}

// Insert types r at the cursor. It returns false if r is not accepted.
func (c *Control) Insert(r rune) bool {
	if !c.Editable() || (r == '\n' && c.Kind != TextArea) || (r < 0x20 && r != '\n') {
		return false
	}
	if c.Kind == Number && !strings.ContainsRune("0123456789+-.eE", r) {
		return false
	}
	runes := []rune(c.Value)
	if max, ok := c.Node.Attr("maxlength"); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(max)); err == nil && n >= 0 && len(runes) >= n {
			return false
		}
	}
	c.Value = string(runes[:c.Cursor]) + string(r) + string(runes[c.Cursor:])
	c.Cursor++
	return true
}

// Backspace deletes the character before the cursor.
func (c *Control) Backspace() {
	if c.Cursor == 0 {
		return
	}
	runes := []rune(c.Value)
	c.Value = string(runes[:c.Cursor-1]) + string(runes[c.Cursor:])
	c.Cursor--
}

// Delete deletes the character at the cursor.
func (c *Control) Delete() {
	runes := []rune(c.Value)
	if c.Cursor >= len(runes) {
		return
	}
	c.Value = string(runes[:c.Cursor]) + string(runes[c.Cursor+1:])
}

// MoveToEnd moves the cursor to the end of the text.
func (c *Control) MoveToEnd() { c.Cursor = utf8.RuneCountInString(c.Value) }

// Left moves the cursor one character left.
func (c *Control) Left() { c.Cursor = max(c.Cursor-1, 0) }

// Right moves the cursor one character right.
func (c *Control) Right() { c.Cursor = min(c.Cursor+1, utf8.RuneCountInString(c.Value)) }

// Home moves the cursor to the start of its line.
func (c *Control) Home() {
	row, _ := c.CursorRowCol()
	c.Cursor = c.lineStart(row)
}

// End moves the cursor to the end of its line.
func (c *Control) End() {
	row, _ := c.CursorRowCol()
	c.Cursor = c.lineStart(row) + utf8.RuneCountInString(c.lines()[row])
}

// Up moves the cursor n lines up in a textarea, keeping its column where
// possible. Negative n moves down.
func (c *Control) Up(n int) {
	lines := c.lines()
	row, col := c.CursorRowCol()
	row = min(max(row-n, 0), len(lines)-1)
	c.Cursor = c.lineStart(row) + min(col, utf8.RuneCountInString(lines[row]))
}

// CursorRowCol returns the line and column of the cursor.
func (c *Control) CursorRowCol() (row, col int) {
	runes := []rune(c.Value)
	for _, r := range runes[:min(c.Cursor, len(runes))] {
		if r == '\n' {
			row, col = row+1, 0
		} else {
			col++
		}
	}
	return row, col
}

func (c *Control) lines() []string { return strings.Split(c.Value, "\n") }

func (c *Control) lineStart(row int) int {
	start := 0
	for i, ln := range c.lines() {
		if i == row {
			break
		}
		start += utf8.RuneCountInString(ln) + 1
	}
	return start
}

// Activate toggles a checkbox or checks a radio button, unchecking the other
// radio buttons of its group.
func (s *State) Activate(c *Control) {
	switch c.Kind {
	case Checkbox:
		c.Checked = !c.Checked
	case Radio:
		for _, o := range s.group(c) {
			o.Checked = false
		}
		c.Checked = true
	}
}

// group returns the radio buttons with the same name in the same form.
func (s *State) group(c *Control) []*Control {
	var out []*Control
	for _, o := range s.controls {
		if o.Kind == Radio && o.Form == c.Form && o.Name == c.Name && (c.Name != "" || o == c) {
			out = append(out, o)
		}
	}
	return out
}

// Reset returns every control of form to its initial value.
func (s *State) Reset(form *dom.Node) {
	for _, c := range s.controls {
		if c.Form == form {
			c.Value, c.Checked, c.Selected = c.initValue, c.initChecked, c.initSelected
			c.Cursor, c.Offset, c.Top = 0, 0, 0
			if c.Kind == Table {
				c.Row, c.Col, c.Follow = c.initRow, c.initCol, true
			}
		}
	}
}

// MissingRequired returns the first required control of form that is empty
// or unchecked, or nil (spec section 8.4, step 1).
func (s *State) MissingRequired(form *dom.Node) *Control {
	for _, c := range s.controls {
		if c.Form != form || c.Disabled() || !c.Node.HasAttr("required") {
			continue
		}
		switch c.Kind {
		case Checkbox:
			if !c.Checked {
				return c
			}
		case Radio:
			checked := false
			for _, o := range s.group(c) {
				checked = checked || o.Checked
			}
			if !checked {
				return c
			}
		case Select:
			if c.Selected < 0 || c.Options[c.Selected].Value == "" {
				return c
			}
		case Text, Password, Number, TextArea:
			if c.Value == "" {
				return c
			}
		}
	}
	return nil
}

// Pair is one name-value pair of submitted form data.
type Pair struct {
	Name, Value string
}

// DataSet returns the data that submitting form with the given submit button
// sends (spec section 8.4, step 2). submitter may be nil.
func (s *State) DataSet(form, submitter *dom.Node) []Pair {
	var out []Pair
	for _, c := range s.controls {
		if c.Form != form || c.Name == "" || c.Disabled() {
			continue
		}
		switch c.Kind {
		case Text, Password, Number, Hidden, TextArea:
			out = append(out, Pair{c.Name, c.Value})
		case Checkbox, Radio:
			if c.Checked {
				out = append(out, Pair{c.Name, c.Value})
			}
		case Select:
			if c.Selected >= 0 {
				out = append(out, Pair{c.Name, c.Options[c.Selected].Value})
			}
		case Submit:
			if c.Node == submitter {
				out = append(out, Pair{c.Name, c.Value})
			}
		case Table:
			if c.Selectable() {
				out = append(out, Pair{c.Name, c.tableValue()})
			}
		}
	}
	return out
}

// Encode encodes a data set as application/x-www-form-urlencoded.
func Encode(data []Pair) string {
	parts := make([]string, len(data))
	for i, p := range data {
		parts[i] = url.QueryEscape(p.Name) + "=" + url.QueryEscape(p.Value)
	}
	return strings.Join(parts, "&")
}

// LabelTarget returns the control a label element is for: the element named
// by its for attribute, or else the first control inside it (spec 8.2).
func (s *State) LabelTarget(doc *dom.Document, label *dom.Node) *dom.Node {
	if id, ok := label.Attr("for"); ok {
		return doc.ByID(id)
	}
	var find func(*dom.Node) *dom.Node
	find = func(n *dom.Node) *dom.Node {
		for _, c := range n.Children {
			if ctl := s.Control(c); ctl != nil && ctl.Kind != Hidden && ctl.Kind != Table {
				return c
			}
			if f := find(c); f != nil {
				return f
			}
		}
		return nil
	}
	return find(label)
}
