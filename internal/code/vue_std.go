package code

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

// vueStd is the exact frontend adapter of a standard Vue project: vue-router routes outside src/modules, under the root or its src folder.
type vueStd struct{}

func (vueStd) Name() string { return "vue-std" }
func (vueStd) Exact() bool  { return true }

// Modules reads the routes of the router files or of any file that calls createRouter, each into the module of its first path segment (/orders/:id
// is orders and / is home). Calls and composables/stores go to the module whose name they hold in their file path or URL, else to shared.
func (vueStd) Modules(base string) (map[string]*frontModule, []string, error) {
	return stdModules(base, vueRoutes)
}

// stdModules is the skeleton shared by the exact frontend adapters: the .js .ts .vue .jsx and .tsx files under src (or the root), the routes
// routesOf reads from each file in the module of the route's first segment, and the calls, composables and stores in the module of their file or URL.
func stdModules(base string, routesOf func(rel, text string) []frontRoute) (map[string]*frontModule, []string, error) {
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real // the walk returns resolved paths: file paths print relative to the same folder
	}
	root := base
	// a Next or Nuxt project can keep app/ or pages/ at the root next to a src folder for other code: then the root is read
	_, appErr := os.Stat(filepath.Join(base, "app"))
	_, pagesErr := os.Stat(filepath.Join(base, "pages"))
	if d, err := filepath.EvalSymlinks(filepath.Join(base, "src")); err == nil && strings.HasPrefix(d, base+string(filepath.Separator)) && appErr != nil && pagesErr != nil {
		root = d
	}
	files, _, err := fsx.WalkFiles(root, func(n string) bool {
		return slices.Contains([]string{".js", ".ts", ".vue", ".jsx", ".tsx"}, filepath.Ext(n))
	})
	if err != nil {
		return nil, nil, err
	}
	slices.Sort(files)
	texts := map[string]string{}
	for _, f := range files {
		if raw, err := os.ReadFile(f); err == nil {
			texts[f] = string(raw)
		}
	}
	mods := map[string]*frontModule{}
	var names []string
	ensure := func(name string) *frontModule {
		if name == "" {
			name = "shared"
		}
		m := mods[name]
		if m == nil {
			m = &frontModule{}
			mods[name] = m
			names = append(names, name)
		}
		return m
	}
	relOf := func(f string) string {
		rel, _ := filepath.Rel(base, f)
		return filepath.ToSlash(rel)
	}
	for _, f := range files {
		text, ok := texts[f]
		if !ok {
			continue
		}
		rel := relOf(f)
		for _, r := range routesOf(rel, text) {
			m := ensure(routeModule(r.path))
			m.routes = append(m.routes, r)
		}
	}
	read := scanCalls(texts)
	for _, f := range files {
		text, ok := texts[f]
		if !ok {
			continue
		}
		rel := relOf(f)
		for _, h := range read(text) {
			m := ensure(moduleOf(rel, h.url, names))
			m.calls = append(m.calls, fmt.Sprintf("%s %s  %s:%d", h.verb, h.url, rel, lineAt(text, h.at)))
		}
		parts := strings.Split(rel, "/")
		if slicesContains(parts, "composables") {
			m := ensure(moduleOf(rel, "", names))
			m.composables = append(m.composables, rel)
		}
		if slicesContains(parts, "stores") {
			m := ensure(moduleOf(rel, "", names))
			m.stores = append(m.stores, rel)
		}
	}
	return mods, names, nil
}

// vueRoutes reads the { path, name, component } blocks of a vue-router file.
func vueRoutes(rel, text string) []frontRoute {
	if !routerFile(rel, text) {
		return nil
	}
	var out []frontRoute
	blocks := strings.Split(text, "{")
	before := strings.Count(blocks[0], "\n")
	for _, b := range blocks[1:] {
		if p := routePath.FindStringSubmatchIndex(b); p != nil {
			r := frontRoute{path: b[p[2]:p[3]], name: "-", view: "-", at: fmt.Sprintf("%s:%d", rel, before+1+strings.Count(b[:p[0]], "\n"))}
			if n := routeName.FindStringSubmatch(b); n != nil {
				r.name = n[1]
			}
			if v := routeView.FindStringSubmatch(b); v != nil {
				r.view = v[1]
			} else if v := genericRouteView.FindStringSubmatch(b); v != nil {
				r.view = v[1]
			}
			out = append(out, r)
		}
		before += strings.Count(b, "\n")
	}
	return out
}

// routerFile is a .js/.ts file under a router folder, or any file that calls createRouter.
func routerFile(rel, text string) bool {
	if strings.Contains(text, "createRouter") {
		return true
	}
	js := strings.HasSuffix(rel, ".js") || strings.HasSuffix(rel, ".ts")
	return js && slicesContains(strings.Split(rel, "/"), "router")
}

// routeModule is the first segment of a route path; a leading parameter names no module, so it is skipped, as are (group) folders, and the root
// route is home.
func routeModule(path string) string {
	for _, s := range strings.Split(strings.Trim(path, "/"), "/") {
		if s == "" || (strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")) {
			continue
		}
		if s[0] == '{' || s[0] == ':' || s[0] == '[' {
			continue
		}
		return s
	}
	return "home"
}

// moduleOf names the module whose name appears in the file path or in the URL; with none, the folder after a modules folder of the path (an app
// with no router often groups its code that way), else shared.
func moduleOf(rel, url string, names []string) string {
	lowRel, lowURL := strings.ToLower(rel), strings.ToLower(url)
	for _, n := range names {
		if n != "shared" && (strings.Contains(lowRel, strings.ToLower(n)) || strings.Contains(lowURL, strings.ToLower(n))) {
			return n
		}
	}
	parts := strings.Split(rel, "/")
	if i := slices.Index(parts, "modules"); i >= 0 && i+2 < len(parts) {
		return parts[i+1]
	}
	return "shared"
}
