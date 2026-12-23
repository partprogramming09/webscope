package code

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// accessReader follows what guards a Laravel route: who loads its file, the groups around it, its own chain, its controller and the code it calls.
type accessReader struct {
	root    string
	texts   map[string]string   // file -> its text with the comments blanked
	alias   map[string]string   // middleware alias -> full class
	groups  map[string][]string // middleware group -> its members
	loaders map[string][]loader // route file -> each place that loads it
	refuses map[string]bool     // class file -> it stops a request
}

type loader struct {
	where string // file:line
	guard guard
}

// guard is what was read of a chain. unread names each part that could hold a check and could not be read.
type guard struct {
	names  []string
	minus  []string // withoutMiddleware
	unread []string
}

func (g *guard) add(o guard) {
	g.names, g.minus, g.unread = append(g.names, o.names...), append(g.minus, o.minus...), append(g.unread, o.unread...)
}

// chainCall is one call of Route::a(…)->b(…): args is what is between its parentheses, which are at open and end.
type chainCall struct {
	name, args string
	open, end  int
}

var (
	routeStart   = regexp.MustCompile(`\bRoute::(\w+)\s*\(`)
	nextCall     = regexp.MustCompile(`^\s*\??->\s*(\w+)\s*\(`)
	quotedRe     = regexp.MustCompile(`'([^']*)'|"([^"$]*)"`)
	onlyRe       = regexp.MustCompile(`\b(only|except)\b['"]?\s*(?:\(|:|=>)\s*(\[[^\]]*\]|'[^']*'|"[^"]*")`)
	classNameRe  = regexp.MustCompile(`^\\?([\w\\]+)::class(?:\s*\.\s*['"]([^'"]*)['"])?$`)
	usingRe      = regexp.MustCompile(`^\\?([\w\\]+)::using\((.*)\)$`)
	literalRe    = regexp.MustCompile(`^(?:'([^']*)'|"([^"$]*)")$`)
	partialRe    = regexp.MustCompile(`^['"]([\w.\-]+:)[^'"]*['"]?\s*\.|^"([\w.\-]+:)[^"]*\$`)
	aliasPair    = regexp.MustCompile(`['"]([\w.\-]+)['"]\s*=>\s*\\?([\w\\]+)::class`)
	aliasOpen    = regexp.MustCompile(`->alias\(\s*\[|\$(?:middlewareAliases|routeMiddleware)\s*=\s*\[`)
	groupAdd     = regexp.MustCompile(`->(api|web|appendToGroup|prependToGroup|group)\(`)
	kernelGroup  = regexp.MustCompile(`\$middlewareGroups\s*=\s*\[`)
	kernelMember = regexp.MustCompile(`['"](\w+)['"]\s*=>\s*\[`)
	routingFile  = regexp.MustCompile(`\b(api|web)\s*:\s*(__DIR__[^,)]*|base_path\([^)]*\))`)
	loadFrom     = regexp.MustCompile(`->loadRoutesFrom\(`)
	extendsRe    = regexp.MustCompile(`\bclass\s+\w+\s+extends\s+\\?([\w\\]+)`)
	classLine    = regexp.MustCompile(`(?m)^[ \t]*(?:final\s+|abstract\s+|readonly\s+)*class\s+\w+`)
	guardAttr    = regexp.MustCompile(`#\[[^\]]*?\b(Middleware|Authorize|Can)\(`)
	thisCall     = regexp.MustCompile(`\$this->(?:(\w+)->)?(\w+)\(`)
	stops        = regexp.MustCompile(`\babort\w*\(|\bthrow\b|\b40[134]\b|HTTP_(?:FORBIDDEN|UNAUTHORIZED)`)
	readsUser    = regexp.MustCompile(`->user\(|\bAuth::(?:user|id|check)\(|\bauth\(`)
	// permissionCall is code that asks who may do something; forbids is a 403 with no such question near, which may be a rule of the business.
	permissionCall = regexp.MustCompile(`\bGate::\w+\(|->(?:can|cannot|cant|canAny|allows|denies|hasRole|hasAnyRole|tokenCan)\(|\b(?:has|check|ensure|require|assert|verify|deny|user)\w*Permissions?\w*\(|\bauthorize\w*\(|\bAuthorizationException\b`)
	forbids        = regexp.MustCompile(`\babort\w*\([^;]*\b403\b|\bHTTP_FORBIDDEN\b|[(,]\s*403\s*\)`)
	signature      = regexp.MustCompile(`\bhash_equals\(|\bhash_hmac\(|\b\w*[sS]ignature\w*\(|::constructEvent\(`)
	alwaysTrue     = regexp.MustCompile(`^\{\s*return\s+true\s*;\s*\}$`)
)

var resourceMethods = []string{"index", "create", "store", "show", "edit", "update", "destroy"}

// newAccessReader reads the aliases, the groups and the loaders of the route files.
func newAccessReader(root string, files []string, isRoute func(string) bool) *accessReader {
	a := &accessReader{root: root, texts: map[string]string{}, alias: map[string]string{}, groups: map[string][]string{}, loaders: map[string][]loader{}, refuses: map[string]bool{}}
	var routeFiles []string
	for _, f := range files {
		if isRoute(f) {
			routeFiles = append(routeFiles, f)
		}
	}
	for _, f := range files {
		boot := strings.HasSuffix(filepath.ToSlash(f), "/bootstrap/app.php")
		if boot || filepath.Base(f) == "Kernel.php" {
			a.readKernel(f)
		}
		if boot || strings.HasSuffix(f, "ServiceProvider.php") {
			a.readLoaders(f, routeFiles)
		}
	}
	return a
}

func (a *accessReader) text(f string) string {
	t, ok := a.texts[f]
	if !ok {
		if raw, err := os.ReadFile(f); err == nil {
			t = blankComments(string(raw), true)
		}
		a.texts[f] = t
	}
	return t
}

func (a *accessReader) where(f string, at int) string {
	return fmt.Sprintf("%s:%d", relTo(a.root, f), lineAt(a.text(f), at))
}

// readKernel reads the aliases and the groups of bootstrap/app.php or of app/Http/Kernel.php.
func (a *accessReader) readKernel(f string) {
	t := a.text(f)
	inside := func(open int) string {
		if end := closing(t, open); end > open {
			return t[open+1 : end]
		}
		return ""
	}
	for _, m := range aliasOpen.FindAllStringIndex(t, -1) {
		for _, p := range aliasPair.FindAllStringSubmatch(inside(m[1]-1), -1) {
			a.alias[p[1]] = classOf(t, p[2])
		}
	}
	for _, m := range groupAdd.FindAllStringSubmatchIndex(t, -1) {
		name, parts := t[m[2]:m[3]], elements(inside(m[1]-1))
		if name != "api" && name != "web" {
			lit := []string(nil)
			if len(parts) > 0 {
				lit = literalRe.FindStringSubmatch(parts[0])
			}
			if lit == nil {
				continue // Route::…->group(file), not a middleware group
			}
			name, parts = lit[1]+lit[2], parts[1:]
		}
		for _, p := range parts {
			if k, v, ok := strings.Cut(p, ":"); ok && regexp.MustCompile(`^\w+$`).MatchString(k) && !strings.HasPrefix(v, ":") {
				if k == "remove" || k == "replace" {
					continue
				}
				p = strings.TrimSpace(v)
			}
			a.groups[name] = append(a.groups[name], middlewareNames(t, p).names...)
		}
	}
	for _, m := range kernelGroup.FindAllStringIndex(t, -1) {
		body := inside(m[1] - 1)
		for _, g := range kernelMember.FindAllStringSubmatchIndex(body, -1) {
			if end := closing(body, g[1]-1); end > 0 {
				a.groups[body[g[2]:g[3]]] = append(a.groups[body[g[2]:g[3]]], middlewareNames(t, body[g[1]-1:end+1]).names...)
			}
		}
	}
}

// readLoaders finds in f what loads each route file: Route::…->group(file), loadRoutesFrom(file), or withRouting(api: file).
func (a *accessReader) readLoaders(f string, routeFiles []string) {
	t := a.text(f)
	put := func(expr string, at int, g guard) {
		for _, r := range a.filesOf(f, expr, routeFiles) {
			a.loaders[r] = append(a.loaders[r], loader{a.where(f, at), g})
		}
	}
	for _, m := range routeStart.FindAllStringIndex(t, -1) {
		for _, c := range chainAt(t, m[0]) {
			parts := elements(c.args)
			if c.name != "group" || len(parts) == 0 {
				continue
			}
			if last := parts[len(parts)-1]; !isClosure(last) {
				put(last, m[0], a.around(f, m[0]))
			}
		}
	}
	for _, m := range loadFrom.FindAllStringIndex(t, -1) {
		if end := closing(t, m[1]-1); end > 0 {
			put(t[m[1]:end], m[0], a.around(f, m[0]))
		}
	}
	for _, m := range routingFile.FindAllStringSubmatchIndex(t, -1) {
		put(t[m[4]:m[5]], m[0], guard{names: []string{t[m[2]:m[3]]}})
	}
}

// filesOf are the route files a path expression names: its literals, from the folder of f when it starts at __DIR__. A variable names none.
func (a *accessReader) filesOf(f, expr string, routeFiles []string) []string {
	if strings.Contains(expr, "$") {
		return nil
	}
	var parts []string
	for _, m := range quotedRe.FindAllStringSubmatch(expr, -1) {
		parts = append(parts, m[1]+m[2])
	}
	if len(parts) == 0 {
		return nil
	}
	path, exact := filepath.Join(parts...), false
	if strings.Contains(expr, "__DIR__") {
		path, exact = filepath.Join(filepath.Dir(f), path), true
	} else if strings.Contains(expr, "base_path(") {
		path, exact = filepath.Join(a.root, path), true
	}
	var out []string
	for _, r := range routeFiles {
		if r == path || !exact && strings.HasSuffix(filepath.ToSlash(r), "/"+strings.TrimPrefix(filepath.ToSlash(path), "/")) {
			out = append(out, r)
		}
	}
	return out
}

func isClosure(s string) bool {
	return regexp.MustCompile(`^(?:static\s+)?(?:function|fn)\b`).MatchString(s)
}

// chainAt reads Route::a(…)->b(…)… from at.
func chainAt(t string, at int) []chainCall {
	m := routeStart.FindStringSubmatchIndex(t[at:])
	if m == nil || m[0] != 0 {
		return nil
	}
	var out []chainCall
	name, open := t[at+m[2]:at+m[3]], at+m[1]-1
	for {
		end := closing(t, open)
		if end < 0 {
			return out
		}
		out = append(out, chainCall{name, t[open+1 : end], open, end})
		n := nextCall.FindStringSubmatchIndex(t[end+1:])
		if n == nil {
			return out
		}
		name, open = t[end+1+n[2]:end+1+n[3]], end+n[1]
	}
}

// elements are the elements of a list at its own level, trimmed, with one pair of outer brackets taken off.
func elements(s string) []string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && closing(s, 0) == len(s)-1 {
		s = s[1 : len(s)-1]
	}
	var out []string
	for i := 0; i < len(s); {
		end := valueEnd(s, i, len(s))
		if p := strings.TrimSpace(s[i:end]); p != "" {
			out = append(out, p)
		}
		i = end + 1
	}
	return out
}

// middlewareNames reads a middleware argument: 'a', ['a', 'b:c'], X::class, X::class.':c' or X::using('c'). Text is the file, for its use lines.
func middlewareNames(text, arg string) guard {
	var g guard
	for _, p := range elements(arg) {
		if m := literalRe.FindStringSubmatch(p); m != nil {
			g.names = append(g.names, m[1]+m[2])
		} else if m := classNameRe.FindStringSubmatch(p); m != nil {
			g.names = append(g.names, classOf(text, m[1])+m[2])
		} else if m := usingRe.FindStringSubmatch(p); m != nil {
			g.names = append(g.names, classOf(text, m[1])+":"+strings.NewReplacer("'", "", `"`, "", " ", "").Replace(m[2]))
		} else if m := partialRe.FindStringSubmatch(p); m != nil { // 'can:'.$x: which one is not known, that there is one is
			g.names = append(g.names, m[1]+m[2]+"…")
		} else if strings.HasPrefix(p, "[") {
			g.add(middlewareNames(text, p))
		} else if isClosure(p) {
			g.unread = append(g.unread, "a middleware written as a closure")
		} else {
			g.unread = append(g.unread, "middleware("+show70(strings.Join(strings.Fields(p), " "))+")")
		}
	}
	return g
}

// around is the guard of the Route:: or call at `at` in f: the groups that contain it and, for a Route::, its own chain.
func (a *accessReader) around(f string, at int) guard {
	t := a.text(f)
	var g guard
	for _, m := range routeStart.FindAllStringIndex(t, -1) {
		if m[0] > at {
			break
		}
		calls := chainAt(t, m[0])
		applies := m[0] == at
		for _, c := range calls {
			applies = applies || c.name == "group" && c.open < at && at < c.end
		}
		if applies {
			g.add(chainGuard(t, calls))
		}
	}
	return g
}

func chainGuard(t string, calls []chainCall) guard {
	var g guard
	for _, c := range calls {
		switch c.name {
		case "middleware":
			g.add(middlewareNames(t, c.args))
		case "withoutMiddleware":
			w := middlewareNames(t, c.args)
			g.minus = append(g.minus, w.names...)
			g.unread = append(g.unread, w.unread...)
		case "can":
			g.names = append(g.names, "can:"+strings.Join(quoted(c.args), ","))
		case "group":
			if p := elements(c.args); len(p) > 1 {
				for _, e := range elements(p[0]) {
					if k, v, ok := strings.Cut(e, "=>"); ok && strings.Trim(strings.TrimSpace(k), `'"`) == "middleware" {
						g.add(middlewareNames(t, v))
					}
				}
			}
		}
	}
	return g
}

func quoted(s string) []string {
	var out []string
	for _, m := range quotedRe.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1]+m[2])
	}
	return out
}

// limitedTo says whether only/except in s leave method in.
func limitedTo(s, method string) bool {
	for _, m := range onlyRe.FindAllStringSubmatch(s, -1) {
		if slices.Contains(quoted(m[2]), method) != (m[1] == "only") {
			return false
		}
	}
	return true
}

// controller is the guard a controller class declares for method: static middleware(), $this->middleware() in its constructor, authorizeResource()
// and attributes, in the class and in the ones it extends.
func (a *accessReader) controller(file, method string) guard {
	var g guard
	for step := 0; file != "" && step < 4; step++ {
		t := a.text(file)
		if sig, body, _, ok := methodSpan(t, "middleware"); ok && !strings.Contains(sig, "$") {
			at := regexp.MustCompile(`\breturn\b\s*`).FindStringIndex(body)
			end := -1
			if at != nil && at[1] < len(body) && body[at[1]] == '[' {
				end = closing(body, at[1])
			}
			if end < 0 || !strings.HasPrefix(strings.TrimSpace(body[end+1:]), ";") {
				g.unread = append(g.unread, "middleware() of "+a.where(file, strings.Index(t, sig)))
			} else {
				for _, e := range elements(body[at[1] : end+1]) {
					if limitedTo(e, method) {
						g.add(a.element(t, e))
					}
				}
			}
		}
		if _, body, _, ok := methodSpan(t, "__construct"); ok {
			for _, m := range regexp.MustCompile(`\$this->(middleware|authorizeResource)\(`).FindAllStringSubmatchIndex(body, -1) {
				end := closing(body, m[1]-1)
				if end < 0 {
					continue
				}
				stop := end + max(0, strings.IndexByte(body[end:], ';'))
				if body[m[2]:m[3]] == "authorizeResource" {
					if slices.Contains(resourceMethods, method) && limitedTo(body[m[1]:stop], method) {
						g.names = append(g.names, "can:authorizeResource")
					}
				} else if parts := elements(body[m[1]:end]); limitedTo(body[m[1]:stop], method) && len(parts) > 0 {
					arg := body[m[1]:end]
					if len(parts) > 1 && strings.Contains(parts[1], "=>") { // middleware('x', ['only' => …])
						arg = parts[0]
					}
					g.add(middlewareNames(t, arg))
				}
			}
		}
		starts := classLine.FindStringIndex(t)
		if starts != nil {
			g.add(a.attributes(t, starts[0], method))
		}
		if step == 0 {
			if m := regexp.MustCompile(`(?m)^[^\n]*\bfunction\s+` + regexp.QuoteMeta(method) + `\s*\(`).FindStringIndex(t); m != nil {
				g.add(a.attributes(t, m[0], method))
			}
		}
		next := extendsRe.FindStringSubmatch(t)
		if next == nil {
			break
		}
		file = fileOf(a.root, classOf(t, next[1]))
	}
	return g
}

// element is one entry of static middleware(): new Middleware('x', only: […]), with or without ->only(), or a plain name.
func (a *accessReader) element(t, e string) guard {
	if loc := regexp.MustCompile(`\bnew\s+\\?[\w\\]*Middleware\(`).FindStringIndex(e); loc != nil {
		if end := closing(e, loc[1]-1); end > 0 {
			if p := elements(e[loc[1]:end]); len(p) > 0 {
				return middlewareNames(t, strings.TrimSpace(strings.TrimPrefix(p[0], "middleware:")))
			}
		}
	}
	return middlewareNames(t, e)
}

// attributes reads the #[Middleware], #[Authorize] and #[Can] right above the declaration at `at`.
func (a *accessReader) attributes(t string, at int, method string) guard {
	var g guard
	from := 1 + max(strings.LastIndexByte(t[:at], ';'), strings.LastIndexByte(t[:at], '}'), strings.LastIndexByte(t[:at], '{'))
	block := t[from:at]
	for _, m := range guardAttr.FindAllStringSubmatchIndex(block, -1) {
		end := closing(block, m[1]-1)
		if end < 0 {
			continue
		}
		args := block[m[1]:end]
		if !limitedTo(args, method) {
			continue
		}
		if block[m[2]:m[3]] != "Middleware" {
			g.names = append(g.names, "can:"+strings.Join(quoted(args), ","))
		} else if p := elements(args); len(p) > 0 {
			g.add(middlewareNames(t, p[0]))
		}
	}
	return g
}

// inCode looks for a permission question, else a 403, in a method and in what it calls through $this (its own class, or a class of its constructor),
// three calls deep; and in the authorize() of its FormRequest.
func (a *accessReader) inCode(file, method string) (asks, forbid, signed string) {
	seen := map[string]bool{}
	var visit func(file, method string, depth int)
	visit = func(file, method string, depth int) {
		if file == "" || depth > 3 || asks != "" || seen[file+method] {
			return
		}
		seen[file+method] = true
		t := a.text(file)
		sig, body, at, ok := methodSpan(t, method)
		if !ok {
			return
		}
		if m := requestParam.FindStringSubmatch(sig); m != nil && depth == 0 {
			if rf := fileOf(a.root, classOf(t, m[1])); rf != "" {
				if _, rb, rat, ok := methodSpan(a.text(rf), "authorize"); ok && !alwaysTrue.MatchString(strings.TrimSpace(rb)) {
					asks = "authorize() of " + m[1] + " " + a.where(rf, rat)
					return
				}
			}
		}
		if m := permissionCall.FindStringIndex(body); m != nil {
			asks = strings.TrimSuffix(strings.TrimPrefix(body[m[0]:m[1]], "->"), "(") + "() " + a.where(file, at+m[0])
			return
		}
		if m := forbids.FindStringIndex(body); m != nil && forbid == "" {
			forbid = a.where(file, at+m[0])
		}
		if m := signature.FindStringIndex(body); m != nil && signed == "" {
			signed = a.where(file, at+m[0])
		}
		for _, m := range thisCall.FindAllStringSubmatch(body, -1) {
			if m[1] == "" {
				visit(file, m[2], depth+1)
			} else if p := regexp.MustCompile(`([\w\\]+)\s+\$` + m[1] + `\b`).FindStringSubmatch(t); p != nil {
				visit(fileOf(a.root, classOf(t, strings.TrimPrefix(p[1], `\`))), m[2], depth+1)
			}
		}
	}
	visit(file, method, 0)
	return
}

// kind is what a middleware is, by its name or by the code of its class: "login", "permission" (it is told what to ask for and it can refuse), or "".
func (a *accessReader) kind(name string) string {
	base, param, _ := strings.Cut(name, ":")
	cls := base
	if c := a.alias[base]; c != "" {
		cls = c
	}
	short := cls[strings.LastIndex(cls, `\`)+1:]
	switch {
	case base == "auth" || base == "auth.basic" || short == "Authenticate" || short == "AuthenticateWithBasicAuth":
		return "login"
	case param == "" || param == "*":
		return ""
	case slices.Contains([]string{"can", "permission", "role", "role_or_permission", "ability", "abilities"}, base),
		slices.Contains([]string{"Authorize", "PermissionMiddleware", "RoleMiddleware", "RoleOrPermissionMiddleware", "CheckAbilities", "CheckForAnyAbility"}, short):
		return "permission"
	}
	if a.canRefuse(name) {
		return "permission"
	}
	return ""
}

// asksUser says whether a middleware with no parameter looks at the user and can refuse (SupportOnly): a permission too. One that only looks at a
// setting or at a signature is not.
func (a *accessReader) asksUser(name string) bool {
	base, _, _ := strings.Cut(name, ":")
	return a.canRefuse(name) && readsUser.MatchString(a.text(fileOf(a.root, cmp.Or(a.alias[base], base))))
}

// canRefuse says whether the class of a middleware, when it is of the project, has code that stops a request.
func (a *accessReader) canRefuse(name string) bool {
	base, _, _ := strings.Cut(name, ":")
	f := fileOf(a.root, cmp.Or(a.alias[base], base))
	if f == "" {
		return false
	}
	if _, known := a.refuses[f]; !known {
		a.refuses[f] = stops.MatchString(a.text(f))
	}
	return a.refuses[f]
}

// expand adds the members of each group to its name, and takes off what withoutMiddleware names.
func (a *accessReader) expand(g guard) []string {
	var out []string
	var put func(names []string, depth int)
	put = func(names []string, depth int) {
		for _, n := range names {
			if !slices.Contains(out, n) {
				out = append(out, n)
			}
			if depth < 3 {
				put(a.groups[n], depth+1)
			}
		}
	}
	put(g.names, 0)
	class := func(n string) string {
		base, _, _ := strings.Cut(n, ":")
		return cmp.Or(a.alias[base], base)
	}
	return slices.DeleteFunc(out, func(n string) bool {
		return slices.ContainsFunc(g.minus, func(m string) bool { return n == m || !strings.Contains(m, ":") && class(n) == class(m) })
	})
}
