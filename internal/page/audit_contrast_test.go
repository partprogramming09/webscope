package page

import (
	"strings"
	"testing"
)

func TestAuditContrastSeesTranslucentTextAndSaysWhatItCouldNotMeasure(t *testing.T) {
	const box = `background:#fff;color:#222;font-size:16px`
	fixtures := []string{
		`<div id=c0 style="` + box + `"><p id=glass style="color:rgba(0,0,0,.2)">Glass text</p></div>`,
		`<div id=c1 style="` + box + `"><div style="opacity:.6"><p id=dim style="color:#999">Dim text</p></div></div>`,
		`<div id=c2 style="` + box + `"><p id=ok style="color:oklch(0.95 0 0)">Modern color</p></div>`,
		`<div id=c3 style="` + box + `"><button id=grad style="background:linear-gradient(#eee,#fff);color:#eee">Pay now</button></div>`,
		`<div id=c4 style="` + box + `">` + strings.Repeat(`<i>word</i> `, 450) + `<p id=last style="color:#fafafa">Last one</p></div>`,
		// healthy: dark enough, disabled, hidden by its parent, and dark text on a translucent layer over white
		`<div id=c5 style="` + box + `"><p style="color:rgba(0,0,0,.6)">Soft text</p><button disabled style="color:#eee;background:#fff">Off</button><div style="opacity:0"><p style="color:#fff">Tooltip</p></div><div style="background:rgba(0,0,0,.05)"><p>Tinted</p></div></div>`,
		// white on a translucent dark layer: readable once the layer is counted
		`<div id=c6 style="` + box + `"><div style="background:rgba(0,0,0,.8)"><p style="color:#fff">On dark glass</p></div></div>`,
		`<div id=c7 style="` + box + `"><p id=g1 style="color:#999">Grey one</p><p id=g2 style="color:#999">Grey two</p><p style="color:#8a8a8a;font-size:30px">Large title</p></div>`,
		// opacity fades a box together with its text: both are seen over what lies behind
		`<div id=c8 style="background:#000;font-size:16px"><div style="opacity:.5;background:#fff"><p style="color:#000">Faded card</p></div></div>`,
		// a solid card over a picture is measured
		`<div id=c9 style="background:linear-gradient(#000,#fff);font-size:16px"><div style="background:#fff"><p style="color:#222">Card</p></div></div>`,
	}
	out, _ := runSteps(t, func(load string) []string {
		steps := []string{load}
		for i, f := range fixtures {
			sel := "#c" + string(rune('0'+i))
			steps = append(steps, fixtureStep(f), "window.__ws.audit({selector:'"+sel+"'})", "window.__ws.audit({selector:'"+sel+"',wcag:true})")
		}
		return steps
	}, nil)
	plain := func(i int) string { return out[2+3*i] }
	wcag := func(i int) string { return out[3+3*i] }
	for i, id := range map[int]string{0: "#glass", 1: "#dim", 2: "#ok", 4: "#last"} {
		if !strings.Contains(plain(i), "low contrast (1): ") || !strings.Contains(plain(i), id) {
			t.Errorf("case %d: %s is unreadable: %s", i, id, plain(i))
		}
	}
	if !strings.Contains(plain(3), "not measured: contrast of 1 text over an image or gradient") {
		t.Errorf("a gradient is not a pass: %s", plain(3))
	}
	for _, i := range []int{5, 6, 7, 8, 9} {
		if !strings.HasPrefix(plain(i), "No findings") || strings.Contains(plain(i), "not measured") {
			t.Errorf("case %d is healthy: %s", i, plain(i))
		}
	}
	for _, i := range []int{5, 6, 8, 9} {
		if strings.Contains(wcag(i), "under WCAG AA") {
			t.Errorf("case %d passes AA: %s", i, wcag(i))
		}
	}
	if !strings.Contains(wcag(7), `under WCAG AA (1): <p#g1> "Grey one" ×2 (2.8:1, needs 4.5)`) {
		t.Errorf("one line for each pair of colors, large text by its own limit: %s", wcag(7))
	}
}
