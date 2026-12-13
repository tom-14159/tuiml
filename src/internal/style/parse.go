package style

import (
	"strconv"
	"strings"
)

// Declaration is one valid property declaration, ready to apply.
type Declaration struct {
	Property string
	Value    string
	apply    func(*Style)
}

// ParseDeclarations parses "property: value; ..." (spec section 6.2).
// Declarations with an unknown property or an invalid value are left out.
func ParseDeclarations(src string) []Declaration {
	var decls []Declaration
	for _, part := range strings.Split(src, ";") {
		prop, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		prop = strings.ToLower(strings.TrimSpace(prop))
		value = strings.TrimSpace(value)
		if apply := parseValue(prop, value); apply != nil {
			decls = append(decls, Declaration{Property: prop, Value: value, apply: apply})
		}
	}
	return decls
}

// parseValue returns a function that sets the property, or nil if the
// property or value is not valid.
func parseValue(prop, value string) func(*Style) {
	lower := strings.ToLower(value)
	switch prop {
	case "color", "background", "border-color":
		c, ok := ParseColor(lower)
		if !ok {
			return nil
		}
		switch prop {
		case "color":
			return func(s *Style) { s.Color = c }
		case "background":
			return func(s *Style) { s.Background = c }
		default:
			return func(s *Style) { s.BorderColor, s.HasBorderColor = c, true }
		}
	case "text":
		t, ok := parseText(lower)
		if !ok {
			return nil
		}
		return func(s *Style) { s.Text = t }
	case "align":
		a, ok := keyword(lower, map[string]Align{"left": AlignLeft, "center": AlignCenter, "right": AlignRight})
		if !ok {
			return nil
		}
		return func(s *Style) { s.Align = a }
	case "wrap":
		w, ok := keyword(lower, map[string]Wrap{"word": WrapWord, "char": WrapChar, "none": WrapNone})
		if !ok {
			return nil
		}
		return func(s *Style) { s.Wrap = w }
	case "border":
		b, ok := keyword(lower, map[string]Border{
			"none": BorderNone, "single": BorderSingle, "double": BorderDouble,
			"rounded": BorderRounded, "thick": BorderThick,
		})
		if !ok {
			return nil
		}
		return func(s *Style) { s.Border = b }
	case "padding":
		p, ok := parsePadding(lower)
		if !ok {
			return nil
		}
		return func(s *Style) { s.Padding = p }
	case "display":
		d, ok := keyword(lower, map[string]Display{"block": DisplayBlock, "inline": DisplayInline, "none": DisplayNone})
		if !ok {
			return nil
		}
		return func(s *Style) { s.Display = d }
	}
	return nil
}

func keyword[T any](value string, values map[string]T) (T, bool) {
	v, ok := values[value]
	return v, ok
}

var colorNames = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

// ParseColor parses a color value (spec section 6.1). Names are lowercase.
func ParseColor(value string) (Color, bool) {
	if value == "default" {
		return Color{}, true
	}
	if hex, ok := strings.CutPrefix(value, "#"); ok {
		if len(hex) != 6 {
			return Color{}, false
		}
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return Color{}, false
		}
		return Color{Kind: ColorRGB, Value: uint32(v)}, true
	}
	name, bright := strings.CutPrefix(value, "bright-")
	for i, n := range colorNames {
		if n == name {
			if bright {
				i += 8
			}
			return Color{Kind: ColorNamed, Value: uint32(i)}, true
		}
	}
	return Color{}, false
}

var textAttrs = map[string]TextAttr{
	"bold": Bold, "dim": Dim, "italic": Italic, "underline": Underline,
	"strike": Strike, "reverse": Reverse, "blink": Blink,
}

func parseText(value string) (TextAttr, bool) {
	words := strings.Fields(value)
	if len(words) == 0 {
		return 0, false
	}
	if len(words) == 1 && words[0] == "none" {
		return 0, true
	}
	var t TextAttr
	for _, w := range words {
		a, ok := textAttrs[w]
		if !ok {
			return 0, false
		}
		t |= a
	}
	return t, true
}

func parsePadding(value string) ([4]int, bool) {
	words := strings.Fields(value)
	n := make([]int, len(words))
	for i, w := range words {
		v, err := strconv.Atoi(w)
		if err != nil || v < 0 {
			return [4]int{}, false
		}
		n[i] = v
	}
	switch len(n) {
	case 1:
		return [4]int{n[0], n[0], n[0], n[0]}, true
	case 2:
		return [4]int{n[0], n[1], n[0], n[1]}, true
	case 4:
		return [4]int{n[0], n[1], n[2], n[3]}, true
	}
	return [4]int{}, false
}
