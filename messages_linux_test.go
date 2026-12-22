package ginput

import (
	"reflect"
	"testing"
)

func TestMessagesOnScreen(t *testing.T) {
	t.Parallel()
	m := Messages{Required: "Obligatori", Yes: "Sí", No: "Mai"}
	want := []string{"N:", "B: < Mai >", "Obligatori"}
	for _, multi := range []bool{false, true} {
		tt := newTestTerm(t)
		l := newLiveScreen(tt, 10, 80)
		f := NewForm().Add("n", New(5).WithPrompt("N: ")).AddBool("b", NewBool().WithPrompt("B: ")).WithRules("n", Required())
		finish := tt.start(func(scr *screen) (any, error) {
			if !multi {
				return f.WithMessages(m).WithInput(tt.tty).WithOutput(scr).Read()
			}
			mf := NewMultiForm().AddPage(&Page{key: "p", form: f}).WithMessages(m)
			mf.WithInput(tt.tty).WithOutput(scr)
			all, err := mf.Read()
			return all["p"], err
		})
		tt.send("\t\r")
		l.waitRows("rejected", want...)
		tt.send("x\ts\r") // the first letter of the translated label
		got, err := finish()
		if want := map[string]string{"n": "x", "b": "true"}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("multi %v: got %v, %v", multi, got, err)
		}
		l.waitRows("final", "N: x", "B: Sí")
	}
}
