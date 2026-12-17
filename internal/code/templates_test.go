package code

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestTemplatesFixtures(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		action  string
		args    map[string]any
		wants   []string
		forbids []string
	}{
		{
			name:    "blade map orders",
			fixture: "blade",
			action:  "map",
			args:    map[string]any{"module": "orders"},
			wants:   []string{"POST /orders", "PUT /orders/1", "resources/views/orders/create.blade.php"},
		},
		{
			name:    "blade contract POST /orders",
			fixture: "blade",
			action:  "contract",
			args:    map[string]any{"endpoint": "POST /orders"},
			wants:   []string{"sends 2"},
			forbids: []string{"_token"},
		},
		{
			name:    "blade flows orders",
			fixture: "blade",
			action:  "flows",
			args:    map[string]any{"module": "orders"},
			wants:   []string{"api POST orders -> OrderController@store", "api PUT orders/{} -> OrderController@update"},
		},
		{
			name:    "django-tpl map orders",
			fixture: "django-tpl",
			action:  "map",
			args:    map[string]any{"module": "orders"},
			wants:   []string{"POST /orders/", "orders/templates/orders/form.html"},
		},
		{
			name:    "django-tpl contract POST /orders/",
			fixture: "django-tpl",
			action:  "contract",
			args:    map[string]any{"endpoint": "POST /orders/"},
			wants:   []string{"sends 2"},
			forbids: []string{"csrfmiddlewaretoken"},
		},
		{
			name:    "razor map orders",
			fixture: "razor",
			action:  "map",
			args:    map[string]any{"module": "orders"},
			wants:   []string{"POST /orders", "Views/Orders/Create.cshtml"},
		},
		{
			name:    "razor contract POST /orders",
			fixture: "razor",
			action:  "contract",
			args:    map[string]any{"endpoint": "POST /orders"},
			wants:   []string{"sends 2"},
			forbids: []string{"__RequestVerificationToken", "missing"},
		},
		{
			name:    "razor flows orders",
			fixture: "razor",
			action:  "flows",
			args:    map[string]any{"module": "orders"},
			wants:   []string{"api POST orders"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join("testdata", "stacks", tc.fixture)
			tool := &Tool{Backend: root, Front: root}
			got, err := code(t, tool, tc.action, tc.args)
			if err != nil {
				t.Fatalf("%s(%v) error: %v", tc.action, tc.args, err)
			}
			for _, w := range tc.wants {
				if !strings.Contains(got, w) {
					t.Errorf("output missing %q:\n%s", w, got)
				}
			}
			for _, f := range tc.forbids {
				if strings.Contains(got, f) {
					t.Errorf("output should not contain %q:\n%s", f, got)
				}
			}
		})
	}
}

func TestTemplatesFormEdges(t *testing.T) {
	cases := []struct {
		name  string
		rel   string
		body  string
		mod   string
		wants []string
	}{
		{
			name:  "form without method defaults to GET",
			rel:   "resources/views/search/index.blade.php",
			body:  `<form action="/search"><input name="q"></form>`,
			mod:   "search",
			wants: []string{"GET /search  resources/views/search/index.blade.php:1"},
		},
		{
			name:  "unclosed form without closing tag still parsed",
			rel:   "resources/views/orders/broken.blade.php",
			body:  "<form method='post' action='/orders/broken'>\n<input name='total'>",
			mod:   "orders",
			wants: []string{"POST /orders/broken  resources/views/orders/broken.blade.php:1"},
		},
		{
			name:  "missing action uses dash and hidden _method overrides",
			rel:   "Views/Orders/Delete.cshtml",
			body:  `<form method="post"><input type="hidden" name="_method" value="delete"></form>`,
			mod:   "orders",
			wants: []string{"DELETE -  Views/Orders/Delete.cshtml:1"},
		},
		{
			name:  "blade form tag with -> inside action attribute",
			rel:   "resources/views/orders/edit.blade.php",
			body:  `<form method="POST" action="{{ route('orders.update', $order->id) }}">@method('PUT')</form>`,
			mod:   "orders",
			wants: []string{"PUT {{ route('orders.update', $order->id) }}  resources/views/orders/edit.blade.php:1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "artisan"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "routes", "web.php"), []byte("<?php\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			full := filepath.Join(dir, filepath.FromSlash(tc.rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := code(t, &Tool{Front: dir}, "map", map[string]any{"module": tc.mod})
			if err != nil {
				t.Fatalf("map error: %v", err)
			}
			for _, w := range tc.wants {
				if !strings.Contains(got, w) {
					t.Errorf("output missing %q:\n%s", w, got)
				}
			}
		})
	}
}

func TestTemplatesStackSelection(t *testing.T) {
	t.Run("forced WEBSCOPE_STACK=laravel-std/templates", func(t *testing.T) {
		t.Setenv("WEBSCOPE_STACK", "laravel-std/templates")
		root := filepath.Join("testdata", "stacks", "blade")
		s := (&Tool{Backend: root, Front: root}).stack()
		if s.Back.Name() != "laravel-std" || s.Front.Name() != "templates" {
			t.Fatalf("got %s/%s, want laravel-std/templates", s.Back.Name(), s.Front.Name())
		}
		if s.Note != "" {
			t.Errorf("unexpected note: %q", s.Note)
		}
	})

	t.Run("unset WEBSCOPE_FRONT keeps default front adapter", func(t *testing.T) {
		root := filepath.Join("testdata", "stacks", "blade")
		s := (&Tool{Backend: root}).stack()
		if s.Front.Name() != "vue-modules" {
			t.Fatalf("got front %q, want vue-modules", s.Front.Name())
		}
	})
}

func TestFlowsNonLaravelHeaderAndMissingFormLine(t *testing.T) {
	t.Run("django backend with vue-std front keeps first route in flows", func(t *testing.T) {
		back := filepath.Join("testdata", "stacks", "django")
		front := filepath.Join("testdata", "stacks", "vue-std")
		got, err := code(t, &Tool{Backend: back, Front: front}, "flows", map[string]any{"module": "orders"})
		if err != nil {
			t.Fatalf("flows error: %v", err)
		}
		if !strings.Contains(got, "api GET orders -> orders/urls.py:11") {
			t.Errorf("flows missing first django route:\n%s", got)
		}
	})

	t.Run("templateFormFields reports unresolved when line has no form", func(t *testing.T) {
		file := filepath.Join("testdata", "stacks", "blade", "resources", "views", "orders", "create.blade.php")
		fields, unresolved := templateFormFields(file, 999)
		if len(fields) != 0 {
			t.Errorf("got fields %v, want empty", fields)
		}
		if len(unresolved) != 1 || unresolved[0] != "no form on that line" {
			t.Errorf("got unresolved %v, want [no form on that line]", unresolved)
		}
	})
}

func TestTemplatesNamedRoutes(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		wants   []string
	}{
		{
			name:    "blade route() resolves to real uri",
			fixture: "blade",
			wants:   []string{"PUT /orders/{}  resources/views/orders/edit.blade.php:1"},
		},
		{
			name:    "django {% url %} with app_name resolves to real uri",
			fixture: "django-tpl",
			wants:   []string{"POST /orders  orders/templates/orders/named.html:1"},
		},
		{
			name:    "razor asp-controller and asp-action resolves to real uri",
			fixture: "razor",
			wants:   []string{"POST /orders  Views/Orders/Named.cshtml:1"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join("testdata", "stacks", tc.fixture)
			got, err := code(t, &Tool{Backend: root, Front: root}, "map", map[string]any{"module": "orders"})
			if err != nil {
				t.Fatalf("map error: %v", err)
			}
			for _, w := range tc.wants {
				if !strings.Contains(got, w) {
					t.Errorf("output missing %q:\n%s", w, got)
				}
			}
		})
	}

	t.Run("unknown named route keeps raw expression", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "artisan"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "routes"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "routes", "web.php"), []byte("<?php\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		tpl := filepath.Join(dir, "resources", "views", "orders", "unknown.blade.php")
		if err := os.MkdirAll(filepath.Dir(tpl), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tpl, []byte(`<form method="POST" action="{{ route('does.not.exist') }}"></form>`), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := code(t, &Tool{Backend: dir, Front: dir}, "map", map[string]any{"module": "orders"})
		if err != nil {
			t.Fatalf("map error: %v", err)
		}
		want := "POST {{ route('does.not.exist') }}  resources/views/orders/unknown.blade.php:1"
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	})
}

// maxFormParse bounds the parse of a hostile template. The inputs are large so that a scan without its budget, or line numbers counted from the top each time,
// takes well over it, while the real parser stays more than ten times under it and leaves room for a loaded CI runner.
const maxFormParse = 3 * time.Second

func TestTemplatesParserLimits(t *testing.T) {
	t.Run("510k unclosed form tags stop at the scan budget", func(t *testing.T) {
		src := strings.Repeat("<form ", 510000)
		start := time.Now()
		got := parseTemplateForms(src)
		if d := time.Since(start); d > maxFormParse {
			t.Fatalf("parseTemplateForms took %v (> %v)", d, maxFormParse)
		}
		if len(got) != 0 {
			t.Errorf("got %d forms, want 0", len(got))
		}
	})

	t.Run("240k forms parse with incremental line numbers", func(t *testing.T) {
		src := strings.Repeat("<form></form>\n", 240000)
		start := time.Now()
		got := parseTemplateForms(src)
		if d := time.Since(start); d > maxFormParse {
			t.Fatalf("parseTemplateForms took %v (> %v)", d, maxFormParse)
		}
		if len(got) != 240000 || got[239999].line != 240000 {
			t.Errorf("got %d forms (last line %d), want 240000 (last line 240000)", len(got), got[len(got)-1].line)
		}
	})

	cases := []struct {
		name       string
		src        string
		wantMethod string
		wantAction string
		checkUTF8  bool
	}{
		{
			name:       "commented @method in HTML comment is ignored",
			src:        `<form method="post" action="/o"><!-- @method('DELETE') --></form>`,
			wantMethod: "POST",
			wantAction: "/o",
		},
		{
			name:       "commented @method in Blade comment is ignored",
			src:        `<form method="post" action="/o">{{-- @method('DELETE') --}}</form>`,
			wantMethod: "POST",
			wantAction: "/o",
		},
		{
			name:       "non-letter method becomes ?",
			src:        `<form method="{{ $m }}" action="/o"></form>`,
			wantMethod: "?",
			wantAction: "/o",
		},
		{
			name:       "action whitespace runs collapse to one space",
			src:        "<form method=\"post\" action=\"{{ route('a')   \n\t  }}\"></form>",
			wantMethod: "POST",
			wantAction: "{{ route('a') }}",
		},
		{
			name:       "utf8 action truncates on rune boundary",
			src:        `<form method="post" action="/` + strings.Repeat("é", 60) + `"></form>`,
			wantMethod: "POST",
			checkUTF8:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forms := parseTemplateForms(tc.src)
			if len(forms) != 1 {
				t.Fatalf("got %d forms, want 1", len(forms))
			}
			if forms[0].method != tc.wantMethod {
				t.Errorf("method = %q, want %q", forms[0].method, tc.wantMethod)
			}
			if tc.checkUTF8 {
				if len(forms[0].action) > maxActionBytes || !utf8.ValidString(forms[0].action) {
					t.Errorf("invalid truncated UTF-8 action: len=%d valid=%v", len(forms[0].action), utf8.ValidString(forms[0].action))
				}
			} else if forms[0].action != tc.wantAction {
				t.Errorf("action = %q, want %q", forms[0].action, tc.wantAction)
			}
		})
	}
}

func TestTemplatesNamedRoutesReviewFixes(t *testing.T) {
	t.Run("double quotes inside blade {{ route(...) }}", func(t *testing.T) {
		src := `<form method="POST" action="{{ route("orders.update", $o) }}">@method('PUT')</form>`
		forms := parseTemplateForms(src)
		if len(forms) != 1 {
			t.Fatalf("got %d forms, want 1", len(forms))
		}
		if got := formNamedRouteKey(forms[0], "resources/views/orders/edit.blade.php"); got != "orders.update" {
			t.Errorf("named route key = %q, want orders.update (rawAction=%q)", got, forms[0].rawAction)
		}
	})

	t.Run("unclosed form tag does not swallow following real form", func(t *testing.T) {
		src := `<form action="a` + strings.Repeat("\n", 100) + `<form method=post action=/real><input name="x"></form>`
		forms := parseTemplateForms(src)
		if len(forms) != 1 || forms[0].method != "POST" || forms[0].action != "/real" {
			t.Fatalf("got %+v, want single POST /real form", forms)
		}
	})

	t.Run("django top-level name= ignores kwargs=dict(name=...)", func(t *testing.T) {
		got := djangoPathName("orders", []string{"kwargs=dict(name='zz')", "name='real'"})
		if got != "orders:real" {
			t.Errorf("djangoPathName = %q, want orders:real", got)
		}
	})

	t.Run("laravel closure route with semicolon keeps ->name()", func(t *testing.T) {
		src := `Route::get('/a', function(){ $x=1; })->name('a.b');`
		if got := routeNameAt(src, 0); got != "a.b" {
			t.Errorf("routeNameAt = %q, want a.b", got)
		}
	})

	t.Run("razor method+name disambiguates GET and POST with different URIs", func(t *testing.T) {
		dir := t.TempDir()
		write := func(rel, body string) {
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("App.csproj", `<Project Sdk="Microsoft.NET.Sdk.Web"></Project>`)
		write("Controllers/OrdersController.cs", `using Microsoft.AspNetCore.Mvc;
public class OrdersController : ControllerBase {
    [HttpGet("/orders/new")]
    [HttpPost("/orders/save")]
    public IActionResult Edit() => Ok();
}`)
		write("Views/Orders/Edit.cshtml", `<form asp-controller="Orders" asp-action="Edit" method="post"></form>`)
		got, err := code(t, &Tool{Backend: dir, Front: dir}, "map", map[string]any{"module": "orders"})
		if err != nil {
			t.Fatalf("map error: %v", err)
		}
		if !strings.Contains(got, "POST /orders/save  Views/Orders/Edit.cshtml:1") {
			t.Errorf("expected POST /orders/save:\n%s", got)
		}
	})
}
