# The TUIML browser

`tuiml` shows TUIML documents in the terminal.

## Usage

```sh
make build
bin/tuiml docs/examples/hello.tuiml
bin/tuiml https://example.com/index.tuiml
```

To install it without cloning the repository:

```sh
go install github.com/tom-14159/tuiml/src/cmd/tuiml@latest
```

```
tuiml [flags] FILE|URL

Flags:
      --dump   print the parsed document tree and diagnostics instead of showing the page
```

`--dump` prints the parsed tree to standard output and the parser's diagnostics
to standard error, as `FILE:line:col: message`. It works with URLs too.

## Modes

What you open first chooses the mode (spec section 7.2), which stays the same
until you quit:

- A file path starts **file mode**: only `file:` URLs can be opened, and forms
  are not sent anywhere.
- An `http:` or `https:` URL starts **web mode**: only `http:` and `https:`
  URLs can be opened, including in iframes and redirects.

A Go program that embeds the browser runs it in **app mode**: the program
answers every request with a document. See [embedding.md](embedding.md).

Links to URLs the mode does not allow show an error page.

In web mode, documents load in the background: the status bar says what is
loading, and Escape stops it. Responses of type `text/tuiml` (or with no
type) are shown as documents, `text/plain` as preformatted text, and other
types as an error page. For URLs whose path ends in `.tuiml`, responses of
type `application/octet-stream`, `text/html` and `text/plain` are documents
too, so that servers that do not know the extension work. The browser follows up to 10 redirects, gives up
after 30 seconds, and refuses documents larger than 10 MiB. It sends
`Accept` and `User-Agent` headers, and never cookies or a `Referer`.

## Screen

- The top bar shows the document title.
- The bottom bar shows the URL of the page, or the target of the focused link.
  On the right it shows how many problems the parser found in the document;
  use `--dump` to see them.

## Keys

| Key | Action |
|---|---|
| Tab, Shift+Tab | Focus the next or previous link or form control. If the focused element is off screen, start from the ones on screen. |
| Enter | Follow the focused link, press the focused button, toggle a checkbox, check a radio button, or open a select list. In a single-line text field, move the focus to the next element, like Tab: only a submit button sends a form. |
| Space | On a control, the same as Enter; otherwise scroll down one screenful. |
| Left, Right | Focus the previous or next element, like Shift+Tab and Tab. |
| Up, Down | Focus the previous or next element if it is on screen; otherwise scroll one line towards it. |
| Page Up, Page Down | Scroll by one screenful. |
| Home, End | Go to the top or bottom. |
| Escape | Stop loading a page; otherwise close the topmost dialog, unless it is `persistent`. |
| Alt+Left, Alt+Right | Go back or forward in the history. Pages come back as they were left, with their forms, without loading them again. |
| F5, Ctrl+R | Load the page again. This also resets the forms. For the result of a form sent with `post`, press it twice to send the form again. |
| Ctrl+Q, Ctrl+C | Quit. |

The arrow keys move the focus only when the focused element does not use
them itself: a text field keeps Left and Right, a textarea and an open
select list keep all four, and a selectable table keeps them while they move
its selection. Only Tab and Shift+Tab leave a textarea.

Scrolling keys scroll the innermost box around the focused element that has
more content than fits, or else the page. The mouse wheel scrolls the box
under the pointer (or the page). Moving the focus to an element scrolls its
box, and the page if needed, to show it.

### Text fields

When a text field or textarea has the focus, typed characters go into it and
the cursor is shown. Left, Right, Home, End, Backspace and Delete edit the
text. In a textarea, Enter starts a new line and Up, Down, Page Up and Page
Down move the cursor. Focusing a field puts the cursor at the end of its
text.

### Select lists

Enter or Space opens the list of options. Up, Down, Home and End move the
highlight, Enter or Space chooses, and Escape or Tab closes the list without
choosing.

### Tables

A table with `selectable` takes the focus as a whole. Up, Down, Left, Right,
Page Up, Page Down, Home and End move the selection (rows, columns or cells,
as the table says); an arrow key that cannot move it any further, such as
Down on the last row or Left in a row table, moves the focus instead; Enter
or Space follows the `href` of the selected row or cell. The table scrolls to
keep the selection visible; fixed rows and columns stay in place. The
selection is reversed while the table has the focus and underlined otherwise.
Links and form controls in the cells of a selectable table are not focusable.

In a table without `selectable`, links and form controls in the cells are
focusable like anywhere else, and the table itself is not.

Clicking a cell selects it; clicking the selection again follows its link.
The mouse wheel scrolls a table that has a height or fills a box.

### Dialogs and actions

An open dialog is drawn centered over the page, which is dimmed. Only the
topmost dialog takes keys and mouse clicks; its content scrolls if it does
not fit. Closing a dialog returns the focus to the element that opened it.

`onclick` actions run before the element's default action. `quit()` quits
the browser at once, like Ctrl+Q; nothing after it runs. Invalid actions,
and actions whose target is missing or is not a dialog, are skipped and
reported in the status bar.

### Access keys

Pressing an element's `accesskey` focuses it; links, buttons, checkboxes
and radio buttons are also activated, and a label focuses its control. Only
access keys in the topmost dialog (or the page, if no dialog is open) work.
A single character without Ctrl or Alt is typed instead while a text field
has the focus. The browser's own keys above always win, and Ctrl+H, Ctrl+I,
Ctrl+J and Ctrl+M never work, because terminals send them as Backspace, Tab
and Enter.

### Embedded documents

An `iframe` shows its document inside its box; the document has its own
styles, form state and dialogs. Its links and controls take the place of the
iframe in the Tab order, and scrolling keys scroll the innermost box around
the focus, inside or outside the iframe. Links and forms inside an iframe
navigate only the iframe, and those navigations are not added to the history;
with `target="_top"` they navigate the whole page. A dialog inside an iframe
is centered on the iframe and blocks only it; Escape closes it while the
focus is inside the iframe. An iframe without `src` is empty. A document
that embeds itself (directly or through other iframes), or iframes nested
more than 5 deep, show an error page instead.

### Mouse

Clicking a link follows it; clicking a button, checkbox, radio button or
select activates it; clicking a text field focuses it. Clicking a label acts
on its control.

### Forms

Submitting checks `required` controls first and focuses the first empty
one. In file mode a valid form is then not sent anywhere (spec section 8.4);
the status bar says how many values would have been sent. In web mode, `get`
forms load the `action` URL with the data as its query, and `post` forms send
the data as the request body. Like links, forms in an iframe load their
result in the iframe unless they have `target="_top"`.

## Status

Implemented:

- Flow layout: paragraphs, headings, lists, `pre`, `blockquote`, `hr`, inline
  text styles, wrapping and alignment.
- Styling: `style` elements and attributes, the default style sheet, borders,
  padding and colors, and the `:focus` and `:focus-within` selectors.
- Links, fragments (`#id`), focus and history.
- `flex` and `grid` layout; each box scrolls on its own. Tables with a
  `height` scroll on their own too.
- Form controls: text, password and number fields, textareas, checkboxes,
  radio buttons, selects, submit and reset buttons, labels, `required`,
  `maxlength` and `disabled`.
- Tables: selectable rows, columns and cells, fixed rows and columns,
  vertical and horizontal scrolling, `href` on rows and cells, the
  selection as form data, and focusable links and controls in the cells of
  tables that are not selectable.
- Dialogs, `onclick` actions and access keys.
- Embedded documents (`iframe`).
- File mode, web mode (`http:` and `https:`) and app mode (embedding, see
  [embedding.md](embedding.md)), with `get` and `post` forms.

Not yet implemented: the future work listed in spec section 10.
