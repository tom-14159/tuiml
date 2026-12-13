# TUIML: TUI Markup Language

**Version:** 0.1 (draft)

TUIML is a markup language for documents and applications shown in a text
terminal. Its syntax is similar to HTML: documents are trees of elements that
have attributes and contain text. Some elements are void (they have no content
and no end tag), so TUIML is not XML. As in HTML, every input produces a
document: a parser never rejects input, and it repairs malformed markup in a
defined way (see [Parsing](#5-parsing)).

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be read as
described in RFC 2119. A **user agent** is a program that displays TUIML
documents, such as the TUIML browser.

This spec says what a document means. It does not say how a particular
user agent draws it, which keys it uses, or which libraries it is built with.
Sections marked *informative* are advice, not requirements.

---

## 1. Documents

### 1.1 Files and media type

- File extension: `.tuiml`.
- Media type: `text/tuiml` (provisional).
- Encoding: UTF-8 only. A user agent MUST replace invalid byte sequences with
  U+FFFD. A leading byte order mark (U+FEFF) MUST be ignored.
- Line endings: CR LF and lone CR MUST be normalized to LF before parsing.

### 1.2 Document structure

```tuiml
<!tuiml>
<tuiml>
  <head>
    <title>Example</title>
    <style> h1 { color: yellow; } </style>
  </head>
  <body>
    <h1>Hello</h1>
    <p>Welcome to <a href="other.tuiml">another page</a>.</p>
  </body>
</tuiml>
```

- `<!tuiml>` is an optional declaration. If present it SHOULD be the first
  thing in the document apart from whitespace and comments. Elsewhere it is
  ignored.
- `tuiml`, `head` and `body` MAY be left out. The parser inserts them (see
  [5.5](#55-implied-elements)). The minimal valid document is plain text.

### 1.3 Versions

The declaration MAY carry a version: `<!tuiml 0.1>`. User agents are not
strict about versions:

- A user agent MUST process a document the same way whatever version it
  declares, or if it declares none. It MUST NOT refuse a document because of
  its version.
- A user agent MAY report a diagnostic for a version it does not know.
- Because unknown elements, attributes, style properties and actions are
  ignored (see the sections that define them), a document written for a later
  version still shows its content in an earlier user agent.

---

## 2. Syntax

### 2.1 Elements and tags

- A start tag is `<name attributes>`. An end tag is `</name>`.
- Element and attribute names are made of ASCII letters, digits, `-` and `_`,
  and start with a letter. They are ASCII case-insensitive. Parsers MUST
  convert them to lowercase.
- A start tag MAY end with `/>`. On a void element this changes nothing. On
  any other element, `<name/>` means a start tag followed right away by its
  end tag, so the element is empty. *(This is different from HTML, which
  ignores the slash.)*

### 2.2 Void elements

These elements have no content and never take an end tag:

`br`, `hr`, `input`, `meta`

A parser MUST ignore an end tag for a void element.

### 2.3 Attributes

```tuiml
<input type=text name="user" placeholder='Your name' required>
```

- A value MAY be double-quoted, single-quoted or unquoted. An unquoted value
  ends at whitespace or `>`.
- An attribute with no value (a **boolean attribute**) has the empty string
  as its value. Its presence means "true".
- If an attribute appears more than once on an element, the first one wins.
- Unknown attributes are kept in the document tree but have no effect.

### 2.4 Text and character references

In text and attribute values, these character references are decoded:

| Reference | Character |
|---|---|
| `&amp;` | `&` |
| `&lt;` | `<` |
| `&gt;` | `>` |
| `&quot;` | `"` |
| `&apos;` | `'` |
| `&nbsp;` | U+00A0 (non-breaking space) |
| `&#NNNN;` | the code point with decimal value NNNN |
| `&#xHHHH;` | the code point with hexadecimal value HHHH |

A reference that is not recognized, or that is missing its `;`, is left as
literal text. A numeric reference to U+0000, to a surrogate or to a value above
U+10FFFF decodes to U+FFFD.

### 2.5 Comments

`<!-- ... -->` is a comment and is not part of the rendered document. An
unterminated comment runs to the end of the input.

### 2.6 Raw text elements

The content of `style` and `textarea` is raw text: it contains no tags and
ends only at the matching end tag (case-insensitive). Character references are
decoded in `textarea` but not in `style`.

---

## 3. Elements

### 3.1 Global attributes

Every element accepts:

| Attribute | Meaning |
|---|---|
| `id` | Unique identifier in the document. Used as a link target (`#id`), by `label for`, by actions and in style selectors. If several elements share an `id`, the first one in document order owns it. |
| `class` | Space-separated list of class names, used in style selectors. |
| `style` | Inline style declarations (see [Styling](#6-styling)). |
| `hidden` | Boolean. The element and its content are not rendered and cannot be focused. |
| `title` | Caption shown in the element's top border, if it has one (see [6.1](#61-properties)). |

Attributes about interaction (`accesskey`, `autofocus`, `onclick`) are
defined in [Interaction](#9-interaction).

### 3.2 Content categories

Every element is either **block**, **inline** or **metadata**:

- A **block** element starts on a new line, fills the width of its container,
  and is followed by a line break.
- An **inline** element flows with the surrounding text.
- A **metadata** element is not rendered.

Table parts (`tr`, `td`, `th`) and `option` only have a meaning inside their
parent element. `dialog` is not part of the page flow (see [3.9](#39-dialogs)).

Unknown elements are inline. Their content is rendered and their attributes
are kept.

### 3.3 Document and metadata elements

| Element | Category | Description |
|---|---|---|
| `tuiml` | block | Root element. |
| `head` | metadata | Holds metadata elements. |
| `body` | block | The rendered content. |
| `title` | metadata | Document title. User agents SHOULD show it (for example in a title bar). If there are several, the first one wins. |
| `style` | metadata | A style sheet (see [6.3](#63-style-sheets)). Applies wherever it appears. Several style sheets apply in document order. |
| `meta` | metadata, void | Key-value metadata: `<meta name="..." content="...">`. Unknown names are ignored. |

### 3.4 Text elements

| Element | Category | Description |
|---|---|---|
| `div` | block | Generic block container. |
| `p` | block | Paragraph. Followed by one blank line. |
| `h1`–`h6` | block | Headings. Followed by one blank line. |
| `pre` | block | Preformatted text: whitespace and line breaks are kept and lines are not wrapped. A line break right after the start tag is ignored. Tabs move to the next multiple of 8 columns. |
| `blockquote` | block | Quoted block, indented by 2 columns. |
| `ul`, `ol` | block | Unordered and ordered lists. `ol` accepts `start` (integer, default 1). |
| `li` | block | List item. Prefixed with a bullet (`ul`) or number (`ol`) and indented. |
| `hr` | block, void | Horizontal rule across the container width. |
| `br` | inline, void | Line break. |
| `span` | inline | Generic inline container. |
| `b`, `strong` | inline | Bold text. |
| `i`, `em` | inline | Italic text. |
| `u` | inline | Underlined text. |
| `s` | inline | Struck-through text. |
| `code`, `kbd` | inline | Code or key names. |
| `a` | inline | Link (see [3.6](#36-links)). |

### 3.5 Text flow and whitespace

Outside `pre` and `textarea`:

- Any run of whitespace (space, tab, LF) collapses to a single space.
- Whitespace at the start and end of a line in a block is removed.
- Text wraps at word boundaries to fit the container width. A word longer than
  the width is broken at the width.

Text width is measured in terminal cells. User agents MUST treat East Asian
wide and fullwidth characters as two cells and combining characters as zero
cells.

### 3.6 Links

```tuiml
<a href="chapter2.tuiml#install">Installation</a>
```

| Attribute | Meaning |
|---|---|
| `href` | Target URL, resolved against the document URL (see [7](#7-urls-and-navigation)). An `a` with neither `href` nor `onclick` is not a link and cannot be focused. |
| `target` | Where to show the target: `_self` (default) or `_top` (see [3.8](#38-embedded-documents)). |

Links are focusable. Activating a link navigates to its target. If the target
has a fragment (`#id`), the user agent scrolls to the element with that `id`
and, if that element is focusable, focuses it.

An `a` start tag inside an open `a` element closes the outer `a` first
(links do not nest).

### 3.7 Tables

```tuiml
<table name="file" selectable="row" lines>
  <tr><th>Name</th><th width="10">Size</th><th width="*">Modified</th></tr>
  <tr value="readme" href="readme.tuiml"><td>README</td><td>2 KB</td><td>Today</td></tr>
  <tr value="notes" selected><td>notes.txt</td><td>14 KB</td><td>Yesterday</td></tr>
</table>
```

| Element | Description |
|---|---|
| `table` | A block of rows and columns. |
| `tr` | A row. |
| `th` | A header cell. |
| `td` | A data cell. |

A cell shows its content on a single line: line breaks and block boundaries
inside it become spaces, and inline styles apply. Links and form controls in
the cells of a table without `selectable` are focusable like anywhere else.
In a selectable table they are not: the table is focused and activated as a
whole (see below).

Attributes:

| Attribute | On | Meaning |
|---|---|---|
| `selectable` | `table` | `row`, `column` or `cell`. The user can move a selection of that kind with the keyboard. An empty value means `row`. Without this attribute the table has no selection and is not focusable. |
| `fixed-rows` | `table` | Number of leading rows that stay visible when the table scrolls and cannot be selected. Default: the number of leading rows that contain only `th` cells. |
| `fixed-columns` | `table` | Number of leading columns that stay visible when the table scrolls sideways and cannot be selected. Default 0. |
| `lines` | `table` | Boolean. Draw lines between cells. |
| `height` | `table` | Height in rows when the table is in flow layout (see [4.4](#44-layout-in-flow)). |
| `name` | `table` | Name of the selection in submitted form data (see [8.4](#84-submission)). |
| `width` | `td`, `th` in the first row | Column width in the size syntax of [4.1](#41-boxes-and-sizes). `N`: exactly N cells; longer text is cut off and ends with `…`. `*` or `N*`: at least as wide as the widest cell, plus a share of any width left over. Default: as wide as the widest cell. |
| `selected` | `tr`, `td`, `th` | Boolean. Initial selection (see below). |
| `value` | `tr`, `td`, `th` | Value of the selection in submitted form data. |
| `href` | `tr`, `td`, `th` | URL to navigate to when this row or cell is activated. |
| `target` | `tr`, `td`, `th` | As on `a`. |

**Selection.** The initial selection is the first `tr` (row mode), `td` or
`th` (cell mode), or cell in the first row (column mode) with `selected` that
is not fixed. If there is none, it is the first row, column or cell that is not
fixed. Activating a selectable table (see [9.2](#92-activation)) activates the
selected element: the `tr` in row mode, the cell in cell mode, and the cell in
the first row of the selected column in column mode. Activating that element
runs its `onclick` actions and then follows its `href`, if it has one.

Cells may be missing at the end of a row; the row is then shorter. Cells never
span several rows or columns; `rowspan` and `colspan` have no effect in a
table.

### 3.8 Embedded documents

```tuiml
<iframe src="status.tuiml" height="5" title="Status"></iframe>
```

`iframe` is a block that shows another document inside its box.

| Attribute | Meaning |
|---|---|
| `src` | URL of the embedded document, resolved against the document URL. |
| `height` | Height in rows when the iframe is in flow layout (see [4.4](#44-layout-in-flow)). |

- The content of an `iframe` element is parsed but not rendered.
- The embedded document is a separate document: it has its own URL, style
  sheets, `id`s, focusable elements and dialogs. Styles from the outer document
  do not apply inside it, except to the `iframe` element's own box (border,
  padding, background).
- Links and forms inside the embedded document navigate the iframe, not the
  whole page. With `target="_top"` they navigate the top-level document
  instead. In a top-level document `_top` means the same as `_self`.
- If the document cannot be loaded, the iframe shows the error page that the
  user agent would show for a top-level navigation.
- A user agent MUST NOT load an iframe whose URL (without fragment) is the URL
  of its own document or of any document containing it; it shows an error page
  in the iframe instead. A user agent MAY limit how deeply iframes nest, but
  the limit MUST be at least 3.
- Navigations inside an iframe are not added to the history.

### 3.9 Dialogs

```tuiml
<button onclick="open(#confirm)">Delete</button>

<dialog id="confirm" title="Delete file?" width="40">
  <p>This cannot be undone.
  <p><button onclick="close()">Cancel</button>
     <button onclick="close(); focus(#status)" autofocus>Delete</button>
</dialog>
```

A `dialog` is a modal window. It is not part of the page flow: wherever it
appears in the document, it is drawn only while it is open, centered on top of
the page.

| Attribute | Meaning |
|---|---|
| `open` | Boolean. The dialog is open when the document loads. If several dialogs have it, they open in document order. |
| `width` | Width in cells, border included. Default: 60, or the viewport width minus 4 if that is smaller. |
| `height` | Height in rows, border included. Default: the height of the content, at most the viewport height minus 2. |
| `persistent` | Boolean. The user cannot close the dialog with the user agent's own key; only actions can close it. |

- A dialog is opened and closed by actions ([9.4](#94-actions)). Open dialogs
  form a stack; the dialog opened last is the **topmost** one. Opening a dialog
  that is already open moves it to the top.
- While a dialog is open, only the topmost dialog can be focused or receive
  input. The rest of the page and the other dialogs are still drawn.
- When a dialog opens, the user agent focuses its first element with
  `autofocus`, or else its first focusable element.
- When a dialog closes, focus returns to the element that was focused when it
  opened, if that element can still be focused. Otherwise the focus goes to the
  first focusable element of the new topmost dialog or of the page.
- The user agent MUST provide a way for the user to close the topmost dialog
  without an action (for example the Escape key), unless that dialog is
  `persistent`. A persistent dialog SHOULD contain an element whose actions
  close it.
- Navigating the document closes all its dialogs.
- A dialog inside an embedded document is centered on the iframe's box and
  blocks only that iframe.
- The content of a dialog uses flow layout and scrolls if it is taller than
  the dialog.
- `dialog` start tags inside an open `dialog` close the outer dialog first
  (dialogs do not nest in the tree).

---

## 4. Layout

A document mixes two kinds of layout:

- **Flow layout**: blocks are stacked top to bottom, inline content wraps
  inside them, and the content scrolls vertically if it is taller than the
  space it has. `body` uses flow layout.
- **Box layout**: `flex` and `grid` divide a rectangle of terminal cells among
  their children.

### 4.1 Boxes and sizes

A child of `flex` or `grid` is a **box**. Each box has its own rectangle and
lays out its own content in flow layout, scrolling on its own if needed. A
`table` or `iframe` box fills its rectangle. Text directly inside a `flex` or
`grid` is wrapped in an anonymous `div` box. A box that is an inline element,
such as an `input` or an `a`, holds that element as its inline content.

Sizes in `flex` and `grid` use this syntax:

| Size | Meaning |
|---|---|
| `N` (integer ≥ 0) | Exactly N cells. |
| `*` | One share of the remaining space. |
| `N*` | N shares of the remaining space. |

Fixed sizes are given out first. The remaining space is split between
proportional sizes by their shares. Leftover cells from rounding go to the
first proportional sizes in order. If there is not enough space for the fixed
sizes, later boxes are shrunk, down to zero.

### 4.2 `flex`

```tuiml
<flex direction="row">
  <div size="20" class="sidebar">Menu</div>
  <div>Main content</div>
</flex>
```

| Attribute | On | Meaning |
|---|---|---|
| `direction` | `flex` | `row` (children side by side, default) or `column` (children stacked). |
| `size` | child | Size along the main axis (see [4.1](#41-boxes-and-sizes)). Default `*`. |

Each child fills the full cross axis of the `flex`.

### 4.3 `grid`

```tuiml
<grid rows="1 * 1" columns="20 *">
  <div colspan="2">Header</div>
  <div>Menu</div>
  <div>Content</div>
  <div colspan="2">Footer</div>
</grid>
```

| Attribute | On | Meaning |
|---|---|---|
| `rows` | `grid` | Space-separated row sizes. Default: none; every row is added as needed. |
| `columns` | `grid` | Space-separated column sizes. Default `*`. |
| `row`, `col` | child | Zero-based cell position. |
| `rowspan`, `colspan` | child | Number of rows or columns spanned. Default 1. |

Besides the sizes of [4.1](#41-boxes-and-sizes), a row or column size can be
`auto`: the row or column is as large as the largest content of the boxes in
it.

- The content width of a box is the width it needs to show its content
  without wrapping lines. Its content height is the number of lines of its
  content at the width of its column. Border and padding count.
- Boxes that span several rows or columns do not count. `flex` and `iframe`
  boxes have no content size, and a `grid` box has one only in a direction in
  which all its sizes are fixed or `auto`; otherwise they count as their
  border and padding.
- `auto` sizes are then given out like fixed sizes, before the remaining
  space is shared.

Children without both `row` and `col` are placed in row-major order in the
next free area that fits their span. If no row has room, rows are added at
the end of the grid. Children with `row` and `col` also add the rows they
need. Added rows are `auto`. A child with a larger `colspan` than the grid
has columns, or that overlaps a cell that is already taken, is not rendered.
User agents MAY limit the number of rows, but the limit MUST be at least
1000.

```tuiml
<form>
  <grid columns="auto *">
    <label for="name">Name</label>        <input id="name" name="name">
    <label for="mail">E-mail address</label> <input id="mail" name="mail">
  </grid>
</form>
```

The labels' column is as wide as the longest label, and the inputs line up
after it. The grid has no `rows`, so it has one `auto` row per label and
input.

### 4.4 Layout in flow

`flex`, `grid`, `table` and `iframe` inside flow layout are blocks as wide as
their container. Their height is the `height` attribute (an integer number of
rows) if present. Otherwise:

- a `grid` whose row sizes are all fixed or `auto`, as when it has no `rows`,
  is as tall as its rows, plus border and padding;
- other `flex` and `grid` elements, and `iframe`, are as tall as the
  viewport;
- `table` is as tall as all its rows (plus lines and border), and does not
  scroll on its own.

A `table` with `height` scrolls on its own when it has more rows than fit.

*(Informative)* A full-screen application is a `body` whose only child is a
`flex`, or a `grid` with a `*` row, with no `height`.

---

## 5. Parsing

A parser MUST accept any input and produce a document tree. It MUST NOT stop
at errors. It SHOULD report each error as a diagnostic with a line and column,
and user agents MAY show these diagnostics to the user.

### 5.1 Tokenization

The input is split into text, start tags, end tags, comments and
declarations.

- `<` starts a tag only if it is followed by an ASCII letter (start tag), by
  `/` and an ASCII letter (end tag), or by `!` (comment or declaration).
  Otherwise `<` is text.
- A tag that is not closed with `>` before the end of the input is emitted as
  text.
- `<!` not followed by `--` or by `tuiml` (case-insensitive) starts a bogus
  declaration that runs to the next `>` and is ignored.
- `</>` is ignored.
- Inside a raw text element ([2.6](#26-raw-text-elements)), only the matching
  end tag is recognized.

### 5.2 Tree construction

The parser keeps a stack of open elements. For each token:

- **Text**: append it to the current element (the top of the stack).
- **Start tag**:
  1. Apply the implied end tags ([5.3](#53-implied-end-tags)) and table
     fix-ups ([5.4](#54-table-fix-ups)).
  2. Create the element and append it to the current element.
  3. If it is not void and the tag is not self-closing, push it onto the
     stack.
- **End tag**: look for an element with the same name in the stack, from the
  top down, stopping at the nearest **boundary element**: `body`, `form`,
  `dialog`, `table`, `iframe`, `flex`, `grid`, and the direct children of
  `flex` and `grid`. The boundary element itself can be found. The end tag of
  a boundary element (`</form>`, `</dialog>`, `</table>`, `</iframe>`,
  `</flex>`, `</grid>`) is searched for past other boundary elements, up to
  `body`, so that it can close elements whose end tags are missing.
  - If it is found, pop elements up to and including it. Elements popped
    without their own end tag are closed implicitly.
  - If it is not found, ignore the end tag.
- **End of input**: close all open elements.

### 5.3 Implied end tags

Before a start tag is inserted, the parser closes open elements as follows:

| Open element | Is closed by a start tag of |
|---|---|
| `p` | any block element |
| `li` | `li`, when the nearest open list is the same |
| `option` | `option` |
| `a` | `a` |
| `h1`–`h6` | `h1`–`h6` |
| `td`, `th` | `td`, `th`, `tr`, in the same table |
| `tr` | `tr`, in the same table |
| `dialog` | `dialog` |

A `form` start tag inside an open `form` is ignored (forms do not nest).

### 5.4 Table fix-ups

- A `td` or `th` start tag whose current element is a `table` first inserts an
  implied `tr`.
- Text that is not only whitespace, or any element other than `tr`, whose
  parent would be a `table`, is put into an implied `tr` and `td`. If its
  parent would be a `tr`, it is put into an implied `td`.
- Whitespace-only text directly in `table` or `tr` is dropped.

### 5.5 Implied elements

- If the first element is not `tuiml`, a `tuiml` element is created to hold
  the document.
- Leading `title`, `style` and `meta` elements before any other content go into
  an implied `head`.
- All other content goes into `body`. If there is no `body`, one is created
  when the first non-metadata content appears.
- Whitespace-only text between metadata elements is dropped.

### 5.6 Examples

| Input | Tree |
|---|---|
| `<p>One<p>Two` | `<p>One</p><p>Two</p>` |
| `<ul><li>A<li>B</ul>` | `<ul><li>A</li><li>B</li></ul>` |
| `<b>bold <i>both</b> plain` | `<b>bold <i>both</i></b> plain` |
| `</div>text` | `text` (stray end tag ignored) |
| `a < b` | text `a < b` |
| `<div/>after` | `<div></div>after` |
| `<table><td>A<td>B<tr><td>C</table>` | `<table><tr><td>A</td><td>B</td></tr><tr><td>C</td></tr></table>` |
| `<dialog id=a>One<dialog id=b>Two` | `<dialog id=a>One</dialog><dialog id=b>Two</dialog>` |
| `<flex><div>A</flex>B` | `<flex><div>A</div></flex>B` |
| `<div><form></div>A</form>` | `<div><form>A</form></div>` (`</div>` cannot leave the form) |

---

## 6. Styling

### 6.1 Properties

| Property | Values | Inherited | Applies to |
|---|---|---|---|
| `color` | color | yes | all |
| `background` | color | yes | all |
| `text` | `none`, or a list of `bold`, `dim`, `italic`, `underline`, `strike`, `reverse`, `blink` | yes | all |
| `align` | `left`, `center`, `right` | yes | blocks, cells |
| `wrap` | `word`, `char`, `none` | yes | blocks |
| `border` | `none`, `single`, `double`, `rounded`, `thick` | no | blocks |
| `border-color` | color | no | blocks |
| `padding` | 1, 2 or 4 integers: all; vertical horizontal; top right bottom left | no | blocks |
| `display` | `block`, `inline`, `none` | no | all |

Colors are one of:

- `default`: the terminal's default color.
- The 16 standard names: `black`, `red`, `green`, `yellow`, `blue`, `magenta`,
  `cyan`, `white`, and the `bright-` form of each (`bright-red`, ...).
- `#rrggbb`: a 24-bit color. User agents MAY approximate it on terminals with
  fewer colors.

A border takes one cell on each side, inside the box. The element's `title`
attribute, if present, is shown in the top border.

*(Informative)* User agents show focus in their own way, for example with
reverse video, in addition to any `:focus` styles. Until a selector for it
exists (see [10](#10-future-work)), they show table selection in their own way
too.

### 6.2 Declarations

A declaration is `property: value`. Declarations are separated by `;`.
Property names and keyword values are case-insensitive. An unknown property or
an invalid value makes that one declaration be ignored.

```tuiml
<p style="color: bright-white; text: bold underline">Warning</p>
```

### 6.3 Style sheets

A `style` element holds rules:

```css
/* comment */
h1, h2     { color: yellow; text: bold; }
.note      { border: rounded; padding: 0 1; }
#main      { background: #202020; }
p.warn     { color: red; }
#menu a    { color: bright-white; }
table.list td { align: right; }
button:focus  { color: bright-yellow; }
.panel:focus-within { border-color: bright-white; }
```

- A **simple selector** is a type name or `*`, optionally followed by any
  number of `.class`, at most one `#id` and any number of state
  pseudo-classes, or those parts alone (`.a.b`, `.a#b`, `:focus`), with no
  spaces between them.
- The **state pseudo-classes** match elements by the state of the user
  interface:
  - `:focus` matches the element that has the focus ([9.1](#91-focus)). An
    `iframe` has the focus while the focus is in its embedded document.
    Nothing has the focus in a document that does not contain it.
  - `:focus-within` matches an element that matches `:focus` or has a
    descendant that does.

  When the focus moves, the styles that depend on it change and the document
  is laid out again. *(Informative)* Properties that change the size of a
  box, such as `border`, `padding` and `display`, make content move when the
  focus moves; colors and `text` do not.
- A **selector** is one or more simple selectors separated by whitespace (the
  descendant combinator). `A B` matches an element that matches `B` and has an
  ancestor that matches `A`.
- Several selectors are separated by commas and share the declarations.
- Selectors never match across documents: a style sheet in an embedded
  document applies only inside it.
- **Precedence**, from lowest to highest: the default style sheet, then style
  sheet rules ordered by specificity and then by source order, then the `style`
  attribute. Specificity is compared by the number of ids in the selector, then
  the number of classes and pseudo-classes, then the number of type names.
- A rule with a selector the parser does not understand (for example one with
  `>`, `[` or an unknown pseudo-class such as `:hover`) is skipped up to its
  closing `}`.

### 6.4 Default style sheet

User agents MUST apply this style sheet before any document styles:

```css
head, title, style, meta { display: none; }
h1, h2, h3, h4, h5, h6, b, strong, th { text: bold; }
h1 { text: bold underline; }
i, em { text: italic; }
u { text: underline; }
s { text: strike; }
code, kbd { color: cyan; }
a { color: blue; text: underline; }
pre { wrap: none; }
dialog { border: rounded; padding: 0 1; }
```

---

## 7. URLs and navigation

### 7.1 Resolution

Every document has a URL. Relative URLs in `href`, `src` and `action` are
resolved against it as described in RFC 3986.

### 7.2 Modes

A user agent runs in one of these modes, chosen when it starts:

| Mode | Status | Document URLs |
|---|---|---|
| File | Required in version 0.1. | `file:` URLs. |
| Web | Optional. | `http:` and `https:` URLs (see [7.4](#74-web-mode)). |
| Application | Optional. | `app:` URLs, answered by the application that embeds the user agent (see [7.6](#76-application-mode)). |

*(Informative)* A user agent can pick the mode from what it is asked to open
first: a file path selects file mode and an `http:` or `https:` URL selects
web mode. An application that embeds the user agent selects application
mode.

A user agent MUST show an error page instead of a document if it cannot
load a URL, for example because the file does not exist, the server returns an
error with no body, or the URL is not allowed in the current mode.

### 7.3 File mode

- The query part of a `file:` URL is ignored when the document is loaded.
- URLs with any other scheme cannot be loaded.
- Form submission does nothing (see [8.4](#84-submission)).

### 7.4 Web mode

- Document URLs are `http:` and `https:` URLs. URLs with any other scheme,
  including `file:`, MUST NOT be loaded.
- Requests use `GET`, or `POST` for forms with `method="post"`. User agents
  SHOULD send `Accept: text/tuiml, text/plain;q=0.5` and MAY send a
  `User-Agent` header. They MUST NOT store or send cookies, send
  credentials, or send a `Referer` header.
- Redirects (3xx with a `Location` header) are followed, only to `http:` and
  `https:` URLs. A user agent MUST stop after 10 redirects in a row and show
  an error page. If the target of a redirect has no fragment, the fragment of
  the requested URL is kept.
- A user agent MAY refuse responses larger than a limit of its choice (at
  least 1 MiB) and show an error page instead.

### 7.5 HTTP responses

These rules apply to responses in web mode:

- A response with media type `text/tuiml`, or with no `Content-Type`, is a
  TUIML document.
- If the path of the response URL ends in `.tuiml`, a response with media
  type `application/octet-stream`, `text/html` or `text/plain` is also a
  TUIML document. *(Informative)* Many servers do not know the `.tuiml`
  extension and send one of these types.
- Otherwise, a `text/plain` response is shown as if it were the content of a
  `pre` element.
- Other media types are not shown; the user agent shows an error page.
- Responses with a 4xx or 5xx status are shown like any other response if they
  have a body; otherwise the user agent shows an error page.
- The body is decoded as UTF-8 ([1.1](#11-files-and-media-type)); a `charset`
  parameter is ignored.
- The URL of the document is the URL of the response, after redirects.

### 7.6 Application mode

In application mode the user agent is part of an application, which
provides the documents.

- Document URLs are `app:` URLs with an absolute path, such as
  `app:/init.tuiml`. Relative URLs resolve against them as usual. URLs with
  any other scheme MUST NOT be loaded.
- A request has a method, `GET`, or `POST` for forms with `method="post"`;
  the path of the URL; and parameters: the name-value pairs of the form
  data, for `POST`, followed by those of the query. A name can occur more
  than once. The fragment is not part of the request.
- The application answers a request with a TUIML document, which gets the
  requested URL, or it fails, and the user agent shows an error page.
- The application MAY also replace the document of the page shown at any
  time. The page keeps its URL and its history entry. *(Informative)* This
  is for pages that change on their own, such as a clock or the progress of
  a task; user agents should keep the scroll position and the focus where
  they can.
- *(Informative)* Since all URLs have the `app:` scheme, user agents can
  show them without it.

### 7.7 History

*(Informative)* User agents should keep a history of visited top-level URLs
with back and forward navigation, and should keep the scroll position of each
history entry. They should not send a form with `post` again, for example on
reload, without asking the user.

---

## 8. Forms

### 8.1 Elements

| Element | Category | Description |
|---|---|---|
| `form` | block | Groups controls that are submitted together. |
| `label` | inline | Caption for a control. A label is not focusable; its access key focuses its control. |
| `input` | inline, void | Single-line control. Its kind is set by `type`. |
| `textarea` | block | Multi-line text control. Its raw text content is the initial value, without a line break right after the start tag. |
| `select` | inline | Choice from a list of `option` elements. |
| `option` | inside `select` | One choice. Its text is the label shown to the user. |
| `button` | inline | Button. Its content is the label, on one line. |

A selectable `table` with a `name` is also a form control (see
[3.7](#37-tables)).

A button shows its content on a single line, like a table cell: line breaks
and block boundaries inside it become spaces, and inline styles apply, so
`<button><u>S</u>ave</button>` underlines the S. Links in a button
are not focusable, and form controls in a button are not shown.

### 8.2 Attributes

| Attribute | On | Meaning |
|---|---|---|
| `action` | `form` | URL to submit to. Default: the document URL. |
| `method` | `form` | `get` (default) or `post`. |
| `target` | `form` | As on `a` ([3.6](#36-links)). |
| `for` | `label` | `id` of the control it labels. Without `for`, a label labels the first control inside it. |
| `type` | `input` | `text` (default), `password`, `number`, `checkbox`, `radio`, `hidden`, `submit`, `reset`. Unknown types are treated as `text`. |
| `type` | `button` | `submit` (default), `reset`, `button`. |
| `name` | controls | Name used in the submitted data. Controls without `name` are not submitted. |
| `value` | `input`, `option`, `button` | Initial value, or the value sent when the control is checked or chosen. For `option`, defaults to its text. For checkbox and radio, defaults to `on`. |
| `placeholder` | `input`, `textarea` | Hint shown while the control is empty. |
| `checked` | checkbox, radio | Boolean. Initially checked. |
| `selected` | `option` | Boolean. Initially chosen. If no option is selected, the first one is. |
| `disabled` | controls | Boolean. The control cannot be focused or changed and is not submitted. |
| `required` | controls | Boolean. The form cannot be submitted while this control is empty or unchecked. |
| `maxlength` | `input`, `textarea` | Maximum length in characters. |
| `size` | `input` | Width in cells. Default 20. |
| `rows`, `cols` | `textarea` | Height and width in cells. Defaults 4 and 40. |

Radio buttons with the same `name` in the same form are a group: checking one
unchecks the others.

A submit or reset button outside any form does nothing when activated, apart
from its actions. A `button` with `type="button"` only runs its actions.

### 8.3 Form controls in tables

A selectable table with a `name`, inside a form, adds one pair to the
submitted data: its name and the value of the selected element (see
[3.7](#37-tables)). If that element has no `value`, the value is the
zero-based index of the selected row or column, counting all rows or columns,
or `row,column` in cell mode.

### 8.4 Submission

A form is submitted when one of its submit buttons is activated; a form
without a submit button cannot be submitted. Submission:

1. If a `required` control is empty, stop and focus that control.
2. Build the data set: a list of name-value pairs in document order from every
   enabled control with a `name`:
   - text, password, number, hidden, textarea: their current value;
   - checkbox and radio: their value, only if checked;
   - select: the value of the chosen option;
   - selectable table: see [8.3](#83-form-controls-in-tables);
   - the submit button that was activated, if it has a `name`.
3. Encode the data set as `application/x-www-form-urlencoded`.
4. With `get`, replace the query of the `action` URL with the encoded data and
   navigate to it. With `post`, send the encoded data as the request body to
   the `action` URL and show the response.

In file mode, steps 2 to 4 are skipped: submitting a form does nothing. In
application mode, the request goes to the application
([7.6](#76-application-mode)).

A reset button returns every control in the form to its initial value.

---

## 9. Interaction

### 9.1 Focus

These elements are **focusable**, unless they are `hidden`, `disabled`,
inside a closed dialog, or inside a cell of a selectable table
([3.7](#37-tables)):

- `a` with `href` or `onclick`;
- `input` (except `type=hidden`), `textarea`, `select` and `button`;
- `table` with `selectable`;
- the focusable elements of an embedded document, which take the place of the
  `iframe` in the focus order.

The focus order is document order. While a dialog is open, only the elements
of the topmost dialog are in the focus order.

When a document loads, the user agent focuses the element named by the URL's
fragment if it is focusable, else the first element with `autofocus`, else the
first focusable element.

| Attribute | On | Meaning |
|---|---|---|
| `autofocus` | focusable elements | Boolean. Focus this element when the document loads or when its dialog opens. If several elements have it, the first one wins. |

*(Informative)* Suggested keys: Tab and Shift+Tab move focus, Enter activates
the focused element, Space toggles a checkbox or radio button, arrow keys move
a table selection or the text cursor, or else the focus, and Escape closes the
topmost dialog. Enter in a single-line text control moves the focus to the
next element, so that a form is filled in field by field and sent only from
its submit button.

### 9.2 Activation

The user **activates** the focused element, for example by pressing Enter.
Activation does the following, in order:

1. Run the element's `onclick` actions ([9.4](#94-actions)).
2. Run the element's default action:
   - `a`, or a table row or cell: navigate to `href`, if present;
   - submit button: submit its form;
   - reset button: reset its form;
   - checkbox and radio: toggle or check it;
   - `table`: activate its selected element ([3.7](#37-tables)).

### 9.3 Access keys

```tuiml
<button accesskey="Alt+s">Save</button>
<a href="help.tuiml" accesskey="F1">Help</a>
```

| Attribute | On | Meaning |
|---|---|---|
| `accesskey` | focusable elements, `label` | A key that focuses the element. |

The value is a key, optionally preceded by modifiers joined with `+`:

- Key: a single character, or `F1` to `F12`.
- Modifiers: `Ctrl`, `Alt`, `Shift`. `Shift` is only allowed with `F1`–`F12`;
  for characters, write the character itself (`S`, not `Shift+s`).
- Names are case-insensitive. Single characters are case-sensitive, except
  with `Ctrl`.

When the user presses an access key:

- `a`, buttons, checkboxes and radio buttons are focused and activated.
- Other controls and tables are focused only. A `label` focuses its control.

Rules:

- If several elements have the same access key, the first one in document
  order wins.
- While a dialog is open, only access keys inside the topmost dialog work.
- Access keys in the document that contains the focus are tried first, then
  those of the documents that contain it.
- A single character with no modifier does not work while a text control
  (`input` of a text kind, or `textarea`) is focused; the character is typed
  instead.
- User agents MAY reserve keys for their own commands. A reserved key is not
  an access key. User agents MAY also ignore keys a terminal cannot tell apart,
  such as Ctrl+I and Tab.

*(Informative)* User agents should show the access key of an element, for
example by underlining it in the label.

### 9.4 Actions

The `onclick` attribute holds a list of actions that run when the element is
activated. Actions give documents basic behavior without a scripting language.

```tuiml
<button type="button" onclick="open(#settings)">Settings</button>
<button type="button" onclick="close(); focus(#search)">Done</button>
<button type="button" onclick="quit()">Exit</button>
```

`onclick` is allowed on `a`, `button`, `input` of type `submit`, `reset`,
`checkbox` and `radio`, and on `tr`, `td` and `th` in a selectable table. On
other elements it is ignored.

**Syntax.** Actions are separated by `;`. Each action is a name followed by
parentheses that contain nothing or a target written as `#id`. Whitespace
around names, parentheses and `;` is allowed. A trailing `;` is allowed.

| Action | Effect |
|---|---|
| `open(#id)` | Open the dialog with that `id`, or move it to the top if it is already open. |
| `close(#id)` | Close the dialog with that `id`, if it is open. |
| `close()` | Close the dialog that contains this element, or the topmost dialog if the element is not in a dialog. |
| `focus(#id)` | Focus the element with that `id`, if it is focusable. |
| `quit()` | Quit the user agent. Actions after it in the list do not run. It takes no target. |

- Actions run in order. An action with an unknown name, a malformed target, or
  a target that does not exist or has the wrong kind is skipped, and the user
  agent SHOULD report a diagnostic.
- `id`s are looked up in the element's own document.
- `focus` after `open` in the same list focuses inside the dialog that was just
  opened, if the target is there.

---

## 10. Future work

These are planned for later versions:

- **More state selectors**, such as `:selected` and `:disabled`, for styling
  table selection and disabled controls.

## 11. Open questions

1. **More actions.** Which actions come next, if any? For example `submit(#form)`,
   `reset(#form)`, `toggle(#id)` (show or hide an element) or `back()`.
