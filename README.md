# ginput

[![CI](https://github.com/jncss/ginput/actions/workflows/ci.yml/badge.svg)](https://github.com/jncss/ginput/actions/workflows/ci.yml)

Go library for interactive terminal input — text, numeric, list and yes/no
fields, and multi-field forms with navigation, validation, and a status line.

Terminal is put into *raw* mode; all rendering and editing is managed internally.

---

## Table of contents

1. [Installation](#installation)
2. [Quick start](#quick-start)
3. [Single-field input (`Input`)](#single-field-input-input)
4. [Numeric field (`NumericInput`)](#numeric-field-numericinput)
5. [Lists and yes/no (`SelectInput`, `BoolInput`)](#lists-and-yesno-selectinput-boolinput)
6. [Dates (`DateInput`)](#dates-dateinput)
7. [Files (`FileInput`)](#files-fileinput)
8. [Validators](#validators)
9. [Interactive forms (`Form`)](#interactive-forms-form)
10. [Field rules](#field-rules)
11. [Form layout](#form-layout)
12. [Labels and separators](#labels-and-separators)
13. [Status line](#status-line)
14. [Stay-on-form mode and `OnSubmit`](#stay-on-form-mode-and-onsubmit)
15. [Field callbacks](#field-callbacks)
16. [JSON-defined forms](#json-defined-forms)
17. [Persisting form values](#persisting-form-values)
18. [Color system](#color-system)
19. [Errors](#errors)
20. [Multi-page forms (`MultiForm`)](#multi-page-forms-multiform)
21. [Project structure](#project-structure)
22. [License](#license)

---

## Installation

```bash
go get github.com/jncss/ginput
```

Only external dependency: [`golang.org/x/term`](https://pkg.go.dev/golang.org/x/term).

---

## Quick start

```go
import "github.com/jncss/ginput"
```

With chained options:

```go
text, err := ginput.New(20).
    WithPrompt("Name: ").
    WithBrackets().
    Read()
```

---

## Single-field input (`Input`)

`Input` is a single-line text field limited to a fixed number of runes.

The limit counts characters, not columns: double-width characters (CJK, emoji)
count as one. The field is drawn `maxLen` columns wide and grows only if the
text needs more. Emoji made of several runes (skin tones, families, flags)
count as several characters, and the cursor may be off on terminals that draw
them as one.

### Constructor

| Function | Description |
|---|---|
| `New(maxLen int) *Input` | Creates a field accepting at most `maxLen` runes (min 1) |
| `ReadString(maxLen int) (string, error)` | Shorthand for `New(maxLen).Read()` |

### Configuration (chainable)

| Method | Description |
|---|---|
| `WithPrompt(s string)` | Text displayed before the field |
| `WithField()` | Shows the empty positions up to `maxLen` (enabled by default) |
| `WithBrackets()` | Surrounds the field with `[` `]`; implicitly enables `WithField` |
| `WithPlaceholder(r rune)` | Rune for empty positions (default: a continuous underline) |
| `WithMask(r rune)` | Replaces each typed character with the given rune (e.g. `'*'`). `0` to disable |
| `WithDefault(val string)` | Pre-fills the field (truncated if longer than `maxLen`) |
| `WithValidator(fn func(rune, []rune) bool)` | Per-rune filter; returns `false` to reject |
| `WithPromptColor(c Color)` | ANSI color for the prompt text |
| `WithInputColor(c Color)` | ANSI color for the editable area |
| `WithInput(f *os.File)` | Input source (default `os.Stdin`) |
| `WithOutput(w io.Writer)` | Output destination (default `os.Stdout`) |

### `Read() (string, error)`

Reads input in raw mode. Returns the entered text on **Enter**, or a sentinel error on **Ctrl-C** / **Ctrl-D**.

### Editing keys

| Key | Action |
|---|---|
| **Enter** | Confirms input |
| **Backspace** | Deletes character before cursor |
| **Delete** | Deletes character under cursor |
| **← / →** | Moves cursor left / right |
| **Home** / **Ctrl-A** | Cursor to start |
| **End** / **Ctrl-E** | Cursor to end |
| **Ctrl-K** | Delete from cursor to end |
| **Ctrl-U** | Clear entire line |
| **Ctrl-C** | `ErrInterrupt` |
| **Ctrl-D** | `ErrEOF` (only when empty) |

### Examples

```go
// With brackets and a default.
name, _ := ginput.New(20).
    WithPrompt("Name: ").
    WithBrackets().
    WithDefault("Joan").
    Read()
// Terminal: Name: [Joan________________]
```

```go
// Password.
pass, _ := ginput.New(32).WithPrompt("Password: ").WithMask('*').Read()
// Terminal: Password: ******
```

```go
// Custom placeholder.
code, _ := ginput.New(6).
    WithPrompt("Code: ").
    WithBrackets().
    WithPlaceholder('·').
    WithValidator(ginput.ValidDigits).
    Read()
// Terminal: Code: [12····]
```

---

## Numeric field (`NumericInput`)

Right-to-left numeric entry (calculator-style). Each digit shifts existing
digits left; **Backspace** removes the rightmost digit. The value is always
displayed right-aligned in a fixed-width area.

### Constructor

| Function | Description |
|---|---|
| `NewNumeric(maxIntegers, decimals int) *NumericInput` | Up to `maxIntegers` integer digits + `decimals` decimal places (at most 18 digits in total; larger sizes are reduced) |

### Configuration (chainable)

| Method | Description |
|---|---|
| `WithPrompt(s string)` | Text before the field |
| `WithBrackets()` | Surrounds the field with `[` `]` |
| `WithNegative()` | Allows negative values (`-` key toggles sign) |
| `WithDefault(val string)` | Initial value (e.g. `"9.99"`) |
| `WithPromptColor(c Color)` | ANSI color for the prompt |
| `WithInputColor(c Color)` | ANSI color for the editable area |
| `WithInput(*os.File)` | Input source |
| `WithOutput(io.Writer)` | Output destination |

### `Read() (string, error)`

Returns the formatted value as a string (e.g. `"1234.56"`).

### Keys

| Key | Action |
|---|---|
| **0–9** | Append digit |
| **Backspace** | Remove rightmost digit |
| **-** | Toggle sign, before or after the digits (only with `WithNegative`) |
| **Ctrl-U** | Reset to zero |
| **Enter / Tab / ↓** | Confirm / next field |
| **Shift-Tab / ↑** | Previous field |
| **Ctrl-C** | `ErrInterrupt` |
| **Ctrl-D** | `ErrEOF` (only when value is zero) |

### Examples

```go
// Standalone.
price, _ := ginput.NewNumeric(6, 2).
    WithPrompt("Price: ").
    WithBrackets().
    WithDefault("9.99").
    Read()
// Terminal: Price: [ 1234.56]
```

```go
// In a form.
results, _ := ginput.NewForm().
    Add("name",  ginput.New(20).WithPrompt("Name:  ").WithBrackets()).
    AddNumeric("price", ginput.NewNumeric(6, 2).WithPrompt("Price: ").WithBrackets()).
    AddNumeric("qty",   ginput.NewNumeric(4, 0).WithPrompt("Qty:   ").WithBrackets()).
    Read()
```

```json
// Via JSON.
{ "key": "price", "type": "numeric", "prompt": "Price: ",
  "maxIntegers": 6, "decimals": 2, "brackets": true, "default": "9.99" }
```

---

## Lists and yes/no (`SelectInput`, `BoolInput`)

`SelectInput` chooses one option of a list, and `BoolInput` answers a yes/no
question. Both take one row and show the current option:

```
Size:       < Medium > 2/3
Newsletter: < Yes >
```

```go
size, err := ginput.NewSelect().
    WithPrompt("Size: ").
    WithOption("s", "Small").
    WithOption("m", "Medium").
    WithOption("l", "Large").
    WithDefault("m").
    Read() // "s", "m" or "l"

color, err := ginput.NewSelect("red", "green", "blue").Read() // same value and label

ok, err := ginput.NewBool().WithPrompt("Continue? ").Read() // true or false
```

```go
// In a form. The value of a yes/no field is "true" or "false".
form.
    AddSelect("size", ginput.NewSelect("S", "M", "L").WithPrompt("Size: ")).
    AddBool("news", ginput.NewBool().WithPrompt("Butlletí: ").WithLabels("Sí", "No"))
```

```json
{ "key": "size", "type": "select", "prompt": "Size: ", "default": "m",
  "options": [ { "value": "s", "label": "Small" }, { "value": "m", "label": "Medium" } ] },
{ "key": "color", "type": "select", "prompt": "Color: ", "options": ["red", "green"] },
{ "key": "news", "type": "bool", "prompt": "Butlletí: ", "yesLabel": "Sí", "noLabel": "No" }
```

### Configuration (chainable)

| Method | Applies to | Description |
|---|---|---|
| `WithOption(value, label string)` | list | Adds an option that returns `value` and shows `label` |
| `WithDefault(value string)` / `WithDefault(v bool)` | list / yes/no | Option selected at the start (default: the first one / No) |
| `WithList(rows int)` | list | Lets the user open the options as a [drop-down list](#long-lists) |
| `WithLabels(yes, no string)` | yes/no | Texts shown (default `Yes` and `No`) |
| `WithPrompt`, `WithPromptColor`, `WithInputColor`, `WithInput`, `WithOutput` | both | As in the other fields |

### Keys

| Key | Action |
|---|---|
| **→** / **Space** | Next option (wraps) |
| **←** | Previous option (wraps) |
| a letter | Next option that starts with it (**Y** / **N** in yes/no) |
| **Home** / **End** | First / last option |
| **Tab / ↓**, **Shift-Tab / ↑** | Next / previous field; without a form, next / previous option |
| **Enter** | Confirm |
| **Ctrl-C** / **Ctrl-D** | `ErrInterrupt` / `ErrEOF` |

### Long lists

With `WithList(rows)` the user can open the options as a list and filter it by
typing part of a label, ignoring case and accents:

```
Country: < an      > 1/2
         > Andorra
           France
```

```go
// In a form: Space opens the list, and so does typing the start of a label.
form.AddSelect("country", ginput.NewSelect(countries...).WithPrompt("Country: ").WithList(10))

// Without a form the list is open from the start, and Enter returns the option.
country, err := ginput.NewSelect(countries...).WithPrompt("Country: ").WithList(10).Read()
```

```json
{ "key": "country", "type": "select", "prompt": "Country: ", "options": ["Andorra", "France"], "listRows": 10 }
```

Up to `rows` options are shown at a time (10 if it is 0), or fewer if the terminal
is too short. A form is covered from the field down while the list is open, and
drawn again when it is closed. A `▼` after the field tells that it can be opened.

| Key in the list | Action |
|---|---|
| text, **Backspace**, **Ctrl-U** | Change the filter |
| **↑** / **↓**, **PageUp** / **PageDown**, **Home** / **End** | Move |
| **Enter** | Choose the option and close the list |
| **Tab** / **Shift-Tab** | Choose the option and go to the next / previous field |
| **Esc** | Close the list without changes |
| **Ctrl-C** | `ErrInterrupt` |

While the list is open the other keys of the form, such as the submit key and those
of `OnFn` and `OnCtrl`, have no effect.

### Multiple selection

`MultiSelectInput` lets the user mark any number of options. The field shows the
marked ones, and its list has a box for each option:

```
Extras: < Wifi, Parking            > 2/4 ▼
```
```
Extras: <                          > 2/4  [x] 2
          [x] Wifi
        > [ ] Breakfast
          [x] Parking
          [ ] Pool
```

```go
// Without a form the list is open from the start.
extras, err := ginput.NewMultiSelect("wifi", "breakfast", "parking").WithPrompt("Extras: ").Read() // a []string
```

```go
// In a form the value is a string, such as "wifi,parking".
form.AddMultiSelect("extras", ginput.NewMultiSelect().
    WithPrompt("Extras: ").
    WithOption("wifi", "Wifi").
    WithOption("parking", "Parking").
    WithDefault("wifi"))

results, err := form.Read()
for _, extra := range ginput.SplitValues(results["extras"]) { … }
```

```json
{ "key": "extras", "type": "multiselect", "prompt": "Extras: ", "options": ["wifi", "parking"], "default": "wifi,parking" }
```

| Key in the list | Action |
|---|---|
| **Space** | Mark or unmark the option |
| **Ctrl-A** | Mark all the options shown, or unmark them if all are marked |
| text | Filter; after marking an option, start a new filter |
| **Enter** | Accept the marks and close the list |
| **Tab** / **Shift-Tab** | The same, and go to the next / previous field |
| **Esc** | Close the list and leave the marks as they were |

The other keys are those of [long lists](#long-lists). In the field, Space or the
start of a label open the list.

- Values are in the order of the list. `SplitValues` and `JoinValues` convert them
  from and to a string; a comma inside a value is written `\,`.
- `WithList(rows)` sets the rows of the list (default 10), and `WithWidth(cols)` the
  width of the field (by default what all labels need, up to 40).
- Options must have a value that is not empty.
- With the rule `Required`, at least one option must be marked.

### Required options

An option is always selected. To make the user choose one, start with an empty
option and make the field required:

```go
form.
    AddSelect("size", ginput.NewSelect().WithOption("", "Choose…").WithOption("s", "Small")).
    WithRules("size", ginput.Required().Message("Choose a size"))
```

---

## Dates (`DateInput`)

`DateInput` is a field to type a date. The separators are always shown, and only
the digits are typed:

```
Birth date: 24/12/YYYY
```

```go
date, err := ginput.NewDate("DD/MM/YYYY").
    WithPrompt("Start: ").
    WithDefault(time.Now()).
    Read() // a time.Time, at midnight UTC

if date.IsZero() {
    // left empty
}
```

```go
// In a form. The value is always "YYYY-MM-DD", or "" if the field is empty.
form.
    AddDate("birth", ginput.NewDate("DD/MM/YYYY").WithPrompt("Birth date: ").WithMax(time.Now())).
    WithRules("birth", ginput.Required())
```

```json
{ "key": "start", "type": "date", "prompt": "Start: ", "format": "DD/MM/YYYY",
  "default": "today", "min": "2026-01-01", "max": "2026-12-31" }
```

The format is any text with `DD`, `MM` and `YYYY` once each, in any order.
`NewDate` panics if it is not valid. The format only changes what is shown:
results, `SetValue`, and dates in JSON use `YYYY-MM-DD`, which sorts by date and
works in SQL. JSON definitions also accept `"today"`.

A date that is incomplete, does not exist, or is outside the limits is not
accepted. No [rule](#field-rules) is needed: a form stays open and shows a message
in the status line, and `Read` shows it next to the field. Until the date is
complete and exists, `GetValue` and the callbacks see an empty value.

### Configuration (chainable)

| Method | Description |
|---|---|
| `WithDefault(t time.Time)` | Initial date (default: empty) |
| `WithMin(t time.Time)`, `WithMax(t time.Time)` | First and last date accepted |
| `WithMessage(text string)` | Text shown when the date is not accepted, whatever the reason. To translate a whole form, see [Translating the messages](#translating-the-messages) |
| `WithPlaceholder(r rune)` | Character for the missing digits (default: the letters of the format) |
| `WithBrackets()` | Surround with `[` `]` |
| `WithPrompt`, `WithPromptColor`, `WithInputColor`, `WithInput`, `WithOutput` | As in the other fields |

### Keys

| Key | Action |
|---|---|
| **0–9** | Write a digit over the current one |
| **/** **-** **.** **Space** | Finish the day or month: `3/` is `03/` |
| **←** / **→**, **Home** / **End** | Move between digits |
| **Backspace** / **Delete** | Delete the previous / current digit |
| **Ctrl-U** | Clear the field |
| **Enter / Tab / ↓** | Confirm / next field |
| **Shift-Tab / ↑** | Previous field |
| **Ctrl-C** | `ErrInterrupt` |
| **Ctrl-D** | `ErrEOF` (only when the field is empty) |

---

## Files (`FileInput`)

`FileInput` is a field for the path of a file or folder. The path can be typed, or
chosen from a list that shows the contents of a folder:

```
Data: ~/data/re  1/2
      > reports/
        readme.txt
```

```go
// Without a form the list is open from the start.
path, err := ginput.NewFile().WithPrompt("Data: ").WithDir("~/data").Read()
```

```go
// In a form. Ctrl-O opens the list, and so does Space if the field is empty.
form.
    AddFile("data",   ginput.NewFile().WithPrompt("Data:   ").WithExtensions(".csv", ".json")).
    AddFile("output", ginput.NewFile().WithPrompt("Output: ").WithNew()).
    AddFile("backup", ginput.NewFolder().WithPrompt("Backup: "))
```

```json
{ "key": "data", "type": "file", "prompt": "Data: ", "dir": "~/data", "extensions": [".csv", ".json"] },
{ "key": "output", "type": "file", "prompt": "Output: ", "new": true },
{ "key": "backup", "type": "folder", "prompt": "Backup: " }
```

The value is always an absolute path, or `""` if the field is empty. The screen
shows it in a shorter form: relative to the starting folder, or with `~` for the
home directory. Paths typed by the user can be written in the same way.

A file or folder that does not exist is not accepted: a form stays open and shows a
message in the status line, and `Read` shows it next to the field.

### Configuration (chainable)

| Method | Description |
|---|---|
| `WithDir(dir string)` | Folder where the list starts, and to which typed paths are relative (default: the current directory) |
| `WithExtensions(extensions ...string)` | Accept and list only files whose name ends in one of them, ignoring case |
| `WithNew()` | Accept also a file that does not exist, in a folder that does. The program must ask before writing over a file that exists |
| `WithHidden()` | List always the files that start with a dot |
| `WithDefault(path string)` | Initial path |
| `WithWidth(cols int)` | Width of the field (default 40); a longer path scrolls |
| `WithList(rows int)` | Rows of the list (default 10) |
| `WithMessage(text string)` | Text shown when the path is not accepted, whatever the reason |
| `WithBrackets`, `WithPrompt`, `WithPromptColor`, `WithInputColor`, `WithInput`, `WithOutput` | As in the other fields |

### Keys

The field is edited like a [text field](#single-field-input-input). In the list:

| Key | Action |
|---|---|
| text, **Backspace**, **Ctrl-U** | Change the filter |
| **↑** / **↓**, **PageUp** / **PageDown**, **Home** / **End** | Move |
| **Enter** | Open the folder, or choose the file |
| **→** or **/** | Open the folder |
| **←** | Go to the parent folder |
| **Tab** / **Shift-Tab** | Like Enter, and go to the next / previous field |
| **Esc** | Close the list without changes |
| **Ctrl-C** | `ErrInterrupt` |

- To choose a folder, press **Enter** on `./`, which is the folder shown, or
  **Tab** on another one.
- With `WithNew`, type the name of the new file and press **Enter** when nothing
  matches it.
- Files that start with a dot are listed when the filter does too. Those with
  control characters in the name are never listed.
- `OnCtrl('O', …)` takes precedence over opening the list.

---

## Validators

Validators are `func(rune, []rune) bool` functions passed to `WithValidator`.
They receive the candidate rune and the current buffer; return `false` to reject.
When inserting before existing text, the characters that follow are checked
again, so that for example no digit can be placed before a minus sign.

### Predefined validators

| Variable | Accepts |
|---|---|
| `ValidDigits` | ASCII digits 0–9 |
| `ValidLetters` | Unicode letters |
| `ValidAlphaNum` | Unicode letters or ASCII digits |
| `ValidUppercase` | Unicode uppercase letters |
| `ValidLowercase` | Unicode lowercase letters |
| `ValidASCII` | Printable ASCII (U+0020–U+007E) |
| `ValidHex` | Hexadecimal digits (0–9, a–f, A–F) |
| `ValidNoSpace` | Any non-whitespace character |

### Factory validators

| Function | Description |
|---|---|
| `ValidAllowRunes(chars string)` | Accepts only runes in `chars` |
| `ValidRejectRunes(chars string)` | Rejects runes in `chars` |
| `ValidInteger()` | Digits + optional leading `-` |
| `ValidDecimal(sep rune)` | Digits + optional `-` + at most one `sep` |

### Combinators

| Function | Description |
|---|---|
| `ValidAll(vs ...)` | AND — all must accept |
| `ValidAny(vs ...)` | OR — any may accept |

### Validator expressions (JSON)

The `validators` array on a text field accepts expression strings.
Multiple expressions are AND-combined.

| Expression | Equivalent |
|---|---|
| `"digits"` | `ValidDigits` |
| `"letters"` | `ValidLetters` |
| `"alphaNum"` | `ValidAlphaNum` |
| `"uppercase"` | `ValidUppercase` |
| `"lowercase"` | `ValidLowercase` |
| `"ascii"` | `ValidASCII` |
| `"hex"` | `ValidHex` |
| `"noSpace"` | `ValidNoSpace` |
| `"integer"` | `ValidInteger()` |
| `"decimal"` | `ValidDecimal('.')` |
| `"decimal:<sep>"` | `ValidDecimal(sep)` |
| `"allow:<chars>"` | `ValidAllowRunes(chars)` |
| `"reject:<chars>"` | `ValidRejectRunes(chars)` |

### Examples

```go
// Digits only.
ginput.New(6).WithBrackets().WithValidator(ginput.ValidDigits).Read()

// Decimal with comma separator.
ginput.New(12).WithValidator(ginput.ValidDecimal(',')).Read()

// Printable ASCII without spaces.
ginput.New(20).WithValidator(ginput.ValidAll(ginput.ValidASCII, ginput.ValidNoSpace)).Read()

// Filename: reject illegal characters.
ginput.New(40).WithValidator(ginput.ValidRejectRunes(`/\:*?"<>|`)).Read()
```

---

## Interactive forms (`Form`)

`Form` renders multiple fields on consecutive terminal lines and lets the
user navigate between them.

### Constructor

```go
form := ginput.NewForm()
```

### Adding fields

| Method | Description |
|---|---|
| `Add(key string, *Input) *Form` | Appends a text field |
| `AddNumeric(key string, *NumericInput) *Form` | Appends a numeric field |
| `AddSelect(key string, *SelectInput) *Form` | Appends a list to choose from |
| `AddMultiSelect(key string, *MultiSelectInput) *Form` | Appends a list to mark any number of options |
| `AddBool(key string, *BoolInput) *Form` | Appends a yes/no field |
| `AddDate(key string, *DateInput) *Form` | Appends a date field |
| `AddFile(key string, *FileInput) *Form` | Appends a field for the path of a file or folder |
| `AddLabel(key string, *Label) *Form` | Appends a read-only label (see [Labels](#labels-and-separators)) |
| `AddSeparator() *Form` | Appends a blank separator line |
| `GetLabel(key string) *Label` | Retrieves a label by key for dynamic updates |

### Form configuration (chainable)

| Method | Description |
|---|---|
| `WithMessages(m Messages)` | Translates the texts that the form shows by itself (see [Translating the messages](#translating-the-messages)) |
| `WithRules(key string, rules ...Rule)` | Conditions to submit the form (see [Field rules](#field-rules)) |
| `OnSubmit(fn func(map[string]string) error)` | Callback on submit; return `Invalid(field, msg)` to keep the form open, any other error → `Read` returns it |
| `WithSubmitKey(key byte)` | Submit trigger key (default `'\r'` = Enter) |
| `WithSubmitFn(n int)` | F-key 1–12 as submit trigger; Enter always advances |
| `WithEscCancel()` | Esc cancels the form, like Ctrl-C. By default it does nothing |
| `WithEscConfirm()` | The same, but if the user has changed something Esc has to be pressed twice |
| `WithStayOnForm(clearKeys ...string)` | Keep form active after each submit (see [Stay-on-form](#stay-on-form-mode-and-onsubmit)) |
| `Focus(key string)` | Field to focus after stay-on-form redraw |
| `OnEnter(key string, fn)` | Callback fired when focus arrives at a field (see [Field callbacks](#field-callbacks)) |
| `OnExit(key string, fn)` | Callback fired when focus leaves a field |
| `OnChange(key string, fn)` | Callback fired on every value change in a field |
| `OnFn(n int, fn)` | Callback fired when F-key n (1–12) is pressed from any field |
| `OnCtrl(char byte, fn)` | Callback fired when Ctrl+char is pressed from any field |
| `WithHeader(text string)` | Static text above the fields |
| `WithHeaderColor(c Color)` | Color for the header |
| `WithFooter(text string)` | Static text below the fields |
| `WithFooterColor(c Color)` | Color for the footer |
| `WithStatusColor(c Color)` | Color for the status line; reserves the status area (see [Status line](#status-line)) |
| `WithLabelColor(c Color)` | Default prompt color for all fields |
| `WithInputColor(c Color)` | Default editable-area color for all fields |
| `WithOffsetX(n int)` | Left margin for the entire form |
| `WithOffsetY(n int)` | Blank lines above the form |
| `WithContentOffsetX(n int)` | Extra left margin for fields only (not header/footer) |
| `WithFieldOffset(key string, x int)` | Extra left margin for a single field |
| `WithInput(*os.File)` | Input source (default `os.Stdin`) |
| `WithOutput(io.Writer)` | Output destination (default `os.Stdout`) |

### Status line methods

| Method | Description |
|---|---|
| `SetStatus(msg string, clearAfterSecs int)` | Sets the status message; auto-clears after `n` seconds (0 = permanent) |
| `ClearStatus()` | Clears the status message immediately |

### `Read() (map[string]string, error)`

Renders the form and reads all fields. Returns a `map[string]string` keyed
by the names given when the fields were added. Labels and separators are omitted.

### Form navigation keys

| Key | Action |
|---|---|
| **Tab** / **↓** | Next field (circular) |
| **Shift-Tab** / **↑** | Previous field (circular) |
| **Enter** | Next field; submit on last field (or always advance if a custom submit key is set) |
| **Ctrl-C** | `ErrInterrupt` |
| **Esc** | Nothing, or `ErrInterrupt` after `WithEscCancel` or `WithEscConfirm`. If a list is open, it only closes the list |
| **Ctrl-D** | `ErrEOF` (not if the active field is a text field with text or a number other than zero) |

All single-field editing keys (←/→, Home, End, Ctrl-A/E/K/U,
Backspace, Delete) apply to the active field.

### Cancelling with Esc

`WithEscCancel` makes Esc cancel the form at once. With `WithEscConfirm`, if the
user has changed something the status line asks first:

```
Name: Anna Puig

There are changes: press Esc again to discard them
```

Esc again cancels the form, and any other key goes on editing. What a callback
writes with `SetValue` in a field that the user has not touched is not a change,
and neither is a field left again as it was. Ctrl-C never asks.

### Basic example

```go
results, err := ginput.NewForm().
    Add("first", ginput.New(20).WithPrompt("First name: ").WithBrackets()).
    Add("last",  ginput.New(20).WithPrompt("Last name:  ").WithBrackets()).
    Add("email", ginput.New(40).WithPrompt("Email:      ").WithBrackets()).
    Add("pass",  ginput.New(32).WithPrompt("Password:   ").WithBrackets().WithMask('*')).
    OnSubmit(func(v map[string]string) error {
        if v["first"] == "" {
            return fmt.Errorf("first name is required")
        }
        return nil
    }).
    Read()
```

Terminal appearance:
```
First name: [Joan________________]
Last name:  [____________________]
Email:      [_______________________________________]
Password:   [********************************]
```

---

## Field rules

Rules are conditions that a field must meet to submit the form. They are checked
before `OnSubmit`; if one is not met the form stays open, its message is shown in
the status line, and the cursor moves to the field.

```go
form.
    WithRules("name",  ginput.Required().Message("Cal indicar un nom")).
    WithRules("email", ginput.Required(), ginput.Email()).
    WithRules("zip",   ginput.Pattern(`\d{5}`).Message("The ZIP code has 5 digits")).
    WithRules("start", ginput.Date("DD/MM/YYYY"))
```

| Rule | The value must |
|---|---|
| `Required()` | Not be empty: some text, a number other than zero, a date, an option with a value, some mark, or *yes* |
| `MinLen(n int)` | Have at least `n` characters |
| `Pattern(expr string)` | Match the whole regular expression (panics if it is not valid) |
| `Email()` | Look like an e-mail address |
| `Date(format string)` | Be a date that exists, with `DD`, `MM` and `YYYY` in any order. For text fields; a [`DateInput`](#dates-dateinput) does not need it |
| `Check(fn func(string) error)` | Be accepted by `fn`, whose error is shown |

- `.Message(text)` changes the message of a rule. To translate those of the whole
  form, see [Translating the messages](#translating-the-messages).
- An empty field only fails `Required` and `Check`, so optional fields can have a
  format.
- Rules of a field are checked in order, and fields from first to last. Only the
  first problem is shown.
- In a `MultiForm`, add them with `Page.WithRules`. All pages are checked, and the
  form goes to the page of the field.
- Rules do not apply to fields read on their own, without a form.

To compare several fields, such as a repeated password, use
[`OnSubmit`](#onsubmit). To reject characters while typing, use
[validators](#validators).

In JSON:

```json
{ "key": "name",  "maxLen": 40, "required": true, "minLen": 2 },
{ "key": "email", "maxLen": 60, "format": "email", "message": "Correu incorrecte" },
{ "key": "start", "maxLen": 10, "format": "date:DD/MM/YYYY" },
{ "key": "zip",   "maxLen": 5,  "pattern": "\\d{5}" },
{ "key": "terms", "type": "bool", "required": true, "message": "You must accept the terms" }
```

### Translating the messages

`WithMessages` changes the texts that a `Form` or a `MultiForm` shows by itself.
Define them once and use them in all your forms:

```go
var catala = ginput.Messages{
    Required:  "Aquest camp és obligatori",
    MinLen:    "Calen almenys {min} caràcters",
    Pattern:   "Format incorrecte",
    Email:     "Adreça electrònica incorrecta",
    Date:      "Data incorrecta ({format})",
    DateMin:   "La data ha de ser {date} o posterior",
    DateMax:   "La data ha de ser {date} o anterior",
    File:      "El fitxer no existeix",
    Folder:    "La carpeta no existeix",
    Extension: "El nom del fitxer ha d'acabar en {extensions}",
    Discard:   "Hi ha canvis: torneu a prémer Esc per descartar-los",
    Yes:       "Sí",
    No:        "No",
}

form.WithMessages(catala)
```

| Field | JSON key | English text |
|---|---|---|
| `Required` | `required` | This field is required |
| `MinLen` | `minLen` | At least {min} characters are required |
| `Pattern` | `pattern` | Invalid format |
| `Email` | `email` | Invalid e-mail address |
| `Date` | `date` | Invalid date ({format}) |
| `DateMin` | `dateMin` | The date must be {date} or later |
| `DateMax` | `dateMax` | The date must be {date} or earlier |
| `File` | `file` | The file does not exist |
| `Folder` | `folder` | The folder does not exist |
| `Extension` | `extension` | The name of the file must end in {extensions} |
| `Discard` | `discard` | There are changes: press Esc again to discard them |
| `Yes` | `yes` | Yes |
| `No` | `no` | No |

- The names in braces are replaced by their values.
- Texts that are left empty are shown in English.
- The text of a rule (`.Message`) or a field (`WithMessage`, `WithLabels`, or
  `message`, `yesLabel` and `noLabel` in JSON) is used instead of these.
- A `MultiForm` uses its own messages for all its pages.
- Fields read on their own, without a form, are not affected.

In JSON, `messages` goes next to `fields`, or `pages` in a multi-page form. For a
form loaded from JSON you can also call `WithMessages` before `Read`.

```json
{
  "messages": { "required": "Aquest camp és obligatori", "yes": "Sí" },
  "fields": [ { "key": "name", "prompt": "Nom: ", "maxLen": 40, "required": true } ]
}
```

---

## Form layout

### Offsets

Three offset levels control positioning:

| Level | Method / JSON | Effect |
|---|---|---|
| **Entire form** | `WithOffsetX(n)` / `"offsetX"` | Shifts header, fields, footer, and status right by `n` columns |
| **Entire form** | `WithOffsetY(n)` / `"offsetY"` | Inserts `n` blank lines above the form |
| **Fields only** | `WithContentOffsetX(n)` / `"contentOffsetX"` | Extra left margin for fields (not header/footer); stacks with `offsetX` |
| **Single field** | `WithFieldOffset(key, x)` / field `"offsetX"` | Extra margin for one field; stacks with both |

Effective field margin: `offsetX + contentOffsetX + field.offsetX`

```go
form.WithOffsetX(2).WithFieldOffset("table", 2)
```

```json
{
  "offsetX": 2,
  "fields": [
    { "key": "host",  "prompt": "Host:  ", "maxLen": 32, "brackets": true },
    { "key": "table", "prompt": "Table: ", "maxLen": 32, "brackets": true, "offsetX": 2 }
  ]
}
```

Result (`.` = space):
```
..Host:  [                              ]
..Table:   [                              ]
```

### Vertical anatomy of a rendered form

```
  [blank lines ← offsetY]
  Header                          ← WithHeader
  (blank separator line)
  Field 1                         ← fields area
  Field 2
  ...
  (blank separator line)
  Footer                          ← WithFooter
  (blank separator line)
  Status message                  ← status line (SetStatus / WithStatusColor)
```

### Forms taller than the terminal

If the form does not fit on the terminal, only part of the fields is shown and
they scroll to follow the cursor, while the header, footer and status line stay
in place. Two extra rows tell how many rows are hidden above and below:

```
Registration

↑ 3
City:    [Girona______________]
Zip:     [17001_]
Country: [Spain_______________]
↓ 5

Tab/↑↓ to navigate
```

When the form ends, all its fields are printed. On very short terminals the
header scrolls away to leave space for the fields. A form with only labels is
scrolled with **↑** / **↓** and closed with **Enter**. All this also applies to
each page of a `MultiForm`.

### Resizing the terminal

Forms and single fields adapt when the terminal is resized. A form is drawn
again in place if it still fits in the new width, and what was above it stays
on screen. Otherwise the visible screen is cleared and the form is drawn at the
top, because terminals differ in how they rearrange lines that no longer fit.

A text field wider than the terminal shows only part of the text, which scrolls
horizontally with the cursor.

---

## Labels and separators

Two non-interactive items can be placed anywhere in the field list.
Both are skipped during Tab/↑↓ navigation and produce no entry in the results map.

### Separator

A blank line that visually separates groups of fields.

```go
form.AddSeparator()
```

JSON: `{ "type": "separator" }`

### Label

A read-only line with a prompt prefix and a message text that can be updated
programmatically.

```go
status := ginput.NewLabel("Status: ", "ready").
    WithLabelColor(ginput.ColorBrightBlack).
    WithTextColor(ginput.ColorCyan)

form.AddLabel("status", status)

// Update from OnSubmit:
status.Set("Done!")
```

| Method | Description |
|---|---|
| `NewLabel(label, text string) *Label` | Creates a label |
| `Set(text string)` | Updates the message text |
| `WithLabelColor(c Color) *Label` | Color for the prefix |
| `WithTextColor(c Color) *Label` | Color for the message |

When the form was built from JSON, use `form.GetLabel("status")` to get the reference.

JSON:
```json
{ "type": "label", "key": "status",
  "prompt": "Status: ", "promptColor": "brightBlack",
  "text": "ready",      "textColor": "cyan" }
```

---

## Status line

The status line is a dedicated area rendered **below the footer** for
transient messages (success/error feedback, progress, etc.). Unlike a
`Label`, which is part of the field list, the status line sits outside
the form's field area and supports automatic timed clearing.

### Enabling the status area

Call `WithStatusColor` at build time to reserve the area and set its color:

```go
form.WithStatusColor(ginput.ColorCyan)
```

Or in JSON: `"statusColor": "cyan"`.

Calling `SetStatus` also implicitly enables the area if it hasn't been configured yet.

### Setting a message

```go
form.SetStatus("Saved → output.sql", 4)  // auto-clears after 4 seconds
form.SetStatus("Error: not found", 0)     // stays until next SetStatus / ClearStatus
form.ClearStatus()                        // clears immediately
```

`SetStatus` can be called from any callback. The message is shown as soon as
the callback returns.

### Auto-clear behaviour

When `clearAfterSecs > 0`, the read loop sets a short read-deadline on the
input file so the message disappears promptly even if the user does not press
any key.

### Example with `OnSubmit`

```go
form.OnSubmit(func(v map[string]string) error {
    out, err := process(v)
    if err != nil {
        form.SetStatus("Error: "+err.Error(), 4)
    } else {
        form.SetStatus("Saved → "+out, 4)
    }
    return nil
})
form.WithStayOnForm("query").Focus("query")
form.WithStatusColor(ginput.ColorCyan)
```

Terminal appearance (status visible for 4 seconds after each submit):

```
  MySQL · Export CREATE TABLE

    Host:     [localhost_______________________]
    Port:     [3306_]
    User:     [root____________________________]
    Password: [********************************]
    Database: [mydb____________________________]

    Table:    [________________________________]

  Enter on last field to submit  ·  Tab/↑↓ to navigate  ·  Ctrl-C to cancel

  Saved → CLIENTS.sql
```

---

## Stay-on-form mode and `OnSubmit`

### `OnSubmit`

`OnSubmit` registers a callback invoked when the form is submitted and all fields
meet their [rules](#field-rules).
What it returns decides what happens next:

| Return value | Effect |
|---|---|
| `nil` | The form is accepted |
| `ginput.Invalid(field, msg)` | The form stays open so the user can correct it |
| any other error | `Read` returns that error immediately |

```go
form.OnSubmit(func(v map[string]string) error {
    if v["password"] != v["password2"] {
        return ginput.Invalid("password", "Passwords do not match") // stay and correct
    }
    if err := save(v); err != nil {
        return err // Read returns this error
    }
    return nil
})
```

With `Invalid` all values are kept, the message is shown in the status line
until the next submit, and the cursor moves to the named field. If the field is
empty or unknown the cursor stays where it is; if the message is empty the
status line is not changed. It works with or without `WithStayOnForm`.

`Invalid` returns a `*ValidationError`, which is also recognised when wrapped
with `%w`.

### `WithStayOnForm`

Keeps the form active after each successful submit. The optional key list
names which fields are reset; if empty, all fields are reset.

```go
form.WithStayOnForm("table")   // reset only "table" after each submit
form.Focus("table")            // put cursor on "table" after redraw
```

The form only exits via **Ctrl-C** (or **Esc**, after `WithEscCancel`), **Ctrl-D**, or when `OnSubmit` returns an
error other than `Invalid`.

### `Focus`

Sets which field receives focus after each stay-on-form redraw. Can be called
at build time (chainable) or from inside `OnSubmit` for dynamic focus control.

### Complete pattern (MySQL export example)

```go
form.OnSubmit(func(v map[string]string) error {
    // Save connection values (never the password).
    toSave := make(map[string]string, len(v))
    for k, val := range v {
        if k != "pass" && k != "table" {
            toSave[k] = val
        }
    }
    _ = ginput.SaveValues("settings.json", toSave)

    outFile, err := exportTable(v)
    if err != nil {
        form.SetStatus("Error: "+err.Error(), 4)
    } else {
        form.SetStatus("Saved → "+outFile, 4)
    }
    return nil // returning nil keeps the form active
})
form.WithStayOnForm("table").Focus("table")
```

---

## Field callbacks

Five event hooks let you react to field-level and keyboard events without
leaving the form active. All callbacks are registered at build time and
are triggered automatically by the `Read` loop.

Whatever a callback changes with `SetValue`, `Label.Set` or `SetStatus` is shown
as soon as it returns, also in other fields. `SetValue` does not trigger
`OnChange`, so fields can update each other without loops:

```go
form.OnChange("qty", func(_, qty string) {
    n, _ := strconv.Atoi(qty)
    form.SetValue("total", strconv.Itoa(n*price))
})
```

### Focus callbacks — `OnEnter` / `OnExit`

Fired when focus **arrives at** or **leaves** a named interactive field.
The callback receives the field key and a snapshot of all current field values.
Return value: none (effects only).

```go
func (f *Form) OnEnter(key string, fn func(key string, values map[string]string)) *Form
func (f *Form) OnExit (key string, fn func(key string, values map[string]string)) *Form
```

Typical uses:
- Show a contextual help message in the status line when entering a field.
- Validate the previous field's value when leaving it.
- Pre-fill related fields dynamically.

```go
form.
    OnEnter("email", func(key string, vals map[string]string) {
        form.SetStatus("Enter a valid e-mail address", 0)
    }).
    OnExit("email", func(key string, vals map[string]string) {
        if !strings.Contains(vals["email"], "@") {
            form.SetStatus("Invalid e-mail format", 3)
        } else {
            form.ClearStatus()
        }
    })
```

### Value-change callback — `OnChange`

Fired **after every keystroke** that modifies the value of a named field.
The callback receives the field key and the new string value.

```go
func (f *Form) OnChange(key string, fn func(key string, value string)) *Form
```

Typical uses:
- Live preview in a label.
- Real-time character counting in the status line.
- Cross-field conditional enabling.

```go
preview := ginput.NewLabel("Preview: ", "")
form.AddLabel("preview", preview)

form.OnChange("name", func(key, val string) {
    preview.Set(strings.ToUpper(val))
})
```

### Function-key callback — `OnFn`

Fired when the user presses **F1–F12** from any field.
The callback receives a snapshot of all current field values.
Returning a non-nil error exits `Read` with that error; returning `nil`
keeps the form active.

```go
func (f *Form) OnFn(n int, fn func(map[string]string) error) *Form
```

`OnFn` handlers have priority over a submit trigger registered with
`WithSubmitFn`.

```go
form.
    OnFn(2, func(vals map[string]string) error {   // F2 → save draft
        saveDraft(vals)
        form.SetStatus("Draft saved (F2)", 3)
        return nil  // stay on form
    }).
    OnFn(10, func(vals map[string]string) error {  // F10 → submit and exit
        return process(vals)  // nil = ok, non-nil = exit with error
    })
```

### Control-key callback — `OnCtrl`

Fired when the user presses **Ctrl+letter** from any field.
`char` can be uppercase or lowercase; both map to the same control byte
(e.g. `'S'` and `'s'` both catch **Ctrl-S**).
Returning a non-nil error exits `Read`; returning `nil` keeps the form active.

```go
func (f *Form) OnCtrl(char byte, fn func(map[string]string) error) *Form
```

> **Note:** `OnCtrl` has priority over the built-in editing shortcuts.
> Avoid registering `'A'`, `'E'`, `'K'`, or `'U'` unless you intentionally
> want to override `Home`, `End`, delete-to-end, and clear-line.

```go
form.OnCtrl('S', func(vals map[string]string) error {
    if err := save(vals); err != nil {
        form.SetStatus("Save error: "+err.Error(), 4)
        return nil // stay — let user correct the data
    }
    return fmt.Errorf("saved") // exit Read; caller handles this
})
```

### Combining callbacks

All five callback types can be freely combined on the same form:

```go
form.
    OnEnter("sku", func(k string, vals map[string]string) {
        form.SetStatus("Type the article SKU", 0)
    }).
    OnExit("sku", func(k string, vals map[string]string) {
        if vals[k] == "" {
            form.SetStatus("SKU is required", 3)
        }
    }).
    OnChange("price", func(k, v string) {
        labelTotal.Set(computeTotal(v, currentQty))
    }).
    OnFn(5, func(vals map[string]string) error {
        clearAll()
        return nil
    }).
    OnCtrl('S', func(vals map[string]string) error {
        return saveAndExit(vals)
    })
```

---

## JSON-defined forms

`NewFormFromJSON` builds a complete `*Form` from a JSON byte slice.

### Constructor functions

| Function | Description |
|---|---|
| `NewFormFromJSON(data []byte) (*Form, error)` | Parses JSON and returns a configured `*Form` |
| `NewFormFromDef(def FormDef) (*Form, error)` | Builds a `*Form` from a `FormDef` struct |

After creation, you can still chain `OnSubmit`, `WithStayOnForm`, `Focus`,
`SetStatus`, `WithInput`, `WithOutput`, etc. before calling `Read()`.

### Top-level JSON keys

| Key | Type | Description |
|---|---|---|
| `header` | string | Static text above the fields |
| `headerColor` | string | Color for the header |
| `footer` | string | Static text below the fields |
| `footerColor` | string | Color for the footer |
| `messages` | object | Translation of the texts that the form shows by itself (see [Translating the messages](#translating-the-messages)) |
| `statusColor` | string | Color for the status line; enables the status area |
| `labelColor` | string | Default prompt color for all fields |
| `inputColor` | string | Default editable-area color for all fields |
| `offsetX` | int | Left margin for the entire form |
| `offsetY` | int | Blank lines above the form |
| `contentOffsetX` | int | Extra left margin for fields only |
| `submitKey` | int | ASCII code of the submit key (0 = Enter) |
| `submitFn` | int | F-key number 1–12 as submit trigger |
| `escCancel` | bool | Esc cancels the form, like Ctrl-C |
| `escConfirm` | bool | The same, but pressed twice if there are changes |
| `fields` | array | Field definitions (see below) |

### Field JSON keys

| Key | Type | Applies to | Description |
|---|---|---|---|
| `key` | string | all fields | Field identifier (required except for labels) |
| `type` | string | all | `"text"` (default), `"numeric"`, `"select"`, `"multiselect"`, `"bool"`, `"date"`, `"file"`, `"folder"`, `"label"`, `"separator"` |
| `prompt` | string | all except separator | Text before the field |
| `maxLen` | int | text | Maximum runes (required, ≥ 1) |
| `maxIntegers` | int | numeric | Max integer digits (≥ 1) |
| `decimals` | int | numeric | Decimal places (0 = integer) |
| `negative` | bool | numeric | Allow negative values |
| `brackets` | bool | text, numeric, date, file, folder | Surround with `[` `]` |
| `field` | bool | text | Show empty positions without brackets |
| `placeholder` | string | text, date | Single character for empty positions (default: a continuous underline; in dates, the letters of the format) |
| `mask` | string | text | Single character mask (e.g. `"*"`) |
| `default` | string | all fields | Initial value; for bool `"true"` or `"false"`, for date `"YYYY-MM-DD"` or `"today"`. for multiselect the values separated by commas. An invalid date or a value that is not in `options` is ignored |
| `options` | []option | select, multiselect | Choices (required): strings, or objects with `value` and `label` |
| `listRows` | int | select | Lets the user open the options as a [list](#long-lists) with up to this many rows |
| `listRows` | int | multiselect, file, folder | Rows of the list (default 10) |
| `dir` | string | file, folder | Folder where the list starts (default: the current directory) |
| `extensions` | []string | file | Accepted endings of the name, e.g. `[".csv"]` |
| `new` | bool | file | Accept also a file that does not exist |
| `hidden` | bool | file, folder | List always the files that start with a dot |
| `width` | int | multiselect, file, folder | Columns of the field (default 40; for multiselect, up to 40) |
| `yesLabel`, `noLabel` | string | bool | Texts for true and false (default `"Yes"`, `"No"`) |
| `validators` | []string | text | Validator expressions (AND-combined) |
| `required` | bool | all fields | Reject an empty field on submit (see [Field rules](#field-rules)) |
| `minLen` | int | text | Minimum characters, if not empty |
| `pattern` | string | text | Regular expression for the whole value |
| `format` | string | text | `"email"`, `"date"` (`YYYY-MM-DD`) or another date format, e.g. `"date:DD/MM/YYYY"` |
| `format` | string | date | How the date is shown, e.g. `"DD/MM/YYYY"` (default `"YYYY-MM-DD"`) |
| `min`, `max` | string | date | First and last date accepted: `"YYYY-MM-DD"` or `"today"` |
| `message` | string | all fields | Shown when the value is not accepted, for `required`, `format`, a file that does not exist… |
| `promptColor` | string | all except separator | Color for prompt/label prefix |
| `inputColor` | string | all fields | Color for the editable area |
| `text` | string | label | Message content |
| `textColor` | string | label | Color for the message |
| `offsetX` | int | all except separator | Extra left margin for this field |

### `ApplyDefaults` / `LoadAndApplyDefaults`

Pre-fill field defaults from a previously saved values file:

```go
var def ginput.FormDef
json.Unmarshal([]byte(formJSON), &def)
ginput.LoadAndApplyDefaults("saved.json", &def)  // no-op if file doesn't exist
form, _ := ginput.NewFormFromDef(def)
```

### Full JSON example

```json
{
  "header": "MySQL · Export CREATE TABLE",
  "headerColor": "cyan",
  "footer": "Enter on last field to submit  ·  Tab/↑↓ to navigate  ·  Ctrl-C to cancel",
  "footerColor": "brightBlack",
  "statusColor": "cyan",
  "labelColor": "green",
  "offsetX": 2,
  "contentOffsetX": 2,
  "fields": [
    { "key": "host",  "prompt": "Host:     ", "maxLen": 32, "brackets": true, "default": "localhost" },
    { "key": "port",  "prompt": "Port:     ", "maxLen": 5,  "brackets": true, "default": "3306", "validators": ["digits"] },
    { "key": "user",  "prompt": "User:     ", "maxLen": 32, "brackets": true },
    { "key": "pass",  "prompt": "Password: ", "maxLen": 32, "brackets": true, "mask": "*" },
    { "key": "db",    "prompt": "Database: ", "maxLen": 32, "brackets": true },
    { "type": "separator" },
    { "key": "table", "prompt": "Table:    ", "maxLen": 32, "brackets": true, "validators": ["noSpace"] }
  ]
}
```

---

## Persisting form values

| Function | Description |
|---|---|
| `SaveValues(path string, values map[string]string) error` | Writes the map as indented JSON (perms `0600`) |
| `LoadValues(path string) (map[string]string, error)` | Reads a JSON file back into a map |
| `LoadAndApplyDefaults(path string, *FormDef) error` | Loads values and sets field defaults in one step (no-op if file missing) |

For a [`MultiForm`](#multi-page-forms-multiform), whose values are grouped by page:

| Function | Description |
|---|---|
| `SaveAllValues(path string, values map[string]map[string]string) error` | Like `SaveValues` |
| `LoadAllValues(path string) (map[string]map[string]string, error)` | Like `LoadValues` |
| `LoadAndApplyAllDefaults(path string, *MultiFormDef) error` | Like `LoadAndApplyDefaults` |

All values are saved as plain text, including those of fields with a mask. Remove
passwords from the map before saving it.

```go
// Save.
results, _ := form.Read()
ginput.SaveValues("settings.json", results)

// Restore.
values, _ := ginput.LoadValues("settings.json")
```

Produced file:
```json
{
	"city": "Barcelona",
	"country": "ES",
	"zip": "08001"
}
```

---

## Color system

`Color` is a `string` typedef wrapping ANSI SGR escape sequences.

### Predefined constants

| Constant | Description |
|---|---|
| `ColorDefault` | No escape; terminal default |
| `ColorBold` | Bold text |
| `ColorBlack` … `ColorWhite` | Standard 8 foreground colors |
| `ColorBrightBlack` … `ColorBrightWhite` | Bright (high-intensity) 8 colors |

### 256-color palette

```go
c := ginput.Color256(208) // orange
```

### Color names (JSON)

In JSON definitions, colors are specified as strings mapped to constants:

`"default"`, `"bold"`, `"black"`, `"red"`, `"green"`, `"yellow"`, `"blue"`,
`"magenta"`, `"cyan"`, `"white"`, `"brightBlack"` (or `"gray"`/`"grey"`),
`"brightRed"`, `"brightGreen"`, `"brightYellow"`, `"brightBlue"`,
`"brightMagenta"`, `"brightCyan"`, `"brightWhite"`.

Unrecognised strings are passed through as raw ANSI escape sequences.

---

## Errors

```go
var ErrInterrupt   = errors.New("interrupted") // Ctrl-C, or Esc after WithEscCancel
var ErrEOF         = errors.New("EOF")         // Ctrl-D on empty
var ErrNotTerminal = errors.New("ginput: input is not a terminal")
```

```go
if errors.Is(err, ginput.ErrInterrupt) { ... }
```

Full error handling:

```go
results, err := form.Read()
switch {
case err == nil:
    fmt.Println("Results:", results)
case errors.Is(err, ginput.ErrInterrupt):
    fmt.Println("Cancelled.")
case errors.Is(err, ginput.ErrEOF):
    fmt.Println("EOF.")
default:
    fmt.Println("Error:", err)
}
```

`ErrNotTerminal` tells that there is nobody to answer, because the input is
redirected or the program runs from cron, a service, or a pipeline. Nothing is
read or drawn, so the program can get the values in another way:

```go
results, err := form.Read()
if errors.Is(err, ginput.ErrNotTerminal) {
    results, err = ginput.LoadValues("settings.json")
}
```

---

## Multi-page forms (`MultiForm`)

A `MultiForm` groups several `Page` objects into one interactive session. The
user navigates between pages with **PageUp / PageDown**. A common global
header, footer, and status line are displayed on every page; each page can also
define its own per-page title.

Because field keys may be reused across different pages, the result of
`Read()` is `map[string]map[string]string` — the outer key identifies the
page, the inner key identifies the field.

---

### `Page` — constructing a page

#### Constructor

```go
func NewPage(key string) *Page
```

`key` is the page's unique identifier used in the result map and in page-level
callbacks.

#### Adding fields

The same field methods available on `Form` are mirrored on `Page`:

| Method | Description |
|--------|-------------|
| `Add(key string, inp *Input) *Page` | Text field |
| `AddNumeric(key string, n *NumericInput) *Page` | Numeric field |
| `AddSelect(key string, s *SelectInput) *Page` | List to choose from |
| `AddMultiSelect(key string, m *MultiSelectInput) *Page` | List to mark any number of options |
| `AddBool(key string, b *BoolInput) *Page` | Yes/no field |
| `AddDate(key string, d *DateInput) *Page` | Date field |
| `AddFile(key string, fi *FileInput) *Page` | Path of a file or folder |
| `AddLabel(key string, l *Label) *Page` | Read-only label |
| `AddSeparator() *Page` | Blank separator line |
| `WithRules(key string, rules ...Rule) *Page` | Conditions to submit the form (see [Field rules](#field-rules)) |
| `GetLabel(key string) *Label` | Retrieve a label at runtime |

#### Page configuration (chainable)

| Method | Description |
|--------|-------------|
| `WithPageHeader(text string) *Page` | Title shown above the page's fields (may contain `\n`) |
| `WithPageHeaderColor(c Color) *Page` | ANSI color for the page title |
| `WithLabelColor(c Color) *Page` | Default prompt color for this page's fields |
| `WithInputColor(c Color) *Page` | Default input-area color for this page's fields |
| `WithContentOffsetX(n int) *Page` | Extra left margin added on top of the MultiForm offset |

#### Per-field callbacks on a page

| Method | Description |
|--------|-------------|
| `OnEnter(key, fn) *Page` | Fired when focus enters the field. `fn(key string, vals map[string]string)` |
| `OnExit(key, fn) *Page` | Fired when focus leaves the field. Same signature |
| `OnChange(key, fn) *Page` | Fired on every character change. `fn(key, value string)` |

`vals` is a snapshot of **this page's** field values.

#### Runtime helpers on a page

```go
func (p *Page) GetValue(key string) string
func (p *Page) SetValue(key string, val string)
```

---

### `MultiForm` — constructing the multi-page form

#### Constructor

```go
func NewMultiForm() *MultiForm
```

Reads from `os.Stdin`, writes to `os.Stdout`.

#### Building the form (chainable)

| Method | Description |
|--------|-------------|
| `AddPage(p *Page) *MultiForm` | Append a page |
| `WithHeader(text string) *MultiForm` | Global header shown above every page |
| `WithHeaderColor(c Color) *MultiForm` | Color for the global header |
| `WithFooter(text string) *MultiForm` | Global footer shown below every page |
| `WithFooterColor(c Color) *MultiForm` | Color for the global footer |
| `WithOffsetX(n int) *MultiForm` | Left-column margin for the whole form |
| `WithOffsetY(n int) *MultiForm` | Blank lines printed above the form |
| `WithMessages(m Messages) *MultiForm` | Translates the texts that the form shows by itself (see [Translating the messages](#translating-the-messages)) |
| `WithInput(f *os.File) *MultiForm` | Input source (default `os.Stdin`) |
| `WithOutput(w io.Writer) *MultiForm` | Output destination (default `os.Stdout`) |
| `WithStatusColor(c Color) *MultiForm` | Enable status area with the given color |
| `WithSubmitKey(key byte) *MultiForm` | Override the submit byte (default `\r`) |
| `WithSubmitFn(n int) *MultiForm` | Use function key F*n* as the submit trigger |
| `WithEscCancel() *MultiForm` | Esc cancels the form from any page, like Ctrl-C |
| `WithEscConfirm() *MultiForm` | The same, but pressed twice if any page has changes |
| `WithStayOnForm() *MultiForm` | Stay active after each submit (exit only on Ctrl-C / Ctrl-D / OnSubmit error other than `Invalid`) |
| `Focus(pageKey, fieldKey string) *MultiForm` | Focus target after a stay-on-form redraw |

#### Callbacks (chainable)

| Method | Signature | Description |
|--------|-----------|-------------|
| `OnSubmit(fn) *MultiForm` | `fn(all map[string]map[string]string) error` | Called when the form is submitted. `Invalid(field, msg)` or `InvalidPage(page, field, msg)` keeps the form open and shows the page of the field; any other error exits `Read`. |
| `OnPageChange(fn) *MultiForm` | `fn(pageKey string, all map[string]map[string]string)` | Fired on every page switch. |
| `OnFn(n int, fn) *MultiForm` | `fn(all map[string]map[string]string) error` | Fired when F*n* is pressed. |
| `OnCtrl(char byte, fn) *MultiForm` | `fn(all map[string]map[string]string) error` | Fired when Ctrl+*char* is pressed. |

#### Status line methods

```go
func (mf *MultiForm) SetStatus(msg string, clearAfterSecs int)
func (mf *MultiForm) ClearStatus()
```

#### Runtime helpers

```go
func (mf *MultiForm) GetValue(pageKey, fieldKey string) string
func (mf *MultiForm) SetValue(pageKey, fieldKey, val string)
func (mf *MultiForm) GetPage(key string) *Page
func (mf *MultiForm) ClearScreen()
```

`SetValue` can also be called before `Read` (here and in `Form`): the value is
then used instead of the default for the next `Read` only.

#### `Read() (map[string]map[string]string, error)`

Puts the terminal in raw mode and starts the interactive session.
Returns `map[pageKey]map[fieldKey]value` on success.

Errors: the same as in a `Form` (see [Errors](#errors)).

---

### Navigation keys

| Key | Action |
|-----|--------|
| Tab, ↓ Arrow | Next field within the current page |
| Shift-Tab, ↑ Arrow | Previous field within the current page |
| PageDown | Next page (wraps) |
| PageUp | Previous page (wraps) |
| Enter | Advance field; on last field of a non-last page moves to next page; on last field of last page submits |
| Ctrl-C | Return `ErrInterrupt` |
| Esc | Return `ErrInterrupt`, only after `WithEscCancel` or `WithEscConfirm` |
| Ctrl-D | Return `ErrEOF` (not if the active field is a text field with text or a number other than zero) |

---

### Complete example

See `example/pages/main.go` for the runnable version. Abbreviated:

```go
var mf *ginput.MultiForm

func main() {
    personal := ginput.NewPage("personal").
        WithPageHeader("Personal data").
        WithPageHeaderColor(ginput.ColorCyan).
        Add("name",  ginput.New(40).WithPrompt("Full name: ")).
        Add("email", ginput.New(60).WithPrompt("E-mail:    "))

    address := ginput.NewPage("address").
        WithPageHeader("Address").
        WithPageHeaderColor(ginput.ColorGreen).
        Add("street",  ginput.New(60).WithPrompt("Street:  ")).
        Add("country", ginput.New(30).WithPrompt("Country: ").WithDefault("Spain"))

    mf = ginput.NewMultiForm().
        WithHeader("=== Registration ===").
        WithFooter("PageUp/PageDown to switch pages  │  Enter on last field submits").
        WithStatusColor(ginput.ColorMagenta).
        WithOffsetX(2).
        AddPage(personal).
        AddPage(address).
        OnPageChange(func(pageKey string, _ map[string]map[string]string) {
            mf.SetStatus("Now on page: "+pageKey, 3)
        }).
        OnSubmit(func(all map[string]map[string]string) error {
            fmt.Println("name:", all["personal"]["name"])
            fmt.Println("street:", all["address"]["street"])
            return nil
        })

    mf.ClearScreen()
    results, err := mf.Read()
    // … handle err, use results
}
```

---

### Loading a MultiForm from JSON

The entire form structure — global header/footer, pages, fields, colors, offsets,
and submit trigger — can be declared in a JSON file and parsed with a single call.
Callbacks (`OnSubmit`, `OnPageChange`, `OnFn`, `OnCtrl`) and runtime methods
(`SetStatus`, `SetValue`, …) are then registered in Go code after parsing.

#### Constructor functions

| Function | Description |
|---|---|
| `NewMultiFormFromJSON(data []byte) (*MultiForm, error)` | Parses JSON and returns a configured `*MultiForm` |
| `NewMultiFormFromDef(def MultiFormDef) (*MultiForm, error)` | Builds a `*MultiForm` from a `MultiFormDef` struct |
| `NewPageFromDef(def PageDef) (*Page, error)` | Builds a single `*Page` from a `PageDef` struct |

After creation you can chain any of the builder methods before calling `Read()`.

#### Top-level JSON keys (`MultiFormDef`)

| Key | Type | Description |
|---|---|---|
| `header` | string | Global header shown above every page (supports `\n`) |
| `headerColor` | string | Color name for the global header |
| `footer` | string | Global footer shown below every page (supports `\n`) |
| `footerColor` | string | Color name for the global footer |
| `messages` | object | Translation of the texts that the form shows by itself (see [Translating the messages](#translating-the-messages)) |
| `statusColor` | string | Color for the status line; enabling this also reserves the status area |
| `offsetX` | int | Left-column margin for the entire form |
| `offsetY` | int | Blank lines printed above the form |
| `submitKey` | int | ASCII code of the submit key (0 or omit = Enter / `\r`) |
| `submitFn` | int | F-key number 1–12 as submit trigger (ignored when `submitKey` ≠ 0) |
| `escCancel` | bool | Esc cancels the form, like Ctrl-C |
| `escConfirm` | bool | The same, but pressed twice if there are changes |
| `pages` | array | Ordered list of page definitions (see below) |

#### Page JSON keys (`PageDef`)

| Key | Type | Description |
|---|---|---|
| `key` | string | **Required.** Unique page identifier; used as outer key in results map |
| `pageHeader` | string | Per-page title shown above the fields (supports `\n`) |
| `pageHeaderColor` | string | Color name for the page title |
| `labelColor` | string | Default prompt color for all fields on this page |
| `inputColor` | string | Default editable-area color for all fields on this page |
| `contentOffsetX` | int | Extra left margin for the fields on this page |
| `fields` | array | Field definitions — same `FieldDef` schema used by `FormDef` |

Each entry in `fields` follows the [Field JSON keys](#field-json-keys) table from
the JSON-defined forms section (type, prompt, maxLen, mask, default, validators, …).

#### Pre-filling defaults (`ApplyPageDefaults` / `ApplyAllDefaults`)

Before calling `NewMultiFormFromDef`, you can inject previously-saved values as
field defaults:

```go
var def ginput.MultiFormDef
json.Unmarshal(data, &def)

// From a flat map for one page:
def.ApplyPageDefaults("address", map[string]string{"country": "Spain"})

// From a full results map (e.g. returned by a previous Read):
def.ApplyAllDefaults(savedResults) // savedResults is map[string]map[string]string

// From a file written by SaveAllValues, if it exists:
ginput.LoadAndApplyAllDefaults("saved.json", &def)

mf, _ := ginput.NewMultiFormFromDef(def)
```

#### Full JSON example

```json
{
  "header": "══════════════════════\n  User registration\n══════════════════════",
  "headerColor": "white",
  "footer": "Tab/↑↓ navigate fields  │  PageUp/PageDown change page  │  Enter submits",
  "footerColor": "blue",
  "statusColor": "magenta",
  "offsetX": 2,
  "offsetY": 1,
  "pages": [
    {
      "key": "personal",
      "pageHeader": "Personal data",
      "pageHeaderColor": "cyan",
      "fields": [
        { "key": "name",  "prompt": "Full name : ", "maxLen": 40 },
        { "key": "email", "prompt": "E-mail    : ", "maxLen": 60 },
        { "key": "phone", "prompt": "Phone     : ", "maxLen": 20 }
      ]
    },
    {
      "key": "address",
      "pageHeader": "Address",
      "pageHeaderColor": "green",
      "fields": [
        { "key": "street",  "prompt": "Street  : ", "maxLen": 60 },
        { "key": "city",    "prompt": "City    : ", "maxLen": 40 },
        { "key": "country", "prompt": "Country : ", "maxLen": 30, "default": "Spain" },
        { "key": "zip",     "prompt": "ZIP     : ", "maxLen": 10 }
      ]
    },
    {
      "key": "account",
      "pageHeader": "Account",
      "pageHeaderColor": "yellow",
      "fields": [
        { "key": "username",  "prompt": "Username : ", "maxLen": 30 },
        { "key": "password",  "prompt": "Password : ", "maxLen": 30, "mask": "*" },
        { "key": "password2", "prompt": "Confirm  : ", "maxLen": 30, "mask": "*" }
      ]
    }
  ]
}
```

#### Loading and wiring callbacks

```go
var mf *ginput.MultiForm

func main() {
    data, _ := os.ReadFile("form.json")
    mf, _ = ginput.NewMultiFormFromJSON(data)

    mf.OnPageChange(func(pageKey string, _ map[string]map[string]string) {
        hints := map[string]string{
            "personal": "Page 1/3 – personal details",
            "address":  "Page 2/3 – postal address",
            "account":  "Page 3/3 – login credentials",
        }
        mf.SetStatus(hints[pageKey], 0)
    })

    mf.OnSubmit(func(all map[string]map[string]string) error {
        if all["account"]["password"] != all["account"]["password2"] {
            mf.SetValue("account", "password", "")
            mf.SetValue("account", "password2", "")
            return ginput.InvalidPage("account", "password", "Passwords do not match")
        }
        return nil
    })

    mf.ClearScreen()
    results, err := mf.Read()
    // … handle err, use results
}
```

See `example/pages_json/` for the complete runnable version.

---

## Project structure

```
ginput/
├── go.mod
├── go.sum
├── ginput.go        ← Input + Color system
├── validators.go    ← predefined validators
├── numeric.go       ← NumericInput
├── rules.go         ← field rules: Required, MinLen, Pattern, Email, Date, Check
├── messages.go      ← Messages: texts shown by the package, to translate them
├── choice.go        ← SelectInput + BoolInput
├── multiselect.go   ← MultiSelectInput, SplitValues, JoinValues
├── list.go          ← drop-down list of SelectInput, MultiSelectInput and FileInput
├── date.go          ← DateInput
├── file.go          ← FileInput
├── form.go          ← Form + Label + status line
├── viewport.go      ← scrolling of forms taller than the terminal
├── width.go         ← display width of characters (CJK, emoji, combining marks)
├── validation.go    ← Invalid / InvalidPage / ValidationError
├── formjson.go      ← NewFormFromJSON / NewFormFromDef
├── formvalues.go    ← SaveValues / LoadValues / LoadAndApplyDefaults, and the same for MultiForm
├── fnkeys.go        ← F1–F12 key sequences
├── keyreader.go     ← splits terminal input into single keys
├── esc.go           ← cancelling with Esc
├── inputready_*.go  ← waits for the rest of a key, on each system
├── multiform.go     ← MultiForm + Page
├── README.md        ← this file
└── example/
    ├── main.go      ← single-field + form examples
    ├── json/
    │   └── main.go  ← JSON form with F10 submit + SaveValues
    ├── mysql/
    │   └── main.go  ← MySQL export: OnSubmit + StayOnForm + SetStatus
    ├── pages/
    │   └── main.go  ← multi-page form: 3 pages + OnPageChange + OnSubmit validation
    └── pages_json/
        ├── form.json  ← form definition (header, footer, pages, fields, colors)
        └── main.go    ← load form.json + wire callbacks + Read()
```

---

## License

[MIT](LICENSE)
