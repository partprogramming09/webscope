package page

import (
	"strings"
	"testing"
	"time"
)

// TestFindReadsThePlainTextWhenNoControlMatches runs in a real Chrome: a text that is on the screen is never answered with «no text matches», and an
// answer that already had a field or a button does not grow.
func TestFindReadsThePlainTextWhenNoControlMatches(t *testing.T) {
	app, mu, html_ := fixtureApp(t)
	p := testPage(t, app.URL)
	load, err := askPage(t, p, "load", nil)
	if err != nil {
		t.Fatal(err)
	}
	build := "(()=>{document.body.insertAdjacentHTML('beforeend',`<table><tbody><tr><td id=e1>No hay registros zq</td></tr><tr><td>No hay registros zq</td></tr></tbody></table>" +
		"<p>Quedan <b>tres</b> cupos zq</p><p style='display:none'>oculto zq</p><p style='visibility:hidden'>invisible zq</p><p>${'x '.repeat(100)}aguja zq${' y'.repeat(100)}</p><p>Guardar solo de noche</p>`);return 'built'})()"
	steps := []string{load, build}
	for _, a := range []map[string]any{{"regex": "^no hay"}, {"text": "quedan tres cupos"}, {"text": "oculto zq"}, {"text": "invisible zq"}, {"text": "aguja"}, {"text": "guardar"}, {"text": "zq", "max": 1}} {
		sn, err := snippet("find", a)
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, sn)
	}
	out := runSnippets(t, p, app, mu, html_, steps)[2:]
	if out[0] != "[plain text] No hay registros zq" {
		t.Errorf("a cell with the empty message is found, once: %q", out[0])
	}
	if out[1] != "[plain text] Quedan tres cupos zq" {
		t.Errorf("a text with a part in bold is one text: %q", out[1])
	}
	for i, o := range out[2:4] {
		if !strings.HasPrefix(o, "No field, button or text matches") {
			t.Errorf("a hidden text (%d) is not on the screen: %q", i, o)
		}
	}
	if !strings.Contains(out[4], "aguja zq") || len(out[4]) > 160 {
		t.Errorf("a long text shows the part that matches, cut: %q", out[4])
	}
	if !strings.Contains(out[5], "[button] Guardar") || strings.Contains(out[5], "plain text") {
		t.Errorf("with a button that matches, the answer is the same as before: %q", out[5])
	}
	if !strings.Contains(out[6], "2 more matches not shown") {
		t.Errorf("max also cuts the plain text: %q", out[6])
	}
}

// TestFindInAVeryLongPageStaysQuick: 20,000 cells that match, in a real Chrome; javascript_tool gives about 45 s and an agent asks this often. The Chrome
// of the tests has a simulated clock, so the time is the one of this process, with the same page and no find as the base.
func TestFindInAVeryLongPageStaysQuick(t *testing.T) {
	app, mu, html_ := fixtureApp(t)
	p := testPage(t, app.URL)
	load, err := askPage(t, p, "load", nil)
	if err != nil {
		t.Fatal(err)
	}
	build := "(()=>{document.body.insertAdjacentHTML('beforeend','<table>'+'<tr><td>celda zq</td><td>otra zq</td></tr>'.repeat(10000)+'</table>');return 'built'})()"
	timed := func(last string) (string, time.Duration) {
		start := time.Now()
		return runSnippets(t, p, app, mu, html_, []string{load, build, last})[2], time.Since(start)
	}
	_, base := timed("'nothing'")
	out, took := timed("await window.__ws.find({text:'zq'})")
	t.Logf("find in 20,000 cells: %v over a base of %v", (took - base).Round(time.Millisecond), base.Round(time.Millisecond))
	if out != "[plain text] celda zq\n[plain text] otra zq" || took-base > 10*time.Second {
		t.Errorf("%v: %q", took-base, out)
	}
}
