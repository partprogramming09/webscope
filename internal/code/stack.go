package code

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

// Backend reads the routes of a server project; Exact is false for the text-based fallback, whose answers are estimates.
type Backend interface {
	Name() string
	Exact() bool
	Exts() []string
	Routes(files []string, all fsx.Lines) []backRoute
}

// Frontend reads the screens (routes) and the HTTP calls of a client project, grouped by module.
type Frontend interface {
	Name() string
	Exact() bool
	Modules(base string) (map[string]*frontModule, []string, error)
}

// Found is what Detect saw in a folder: the adapter that answers, the stack by its own name, and the marker that gave it away.
type Found struct{ Adapter, Label, By string }

// Stack is the pair of adapters a call goes through, and why each was chosen.
type Stack struct {
	Back            Backend
	Front           Frontend
	BackBy, FrontBy string
	Note            string // WEBSCOPE_STACK was written wrong: detection was used instead
}

var nodeMarkers = []struct{ dep, label string }{
	{"express", "express"}, {"koa", "koa"}, {"@nestjs/core", "nest"}, {"react", "react"}, {"next", "next"}, {"@angular/core", "angular"}, {"nuxt", "nuxt"},
}

var pyMarkers = []string{"django", "fastapi", "flask"}

// npmDeps are the dependency names of the package.json of root, or nil: a file that is not JSON says nothing.
func npmDeps(root string) map[string]bool {
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return nil
	}
	var p struct{ Dependencies, DevDependencies map[string]json.RawMessage }
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &p) != nil {
		return nil
	}
	deps := map[string]bool{}
	for _, m := range []map[string]json.RawMessage{p.Dependencies, p.DevDependencies} {
		for k := range m {
			deps[k] = true
		}
	}
	return deps
}

// Detect names the stack of a folder by its marker files. Only laravel-modules and vue-modules have an exact adapter: the other stacks it knows
// by name answer through the generic one. A folder with no marker gives the zero Found.
func Detect(root string) Found {
	has := func(p string) bool { _, err := os.Stat(filepath.Join(root, p)); return err == nil }
	deps := npmDeps(root)
	switch {
	case has("artisan") && has("app/Modules"):
		return Found{"laravel-modules", "laravel-modules", "artisan+app/Modules"}
	case deps["vue"] && has("src/modules"):
		return Found{"vue-modules", "vue-modules", "package.json vue+src/modules"}
	}
	for _, m := range nodeMarkers {
		if deps[m.dep] {
			return Found{"generic", m.label, "package.json " + m.dep}
		}
	}
	if deps["vue"] {
		return Found{"generic", "vue", "package.json vue (no src/modules)"}
	}
	if raw, err := os.ReadFile(filepath.Join(root, "pyproject.toml")); err == nil {
		for _, p := range pyMarkers {
			if strings.Contains(strings.ToLower(string(raw)), p) {
				return Found{"generic", p, "pyproject.toml " + p}
			}
		}
	}
	if csproj, _ := filepath.Glob(filepath.Join(root, "*.csproj")); len(csproj) > 0 {
		return Found{"generic", "dotnet", "*.csproj"}
	}
	for _, m := range []struct{ file, label string }{{"manage.py", "django"}, {"pom.xml", "spring"}, {"build.gradle", "gradle"}, {"composer.json", "php"}} {
		if has(m.file) {
			return Found{"generic", m.label, m.file}
		}
	}
	return Found{}
}

// forced reads WEBSCOPE_STACK=<back>/<front>; a side it does not know comes back empty, and the value is returned in bad.
func forced(env string) (back, front, bad string) {
	if env == "" {
		return
	}
	b, f, _ := strings.Cut(env, "/")
	if b == "laravel-modules" || b == "generic" {
		back = b
	}
	if f == "vue-modules" || f == "generic" {
		front = f
	}
	if back == "" || front == "" {
		bad = env
	}
	return
}

// resolve picks the adapter name of one side. With no marker it keeps the native one, as before the stack existed: a project laid out like the
// ones the exact adapters read, but without artisan or package.json, still works.
func resolve(root, force, native string) (adapter, by string) {
	switch f := Detect(root); {
	case force != "":
		return force, "WEBSCOPE_STACK"
	case root == "":
		return native, "default: folder not set"
	case f.Adapter == native:
		return native, f.By
	case f.Adapter == "generic":
		return "generic", f.By + " (" + f.Label + ", no exact adapter: generic)"
	}
	return native, "default: no marker"
}

func (c *Tool) stack() Stack {
	fb, ff, bad := forced(os.Getenv("WEBSCOPE_STACK"))
	s := Stack{}
	var b, f string
	b, s.BackBy = resolve(c.Backend, fb, "laravel-modules")
	f, s.FrontBy = resolve(c.Front, ff, "vue-modules")
	s.Back, s.Front = Backend(laravelModules{}), Frontend(vueModules{})
	if b == "generic" {
		s.Back = genericBack{}
	}
	if f == "generic" {
		s.Front = genericFront{}
	}
	if bad != "" {
		s.Note = "WEBSCOPE_STACK " + echo(bad) + " is not <laravel-modules|generic>/<vue-modules|generic>: sides it does not name were detected"
	}
	return s
}

// genericBack and genericFront answer for every stack that has no exact adapter.
type genericBack struct{}

func (genericBack) Name() string                                     { return "generic" }
func (genericBack) Exact() bool                                      { return false }
func (genericBack) Exts() []string                                   { return nil }
func (genericBack) Routes(files []string, all fsx.Lines) []backRoute { return nil }

type genericFront struct{}

func (genericFront) Name() string { return "generic" }
func (genericFront) Exact() bool  { return false }
func (genericFront) Modules(base string) (map[string]*frontModule, []string, error) {
	return map[string]*frontModule{}, nil, nil
}
