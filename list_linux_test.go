package ginput

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	arrowUp   = "\x1b[A"
	arrowDown = "\x1b[B"
)

// waitScreen waits until check accepts the screen of l.
func (l *liveScreen) waitScreen(check func(v *vt) error) error {
	var err error
	for deadline := time.Now().Add(testTimeout); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		l.mu.Lock()
		err = check(l.update())
		l.mu.Unlock()
		if err == nil {
			return nil
		}
	}
	return err
}

func (l *liveScreen) waitRows(name string, want ...string) {
	l.tt.t.Helper()
	if err := l.waitScreen(func(v *vt) error {
		if got := nonBlank(v.rows); !reflect.DeepEqual(got, want) {
			return fmt.Errorf("%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		return nil
	}); err != nil {
		l.tt.t.Errorf("%s:\n%v", name, err)
	}
}

// start runs read in the background and returns a function to get its outcome.
func (tt *testTerm) start(read func(scr *screen) (any, error)) (finish func() (any, error)) {
	tt.t.Helper()
	scr := newScreen()
	tt.scr.Store(scr)
	done := make(chan result, 1)
	go func() {
		val, err := read(scr)
		done <- result{val: val, err: err}
	}()
	<-scr.drawn
	return func() (any, error) {
		tt.t.Helper()
		select {
		case r := <-done:
			return r.val, r.err
		case <-time.After(testTimeout):
			tt.t.Fatal("Read did not return")
			return nil, nil
		}
	}
}

func TestReadList(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		keys, want string
		err        error
	}{
		{"\r", "b", nil},
		{arrowDown + "\r", "c", nil},
		{"d\r", "d", nil},
		{"d\t", "d", nil}, // there is no other field
		{"\x1b[H" + "\r", "a", nil},
		{"\x03", "", ErrInterrupt},
		{"x\r\x7fa\r", "a", nil}, // Enter without matches does nothing
	} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 10, 80, "$ command")
		finish := tt.start(func(scr *screen) (any, error) {
			return NewSelect("a", "b", "c", "d").WithDefault("b").WithPrompt("P: ").WithList(2).WithInput(tt.tty).WithOutput(scr).Read()
		})
		l.waitRows("open", "$ command", "P: <   > 2/4", "     a", "   > b")
		tt.send(c.keys)
		if got, err := finish(); got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%q: got %v, %v; want %q, %v", c.keys, got, err, c.want, c.err)
		}
		if c.err == nil {
			l.waitRows(c.keys, "$ command", "P: "+c.want)
		}
	}

	// Esc closes the list, and the field works as usual.
	tt := newTestTerm(t)
	l := newLiveScreen(tt, 10, 80)
	finish := tt.start(func(scr *screen) (any, error) {
		return NewSelect("a", "b", "c").WithPrompt("P: ").WithList(9).WithInput(tt.tty).WithOutput(scr).Read()
	})
	l.waitRows("open", "P: <   > 1/3", "   > a", "     b", "     c")
	tt.send("b\x1b")
	l.waitRows("closed", "P: < a > 1/3 ▼")
	tt.send("\x1b[C")
	l.waitRows("next", "P: < b > 2/3 ▼")
	tt.send(" ")
	l.waitRows("open again", "P: <   > 2/3", "     a", "   > b", "     c")
	l.resize(3, 6, resizeStyle{})
	l.waitRows("resized", "P: < 3", "     a", "   > b")
	tt.send(arrowDown + "\r")
	if got, err := finish(); err != nil || got != "c" {
		t.Errorf("got %v, %v", got, err)
	}
	l.waitRows("final", "P: c")
}

func TestListInForms(t *testing.T) {
	t.Parallel()
	country := func() *SelectInput {
		return NewSelect("Andorra", "France", "Italy", "Spain").WithPrompt("C: ").WithList(3)
	}
	closed := []string{"H", "A:", "C: < France  > 2/4 ▼", "B:", "F"}
	open := []string{"H", "A:", "C: <         > 2/4", "     Andorra", "   > France", "     Italy"}
	for _, multi := range []bool{false, true} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 20, 80)
		var changes, submits int
		f := NewForm().
			Add("a", New(5).WithPrompt("A: ")).
			AddSelect("c", country().WithDefault("France")).
			Add("b", New(5).WithPrompt("B: "))
		f.OnChange("c", func(_, v string) { changes++ })
		finish := tt.start(func(scr *screen) (any, error) {
			if !multi {
				f.WithHeader("H").WithFooter("F").WithSubmitKey(19).WithInput(tt.tty).WithOutput(scr)
				f.OnFn(5, func(map[string]string) error { submits++; return nil })
				return f.Read()
			}
			mf := NewMultiForm().WithHeader("H").WithFooter("F").WithSubmitKey(19).AddPage(&Page{key: "p", form: f}).AddPage(NewPage("q"))
			mf.WithInput(tt.tty).WithOutput(scr)
			mf.OnFn(5, func(map[string]map[string]string) error { submits++; return nil })
			all, err := mf.Read()
			return all["p"], err
		})
		tt.send("\t")
		l.waitRows("closed", closed...)
		tt.send(" ")
		l.waitRows("open", open...)
		tt.send("\x13" + "\x1b[15~") // the submit key and F5 have no effect
		tt.send("sp")
		l.waitRows("filter", "H", "A:", "C: < sp      > 1/1", "   > Spain")
		tt.send("\x1b")
		l.waitRows("cancelled", closed...)
		tt.send("sp\r")
		l.waitRows("chosen", "H", "A:", "C: < Spain   > 4/4 ▼", "B:", "F")
		tt.send("it\tx\x13") // choose and go to the next field
		got, err := finish()
		if want := map[string]string{"a": "", "c": "Italy", "b": "x"}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("multi %v: got %v, %v; want %v", multi, got, err, want)
		}
		if changes != 2 || submits != 0 {
			t.Errorf("multi %v: %d changes, %d F5 calls", multi, changes, submits)
		}
		l.waitRows("final", "H", "A:", "C: Italy", "B: x", "F")
	}

	tt := newTestTerm(t)
	l := newLiveScreen(tt, 20, 80)
	f := NewForm().AddSelect("c", country())
	finish := tt.start(func(scr *screen) (any, error) { return f.WithInput(tt.tty).WithOutput(scr).Read() })
	tt.send(" \x03")
	if _, err := finish(); !errors.Is(err, ErrInterrupt) {
		t.Errorf("Ctrl-C: got %v", err)
	}
	l.waitRows("Ctrl-C", "C: Andorra")
}

// When the terminal grows, some bring back the lines above the form. An open list
// that did not fit below its field must not erase them.
func TestListResizeKeepsLinesAbove(t *testing.T) {
	t.Parallel()
	var before []string
	for i := 0; i < 6; i++ {
		before = append(before, fmt.Sprintf("$ command %d", i))
	}
	for _, multi := range []bool{false, true} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 12, 80, before...)
		f := numbered(5).AddSelect("s", NewSelect("a", "b", "c", "d", "e", "g").WithPrompt("s: ").WithList(6))
		finish := tt.start(func(scr *screen) (any, error) {
			if !multi {
				return f.WithHeader("H").WithInput(tt.tty).WithOutput(scr).Read()
			}
			mf := NewMultiForm().AddPage((&Page{key: "p", form: f}).WithPageHeader("H"))
			mf.WithInput(tt.tty).WithOutput(scr)
			return mf.Read()
		})
		tt.send(shiftTab + " ")
		list := []string{"s: <   > 1/6", "   > a", "     b", "     c", "     d", "     e", "     g"}
		l.waitRows("open", append([]string{"H", "f0:", "f1:", "f2:"}, list...)...)
		l.resize(20, 80, resizeStyle{pull: true})
		l.waitRows("taller", append(append(before[:6:6], "H", "f0:", "f1:", "f2:", "f3:", "f4:"), list...)...)
		tt.send("\x03")
		if _, err := finish(); !errors.Is(err, ErrInterrupt) {
			t.Error(err)
		}
	}
}

// TestRandomLists opens lists in random forms, uses them and resizes the
// terminal, and compares the screen with a model after each step.
func TestRandomLists(t *testing.T) {
	t.Parallel()
	for seed := int64(0); seed < 80; seed++ {
		seed := seed
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			testRandomLists(t, rand.New(rand.NewSource(seed)))
		})
	}
}

func testRandomLists(t *testing.T, rng *rand.Rand) {
	tt := newTestTerm(t)
	style := resizeStyle{reflow: rng.Intn(2) == 0, pull: rng.Intn(2) == 0}
	size := func() (rows, cols int) { return 9 + rng.Intn(20), 20 + rng.Intn(60) }
	rows, cols := size()
	l := newLiveScreen(tt, rows, cols)

	var labels []string
	for i, n := 0, 1+rng.Intn(25); i < n; i++ {
		labels = append(labels, fmt.Sprintf("%c%c%02d", 'a'+rng.Intn(3), 'a'+rng.Intn(3), i))
	}
	listRows := 1 + rng.Intn(12)
	f := NewForm()
	n := 1 + rng.Intn(25)
	target := rng.Intn(n) // the field with the list
	for i := 0; i < n; i++ {
		switch {
		case i == target:
			f.AddSelect("list", NewSelect(labels...).WithPrompt("s: ").WithList(listRows))
		case rng.Intn(4) == 0:
			f.AddLabel("", NewLabel("", fmt.Sprintf("label %d", i)))
		default:
			f.Add(fmt.Sprint(i), New(9).WithPrompt(fmt.Sprintf("f%d: ", i)))
		}
	}
	tabs := 0
	for i := f.firstActive(); i != target; i = f.nextActive(i) {
		tabs++
	}

	// Closed forms are checked by a callback: drawing again must not change
	// the screen.
	checked := make(chan error, 1)
	check := func(redraw func(w *bufio.Writer, above int)) {
		l.mu.Lock()
		defer l.mu.Unlock()
		v := l.update()
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		fresh := newVT(len(v.rows))
		fresh.cols, fresh.row = v.cols, v.row
		redraw(w, v.row)
		w.Flush()
		fresh.write(t, out.String())
		fresh.row, fresh.col = v.row, v.col
		first := v.row - f.view.row(target)
		var got, want []string
		for i := max(first, 0); i < len(v.rows); i++ {
			got, want = append(got, rowText(v.rows[i])), append(want, rowText(fresh.rows[i]))
		}
		var err error
		if !reflect.DeepEqual(got, want) {
			err = fmt.Errorf("closed:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for i := 0; i < first; i++ {
			if s := rowText(v.rows[i]); s != "" && s != "H1" && s != "H2" && !style.pull {
				err = fmt.Errorf("leftover above the form: %q", s)
			}
		}
		checked <- err
	}
	multi := rng.Intn(2) == 0
	finish := tt.start(func(scr *screen) (any, error) {
		if !multi {
			f.WithHeader("H1\nH2").WithFooter("F1").WithInput(tt.tty).WithOutput(scr).SetStatus("ST", 0)
			f.OnCtrl('T', func(map[string]string) error {
				check(func(w *bufio.Writer, row int) {
					moveRows(w, -f.view.row(target))
					f.drawBody(w, target)
				})
				return nil
			})
			return f.Read()
		}
		mf := NewMultiForm().WithHeader("H1").WithFooter("F1").AddPage((&Page{key: "p", form: f}).WithPageHeader("H2"))
		mf.SetStatus("ST", 0)
		mf.WithInput(tt.tty).WithOutput(scr)
		mf.OnCtrl('T', func(map[string]map[string]string) error {
			check(func(w *bufio.Writer, row int) {
				moveRows(w, -f.view.row(target))
				mf.drawFieldsArea(w, mf.pages[0])
				mf.drawFooter(w)
			})
			return nil
		})
		return mf.Read()
	})
	tt.send(strings.Repeat("\t", tabs))
	snap := func(when string) {
		t.Helper()
		tt.send(snapKey)
		select {
		case err := <-checked:
			if err != nil {
				t.Fatalf("%s: %v", when, err)
			}
		case <-time.After(testTimeout):
			t.Fatalf("%s: no answer", when)
		}
	}
	snap("start")

	// act does something that makes the list draw, and waits for it. Otherwise,
	// after a key that changes nothing visible, the terminal could be resized
	// before the list has drawn for the old size.
	act := func(do func()) {
		t.Helper()
		drawn := len(tt.output())
		do()
		if err := l.waitScreen(func(*vt) error {
			if len(tt.output()) == drawn {
				return errors.New("nothing drawn")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	press := func(key string) { t.Helper(); act(func() { tt.send(key) }) }

	chosen := labels[0]
	for round := 0; round < 4; round++ {
		press(" ")
		filter, current := "", chosen // current = selected option
		for step := 0; step < 6; step++ {
			var matches []string
			at := 0
			for _, s := range labels {
				if strings.Contains(s, filter) {
					if s == current {
						at = len(matches)
					}
					matches = append(matches, s)
				}
			}
			if err := l.waitScreen(func(v *vt) error { return checkOpenList(v, filter, matches, at, min(listRows, len(labels))) }); err != nil {
				t.Fatalf("round %d, step %d: %v", round, step, err)
			}
			switch k := rng.Intn(6); {
			case k == 0:
				if r, c := size(); r != rows || c != cols {
					rows, cols = r, c
					act(func() { l.resize(rows, cols, style) })
				}
			case k == 1 && len(filter) < 4:
				filter += string(rune('a' + rng.Intn(3)))
				press(filter[len(filter)-1:])
				current = ""
				for _, prefix := range []bool{true, false} {
					for _, s := range labels {
						if current == "" && (strings.HasPrefix(s, filter) || !prefix && strings.Contains(s, filter)) {
							current = s
						}
					}
				}
			case k == 2:
				filter, current = "", chosen
				press("\x15")
			case k <= 4 && len(matches) > 0:
				current = matches[(at+1)%len(matches)]
				press(arrowDown)
			case len(matches) > 0:
				current = matches[(at-1+len(matches))%len(matches)]
				press(arrowUp)
			}
		}
		if key := "\r"; rng.Intn(3) > 0 && current != "" {
			chosen = current
			tt.send(key)
		} else {
			tt.send("\x1b")
			time.Sleep(5 * time.Millisecond) // so that it is not Alt + the next key
		}
		snap(fmt.Sprintf("round %d", round))
	}
	tt.send("\x03")
	if _, err := finish(); !errors.Is(err, ErrInterrupt) {
		t.Fatal(err)
	}
	if got := f.GetValue("list"); got != chosen {
		t.Errorf("value %q, want %q", got, chosen)
	}
}

// checkOpenList checks an open list with the cursor on its first row.
func checkOpenList(v *vt, filter string, matches []string, at, want int) error {
	var got []string
	for _, r := range v.rows[v.row:] {
		got = append(got, rowText(r))
	}
	for len(got) > 1 && got[len(got)-1] == "" {
		got = got[:len(got)-1]
	}
	fail := func(format string, args ...any) error {
		return fmt.Errorf("%s (%d of %v)\n%s", fmt.Sprintf(format, args...), at, matches, strings.Join(got, "\n"))
	}
	position := at + 1
	if len(matches) == 0 {
		position = 0
	}
	if first := fmt.Sprintf("s: < %-4s > %d/%d", filter, position, len(matches)); got[0] != first {
		return fail("first row: want %q", first)
	}
	if v.col != 5+len(filter) {
		return fail("cursor at column %d", v.col)
	}
	rows := got[1:]
	if len(rows) > want || len(rows) < min(want, len(matches), 5) {
		return fail("%d options shown", len(rows))
	}
	if len(matches) == 0 {
		return nil
	}
	top := -1
	for i, r := range rows {
		if strings.HasPrefix(r, "   > ") {
			top = at - i
		}
	}
	if top < 0 {
		return fail("no option selected")
	}
	for i, r := range rows {
		mark := " "
		if top+i == at {
			mark = ">"
		}
		if top+i >= len(matches) || r != "   "+mark+" "+matches[top+i] {
			return fail("row %d", i)
		}
	}
	for _, r := range v.rows[:v.row] {
		if s := rowText(r); strings.Contains(s, "> ") || strings.HasPrefix(s, "s:") || s == "F1" || s == "ST" {
			return fail("leftover above: %q", s)
		}
	}
	return nil
}
