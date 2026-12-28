package page

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditFindsBrokenMediaStuckLoaderLowContrastAndTextOverlap(t *testing.T) {
	const brokenImg = `<div id=v1><img id=badimg src="http://127.0.0.1:1/missing.png" alt="Logo" width="40" height="40"></div>`
	const emptySVG = `<div id=v2><svg id=badsvg width="24" height="24"></svg></div>`
	const stuckLoader = `<div id=v3><div id=spin class="v-progress-circular" role="progressbar" style="width:32px;height:32px"></div></div>`
	const lowContrast = `<div id=v4 style="background:#ffffff"><p id=faint style="color:#f4f4f4;font-size:16px">Invisible text</p></div>`
	const textOverlap = `<div id=v5 style="position:relative;width:200px;height:40px"><p id=t1 style="position:absolute;top:0;left:0;margin:0;width:120px;height:24px">First line</p><p id=t2 style="position:absolute;top:4px;left:10px;margin:0;width:120px;height:24px">Second line</p></div>`
	// Healthy counterparts that must NOT be flagged:
	const okImgData = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"
	const healthy = `<div id=vok style="background:#ffffff">
<img id=goodimg src="` + okImgData + `" alt="Pixel" width="16" height="16">
<svg id=goodsvg width="24" height="24"><path d="M0 0h24v24H0z"/></svg>
<div role="progressbar" aria-valuenow="100" aria-valuemax="100" style="width:100px;height:8px"></div>
<p style="color:#222222;margin:0 0 8px 0">Readable text</p>
<p style="color:#444444;margin:0">Second readable line</p>
</div>`

	out, _ := runSteps(t, func(load string) []string {
		a := func(sel string) string { return "window.__ws.audit({selector:'" + sel + "'})" }
		return []string{
			load,
			fixtureStep(brokenImg), "(new Promise(r=>setTimeout(()=>r('ok'),400)))", a("#v1"),
			fixtureStep(emptySVG), a("#v2"),
			fixtureStep(stuckLoader), a("#v3"),
			fixtureStep(lowContrast), a("#v4"),
			fixtureStep(textOverlap), a("#v5"),
			fixtureStep(healthy), "(new Promise(r=>setTimeout(()=>r('ok'),200)))", a("#vok"),
		}
	}, nil)

	cImg, cSvg, cLoad, cCon, cOv, cOk := out[3], out[5], out[7], out[9], out[11], out[14]
	if !strings.Contains(cImg, "broken img") || !strings.Contains(cImg, "#badimg") {
		t.Errorf("broken img not reported: %s", cImg)
	}
	if !strings.Contains(cSvg, "empty svg") || !strings.Contains(cSvg, "#badsvg") {
		t.Errorf("empty svg not reported: %s", cSvg)
	}
	if !strings.Contains(cLoad, "stuck loader") || !strings.Contains(cLoad, "#spin") {
		t.Errorf("stuck loader not reported: %s", cLoad)
	}
	if !strings.Contains(cCon, "low contrast") || !strings.Contains(cCon, "#faint") {
		t.Errorf("low contrast not reported: %s", cCon)
	}
	if !strings.Contains(cOv, "text overlap") || !strings.Contains(cOv, "#t1") {
		t.Errorf("text overlap not reported: %s", cOv)
	}
	if !strings.Contains(cOk, "No findings") {
		t.Errorf("healthy media, progressbar and text must report No findings: %s", cOk)
	}
}

// A floating label is drawn twice and one of the two is hidden: nothing overlaps for the eye.
func TestAuditIgnoresHiddenTextAndHiddenLoaders(t *testing.T) {
	const field = `<div id=f1 style="position:relative;width:200px;height:40px;background:#fff"><label id=lab style="position:absolute;top:0;left:0;width:60px;height:20px;visibility:hidden">Estado</label><span id=val style="position:absolute;top:0;left:0;width:60px;height:20px">Activo</span></div>`
	const faint = `<div id=f2 style="background:#fff"><p style="color:#f4f4f4;visibility:hidden">Hidden text</p></div>`
	const loader = `<div id=f3><div role="progressbar" style="width:32px;height:32px;visibility:hidden"></div><div role="progressbar" style="width:200px;height:0"></div></div>`
	const seen = `<div id=f4 style="visibility:hidden"><div style="position:relative;width:200px;height:40px;visibility:visible"><p id=s1 style="position:absolute;top:0;left:0;margin:0;width:120px;height:24px">One</p><p id=s2 style="position:absolute;top:2px;left:4px;margin:0;width:120px;height:24px">Two</p></div></div>`
	out, _ := runSteps(t, func(load string) []string {
		steps := []string{load}
		for i, html := range []string{field, faint, loader, seen} {
			steps = append(steps, fixtureStep(html), "window.__ws.audit({selector:'#f"+string(rune('1'+i))+"'})")
		}
		return steps
	}, nil)
	for i, bad := range map[int]string{2: "text overlap", 4: "low contrast", 6: "stuck loader"} {
		if strings.Contains(out[i], bad+" (") {
			t.Errorf("hidden content reported as %s: %s", bad, out[i])
		}
	}
	if !strings.Contains(out[8], "text overlap (") {
		t.Errorf("visible text inside a hidden box still overlaps: %s", out[8])
	}
}

func TestHealthSummarizesCleanAndBrokenScreenInOneCall(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "laravel.log")
	if err := os.WriteFile(logFile, []byte("[2026-12-27] ERROR: SQLSTATE[22001] Data too long for column 'notes'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WEBSCOPE_LOG", logFile)
	out, _ := runSteps(t, func(load string) []string {
		return []string{
			load,
			"window.__ws.health({})",
			"(console.error('boom on render'), 'ok')",
			"fetch('/api/boom').then(()=>'ok')",
			fixtureStep(`<div id=hbad><svg id=esvg width="20" height="20"></svg></div>`),
			"(new Promise(r=>setTimeout(()=>r('ok'),200)))",
			"window.__ws.health({selector:'#hbad'})",
		}
	}, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/api/boom" {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("internal error"))
			return true
		}
		return false
	})

	clean, broken := out[1], out[6]
	if !strings.Contains(clean, "Healthy:") {
		t.Errorf("clean screen must say Healthy:, got: %s", clean)
	}
	for _, want := range []string{"Console errors (1)", "boom on render", "500", "/api/boom", "SQLSTATE[22001]", "empty svg"} {
		if !strings.Contains(broken, want) {
			t.Errorf("broken screen health lacks %q:\n%s", want, broken)
		}
	}
}
