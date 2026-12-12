package code

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectStack(t *testing.T) {
	cases := []struct{ dir, adapter, label string }{
		{"laravel-modules", "laravel-modules", "laravel-modules"},
		{"laravel-std", "laravel-std", "laravel-std"},
		{"vue-modules", "vue-modules", "vue-modules"},
		{"vue-std", "vue-std", "vue-std"},
		{"express", "express", "express"},
		{"nest", "nest", "nest"},
		{"react", "react", "react"},
		{"next", "next", "next"},
		{"angular", "angular", "angular"},
		{"nuxt", "nuxt", "nuxt"},
		{"django", "django", "django"},
		{"fastapi", "fastapi", "fastapi"},
		{"flask", "generic", "flask"},
		{"dotnet", "aspnet", "aspnet"},
		{"spring", "spring", "spring"},
		{"gradle", "generic", "gradle"},
		{"laravel-plain", "generic", "php"},
		{"empty", "", ""},
	}
	for _, c := range cases {
		got := Detect(filepath.Join("testdata", "stacks", c.dir))
		if got.Adapter != c.adapter || got.Label != c.label {
			t.Errorf("%s: got %+v, want %s/%s", c.dir, got, c.adapter, c.label)
		}
	}
}

func TestDetectStackFromEnv(t *testing.T) {
	root := filepath.Join("testdata", "stacks")
	cases := []struct{ env, back, front, note string }{
		{"", "laravel-modules", "vue-modules", ""},
		{"generic/generic", "generic", "generic", ""},
		{"laravel-modules/generic", "laravel-modules", "generic", ""},
		{"laravel-std/generic", "laravel-std", "generic", ""},
		{"express/generic", "express", "generic", ""},
		{"nest/generic", "nest", "generic", ""},
		{"django/generic", "django", "generic", ""},
		{"fastapi/generic", "fastapi", "generic", ""},
		{"aspnet/generic", "aspnet", "generic", ""},
		{"spring/generic", "spring", "generic", ""},
		{"generic/vue-std", "generic", "vue-std", ""},
		{"generic/react", "generic", "react", ""},
		{"generic/next", "generic", "next", ""},
		{"generic/nuxt", "generic", "nuxt", ""},
		{"generic/angular", "generic", "angular", ""},
		{"bogus", "laravel-modules", "vue-modules", "bogus"},
	}
	for _, c := range cases {
		t.Setenv("WEBSCOPE_STACK", c.env)
		s := (&Tool{Backend: filepath.Join(root, "laravel-modules"), Front: filepath.Join(root, "vue-modules")}).stack()
		if s.Back.Name() != c.back || s.Front.Name() != c.front || (c.note == "") != (s.Note == "") {
			t.Errorf("%q: got %s/%s note %q", c.env, s.Back.Name(), s.Front.Name(), s.Note)
		}
	}
	t.Setenv("WEBSCOPE_STACK", "")
	if s := (&Tool{Backend: filepath.Join(root, "express")}).stack(); s.Back.Name() != "express" {
		t.Errorf("express backend answers through %s", s.Back.Name())
	}
}

func TestResolveOtherSideAdapterIsGeneric(t *testing.T) {
	cases := []struct {
		deps, native string
		exact        []string
	}{
		{`{"dependencies":{"express":"1","react":"1"}}`, "laravel-modules", []string{"laravel-std"}},
		{`{"dependencies":{"vue":"3"}}`, "laravel-modules", []string{"laravel-std"}},
	}
	for _, c := range cases {
		d := t.TempDir()
		if err := os.WriteFile(filepath.Join(d, "package.json"), []byte(c.deps), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, by := resolve(d, "", c.native, c.exact...); got != "generic" {
			t.Errorf("resolve(%s) = %s (%s), want generic", c.deps, got, by)
		}
	}
}

func TestAngularWithNodeBackend(t *testing.T) {
	t.Setenv("WEBSCOPE_STACK", "")
	cases := []struct {
		name     string
		deps     string
		wantBack string
	}{
		{"angular+nest", `{"dependencies":{"@angular/core":"18","@nestjs/core":"10"}}`, "nest"},
		{"angular+express", `{"dependencies":{"@angular/core":"18","express":"4"}}`, "express"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := t.TempDir()
			if err := os.WriteFile(filepath.Join(d, "package.json"), []byte(c.deps), 0o644); err != nil {
				t.Fatal(err)
			}
			s := (&Tool{Backend: d, Front: d}).stack()
			if s.Back.Name() != c.wantBack {
				t.Errorf("Back = %s (%s), want %s", s.Back.Name(), s.BackBy, c.wantBack)
			}
			if s.Front.Name() != "angular" {
				t.Errorf("Front = %s (%s), want angular", s.Front.Name(), s.FrontBy)
			}
		})
	}
}
