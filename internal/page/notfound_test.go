package page

import (
	"net/http"
	"strings"
	"testing"
)

// An app that cannot load its settings sends every address to its not-found page: the address is right and the advice must not be to change it (real Chrome).

// fakeRouter owns /crm/quotes and /orders/:id, and sends the rest to the catch-all; path is where the app is now.
func fakeRouter(path string) string {
	return `(document.body.insertAdjacentHTML('beforeend','<div id="app"></div>'),window.__cur={value:{path:'` + path + `',fullPath:'` + path + `?token=SECRET9'}},
document.getElementById('app').__vue_app__={config:{globalProperties:{$router:{
resolve:p=>{const c=p.split('?')[0];return {fullPath:p,matched:[{path:/^\/crm\/quotes$/.test(c)?c:/^\/orders\/\d+$/.test(c)?'/orders/:id':c==='/not-found'?c:/^\/files\//.test(c)?'/files/:rest(.*)':'/:pathMatch(.*)*'}]}},
push:p=>{window.__cur.value={path:p,fullPath:p};return Promise.resolve()},getRoutes:()=>[],currentRoute:window.__cur}}}},'ok')`
}

const (
	drawNotFound = `(document.title='App',document.body.insertAdjacentHTML('beforeend','<h1>Page not found</h1>'),'ok')`
	deadFetch    = `fetch(location.protocol+'//'+location.hostname+':1/api/settings?key=SECRET9').catch(()=>0).then(()=>'ok')`
	deadXHR      = `new Promise(r=>{const x=new XMLHttpRequest();x.open('GET',location.protocol+'//'+location.hostname+':1/api/settings');x.onloadend=()=>r('ok');x.send()})`
	get          = `fetch('/api/x').then(r=>r.text()).then(()=>new Promise(r=>setTimeout(()=>r('ok'),50)))`
	oldAdvice    = "do not type the address by hand"
)

func TestStateOnANotFoundPageSaysWhetherTheAddressIsTheProblem(t *testing.T) {
	cases := []struct {
		name   string
		steps  []string
		status int
		want   []string
		not    []string
	}{
		{"a route of the app, nothing seen to fail", []string{fakeRouter("/crm/quotes"), drawNotFound}, 200,
			[]string{"«/crm/quotes» is a route of this app", "page(open", "page(payloads)"}, []string{oldAdvice, "SECRET9"}},
		{"a route with a parameter", []string{fakeRouter("/orders/9"), drawNotFound}, 200,
			[]string{"«/orders/9» is a route of this app", "record"}, []string{oldAdvice}},
		{"a dead API, fetch", []string{fakeRouter("/crm/quotes"), deadFetch, drawNotFound}, 200,
			[]string{"GET /api/settings 0 (no answer)", ":1"}, []string{oldAdvice, "SECRET9"}},
		{"a dead API, XMLHttpRequest", []string{fakeRouter("/crm/quotes"), deadXHR, drawNotFound}, 200,
			[]string{"GET /api/settings 0 (no answer)"}, []string{oldAdvice}},
		{"a dead API, no Vue Router", []string{deadFetch, drawNotFound}, 200,
			[]string{"GET /api/settings 0 (no answer)"}, []string{oldAdvice}},
		{"a 5xx", []string{fakeRouter("/crm/quotes"), get, drawNotFound}, 502,
			[]string{"GET /api/x 502"}, []string{oldAdvice}},
		{"a real 404: no route owns it", []string{fakeRouter("/nope"), drawNotFound}, 200,
			[]string{oldAdvice}, []string{"is a route"}},
		{"a real 404 with the API down too", []string{fakeRouter("/nope"), deadFetch, drawNotFound}, 200,
			[]string{oldAdvice}, []string{"is a route", "no answer"}},
		{"no router and no failure", []string{get, drawNotFound}, 200,
			[]string{oldAdvice}, []string{"no answer"}},
		{"the app's own not-found route", []string{fakeRouter("/not-found"), drawNotFound}, 200,
			[]string{oldAdvice}, []string{"is a route"}},
		{"a route that takes anything proves nothing", []string{fakeRouter("/files/a/b"), drawNotFound}, 200,
			[]string{oldAdvice}, []string{"is a route"}},
		{"the API came back", []string{`(window.__ws.simulate({match:'/api/y',status:500}),fetch('/api/y').then(()=>'ok'))`, get, drawNotFound}, 200,
			[]string{oldAdvice}, []string{"500"}},
		{"another site is blocked, as an ad blocker does", []string{`fetch('http://tracker.invalid/collect').catch(()=>0).then(()=>'ok')`, drawNotFound}, 200,
			[]string{oldAdvice}, []string{"tracker", "no answer"}},
		{"the app cancelled its own fetch", []string{`(()=>{const c=new AbortController();const p=fetch('/api/x',{signal:c.signal}).catch(()=>'ok');c.abort();return p})()`, drawNotFound}, 200,
			[]string{oldAdvice}, []string{"no answer"}},
		{"the app cancelled its own XMLHttpRequest", []string{`new Promise(r=>{const x=new XMLHttpRequest();x.open('GET','/api/x');x.onloadend=()=>r('ok');x.send();x.abort()})`, drawNotFound}, 200,
			[]string{oldAdvice}, []string{"no answer"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := stateAfter(t, c.steps, c.status)
			if !strings.HasPrefix(got, "Looks like a 404") {
				t.Fatalf("the page still says not found: %q", got)
			}
			first := strings.SplitN(got, "\n", 2)[0]
			if !strings.Contains(first, "Next: ") {
				t.Errorf("no next step: %q", first)
			}
			for _, w := range c.want {
				if !strings.Contains(first, w) {
					t.Errorf("want %q in %q", w, first)
				}
			}
			for _, n := range c.not {
				if strings.Contains(first, n) {
					t.Errorf("must not say %q: %q", n, first)
				}
			}
		})
	}
}

func TestStateOfANormalScreenWithADeadAPIIsNotCalledA404(t *testing.T) {
	if got := stateAfter(t, []string{fakeRouter("/crm/quotes"), deadFetch}, 200); strings.Contains(got, "404") {
		t.Errorf("nothing on the screen says not found: %q", got)
	}
}

func TestOpenSaysWhenItEndsOnTheNotFoundPage(t *testing.T) {
	out, _ := runSteps(t, func(load string) []string {
		return []string{load, fakeRouter("/"), "window.__ws.open({path:'/crm/quotes'})", deadFetch, drawNotFound, "window.__ws.open({path:'/crm/quotes'})"}
	}, nil)
	if out[2] != "opened /crm/quotes" {
		t.Errorf("a screen that opens is told as before: %q", out[2])
	}
	if !strings.HasPrefix(out[5], "opened /crm/quotes, but ") || !strings.Contains(out[5], "GET /api/settings 0 (no answer)") {
		t.Errorf("open ended on the not-found page and must say so: %q", out[5])
	}
}

func stateAfter(t *testing.T, steps []string, apiStatus int) string {
	t.Helper()
	out, _ := runSteps(t, func(load string) []string {
		return append(append([]string{load}, steps...), "window.__ws.state({})")
	}, func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			return false
		}
		w.WriteHeader(apiStatus)
		return true
	})
	return out[len(out)-1]
}
