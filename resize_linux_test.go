package ginput

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// liveScreen replays the output of a running form on a screen that can be
// resized together with the terminal.
type liveScreen struct {
	mu   sync.Mutex
	tt   *testTerm
	v    *vt
	done int // bytes of output already replayed
}

// update replays the new output and returns the screen. Hold mu.
func (l *liveScreen) update() *vt {
	out := l.tt.output()
	l.v.write(l.tt.t, out[l.done:])
	l.done = len(out)
	return l.v
}

func (l *liveScreen) resize(rows, cols int, style resizeStyle) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.update().resize(rows, cols, style)
	l.tt.setSize(rows, cols)
}

func newLiveScreen(tt *testTerm, rows, cols int, before ...string) *liveScreen {
	tt.setSize(rows, cols)
	v := newVT(rows)
	v.cols = cols
	for _, s := range before {
		v.write(tt.t, s+"\r\n")
	}
	return &liveScreen{tt: tt, v: v}
}

// Without a key press, the form must notice the resize by itself.
func TestResizeWhileIdle(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rows, cols int
		want       []string
	}{
		// The form still fits: what was above it stays.
		"shorter":   {10, 80, []string{"$ command", "HEADER", "f0: ab", "f1:", "f2:", "f3:", "FOOTER"}},
		"wider":     {20, 120, []string{"$ command", "HEADER", "f0: ab", "f1:", "f2:", "f3:", "FOOTER"}},
		"no header": {7, 80, []string{"f0: ab", "f1:", "f2:", "f3:", "FOOTER"}},
		"scrolls":   {6, 80, []string{"f0: ab", "f1:", "f2:", "FOOTER"}},
		"narrower":  {20, 8, []string{"HEADER", "f0: ab", "f1:", "f2:", "f3:", "FOOTER"}},
	} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 20, 80, "$ command")
		f := numbered(4).WithHeader("HEADER").WithFooter("FOOTER")
		time.AfterFunc(50*time.Millisecond, func() { l.resize(c.rows, c.cols, resizeStyle{reflow: true}) })
		var got []string
		time.AfterFunc(50*time.Millisecond+2*resizePoll, func() {
			l.mu.Lock()
			got = nonBlank(l.update().rows)
			l.mu.Unlock()
			tt.keyboard.WriteString("\x03")
		})
		if _, err := tt.form(f, "ab"); !errors.Is(err, ErrInterrupt) {
			t.Fatal(err)
		}
		wantRows(t, name, got, c.want...)
	}
}

func TestResizeStandaloneInputs(t *testing.T) {
	t.Parallel()
	for name, read := range map[string]func(*testTerm, *screen) (any, error){
		"text": func(tt *testTerm, scr *screen) (any, error) {
			return New(20).WithPrompt("P: ").WithInput(tt.tty).WithOutput(scr).Read()
		},
		"numeric": func(tt *testTerm, scr *screen) (any, error) {
			return NewNumeric(20, 0).WithPrompt("P: ").WithInput(tt.tty).WithOutput(scr).Read()
		},
	} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 10, 80)
		time.AfterFunc(50*time.Millisecond, func() { l.resize(10, 15, resizeStyle{}) })
		time.AfterFunc(100*time.Millisecond, func() { tt.keyboard.WriteString("34\r") })
		scr := newScreen()
		got, err := tt.run(scr, func() (any, error) { return read(tt, scr) }, "12")
		if err != nil || got != "1234" {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
		l.mu.Lock()
		if rows := nonBlank(l.update().rows); len(rows) != 1 || !strings.HasPrefix(rows[0], "P: ") {
			t.Errorf("%s: screen %q", name, rows)
		}
		l.mu.Unlock()
	}
}

// TestRandomResizes resizes random forms between key presses and compares the
// screen with a model.
func TestRandomResizes(t *testing.T) {
	t.Parallel()
	for seed := int64(0); seed < 80; seed++ {
		seed := seed
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(seed))
			tt := newTestTerm(t)
			style := resizeStyle{reflow: rng.Intn(2) == 0, pull: rng.Intn(2) == 0}
			size := func() (rows, cols int) { return 10 + rng.Intn(25), 20 + rng.Intn(80) }
			rows, cols := size()
			l := newLiveScreen(tt, rows, cols)

			f := NewForm()
			texts := randomEntries(rng, f)
			multi := rng.Intn(2) == 0
			header := []string{"H1", "H2"}
			below := []string{"F1", "STATUS"}
			mf := NewMultiForm().WithHeader("H1").WithFooter("F1").
				AddPage((&Page{key: "p", form: f}).WithPageHeader("H2"))
			if multi {
				mf.SetStatus("STATUS", 0)
			} else {
				f.WithHeader("H1\nH2").WithFooter("F1").SetStatus("STATUS", 0)
			}

			active := f.firstActive()
			const steps = 12
			step := 0
			check := func() error {
				l.mu.Lock()
				defer l.mu.Unlock()
				v := l.update()
				if t.Failed() {
					return ErrInterrupt
				}
				checkView(t, v, f, active, texts, below)
				above := nonBlank(v.rows[:v.row-f.view.row(active)])
				if !style.pull && len(above) > 0 && strings.HasPrefix(above[0], "f") {
					t.Fatalf("leftovers above the form: %q", above)
				}
				if n := len(above); n >= 2 && !reflect.DeepEqual(above[n-2:], header) {
					t.Fatalf("header: %q", above)
				}
				if step++; step == steps {
					return ErrInterrupt
				}
				// Continue once the form is waiting for the next key.
				rows, cols := size()
				keys := snapKey
				switch rng.Intn(4) {
				case 0:
					keys = "\t" + keys
					active = f.nextActive(active)
				case 1:
					keys = shiftTab + keys
					active = f.prevActive(active)
				case 2:
					keys = "x" + keys
					texts[active] = typeX(texts[active])
				}
				time.AfterFunc(10*time.Millisecond, func() {
					l.resize(rows, cols, style)
					tt.keyboard.WriteString(keys)
				})
				return nil
			}
			var err error
			if multi {
				mf.OnCtrl('T', func(map[string]map[string]string) error { return check() })
				_, err = tt.multiForm(mf, snapKey)
			} else {
				f.OnCtrl('T', func(map[string]string) error { return check() })
				_, err = tt.form(f, snapKey)
			}
			if !errors.Is(err, ErrInterrupt) || step != steps {
				t.Fatalf("stopped at step %d: %v", step, err)
			}
		})
	}
}
