package ginput

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

const (
	snapKey  = "\x14" // Ctrl-T: take a snapshot of the screen
	shiftTab = "\x1b[Z"
	pageDown = "\x1b[6~"
	pageUp   = "\x1b[5~"
)

func numbered(n int) *Form {
	f := NewForm()
	for i := 0; i < n; i++ {
		f.Add(fmt.Sprintf("f%d", i), New(5).WithPrompt(fmt.Sprintf("f%d: ", i)))
	}
	return f
}

func (tt *testTerm) screenNow(rows int) *vt {
	tt.t.Helper()
	v := newVT(rows)
	v.write(tt.t, tt.output())
	return v
}

func wantRows(t *testing.T, name string, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%s\nwant:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTallFormScrolls(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(12)
	f := numbered(10).WithHeader("HEADER").WithFooter("FOOTER")
	var snaps [][]string
	f.OnCtrl('T', func(map[string]string) error {
		snaps = append(snaps, nonBlank(tt.screenNow(12).rows))
		return nil
	})
	f.OnSubmit(func(map[string]string) error { return Invalid("f1", "f1 is wrong") })
	// 12 rows: header 2, footer 2, status 2, cursor 1, so 5 are left.
	_, err := tt.form(f,
		snapKey+"\t\t\ta"+snapKey+ // scrolls down one by one
			shiftTab+snapKey+ // still visible: does not scroll
			shiftTab+shiftTab+shiftTab+snapKey+ // wraps to the last one
			"\r"+snapKey+ // rejected: goes to f1
			"\x03")
	if !errors.Is(err, ErrInterrupt) {
		t.Fatal(err)
	}
	if len(snaps) != 5 {
		t.Fatalf("got %d snapshots", len(snaps))
	}
	field := func(i int) string { return fmt.Sprintf("f%d:", i) }
	wantRows(t, "start", snaps[0], "HEADER", field(0), field(1), field(2), "↓ 7", "FOOTER")
	wantRows(t, "down", snaps[1], "HEADER", "↑ 1", field(1), field(2), "f3: a", "↓ 6", "FOOTER")
	wantRows(t, "up", snaps[2], "HEADER", "↑ 1", field(1), field(2), "f3: a", "↓ 6", "FOOTER")
	wantRows(t, "last", snaps[3], "HEADER", "↑ 7", field(7), field(8), field(9), "FOOTER")
	wantRows(t, "invalid", snaps[4], "HEADER", "↑ 1", field(1), field(2), "f3: a", "↓ 6", "FOOTER", "f1 is wrong")

	// At the end the whole form is printed, scrolling the terminal.
	v := tt.screenNow(12)
	all := nonBlank(append(v.history, v.rows...))
	wantRows(t, "final", all[len(all)-12:], field(0), field(1), field(2), "f3: a", field(4),
		field(5), field(6), field(7), field(8), field(9), "FOOTER", "f1 is wrong")
}

func TestFormThatFitsDoesNotScroll(t *testing.T) {
	t.Parallel()
	for rows, scrolls := range map[int]bool{7: false, 6: true} { // 6 fields and the cursor row
		tt := newTestTerm(t)
		tt.setRows(rows)
		f := numbered(6)
		if _, err := tt.form(f, "\t\t\t\t\t\r"); err != nil {
			t.Fatal(err)
		}
		if f.view.scroll != scrolls {
			t.Errorf("%d rows: scroll = %v, want %v", rows, f.view.scroll, scrolls)
		}
		tt.screenNow(rows) // checks that the cursor stays inside
	}
}

// A long text without fields can be read with the arrows and closed with Enter.
func TestLabelOnlyFormScrolls(t *testing.T) {
	t.Parallel()
	tt := newTestTerm(t)
	tt.setRows(8)
	f := NewForm()
	for i := 0; i < 9; i++ {
		f.AddLabel("", NewLabel("", fmt.Sprintf("line %d", i)))
	}
	var snaps [][]string
	f.OnCtrl('T', func(map[string]string) error {
		snaps = append(snaps, nonBlank(tt.screenNow(8).rows))
		return nil
	})
	const up, down = "\x1b[A", "\x1b[B"
	if _, err := tt.form(f, down+down+snapKey+up+snapKey+down+down+down+down+down+down+down+snapKey+"\r"); err != nil {
		t.Fatal(err)
	}
	wantRows(t, "down", snaps[0], "↑ 2", "line 2", "line 3", "line 4", "↓ 4")
	wantRows(t, "up", snaps[1], "↑ 1", "line 1", "line 2", "line 3", "↓ 5")
	wantRows(t, "end", snaps[2], "↑ 6", "line 6", "line 7", "line 8")
}

// checkView compares the screen with what form f must show with the cursor on
// the entry active. texts holds the text of each entry.
func checkView(t *testing.T, v *vt, f *Form, active int, texts []string, below []string) {
	t.Helper()
	top := v.row - f.view.row(active)
	var want []string
	if f.view.marks {
		want = append(want, "")
		if f.view.top > 0 {
			want[0] = fmt.Sprintf("↑ %d", f.view.top)
		}
	}
	end := f.view.top + f.view.height
	want = append(want, texts[f.view.top:end]...)
	if f.view.marks {
		want = append(want, "")
		if end < len(texts) {
			want[len(want)-1] = fmt.Sprintf("↓ %d", len(texts)-end)
		}
	}
	if top < 0 || top+len(want) > len(v.rows) {
		t.Fatalf("view at rows %d-%d of %d", top, top+len(want), len(v.rows))
	}
	var got []string
	for _, r := range v.rows[top : top+len(want)] {
		got = append(got, rowText(r))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("view:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	col := max(len(texts[active]), len("f00: ")) // after the prompt and the text
	if v.col != col {
		t.Fatalf("cursor at column %d of %q", v.col, texts[active])
	}
	if rest := nonBlank(v.rows[top+len(want):]); strings.Join(rest, "\n") != strings.Join(below, "\n") {
		t.Fatalf("below the fields: %q, want %q", rest, below)
	}
}

// randomEntries adds 1 to 40 random entries and returns their initial texts.
func randomEntries(rng *rand.Rand, f *Form) []string {
	var texts []string
	for i, n := 0, 1+rng.Intn(40); i < n; i++ {
		switch k := rng.Intn(10); {
		case k == 0:
			f.AddSeparator()
			texts = append(texts, "")
		case k <= 2:
			text := fmt.Sprintf("label %d", i)
			f.AddLabel("", NewLabel("", text))
			texts = append(texts, text)
		default:
			f.Add(fmt.Sprint(i), New(60).WithPrompt(fmt.Sprintf("f%02d: ", i)))
			texts = append(texts, fmt.Sprintf("f%02d:", i))
		}
	}
	if f.firstActive() == 0 && !f.entries[0].interactive { // no fields: add one
		f.Add("x", New(60).WithPrompt("f99: "))
		texts = append(texts, "f99:")
	}
	return texts
}

func typeX(text string) string {
	if strings.HasSuffix(text, ":") {
		return text + " x"
	}
	return text + "x"
}

// TestRandomFormsScroll presses random keys in random forms and compares the
// screen with a model after each one.
func TestRandomFormsScroll(t *testing.T) {
	t.Parallel()
	for seed := int64(0); seed < 60; seed++ {
		seed := seed
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(seed))
			tt := newTestTerm(t)
			rows := 8 + rng.Intn(20)
			tt.setRows(rows)
			f := NewForm()
			texts := randomEntries(rng, f)
			var below []string
			if rng.Intn(2) == 0 {
				f.WithHeader("H1\nH2")
			}
			if rng.Intn(2) == 0 {
				f.WithFooter("F1\nF2")
				below = append(below, "F1", "F2")
			}
			if rng.Intn(2) == 0 {
				f.SetStatus("STATUS", 0)
				below = append(below, "STATUS")
			}
			// What is typed in any other field is copied to the mirror field.
			mirror := f.lastActive()
			for i, e := range f.entries {
				if e.interactive && i != mirror {
					f.OnChange(e.key, func(_, v string) { f.SetValue(f.entries[mirror].key, v) })
				}
			}
			active := f.firstActive()
			var model []func() // applies to the model the key pressed before each snapshot
			keys := snapKey
			for i := 0; i < 60; i++ {
				switch rng.Intn(5) {
				case 0, 1:
					keys += "\t"
					model = append(model, func() { active = f.nextActive(active) })
				case 2, 3:
					keys += shiftTab
					model = append(model, func() { active = f.prevActive(active) })
				case 4:
					keys += "x"
					model = append(model, func() {
						texts[active] = typeX(texts[active])
						texts[mirror] = texts[mirror][:3] + texts[active][3:]
					})
				}
				keys += snapKey
			}
			step := 0
			f.OnCtrl('T', func(map[string]string) error {
				if step > 0 {
					model[step-1]()
				}
				step++
				checkView(t, tt.screenNow(rows), f, active, texts, below)
				return nil
			})
			if _, err := tt.form(f, keys+"\x03"); !errors.Is(err, ErrInterrupt) {
				t.Fatal(err)
			}
			v := tt.screenNow(rows)
			all := nonBlank(append(v.history, v.rows...))
			want := append(nonEmpty(texts), below...)
			if len(all) < len(want) || !reflect.DeepEqual(all[len(all)-len(want):], want) {
				t.Errorf("final:\n%s\nwant at the end:\n%s", strings.Join(all, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestRandomMultiFormsScroll(t *testing.T) {
	t.Parallel()
	for seed := int64(0); seed < 60; seed++ {
		seed := seed
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(seed))
			tt := newTestTerm(t)
			rows := 10 + rng.Intn(20)
			tt.setRows(rows)
			mf := NewMultiForm()
			var texts [][]string
			for i, n := 0, 1+rng.Intn(3); i < n; i++ {
				p := NewPage(fmt.Sprint("p", i))
				if rng.Intn(2) == 0 {
					p.WithPageHeader(fmt.Sprint("PAGE ", i))
				}
				texts = append(texts, randomEntries(rng, p.form))
				mf.AddPage(p)
			}
			var below []string
			if rng.Intn(2) == 0 {
				mf.WithHeader("H1\nH2")
			}
			if rng.Intn(2) == 0 {
				mf.WithFooter("F1")
				below = append(below, "F1")
			}
			page, active := 0, mf.pages[0].form.firstActive()
			goTo := func(d int) func() {
				return func() {
					page = (page + d + len(mf.pages)) % len(mf.pages)
					active = mf.pages[page].form.firstActive()
				}
			}
			var model []func()
			keys := snapKey
			for i := 0; i < 60; i++ {
				switch rng.Intn(8) {
				case 0, 1:
					keys += "\t"
					model = append(model, func() { active = mf.pages[page].form.nextActive(active) })
				case 2, 3, 4:
					keys += shiftTab
					model = append(model, func() { active = mf.pages[page].form.prevActive(active) })
				case 5:
					keys += pageDown
					model = append(model, goTo(1))
				case 6:
					keys += pageUp
					model = append(model, goTo(-1))
				case 7:
					keys += "x"
					model = append(model, func() { texts[page][active] = typeX(texts[page][active]) })
				}
				keys += snapKey
			}
			step := 0
			mf.OnCtrl('T', func(map[string]map[string]string) error {
				if step > 0 {
					model[step-1]()
				}
				step++
				checkView(t, tt.screenNow(rows), mf.pages[page].form, active, texts[page], below)
				if step == 30 { // from now on there is a status line
					mf.SetStatus("STATUS", 0)
					below = append(below, "STATUS")
				}
				return nil
			})
			if _, err := tt.multiForm(mf, keys+"\x03"); !errors.Is(err, ErrInterrupt) {
				t.Fatal(err)
			}
			v := tt.screenNow(rows)
			all := nonBlank(append(v.history, v.rows...))
			want := append(nonEmpty(texts[page]), below...)
			if len(all) < len(want) || !reflect.DeepEqual(all[len(all)-len(want):], want) {
				t.Errorf("final:\n%s\nwant at the end:\n%s", strings.Join(all, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func nonEmpty(texts []string) []string {
	var out []string
	for _, s := range texts {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
