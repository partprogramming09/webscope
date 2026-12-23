package page

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTimingNamesRepeatsAndSlowRequests(t *testing.T) {
	// reqs is n requests, gap ms apart
	reqs := func(n int, gap int64, m, u, body string) (out []Capture) {
		for i := range n {
			addr := u
			if strings.Contains(u, "%d") {
				addr = fmt.Sprintf(u, i+1)
			}
			out = append(out, Capture{M: m, U: "http://h" + addr, S: 200, Req: body, A: 1_000_000 + int64(i)*gap, D: 30})
		}
		return
	}
	for name, tc := range map[string]struct {
		caps []Capture
		want string
	}{
		"three equal reads at once":     {reqs(3, 50, "GET", "/api/taxes?token=s3", ""), "Repeated within 1 s, same address and body: GET /api/taxes ×3"},
		"a save sent twice":             {reqs(2, 120, "POST", "/api/quotes", `{"a":1}`), "Repeated within 1 s, same address and body: POST /api/quotes ×2"},
		"one request per row":           {reqs(6, 20, "GET", "/api/clients/%d", ""), "Same address with another id within 1 s (one request per row?): GET /api/clients/{} ×6"},
		"a slow one":                    {[]Capture{{M: "GET", U: "/api/r?x=1", S: 200, A: 1, D: 3120}}, "Slow (2 s or more): GET /api/r 3120 ms"},
		"two equal reads":               {reqs(2, 10, "GET", "/api/taxes", ""), ""},
		"a poll every two seconds":      {reqs(20, 2000, "GET", "/api/unread", ""), ""},
		"a save repeated a minute on":   {reqs(2, 60000, "POST", "/api/quotes", `{"a":1}`), ""},
		"pages of a list":               {reqs(6, 20, "GET", "/api/list?page=%d", ""), ""},
		"two uploads, bodies unread":    {reqs(2, 50, "POST", "/api/files", "[FormData]"), ""},
		"four widgets of a dashboard":   {reqs(4, 5, "GET", "/api/widgets/%d", ""), ""},
		"no start time (older helper)":  {[]Capture{{M: "POST", U: "/a"}, {M: "POST", U: "/a"}}, ""},
		"two saves with another body":   {append(reqs(1, 0, "POST", "/a", `{"n":1}`), reqs(1, 0, "POST", "/a", `{"n":2}`)...), ""},
		"just under the slow threshold": {[]Capture{{M: "GET", U: "/a", D: 1999}}, ""},
	} {
		if got := timing(tc.caps); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
	var many []Capture
	for i := range 5 {
		many = append(many, reqs(3, 1, "GET", fmt.Sprintf("/api/x%d", i), "")...)
	}
	if got := timing(many); !strings.HasSuffix(got, "GET /api/x2 ×3 | … 2 more") {
		t.Errorf("a long list is cut and says so: %q", got)
	}
}

// A double click in a real Chrome: a button that lets both through, and the ways an app stops the second one.
func TestDoubleClickSaysWhatTheSecondClickDid(t *testing.T) {
	cases := []struct {
		name, html string
		want, not  string
	}{
		{"unprotected", `<button id=g onclick="` + `fetch('/api/save',{method:'POST',body:'{&quot;a&quot;:1}'})` + `">Save</button>`, "Sent twice by the double click: POST /api/save ×2 (same body)", "did not reach"},
		{"form data", `<button id=g onclick="fetch('/api/save',{method:'POST',body:new FormData()})">Save</button>`, "POST /api/save ×2 (body not compared)", "same body"},
		{"disables itself", `<button id=g onclick="this.disabled=true;fetch('/api/save',{method:'POST',body:'1'})">Save</button>`, "did not reach it: the button was disabled", "Sent twice"},
		{"removes itself", `<button id=g onclick="this.remove();fetch('/api/save',{method:'POST',body:'1'})">Save</button>`, "did not reach it: the button was gone", "Sent twice"},
		{"covers itself", `<button id=g style="position:fixed;left:0;top:0;width:99px;height:30px" onclick="this.insertAdjacentHTML('afterend','<div id=veil style=&quot;position:fixed;inset:0;z-index:99&quot;></div>');fetch('/api/save',{method:'POST',body:'1'})">Save</button>`, "covered by <div#veil>", "Sent twice"},
		{"a guard in the handler", `<button id=g onclick="if(!window.busy){window.busy=1;fetch('/api/save',{method:'POST',body:'1'})}">Save</button>`, "Clicked again", "Sent twice"},
		{"only reads", `<button id=g onclick="fetch('/api/list')">Reload</button>`, "Clicked again", "Sent twice"},
	}
	out, p := runSteps(t, func(load string) []string {
		steps := []string{load}
		for _, c := range cases {
			steps = append(steps,
				"(document.body.insertAdjacentHTML('beforeend',"+jsString("<div class=fx>"+c.html+"</div>")+"),'ok')",
				"window.__ws.click({selector:'#g',times:2})",
				"(document.querySelectorAll('.fx').forEach(n=>n.remove()),'ok')")
		}
		return append(steps,
			"window.__ws.click({text:'x',times:3})",
			// the safe way to try it: nothing reaches the app, and a delay gives the button the time a real server takes
			"window.__ws.simulate({match:'/api/never',status:500,times:2,delay:400})",
			"(document.body.insertAdjacentHTML('beforeend','<div class=fx><button id=g onclick=\"this.disabled=true;fetch(`/api/never`,{method:`POST`,body:`1`}).then(()=>this.disabled=false)\">Save</button></div>'),'ok')",
			"window.__ws.click({selector:'#g',times:2})",
			"(async()=>{const x=new XMLHttpRequest();x.open('POST','/api/never');await new Promise(r=>{x.onloadend=r;x.send('1')});return 'xhr '+x.status})()",
			"window.__ws.simulate({match:'/a',status:500,delay:20000})")
	}, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/api/never" {
			t.Error("a simulated request reached the app")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			io.WriteString(w, "{}")
			return true
		}
		return false
	})
	for i, c := range cases {
		got := out[2+3*i]
		if !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("%s: want %q, not %q: %q", c.name, c.want, c.not, got)
		}
	}
	rest := out[1+3*len(cases):]
	for i, want := range []string{"Failed: click times is 1 or 2", "after 400 ms", "ok", "the button was disabled", "xhr 500", "Failed: simulate delay"} {
		if !strings.Contains(rest[i], want) {
			t.Errorf("step %d: want %q: %q", i, want, rest[i])
		}
	}
	if all, _ := askPage(t, p, "payloads", nil); !strings.Contains(all, "Repeated within 1 s, same address and body: ") || !strings.Contains(all, "POST /api/save ×") {
		t.Errorf("payloads names the double send: %q", all)
	}
}

// The clock of the headless Chrome is virtual, so how long a simulated XMLHttpRequest takes is measured at the listener.
func TestTheListenerDelaysASimulatedAnswer(t *testing.T) {
	p := testPage(t, appOrigin)
	srv := httptest.NewServer(p.handler())
	defer srv.Close()
	for delay, atLeast := range map[string]time.Duration{"150": 150 * time.Millisecond, "": 0, "x": 0, "-5": 0} {
		start := time.Now()
		res, err := http.Get(srv.URL + "/sim?t=" + p.token + "&status=500&delay=" + delay)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if took := time.Since(start); res.StatusCode != 500 || took < atLeast || atLeast == 0 && took > 120*time.Millisecond {
			t.Errorf("delay %q: %d after %v", delay, res.StatusCode, took)
		}
	}
}
