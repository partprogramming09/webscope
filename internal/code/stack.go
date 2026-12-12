package code

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	{"koa", "koa"},
}

var (
	pyMarkers     = []string{"django", "fastapi", "flask"}
	pyPkgLeadRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*`)
	pyTomlKeyRe   = regexp.MustCompile(`^\s*([a-z0-9][a-z0-9._-]*)\s*=`)
	pyTomlQuoteRe = regexp.MustCompile(`['"]([^'"]+)['"]`)
)

func pyDepNames(pyFile, raw string) map[string]bool {
	deps := map[string]bool{}
	lines := strings.Split(strings.ToLower(raw), "\n")
	if pyFile == "requirements.txt" {
		for _, line := range lines {
			if i := strings.IndexByte(line, '#'); i >= 0 {
				line = line[:i]
			}
			line = strings.TrimSpace(line)
			if m := pyPkgLeadRe.FindString(line); m != "" {
				deps[m] = true
			}
		}
		return deps
	}
	inPoetry, inDepsList := false, false
	for _, line := range lines {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") && !inDepsList {
			sec := strings.TrimSpace(t[1 : len(t)-1])
			inPoetry = sec == "tool.poetry.dependencies"
			continue
		}
		if inPoetry {
			if m := pyTomlKeyRe.FindStringSubmatch(t); m != nil {
				deps[m[1]] = true
			}
			continue
		}
		if !inDepsList {
			if k, rest, ok := strings.Cut(t, "="); ok && strings.TrimSpace(k) == "dependencies" {
				if idx := strings.IndexByte(rest, '['); idx >= 0 {
					t = rest[idx+1:]
					inDepsList = true
				}
			}
		}
		if inDepsList {
			seg := t
			if end := strings.IndexByte(seg, ']'); end >= 0 {
				seg = seg[:end]
				inDepsList = false
			}
			for _, qm := range pyTomlQuoteRe.FindAllStringSubmatch(seg, -1) {
				if m := pyPkgLeadRe.FindString(strings.TrimSpace(qm[1])); m != "" {
					deps[m] = true
				}
			}
		}
	}
	return deps
}

// readManifest reads path only if it is, or links to, a regular file within fsx.MaxBytes:
// a linked manifest (monorepos) still detects, a device or a huge file is never read.
func readManifest(path string) ([]byte, bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > fsx.MaxBytes {
		return nil, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return raw, true
}

// npmDeps are the dependency names of the package.json of root, or nil: a file that is not JSON says nothing.
func npmDeps(root string) map[string]bool {
	raw, ok := readManifest(filepath.Join(root, "package.json"))
	if !ok {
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

// Detect names the stack of a folder by its marker files. Only laravel-modules, laravel-std, express, nest, django, fastapi, aspnet, spring, vue-modules, vue-std, react, next, nuxt and angular have an
// exact adapter: the other stacks it knows by name answer through the generic one. Next is checked before React, Nuxt before Vue, and Nest before Express, because a
// project has the dependencies of both. A folder with no marker gives the zero Found.
func Detect(root string) Found {
	has := func(p string) bool { _, err := os.Stat(filepath.Join(root, p)); return err == nil }
	deps := npmDeps(root)
	switch {
	case has("artisan") && has("app/Modules"):
		return Found{"laravel-modules", "laravel-modules", "artisan+app/Modules"}
	case has("artisan") && !has("app/Modules") && (has("routes/api.php") || has("routes/web.php")):
		return Found{"laravel-std", "laravel-std", "artisan+routes"}
	case deps["next"]:
		return Found{"next", "next", "package.json next"}
	case deps["nuxt"]:
		return Found{"nuxt", "nuxt", "package.json nuxt"}
	case deps["react"]:
		return Found{"react", "react", "package.json react"}
	case deps["vue"] && has("src/modules"):
		return Found{"vue-modules", "vue-modules", "package.json vue+src/modules"}
	case deps["@nestjs/core"]:
		return Found{"nest", "nest", "package.json @nestjs/core"}
	case deps["express"]:
		return Found{"express", "express", "package.json express"}
	case deps["@angular/core"]:
		return Found{"angular", "angular", "package.json @angular/core"}
	}
	for _, m := range nodeMarkers {
		if deps[m.dep] {
			return Found{"generic", m.label, "package.json " + m.dep}
		}
	}
	if deps["vue"] {
		return Found{"vue-std", "vue-std", "package.json vue (no src/modules)"}
	}
	for _, pyFile := range []string{"pyproject.toml", "requirements.txt"} {
		if raw, ok := readManifest(filepath.Join(root, pyFile)); ok {
			pyDeps := pyDepNames(pyFile, string(raw))
			for _, p := range pyMarkers {
				if pyDeps[p] {
					if p == "django" || p == "fastapi" {
						return Found{p, p, pyFile + " " + p}
					}
					return Found{"generic", p, pyFile + " " + p}
				}
			}
		}
	}
	if has("manage.py") {
		return Found{"django", "django", "manage.py"}
	}
	if csproj, _ := filepath.Glob(filepath.Join(root, "*.csproj")); len(csproj) > 0 {
		anyReadable := false
		for _, p := range csproj {
			if raw, ok := readManifest(p); ok {
				anyReadable = true
				if isAspNetCsproj(string(raw)) {
					return Found{"aspnet", "aspnet", "*.csproj"}
				}
			}
		}
		if anyReadable {
			return Found{"generic", "dotnet", "*.csproj"}
		}
	}
	if raw, ok := readManifest(filepath.Join(root, "pom.xml")); ok {
		if isSpringXML(string(raw)) {
			return Found{"spring", "spring", "pom.xml"}
		}
		return Found{"generic", "spring", "pom.xml"}
	}
	for _, gf := range []string{"build.gradle", "build.gradle.kts"} {
		if raw, ok := readManifest(filepath.Join(root, gf)); ok {
			if isSpringGradle(string(raw)) {
				return Found{"spring", "spring", gf}
			}
			return Found{"generic", "gradle", gf}
		}
	}
	if has("composer.json") {
		return Found{"generic", "php", "composer.json"}
	}
	return Found{}
}

func stripXMLComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "<!--") {
			if end := strings.Index(s[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func isAspNetCsproj(raw string) bool {
	s := stripXMLComments(raw)
	return strings.Contains(s, `Sdk="Microsoft.NET.Sdk.Web"`) ||
		strings.Contains(s, `Sdk='Microsoft.NET.Sdk.Web'`) ||
		(strings.Contains(s, "PackageReference") && strings.Contains(s, "Microsoft.AspNetCore."))
}

func isSpringXML(raw string) bool {
	s := stripXMLComments(raw)
	return strings.Contains(s, "spring-boot-starter-web") || strings.Contains(s, "org.springframework.boot")
}

func isSpringGradle(raw string) bool {
	s := stripNetCommentsAndText(raw)
	return strings.Contains(s, "spring-boot-starter-web") || strings.Contains(s, "org.springframework.boot")
}

// forced reads WEBSCOPE_STACK=<back>/<front>; a side it does not know comes back empty, and the value is returned in bad.
func forced(env string) (back, front, bad string) {
	if env == "" {
		return
	}
	b, f, _ := strings.Cut(env, "/")
	if b == "laravel-modules" || b == "laravel-std" || b == "express" || b == "nest" || b == "django" || b == "fastapi" || b == "aspnet" || b == "spring" || b == "generic" {
		back = b
	}
	if f == "vue-modules" || f == "vue-std" || f == "react" || f == "next" || f == "nuxt" || f == "angular" || f == "templates" || f == "generic" {
		front = f
	}
	if back == "" || front == "" {
		bad = env
	}
	return
}

// resolve picks the adapter name of one side. With no marker it keeps the native one, as before the stack existed: a project laid out like the
// ones the exact adapters read, but without artisan or package.json, still works. exact names the other adapters this side accepts (laravel-std,
// vue-std, react, next, nuxt, angular).
func resolve(root, force, native string, exact ...string) (adapter, by string) {
	switch f := Detect(root); {
	case force != "":
		return force, "WEBSCOPE_STACK"
	case root == "":
		return native, "default: folder not set"
	case f.Adapter == native:
		return native, f.By
	case f.Adapter == "generic":
		return "generic", f.By + " (" + f.Label + ", no exact adapter: generic)"
	case slices.Contains(exact, f.Adapter):
		return f.Adapter, f.By
	case f.Adapter != "":
		if slices.Contains(exact, "angular") && npmDeps(root)["@angular/core"] {
			return "angular", "package.json @angular/core"
		}
		if slices.Contains(exact, "templates") && (f.Adapter == "laravel-std" || f.Adapter == "laravel-modules" || f.Adapter == "django" || f.Adapter == "aspnet") {
			return "templates", f.By + " (server-rendered templates)"
		}
		// an exact adapter of the other side (a Node backend with react in its package.json): this side reads it as generic
		return "generic", f.By + " (" + f.Label + ", no exact adapter on this side: generic)"
	}
	return native, "default: no marker"
}

func (c *Tool) stack() Stack {
	fb, ff, bad := forced(os.Getenv("WEBSCOPE_STACK"))
	s := Stack{}
	var b, f string
	b, s.BackBy = resolve(c.Backend, fb, "laravel-modules", "laravel-std", "express", "nest", "django", "fastapi", "aspnet", "spring")
	f, s.FrontBy = resolve(c.Front, ff, "vue-modules", "vue-std", "react", "next", "nuxt", "angular", "templates")
	s.Back, s.Front = Backend(laravelModules{}), Frontend(vueModules{})
	switch b {
	case "generic":
		s.Back = genericBack{}
	case "laravel-std":
		s.Back = laravelStd{}
	case "express":
		s.Back = expressBack{}
	case "nest":
		s.Back = nestBack{}
	case "django":
		s.Back = djangoBack{}
	case "fastapi":
		s.Back = fastapiBack{}
	case "aspnet":
		s.Back = aspnetBack{}
	case "spring":
		s.Back = springBack{}
	}
	switch f {
	case "generic":
		s.Front = genericFront{}
	case "vue-std":
		s.Front = vueStd{}
	case "react":
		s.Front = reactStd{}
	case "next":
		s.Front = nextStd{}
	case "nuxt":
		s.Front = nuxtStd{}
	case "angular":
		s.Front = angularStd{}
	case "templates":
		s.Front = templatesStd{}
	}
	if bad != "" {
		s.Note = "WEBSCOPE_STACK " + echo(bad) + " is not <laravel-modules|laravel-std|express|nest|django|fastapi|aspnet|spring|generic>/<vue-modules|vue-std|react|next|nuxt|angular|templates|generic>: sides it does not name were detected"
	}
	return s
}
