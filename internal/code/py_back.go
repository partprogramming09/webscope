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

const (
	maxPyRoutes = 2000 // routes collected per backend walk
	maxPyVisits = 4000 // router/urlconf file visits per backend walk
)

type djangoBack struct{}
type fastapiBack struct{}
type pyMount struct{ prefix, target string }

func (djangoBack) Name() string    { return "django" }
func (djangoBack) Exact() bool     { return true }
func (djangoBack) Exts() []string  { return []string{".py"} }
func (fastapiBack) Name() string   { return "fastapi" }
func (fastapiBack) Exact() bool    { return true }
func (fastapiBack) Exts() []string { return []string{".py"} }
func isPyBack(b Backend) bool      { return b.Name() == "django" || b.Name() == "fastapi" }

func isPySource(f string) bool {
	b := strings.ToLower(filepath.Base(f))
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
	pyFromImportRe   = regexp.MustCompile(`(?m)^\s*from\s+(\.+[\w.]*|[A-Za-z_][\w.]*)\s+import\s+([^\n#]+)`)
	pyImportRe       = regexp.MustCompile(`(?m)^\s*import\s+([A-Za-z_][\w.]*)(?:\s+as\s+([A-Za-z_]\w*))?`)
	pyStrLitRe       = regexp.MustCompile(`^[rRuUbBfF]*['"]([^'"]*)['"]$`)
	pyKwPrefixRe     = regexp.MustCompile(`\bprefix\s*=\s*[rRuUbBfF]*['"]([^'"]*)['"]`)
	djangoPathCallRe = regexp.MustCompile(`\b(?:re_path|path)\s*\(`)
	djangoIncludeRe  = regexp.MustCompile(`\binclude\s*\(\s*[rRuUbBfF]*['"]([^'"]+)['"]`)
	djangoRegRe      = regexp.MustCompile(`\b[A-Za-z_]\w*\.register\s*\(`)
	djangoAngleRe    = regexp.MustCompile(`<[^>]+>`)
	djangoRegexGrpRe = regexp.MustCompile(`\([^)]*\)`)
	djangoAPIViewRe  = regexp.MustCompile(`@api_view\s*\(\s*\[([^\]]*)\]`)
	djangoHTTPDefRe  = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(get|post|put|patch|delete)\s*\(`)
	fastapiRouterRe  = regexp.MustCompile(`(?m)^\s*([A-Za-z_]\w*)\s*=\s*APIRouter\s*\(`)
	fastapiIncRe     = regexp.MustCompile(`\b[A-Za-z_]\w*\.include_router\s*\(`)
	fastapiDecRe     = regexp.MustCompile(`^\s*@([A-Za-z_]\w*)\.(get|post|put|patch|delete)\s*\(`)
	pyDefNameRe      = regexp.MustCompile(`^\s*(?:async\s+)?def\s+([A-Za-z_]\w*)\s*\(`)
	pyClassRe        = regexp.MustCompile(`^(\s*)class\s+([A-Za-z_]\w*)\s*(?:\(([^)]*)\))?\s*:`)
	pyDbTableRe      = regexp.MustCompile(`\bdb_table\s*=\s*['"]([^'"]+)['"]`)
	pyTableNameRe    = regexp.MustCompile(`\b__tablename__\s*=\s*['"]([^'"]+)['"]`)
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

func pyShortName(sym string) string {
	if _, tail, ok := strings.Cut(sym, "."); ok {
		return tail
	}
	return sym
}

func djangoViewMethods(realRoot, file, text, sym string, isClass bool) []string {
	_, src := pyResolveSymbolText(realRoot, file, text, sym)
	name := pyShortName(sym)
	if isClass {
		_, body, ok := pyClassBody(src, name)
		if !ok {
			return nil
		}
		var out []string
		for _, line := range body {
			if m := djangoHTTPDefRe.FindStringSubmatch(line); m != nil {
				out = append(out, strings.ToUpper(m[1]))
			}
		}
		return out
	}
	lines := strings.Split(src, "\n")
	defRe := regexp.MustCompile(`^\s*(?:async\s+)?def\s+` + regexp.QuoteMeta(name) + `\s*\(`)
	for i, line := range lines {
		if !defRe.MatchString(line) {
			continue
		}
		for j := i - 1; j >= 0 && j >= i-5; j-- {
			t := strings.TrimSpace(lines[j])
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
			if !strings.HasPrefix(t, "@") {
				break
			}
			if m := djangoAPIViewRe.FindStringSubmatch(t); m != nil {
				var out []string
				for _, p := range strings.Split(m[1], ",") {
					if v, ok := pyUnquote(p); ok && v != "" {
						out = append(out, strings.ToUpper(v))
					}
				}
				return out
			}
		}
		break
	}
	return nil
}

// pyWalk traverses mounted router/urlconf files with cycle guard and route/visit caps.
func pyWalk(files []string, texts map[string]string, mounts map[string][]pyMount, mounted map[string]bool, extract func(f, text, prefix string, add func(backRoute) bool)) ([]backRoute, bool) {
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
	var walk func(f, prefix string, seen map[string]bool)
	walk = func(f, prefix string, seen map[string]bool) {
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
		extract(f, text, prefix, add)
		for _, mt := range mounts[f] {
			if !capped {
				walk(mt.target, joinPrefix(prefix, mt.prefix), seen)
			}
		}
	}
	for _, f := range files {
		if _, ok := texts[f]; ok && !mounted[f] && !capped {
			walk(f, "", map[string]bool{})
		}
	}
	for _, f := range files {
		if _, ok := texts[f]; ok && !visited[f] && !capped {
			walk(f, "", map[string]bool{})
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
	texts, mounts, mounted := map[string]string{}, map[string][]pyMount{}, map[string]bool{}
	for _, f := range files {
		if !isPySource(f) {
			continue
		}
		if src, ok := readNodeFile(f); ok {
			texts[f] = src
			for _, loc := range djangoPathCallRe.FindAllStringIndex(src, -1) {
				if args, _, ok := parenBlock(src, loc[1]-1); ok {
					if parts := splitTopLevel(args); len(parts) >= 2 {
						if p, ok := pyUnquote(parts[0]); ok {
							if im := djangoIncludeRe.FindStringSubmatch(parts[1]); im != nil {
								if target := resolvePyModule(realRoot, f, im[1]); target != "" {
									mounts[f] = append(mounts[f], pyMount{cleanDjangoPath(p), target})
									mounted[target] = true
								}
							}
						}
					}
				}
			}
		}
	}
	return pyWalk(files, texts, mounts, mounted, func(f, text, prefix string, add func(backRoute) bool) {
		for _, loc := range djangoPathCallRe.FindAllStringIndex(text, -1) {
			args, _, ok := parenBlock(text, loc[1]-1)
			if !ok {
				continue
			}
			parts := splitTopLevel(args)
			if len(parts) < 2 || djangoIncludeRe.MatchString(parts[1]) {
				continue
			}
			rawPath, ok := pyUnquote(parts[0])
			if !ok {
				continue
			}
			uri, ln, h := genericURI(prefix, cleanDjangoPath(rawPath)), lineAt(text, loc[0]), strings.TrimSpace(parts[1])
			if idx := strings.Index(h, ".as_view("); idx > 0 {
				cls := strings.TrimSpace(h[:idx])
				methods := djangoViewMethods(realRoot, f, text, cls, true)
				if len(methods) == 0 {
					if !add(backRoute{"ANY", uri, fmt.Sprintf("%s:%d %s", f, ln, cls)}) {
						return
					}
				}
				for _, m := range methods {
					if !add(backRoute{m, uri, fmt.Sprintf("%s:%d %s.%s", f, ln, cls, strings.ToLower(m))}) {
						return
					}
				}
				continue
			}
			methods := djangoViewMethods(realRoot, f, text, h, false)
			if len(methods) == 0 {
				methods = []string{"ANY"}
			}
			for _, m := range methods {
				if !add(backRoute{m, uri, fmt.Sprintf("%s:%d %s", f, ln, h)}) {
					return
				}
			}
		}
		for _, loc := range djangoRegRe.FindAllStringIndex(text, -1) {
			args, _, ok := parenBlock(text, loc[1]-1)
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
			_, src := pyResolveSymbolText(realRoot, f, text, vs)
			bases, _, _ := pyClassBody(src, pyShortName(vs))
			colURI := genericURI(prefix, cleanDjangoPath(regPath))
			itemURI := genericURI(colURI, "{}")
			specs := []struct{ m, u string }{{"GET", colURI}, {"POST", colURI}, {"GET", itemURI}, {"PUT", itemURI}, {"PATCH", itemURI}, {"DELETE", itemURI}}
			if strings.Contains(bases, "ReadOnlyModelViewSet") {
				specs = []struct{ m, u string }{{"GET", colURI}, {"GET", itemURI}}
			}
			for _, sp := range specs {
				if !add(backRoute{sp.m, sp.u, fmt.Sprintf("%s:%d %s", f, ln, vs)}) {
					return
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
	texts, routerPrefix := map[string]string{}, map[string]map[string]string{}
	mounts, mounted := map[string][]pyMount{}, map[string]bool{}
	for _, f := range files {
		if !isPySource(f) {
			continue
		}
		src, ok := readNodeFile(f)
		if !ok {
			continue
		}
		texts[f], routerPrefix[f] = src, map[string]string{}
		for _, m := range fastapiRouterRe.FindAllStringSubmatchIndex(src, -1) {
			if args, _, ok := parenBlock(src, m[1]-1); ok {
				if pm := pyKwPrefixRe.FindStringSubmatch(args); pm != nil {
					routerPrefix[f][src[m[2]:m[3]]] = pm[1]
				}
			}
		}
		imp := pyImports(realRoot, f, src)
		for _, loc := range fastapiIncRe.FindAllStringIndex(src, -1) {
			args, _, ok := parenBlock(src, loc[1]-1)
			parts := splitTopLevel(args)
			if !ok || len(parts) == 0 {
				continue
			}
			ref := strings.TrimSpace(parts[0])
			head, _, _ := strings.Cut(ref, ".")
			target := imp[ref]
			if target == "" {
				target = imp[head]
			}
			if target == "" {
				continue
			}
			pref := ""
			if pm := pyKwPrefixRe.FindStringSubmatch(args); pm != nil {
				pref = pm[1]
			}
			mounts[f] = append(mounts[f], pyMount{pref, target})
			mounted[target] = true
		}
	}
	return pyWalk(files, texts, mounts, mounted, func(f, text, prefix string, add func(backRoute) bool) {
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			dm := fastapiDecRe.FindStringSubmatchIndex(line)
			if dm == nil {
				continue
			}
			args, _, ok := parenBlock(line, dm[1]-1)
			if !ok {
				continue
			}
			rawPath, handler := "", "inline"
			if parts := splitTopLevel(args); len(parts) > 0 {
				rawPath, _ = pyUnquote(parts[0])
			}
			for j := i + 1; j < len(lines) && j <= i+6; j++ {
				if t := strings.TrimSpace(lines[j]); t == "" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "#") {
					continue
				}
				if nm := pyDefNameRe.FindStringSubmatch(lines[j]); nm != nil {
					handler = nm[1]
				}
				break
			}
			if !add(backRoute{strings.ToUpper(line[dm[4]:dm[5]]), genericURI(joinPrefix(prefix, routerPrefix[f][line[dm[2]:dm[3]]]), rawPath), fmt.Sprintf("%s:%d %s", f, i+1, handler)}) {
				return
			}
		}
	})
}

func pyTables(realRoot, file string) []string {
	raw, ok := readNodeFile(file)
	if !ok {
		return nil
	}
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
			allText.WriteString(s + "\n")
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
				tbl := strings.ToLower(filepath.Base(filepath.Dir(sf))) + "_" + strings.ToLower(cls)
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
	return out
}
