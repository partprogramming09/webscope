package code

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

// TestDoctorSaysWhenTheAppDoesNotAnswer: an address that is well written but has nobody behind it is not «ready»; any answer of the app counts, one
// address that answers is enough, and a wildcard cannot be tried.
func TestDoctorSaysWhenTheAppDoesNotAnswer(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer broken.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	down := gone.URL
	gone.Close()
	port := broken.URL[strings.LastIndex(broken.URL, ":"):]
	for _, c := range []struct {
		name, url string
		want, not []string
	}{
		{"nobody answers", down, []string{"WEBSCOPE_APP_URL: no answer · " + down, "start the app"}, []string{"nothing to fix", "FAIL"}},
		{"a 500 is an answer", broken.URL, []string{"WEBSCOPE_APP_URL: ok"}, []string{"no answer", "start the app"}},
		{"one of two answers", down + ", " + broken.URL, []string{"WEBSCOPE_APP_URL: ok", "no answer now: " + down}, []string{"start the app"}},
		{"a tenant under localhost", "http://demo.localhost" + port, []string{"WEBSCOPE_APP_URL: ok"}, []string{"no answer"}},
		{"a wildcard is not tried", "http://localhost:*", []string{"WEBSCOPE_APP_URL: ok"}, []string{"no answer"}},
		{"a wildcard of another host is refused, as page does", "http://app.example:*", []string{"WEBSCOPE_APP_URL: FAIL"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			doctorEnv(t)
			t.Setenv("WEBSCOPE_APP_URL", c.url)
			out := runDoctor(t, &Tool{Src: &db.Source{URL: "sqlite://" + t.TempDir() + "/{tenant}.db"}})
			if strings.Count(out, "Next:") > 1 {
				t.Errorf("one Next at most:\n%s", out)
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("lacks %q in:\n%s", w, out)
				}
			}
			for _, w := range c.not {
				if strings.Contains(out, w) {
					t.Errorf("must not say %q in:\n%s", w, out)
				}
			}
		})
	}
}

func TestDoctorPutsTheAppThatIsOffAndABadSettingInOneNext(t *testing.T) {
	doctorEnv(t)
	gone := httptest.NewServer(http.NotFoundHandler())
	t.Setenv("WEBSCOPE_APP_URL", gone.URL)
	gone.Close()
	out := runDoctor(t, &Tool{Src: &db.Source{}})
	if strings.Count(out, "Next:") != 1 || !strings.Contains(out, "set WEBSCOPE_DB_URL") || !strings.Contains(out, "start the app") {
		t.Errorf("both in one Next:\n%s", out)
	}
}
