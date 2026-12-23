package code

import (
	"errors"
	"fmt"
	"github.com/partprogramming09/webscope/internal/fsx"
	"github.com/partprogramming09/webscope/internal/input"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	routeCall   = regexp.MustCompile(`(?s)Route::(get|post|put|patch|delete|apiResource)\(\s*'([^']*)'\s*,\s*\[?\s*([\w\\]+)::class(?:\s*,\s*'(\w+)')?[^;]*;`)
	matchCall   = regexp.MustCompile(`(?s)Route::match\(\s*(\[[^\]]*\]|'\w+'|"\w+")\s*,\s*'([^']*)'\s*,\s*\[?\s*([\w\\]+)::class(?:\s*,\s*'(\w+)')?[^;]*;`)
	matchVerb   = regexp.MustCompile(`(?i)['"](get|post|put|patch|delete|options)['"]`)
	routePrefix = regexp.MustCompile(`(?s)Route::prefix\('([^']+)'\)[^;{]*?->group\(\s*function\s*\(\)\s*\{`)
	useRe       = regexp.MustCompile(`(?m)^use ([\w\\]+);`)
	limitRe     = regexp.MustCompile(`->(only|except)\(\[([^\]]*)\]\)`)
	paramRe     = regexp.MustCompile(`\$\{[^}]*\}|\{[^}]*\}`)
	camelRe     = regexp.MustCompile(`([a-z])([A-Z])`)
	wordRe      = regexp.MustCompile(`[a-z]+`)
	tableRe     = regexp.MustCompile(`\$table\s*=\s*['"]([^'"]+)['"]`)
	resource    = []struct{ name, verb, suffix string }{{"index", "GET", ""}, {"store", "POST", ""}, {"show", "GET", "/{}"}, {"update", "PUT", "/{}"}, {"destroy", "DELETE", "/{}"}}
)

// laravelModules is the exact backend adapter: Routes/*.php under app/Modules.
type laravelModules struct{}

func (laravelModules) Name() string   { return "laravel-modules" }
func (laravelModules) Exact() bool    { return true }
func (laravelModules) Exts() []string { return []string{".php"} }
func (laravelModules) Routes(files []string, all fsx.Lines) []backRoute {
	return fileRoutes(files, all, moduleRouteFile, false)
}

// backRoute is a route of the backend; action is "Class@method".
type backRoute struct{ method, uri, action, name string }

// normalize is an address without `api/`, without `?`, without the outer `/` and with each parameter as `{}`.
func normalize(uri string) string {
	uri, _, _ = strings.Cut(uri, "?")
	return strings.TrimPrefix(strings.Trim(paramRe.ReplaceAllString(uri, "{}"), "/"), "api/")
}

// callKey is the address of a front call as a route is written: parameters as {}, and a URL that ends in a slash (axios.get('quotes/' + id): an id is
// added after it) means `quotes/{}`, not `quotes`.
func callKey(url string) string {
	n := normalize(url)
	if base, _, _ := strings.Cut(url, "?"); n != "" && strings.HasSuffix(base, "/") {
		n += "/{}"
	}
	return n
}

// stem is the singular of an English word, enough to match `services` with `service`.
func stem(w string) string {
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		return w[:len(w)-3] + "y"
	case regexp.MustCompile(`(ss|us|is)$`).MatchString(w):
		return w
	case regexp.MustCompile(`(ses|xes|zes|ches|shes)$`).MatchString(w):
		return w[:len(w)-2]
	case strings.HasSuffix(w, "s") && len(w) > 3:
		return w[:len(w)-1]
	}
	return w
}

// tokens are the singular lowercase words of a name in any style (`Configs/ServiceTypes`, `service-types`).
func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(camelRe.ReplaceAllString(s, "$1 $2")), -1) {
		out[stem(w)] = true
	}
	return out
}

// matches says whether every word of query is a word of name.
func matches(query, name string) bool {
	q, n := tokens(query), tokens(name)
	for w := range q {
		if !n[w] {
			return false
		}
	}
	return len(q) > 0
}

// backendModule is `Area/Module` of a controller class `App\Modules\Area\Module\Controllers\X@m`, or "".
func backendModule(action string) string {
	parts := strings.Split(strings.SplitN(action, "@", 2)[0], `\`)
	for i, p := range parts {
		if p == "Modules" && i+2 < len(parts) {
			return parts[i+1] + "/" + parts[i+2]
		}
	}
	return ""
}

// moduleRouteFile selects the Routes/*.php files under app/Modules of a laravel-modules project.
func moduleRouteFile(f string) bool {
	return filepath.Base(filepath.Dir(f)) == "Routes" && strings.Contains(filepath.ToSlash(f), "/app/Modules/")
}

// fileRoutes deduces the routes of the files pick selects; nothing is executed.
// shortcut: parameters as `{}`, `api/` assumed. std adds the forms of a standard Laravel project: Route::group(['prefix' => …]),
// Route::controller(X::class)->group(...) and Route::resource (with create and edit).
func fileRoutes(files []string, all fsx.Lines, pick func(string) bool, std bool) []backRoute {
	var routes []backRoute
	for _, p := range placedRoutes(files, pick, std) {
		routes = append(routes, p.backRoute)
	}
	return routes
}

// placedRoute is a route with the file that declares it and the offset of its Route:: there.
type placedRoute struct {
	backRoute
	file string
	at   int
}

func placedRoutes(files []string, pick func(string) bool, std bool) []placedRoute {
	var routes []placedRoute
	slices.Sort(files)
	for _, f := range files {
		if !pick(f) {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		text := string(raw)
		uses := map[string]string{}
		for _, m := range useRe.FindAllStringSubmatch(text, -1) {
			uses[m[1][strings.LastIndex(m[1], `\`)+1:]] = m[1]
		}
		type span struct {
			a, b       int
			prefix     string
			controller string
		}
		var spans []span
		addSpan := func(m []int, prefix, controller string) {
			level, j := 1, m[1]
			for j < len(text) && level > 0 {
				switch text[j] {
				case '{':
					level++
				case '}':
					level--
				}
				j++
			}
			spans = append(spans, span{m[0], j, strings.Trim(prefix, "/"), controller})
		}
		for _, m := range routePrefix.FindAllStringSubmatchIndex(text, -1) {
			addSpan(m, text[m[2]:m[3]], "")
		}
		if std {
			for _, m := range prefixGroup.FindAllStringSubmatchIndex(text, -1) {
				prefix := ""
				if p := prefixKey.FindStringSubmatch(text[m[2]:m[3]]); p != nil {
					prefix = p[1]
				}
				addSpan(m, prefix, "")
			}
			for _, m := range controllerGroup.FindAllStringSubmatchIndex(text, -1) {
				addSpan(m, "", text[m[2]:m[3]])
			}
		}
		slices.SortStableFunc(spans, func(a, b span) int { return a.a - b.a })
		full := func(cls string) string {
			if f, ok := uses[cls[strings.LastIndex(cls, `\`)+1:]]; ok {
				return f
			}
			return cls
		}
		context := func(pos int) (parts []string, controller string) {
			for _, s := range spans {
				if s.a < pos && pos < s.b {
					if s.prefix != "" || !std {
						parts = append(parts, s.prefix)
					}
					if s.controller != "" {
						controller = full(s.controller)
					}
				}
			}
			return
		}
		type foundRoute struct {
			at int
			r  backRoute
		}
		var found []foundRoute
		add := func(at int, rs ...backRoute) {
			for _, r := range rs {
				found = append(found, foundRoute{at, r})
			}
		}
		for _, m := range routeCall.FindAllStringSubmatchIndex(text, -1) {
			kind, uri, cls, method := text[m[2]:m[3]], strings.Trim(text[m[4]:m[5]], "/"), full(text[m[6]:m[7]]), ""
			if m[8] >= 0 {
				method = text[m[8]:m[9]]
			}
			parts, _ := context(m[0])
			if uri != "" {
				parts = append(parts, uri)
			}
			fullURI := strings.Join(parts, "/")
			if kind == "apiResource" {
				add(m[0], limited(text[m[0]:m[1]], cls, fullURI, resource)...)
				continue
			}
			if method == "" {
				method = "__invoke"
			}
			add(m[0], backRoute{method: strings.ToUpper(kind), uri: normalize(fullURI), action: cls + "@" + method, name: routeNameAt(text, m[0])})
		}
		for _, m := range matchCall.FindAllStringSubmatchIndex(text, -1) { // Route::match(['put', 'post'], …): one route per verb
			parts, _ := context(m[0])
			if uri := strings.Trim(text[m[4]:m[5]], "/"); uri != "" {
				parts = append(parts, uri)
			}
			method := "__invoke"
			if m[8] >= 0 {
				method = text[m[8]:m[9]]
			}
			for _, v := range matchVerb.FindAllStringSubmatch(text[m[2]:m[3]], -1) {
				add(m[0], backRoute{method: strings.ToUpper(v[1]), uri: normalize(strings.Join(parts, "/")), action: full(text[m[6]:m[7]]) + "@" + method, name: routeNameAt(text, m[0])})
			}
		}
		if std {
			for _, m := range resourceCall.FindAllStringSubmatchIndex(text, -1) {
				cls := full(text[m[4]:m[5]])
				parts, _ := context(m[0])
				if uri := strings.Trim(text[m[2]:m[3]], "/"); uri != "" {
					parts = append(parts, uri)
				}
				add(m[0], limited(text[m[0]:m[1]], cls, strings.Join(parts, "/"), stdResource)...)
			}
			for _, m := range methodCall.FindAllStringSubmatchIndex(text, -1) {
				parts, controller := context(m[0])
				if controller == "" {
					continue
				}
				if uri := strings.Trim(text[m[4]:m[5]], "/"); uri != "" {
					parts = append(parts, uri)
				}
				add(m[0], backRoute{method: strings.ToUpper(text[m[2]:m[3]]), uri: normalize(strings.Join(parts, "/")), action: controller + "@" + text[m[6]:m[7]], name: routeNameAt(text, m[0])})
			}
		}
		slices.SortStableFunc(found, func(a, b foundRoute) int { return a.at - b.at })
		for _, r := range found {
			routes = append(routes, placedRoute{r.r, f, r.at})
		}
	}
	return routes
}

// routeFiles names the files an exact backend adapter reads its routes from, for the answers that cite them.
func routeFiles(b Backend) string {
	if b.Name() == "laravel-std" {
		return "routes/api.php and routes/web.php"
	}
	return "Routes/*.php"
}

// limited expands a resource declaration into the routes its only/except keeps.
func limited(statement, cls, uri string, table []struct{ name, verb, suffix string }) []backRoute {
	limit := limitRe.FindStringSubmatch(statement)
	names := map[string]bool{}
	if limit != nil {
		for _, n := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(limit[2], -1) {
			names[n[1]] = true
		}
	}
	base := strings.ReplaceAll(strings.Trim(uri, "/"), "/", ".")
	var out []backRoute
	for _, r := range table {
		if limit == nil || names[r.name] == (limit[1] == "only") {
			rName := ""
			if base != "" {
				rName = base + "." + r.name
			}
			out = append(out, backRoute{method: r.verb, uri: normalize(uri + r.suffix), action: cls + "@" + r.name, name: rName})
		}
	}
	return out
}

var laravelRouteNameRe = regexp.MustCompile(`->\s*name\(\s*['"]([^'"]+)['"]\s*\)`)

// routeNameAt reads ->name('...') in the same PHP route statement starting at pos, skipping semicolons inside parentheses or braces.
func routeNameAt(text string, pos int) string {
	end := min(len(text), pos+2048)
	seg := text[pos:end]
	pDepth, bDepth := 0, 0
	for i := 0; i < len(seg); i++ {
		switch seg[i] {
		case '\'', '"':
			q := seg[i]
			for i++; i < len(seg); i++ {
				if seg[i] == '\\' {
					i++
					continue
				}
				if seg[i] == q {
					break
				}
			}
		case '(':
			pDepth++
		case ')':
			if pDepth > 0 {
				pDepth--
			}
		case '{':
			bDepth++
		case '}':
			if bDepth > 0 {
				bDepth--
			}
		case ';':
			if pDepth == 0 && bDepth == 0 {
				seg = seg[:i]
				i = len(seg)
			}
		}
	}
	if m := laravelRouteNameRe.FindStringSubmatch(seg); m != nil {
		return m[1]
	}
	return ""
}

// fileOf is the PHP file of the class `App\…\Name`, or "" if it does not exist, is not a plain file, is too big, is a .env, is under a folder
// the walk skips, or once its symbolic links are resolved is not under root (root is already the real path of the backend).
func fileOf(root, cls string) string {
	rel := strings.ReplaceAll(strings.Replace(cls, `App\`, "app/", 1), `\`, "/") + ".php"
	if skipped(rel) {
		return ""
	}
	real, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil || !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return ""
	}
	if inside, err := filepath.Rel(root, real); err != nil || skipped(filepath.ToSlash(inside)) { // the links are resolved: the same rules apply to where they lead
		return ""
	}
	if fi, err := os.Stat(real); err != nil || !fi.Mode().IsRegular() || fi.Size() > fsx.MaxBytes {
		return ""
	}
	return real
}

// skipped says whether a path relative to the root goes through a folder the walk skips, an empty or ".." part, or is a .env, in any letter case.
func skipped(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if l := strings.ToLower(part); part == "" || part == ".." || fsx.SkipDirs[l] || strings.HasPrefix(l, ".env") {
			return true
		}
	}
	return false
}

func importsOf(file, folder string) []string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^use ([\w\\]*\\`+folder+`\\[\w\\]+)(?: as \w+)?;`).FindAllStringSubmatch(string(raw), -1) {
		out = append(out, m[1])
	}
	return out
}

// routePathHas is true when query, with a slash in it, is part of the path of a route of the module (compared without case and without the slashes at its ends):
// the path of a screen, such as sales-tariffs/bulk-upload, names the module that owns it though the name of the module has nothing of it.
func routePathHas(m *frontModule, query string) bool {
	q := strings.ToLower(strings.Trim(query, "/"))
	if m == nil || !strings.Contains(q, "/") {
		return false
	}
	for _, r := range m.routes {
		if strings.Contains(strings.ToLower(r.path), q) {
			return true
		}
	}
	return false
}

// minEndpointRoom is the share of a map_back answer, in bytes, that the endpoints keep on the first page.
const minEndpointRoom = 3000

// fitLines drops lines from the end of out until it fits budget bytes, always from the kind (service or model) that has more lines left, so both kinds
// stay, and says how many went.
func fitLines(out []string, budget int) []string {
	size := func(l []string) int { return len(strings.Join(l, "\n")) }
	if size(out) <= budget {
		return out
	}
	count := func(l []string, prefix string) int {
		return len(slices.DeleteFunc(slices.Clone(l), func(s string) bool { return !strings.HasPrefix(s, prefix) }))
	}
	kept, dropped := append([]string(nil), out...), 0
	for size(kept) > budget {
		prefix := "model "
		if count(kept, "service ") > count(kept, "model ") {
			prefix = "service "
		}
		i := slices.IndexFunc(kept, func(l string) bool { return strings.HasPrefix(l, prefix) })
		if i < 0 {
			break
		}
		for i+1 < len(kept) && strings.HasPrefix(kept[i+1], prefix) {
			i++
		}
		kept = slices.Delete(kept, i, i+1) // the last line of that kind
		dropped++
	}
	return append(kept, fmt.Sprintf("(… %d more services and models not shown: narrow the query)", dropped))
}

var (
	requestLine = regexp.MustCompile(`(?i)^(?:(get|post|put|patch|delete)\s+)?(?:https?://[^/\s]+)?/api/([^?#\s]*)`)
	// webLine is a request outside /api/ (routes/web.php, or a backend with no /api/ prefix): the method is required, so a plain "/orders" stays a
	// search by words.
	webLine = regexp.MustCompile(`(?i)^(get|post|put|patch|delete)\s+(?:https?://[^/\s]+)?/([^?#\s]+)`)
)

// requestPath is the address and method of a captured request ("GET http://host/api/quotes?page=2" gives "quotes", "GET"; "GET /orders/7" gives
// "orders/7", "GET"); any other query is returned as it came, with no method.
func requestPath(q string) (path, method string, captured bool) {
	if m := requestLine.FindStringSubmatch(strings.TrimSpace(q)); m != nil {
		return m[2], strings.ToUpper(m[1]), true
	}
	if m := webLine.FindStringSubmatch(strings.TrimSpace(q)); m != nil && !strings.EqualFold(m[2], "api") { // a bare /api is no route
		return m[2], strings.ToUpper(m[1]), true
	}
	return q, "", false
}

// uriFits reports whether a route address ("quotes/{quote}") is the one a request path ("quotes/42") went to.
func uriFits(uri, path string) bool {
	a, b := strings.Split(strings.Trim(uri, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && !strings.HasPrefix(a[i], "{") {
			return false
		}
	}
	return true
}

// mapBack is map_back: from the screens of the front to the endpoint, controller (with line), service, model and table.
func (c *Tool) mapBack(args map[string]any) (string, error) {
	query, reqMethod, captured := requestPath(input.Str(args, "query"))
	if query == "" {
		return "", errors.New("map_back needs a query: a front module or a part of an API address")
	}
	if c.Backend == "" {
		return "", errors.New("WEBSCOPE_BACKEND is not set")
	}
	st := c.stack()
	if !st.Back.Exact() {
		return c.mapBackGeneric(st, query, reqMethod, captured)
	}
	if isDirectBack(st.Back) {
		return c.mapBackNode(st, query, reqMethod, captured)
	}
	noFront := c.Front == ""
	base, froot, err := c.frontBase()
	if err != nil && !noFront {
		return "", err
	}
	files, root, err := fsx.PHPFiles(c.Backend)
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
	calls := map[string][]string{} // "METHOD uri" -> where
	for _, n := range names {
		for _, call := range mods[n].calls {
			head, where, _ := strings.Cut(call, "  ")
			method, url, _ := strings.Cut(head, " ")
			k := method + " " + callKey(url)
			calls[k] = append(calls[k], filepath.ToSlash(filepath.Join(frontRel, where)))
		}
	}
	out := []string{fmt.Sprintf("Backend of «%s»: from the frontend route to the endpoint (API address), controller, service and table. Next: read(controller, method).", echo(query)),
		"routes read from: files " + routeFiles(st.Back) + " (artisan is not run)"}
	if noFront {
		out = append(out, "WEBSCOPE_FRONT is not set: the answer has backend routes only, with no screens or front calls")
	}
	var chosen []backRoute
	in := func(r backRoute) bool {
		for _, x := range chosen {
			if x == r {
				return true
			}
		}
		return false
	}
	requested := map[string]bool{}
	var found []string
	var exact []backRoute // the endpoint a captured request went to
	if captured {
		for _, r := range routes {
			if (reqMethod == "" || r.method == reqMethod) && uriFits(r.uri, query) {
				exact = append(exact, r)
			}
		}
	}
	for _, n := range names {
		if len(exact) == 0 && (strings.Contains(n, query) || matches(query, n) || routePathHas(mods[n], query)) {
			found = append(found, n)
		}
	}
	for _, n := range found {
		out = append(out, "## front "+n)
		for _, r := range mods[n].routes {
			out = append(out, fmt.Sprintf("route %s -> %s  %s", r.path, r.view, filepath.ToSlash(filepath.Join(frontRel, r.at))))
		}
		for _, call := range mods[n].calls {
			head, _, _ := strings.Cut(call, "  ")
			_, url, _ := strings.Cut(head, " ")
			requested[callKey(url)] = true
		}
	}
	covered := map[string]bool{}
	for _, r := range routes {
		if len(exact) == 0 && (len(found) > 0 && requested[r.uri] || len(found) == 0 && (strings.Contains(r.uri, query) || matches(query, r.uri))) {
			chosen = append(chosen, r)
			covered[r.uri] = true
		}
	}
	for _, r := range routes {
		if len(exact) == 0 && !in(r) && (matches(query, r.uri) || matches(query, backendModule(r.action))) {
			chosen = append(chosen, r)
		}
	}
	if len(exact) > 0 {
		chosen = exact
		for _, r := range exact {
			covered[r.uri] = true
		}
	}
	out = append(out, "## backend")
	head, apis := out, []string{}
	out = nil
	var controllers, services, models []string
	add := func(list *[]string, v string) {
		if v != "" && !slicesContains(*list, v) {
			*list = append(*list, v)
		}
	}
	relOf := func(p string) string { r, _ := filepath.Rel(root, p); return filepath.ToSlash(r) }
	for _, r := range chosen {
		cls, method, _ := strings.Cut(r.action, "@")
		line := ""
		if f := fileOf(root, cls); f != "" {
			add(&controllers, f)
			n := 0
			if raw, err := os.ReadFile(f); err == nil {
				for i, l := range strings.Split(string(raw), "\n") {
					if strings.Contains(l, "function "+method+"(") {
						n = i + 1
						break
					}
				}
			}
			line = fmt.Sprintf("  %s:%d", relOf(f), n)
		}
		cross := calls[r.method+" "+r.uri]
		if len(cross) > 2 {
			cross = cross[:2]
		}
		l := fmt.Sprintf("api %s %s -> %s@%s%s", r.method, r.uri, cls[strings.LastIndex(cls, `\`)+1:], method, line)
		if len(cross) > 0 {
			l += "  <- " + strings.Join(cross, ", ")
		}
		apis = append(apis, l)
	}
	var orphan []string
	for u := range requested {
		if !covered[u] {
			orphan = append(orphan, u)
		}
	}
	slices.Sort(orphan)
	for _, u := range orphan {
		out = append(out, "api without a route in the backend: "+u)
	}
	for _, f := range controllers {
		for _, s := range importsOf(f, "Services") {
			add(&services, fileOf(root, s))
		}
		for _, m := range importsOf(f, "Models") {
			add(&models, fileOf(root, m))
		}
	}
	for _, f := range services {
		for _, m := range importsOf(f, "Models") {
			add(&models, fileOf(root, m))
		}
	}
	for _, f := range services {
		out = append(out, "service "+relOf(f))
	}
	for _, f := range models {
		t := "?"
		if raw, err := os.ReadFile(f); err == nil {
			if m := tableRe.FindStringSubmatch(string(raw)); m != nil {
				t = m[1]
			}
		}
		out = append(out, fmt.Sprintf("model %s -> table %s", relOf(f), t))
	}
	if len(chosen) == 0 && len(found) == 0 {
		return fmt.Sprintf("no module or route contains «%s». Next: query is the path of a front module (crm/quotes) or words of an API address (quote approve); the names in the code are in English, so a query in another language finds nothing", echo(query)), nil
	}
	if all, _ := args["uncut"].(bool); all { // flows and cases share the room themselves
		return strings.Join(append(append(head, apis...), out...), "\n"), nil
	}
	// The endpoints are the long part: when they do not fit, the last ones go and the services and tables stay.
	offset := 0
	if f, ok := args["offset"].(float64); ok && f > 0 {
		offset = min(int(f), len(apis))
	}
	if offset > 0 { // the services and models came with the first page
		out = nil
	} else { // the endpoints keep a share of the answer: the services and models give way
		out = fitLines(out, input.MaxAnswer-len(strings.Join(head, "\n"))-120-min(minEndpointRoom, len(strings.Join(apis, "\n"))))
	}
	room := input.MaxAnswer - len(strings.Join(head, "\n")) - len(strings.Join(out, "\n")) - 120
	var shown []string
	for _, l := range apis[offset:] {
		if room -= len(l) + 1; room < 0 {
			break
		}
		shown = append(shown, l)
	}
	if end := offset + len(shown); end < len(apis) {
		shown = append(shown, fmt.Sprintf("(… and %d more endpoints not shown: offset %d for the next page, or narrow the query)", len(apis)-end, end))
	}
	return capOut(strings.Join(append(append(head, shown...), out...), "\n")), nil
}
