// Package ginput – FormDef: JSON-driven form builder.
package ginput

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FieldDef describes a single form field in a JSON definition.
//
// JSON example (text field):
//
//	{ "key": "email", "prompt": "Email: ", "maxLen": 40, "brackets": true }
//
// JSON example (numeric field):
//
//	{ "key": "price", "prompt": "Price: ", "type": "numeric", "maxIntegers": 5, "decimals": 2, "brackets": true }
//
// JSON example (select; an option can be just a string):
//
//	{ "key": "size", "type": "select", "prompt": "Size: ", "default": "m",
//	  "options": [ { "value": "s", "label": "Small" }, { "value": "m", "label": "Medium" } ] }
//
// JSON example (multiple selection; the default has the values separated by commas):
//
//	{ "key": "extras", "type": "multiselect", "prompt": "Extras: ", "options": ["wifi", "parking"], "default": "wifi" }
//
// JSON example (yes/no; the default is "true" or "false"):
//
//	{ "key": "news", "type": "bool", "prompt": "Newsletter: ", "default": "true", "yesLabel": "Yes", "noLabel": "No" }
//
// JSON example (date; the limits and the default are YYYY-MM-DD or "today"):
//
//	{ "key": "start", "type": "date", "prompt": "Start: ", "format": "DD/MM/YYYY", "min": "today" }
//
// JSON example (file, or folder with "type": "folder"):
//
//	{ "key": "data", "type": "file", "prompt": "Data: ", "dir": "~/data", "extensions": [".csv", ".json"] }
//
// JSON example (label):
//
//	{ "type": "label", "key": "status", "prompt": "Status: ", "promptColor": "brightBlack", "text": "ready", "textColor": "green" }
//
// JSON example (separator):
//
//	{ "type": "separator" }
type FieldDef struct {
	Key         string   `json:"key"`
	Type        string   `json:"type"` // "text" (default), "numeric", "select", "multiselect", "bool", "date", "file", "folder", "label", or "separator"
	Prompt      string   `json:"prompt"`
	Text        string   `json:"text,omitempty"`      // label: message content
	TextColor   string   `json:"textColor,omitempty"` // label: ANSI color for message
	MaxLen      int      `json:"maxLen"`              // text: max runes; numeric: fallback for maxIntegers if omitted
	MaxIntegers int      `json:"maxIntegers"`         // numeric: max digits before the decimal point
	Decimals    int      `json:"decimals"`            // numeric: digits after the decimal point
	Negative    bool     `json:"negative"`            // numeric: allow negative values
	Brackets    bool     `json:"brackets"`
	Field       bool     `json:"field"`
	Placeholder string   `json:"placeholder"` // single rune as string; omit for default (continuous underline)
	Mask        string   `json:"mask"`        // single rune as string; omit or "" for no mask
	Default     string   `json:"default"`
	Options     []Option `json:"options,omitempty"`    // select, multiselect: the choices
	ListRows    int      `json:"listRows,omitempty"`   // select: open the options as a list with up to this many rows (see WithList); multiselect, file, folder: rows of the list
	YesLabel    string   `json:"yesLabel,omitempty"`   // bool: text for true (default "Yes")
	NoLabel     string   `json:"noLabel,omitempty"`    // bool: text for false (default "No")
	Validators  []string `json:"validators,omitempty"` // validator expressions applied to text fields
	Required    bool     `json:"required,omitempty"`   // reject an empty field on submit (see the rule Required)
	MinLen      int      `json:"minLen,omitempty"`     // text: minimum runes, if not empty
	Pattern     string   `json:"pattern,omitempty"`    // text: regular expression for the whole value
	Format      string   `json:"format,omitempty"`     // text: "email", "date" (YYYY-MM-DD) or e.g. "date:DD/MM/YYYY"; date: e.g. "DD/MM/YYYY" (default "YYYY-MM-DD")
	Min         string   `json:"min,omitempty"`        // date: first date accepted, YYYY-MM-DD or "today"
	Max         string   `json:"max,omitempty"`        // date: last date accepted
	Message     string   `json:"message,omitempty"`    // shown when the value is not accepted, for the reasons above or below
	Dir         string   `json:"dir,omitempty"`        // file, folder: where the list starts (default: the current directory)
	Extensions  []string `json:"extensions,omitempty"` // file: accepted endings of the name, e.g. ".csv"
	New         bool     `json:"new,omitempty"`        // file: accept one that does not exist
	Hidden      bool     `json:"hidden,omitempty"`     // file, folder: list also those that start with a dot
	Width       int      `json:"width,omitempty"`      // file, folder, multiselect: columns of the field
	PromptColor string   `json:"promptColor,omitempty"`
	InputColor  string   `json:"inputColor,omitempty"`
	OffsetX     int      `json:"offsetX,omitempty"` // extra left-column margin for this field only
}

// FormDef is the top-level JSON structure for defining a form.
//
// JSON example:
//
//	{
//	  "fields": [
//	    { "key": "user", "prompt": "User: ", "maxLen": 20, "brackets": true },
//	    { "key": "pass", "prompt": "Pass: ", "maxLen": 32, "brackets": true, "mask": "*" }
//	  ]
//	}
//
// submitKey is the ASCII code of the key that submits the form.
// Omit or set to 0 to use the default (13 = Enter).
// Use submitFn (1–12) to set an F-key instead of a printable key.
type FormDef struct {
	SubmitKey      int        `json:"submitKey,omitempty"`
	SubmitFn       int        `json:"submitFn,omitempty"`       // F-key number 1-12
	EscCancel      bool       `json:"escCancel,omitempty"`      // Esc cancels the form, like Ctrl-C
	EscConfirm     bool       `json:"escConfirm,omitempty"`     // the same, but pressed twice if there are changes
	Header         string     `json:"header,omitempty"`         // optional static text rendered above the fields
	HeaderColor    string     `json:"headerColor,omitempty"`    // ANSI color name for the header
	Footer         string     `json:"footer,omitempty"`         // optional static text rendered below the fields
	FooterColor    string     `json:"footerColor,omitempty"`    // ANSI color name for the footer
	StatusColor    string     `json:"statusColor,omitempty"`    // ANSI color for the status line; setting this also reserves the status area
	LabelColor     string     `json:"labelColor,omitempty"`     // default prompt color for all fields
	InputColor     string     `json:"inputColor,omitempty"`     // default editable-area color for all fields
	OffsetX        int        `json:"offsetX,omitempty"`        // left-column margin applied to the entire form
	OffsetY        int        `json:"offsetY,omitempty"`        // blank lines printed above the form
	ContentOffsetX int        `json:"contentOffsetX,omitempty"` // extra left margin applied only to fields (not header/footer)
	Messages       *Messages  `json:"messages,omitempty"`       // texts shown by the form itself, to translate them
	Fields         []FieldDef `json:"fields"`
}

// parseJSONColor converts a human-readable color name (as used in JSON form
// definitions) to a Color value. Accepted names are the standard 16 ANSI
// foreground colors plus "bold". An unrecognised string is passed through as a
// raw ANSI escape sequence. An empty string returns ColorDefault.
func parseJSONColor(s string) Color {
	switch strings.ToLower(s) {
	case "", "default":
		return ColorDefault
	case "bold":
		return ColorBold
	case "black":
		return ColorBlack
	case "red":
		return ColorRed
	case "green":
		return ColorGreen
	case "yellow":
		return ColorYellow
	case "blue":
		return ColorBlue
	case "magenta":
		return ColorMagenta
	case "cyan":
		return ColorCyan
	case "white":
		return ColorWhite
	case "brightblack", "gray", "grey":
		return ColorBrightBlack
	case "brightred":
		return ColorBrightRed
	case "brightgreen":
		return ColorBrightGreen
	case "brightyellow":
		return ColorBrightYellow
	case "brightblue":
		return ColorBrightBlue
	case "brightmagenta":
		return ColorBrightMagenta
	case "brightcyan":
		return ColorBrightCyan
	case "brightwhite":
		return ColorBrightWhite
	default:
		// treat as a raw ANSI escape sequence
		return Color(s)
	}
}

// NewFormFromJSON parses a JSON form definition and returns a configured *Form
// ready to call Read() on.
//
// Returns an error if the JSON is malformed or any field definition is invalid.
func NewFormFromJSON(data []byte) (*Form, error) {
	var def FormDef
	if err := json.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("ginput: parse form JSON: %w", err)
	}
	return NewFormFromDef(def)
}

// ApplyDefaults sets the Default field of each FieldDef whose key exists in
// values. It modifies the receiver in place and returns it for chaining.
//
//	var def ginput.FormDef
//	json.Unmarshal(data, &def)
//	def.ApplyDefaults(saved)
//	form, err := ginput.NewFormFromDef(def)
func (def *FormDef) ApplyDefaults(values map[string]string) *FormDef {
	for i := range def.Fields {
		if v, ok := values[def.Fields[i].Key]; ok {
			def.Fields[i].Default = v
		}
	}
	return def
}

// NewFormFromDef builds a *Form from a FormDef value.
// Useful when constructing the definition programmatically instead of from raw JSON.
func NewFormFromDef(def FormDef) (*Form, error) {
	f := NewForm()
	if def.SubmitKey != 0 {
		f.WithSubmitKey(byte(def.SubmitKey))
	} else if def.SubmitFn >= 1 && def.SubmitFn <= 12 {
		f.WithSubmitFn(def.SubmitFn)
	}
	if def.EscCancel {
		f.WithEscCancel()
	}
	if def.EscConfirm {
		f.WithEscConfirm()
	}
	if def.Footer != "" {
		f.WithFooter(def.Footer)
	}
	if def.FooterColor != "" {
		f.WithFooterColor(parseJSONColor(def.FooterColor))
	}
	if def.StatusColor != "" {
		f.WithStatusColor(parseJSONColor(def.StatusColor))
	}
	if def.Header != "" {
		f.WithHeader(def.Header)
	}
	if def.HeaderColor != "" {
		f.WithHeaderColor(parseJSONColor(def.HeaderColor))
	}
	if def.LabelColor != "" {
		f.WithLabelColor(parseJSONColor(def.LabelColor))
	}
	if def.InputColor != "" {
		f.WithInputColor(parseJSONColor(def.InputColor))
	}
	if def.OffsetX != 0 {
		f.WithOffsetX(def.OffsetX)
	}
	if def.OffsetY != 0 {
		f.WithOffsetY(def.OffsetY)
	}
	if def.ContentOffsetX != 0 {
		f.WithContentOffsetX(def.ContentOffsetX)
	}
	if def.Messages != nil {
		f.WithMessages(*def.Messages)
	}
	for i, fd := range def.Fields {
		// key is required only for interactive fields
		if fd.Key == "" && fd.Type != "label" && fd.Type != "separator" {
			return nil, fmt.Errorf("ginput: field %d: key is required", i)
		}
		switch fd.Type {
		case "", "text":
			if fd.MaxLen < 1 {
				return nil, fmt.Errorf("ginput: field %q: maxLen must be >= 1", fd.Key)
			}
			inp := New(fd.MaxLen)
			if fd.Prompt != "" {
				inp.WithPrompt(fd.Prompt)
			}
			if fd.Brackets {
				inp.WithBrackets()
			} else if fd.Field {
				inp.WithField()
			}
			if fd.Placeholder != "" {
				r := []rune(fd.Placeholder)
				if len(r) != 1 {
					return nil, fmt.Errorf("ginput: field %q: placeholder must be a single character", fd.Key)
				}
				inp.WithPlaceholder(r[0])
			}
			if fd.Mask != "" {
				r := []rune(fd.Mask)
				if len(r) != 1 {
					return nil, fmt.Errorf("ginput: field %q: mask must be a single character", fd.Key)
				}
				inp.WithMask(r[0])
			}
			if fd.Default != "" {
				inp.WithDefault(fd.Default)
			}
			if len(fd.Validators) > 0 {
				v, err := resolveValidators(fd.Key, fd.Validators)
				if err != nil {
					return nil, err
				}
				inp.WithValidator(v)
			}
			if fd.PromptColor != "" {
				inp.WithPromptColor(parseJSONColor(fd.PromptColor))
			}
			if fd.InputColor != "" {
				inp.WithInputColor(parseJSONColor(fd.InputColor))
			}
			f.Add(fd.Key, inp)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "numeric":
			maxInt := fd.MaxIntegers
			if maxInt < 1 {
				maxInt = fd.MaxLen
			}
			if maxInt < 1 {
				return nil, fmt.Errorf("ginput: field %q: maxIntegers (or maxLen) must be >= 1 for numeric type", fd.Key)
			}
			n := NewNumeric(maxInt, fd.Decimals)
			if fd.Prompt != "" {
				n.WithPrompt(fd.Prompt)
			}
			if fd.Brackets {
				n.WithBrackets()
			}
			if fd.Negative {
				n.WithNegative()
			}
			if fd.Default != "" {
				n.WithDefault(fd.Default)
			}
			if fd.PromptColor != "" {
				n.WithPromptColor(parseJSONColor(fd.PromptColor))
			}
			if fd.InputColor != "" {
				n.WithInputColor(parseJSONColor(fd.InputColor))
			}
			f.AddNumeric(fd.Key, n)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "select", "bool":
			var s *SelectInput
			if fd.Type == "select" {
				if len(fd.Options) == 0 {
					return nil, fmt.Errorf("ginput: field %q: options are required for select type", fd.Key)
				}
				s = NewSelect()
				s.options = append(s.options, fd.Options...)
				if fd.ListRows > 0 {
					s.WithList(fd.ListRows)
				}
			} else {
				b := NewBool()
				if fd.YesLabel != "" {
					b.sel.options[0].Label, b.ownLabel[0] = fd.YesLabel, true
				}
				if fd.NoLabel != "" {
					b.sel.options[1].Label, b.ownLabel[1] = fd.NoLabel, true
				}
				s = b.sel
			}
			s.WithPrompt(fd.Prompt)
			if fd.Default != "" {
				s.WithDefault(fd.Default)
			}
			if fd.PromptColor != "" {
				s.WithPromptColor(parseJSONColor(fd.PromptColor))
			}
			if fd.InputColor != "" {
				s.WithInputColor(parseJSONColor(fd.InputColor))
			}
			f.AddSelect(fd.Key, s)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "multiselect":
			if len(fd.Options) == 0 {
				return nil, fmt.Errorf("ginput: field %q: options are required for multiselect type", fd.Key)
			}
			m := NewMultiSelect().WithPrompt(fd.Prompt).WithDefault(SplitValues(fd.Default)...)
			for _, o := range fd.Options {
				if o.Value == "" {
					return nil, fmt.Errorf("ginput: field %q: the options of multiselect type need a value", fd.Key)
				}
				m.WithOption(o.Value, o.Label)
			}
			if fd.ListRows > 0 {
				m.WithList(fd.ListRows)
			}
			if fd.Width > 0 {
				m.WithWidth(fd.Width)
			}
			if fd.PromptColor != "" {
				m.WithPromptColor(parseJSONColor(fd.PromptColor))
			}
			if fd.InputColor != "" {
				m.WithInputColor(parseJSONColor(fd.InputColor))
			}
			f.AddMultiSelect(fd.Key, m)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "date":
			d, err := newDateFromDef(&fd)
			if err != nil {
				return nil, fmt.Errorf("ginput: field %q: %w", fd.Key, err)
			}
			f.AddDate(fd.Key, d)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "file", "folder":
			fi := NewFile()
			if fd.Type == "folder" {
				fi = NewFolder()
			}
			fi.WithPrompt(fd.Prompt).WithDefault(fd.Default).WithDir(fd.Dir).WithExtensions(fd.Extensions...).WithMessage(fd.Message)
			if fd.New {
				fi.WithNew()
			}
			if fd.Hidden {
				fi.WithHidden()
			}
			if fd.ListRows > 0 {
				fi.WithList(fd.ListRows)
			}
			if fd.Width > 0 {
				fi.WithWidth(fd.Width)
			}
			if fd.Brackets {
				fi.WithBrackets()
			}
			if fd.PromptColor != "" {
				fi.WithPromptColor(parseJSONColor(fd.PromptColor))
			}
			if fd.InputColor != "" {
				fi.WithInputColor(parseJSONColor(fd.InputColor))
			}
			f.AddFile(fd.Key, fi)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "label":
			lbl := NewLabel(fd.Prompt, fd.Text)
			if fd.PromptColor != "" {
				lbl.WithLabelColor(parseJSONColor(fd.PromptColor))
			}
			if fd.TextColor != "" {
				lbl.WithTextColor(parseJSONColor(fd.TextColor))
			}
			f.AddLabel(fd.Key, lbl)
			if fd.OffsetX != 0 {
				f.WithFieldOffset(fd.Key, fd.OffsetX)
			}

		case "separator":
			f.AddSeparator()

		default:
			return nil, fmt.Errorf("ginput: field %q: unknown type %q (want \"text\", \"numeric\", \"select\", \"multiselect\", \"bool\", \"date\", \"file\", \"folder\", \"label\", or \"separator\")", fd.Key, fd.Type)
		}
		if fd.Type == "label" || fd.Type == "separator" {
			continue
		}
		rules, err := fd.rules()
		if err != nil {
			return nil, err
		}
		added := f.entries[len(f.entries)-1]
		added.rules = rules
	}
	return f, nil
}

// newDateFromDef builds the *DateInput of a field of type "date".
func newDateFromDef(fd *FieldDef) (*DateInput, error) {
	format := fd.Format
	if format == "" {
		format = "YYYY-MM-DD"
	}
	_, err := parseDateFormat(format)
	if err != nil {
		return nil, err
	}
	d := NewDate(format).WithPrompt(fd.Prompt).WithMessage(fd.Message)
	if fd.Brackets {
		d.WithBrackets()
	}
	if fd.Placeholder != "" {
		r := []rune(fd.Placeholder)
		if len(r) != 1 {
			return nil, fmt.Errorf("placeholder must be a single character")
		}
		d.WithPlaceholder(r[0])
	}
	if fd.Default != "" {
		// Like in a select, ignore a bad value: it may come from ApplyDefaults.
		d.defaultVal, _ = parseDateValue(fd.Default)
	}
	if fd.Min != "" {
		if d.min, err = parseDateValue(fd.Min); err != nil {
			return nil, fmt.Errorf("min: %w", err)
		}
	}
	if fd.Max != "" {
		if d.max, err = parseDateValue(fd.Max); err != nil {
			return nil, fmt.Errorf("max: %w", err)
		}
	}
	if d.min != "" && d.max != "" && d.min > d.max {
		return nil, fmt.Errorf("min is later than max")
	}
	if fd.PromptColor != "" {
		d.WithPromptColor(parseJSONColor(fd.PromptColor))
	}
	if fd.InputColor != "" {
		d.WithInputColor(parseJSONColor(fd.InputColor))
	}
	return d, nil
}

// resolveValidators resolves a slice of validator expressions for the field
// identified by key and returns a single combined validator.
// Multiple expressions are AND-combined via ValidAll.
//
// Supported expressions:
//
//	"digits"           → ValidDigits
//	"letters"          → ValidLetters
//	"alphaNum"         → ValidAlphaNum
//	"uppercase"        → ValidUppercase
//	"lowercase"        → ValidLowercase
//	"ascii"            → ValidASCII
//	"hex"              → ValidHex
//	"noSpace"          → ValidNoSpace
//	"integer"          → ValidInteger()
//	"decimal"          → ValidDecimal('.') (dot separator)
//	"decimal:<sep>"    → ValidDecimal with the given single-character separator
//	"allow:<chars>"    → ValidAllowRunes(chars)
//	"reject:<chars>"   → ValidRejectRunes(chars)
func resolveValidators(key string, exprs []string) (func(rune, []rune) bool, error) {
	vs := make([]func(rune, []rune) bool, 0, len(exprs))
	for _, expr := range exprs {
		v, err := resolveValidator(expr)
		if err != nil {
			return nil, fmt.Errorf("ginput: field %q: %w", key, err)
		}
		vs = append(vs, v)
	}
	if len(vs) == 1 {
		return vs[0], nil
	}
	return ValidAll(vs...), nil
}

func resolveValidator(expr string) (func(rune, []rune) bool, error) {
	switch {
	case expr == "digits":
		return ValidDigits, nil
	case expr == "letters":
		return ValidLetters, nil
	case expr == "alphaNum":
		return ValidAlphaNum, nil
	case expr == "uppercase":
		return ValidUppercase, nil
	case expr == "lowercase":
		return ValidLowercase, nil
	case expr == "ascii":
		return ValidASCII, nil
	case expr == "hex":
		return ValidHex, nil
	case expr == "noSpace":
		return ValidNoSpace, nil
	case expr == "integer":
		return ValidInteger(), nil
	case expr == "decimal":
		return ValidDecimal('.'), nil
	case strings.HasPrefix(expr, "decimal:"):
		sep := []rune(strings.TrimPrefix(expr, "decimal:"))
		if len(sep) != 1 {
			return nil, fmt.Errorf("validator %q: separator must be a single character", expr)
		}
		return ValidDecimal(sep[0]), nil
	case strings.HasPrefix(expr, "allow:"):
		return ValidAllowRunes(strings.TrimPrefix(expr, "allow:")), nil
	case strings.HasPrefix(expr, "reject:"):
		return ValidRejectRunes(strings.TrimPrefix(expr, "reject:")), nil
	default:
		return nil, fmt.Errorf("unknown validator %q", expr)
	}
}

// ── MultiForm JSON support ────────────────────────────────────────────────────

// PageDef describes a single page inside a MultiFormDef JSON document.
//
// JSON example:
//
//	{
//	  "key": "address",
//	  "pageHeader": "Postal address",
//	  "pageHeaderColor": "green",
//	  "fields": [
//	    { "key": "street", "prompt": "Street: ", "maxLen": 60 }
//	  ]
//	}
type PageDef struct {
	Key             string     `json:"key"`
	PageHeader      string     `json:"pageHeader,omitempty"`
	PageHeaderColor string     `json:"pageHeaderColor,omitempty"`
	LabelColor      string     `json:"labelColor,omitempty"`
	InputColor      string     `json:"inputColor,omitempty"`
	ContentOffsetX  int        `json:"contentOffsetX,omitempty"`
	Fields          []FieldDef `json:"fields"`
}

// MultiFormDef is the top-level JSON structure for defining a multi-page form.
//
// JSON example:
//
//	{
//	  "header": "=== Registration ===",
//	  "headerColor": "white",
//	  "footer": "PageUp/PageDown to switch pages",
//	  "footerColor": "blue",
//	  "statusColor": "magenta",
//	  "offsetX": 2,
//	  "offsetY": 1,
//	  "pages": [
//	    { "key": "p1", "pageHeader": "Page 1", "fields": [...] },
//	    { "key": "p2", "pageHeader": "Page 2", "fields": [...] }
//	  ]
//	}
type MultiFormDef struct {
	Header      string    `json:"header,omitempty"`
	HeaderColor string    `json:"headerColor,omitempty"`
	Footer      string    `json:"footer,omitempty"`
	FooterColor string    `json:"footerColor,omitempty"`
	StatusColor string    `json:"statusColor,omitempty"`
	OffsetX     int       `json:"offsetX,omitempty"`
	OffsetY     int       `json:"offsetY,omitempty"`
	SubmitKey   int       `json:"submitKey,omitempty"`
	SubmitFn    int       `json:"submitFn,omitempty"`
	EscCancel   bool      `json:"escCancel,omitempty"`  // Esc cancels the form, like Ctrl-C
	EscConfirm  bool      `json:"escConfirm,omitempty"` // the same, but pressed twice if there are changes
	Messages    *Messages `json:"messages,omitempty"`   // texts shown by the form itself, to translate them
	Pages       []PageDef `json:"pages"`
}

// ApplyPageDefaults sets the Default field of each FieldDef in the named page
// whose key exists in values. It modifies the receiver in place and returns it
// for chaining.
func (def *MultiFormDef) ApplyPageDefaults(pageKey string, values map[string]string) *MultiFormDef {
	for i, pd := range def.Pages {
		if pd.Key == pageKey {
			for j := range def.Pages[i].Fields {
				if v, ok := values[def.Pages[i].Fields[j].Key]; ok {
					def.Pages[i].Fields[j].Default = v
				}
			}
			return def
		}
	}
	return def
}

// ApplyAllDefaults applies saved values to every page. The outer map key is
// the page key; the inner map key is the field key.
func (def *MultiFormDef) ApplyAllDefaults(all map[string]map[string]string) *MultiFormDef {
	for pageKey, values := range all {
		def.ApplyPageDefaults(pageKey, values)
	}
	return def
}

// NewPageFromDef builds a *Page from a PageDef value.
func NewPageFromDef(def PageDef) (*Page, error) {
	if def.Key == "" {
		return nil, fmt.Errorf("ginput: page key is required")
	}
	// Re-use NewFormFromDef to build the field list, passing only
	// field-relevant options (labelColor, inputColor, contentOffsetX).
	fd := FormDef{
		LabelColor:     def.LabelColor,
		InputColor:     def.InputColor,
		ContentOffsetX: def.ContentOffsetX,
		Fields:         def.Fields,
	}
	f, err := NewFormFromDef(fd)
	if err != nil {
		return nil, err
	}
	p := &Page{key: def.Key, form: f}
	if def.PageHeader != "" {
		p.WithPageHeader(def.PageHeader)
	}
	if def.PageHeaderColor != "" {
		p.WithPageHeaderColor(parseJSONColor(def.PageHeaderColor))
	}
	return p, nil
}

// NewMultiFormFromDef builds a *MultiForm from a MultiFormDef value.
func NewMultiFormFromDef(def MultiFormDef) (*MultiForm, error) {
	mf := NewMultiForm()
	if def.Header != "" {
		mf.WithHeader(def.Header)
	}
	if def.HeaderColor != "" {
		mf.WithHeaderColor(parseJSONColor(def.HeaderColor))
	}
	if def.Footer != "" {
		mf.WithFooter(def.Footer)
	}
	if def.FooterColor != "" {
		mf.WithFooterColor(parseJSONColor(def.FooterColor))
	}
	if def.StatusColor != "" {
		mf.WithStatusColor(parseJSONColor(def.StatusColor))
	}
	if def.OffsetX != 0 {
		mf.WithOffsetX(def.OffsetX)
	}
	if def.OffsetY != 0 {
		mf.WithOffsetY(def.OffsetY)
	}
	if def.SubmitKey != 0 {
		mf.WithSubmitKey(byte(def.SubmitKey))
	} else if def.SubmitFn >= 1 && def.SubmitFn <= 12 {
		mf.WithSubmitFn(def.SubmitFn)
	}
	if def.EscCancel {
		mf.WithEscCancel()
	}
	if def.EscConfirm {
		mf.WithEscConfirm()
	}
	if def.Messages != nil {
		mf.WithMessages(*def.Messages)
	}
	for i, pd := range def.Pages {
		if pd.Key == "" {
			return nil, fmt.Errorf("ginput: page %d: key is required", i)
		}
		p, err := NewPageFromDef(pd)
		if err != nil {
			return nil, err
		}
		mf.AddPage(p)
	}
	return mf, nil
}

// NewMultiFormFromJSON parses a JSON multi-form definition and returns a
// configured *MultiForm ready to call Read() on.
//
// Returns an error if the JSON is malformed or any field/page definition is invalid.
func NewMultiFormFromJSON(data []byte) (*MultiForm, error) {
	var def MultiFormDef
	if err := json.Unmarshal(data, &def); err != nil {
		return nil, fmt.Errorf("ginput: parse multi-form JSON: %w", err)
	}
	return NewMultiFormFromDef(def)
}
