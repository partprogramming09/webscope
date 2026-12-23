package code

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
	"github.com/partprogramming09/webscope/internal/input"
)

// The groups of the answer, in the order it prints them: what deserves a look first.
const (
	noLogin = iota
	noPermission
	unreadPart
	only403
	hasPermission
	accessKinds
)

var accessTitles = [accessKinds]string{
	"no login seen", "login, no permission seen", "not read whole (a check may be in the part named)", "login and a 403 in the code (a permission or a rule of the business: read it)", "permission seen",
}

// endpointAccess is what was read of one route.
type endpointAccess struct {
	route placedRoute
	kind  int
	note  string
}

func (e endpointAccess) writes() bool { return e.route.method != "GET" }

var frontCan = regexp.MustCompile(`\b(?:can|\$can|hasPermission)\(\s*(['"][^'"()]*['"](?:\s*,\s*['"][^'"()]*['"])*)\s*\)`)

// access says, for each endpoint of a module, which login and which permission its code asks for. It reads code; it sends no request.
func (c *Tool) access(args map[string]any) (string, error) {
	if c.Backend == "" {
		return "", errors.New("WEBSCOPE_BACKEND is not set")
	}
	st := c.stack()
	std := st.Back.Name() == "laravel-std"
	if !std && st.Back.Name() != "laravel-modules" {
		return "", fmt.Errorf("access reads Laravel only; detected %s. Next: map_back {query} lists the endpoints, and who may call them has to be read in the code", st.Back.Name())
	}
	files, root, err := fsx.PHPFiles(c.Backend)
	if err != nil {
		return "", err
	}
	pick := moduleRouteFile
	if std {
		pick = stdRouteFile
	}
	routes := placedRoutes(files, pick, std)
	a := newAccessReader(root, files, pick)
	routes = slices.DeleteFunc(routes, func(r placedRoute) bool { return !strings.HasPrefix(a.text(r.file)[r.at:], "Route::") }) // inside a comment
	module := input.Str(args, "module")
	if module == "" {
		module = input.Str(args, "query")
	}
	if module == "" {
		return a.summary(routes), nil
	}
	chosen, mods, base := c.accessRoutes(st, routes, module)
	if len(chosen) == 0 {
		return fmt.Sprintf("no route of the backend contains «%s». Next: access with no module lists the modules; or a part of the API address, or METHOD /path", echo(module)), nil
	}
	var list []endpointAccess
	seen := map[string]bool{}
	for _, r := range chosen {
		for _, e := range a.of(r) {
			if k := fmt.Sprint(e.route.method, e.route.uri, e.route.action, e.kind, e.note); !seen[k] {
				seen[k] = true
				list = append(list, e)
			}
		}
	}
	out := []string{fmt.Sprintf("access of «%s»: %d endpoints, read from the code; no request was sent. «Not seen» is not «open», and a login is enough for many (one's own profile): a filter by owner inside a query, a policy called elsewhere or the web server are not read. Next: to be sure, call the endpoint with a user who lacks the permission.", echo(module), len(list))}
	out = append(out, a.loadedBy(chosen)...)
	var dirs []string
	for _, e := range list {
		cls, _, _ := strings.Cut(e.route.action, "@")
		if f := fileOf(a.root, cls); f != "" && e.kind != hasPermission && !slices.Contains(dirs, filepath.Dir(f)) {
			dirs = append(dirs, filepath.Dir(f))
		}
	}
	for i := range dirs {
		dirs[i] = relTo(a.root, dirs[i])
	}
	if len(dirs) > 0 {
		out = append(out, "controllers (Class@method:line) in: "+strings.Join(dirs, ", "))
	}
	for kind := range accessKinds {
		var ls []string
		w := 0
		for _, writes := range []bool{true, false} {
			for _, e := range list {
				if e.kind == kind && e.writes() == writes {
					if writes {
						w++
					}
					ls = append(ls, a.line(e))
				}
			}
		}
		if len(ls) > 0 {
			out = append(append(out, fmt.Sprintf("## %s: %d (%d write)", accessTitles[kind], len(ls), w)), ls...)
		}
	}
	// The front goes before the endpoints that are fine: a long module must not cut it.
	if front := frontHides(base, mods, list); len(front) > 0 {
		at := slices.IndexFunc(out, func(l string) bool { return strings.HasPrefix(l, "## "+accessTitles[hasPermission]) })
		if at < 0 {
			at = len(out)
		}
		out = slices.Insert(out, at, front...)
	}
	return capOutHint(strings.Join(out, "\n"), "narrow it: a part of the API address, or METHOD /path"), nil
}

// accessRoutes are the routes a module name, a part of an address or a request means, and the front modules, when there is a front.
func (c *Tool) accessRoutes(st Stack, routes []placedRoute, module string) ([]placedRoute, map[string]*frontModule, string) {
	mods, base := map[string]*frontModule{}, ""
	if c.Front != "" {
		if b, _, err := c.frontBase(); err == nil {
			if m, _, err := st.Front.Modules(b); err == nil {
				mods, base = m, b
			}
		}
	}
	path, method, captured := requestPath(module)
	called := map[string]bool{}
	if m := mods[module]; m != nil {
		for _, call := range m.calls {
			called[routeOfCall(call)] = true
		}
	}
	var out []placedRoute
	for _, r := range routes {
		if captured && (method == "" || method == r.method) && uriFits(r.uri, path) ||
			!captured && (called[r.method+" "+r.uri] || strings.Contains(r.uri, module) || matches(module, r.uri) || matches(module, backendModule(r.action))) {
			out = append(out, r)
		}
	}
	return out, mods, base
}

// routeOfCall is "METHOD address" of a call of a front module ("GET /api/x  file:line").
func routeOfCall(call string) string {
	head, _, _ := strings.Cut(call, "  ")
	method, url, _ := strings.Cut(head, " ")
	return method + " " + callKey(url)
}

// of reads one route, once for each place that loads its file.
func (a *accessReader) of(r placedRoute) []endpointAccess {
	cls, method, _ := strings.Cut(r.action, "@")
	own := a.around(r.file, r.at)
	asks, forbid, signed := "", "", ""
	if f := fileOf(a.root, cls); f != "" {
		own.add(a.controller(f, method))
		asks, forbid, signed = a.inCode(f, method)
	} else {
		own.unread = append(own.unread, "the controller file was not found")
	}
	loaders := a.loaders[r.file]
	if len(loaders) == 0 {
		loaders = []loader{{guard: guard{unread: []string{"what loads " + relTo(a.root, r.file) + " was not found"}}}}
	}
	var out []endpointAccess
	for _, l := range loaders {
		var g guard
		g.add(l.guard)
		g.add(own)
		login := false
		var perms, other, loaderChecks []string
		for _, n := range a.expand(g) {
			kind := a.kind(n)
			if kind == "" && slices.Contains(g.names, n) && a.asksUser(n) { // not the members of a group: they run on every route
				kind = "permission"
			}
			switch kind {
			case "login":
				login = true
			case "permission":
				perms = append(perms, shortName(n))
			default:
				if !slices.Contains(l.guard.names, n) && slices.Contains(own.names, n) { // what the loader sets is said once, above
					other = append(other, shortName(n))
				} else if slices.Contains(l.guard.names, n) && a.canRefuse(n) {
					loaderChecks = append(loaderChecks, shortName(n))
				}
			}
		}
		if asks != "" {
			perms = append(perms, asks)
		}
		e := endpointAccess{route: r}
		var notes []string
		switch {
		case len(perms) > 0:
			e.kind, notes = hasPermission, perms
			if !login {
				notes = append(notes, "no login seen")
			}
		case len(g.unread) > 0:
			e.kind, notes = unreadPart, slices.Compact(g.unread)
		case !login:
			e.kind = noLogin
			other = append(loaderChecks, other...) // with no login, what else can refuse is the first question
			if forbid != "" {
				notes = append(notes, "a 403 at "+forbid)
			}
			if signed != "" {
				notes = append(notes, "a hash or a signature is compared at "+signed)
			}
		case forbid != "":
			e.kind, notes = only403, []string{forbid}
		default:
			e.kind = noPermission
		}
		if len(other) > 0 {
			notes = append(notes, "also "+strings.Join(other, ", "))
		}
		if len(g.minus) > 0 {
			notes = append(notes, "withoutMiddleware "+strings.Join(g.minus, ", "))
		}
		e.note = strings.Join(notes, " · ")
		out = append(out, e)
	}
	return out
}

func shortName(n string) string {
	base, param, has := strings.Cut(n, ":")
	base = base[strings.LastIndex(base, `\`)+1:]
	if has {
		return base + ":" + param
	}
	return base
}

func (a *accessReader) line(e endpointAccess) string {
	cls, method, _ := strings.Cut(e.route.action, "@")
	l := fmt.Sprintf("%s %s -> %s@%s", e.route.method, e.route.uri, shortName(cls), method)
	if f := fileOf(a.root, cls); f != "" && e.kind != hasPermission {
		if loc := regexp.MustCompile(`\bfunction\s+` + regexp.QuoteMeta(method) + `\s*\(`).FindStringIndex(a.text(f)); loc != nil {
			l += fmt.Sprintf(":%d", lineAt(a.text(f), loc[0]))
		} else {
			l += "  " + relTo(a.root, f) + " (the method is not in it)"
		}
	}
	if e.note != "" {
		l += "  [" + e.note + "]"
	}
	return l
}

// loadedBy says once what each place that loads the route files sets, what the groups it names add, and how many routes were not read.
func (a *accessReader) loadedBy(routes []placedRoute) []string {
	var out, files []string
	groups := map[string]bool{}
	read := map[string]map[int]bool{}
	for _, r := range routes {
		if !slices.Contains(files, r.file) {
			files = append(files, r.file)
		}
	}
	for _, f := range files {
		read[f] = map[int]bool{}
		for _, l := range a.loaders[f] {
			var names []string
			for _, n := range l.guard.names {
				names = append(names, shortName(n))
				groups[n] = groups[n] || len(a.groups[n]) > 0
			}
			if len(names) == 0 {
				names = []string{"none"}
			}
			out = append(out, fmt.Sprintf("%s loaded at %s, middleware: %s", relTo(a.root, f), l.where, strings.Join(names, ", ")))
		}
	}
	for _, g := range sortedTrue(groups) {
		var names []string
		for _, n := range a.groups[g] {
			names = append(names, shortName(n))
		}
		out = append(out, "group "+g+" also runs: "+strings.Join(names, ", "))
	}
	closures := 0
	for _, f := range files {
		t := a.text(f)
		for _, m := range regexp.MustCompile(`\bRoute::(?:get|post|put|patch|delete|any|match)\(`).FindAllStringIndex(t, -1) {
			if calls := chainAt(t, m[0]); len(calls) > 0 {
				if p := elements(calls[0].args); len(p) > 1 && isClosure(p[len(p)-1]) {
					closures++
				}
			}
		}
	}
	if closures > 0 {
		out = append(out, fmt.Sprintf("%d routes of these files answer with a closure and are not in this list", closures))
	}
	return out
}

func sortedTrue(m map[string]bool) []string {
	var out []string
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// frontHides names the front modules that hide something with can(…) and call a write of the list with no permission seen in the backend.
func frontHides(base string, mods map[string]*frontModule, list []endpointAccess) []string {
	bare := map[string]bool{}
	for _, e := range list {
		if e.writes() && (e.kind == noPermission || e.kind == noLogin) {
			bare[e.route.method+" "+e.route.uri] = true
		}
	}
	var names, out []string
	for n := range mods {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		var calls []string
		for _, call := range mods[n].calls {
			if k := routeOfCall(call); bare[k] && !slices.Contains(calls, k) {
				calls = append(calls, k)
			}
		}
		if len(calls) == 0 {
			continue
		}
		if cans := cansOf(filepath.Join(base, filepath.FromSlash(n))); len(cans) > 0 {
			more := ""
			if len(cans) > 6 {
				more = fmt.Sprintf(" and %d more", len(cans)-6)
				cans = cans[:6]
			}
			out = append(out, fmt.Sprintf("%s hides things with can(%s)%s, and calls: %s", n, strings.Join(cans, "), can("), more, strings.Join(calls, ", ")))
		}
	}
	if len(out) > 0 {
		out = append([]string{"## front: hidden on the screen, no permission seen behind (which button calls which endpoint is not read)"}, out...)
	}
	return out
}

func cansOf(dir string) []string {
	files, _, err := fsx.SourceFiles(dir, []string{".vue", ".js", ".ts", ".jsx", ".tsx"})
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, m := range frontCan.FindAllStringSubmatch(string(raw), -1) {
			if k := strings.Join(quoted(m[1]), ","); !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	slices.Sort(out)
	return out
}

// summary is one line per module of the backend with how many endpoints are in each group, the ones with more writes to look at first.
func (a *accessReader) summary(routes []placedRoute) string {
	type row struct {
		name         string
		total, first int
		n            [accessKinds]int
	}
	rows, order := map[string]*row{}, []*row(nil)
	var sum row
	for _, r := range routes {
		name := backendModule(r.action)
		if name == "" {
			cls, _, _ := strings.Cut(r.action, "@")
			name = shortName(cls)
		}
		if rows[name] == nil {
			rows[name] = &row{name: name}
			order = append(order, rows[name])
		}
		worst := endpointAccess{kind: accessKinds}
		for _, e := range a.of(r) {
			if e.kind < worst.kind {
				worst = e
			}
		}
		for _, x := range []*row{rows[name], &sum} {
			x.total++
			x.n[worst.kind]++
			if worst.kind <= noPermission && worst.writes() {
				x.first++
			}
		}
	}
	slices.SortStableFunc(order, func(x, y *row) int { return y.first - x.first })
	show := func(x *row) string {
		return fmt.Sprintf("%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d", x.name, x.total, x.first, x.n[noLogin], x.n[noPermission], x.n[unreadPart], x.n[only403], x.n[hasPermission])
	}
	out := []string{"access of the whole backend, read from the code; no request was sent. «Not seen» is not «open». Next: access {module} lists the endpoints of one.",
		"module\tendpoints\twrites with no permission seen\tno login seen\tlogin only\tnot read whole\ta 403 in the code\tpermission seen"}
	sum.name = "ALL"
	out = append(out, show(&sum))
	for _, x := range order {
		out = append(out, show(x))
	}
	return capOutHint(strings.Join(out, "\n"), "the modules left out have fewer such writes")
}
