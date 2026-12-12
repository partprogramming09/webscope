package code

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
