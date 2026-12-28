package page

import (
	"strings"
	"testing"
)

func TestPayloadsHidesCredentialsAndKeepsTheRest(t *testing.T) {
	jwt := "eyJfake1.eyJfake2.SECRET9sig" // made up, too short to be a real one
	for name, c := range map[string]struct {
		in   Capture
		keep []string
	}{
		"json":         {Capture{M: "POST", U: "/api/login", S: 200, Req: `{"username":"ana","password":"SECRET9"}`, Res: `{"token":"v1.SECRET9","token_type":"Bearer","user":{"name":"Ana"}}`}, []string{"ana", `"password":"<hidden>"`, `"token_type":"Bearer"`, `"name":"Ana"`}},
		"camel case":   {Capture{M: "GET", U: "/api/me", S: 200, Res: `{"accessToken": "SECRET9", "clientSecret":"SECRET9","intercom_jwt":"SECRET9","apiKey":"SECRET9","id":7}`}, []string{`"id":7`}},
		"confirmation": {Capture{M: "POST", U: "/api/p", S: 200, Req: `{"password_confirmation":"SECRET9","new_password":"SEC\"RET9 SECRET9"}`}, nil},
		"form":         {Capture{M: "POST", U: "/login.php", S: 200, Req: `user=ana&password=SECRET9&_token=SECRET9`}, []string{"user=ana"}},
		"address":      {Capture{M: "GET", U: "/api/x?api_token=SECRET9&id=7", S: 200}, []string{"id=7"}},
		"json in json": {Capture{M: "POST", U: "/api/x", S: 200, Req: `{"payload":"{\"token\":\"SECRET9\",\"id\":7}"}`}, []string{`\"id\":7`}},
		"jwt anywhere": {Capture{M: "GET", U: "/api/x", S: 200, Res: `{"url":"wss://h/` + jwt + `","header":"Bearer SECRET9abc"}`}, []string{"wss://h/"}},
		"cut answer":   {Capture{M: "GET", U: "/api/x", S: 200, Res: `{"token":"SECRET9SECRET9…(+400 bytes)`}, nil},
		"not a secret": {Capture{M: "GET", U: "/api/x", S: 200, Res: `{"tokens":1200,"token":null,"password":"","secretary":"Eva","keyboard":"es"}`}, []string{`"tokens":1200`, `"token":null`, `"password":""`, `"secretary":"Eva"`, `"keyboard":"es"`}},
	} {
		t.Run(name, func(t *testing.T) {
			p := New("http://app.test")
			p.caps, p.seq = []Capture{c.in}, 1
			for form, out := range map[string]string{"list": p.payloads(nil), "index": p.payloads(map[string]any{"index": 1.0})} {
				if strings.Contains(out, "SECRET9") || strings.Contains(out, "RET9") {
					t.Errorf("%s shows a credential:\n%s", form, out)
				}
				for _, k := range c.keep {
					if !strings.Contains(out, k) {
						t.Errorf("%s lacks %q:\n%s", form, k, out)
					}
				}
			}
			if got := p.Captures()[0]; got.Req != c.in.Req || got.Res != c.in.Res {
				t.Errorf("check compares the captured text: it must stay as it was sent, got %+v", got)
			}
		})
	}
}
