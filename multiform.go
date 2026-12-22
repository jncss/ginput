// Package ginput – MultiForm: multi-page interactive terminal form.
package ginput

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// pageSeqNext is the raw byte sequence sent by terminals for the PageDown key.
var pageSeqNext = []byte("\x1b[6~")

// pageSeqPrev is the raw byte sequence sent by terminals for the PageUp key.
var pageSeqPrev = []byte("\x1b[5~")

// Page is a single page inside a MultiForm. It wraps a *Form (used only for
// its field list, label color, input color, and per-field callbacks) together
// with page-level metadata.
//
// Only the fields of the wrapped Form are used; its header, footer, status,
// offsets, submit key, OnSubmit, and StayOnForm configuration are all ignored —
// those are owned by the parent MultiForm.
type Page struct {
	key         string // unique identifier for this page
	pageHeader  string // short title shown between the global header and the fields
	headerColor Color  // ANSI color for the page header line
	form        *Form  // holds the field list and per-field callbacks
}

// NewPage creates a Page with the given key. The wrapped Form is a plain
// NewForm() that shares the parent MultiForm's stdin/stdout once Read is called.
func NewPage(key string) *Page {
	return &Page{key: key, form: NewForm()}
}

// WithPageHeader sets the per-page title line rendered between the global
// header and the fields. Use \n for multi-line titles.
// Returns the same *Page for chaining.
func (p *Page) WithPageHeader(text string) *Page {
	p.pageHeader = text
	return p
}

// WithPageHeaderColor sets the ANSI color for the page header line.
// Returns the same *Page for chaining.
func (p *Page) WithPageHeaderColor(c Color) *Page {
	p.headerColor = c
	return p
}

// Add appends a named text field to the page.
// Returns the same *Page for chaining.
func (p *Page) Add(key string, inp *Input) *Page {
	p.form.Add(key, inp)
	return p
}

// AddNumeric appends a numeric field to the page.
// Returns the same *Page for chaining.
func (p *Page) AddNumeric(key string, n *NumericInput) *Page {
	p.form.AddNumeric(key, n)
	return p
}

// AddSelect appends a field to choose one option of a list.
// Returns the same *Page for chaining.
func (p *Page) AddSelect(key string, s *SelectInput) *Page {
	p.form.AddSelect(key, s)
	return p
}

// AddDate appends a date field to the page. Its value is written YYYY-MM-DD, or
// empty. The form cannot be submitted with an invalid date.
// Returns the same *Page for chaining.
func (p *Page) AddDate(key string, d *DateInput) *Page {
	p.form.AddDate(key, d)
	return p
}

// AddFile appends a field for the path of a file or folder to the page. See
// Form.AddFile.
// Returns the same *Page for chaining.
func (p *Page) AddFile(key string, fi *FileInput) *Page {
	p.form.AddFile(key, fi)
	return p
}

// AddMultiSelect appends a field to mark any number of options of a list. See
// Form.AddMultiSelect.
// Returns the same *Page for chaining.
func (p *Page) AddMultiSelect(key string, m *MultiSelectInput) *Page {
	p.form.AddMultiSelect(key, m)
	return p
}

// AddBool appends a yes/no field to the page. Its value is "true" or "false".
// Returns the same *Page for chaining.
func (p *Page) AddBool(key string, b *BoolInput) *Page {
	p.form.AddBool(key, b)
	return p
}

// AddLabel appends a read-only label to the page.
// Returns the same *Page for chaining.
func (p *Page) AddLabel(key string, l *Label) *Page {
	p.form.AddLabel(key, l)
	return p
}

// AddSeparator appends a blank separator line to the page.
// Returns the same *Page for chaining.
func (p *Page) AddSeparator() *Page {
	p.form.AddSeparator()
	return p
}

// GetLabel returns the *Label with the given key on this page, or nil.
func (p *Page) GetLabel(key string) *Label {
	return p.form.GetLabel(key)
}

// WithLabelColor sets the default prompt color for all fields on this page.
// Returns the same *Page for chaining.
func (p *Page) WithLabelColor(c Color) *Page {
	p.form.WithLabelColor(c)
	return p
}

// WithInputColor sets the default editable-area color for all fields on this page.
// Returns the same *Page for chaining.
func (p *Page) WithInputColor(c Color) *Page {
	p.form.WithInputColor(c)
	return p
}

// WithContentOffsetX sets an additional left margin for the fields on this page
// (added on top of the MultiForm-level offset).
// Returns the same *Page for chaining.
func (p *Page) WithContentOffsetX(n int) *Page {
	p.form.WithContentOffsetX(n)
	return p
}

// OnEnter registers a focus-enter callback for the named field on this page.
// Returns the same *Page for chaining.
func (p *Page) OnEnter(key string, fn func(key string, values map[string]string)) *Page {
	p.form.OnEnter(key, fn)
	return p
}

// OnExit registers a focus-exit callback for the named field on this page.
// Returns the same *Page for chaining.
func (p *Page) OnExit(key string, fn func(key string, values map[string]string)) *Page {
	p.form.OnExit(key, fn)
	return p
}

// OnChange registers a value-change callback for the named field on this page.
// Returns the same *Page for chaining.
func (p *Page) OnChange(key string, fn func(key string, value string)) *Page {
	p.form.OnChange(key, fn)
	return p
}

// GetValue returns the current runtime value of the named field on this page.
func (p *Page) GetValue(key string) string {
	return p.form.GetValue(key)
}

// SetValue sets the current runtime value of the named field on this page.
func (p *Page) SetValue(key string, val string) {
	p.form.SetValue(key, val)
}

// ── MultiForm ─────────────────────────────────────────────────────────────────

// MultiForm renders a multi-page interactive terminal form. Each page groups a
// set of fields under a per-page header; the user navigates between pages with
// PageUp (previous) and PageDown (next). A common global header, footer, and
// status line are shared across all pages.
//
// Navigation:
//   - Tab / ↓         : next field within the current page
//   - Shift-Tab / ↑   : previous field within the current page
//   - PageDown        : next page (wraps)
//   - PageUp          : previous page (wraps)
//   - Enter           : advance field; submit on the last field of the last page
//   - Ctrl-C          : ErrInterrupt (also Esc, after WithEscCancel or
//     WithEscConfirm)
//   - Ctrl-D          : ErrEOF (only when the active field is empty)
//
// Results are returned as map[string]map[string]string keyed first by page key,
// then by field key. Field keys may be reused across different pages without
// conflict.
type MultiForm struct {
	pages         []*Page
	in            *os.File
	out           io.Writer
	header        string
	footer        string
	headerColor   Color
	footerColor   Color
	offsetX       int
	offsetY       int
	submitSeqs    [][]byte
	onSubmit      func(map[string]map[string]string) error
	onPageChange  func(pageKey string, values map[string]map[string]string)
	escCancel     bool
	escConfirm    bool
	stayOnForm    bool
	focusPageKey  string // page to focus after a stay-on-form redraw
	focusFieldKey string // field within that page to focus

	// status line
	statusMsg     string
	statusColor   Color
	hasStatus     bool
	statusClearAt time.Time
	statusInvalid bool         // statusMsg comes from a ValidationError
	statusDrawn   bool         // the status rows exist on screen
	hidden        *statusState // what WithEscConfirm has replaced by its question

	// global key event handlers
	fnHandlers   map[int]func(map[string]map[string]string) error
	messages     Messages // texts shown by the form itself
	ctrlHandlers map[byte]func(map[string]map[string]string) error

	// computed by layout for fixed-layout rendering
	cols       int // terminal width; 0 = unknown
	maxPHLines int // max page-header rows across all pages
	fieldRows  int // rows of the fields area, the same for all pages
}

// NewMultiForm creates an empty MultiForm that reads from os.Stdin and writes
// to os.Stdout.
func NewMultiForm() *MultiForm {
	return &MultiForm{
		in:         os.Stdin,
		out:        os.Stdout,
		submitSeqs: [][]byte{{'\r'}},
	}
}

// AddPage appends a page to the MultiForm.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) AddPage(p *Page) *MultiForm {
	mf.pages = append(mf.pages, p)
	return mf
}

// WithInput sets the file used for reading keystrokes (default: os.Stdin).
// Must be a *os.File because terminal raw mode requires a file descriptor.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithInput(file *os.File) *MultiForm {
	mf.in = file
	return mf
}

// WithOutput sets the writer used for rendering (default: os.Stdout).
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithOutput(w io.Writer) *MultiForm {
	mf.out = w
	return mf
}

// WithHeader sets a static text rendered above all pages.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithHeader(text string) *MultiForm {
	mf.header = text
	return mf
}

// WithHeaderColor sets the ANSI color for the global header.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithHeaderColor(c Color) *MultiForm {
	mf.headerColor = c
	return mf
}

// WithFooter sets a static text rendered below all pages.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithFooter(text string) *MultiForm {
	mf.footer = text
	return mf
}

// WithFooterColor sets the ANSI color for the global footer.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithFooterColor(c Color) *MultiForm {
	mf.footerColor = c
	return mf
}

// WithOffsetX sets the left-column margin for the entire MultiForm.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithOffsetX(n int) *MultiForm {
	mf.offsetX = n
	return mf
}

// WithOffsetY sets the number of blank lines printed above the form.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithOffsetY(n int) *MultiForm {
	mf.offsetY = n
	return mf
}

// WithStatusColor configures the status line color and reserves the status area.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithStatusColor(c Color) *MultiForm {
	mf.statusColor = c
	mf.hasStatus = true
	return mf
}

// SetStatus sets the status line message. If clearAfterSecs > 0, the message
// auto-clears after that many seconds. Safe to call from any callback.
func (mf *MultiForm) SetStatus(msg string, clearAfterSecs int) {
	mf.statusMsg = msg
	mf.statusInvalid = false
	mf.hasStatus = true
	if clearAfterSecs > 0 {
		mf.statusClearAt = time.Now().Add(time.Duration(clearAfterSecs) * time.Second)
	} else {
		mf.statusClearAt = time.Time{}
	}
}

// ClearStatus clears the status line message immediately.
func (mf *MultiForm) ClearStatus() {
	mf.statusMsg = ""
	mf.statusInvalid = false
	mf.statusClearAt = time.Time{}
}

// WithSubmitKey sets the byte that triggers form submission.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithSubmitKey(key byte) *MultiForm {
	if key == 0 {
		key = '\r'
	}
	mf.submitSeqs = [][]byte{{key}}
	return mf
}

// WithSubmitFn sets function key n (1–12) as the submit trigger.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithSubmitFn(n int) *MultiForm {
	seqs := fnKeySeqs(n)
	if seqs != nil {
		mf.submitSeqs = seqs
	}
	return mf
}

// OnSubmit registers a callback called when the form is submitted and all fields
// meet their rules (see Page.WithRules).
// fn receives the full results map (page key → field key → value).
// If it returns a ValidationError (see Invalid and InvalidPage), the form stays
// open with all its values so that the user can correct them. Any other non-nil
// error exits Read with that error.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) OnSubmit(fn func(map[string]map[string]string) error) *MultiForm {
	mf.onSubmit = fn
	return mf
}

// OnPageChange registers a callback fired whenever the active page changes
// (PageUp/PageDown). fn receives the new page key and a snapshot of all values.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) OnPageChange(fn func(pageKey string, values map[string]map[string]string)) *MultiForm {
	mf.onPageChange = fn
	return mf
}

// WithStayOnForm enables stay-on-form mode: the form stays active after each
// submit and exits only on Ctrl-C, Ctrl-D, or an OnSubmit error other than a
// ValidationError.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) WithStayOnForm() *MultiForm {
	mf.stayOnForm = true
	return mf
}

// Focus sets the page and field that receive focus after a stay-on-form redraw.
// If not called, focus goes to the first field of the first page.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) Focus(pageKey, fieldKey string) *MultiForm {
	mf.focusPageKey = pageKey
	mf.focusFieldKey = fieldKey
	return mf
}

// OnFn registers a callback fired when function key n (1–12) is pressed.
// A non-nil return exits Read with that error; nil keeps the form active.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) OnFn(n int, fn func(map[string]map[string]string) error) *MultiForm {
	if mf.fnHandlers == nil {
		mf.fnHandlers = make(map[int]func(map[string]map[string]string) error)
	}
	mf.fnHandlers[n] = fn
	return mf
}

// OnCtrl registers a callback fired when Ctrl+char is pressed.
// char ('A'–'Z' / 'a'–'z'); case is ignored. A non-nil return exits Read.
// Returns the same *MultiForm for chaining.
func (mf *MultiForm) OnCtrl(char byte, fn func(map[string]map[string]string) error) *MultiForm {
	if mf.ctrlHandlers == nil {
		mf.ctrlHandlers = make(map[byte]func(map[string]map[string]string) error)
	}
	b := char
	switch {
	case b >= 'a' && b <= 'z':
		b = b - 'a' + 1
	case b >= 'A' && b <= 'Z':
		b = b - 'A' + 1
	}
	mf.ctrlHandlers[b] = fn
	return mf
}

// ClearScreen writes the ANSI clear-screen + cursor-home sequence to the output.
func (mf *MultiForm) ClearScreen() {
	fmt.Fprint(mf.out, "\033[2J\033[H")
}

// GetValue returns the runtime value of the named field on the named page.
// Returns "" if the page or field is not found.
func (mf *MultiForm) GetValue(pageKey, fieldKey string) string {
	for _, p := range mf.pages {
		if p.key == pageKey {
			return p.form.GetValue(fieldKey)
		}
	}
	return ""
}

// SetValue sets the runtime value of the named field on the named page.
// No-op if the page or field is not found. When called before Read, the value
// replaces the configured default as the initial value of the next Read only.
func (mf *MultiForm) SetValue(pageKey, fieldKey, val string) {
	for _, p := range mf.pages {
		if p.key == pageKey {
			p.form.SetValue(fieldKey, val)
			return
		}
	}
}

// GetPage returns the *Page with the given key, or nil.
func (mf *MultiForm) GetPage(key string) *Page {
	for _, p := range mf.pages {
		if p.key == key {
			return p
		}
	}
	return nil
}

// collectAll returns the full results map indexed by page key, then field key.
// When field keys are duplicated across pages each page has its own namespace.
func (mf *MultiForm) collectAll() map[string]map[string]string {
	all := make(map[string]map[string]string, len(mf.pages))
	for _, p := range mf.pages {
		all[p.key] = p.form.collect()
	}
	return all
}

// ── layout helpers ────────────────────────────────────────────────────────────

// pageHeaderLines returns the number of terminal rows a page header occupies
// (text lines + 1 blank separator line), or 0 when the page has no header.
func pageHeaderLines(p *Page) int {
	return headerLines(p.pageHeader)
}

// globalHeaderLines returns the number of rows used by the global header.
func (mf *MultiForm) globalHeaderLines() int {
	return headerLines(mf.header)
}

// mayShowStatus reports whether the status area is or may become visible: any
// callback can set a message, and rules show one when they are not met.
func (mf *MultiForm) mayShowStatus() bool {
	if mf.hasStatus || mf.escConfirm || mf.onSubmit != nil || mf.onPageChange != nil || len(mf.fnHandlers) > 0 || len(mf.ctrlHandlers) > 0 {
		return true
	}
	for _, p := range mf.pages {
		if p.form.hasFieldCallbacks() {
			return true
		}
	}
	return false
}

func (mf *MultiForm) footerExtraLines() int {
	if mf.footer == "" {
		return 0
	}
	return strings.Count(mf.footer, "\n") + 2
}

func (mf *MultiForm) statusExtraLines() int {
	if !mf.hasStatus {
		return 0
	}
	return 2
}

// totalRowsFixed returns the fixed total height of the form area (identical
// for all pages because it uses maxPHLines / fieldRows instead of per-page
// values).
func (mf *MultiForm) totalRowsFixed() int {
	return mf.globalHeaderLines() +
		mf.maxPHLines +
		mf.fieldRows +
		mf.footerExtraLines() +
		mf.statusExtraLines()
}

// fieldRow returns the row index (0-based from the top of the render area) of
// the field at fieldIdx of page p, which must be visible.
func (mf *MultiForm) fieldRow(p *Page, fieldIdx int) int {
	return mf.globalHeaderLines() + mf.maxPHLines + p.form.view.row(fieldIdx)
}

func (mf *MultiForm) printIndented(w *bufio.Writer, c Color, text string) {
	if avail := mf.cols - mf.offsetX; avail > 0 {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			lines[i] = truncateLine(line, avail)
		}
		text = strings.Join(lines, "\n")
	}
	if mf.offsetX <= 0 {
		colorWrap(w, c, strings.ReplaceAll(text, "\n", "\r\n"))
		return
	}
	indent := strings.Repeat(" ", mf.offsetX)
	fmt.Fprint(w, indent)
	colorWrap(w, c, strings.ReplaceAll(text, "\n", "\r\n"+indent))
}

func (mf *MultiForm) printStatusContent(w *bufio.Writer) {
	fmt.Fprint(w, "\r\033[K")
	if mf.offsetX > 0 {
		fmt.Fprintf(w, "\033[%dC", mf.offsetX)
	}
	msg := mf.statusMsg
	if mf.cols > 0 {
		msg = truncateLine(msg, mf.cols-mf.offsetX)
	}
	colorWrap(w, mf.statusColor, msg)
}

// updateStatusLine redraws the status line in its fixed position, then
// restores the cursor to activeFieldIdx and re-renders that field.
func (mf *MultiForm) updateStatusLine(w *bufio.Writer, p *Page, activeFieldIdx int) {
	if !mf.hasStatus {
		return
	}
	curRow := mf.fieldRow(p, activeFieldIdx)
	if !mf.statusDrawn {
		// First message in a form drawn without a status area: add its rows,
		// scrolling the terminal if the form is at the bottom.
		below := mf.totalRowsFixed() - mf.statusExtraLines() - curRow
		fmt.Fprintf(w, "\033[%dB\r\n\r\n\033[%dA", below, below+2)
		mf.statusDrawn = true
	}
	// Status is always at: globalHeader + maxPHLines + fieldRows + footerExtra + 1
	statusRow := mf.globalHeaderLines() + mf.maxPHLines + mf.fieldRows + mf.footerExtraLines() + 1
	dist := statusRow - curRow
	if dist > 0 {
		fmt.Fprintf(w, "\033[%dB", dist)
	} else if dist < 0 {
		fmt.Fprintf(w, "\033[%dA", -dist)
	}
	mf.printStatusContent(w)
	if dist > 0 {
		fmt.Fprintf(w, "\033[%dA", dist)
	} else if dist < 0 {
		fmt.Fprintf(w, "\033[%dB", -dist)
	}
	p.form.entries[activeFieldIdx].field.fieldRender(w)
}

// layout adapts the form to the terminal size (0 = unknown). It computes the
// maximum page-header rows and field count, so that all pages share the same
// height. If the terminal is too short, only part of the fields is shown at a
// time.
func (mf *MultiForm) layout(cols, rows int) {
	mf.cols = cols
	mf.maxPHLines = 0
	maxFields := 0
	for _, p := range mf.pages {
		for _, e := range p.form.entries {
			e.field.setLayout(mf.offsetX+p.form.contentOffsetX+e.offsetX, cols)
		}
		mf.maxPHLines = max(mf.maxPHLines, pageHeaderLines(p))
		maxFields = max(maxFields, len(p.form.entries))
	}
	otherRows := mf.maxPHLines + mf.footerExtraLines() + 1 // 1 for the cursor below the form
	if mf.mayShowStatus() {
		otherRows += 2
	}
	mf.fieldRows = min(maxFields, fieldRowLimit(maxFields, rows, mf.globalHeaderLines(), otherRows))
	for _, p := range mf.pages {
		p.form.setView(mf.fieldRows)
		p.form.marksOffsetX = mf.offsetX + p.form.contentOffsetX
	}
}

// resize draws page p again for a new terminal size, with the cursor on the
// field at index active.
func (mf *MultiForm) resize(w *bufio.Writer, p *Page, active, cols, rows int) {
	mf.resizeFrom(w, p, p.form.view.row(active), 0, active, cols, rows)
}

// resizeFrom is like resize, but with the cursor on the given row of the fields
// area at the start, and an open list of the given width (0 = none).
func (mf *MultiForm) resizeFrom(w *bufio.Writer, p *Page, row, width, active, cols, rows int) {
	up := mf.globalHeaderLines() + mf.maxPHLines + row
	headers := mf.offsetX + max(textBlockWidth(mf.header), textBlockWidth(p.pageHeader))
	fits := cols >= mf.cols || max(width, p.form.drawnWidth(), headers) <= cols
	mf.layout(cols, rows)
	p.form.scrollTo(active)
	eraseForResize(w, fits, up, mf.offsetY)
	mf.drawAll(w, p, active)
}

// drawAll draws the whole form with page p, starting on the cursor row, and
// leaves the cursor on the field at index target.
func (mf *MultiForm) drawAll(w *bufio.Writer, p *Page, target int) {
	mf.renderPage(w, p)
	moveRows(w, mf.fieldRow(p, target)-mf.totalRowsFixed())
	p.form.entries[target].field.fieldRender(w)
}

// afterCallback shows the changes made by a user callback: field values, labels,
// and the status line. The cursor must be on the active field of page p and
// stays there.
func (mf *MultiForm) afterCallback(w *bufio.Writer, p *Page, active int) {
	p.form.refreshFields(w, active)
	mf.updateStatusLine(w, p, active)
}

// ── full-page render ──────────────────────────────────────────────────────────

// renderPage draws the complete fixed-height form:
//
//	global header  (always the same height)
//	page-header area padded to maxPHLines rows
//	fields area     padded to fieldRows rows
//	footer          (always the same height)
//	status          (always the same height)
//
// The total height is totalRowsFixed() regardless of which page is rendered.
func (mf *MultiForm) renderPage(w *bufio.Writer, p *Page) {
	// Global header.
	if mf.header != "" {
		mf.printIndented(w, mf.headerColor, mf.header)
		fmt.Fprint(w, "\r\n\r\n")
	}
	// Per-page header area – padded to maxPHLines rows so the fields below
	// always start on the same terminal row.
	phLines := pageHeaderLines(p)
	if p.pageHeader != "" {
		mf.printIndented(w, p.headerColor, p.pageHeader)
		fmt.Fprint(w, "\r\n\r\n")
	}
	for i := phLines; i < mf.maxPHLines; i++ {
		fmt.Fprint(w, "\033[2K\r\n")
	}
	mf.drawFieldsArea(w, p)
	mf.drawFooter(w)
}

// drawFooter draws the global footer and the status area.
func (mf *MultiForm) drawFooter(w *bufio.Writer) {
	// Footer.
	if mf.footer != "" {
		fmt.Fprint(w, "\r\n")
		mf.printIndented(w, mf.footerColor, mf.footer)
		fmt.Fprint(w, "\r\n")
	}
	// Status.
	mf.statusDrawn = mf.hasStatus
	if mf.hasStatus {
		fmt.Fprint(w, "\r\n")
		mf.printStatusContent(w)
		fmt.Fprint(w, "\r\n")
	}
}

// drawFieldsArea draws the visible fields of p, padded to fieldRows rows so that
// the footer and status always appear at the same position across all pages.
func (mf *MultiForm) drawFieldsArea(w *bufio.Writer, p *Page) {
	p.form.drawFields(w)
	for i := p.form.view.rows(); i < mf.fieldRows; i++ {
		fmt.Fprint(w, "\033[2K\r\n")
	}
}

// clearAndRenderPage redraws only the variable area (page-header + fields)
// for newPage without touching the global header, footer, or status line.
// The cursor moves from row curRow to the field target of newPage.
func (mf *MultiForm) clearAndRenderPage(w *bufio.Writer, newPage *Page, curRow, target int) {
	// Move cursor up to the start of the variable area (first row after the
	// global header).
	varAreaTop := mf.globalHeaderLines()
	dist := curRow - varAreaTop
	if dist > 0 {
		fmt.Fprintf(w, "\033[%dA", dist)
	}
	fmt.Fprint(w, "\r")

	// Per-page header, padded to maxPHLines.
	phLines := pageHeaderLines(newPage)
	if newPage.pageHeader != "" {
		fmt.Fprint(w, "\033[2K\r") // clear line before writing header
		mf.printIndented(w, newPage.headerColor, newPage.pageHeader)
		fmt.Fprint(w, "\r\n\033[2K\r\n") // end of text + clear blank separator line
	}
	for i := phLines; i < mf.maxPHLines; i++ {
		fmt.Fprint(w, "\033[2K\r\n")
	}

	newPage.form.scrollTo(target)
	mf.drawFieldsArea(w, newPage)

	// Cursor is now on the first row of the footer. Move up to the target field.
	moveRows(w, newPage.form.view.row(target)-mf.fieldRows)
	fmt.Fprint(w, "\r")
	newPage.form.entries[target].field.fieldRender(w)
}

// findInvalid returns the page and field to focus for a rejected submit. It
// falls back to the current position if the error does not name a valid one.
func (mf *MultiForm) findInvalid(invalid *ValidationError, activePage, activeField int) (page, field int) {
	if invalid.Page != "" {
		for i, p := range mf.pages {
			if p.key != invalid.Page {
				continue
			}
			if idx := p.form.fieldIndex(invalid.Field); idx >= 0 {
				return i, idx
			}
			if invalid.Field == "" || i != activePage {
				return i, p.form.firstActive()
			}
		}
		return activePage, activeField
	}
	for i := range mf.pages {
		pageIdx := (activePage + i) % len(mf.pages) // current page first
		if idx := mf.pages[pageIdx].form.fieldIndex(invalid.Field); idx >= 0 {
			return pageIdx, idx
		}
	}
	return activePage, activeField
}

// ── Read ──────────────────────────────────────────────────────────────────────

// Read puts the terminal into raw mode and runs the interactive multi-page form.
// Returns map[pageKey]map[fieldKey]value on success. The errors are the same as
// in Form.Read.
func (mf *MultiForm) Read() (map[string]map[string]string, error) {
	if len(mf.pages) == 0 {
		return map[string]map[string]string{}, nil
	}

	restore, err := rawMode(mf.in)
	if err != nil {
		return nil, err
	}
	defer restore()

	w := bufio.NewWriter(mf.out)

	if mf.hidden != nil { // the previous Read ended with a read error
		mf.restoreStatus()
	}

	// Init all fields on all pages before rendering.
	for _, p := range mf.pages {
		p.form.in = mf.in
		p.form.out = mf.out
		// A page without entries still needs a row to hold the cursor.
		if len(p.form.entries) == 0 {
			p.form.AddSeparator()
		}
		p.form.translateFields(mf.messages)
		p.form.beginRead()
		defer p.form.endRead()
	}

	kr := newKeyReader(mf.in)
	defer kr.close()
	mf.layout(kr.cols, kr.rows)

	// Vertical offset (blank lines above the form).
	for i := 0; i < mf.offsetY; i++ {
		fmt.Fprint(w, "\r\n")
	}

	// Initial render of the first page.
	activePage := 0
	p := mf.pages[activePage]
	activeField := p.form.firstActive()
	p.form.scrollTo(activeField)
	mf.drawAll(w, p, activeField)
	w.Flush()

	// Fire onPageChange for the initial page.
	if mf.onPageChange != nil {
		mf.onPageChange(p.key, mf.collectAll())
		mf.afterCallback(w, p, activeField)
		w.Flush()
	}

	// Fire onEnter for the initial field.
	if e0 := p.form.entries[activeField]; e0.onEnter != nil {
		e0.onEnter(e0.key, p.form.collect())
		mf.afterCallback(w, p, activeField)
		w.Flush()
	}

	isEnterSubmit := func() bool {
		return len(mf.submitSeqs) == 1 && len(mf.submitSeqs[0]) == 1 &&
			(mf.submitSeqs[0][0] == '\r' || mf.submitSeqs[0][0] == '\n')
	}
	matchesSubmit := func(b []byte) bool {
		for _, seq := range mf.submitSeqs {
			if bytes.Equal(b, seq) {
				return true
			}
		}
		return false
	}
	matchFnKey := func(b []byte) int {
		for n := 1; n <= 12; n++ {
			for _, seq := range fnKeySeqs(n) {
				if bytes.Equal(b, seq) {
					return n
				}
			}
		}
		return 0
	}

	// finalRender clears interactive decorations on all fields of the current
	// page and leaves the cursor below the form.
	finalRender := func() {
		// Move up to the first field row.
		moveRows(w, -p.form.view.row(activeField))
		fmt.Fprint(w, "\r")
		if p.form.view.scroll {
			// Replace the visible part with the whole page.
			p.form.drawAllClean(w)
			mf.drawFooter(w)
			return
		}
		// Clean-render all fields of the current page.
		for _, e := range p.form.entries {
			e.field.fieldRenderClean(w)
			fmt.Fprint(w, "\r\n")
		}
		// Advance past padding rows, footer, and status to end of form area.
		remainingRows := (mf.fieldRows - len(p.form.entries)) +
			mf.footerExtraLines() + mf.statusExtraLines()
		for i := 0; i < remainingRows; i++ {
			fmt.Fprint(w, "\r\n")
		}
	}

	// moveTo redraws the page at index newIdx and focuses one of its fields,
	// firing the focus callbacks and, if pageChanged, onPageChange. Only the
	// variable area is redrawn, so the global header, footer, and status stay put.
	moveTo := func(newIdx, newField int, pageChanged bool) {
		oldPage := mf.pages[activePage]
		// fire onExit on active field of current page
		if e := oldPage.form.entries[activeField]; e.onExit != nil {
			e.onExit(e.key, oldPage.form.collect())
			mf.afterCallback(w, oldPage, activeField)
		}
		mf.clearAndRenderPage(w, mf.pages[newIdx], mf.fieldRow(oldPage, activeField), newField)
		activeField = newField
		activePage = newIdx
		p = mf.pages[activePage]
		if pageChanged && mf.onPageChange != nil {
			mf.onPageChange(p.key, mf.collectAll())
			mf.afterCallback(w, p, activeField)
		}
		// fire onEnter on new active field
		if e := p.form.entries[activeField]; e.onEnter != nil {
			e.onEnter(e.key, p.form.collect())
		}
		mf.afterCallback(w, p, activeField) // also shows a status set by OnSubmit
	}

	// moveField moves the focus within the current page, firing the callbacks.
	moveField := func(next int) {
		if e := p.form.entries[activeField]; e.onExit != nil {
			e.onExit(e.key, p.form.collect())
			mf.afterCallback(w, p, activeField)
		}
		p.form.moveTo(w, activeField, next)
		activeField = next
		if e := p.form.entries[activeField]; e.onEnter != nil {
			e.onEnter(e.key, p.form.collect())
			mf.afterCallback(w, p, activeField)
		}
	}

	// switchPage moves to the first field of the page at index newIdx.
	switchPage := func(newIdx int) {
		moveTo(newIdx, mf.pages[newIdx].form.firstActive(), true)
	}

	// showInvalid keeps the form open after a rejected submit: it redraws the
	// page with its current values, focuses the invalid field, and shows the
	// message.
	showInvalid := func(invalid *ValidationError) {
		page, field := mf.findInvalid(invalid, activePage, activeField)
		if page == activePage && field == activeField {
			mf.clearAndRenderPage(w, p, mf.fieldRow(p, activeField), field)
		} else {
			moveTo(page, field, page != activePage)
		}
		// Last, so that a hint set by a callback does not hide the message.
		if invalid.Message != "" {
			mf.SetStatus(invalid.Message, 0)
			mf.statusInvalid = true
		}
		mf.afterCallback(w, p, activeField)
	}

	// submit handles a submit request. If done is false the form stays open.
	submit := func() (done bool, results map[string]map[string]string, err error) {
		defer w.Flush()
		if mf.statusInvalid { // the previous complaint no longer applies
			mf.ClearStatus()
			mf.updateStatusLine(w, p, activeField)
			w.Flush()
		}
		if invalid := mf.checkRules(); invalid != nil {
			showInvalid(invalid)
			return false, nil, nil
		}
		results = mf.collectAll()
		if mf.onSubmit != nil {
			if err := mf.onSubmit(results); err != nil {
				var invalid *ValidationError
				if errors.As(err, &invalid) {
					showInvalid(invalid)
					return false, nil, nil
				}
				return true, nil, err
			}
		}
		if mf.stayOnForm {
			// Reset all fields and go to the focus page/field.
			for _, pg := range mf.pages {
				for _, e := range pg.form.entries {
					e.field.fieldInit()
				}
				pg.form.markStart()
			}
			targetPage := 0
			for i, pg := range mf.pages {
				if pg.key == mf.focusPageKey {
					targetPage = i
					break
				}
			}
			targetForm := mf.pages[targetPage].form
			targetField := targetForm.fieldIndex(mf.focusFieldKey)
			if targetField < 0 {
				targetField = targetForm.firstActive()
			}
			moveTo(targetPage, targetField, true)
			return false, nil, nil
		}
		finalRender()
		return true, results, nil
	}

	for {
		// Status auto-clear timer.
		var clearTimer <-chan time.Time
		if mf.hasStatus && !mf.statusClearAt.IsZero() {
			if d := time.Until(mf.statusClearAt); d <= 0 {
				mf.statusMsg = ""
				mf.statusClearAt = time.Time{}
				mf.updateStatusLine(w, p, activeField)
				w.Flush()
			} else {
				clearTimer = time.After(d)
			}
		}

		msg, event := kr.wait(clearTimer)
		if event == eventResize {
			mf.resize(w, p, activeField, kr.cols, kr.rows)
			w.Flush()
			continue
		}
		if event == eventTimeout {
			mf.statusMsg = ""
			mf.statusClearAt = time.Time{}
			mf.updateStatusLine(w, p, activeField)
			w.Flush()
			continue
		}
		if msg.err != nil {
			return nil, msg.err
		}

		asked := mf.hidden != nil
		if asked { // whatever the answer is
			mf.restoreStatus()
			mf.updateStatusLine(w, p, activeField)
			w.Flush()
		}
		if mf.escCancel && len(msg.data) == 1 && msg.data[0] == byteEsc {
			if mf.escConfirm && !asked && mf.edited() {
				mf.askDiscard()
				mf.updateStatusLine(w, p, activeField)
				w.Flush()
				continue
			}
			finalRender()
			w.Flush()
			return nil, ErrInterrupt
		}

		// PageDown → next page.
		if bytes.Equal(msg.data, pageSeqNext) {
			next := (activePage + 1) % len(mf.pages)
			switchPage(next)
			w.Flush()
			continue
		}
		// PageUp → previous page.
		if bytes.Equal(msg.data, pageSeqPrev) {
			prev := (activePage - 1 + len(mf.pages)) % len(mf.pages)
			switchPage(prev)
			w.Flush()
			continue
		}

		// OnCtrl handlers.
		if mf.ctrlHandlers != nil && len(msg.data) == 1 && msg.data[0] >= 1 && msg.data[0] <= 26 {
			if fn, ok := mf.ctrlHandlers[msg.data[0]]; ok {
				if err := fn(mf.collectAll()); err != nil {
					finalRender()
					w.Flush()
					return nil, err
				}
				mf.afterCallback(w, p, activeField)
				w.Flush()
				continue
			}
		}
		// OnFn handlers.
		if mf.fnHandlers != nil {
			if fn_n := matchFnKey(msg.data); fn_n > 0 {
				if fn, ok := mf.fnHandlers[fn_n]; ok {
					if err := fn(mf.collectAll()); err != nil {
						finalRender()
						w.Flush()
						return nil, err
					}
					mf.afterCallback(w, p, activeField)
					w.Flush()
					continue
				}
			}
		}

		// Non-Enter submit trigger.
		if !isEnterSubmit() && matchesSubmit(msg.data) {
			if done, results, err := submit(); done {
				return results, err
			}
			continue
		}

		// Handle keystroke.
		e := p.form.entries[activeField]
		prevVal := ""
		if e.onChange != nil {
			prevVal = e.field.fieldValue()
		}
		result := e.field.fieldKey(msg.data, w)
		if result == keyOpen {
			if result, err = mf.openList(w, kr, p, activeField, msg.data); err != nil {
				return nil, err
			}
		}
		if e.onChange != nil {
			if nv := e.field.fieldValue(); nv != prevVal {
				e.onChange(e.key, nv)
				mf.afterCallback(w, p, activeField)
			}
		}

		switch result {
		case keyConfirm:
			// Enter as submit: only when on the last field of the last page.
			if isEnterSubmit() && activePage == len(mf.pages)-1 && p.form.isLast(activeField) {
				if done, results, err := submit(); done {
					return results, err
				}
				continue
			}
			// On the last field of a non-last page: advance to next page.
			if isEnterSubmit() && p.form.isLast(activeField) && activePage < len(mf.pages)-1 {
				switchPage(activePage + 1)
				w.Flush()
				continue
			}
			// Otherwise: advance to next field within the page.
			moveField(p.form.nextActive(activeField))

		case keyInterrupt:
			finalRender()
			w.Flush()
			return nil, ErrInterrupt

		case keyEOF:
			finalRender()
			w.Flush()
			return nil, ErrEOF

		case keyNext, keyDown:
			moveField(p.form.nextActive(activeField))

		case keyPrev, keyUp:
			moveField(p.form.prevActive(activeField))
		}

		w.Flush()
	}
}
