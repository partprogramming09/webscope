package code

import (
	"path/filepath"
	"testing"
)

func TestDetectStack(t *testing.T) {
	cases := []struct{ dir, adapter, label string }{
		{"laravel-modules", "laravel-modules", "laravel-modules"},
		{"laravel-std", "laravel-std", "laravel-std"},
		{"vue-modules", "vue-modules", "vue-modules"},
		{"vue-std", "vue-std", "vue-std"},
		{"express", "generic", "express"},
		{"nest", "generic", "nest"},
		{"react", "react", "react"},
		{"next", "next", "next"},
		{"angular", "generic", "angular"},
		{"nuxt", "nuxt", "nuxt"},
		{"django", "generic", "django"},
		{"fastapi", "generic", "fastapi"},
		{"flask", "generic", "flask"},
		{"dotnet", "generic", "dotnet"},
		{"spring", "generic", "spring"},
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
		{"generic/vue-std", "generic", "vue-std", ""},
		{"generic/react", "generic", "react", ""},
		{"generic/next", "generic", "next", ""},
		{"generic/nuxt", "generic", "nuxt", ""},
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
	if s := (&Tool{Backend: filepath.Join(root, "express")}).stack(); s.Back.Name() != "generic" {
		t.Errorf("express backend answers through %s", s.Back.Name())
	}
}
