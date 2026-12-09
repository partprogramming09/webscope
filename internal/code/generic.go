package code

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

// genericBack and genericFront read any stack by text: a regex per framework over the source files. Every answer is an estimate: no code runs and
// a route built at run time is not seen.
type genericBack struct{}

func (genericBack) Name() string { return "generic" }
func (genericBack) Exact() bool  { return false }
func (genericBack) Exts() []string {
	return []string{".js", ".mjs", ".cjs", ".ts", ".py", ".java", ".kt", ".cs", ".php"}
}

// A rule's regex gives the verb in group 1 (empty: see verbFrom) and the path in group 2.
var routeRules = []struct {
	exts []string
	only string // file name the rule is limited to
	re   *regexp.Regexp
	verb string // verb when group 1 is empty
}{
	{[]string{".js", ".mjs", ".cjs", ".ts"}, "", regexp.MustCompile("\\b(?:app|router|\\w*Router|api|server)\\.(get|post|put|patch|delete)\\(\\s*['\"`]([^'\"`]*)['\"`]"), ""},
	{[]string{".ts"}, "", regexp.MustCompile(`@(Get|Post|Put|Patch|Delete)\(\s*(?:['"]([^'"]*)['"])?`), ""},
	{[]string{".py"}, "", regexp.MustCompile(`@\w+\.(get|post|put|patch|delete)\(\s*['"]([^'"]*)['"]`), ""},
	{[]string{".py"}, "", regexp.MustCompile(`\.route\(\s*()['"]([^'"]*)['"]`), "GET"},
	{[]string{".py"}, "urls.py", regexp.MustCompile(`\b(?:re_)?path\(\s*()r?['"]([^'"]*)['"]`), "ANY"},
	{[]string{".java", ".kt"}, "", regexp.MustCompile(`@(Get|Post|Put|Patch|Delete)Mapping(?:\(\s*(?:(?:value|path)\s*=\s*)?"([^"]*)")?`), ""},
	{[]string{".cs"}, "", regexp.MustCompile(`\[Http(Get|Post|Put|Patch|Delete)(?:\(\s*"([^"]*)")?`), ""},
	{[]string{".php"}, "", regexp.MustCompile(`Route::(get|post|put|patch|delete)\(\s*['"]([^'"]*)['"]`), ""},
}

var (
	classPrefix = regexp.MustCompile(`@Controller\(\s*['"]([^'"]*)|@RequestMapping\(\s*(?:(?:value|path)\s*=\s*)?"([^"]*)|\[Route\("([^"]*)"\)\]`)
	flaskMethod = regexp.MustCompile(`methods\s*=\s*\[\s*['"](\w+)`)
	colonParam  = regexp.MustCompile(`(^|/):(\w+)`)
	angleParam  = regexp.MustCompile(`<(?:\w+:)?(\w+)>`)
)

// Routes keeps the action as "absolute file:line"; mapBack makes it relative.
func (genericBack) Routes(files []string, _ fsx.Lines) []backRoute {
	var routes []backRoute
	files = slices.Clone(files)
	slices.Sort(files)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		ext, prefix, seen := filepath.Ext(f), "", false
		if m := classPrefix.FindStringSubmatch(string(raw)); m != nil {
			prefix = m[1] + m[2] + m[3]
			seen = m[2] != "" || strings.Contains(m[0], "RequestMapping")
		}
		for n, line := range strings.Split(string(raw), "\n") {
			if seen && strings.Contains(line, "@RequestMapping(") { // the class one is a prefix, not a route
				seen = false
				continue
			}
			for _, r := range routeRules {
				m := r.re.FindStringSubmatch(line)
				if m == nil || !slices.Contains(r.exts, ext) || (r.only != "" && filepath.Base(f) != r.only) || (ext == ".php" && filepath.Base(filepath.Dir(f)) != "routes") {
					continue
				}
				verb := strings.ToUpper(m[1])
				if verb == "" {
					verb = r.verb
					if v := flaskMethod.FindStringSubmatch(line); v != nil {
						verb = strings.ToUpper(v[1])
					}
				}
				uri := genericURI(prefix, m[2])
				routes = append(routes, backRoute{verb, uri, fmt.Sprintf("%s:%d", f, n+1)})
				break
			}
		}
	}
	return routes
}

// genericURI joins the class prefix and the path and writes each parameter (`:id`, `<int:id>`, `{id}`) as `{}`.
func genericURI(prefix, path string) string {
	full := strings.Trim(strings.Trim(prefix, "/")+"/"+strings.Trim(path, "/"), "/")
	full = angleParam.ReplaceAllString(colonParam.ReplaceAllString(full, "$1{$2}"), "{$1}")
	return normalize(full)
}

type genericFront struct{}

func (genericFront) Name() string { return "generic" }
func (genericFront) Exact() bool  { return false }

var (
	genericRoutePath = regexp.MustCompile(`\bpath\s*[:=]\s*['"]([^'"]+)['"]`)
	genericRouteView = regexp.MustCompile(`(?:element\s*=\s*\{\s*<|component\s*[:=]\s*\{?\s*)(\w+)`)
	genericFetch     = regexp.MustCompile("\\b(?:\\$fetch|useFetch|fetch)\\(\\s*(?:`([^`]+)`|'([^']+)'|\"([^\"]+)\")")
	fetchMethod      = regexp.MustCompile(`method\s*:\s*['"](\w+)['"]`)
	axiosInstance    = regexp.MustCompile(`(\w+)\s*=\s*axios\.create\(`)
	urlHead          = regexp.MustCompile(`^(?:\$\{[^}]*\}|https?://[^/]+)`)
)

// Modules groups the files under base the way the Vue adapter does (its first two folders). Screens come from files named like routes or from
// <Route>; calls are fetch, axios, http and the instances made with axios.create.
func (genericFront) Modules(base string) (map[string]*frontModule, []string, error) {
	files, _, err := fsx.WalkFiles(base, func(n string) bool {
		return slices.Contains([]string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".vue", ".svelte"}, filepath.Ext(n))
	})
	if err != nil {
		return nil, nil, err
	}
	slices.Sort(files)
	texts := map[string]string{}
	clients := []string{"axios", "http", "httpClient", "api"}
	for _, f := range files {
		if raw, err := os.ReadFile(f); err == nil {
			texts[f] = string(raw)
			for _, m := range axiosInstance.FindAllStringSubmatch(texts[f], -1) {
				clients = append(clients, regexp.QuoteMeta(m[1]))
			}
		}
	}
	verbCall := regexp.MustCompile("\\b(?:" + strings.Join(clients, "|") + ")\\.(get|post|put|patch|delete)(?:<[^>]*>)?\\(\\s*(?:`([^`]+)`|'([^']+)'|\"([^\"]+)\")")
	mods := map[string]*frontModule{}
	var names []string
	for _, f := range files {
		text, ok := texts[f]
		if !ok {
			continue
		}
		rel, _ := filepath.Rel(base, f)
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		name := parts[0]
		if len(parts) > 2 {
			name = parts[0] + "/" + parts[1]
		}
		m := mods[name]
		if m == nil {
			m = &frontModule{}
			mods[name], names = m, append(names, name)
		}
		routesFile := strings.Contains(strings.ToLower(filepath.Base(f)), "rout")
		for n, line := range strings.Split(text, "\n") {
			if p := genericRoutePath.FindStringSubmatch(line); p != nil && (routesFile || strings.Contains(line, "<Route")) {
				r := frontRoute{path: p[1], name: "-", view: "-", at: fmt.Sprintf("%s:%d", rel, n+1)}
				if v := genericRouteView.FindStringSubmatch(line); v != nil {
					r.view = v[1]
				}
				m.routes = append(m.routes, r)
			}
		}
		add := func(verb, url string, at int) {
			url = urlHead.ReplaceAllString(url, "")
			m.calls = append(m.calls, fmt.Sprintf("%s %s  %s:%d", verb, url, rel, lineAt(text, at)))
		}
		for _, h := range verbCall.FindAllStringSubmatchIndex(text, -1) {
			for g := 4; g <= 8; g += 2 {
				if h[g] >= 0 {
					add(strings.ToUpper(text[h[2]:h[3]]), text[h[g]:h[g+1]], h[0])
				}
			}
		}
		for _, h := range genericFetch.FindAllStringSubmatchIndex(text, -1) {
			verb := "GET"
			if v := fetchMethod.FindStringSubmatch(text[h[1]:min(len(text), h[1]+200)]); v != nil {
				verb = strings.ToUpper(v[1])
			}
			for g := 2; g <= 6; g += 2 {
				if h[g] >= 0 {
					add(verb, text[h[g]:h[g+1]], h[0])
				}
			}
		}
	}
	return mods, names, nil
}

// mapBackGeneric is map_back for a backend with no exact adapter: the routes the text shows, matched by the query, with the front calls that reach
// each one. It never names a controller, service or table: that needs the exact adapter.
func (c *Tool) mapBackGeneric(st Stack, query, reqMethod string, captured bool) (string, error) {
	base, froot, err := c.frontBase()
	noFront := c.Front == ""
	if err != nil && !noFront {
		return "", err
	}
	files, root, err := fsx.SourceFiles(c.Backend, st.Back.Exts())
	if err != nil {
		return "", err
	}
	routes := st.Back.Routes(files, fsx.Lines{})
	mods, names := map[string]*frontModule{}, []string(nil)
	if !noFront {
		if mods, names, err = st.Front.Modules(base); err != nil {
			return "", err
		}
	}
	frontRel, _ := filepath.Rel(froot, base)
	calls := map[string][]string{}
	for _, n := range names {
		for _, call := range mods[n].calls {
			head, where, _ := strings.Cut(call, "  ")
			method, url, _ := strings.Cut(head, " ")
			k := method + " " + callKey(url)
			calls[k] = append(calls[k], filepath.ToSlash(filepath.Join(frontRel, where)))
		}
	}
	out := []string{fmt.Sprintf("Backend of «%s»: routes found in the source text of the backend (%s adapter, estimate: no code runs). Next: read the file at the line.", echo(query), st.Back.Name())}
	if noFront {
		out = append(out, "WEBSCOPE_FRONT is not set: the answer has backend routes only, with no front calls")
	}
	hits := 0
	for _, r := range routes {
		fit := strings.Contains(r.uri, query) || matches(query, r.uri) || matches(query, backendModule(r.action))
		if captured {
			fit = (reqMethod == "" || r.method == reqMethod || r.method == "ANY") && uriFits(r.uri, query)
		}
		if !fit {
			continue
		}
		hits++
		at, _ := filepath.Rel(root, r.action[:strings.LastIndex(r.action, ":")])
		l := fmt.Sprintf("api %s %s -> %s:%s (estimate)", r.method, r.uri, filepath.ToSlash(at), r.action[strings.LastIndex(r.action, ":")+1:])
		if cross := calls[r.method+" "+r.uri]; len(cross) > 0 {
			l += "  <- " + strings.Join(cross[:min(2, len(cross))], ", ")
		}
		out = append(out, l)
	}
	if hits == 0 {
		out = append(out, fmt.Sprintf("no route matches «%s» in the source text. Next: try a part of the API address", echo(query)))
	}
	return capOut(strings.Join(out, "\n")), nil
}
