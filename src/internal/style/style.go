// Package style implements TUIML styling (spec section 6): property values,
// declarations, style sheets and the cascade.
package style

// ColorKind says how a Color is given.
type ColorKind uint8

// Color kinds.
const (
	ColorDefault ColorKind = iota // the terminal's default color
	ColorNamed                    // one of the 16 standard colors
	ColorRGB                      // a 24-bit color
)

// Color is a property color value.
type Color struct {
	Kind ColorKind
	// Value is the index 0–15 of a named color (black, red, green, yellow,
	// blue, magenta, cyan, white, then their bright forms), or 0xRRGGBB.
	Value uint32
}

// TextAttr is a set of text attributes.
type TextAttr uint8

// Text attributes.
const (
	Bold TextAttr = 1 << iota
	Dim
	Italic
	Underline
	Strike
	Reverse
	Blink
)

// Align is a text alignment.
type Align uint8

// Alignments.
const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// Wrap says how lines are wrapped.
type Wrap uint8

// Wrap modes.
const (
	WrapWord Wrap = iota
	WrapChar
	WrapNone
)

// Border is a border kind.
type Border uint8

// Border kinds.
const (
	BorderNone Border = iota
	BorderSingle
	BorderDouble
	BorderRounded
	BorderThick
)

// Display says how an element takes part in layout.
type Display uint8

// Display values.
const (
	DisplayBlock Display = iota
	DisplayInline
	DisplayNone
)

// Style holds the computed values of all properties for one element.
type Style struct {
	Color       Color
	Background  Color
	Text        TextAttr
	Align       Align
	Wrap        Wrap
	Border      Border
	BorderColor Color
	// HasBorderColor is false when border-color is not set; the border then
	// uses Color.
	HasBorderColor bool
	Padding        [4]int // top, right, bottom, left
	Display        Display
}

// inherit returns the style a child starts from: inherited properties are
// copied from s, the others get their initial values.
func (s *Style) inherit(display Display) Style {
	return Style{
		Color:      s.Color,
		Background: s.Background,
		Text:       s.Text,
		Align:      s.Align,
		Wrap:       s.Wrap,
		Display:    display,
	}
}
