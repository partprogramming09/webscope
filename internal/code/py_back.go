package code

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/partprogramming09/webscope/internal/fsx"
)

const (
	maxPyRoutes = 2000 // routes collected per backend walk
	maxPyVisits = 4000 // router/urlconf file visits per backend walk
)

type djangoBack struct{}
type fastapiBack struct{}
type pyMount struct{ prefix, target, routerVar string }

func (djangoBack) Name() string    { return "django" }
func (djangoBack) Exact() bool     { return true }
func (djangoBack) Exts() []string  { return []string{".py"} }
func (fastapiBack) Name() string   { return "fastapi" }
func (fastapiBack) Exact() bool    { return true }
func (fastapiBack) Exts() []string { return []string{".py"} }
func isPyBack(b Backend) bool      { return b.Name() == "django" || b.Name() == "fastapi" }

func isPySource(f string) bool {
	b := strings.ToLower(filepath.Base(f))
	if b == "conftest.py" || (strings.HasPrefix(b, "settings") && strings.HasSuffix(b, ".py")) {
		return false
	}
	if strings.HasPrefix(b, "test_") || strings.HasSuffix(b, "_test.py") {
		return false
	}
	for _, seg := range strings.Split(strings.ToLower(filepath.ToSlash(f)), "/") {
		if seg == "tests" || seg == "migrations" {
			return false
		}
	}
	return true
}

var (
	pyFromImportRe        = regexp.MustCompile(`(?m)^\s*from\s+(\.+[\w.]*|[A-Za-z_][\w.]*)\s+import\s+([^\n#]+)`)
	pyImportRe            = regexp.MustCompile(`(?m)^\s*import\s+([A-Za-z_][\w.]*)(?:\s+as\s+([A-Za-z_]\w*))?`)
	pyStrLitRe            = regexp.MustCompile(`^[rRuUbBfF]*['"]([^'"]*)['"]$`)
	pyKwPrefixRe          = regexp.MustCompile(`\bprefix\s*=\s*[rRuUbBfF]*['"]([^'"]*)['"]`)
	djangoPathCallRe      = regexp.MustCompile(`\b(?:re_path|path)\s*\(`)
	djangoAnyIncludeRe    = regexp.MustCompile(`\binclude\s*\(`)
	djangoIncludeRe       = regexp.MustCompile(`\binclude\s*\(\s*[rRuUbBfF]*['"]([^'"]+)['"]`)
	djangoIncludeRouterRe = regexp.MustCompile(`\binclude\s*\(\s*\(?\s*([A-Za-z_]\w*)\.urls\b`)
	djangoRouterAssignRe  = regexp.MustCompile(`(?m)^\s*([A-Za-z_]\w*)\s*=\s*(?:[A-Za-z_]\w*\.)*[A-Za-z_]\w*Router\s*\(`)
	djangoRegRe           = regexp.MustCompile(`\b([A-Za-z_]\w*)\.register\s*\(`)
	djangoAngleRe         = regexp.MustCompile(`<[^>]+>`)
	djangoRegexGrpRe      = regexp.MustCompile(`\([^)]*\)`)
	djangoAPIViewRe       = regexp.MustCompile(`@api_view\s*\(\s*\[([^\]]*)\]`)
	djangoReqHTTPRe       = regexp.MustCompile(`@require_http_methods\s*\(\s*[\[\(]([^\]\)]*)[\]\)]`)
	djangoReqMethodRe     = regexp.MustCompile(`@require_(GET|POST)\b`)
	djangoHTTPDefRe       = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(get|post|put|patch|delete)\s*\(`)
	fastapiRouterRe       = regexp.MustCompile(`(?m)^\s*([A-Za-z_]\w*)\s*=\s*APIRouter\s*\(`)
	fastapiIncRe          = regexp.MustCompile(`\b[A-Za-z_]\w*\.include_router\s*\(`)
	fastapiDecRe          = regexp.MustCompile(`(?m)^[ \t]*@([A-Za-z_]\w*)\.(get|post|put|patch|delete)\s*\(`)
	pyDefNameRe           = regexp.MustCompile(`^\s*(?:async\s+)?def\s+([A-Za-z_]\w*)\s*\(`)
	pyClassRe             = regexp.MustCompile(`^(\s*)class\s+([A-Za-z_]\w*)\s*(?:\(([^)]*)\))?\s*:`)
	pyDbTableRe           = regexp.MustCompile(`\bdb_table\s*=\s*['"]([^'"]+)['"]`)
	pyTableNameRe         = regexp.MustCompile(`\b__tablename__\s*=\s*['"]([^'"]+)['"]`)
)

// resolvePyModule resolves a Python module path (relative or rooted at realRoot) strictly inside realRoot.
func resolvePyModule(realRoot, fromFile, mod string) string {
	if realRoot == "" || mod == "" {
		return ""
	}
	dots := 0
	for dots < len(mod) && mod[dots] == '.' {
		dots++
	}
	base := realRoot
	if dots > 0 {
		base = filepath.Dir(fromFile)
		for i := 1; i < dots; i++ {
			base = filepath.Dir(base)
		}
	}
	if rest := strings.TrimPrefix(mod, strings.Repeat(".", dots)); rest != "" {
		base = filepath.Join(append([]string{base}, strings.Split(rest, ".")...)...)
	}
	for _, c := range []string{base + ".py", filepath.Join(base, "__init__.py")} {
		if info, err := os.Stat(c); err != nil || !info.Mode().IsRegular() {
			continue
		}
		if real, err := filepath.EvalSymlinks(c); err == nil && (real == realRoot || strings.HasPrefix(real, realRoot+string(filepath.Separator))) {
			return real
		}
	}
	return ""
}

func pyImports(realRoot, file, text string) map[string]string {
	out := map[string]string{}
	for _, m := range pyFromImportRe.FindAllStringSubmatch(text, -1) {
		mod := m[1]
		for _, part := range strings.Split(strings.Trim(strings.TrimSpace(m[2]), "()"), ",") {
			p := strings.TrimSpace(part)
			if p == "" || p == "*" {
				continue
			}
			orig, alias := p, p
			if a, b, ok := strings.Cut(p, " as "); ok {
				orig, alias = strings.TrimSpace(a), strings.TrimSpace(b)
			}
			subMod := mod + "." + orig
			if strings.HasSuffix(mod, ".") {
				subMod = mod + orig
			}
			if target := resolvePyModule(realRoot, file, subMod); target != "" {
				out[alias] = target
			} else if target := resolvePyModule(realRoot, file, mod); target != "" {
				out[alias] = target
			}
		}
	}
	for _, m := range pyImportRe.FindAllStringSubmatch(text, -1) {
		if target := resolvePyModule(realRoot, file, m[1]); target != "" {
			alias := m[2]
			if alias == "" {
				parts := strings.Split(m[1], ".")
				alias = parts[len(parts)-1]
			}
			out[alias] = target
		}
	}
	return out
}

func pyUnquote(s string) (string, bool) {
	if m := pyStrLitRe.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return m[1], true
	}
	return "", false
}

func cleanDjangoPath(raw string) string {
	s := strings.TrimPrefix(strings.TrimSuffix(raw, "$"), "^")
	return djangoRegexGrpRe.ReplaceAllString(djangoAngleRe.ReplaceAllString(s, "{}"), "{}")
}

// pyClassBody returns the indented lines of `class name(...)` and its base classes string.
func pyClassBody(text, name string) (bases string, body []string, found bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		m := pyClassRe.FindStringSubmatch(line)
		if m == nil || m[2] != name {
			continue
		}
		indent := len(m[1])
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t != "" && !strings.HasPrefix(t, "#") && len(lines[j])-len(strings.TrimLeft(lines[j], " \t")) <= indent {
				break
			}
			body = append(body, lines[j])
		}
		return m[3], body, true
	}
	return "", nil, false
}

func pyResolveSymbolText(realRoot, file, text, sym string) (string, string) {
	head, _, hasDot := strings.Cut(sym, ".")
	if !hasDot && strings.Contains(text, sym) {
		if _, _, ok := pyClassBody(text, sym); ok || regexp.MustCompile(`(?m)^\s*(?:async\s+)?def\s+`+regexp.QuoteMeta(sym)+`\s*\(`).MatchString(text) {
			return file, text
		}
	}
	if target := pyImports(realRoot, file, text)[head]; target != "" {
		if src, ok := readNodeFile(target); ok {
			return target, src
		}
	}
	return file, text
}

type pyFileIndex struct {
	lines   []string
	classes map[string]int
	defs    map[string]int
}

type pyCache struct {
	realRoot string
	files    map[string]string
	missing  map[string]bool
	imports  map[string]map[string]string
	index    map[string]*pyFileIndex
	parens   map[string]parenIndex
	methods  map[string][]string
}

func newPyCache(realRoot string) *pyCache {
	return &pyCache{
		realRoot: realRoot,
		files:    map[string]string{},
		missing:  map[string]bool{},
		imports:  map[string]map[string]string{},
		index:    map[string]*pyFileIndex{},
		parens:   map[string]parenIndex{},
		methods:  map[string][]string{},
	}
}

func (c *pyCache) parenIndex(file, text string) parenIndex {
	pIdx, ok := c.parens[file]
	if !ok {
		pIdx = indexParens(text)
		c.parens[file] = pIdx
	}
	return pIdx
}

func (c *pyCache) parenBlock(file, text string, openIdx int) (string, int, bool) {
	return c.parenIndex(file, text).block(text, openIdx)
}

func (c *pyCache) getIndex(file, text string) *pyFileIndex {
	if idx, ok := c.index[file]; ok {
		return idx
	}
	lines := strings.Split(text, "\n")
	idx := &pyFileIndex{lines: lines, classes: map[string]int{}, defs: map[string]int{}}
	for i, line := range lines {
		if m := pyClassRe.FindStringSubmatch(line); m != nil {
			if _, exists := idx.classes[m[2]]; !exists {
				idx.classes[m[2]] = i
			}
		} else if m := pyDefNameRe.FindStringSubmatch(line); m != nil {
			if _, exists := idx.defs[m[1]]; !exists {
				idx.defs[m[1]] = i
			}
		}
	}
	c.index[file] = idx
	return idx
}

func (c *pyCache) read(file string) (string, bool) {
	if s, ok := c.files[file]; ok {
		return s, true
	}
	if c.missing[file] {
		return "", false
	}
	s, ok := readNodeFile(file)
	if !ok {
		c.missing[file] = true
		return "", false
	}
	c.files[file] = s
	return s, true
}

func (c *pyCache) getImports(file, text string) map[string]string {
	if m, ok := c.imports[file]; ok {
		return m
	}
	m := pyImports(c.realRoot, file, text)
	c.imports[file] = m
	return m
}

func (c *pyCache) resolveSymbol(file, text, sym string) (string, string) {
	head, _, hasDot := strings.Cut(sym, ".")
	if !hasDot {
		idx := c.getIndex(file, text)
		if _, ok := idx.classes[sym]; ok {
			return file, text
		}
		if _, ok := idx.defs[sym]; ok {
			return file, text
		}
	}
	if target := c.getImports(file, text)[head]; target != "" {
		if src, ok := c.read(target); ok {
			return target, src
		}
	}
	return file, text
}

func pyImportOrigs(text string) map[string]string {
	out := map[string]string{}
	for _, m := range pyFromImportRe.FindAllStringSubmatch(text, -1) {
		for _, part := range strings.Split(strings.Trim(strings.TrimSpace(m[2]), "()"), ",") {
			p := strings.TrimSpace(part)
			if p == "" || p == "*" {
				continue
			}
			orig, alias := p, p
			if a, b, ok := strings.Cut(p, " as "); ok {
				orig, alias = strings.TrimSpace(a), strings.TrimSpace(b)
			}
			out[alias] = orig
		}
	}
	return out
}

func pyShortName(sym string) string {
	if i := strings.LastIndex(sym, "."); i >= 0 {
		return sym[i+1:]
	}
	return sym
}

var drfGenericMethods = []struct {
	base    string
	methods []string
}{
	{"RetrieveUpdateDestroyAPIView", []string{"GET", "PUT", "PATCH", "DELETE"}},
	{"RetrieveUpdateAPIView", []string{"GET", "PUT", "PATCH"}},
	{"RetrieveDestroyAPIView", []string{"GET", "DELETE"}},
	{"ListCreateAPIView", []string{"GET", "POST"}},
	{"ListAPIView", []string{"GET"}},
	{"RetrieveAPIView", []string{"GET"}},
	{"CreateAPIView", []string{"POST"}},
	{"UpdateAPIView", []string{"PUT", "PATCH"}},
	{"DestroyAPIView", []string{"DELETE"}},
}

func (c *pyCache) djangoViewMethods(file, text, sym string, isClass bool) []string {
	key := fmt.Sprintf("%s\x00%s\x00%v", file, sym, isClass)
	if m, ok := c.methods[key]; ok {
		return m
	}
	targetFile, src := c.resolveSymbol(file, text, sym)
	name := pyShortName(sym)
	idx := c.getIndex(targetFile, src)
	var out []string
	if isClass {
		if _, exists := idx.classes[name]; exists {
			bases, body, ok := pyClassBody(src, name)
			if ok {
				for _, line := range body {
					if m := djangoHTTPDefRe.FindStringSubmatch(line); m != nil {
						out = append(out, strings.ToUpper(m[1]))
					}
				}
				if len(out) == 0 {
					for _, g := range drfGenericMethods {
						if strings.Contains(bases, g.base) {
							out = g.methods
							break
						}
					}
				}
			}
		}
		c.methods[key] = out
		return out
	}
	if i, exists := idx.defs[name]; exists {
		lines := idx.lines
		for j := i - 1; j >= 0 && j >= i-5; j-- {
			t := strings.TrimSpace(lines[j])
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if !strings.HasPrefix(t, "@") {
				break
			}
			if m := djangoAPIViewRe.FindStringSubmatch(t); m != nil {
				for _, p := range strings.Split(m[1], ",") {
					if v, ok := pyUnquote(p); ok && v != "" {
						out = append(out, strings.ToUpper(v))
					}
				}
				break
			}
			if m := djangoReqHTTPRe.FindStringSubmatch(t); m != nil {
				for _, p := range strings.Split(m[1], ",") {
					if v, ok := pyUnquote(p); ok && v != "" {
						out = append(out, strings.ToUpper(v))
					}
				}
				break
			}
			if m := djangoReqMethodRe.FindStringSubmatch(t); m != nil {
				out = []string{m[1]}
				break
			}
		}
	}
	c.methods[key] = out
	return out
}

// pyWalk traverses mounted router/urlconf files with cycle guard and route/visit caps.
func pyWalk(files []string, texts map[string]string, mounts map[string][]pyMount, mounted map[string]bool, extract func(f, text, prefix, routerVar string, add func(backRoute) bool)) ([]backRoute, bool) {
	var routes []backRoute
	visited, visits, capped := map[string]bool{}, 0, false
	add := func(r backRoute) bool {
		if len(routes) >= maxPyRoutes {
			capped = true
			return false
		}
		routes = append(routes, r)
		return true
	}
	var walk func(f, prefix, routerVar string, seen map[string]bool)
	walk = func(f, prefix, routerVar string, seen map[string]bool) {
		text, ok := texts[f]
		if capped || !ok || seen[f] {
			return
		}
		if visits++; visits > maxPyVisits {
			capped = true
			return
		}
		visited[f], seen[f] = true, true
		defer delete(seen, f)
		extract(f, text, prefix, routerVar, add)
		for _, mt := range mounts[f] {
			if !capped {
				walk(mt.target, joinPrefix(prefix, mt.prefix), mt.routerVar, seen)
			}
		}
	}
	for _, f := range files {
		if _, ok := texts[f]; ok && !mounted[f] && !capped {
			walk(f, "", "", map[string]bool{})
		}
	}
	for _, f := range files {
		if _, ok := texts[f]; ok && !visited[f] && !capped {
			walk(f, "", "", map[string]bool{})
		}
	}
	return routes, capped
}

func (djangoBack) Routes(files []string, _ fsx.Lines) []backRoute {
	routes, _ := djangoRoutesCapped(commonRealRoot(files), files)
	return routes
}

func djangoRoutesCapped(realRoot string, files []string) ([]backRoute, bool) {
	files = slices.Clone(files)
	slices.Sort(files)
	cache := newPyCache(realRoot)
	texts, mounts, mounted := map[string]string{}, map[string][]pyMount{}, map[string]bool{}
	routerMounts := map[string]map[string][]string{}
	for _, f := range files {
		if !isPySource(f) {
			continue
		}
		if src, ok := cache.read(f); ok {
			texts[f] = src
			pIdx := cache.parenIndex(f, src)
			if len(pIdx) == 0 {
				continue
			}
			for _, loc := range djangoPathCallRe.FindAllStringIndex(src, -1) {
				if args, _, ok := pIdx.block(src, loc[1]-1); ok {
					if parts := splitTopLevel(args); len(parts) >= 2 {
						if p, ok := pyUnquote(parts[0]); ok {
							if im := djangoIncludeRe.FindStringSubmatch(parts[1]); im != nil {
								if target := resolvePyModule(realRoot, f, im[1]); target != "" {
									mounts[f] = append(mounts[f], pyMount{cleanDjangoPath(p), target, ""})
									mounted[target] = true
								}
							} else if rm := djangoIncludeRouterRe.FindStringSubmatch(parts[1]); rm != nil {
								if routerMounts[f] == nil {
									routerMounts[f] = map[string][]string{}
								}
								routerMounts[f][rm[1]] = append(routerMounts[f][rm[1]], cleanDjangoPath(p))
							}
						}
					}
				}
			}
		}
	}
	return pyWalk(files, texts, mounts, mounted, func(f, text, prefix, _ string, add func(backRoute) bool) {
		pIdx := cache.parenIndex(f, text)
		if len(pIdx) == 0 {
			return
		}
		appName := ""
		if am := djangoAppNameRe.FindStringSubmatch(text); am != nil {
			appName = am[1]
		}
		for _, loc := range djangoPathCallRe.FindAllStringIndex(text, -1) {
			args, _, ok := pIdx.block(text, loc[1]-1)
			if !ok {
				continue
			}
			parts := splitTopLevel(args)
			if len(parts) < 2 || djangoAnyIncludeRe.MatchString(parts[1]) {
				continue
			}
			rawPath, ok := pyUnquote(parts[0])
			if !ok {
				continue
			}
			rName := djangoPathName(appName, parts[2:])
			uri, ln, h := genericURI(prefix, cleanDjangoPath(rawPath)), lineAt(text, loc[0]), strings.TrimSpace(parts[1])
			if idx := strings.Index(h, ".as_view("); idx > 0 {
				cls := strings.TrimSpace(h[:idx])
				methods := cache.djangoViewMethods(f, text, cls, true)
				if len(methods) == 0 {
					if !add(backRoute{method: "ANY", uri: uri, action: fmt.Sprintf("%s:%d %s", f, ln, cls), name: rName}) {
						return
					}
				}
				for _, m := range methods {
					if !add(backRoute{method: m, uri: uri, action: fmt.Sprintf("%s:%d %s.%s", f, ln, cls, strings.ToLower(m)), name: rName}) {
						return
					}
				}
				continue
			}
			methods := cache.djangoViewMethods(f, text, h, false)
			if len(methods) == 0 {
				methods = []string{"ANY"}
			}
			for _, m := range methods {
				if !add(backRoute{method: m, uri: uri, action: fmt.Sprintf("%s:%d %s", f, ln, h), name: rName}) {
					return
				}
			}
		}
		routers := map[string]bool{}
		for _, m := range djangoRouterAssignRe.FindAllStringSubmatch(text, -1) {
			routers[m[1]] = true
		}
		for _, loc := range djangoRegRe.FindAllStringSubmatchIndex(text, -1) {
			recv := text[loc[2]:loc[3]]
			if !routers[recv] {
				continue
			}
			args, _, ok := cache.parenBlock(f, text, loc[1]-1)
			if !ok {
				continue
			}
			parts := splitTopLevel(args)
			if len(parts) < 2 {
				continue
			}
			regPath, ok := pyUnquote(parts[0])
			if !ok {
				continue
			}
			vs, ln := strings.TrimSpace(parts[1]), lineAt(text, loc[0])
			_, src := cache.resolveSymbol(f, text, vs)
			bases, _, _ := pyClassBody(src, pyShortName(vs))
			prefixes := []string{prefix}
			if rps := routerMounts[f][recv]; len(rps) > 0 {
				prefixes = make([]string, 0, len(rps))
				for _, rp := range rps {
					prefixes = append(prefixes, joinPrefix(prefix, rp))
				}
			}
			for _, pfx := range prefixes {
				colURI := genericURI(pfx, cleanDjangoPath(regPath))
				itemURI := genericURI(colURI, "{}")
				specs := []struct{ m, u string }{{"GET", colURI}, {"POST", colURI}, {"GET", itemURI}, {"PUT", itemURI}, {"PATCH", itemURI}, {"DELETE", itemURI}}
				if strings.Contains(bases, "ReadOnlyModelViewSet") {
					specs = []struct{ m, u string }{{"GET", colURI}, {"GET", itemURI}}
				}
				for _, sp := range specs {
					if !add(backRoute{method: sp.m, uri: sp.u, action: fmt.Sprintf("%s:%d %s", f, ln, vs)}) {
						return
					}
				}
			}
		}
	})
}

func (fastapiBack) Routes(files []string, _ fsx.Lines) []backRoute {
	routes, _ := fastapiRoutesCapped(commonRealRoot(files), files)
	return routes
}

func fastapiRoutesCapped(realRoot string, files []string) ([]backRoute, bool) {
	files = slices.Clone(files)
	slices.Sort(files)
	cache := newPyCache(realRoot)
	texts, routerPrefix := map[string]string{}, map[string]map[string]string{}
	mounts, mounted, mountedRouters := map[string][]pyMount{}, map[string]bool{}, map[string]bool{}
	for _, f := range files {
		if !isPySource(f) {
			continue
		}
		src, ok := cache.read(f)
		if !ok {
			continue
		}
		texts[f], routerPrefix[f] = src, map[string]string{}
		pIdx := cache.parenIndex(f, src)
		if len(pIdx) == 0 {
			continue
		}
		for _, m := range fastapiRouterRe.FindAllStringSubmatchIndex(src, -1) {
			if args, _, ok := pIdx.block(src, m[1]-1); ok {
				if pm := pyKwPrefixRe.FindStringSubmatch(args); pm != nil {
					routerPrefix[f][src[m[2]:m[3]]] = pm[1]
				}
			}
		}
		imp := cache.getImports(f, src)
		origs := pyImportOrigs(src)
		for pos := 0; pos < len(src); {
			rel := strings.Index(src[pos:], ".include_router")
			if rel < 0 {
				break
			}
			idx := pos + rel + len(".include_router")
			pos = idx
			for idx < len(src) && (src[idx] == ' ' || src[idx] == '\t') {
				idx++
			}
			if idx >= len(src) || src[idx] != '(' {
				continue
			}
			args, _, ok := pIdx.block(src, idx)
			if !ok {
				continue
			}
			parts := splitTopLevel(args)
			if len(parts) == 0 {
				continue
			}
			ref := strings.TrimSpace(parts[0])
			head, tail, hasDot := strings.Cut(ref, ".")
			target := imp[ref]
			rVar := ""
			if target != "" {
				if o := origs[ref]; o != "" {
					rVar = o
				}
			} else {
				target = imp[head]
				if hasDot {
					rVar = tail
				}
			}
			if target == "" {
				continue
			}
			pref := ""
			if pm := pyKwPrefixRe.FindStringSubmatch(args); pm != nil {
				pref = pm[1]
			}
			mounts[f] = append(mounts[f], pyMount{pref, target, rVar})
			if rVar != "" {
				mountedRouters[target+"\x00"+rVar] = true
			} else {
				mounted[target] = true
			}
		}
	}
	return pyWalk(files, texts, mounts, mounted, func(f, text, prefix, routerVar string, add func(backRoute) bool) {
		pIdx := cache.parenIndex(f, text)
		if len(pIdx) == 0 {
			return
		}
		clean := pyBlankTripleQuotes(text)
		for _, dm := range fastapiDecRe.FindAllStringSubmatchIndex(clean, -1) {
			rName := text[dm[2]:dm[3]]
			if routerVar != "" {
				if rName != routerVar {
					continue
				}
			} else if mountedRouters[f+"\x00"+rName] {
				continue
			}
			args, closeIdx, ok := cache.parenBlock(f, text, dm[1]-1)
			if !ok {
				continue
			}
			rawPath, handler := "", "inline"
			if parts := splitTopLevel(args); len(parts) > 0 {
				rawPath, _ = pyUnquote(parts[0])
			}
			after := strings.SplitN(text[closeIdx:], "\n", 9)
			for _, lnText := range after[1:] {
				t := strings.TrimSpace(lnText)
				if t == "" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "#") {
					continue
				}
				if nm := pyDefNameRe.FindStringSubmatch(lnText); nm != nil {
					handler = nm[1]
				}
				break
			}
			ln := lineAt(text, dm[0])
			if !add(backRoute{method: strings.ToUpper(text[dm[4]:dm[5]]), uri: genericURI(joinPrefix(prefix, routerPrefix[f][rName]), rawPath), action: fmt.Sprintf("%s:%d %s", f, ln, handler)}) {
				return
			}
		}
	})
}

// pyBlankTripleQuotes replaces triple-quoted string contents with spaces while preserving byte offsets and newlines.
func pyBlankTripleQuotes(src string) string {
	b := []byte(src)
	var triple byte
	for i := 0; i < len(b); i++ {
		if triple != 0 {
			if b[i] == '\\' && i+1 < len(b) {
				b[i] = ' '
				if b[i+1] != '\n' {
					b[i+1] = ' '
				}
				i++
				continue
			}
			if i+2 < len(b) && b[i] == triple && b[i+1] == triple && b[i+2] == triple {
				b[i], b[i+1], b[i+2] = ' ', ' ', ' '
				i += 2
				triple = 0
				continue
			}
			if b[i] != '\n' {
				b[i] = ' '
			}
			continue
		}
		if b[i] == '#' {
			for i < len(b) && b[i] != '\n' {
				i++
			}
			continue
		}
		if (b[i] == '"' || b[i] == '\'') && i+2 < len(b) && b[i+1] == b[i] && b[i+2] == b[i] {
			triple = b[i]
			b[i], b[i+1], b[i+2] = ' ', ' ', ' '
			i += 2
		}
	}
	return string(b)
}

func pyStripCommentsAndDocstrings(src string) string {
	var out strings.Builder
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		if (strings.HasPrefix(t, `"""`) && strings.HasSuffix(t, `"""`) && len(t) >= 6) ||
			(strings.HasPrefix(t, `'''`) && strings.HasSuffix(t, `'''`) && len(t) >= 6) {
			continue
		}
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

func pyDjangoAppName(file string) string {
	dir := filepath.Dir(file)
	app := strings.ToLower(filepath.Base(dir))
	if app == "models" {
		app = strings.ToLower(filepath.Base(filepath.Dir(dir)))
	}
	return app
}

func pyTableFiles(table string, files []string, all fsx.Lines) ([]string, []string) {
	var models []string
	for _, f := range files {
		src, ok := readNodeFile(f)
		if !ok {
			continue
		}
		for _, line := range strings.Split(src, "\n") {
			cm := pyClassRe.FindStringSubmatch(line)
			if cm == nil {
				continue
			}
			cls, bases := cm[2], cm[3]
			_, body, _ := pyClassBody(src, cls)
			bodyStr := strings.Join(body, "\n")
			if strings.Contains(bases, "models.Model") {
				tbl := pyDjangoAppName(f) + "_" + strings.ToLower(cls)
				if dm := pyDbTableRe.FindStringSubmatch(bodyStr); dm != nil {
					tbl = dm[1]
				}
				if tbl == table {
					models = append(models, cls)
				}
			} else if tm := pyTableNameRe.FindStringSubmatch(bodyStr); tm != nil && tm[1] == table {
				models = append(models, cls)
			}
		}
	}
	slices.Sort(models)
	models = slicesCompact(models)
	names := []string{regexp.QuoteMeta(table)}
	for _, m := range models {
		names = append(names, regexp.QuoteMeta(m))
	}
	seen := map[string]bool{}
	var used []string
	for _, h := range fsx.Grep(regexp.MustCompile(`\b(`+strings.Join(names, "|")+`)\b`), files, all) {
		if !seen[h.File] {
			seen[h.File] = true
			used = append(used, h.File)
		}
	}
	return used, models
}

var (
	pyTablesMu   sync.Mutex
	pyTablesLast struct {
		root, file, raw string
		out             []string
	}
)

func pyTables(realRoot, file string) []string {
	raw, ok := readNodeFile(file)
	if !ok {
		return nil
	}
	pyTablesMu.Lock()
	if pyTablesLast.root == realRoot && pyTablesLast.file == file && pyTablesLast.raw == raw {
		out := slices.Clone(pyTablesLast.out)
		pyTablesMu.Unlock()
		return out
	}
	pyTablesMu.Unlock()
	scanFiles, seen := []string{file}, map[string]bool{file: true}
	addImps := func(f, src string) {
		for _, target := range pyImports(realRoot, f, src) {
			if !seen[target] {
				seen[target] = true
				scanFiles = append(scanFiles, target)
			}
		}
	}
	addImps(file, raw)
	for _, sf := range slices.Clone(scanFiles[1:]) {
		if s, ok := readNodeFile(sf); ok {
			addImps(sf, s)
		}
	}
	var allText strings.Builder
	srcs := map[string]string{}
	for _, sf := range scanFiles {
		if s, ok := readNodeFile(sf); ok {
			srcs[sf] = s
			allText.WriteString(pyStripCommentsAndDocstrings(s))
		}
	}
	combined, tables := allText.String(), map[string]bool{}
	for sf, src := range srcs {
		for _, m := range pyTableNameRe.FindAllStringSubmatch(src, -1) {
			tables[m[1]] = true
		}
		for _, line := range strings.Split(src, "\n") {
			cm := pyClassRe.FindStringSubmatch(line)
			if cm == nil {
				continue
			}
			cls, bases := cm[2], cm[3]
			_, body, _ := pyClassBody(src, cls)
			bodyStr := strings.Join(body, "\n")
			if strings.Contains(bases, "models.Model") {
				tbl := pyDjangoAppName(sf) + "_" + strings.ToLower(cls)
				if dm := pyDbTableRe.FindStringSubmatch(bodyStr); dm != nil {
					tbl = dm[1]
				}
				if strings.Contains(combined, cls+".objects") || sf == file {
					tables[tbl] = true
				}
			} else if strings.Contains(bases, "SQLModel") && strings.Contains(bases, "table=True") {
				tbl := strings.ToLower(cls)
				if tm := pyTableNameRe.FindStringSubmatch(bodyStr); tm != nil {
					tbl = tm[1]
				}
				tables[tbl] = true
			}
		}
	}
	out := make([]string, 0, len(tables))
	for t := range tables {
		out = append(out, t)
	}
	slices.Sort(out)
	pyTablesMu.Lock()
	pyTablesLast.root, pyTablesLast.file, pyTablesLast.raw, pyTablesLast.out = realRoot, file, raw, slices.Clone(out)
	pyTablesMu.Unlock()
	return out
}

var (
	djangoAppNameRe = regexp.MustCompile(`(?m)^\s*app_name\s*=\s*['"]([^'"]+)['"]`)
	djangoKwNameRe  = regexp.MustCompile(`^\s*name\s*=\s*['"]([^'"]+)['"]\s*$`)
)

// djangoPathName extracts the route name from path()/re_path() trailing arguments, prefixed with app_name: when set.
func djangoPathName(appName string, extra []string) string {
	for _, p := range extra {
		if m := djangoKwNameRe.FindStringSubmatch(p); m != nil {
			if appName != "" {
				return appName + ":" + m[1]
			}
			return m[1]
		}
	}
	return ""
}
