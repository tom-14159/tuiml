package dom

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	voidElements = set("br", "hr", "input", "meta")

	blockElements = set(
		"tuiml", "body", "div", "p", "h1", "h2", "h3", "h4", "h5", "h6",
		"pre", "blockquote", "ul", "ol", "li", "hr", "table", "iframe",
		"flex", "grid", "form", "textarea", "dialog",
	)

	metadataElements = set("head", "title", "style", "meta")

	rawTextElements = set("style", "textarea")
)

// IsVoid reports whether the element never has content or an end tag.
func IsVoid(name string) bool { return voidElements[name] }

// IsBlock reports whether the element is a block element.
func IsBlock(name string) bool { return blockElements[name] }

// IsMetadata reports whether the element is a metadata element.
func IsMetadata(name string) bool { return metadataElements[name] }

// IsRawText reports whether the element's content is raw text.
func IsRawText(name string) bool { return rawTextElements[name] }

// IsHeading reports whether the element is one of h1 to h6.
func IsHeading(name string) bool {
	return len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6'
}
