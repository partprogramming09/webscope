package page

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// Editors that take a paste each in their own way: one keeps all, one drops the look, one rewrites the markup without losing anything, one shows the
// code, one leaves the paste to the browser, one gives way to another view and one is read-only.
const pastePage = `<!doctype html><meta charset=utf-8><title>Paste</title>
<div id=keeps class=ed contenteditable=true></div><div id=strips class=ed contenteditable=true></div><div id=rewrites class=ed contenteditable=true></div>
<div id=native contenteditable=true>old</div><div id=leaves class=ed contenteditable=true></div><div id=deaf contenteditable=true>same</div><input id=plain>
<pre id=out></pre><script type=application/json id=steps>{{STEPS}}</script>
<script>
const how={keeps:h=>h,strips:h=>h.replace(/ (style|bgcolor)="[^"]*"/g,''),leaves:h=>h,
 rewrites:h=>h.replace(/<p style="color:([^"]*)">(.*?)<\/p>/g,'<p><span style="color: $1;"><strong>$2</strong></span></p>').replace(/ bgcolor="[^"]*"/g,'')}
for(const e of document.querySelectorAll('.ed'))e.addEventListener('paste',v=>{v.preventDefault();const h=v.clipboardData.getData('text/html');
 if(h)e.innerHTML=how[e.id](h);else e.textContent=v.clipboardData.getData('text/plain');if(e.id==='leaves')e.remove()})
deaf.addEventListener('paste',v=>v.preventDefault())
const pend=[],_ap=document.head.appendChild.bind(document.head);document.head.appendChild=e=>{if(e.tagName==='SCRIPT')pend.push(new Promise(r=>{e.addEventListener('load',r);e.addEventListener('error',r)}));return _ap(e)}
const steps=JSON.parse(document.getElementById('steps').textContent),res_=[]
const sleep=ms=>new Promise(r=>setTimeout(r,ms))
;(async()=>{for(const s of steps){try{res_.push(String(await (0,eval)("(async()=>("+s+"))()")))}catch(e){res_.push('THROW '+e)}await Promise.all(pend.splice(0));await sleep(100)}out.textContent=JSON.stringify(res_)})()
</script>`

// TestPasteSaysWhatAnEditorDrops runs in a real Chrome.
func TestPasteSaysWhatAnEditorDrops(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want []string
		not  []string
	}{
		{"keeps all", map[string]any{"field": "keeps"}, []string{"Nothing lost", "Kept: tables 2", "variables 1", "Nothing was saved"}, []string{"Lost:", "Fewer"}},
		{"drops the look", map[string]any{"field": "strips"}, []string{"Lost: backgrounds 2→0", "spacing 2→0", "borders 2→0", "colors 1→0", "Kept: tables 2"}, []string{"Nothing lost"}},
		{"same look, other markup", map[string]any{"field": "rewrites"}, []string{"Nothing lost"}, []string{"Lost:", "Fewer"}},
		{"code shown as text", map[string]any{"field": "keeps", "as": "code"}, []string{"as code (plain text)", "Shown as text"}, []string{"Lost:"}},
		{"a sentence is no code", map[string]any{"field": "keeps", "html": "weight &lt; 20 kg", "as": "code"}, []string{"Nothing lost"}, []string{"Shown as text"}},
		{"an article about HTML", map[string]any{"field": "keeps", "html": "<p>use &lt;table&gt; here</p>"}, []string{"Nothing lost"}, []string{"Shown as text"}},
		{"left to the browser", map[string]any{"field": "native", "html": "<p><a href=\"https://example.com/\">x</a></p>"}, []string{"by command", "Nothing lost", "links 1"}, []string{"Lost:"}},
		{"another view takes its place", map[string]any{"field": "leaves"}, []string{"left the screen"}, []string{"Lost:"}},
		{"several editors", nil, []string{"Failed: ", "editors on the screen"}, nil},
		{"a plain field", map[string]any{"field": "plain"}, []string{"Failed: ", "use fill"}, nil},
		{"unknown", map[string]any{"field": "nope"}, []string{"Failed: no field answers"}, nil},
		{"refuses the paste", map[string]any{"field": "deaf"}, []string{"Failed: ", "did not change"}, nil},
	}
	var mu sync.Mutex
	var body string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		io.WriteString(w, body)
	}))
	defer app.Close()
	p := testPage(t, app.URL)
	load, err := askPage(t, p, "load", nil)
	if err != nil {
		t.Fatal(err)
	}
	steps := []string{load}
	for _, c := range cases {
		s, err := snippet("paste", c.args)
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, s)
	}
	raw, _ := json.Marshal(steps)
	mu.Lock()
	body = strings.Replace(pastePage, "{{STEPS}}", string(raw), 1)
	mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	flags := []string{"--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--user-data-dir=" + t.TempDir(), "--virtual-time-budget=60000", "--dump-dom"}
	if os.Getenv("CI") != "" {
		flags = append(flags, "--no-sandbox")
	}
	dom, err := exec.CommandContext(ctx, chromePath(t), append(flags, app.URL+"/")...).Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := regexp.MustCompile(`(?s)<pre id="out">(.*?)</pre>`).FindSubmatch(dom)
	if m == nil {
		t.Fatalf("the page did not finish its steps; DOM tail: %.600s", dom[max(0, len(dom)-600):])
	}
	var out []string
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &out); err != nil || len(out) != len(steps) {
		t.Fatalf("results %q: %v", m[1], err)
	}
	for i, c := range cases {
		for _, w := range c.want {
			if !strings.Contains(out[i+1], w) {
				t.Errorf("%s: want %q in %q", c.name, w, out[i+1])
			}
		}
		for _, n := range c.not {
			if strings.Contains(out[i+1], n) {
				t.Errorf("%s: %q must not be in %q", c.name, n, out[i+1])
			}
		}
	}
}
