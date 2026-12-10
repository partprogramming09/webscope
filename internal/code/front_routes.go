package code

import (
	"fmt"
	"regexp"
	"strings"
)

// reactStd is the exact frontend adapter of a React project: react-router routes written as JSX or as route objects.
type reactStd struct{}

func (reactStd) Name() string { return "react" }
func (reactStd) Exact() bool  { return true }
func (reactStd) Modules(base string) (map[string]*frontModule, []string, error) {
	return stdModules(base, reactRoutes)
}

// nextStd is the exact frontend adapter of a Next project: a route is a file under app or pages, at the root or in src.
type nextStd struct{}

func (nextStd) Name() string { return "next" }
func (nextStd) Exact() bool  { return true }
func (nextStd) Modules(base string) (map[string]*frontModule, []string, error) {
	return stdModules(base, nextRoutes)
}

// nuxtStd is the exact frontend adapter of a Nuxt project: a route is a .vue file under pages, at the root or under app (Nuxt 4).
type nuxtStd struct{}

func (nuxtStd) Name() string { return "nuxt" }
func (nuxtStd) Exact() bool  { return true }
func (nuxtStd) Modules(base string) (map[string]*frontModule, []string, error) {
	return stdModules(base, nuxtRoutes)
}

var (
	jsxRoute     = regexp.MustCompile(`<Route\b[^>]*?\bpath=(?:"([^"]*)"|'([^']*)'|` + "`([^`]*)`" + `)[^>]*>`)
	routeObject  = regexp.MustCompile(`\{[^{}]*\bpath:\s*['"]([^'"]+)['"][^{}]*\}`)
	routeViewRef = regexp.MustCompile(`element(?:=\{|\s*:\s*)<\s*([A-Za-z_$][\w$.]*)|Component\s*:\s*([A-Za-z_$][\w$.]*)`)
)

// reactRoutes reads the <Route path="..." element={<X />} /> tags of any file and the { path, element|Component } objects of the files that call
// createBrowserRouter, createHashRouter or useRoutes. A child relative path (':id') is kept as written.
func reactRoutes(rel, text string) []frontRoute {
	var out []frontRoute
	add := func(path, view string, at int) {
		if path != "" {
			out = append(out, frontRoute{path: path, name: "-", view: view, at: fmt.Sprintf("%s:%d", rel, lineAt(text, at))})
		}
	}
	for _, m := range jsxRoute.FindAllStringSubmatchIndex(text, -1) {
		path := ""
		for g := 2; g <= 6; g += 2 {
			if m[g] >= 0 {
				path = text[m[g]:m[g+1]]
			}
		}
		add(path, reactView(text[m[0]:m[1]]), m[0])
	}
	if strings.Contains(text, "createBrowserRouter") || strings.Contains(text, "createHashRouter") || strings.Contains(text, "useRoutes") {
		for _, m := range routeObject.FindAllStringSubmatchIndex(text, -1) {
			add(text[m[2]:m[3]], reactView(text[m[0]:m[1]]), m[0])
		}
	}
	return out
}

// reactView is the component named by element: <X /> or Component: X.
func reactView(s string) string {
	if m := routeViewRef.FindStringSubmatch(s); m != nil {
		if m[1] != "" {
			return m[1]
		}
		return m[2]
	}
	return "-"
}

// nextRoutes is a route when the file is app/**/page.{js,jsx,ts,tsx} or pages/**; pages/api and the pages framework files are not screens.
func nextRoutes(rel, _ string) []frontRoute {
	if path, ok := nextPath(rel); ok {
		return []frontRoute{{path: path, name: "-", view: rel, at: rel + ":1"}}
	}
	return nil
}

// nuxtRoutes is a route when the file is a .vue file under pages or app/pages.
func nuxtRoutes(rel, _ string) []frontRoute {
	if path, ok := nuxtPath(rel); ok {
		return []frontRoute{{path: path, name: "-", view: rel, at: rel + ":1"}}
	}
	return nil
}

// section finds the folder that holds the routes: at the root, or under src (Next) or app (Nuxt 4).
func section(rel, name, under string) ([]string, bool) {
	segs := strings.Split(rel, "/")
	for i, s := range segs {
		if s != name {
			continue
		}
		if i == 0 || (i == 1 && (segs[0] == "src" || segs[0] == under)) {
			return segs[i+1:], true
		}
	}
	return nil, false
}

func nextPath(rel string) (string, bool) {
	if rest, ok := section(rel, "pages", ""); ok {
		name, ext := splitExt(rest[len(rest)-1])
		if !isJSExt(ext) || rest[0] == "api" || name == "_app" || name == "_document" || name == "_error" {
			return "", false
		}
		if name == "index" {
			rest = rest[:len(rest)-1]
		} else {
			rest = append(rest[:len(rest)-1:len(rest)-1], name)
		}
		return routeOf(rest), true
	}
	if rest, ok := section(rel, "app", ""); ok {
		name, ext := splitExt(rest[len(rest)-1])
		if name != "page" || !isJSExt(ext) {
			return "", false
		}
		return routeOf(rest[:len(rest)-1]), true
	}
	return "", false
}

func nuxtPath(rel string) (string, bool) {
	rest, ok := section(rel, "pages", "app")
	if !ok {
		return "", false
	}
	name, ext := splitExt(rest[len(rest)-1])
	if ext != ".vue" {
		return "", false
	}
	if name == "index" {
		rest = rest[:len(rest)-1]
	} else {
		rest = append(rest[:len(rest)-1:len(rest)-1], name)
	}
	return routeOf(rest), true
}

// routeOf joins the folder segments of a file route, dropping (group) folders and turning [id], [...slug] and [[...slug]] into {id} and {slug}.
func routeOf(segs []string) string {
	var out []string
	for _, s := range segs {
		if s == "" || (strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")) {
			continue
		}
		out = append(out, dynamicSegment(s))
	}
	if len(out) == 0 {
		return "/"
	}
	return "/" + strings.Join(out, "/")
}

func dynamicSegment(s string) string {
	if !strings.HasPrefix(s, "[") {
		return s
	}
	t := strings.Trim(s, "[]")
	t = strings.TrimLeft(t, ".")
	if t == "" {
		return s
	}
	return "{" + t + "}"
}

func splitExt(name string) (string, string) {
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return name, ""
	}
	return name[:i], name[i:]
}

func isJSExt(ext string) bool {
	switch ext {
	case ".js", ".jsx", ".ts", ".tsx":
		return true
	}
	return false
}
