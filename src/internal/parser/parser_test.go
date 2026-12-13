package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tom-14159/tuiml/src/internal/dom"
)

// parseBody parses src and returns the body's children as markup.
func parseBody(t *testing.T, src string) string {
	t.Helper()
	doc, _ := Parse([]byte(src))
	return dom.SerializeChildren(doc.Body)
}

func TestParseTree(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		// Examples from spec section 5.6.
		{"omitted p end", `<p>One<p>Two`, `<p>One</p><p>Two</p>`},
		{"omitted li end", `<ul><li>A<li>B</ul>`, `<ul><li>A</li><li>B</li></ul>`},
		{"misnested", `<b>bold <i>both</b> plain`, `<b>bold <i>both</i></b> plain`},
		{"stray end tag", `</div>text`, `text`},
		{"lone less-than", `a < b`, `a &lt; b`},
		{"self-closing", `<div/>after`, `<div></div>after`},
		{"table fix-ups", `<table><td>A<td>B<tr><td>C</table>`,
			`<table><tr><td>A</td><td>B</td></tr><tr><td>C</td></tr></table>`},
		{"dialogs do not nest", `<dialog id=a>One<dialog id=b>Two`,
			`<dialog id="a">One</dialog><dialog id="b">Two</dialog>`},

		// Syntax.
		{"attributes", `<input type=text name="user" placeholder='Your name' required>`,
			`<input type="text" name="user" placeholder="Your name" required>`},
		{"case-insensitive names", `<DIV ID=x>a</div>`, `<div id="x">a</div>`},
		{"duplicate attribute", `<div id=a id=b></div>`, `<div id="a"></div>`},
		{"invalid attribute name", `<div 1x=a ok>x</div>`, `<div ok>x</div>`},
		{"unquoted value keeps slash", `<a href=x/>y</a>`, `<a href="x/">y</a>`},
		{"references in attribute", `<a title="a &amp; b">x</a>`, `<a title="a &amp; b">x</a>`},
		{"comment", `a<!-- <b> -->b`, `ab`},
		{"unterminated comment", `a<!-- b`, `a`},
		{"unknown declaration", `a<!x>b`, `ab`},
		{"empty end tag", `a</>b`, `ab`},
		{"unterminated tag", `a<div b="c`, `a&lt;div b="c`},
		{"less-than before digit", `1<2`, `1&lt;2`},
		{"void end tag ignored", `a</br>b`, `ab`},
		{"void self-closing", `<br/>x`, `<br>x`},

		// Raw text.
		{"style is raw", `x<style>a<b>&amp;</style>`, `x<style>a<b>&amp;</style>`},
		{"textarea decodes references", `<textarea>&lt;b&gt;</textarea>`, `<textarea>&lt;b&gt;</textarea>`},
		{"raw end tag ignores case", `<textarea>x</TEXTAREA>y`, `<textarea>x</textarea>y`},
		{"raw end tag needs full name", `<textarea>x</textareax>y</textarea>`,
			`<textarea>x&lt;/textareax&gt;y</textarea>`},
		{"unterminated raw text", `<textarea>x<b>`, `<textarea>x&lt;b&gt;</textarea>`},

		// Implied end tags.
		{"links do not nest", `<a href=1>x<a href=2>y</a>`, `<a href="1">x</a><a href="2">y</a>`},
		{"nested lists", `<ul><li>A<ul><li>B</ul><li>C</ul>`,
			`<ul><li>A<ul><li>B</li></ul></li><li>C</li></ul>`},
		{"headings", `<h1>a<h2>b`, `<h1>a</h1><h2>b</h2>`},
		{"block closes p", `<p>a<div>b</div>`, `<p>a</p><div>b</div>`},
		{"block closes p through inline", `<p><b>a<div>b</div>`, `<p><b>a</b></p><div>b</div>`},
		{"options", `<select><option>a<option>b</select>`,
			`<select><option>a</option><option>b</option></select>`},
		{"cell closes p", `<table><tr><td><p>a<td>b</table>`,
			`<table><tr><td><p>a</p></td><td>b</td></tr></table>`},
		{"dialog closes across boundary", `<dialog><form><dialog>`,
			`<dialog><form></form></dialog><dialog></dialog>`},
		{"nested form ignored", `<form><form>x</form>`, `<form>x</form>`},

		// Boundaries.
		{"form is a boundary", `<div><form></div>x</form>`, `<div><form>x</form></div>`},
		{"flex child is a boundary", `<div><flex><span>a</div>b</flex></div>`,
			`<div><flex><span>ab</span></flex></div>`},
		{"boundary end tag passes boundaries", `<flex><div>a</flex>b`, `<flex><div>a</div></flex>b`},
		{"form end tag passes flex", `<form><flex><div>a</form>b`, `<form><flex><div>a</div></flex></form>b`},
		{"inner boundary closed first", `<table><tr><td><table><td>a</table>b</table>`,
			`<table><tr><td><table><tr><td>a</td></tr></table>b</td></tr></table>`},

		// Table fix-ups.
		{"text in table and row", `<table>x<tr>y</table>`,
			`<table><tr><td>x</td></tr><tr><td>y</td></tr></table>`},
		{"whitespace in table dropped", "<table>\n <tr>\n  <td>a</td>\n </tr>\n</table>",
			`<table><tr><td>a</td></tr></table>`},
		{"element in table", `<table><b>x</b></table>`, `<table><tr><td><b>x</b></td></tr></table>`},
		{"header cells", `<table><th>A<th>B</table>`, `<table><tr><th>A</th><th>B</th></tr></table>`},

		// Body.
		{"empty input", ``, ``},
		{"style in body stays", `x<style>s</style>`, `x<style>s</style>`},
		{"second body merges attributes", `<body class=a>x<body class=b id=c>`, `x`},
		{"end body ignored", `<body>a</body>b</tuiml>c`, `abc`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseBody(t, tt.in); got != tt.want {
				t.Errorf("Parse(%q)\n got: %s\nwant: %s", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseDocument(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"implied head and body", `<title>T</title><p>x`,
			`<tuiml><head><title>T</title></head><body><p>x</p></body></tuiml>`},
		{"explicit structure", "<!tuiml 0.1>\n<tuiml lang=en><head><title>T</title></head><body>x</body></tuiml>",
			`<tuiml lang="en"><head><title>T</title></head><body>x</body></tuiml>`},
		{"metadata after head end", `<head><title>T</title></head><style>s</style>x`,
			`<tuiml><head><title>T</title><style>s</style></head><body>x</body></tuiml>`},
		{"unclosed title", `<title>T<p>x`,
			`<tuiml><head><title>T</title></head><body><p>x</p></body></tuiml>`},
		{"empty", ``, `<tuiml><body></body></tuiml>`},
		{"only metadata", `<meta name=a content=b>`,
			`<tuiml><head><meta name="a" content="b"></head><body></body></tuiml>`},
		{"body attributes merged", `<body class=a>x<body class=b id=c>`,
			`<tuiml><body class="a" id="c">x</body></tuiml>`},
		{"whitespace between metadata dropped", "\n  <title>T</title>\n  <meta name=a>\n<p>hello",
			`<tuiml><head><title>T</title><meta name="a"></head><body><p>hello</p></body></tuiml>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, _ := Parse([]byte(tt.in))
			if got := dom.Serialize(doc.Root); got != tt.want {
				t.Errorf("Parse(%q)\n got: %s\nwant: %s", tt.in, got, tt.want)
			}
		})
	}
}

func TestDeclaration(t *testing.T) {
	tests := []struct {
		in       string
		declared bool
		version  string
		diags    int
	}{
		{"<!tuiml>x", true, "", 0},
		{"<!TUIML 0.1>x", true, "0.1", 0},
		{"<!-- c -->\n  <!tuiml 0.2 >x", true, "0.2", 0},
		{"x<!tuiml 0.1>", false, "", 1},
		{"<!tuiml 1><!tuiml 2>", true, "1", 1},
	}
	for _, tt := range tests {
		doc, diags := Parse([]byte(tt.in))
		if doc.Declared != tt.declared || doc.Version != tt.version || len(diags) != tt.diags {
			t.Errorf("Parse(%q): declared %v, version %q, %d diagnostics; want %v, %q, %d",
				tt.in, doc.Declared, doc.Version, len(diags), tt.declared, tt.version, tt.diags)
		}
	}
}

func TestDecodeRefs(t *testing.T) {
	tests := []struct{ in, want string }{
		{"a &amp; b", "a & b"},
		{"&lt;&gt;&quot;&apos;&nbsp;", "<>\"'\u00a0"},
		{"&#65;&#x42;&#X43;", "ABC"},
		{"&bogus; &amp &#; &#x; &#65", "&bogus; &amp &#; &#x; &#65"},
		{"&#0;&#xD800;&#x110000;&#99999999999999999999;", "\uFFFD\uFFFD\uFFFD\uFFFD"},
		{"&AMP;", "&AMP;"},
		{"&", "&"},
	}
	for _, tt := range tests {
		if got := decodeRefs(tt.in); got != tt.want {
			t.Errorf("decodeRefs(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	doc, _ := Parse([]byte("\uFEFFa\r\nb\rc\xffd"))
	if got, want := doc.Body.Children[0].Text, "a\nb\nc\uFFFDd"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestDiagnostics(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"valid with optional end tags", "<p>a<p>b<ul><li>c<li>d</ul><table><tr><td>e</table>", nil},
		{"stray and unclosed", "<p>\n  <b>x</i>", []string{
			"2:7: stray end tag </i> ignored",
			"2:11: <b> opened at 2:3 was not closed",
		}},
		{"misnested", "<b><i>x</b>", []string{"1:8: <i> opened at 1:4 was not closed"}},
		{"duplicate attribute", `<a id=x id=y>`, []string{
			`1:9: duplicate attribute "id" ignored`,
			"1:14: <a> opened at 1:1 was not closed",
		}},
		{"unterminated tag", "ok\n<div", []string{"2:1: unterminated tag treated as text"}},
		{"nested form", "<form><form></form>", []string{"1:7: nested <form> ignored"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, diags := Parse([]byte(tt.in))
			var got []string
			for _, d := range diags {
				got = append(got, d.String())
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("Parse(%q) diagnostics:\n%s\nwant:\n%s",
					tt.in, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// TestRoundTrip checks that serializing a parsed tree and parsing it again
// gives the same tree.
func TestRoundTrip(t *testing.T) {
	for _, path := range exampleFiles(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := Parse(data)
		first := dom.Serialize(doc.Root)
		again, diags := Parse([]byte(first))
		if second := dom.Serialize(again.Root); second != first {
			t.Errorf("%s: round trip changed the tree:\n%s\n%s", path, first, second)
		}
		if len(diags) != 0 {
			t.Errorf("%s: serialized tree has diagnostics: %v", path, diags)
		}
	}
}

// TestExamples checks that the example documents parse as intended.
func TestExamples(t *testing.T) {
	// hello.tuiml contains one deliberate mistake: a stray </span>.
	wantDiags := map[string]int{"hello.tuiml": 1}
	for _, path := range exampleFiles(t) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, diags := Parse(data)
		name := filepath.Base(path)
		if len(diags) != wantDiags[name] {
			t.Errorf("%s: %d diagnostics, want %d: %v", name, len(diags), wantDiags[name], diags)
		}
		if !doc.Declared || doc.Version != "0.1" {
			t.Errorf("%s: declared %v version %q, want version 0.1", name, doc.Declared, doc.Version)
		}
		if len(doc.Body.Children) == 0 {
			t.Errorf("%s: empty body", name)
		}
	}
}

func exampleFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../../../docs/examples/*.tuiml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no example files found")
	}
	return files
}
