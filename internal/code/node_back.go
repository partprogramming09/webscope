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
	maxNodeRoutes = 2000 // routes collected per backend walk
	maxNodeVisits = 4000 // router file visits per backend walk
)

type expressBack struct{}
type nestBack struct{}

func (expressBack) Name() string   { return "express" }
func (expressBack) Exact() bool    { return true }
func (expressBack) Exts() []string { return []string{".js", ".mjs", ".cjs", ".ts"} }
func (nestBack) Name() string      { return "nest" }
func (nestBack) Exact() bool       { return true }
func (nestBack) Exts() []string    { return []string{".js", ".mjs", ".cjs", ".ts"} }

func isNodeBack(b Backend) bool   { return b.Name() == "express" || b.Name() == "nest" }
func isDirectBack(b Backend) bool { return isNodeBack(b) || isPyBack(b) || isJvmNetBack(b) }
func isNodeSource(root, f string) bool {
	b := strings.ToLower(filepath.Base(f))
	if strings.HasSuffix(b, ".d.ts") || strings.Contains(b, ".spec.") || strings.Contains(b, ".test.") || strings.Contains(b, ".e2e-spec.") {
		return false
	}
	checkPath := f
	if root != "" {
		if rel, err := filepath.Rel(root, f); err == nil {
			checkPath = rel
		}
	}
	for _, seg := range strings.Split(strings.ToLower(filepath.ToSlash(checkPath)), "/") {
		if seg == "test" || seg == "tests" || seg == "__tests__" {
			return false
		}
	}
	return true
}

// readNodeFile reads path only if it is a regular file within fsx.MaxBytes.
func readNodeFile(path string) (string, bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > fsx.MaxBytes {
		return "", false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

func stripJSComments(s string) string {
	s = jsBlockCommentRe.ReplaceAllString(s, " ")
	return jsLineCommentRe.ReplaceAllString(s, "")
}

var (
	jsBlockCommentRe   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	jsLineCommentRe    = regexp.MustCompile(`(?m)//[^\n]*`)
	nodeImportFromRe   = regexp.MustCompile(`(?m)^\s*import\s+((?:\{[^}]*\}|[^;\n]+?))\s+from\s+['"]([^'"]+)['"]`)
	nodeRequireRe      = regexp.MustCompile(`(?m)(?:const|let|var)\s+([^=\n]+?)\s*=\s*require\(\s*['"]([^'"]+)['"]\s*\)`)
	expressVerbStartRe = regexp.MustCompile(`\b[A-Za-z_$][\w$]*\.(get|post|put|patch|delete)\(\s*['"` + "`" + `](/[^'"` + "`" + `]*)['"` + "`" + `]`)
	expressRouteRe     = regexp.MustCompile(`\b[A-Za-z_$][\w$]*\.route\(\s*['"` + "`" + `](/[^'"` + "`" + `]*)['"` + "`" + `]\s*\)`)
	expressChainRe     = regexp.MustCompile(`\.(get|post|put|patch|delete)\(([^)]*)\)`)
	expressUseStartRe  = regexp.MustCompile(`\b[A-Za-z_$][\w$]*\.use\(`)
	jsIdentRe          = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	jsQuotedStrRe      = regexp.MustCompile(`^['"` + "`" + `]([^'"` + "`" + `]*)['"` + "`" + `]$`)
	nestGlobalPrefixRe = regexp.MustCompile(`\.setGlobalPrefix\(\s*['"]([^'"]*)['"]`)
	nestControllerRe   = regexp.MustCompile(`@Controller\(`)
	nestClassRe        = regexp.MustCompile(`\bclass\s+([A-Za-z_$][\w$]*)`)
	nestMethodDecRe    = regexp.MustCompile(`@(Get|Post|Put|Patch|Delete|All)\(`)
	nestMethodNameRe   = regexp.MustCompile(`^\s*(?:public\s+|private\s+|protected\s+)?(?:async\s+)?([A-Za-z_$][\w$]*)\s*\(`)
	nestObjPathRe      = regexp.MustCompile(`\bpath\s*:\s*(?:['"]([^'"]*)['"]|\[([^\]]*)\])`)
	prismaModelBlockRe = regexp.MustCompile(`(?s)model\s+(\w+)\s*\{([^}]*)\}`)
	prismaMapRe        = regexp.MustCompile(`@@map\(\s*['"]([^'"]+)['"]\s*\)`)
	prismaCallRe       = regexp.MustCompile(`\bprisma\.([A-Za-z_$][\w$]*)\.`)
	typeormEntityRe    = regexp.MustCompile(`@Entity\(\s*(?:['"]([^'"]+)['"]|\{\s*[^}]*\bname\s*:\s*['"]([^'"]+)['"][^}]*\})?\s*\)`)
	typeormRepoRe      = regexp.MustCompile(`\bRepository<\s*([A-Za-z_$][\w$]*)\s*>`)
	knexTableRe        = regexp.MustCompile(`\b(?:knex|db)\(\s*['"` + "`" + `]([A-Za-z_][\w]*)['"` + "`" + `]\s*\)`)
	sequelizeTableRe   = regexp.MustCompile(`\btableName\s*:\s*['"]([^'"]+)['"]`)
)

func commonRealRoot(files []string) string {
	if len(files) == 0 {
		return ""
	}
	dir := filepath.Dir(files[0])
	for _, f := range files[1:] {
		for d := filepath.Dir(f); dir != "" && dir != string(filepath.Separator) && d != dir && !strings.HasPrefix(d, dir+string(filepath.Separator)); {
			if next := filepath.Dir(dir); next == dir {
				break
			} else {
				dir = next
			}
		}
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// resolveNodeImport resolves a relative JS/TS import within realRoot; anything outside realRoot returns "".
func resolveNodeImport(realRoot, fromFile, spec string) string {
	if !strings.HasPrefix(spec, ".") || realRoot == "" {
		return ""
	}
	base := filepath.Join(filepath.Dir(fromFile), spec)
	for _, c := range []string{base, base + ".ts", base + ".js", base + ".mjs", base + ".cjs", filepath.Join(base, "index.ts"), filepath.Join(base, "index.js")} {
		if info, err := os.Stat(c); err != nil || info.IsDir() {
			continue
		}
		if real, err := filepath.EvalSymlinks(c); err == nil && (real == realRoot || strings.HasPrefix(real, realRoot+string(filepath.Separator))) {
			return real
		}
	}
	return ""
}

func nodeImports(realRoot, file, text string) map[string]string {
	out := map[string]string{}
	add := func(binding, spec string) {
		target := resolveNodeImport(realRoot, file, spec)
		if target == "" {
			return
		}
		binding = strings.TrimSpace(binding)
		if strings.HasPrefix(binding, "* as ") {
			out[strings.TrimSpace(strings.TrimPrefix(binding, "* as "))] = target
			return
		}
		for _, part := range strings.Split(strings.NewReplacer("{", ",", "}", "").Replace(binding), ",") {
			p := strings.TrimSpace(part)
			if _, alias, ok := strings.Cut(p, " as "); ok {
				p = strings.TrimSpace(alias)
			} else if _, alias, ok := strings.Cut(p, ":"); ok {
				p = strings.TrimSpace(alias)
			}
			if p != "" {
				out[p] = target
			}
		}
	}
	for _, m := range nodeImportFromRe.FindAllStringSubmatch(text, -1) {
		add(m[1], m[2])
	}
	for _, m := range nodeRequireRe.FindAllStringSubmatch(text, -1) {
		add(m[1], m[2])
	}
	return out
}

func expressHandler(rest string) string {
	for parts := strings.Split(rest, ","); len(parts) > 0; parts = parts[:len(parts)-1] {
		p := strings.TrimSpace(parts[len(parts)-1])
		if p == "" {
			continue
		}
		if strings.ContainsAny(p, "()={}> ") || strings.HasPrefix(p, "function") {
			return "inline"
		}
		return p
	}
	return "inline"
}

func joinPrefix(a, b string) string {
	return strings.Trim(strings.Trim(a, "/")+"/"+strings.Trim(b, "/"), "/")
}

// parenIndex maps each '(' byte offset in a text to its matching ')' byte offset.
type parenIndex map[int]int

// indexParens matches all '(' and ')' in text in a single linear pass, respecting quotes and backslash escapes.
func indexParens(text string) parenIndex {
	closeOf := make(parenIndex)
	var stack []int
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if quote != 0 {
			if ch == '\\' && i+1 < len(text) {
				i++
				continue
			}
			if ch == quote || (ch == '\n' && quote != '`') {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			stack = append(stack, i)
		case ')':
			if n := len(stack); n > 0 {
				closeOf[stack[n-1]] = i
				stack = stack[:n-1]
			}
		}
	}
	return closeOf
}

// block returns the substring inside the matching ( ... ) starting at openIdx, plus the index after ')'.
func (p parenIndex) block(text string, openIdx int) (string, int, bool) {
	closeIdx, ok := p[openIdx]
	if !ok || openIdx < 0 || closeIdx <= openIdx || closeIdx >= len(text) {
		return "", 0, false
	}
	return text[openIdx+1 : closeIdx], closeIdx + 1, true
}

const maxParenScan = 64 * 1024 // bytes scanned forward from '(' before giving up

// parenBlock returns the substring inside the matching ( ... ) starting at openIdx, plus the index after ')'.
func parenBlock(text string, openIdx int) (string, int, bool) {
	if openIdx < 0 || openIdx >= len(text) || text[openIdx] != '(' {
		return "", 0, false
	}
	limit := len(text)
	if limit > openIdx+maxParenScan {
		limit = openIdx + maxParenScan
	}
	depth := 0
	var quote byte
	for i := openIdx; i < limit; i++ {
		ch := text[i]
		if quote != 0 {
			if ch == '\\' && i+1 < limit {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return text[openIdx+1 : i], i + 1, true
			}
		}
	}
	return "", 0, false
}

// splitTopLevel splits s on commas at nesting depth 0, respecting quotes and (), {}, [].
func splitTopLevel(s string) []string {
	var parts []string
	start, depth := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(', '{', '[':
			depth++
		case ')', '}', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if rest := s[start:]; strings.TrimSpace(rest) != "" {
		parts = append(parts, rest)
	}
	return parts
}

func (expressBack) Routes(files []string, _ fsx.Lines) []backRoute {
	routes, _ := expressRoutesCapped(commonRealRoot(files), files)
	return routes
}

func expressRoutes(realRoot string, files []string) []backRoute {
	routes, _ := expressRoutesCapped(realRoot, files)
	return routes
}

func expressRoutesCapped(realRoot string, files []string) ([]backRoute, bool) {
	files = slices.Clone(files)
	slices.Sort(files)
	texts := map[string]string{}
	type mount struct{ prefix, target string }
	mounts, mounted := map[string][]mount{}, map[string]bool{}
	parens := map[string]parenIndex{}
	for _, f := range files {
		if !isNodeSource(realRoot, f) {
			continue
		}
		src, ok := readNodeFile(f)
		if !ok {
			continue
		}
		texts[f] = src
		pIdx := indexParens(src)
		parens[f] = pIdx
		imp := nodeImports(realRoot, f, src)
		for _, loc := range expressUseStartRe.FindAllStringIndex(src, -1) {
			argsBody, _, ok := pIdx.block(src, loc[1]-1)
			if !ok {
				continue
			}
			parts := splitTopLevel(argsBody)
			if len(parts) == 0 {
				continue
			}
			prefix := ""
			if m := jsQuotedStrRe.FindStringSubmatch(strings.TrimSpace(parts[0])); m != nil {
				prefix = m[1]
				parts = parts[1:]
			}
			if len(parts) == 0 {
				continue
			}
			last := strings.TrimSpace(parts[len(parts)-1])
			if !jsIdentRe.MatchString(last) {
				continue
			}
			if target := imp[last]; target != "" {
				mounts[f] = append(mounts[f], mount{prefix, target})
				mounted[target] = true
			}
		}
	}
	var routes []backRoute
	visited := map[string]bool{}
	visits, capped := 0, false
	addRoute := func(r backRoute) bool {
		if len(routes) >= maxNodeRoutes {
			capped = true
			return false
		}
		routes = append(routes, r)
		return true
	}
	var walk func(f, prefix string, seen map[string]bool)
	walk = func(f, prefix string, seen map[string]bool) {
		if capped {
			return
		}
		text, ok := texts[f]
		if !ok || seen[f] {
			return
		}
		visits++
		if visits > maxNodeVisits {
			capped = true
			return
		}
		visited[f] = true
		seen[f] = true
		defer delete(seen, f)

		// 1) router.route('/path').get(...).post(...)
		routePath := ""
		for i, line := range strings.Split(text, "\n") {
			if rm := expressRouteRe.FindStringSubmatch(line); rm != nil {
				routePath = rm[1]
				rest := line[strings.Index(line, rm[0])+len(rm[0]):]
				for _, cm := range expressChainRe.FindAllStringSubmatch(rest, -1) {
					if !addRoute(backRoute{method: strings.ToUpper(cm[1]), uri: genericURI(prefix, routePath), action: fmt.Sprintf("%s:%d %s", f, i+1, expressHandler(cm[2]))}) {
						return
					}
				}
				if strings.Contains(rest, ";") {
					routePath = ""
				}
				continue
			}
			if routePath != "" {
				if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, ".") {
					for _, cm := range expressChainRe.FindAllStringSubmatch(trimmed, -1) {
						if !addRoute(backRoute{method: strings.ToUpper(cm[1]), uri: genericURI(prefix, routePath), action: fmt.Sprintf("%s:%d %s", f, i+1, expressHandler(cm[2]))}) {
							return
						}
					}
					if strings.Contains(trimmed, ";") {
						routePath = ""
					}
					continue
				}
				routePath = ""
			}
		}

		// 2) Direct verb calls (supports multiline calls and any router identifier, requires leading "/").
		pIdx := parens[f]
		for _, m := range expressVerbStartRe.FindAllStringSubmatchIndex(text, -1) {
			openIdx := strings.IndexByte(text[m[0]:m[1]], '(')
			if openIdx < 0 {
				continue
			}
			argsBody, _, ok := pIdx.block(text, m[0]+openIdx)
			if !ok {
				continue
			}
			method := strings.ToUpper(text[m[2]:m[3]])
			path := text[m[4]:m[5]]
			rest := ""
			if comma := strings.IndexByte(argsBody, ','); comma >= 0 {
				rest = argsBody[comma+1:]
			}
			if !addRoute(backRoute{method: method, uri: genericURI(prefix, path), action: fmt.Sprintf("%s:%d %s", f, lineAt(text, m[0]), expressHandler(rest))}) {
				return
			}
		}

		for _, mt := range mounts[f] {
			walk(mt.target, joinPrefix(prefix, mt.prefix), seen)
			if capped {
				return
			}
		}
	}
	for _, f := range files {
		if _, ok := texts[f]; ok && !mounted[f] {
			walk(f, "", map[string]bool{})
			if capped {
				break
			}
		}
	}
	// Pure cycles: walk any remaining unvisited source file with empty prefix.
	if !capped {
		for _, f := range files {
			if _, ok := texts[f]; ok && !visited[f] {
				walk(f, "", map[string]bool{})
				if capped {
					break
				}
			}
		}
	}
	return routes, capped
}

func parseNestStringList(raw string) ([]string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{""}, true
	}
	if m := jsQuotedStrRe.FindStringSubmatch(raw); m != nil {
		return []string{m[1]}, true
	}
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		var out []string
		for _, p := range splitTopLevel(raw[1 : len(raw)-1]) {
			m := jsQuotedStrRe.FindStringSubmatch(strings.TrimSpace(p))
			if m == nil {
				return nil, false
			}
			out = append(out, m[1])
		}
		if len(out) > 0 {
			return out, true
		}
	}
	return nil, false
}

func parseNestControllerArg(arg string) (prefixes []string, literal bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return []string{""}, true
	}
	if list, ok := parseNestStringList(arg); ok {
		return list, true
	}
	if strings.HasPrefix(arg, "{") && strings.HasSuffix(arg, "}") {
		if m := nestObjPathRe.FindStringSubmatch(arg); m != nil {
			if m[2] != "" {
				if list, ok := parseNestStringList("[" + m[2] + "]"); ok {
					return list, true
				}
				return []string{"{}"}, false
			}
			return []string{m[1]}, true
		}
		return []string{""}, true
	}
	return []string{"{}"}, false
}

func (nestBack) Routes(files []string, _ fsx.Lines) []backRoute {
	return nestRoutes("", files)
}

func nestRoutes(root string, files []string) []backRoute {
	files = slices.Clone(files)
	slices.Sort(files)
	globalPrefix, texts := "", map[string]string{}
	for _, f := range files {
		if !isNodeSource(root, f) {
			continue
		}
		if src, ok := readNodeFile(f); ok {
			texts[f] = src
			if globalPrefix == "" {
				if m := nestGlobalPrefixRe.FindStringSubmatch(stripJSComments(src)); m != nil {
					globalPrefix = m[1]
				}
			}
		}
	}
	var routes []backRoute
	for _, f := range files {
		text, ok := texts[f]
		if !ok {
			continue
		}
		if !nestControllerRe.MatchString(text) {
			continue
		}
		lines := strings.Split(text, "\n")
		var ctrlPrefixes []string
		ctrlLiteral := true
		clsName := "Controller"
		inCtrl := false
		for i, line := range lines {
			if cm := nestControllerRe.FindStringIndex(line); cm != nil {
				arg, _, ok := parenBlock(line, cm[1]-1)
				if !ok {
					arg = ""
				}
				ctrlPrefixes, ctrlLiteral = parseNestControllerArg(arg)
				clsName = "Controller"
				inCtrl = true
				// Look ahead for the class name of this controller.
				for j := i; j < len(lines) && j <= i+8; j++ {
					if cl := nestClassRe.FindStringSubmatch(lines[j]); cl != nil {
						clsName = cl[1]
						break
					}
				}
				continue
			}
			if !inCtrl {
				continue
			}
			if cl := nestClassRe.FindStringSubmatch(line); cl != nil {
				clsName = cl[1]
				continue
			}
			dm := nestMethodDecRe.FindStringSubmatchIndex(line)
			if dm == nil {
				continue
			}
			method := strings.ToUpper(line[dm[2]:dm[3]])
			arg, _, ok := parenBlock(line, dm[1]-1)
			if !ok {
				arg = ""
			}
			subPaths, _ := parseNestStringList(arg)
			if len(subPaths) == 0 {
				subPaths = []string{""}
			}
			handler := clsName
			for j := i + 1; j < len(lines) && j <= i+6; j++ {
				if t := strings.TrimSpace(lines[j]); t == "" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "//") {
					continue
				}
				if nm := nestMethodNameRe.FindStringSubmatch(lines[j]); nm != nil {
					handler = clsName + "." + nm[1]
				}
				break
			}
			if !ctrlLiteral {
				handler += " (prefix not literal)"
			}
			for _, cp := range ctrlPrefixes {
				prefix := joinPrefix(globalPrefix, cp)
				for _, sp := range subPaths {
					routes = append(routes, backRoute{method: method, uri: genericURI(prefix, sp), action: fmt.Sprintf("%s:%d %s", f, i+1, handler)})
				}
			}
		}
	}
	return routes
}

func prismaMaps(realRoot string) map[string]string {
	out := map[string]string{}
	files, _, _ := fsx.WalkFiles(realRoot, func(n string) bool { return n == "schema.prisma" })
	for _, f := range files {
		if raw, ok := readNodeFile(f); ok {
			for _, m := range prismaModelBlockRe.FindAllStringSubmatch(raw, -1) {
				if mm := prismaMapRe.FindStringSubmatch(m[2]); mm != nil {
					out[strings.ToLower(m[1])] = mm[1]
				}
			}
		}
	}
	return out
}

func nodeTables(realRoot, file string, pmap map[string]string) []string {
	raw, ok := readNodeFile(file)
	if !ok {
		return nil
	}
	scanFiles, seen := []string{file}, map[string]bool{file: true}
	for _, target := range nodeImports(realRoot, file, raw) {
		if !seen[target] {
			seen[target] = true
			scanFiles = append(scanFiles, target)
		}
	}
	tables := map[string]bool{}
	scan := func(src string) {
		for _, m := range prismaCallRe.FindAllStringSubmatch(src, -1) {
			if mapped, ok := pmap[strings.ToLower(m[1])]; ok {
				tables[mapped] = true
			} else {
				tables[m[1]] = true
			}
		}
		for _, m := range typeormEntityRe.FindAllStringSubmatch(src, -1) {
			if t := m[1] + m[2]; t != "" {
				tables[t] = true
			}
		}
		for _, m := range knexTableRe.FindAllStringSubmatch(src, -1) {
			tables[m[1]] = true
		}
		for _, m := range sequelizeTableRe.FindAllStringSubmatch(src, -1) {
			tables[m[1]] = true
		}
	}
	for _, sf := range scanFiles {
		if s, ok := readNodeFile(sf); ok {
			scan(s)
			if sf != file {
				subImps := nodeImports(realRoot, sf, s)
				for _, m := range typeormRepoRe.FindAllStringSubmatch(s, -1) {
					if ent := subImps[m[1]]; ent != "" && !seen[ent] {
						seen[ent] = true
						if eb, ok := readNodeFile(ent); ok {
							scan(eb)
						}
					}
				}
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

func splitNodeAction(action string) (file, line, handler string) {
	where, handler, _ := strings.Cut(action, " ")
	if i := strings.LastIndex(where, ":"); i >= 0 {
		return where[:i], where[i+1:], handler
	}
	return where, "", handler
}

func (c *Tool) mapBackNode(st Stack, query, reqMethod string, captured bool) (string, error) {
	base, froot, err := c.frontBase()
	noFront := c.Front == ""
	if err != nil && !noFront {
		return "", err
	}
	files, root, err := fsx.SourceFiles(c.Backend, st.Back.Exts())
	if err != nil {
		return "", err
	}
	var routes []backRoute
	capped := false
	switch st.Back.Name() {
	case "express":
		routes, capped = expressRoutesCapped(root, files)
	case "nest":
		routes = nestRoutes(root, files)
	case "django":
		routes, capped = djangoRoutesCapped(root, files)
	case "fastapi":
		routes, capped = fastapiRoutesCapped(root, files)
	case "aspnet":
		routes, capped = aspnetRoutesCapped(root, files)
	case "spring":
		routes, capped = springRoutesCapped(root, files)
	default:
		routes = st.Back.Routes(files, fsx.Lines{})
	}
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
			calls[method+" "+callKey(url)] = append(calls[method+" "+callKey(url)], filepath.ToSlash(filepath.Join(frontRel, where)))
		}
	}
	var pmap map[string]string
	var nIdx netTableIdx
	switch {
	case isNodeBack(st.Back):
		pmap = prismaMaps(root)
	case st.Back.Name() == "aspnet":
		nIdx = buildAspnetTableIdx(root, files)
	case st.Back.Name() == "spring":
		nIdx = buildSpringTableIdx(root, files)
	}
	tableCache := map[string][]string{}
	out := []string{fmt.Sprintf("Backend of «%s»: routes found in the backend (%s adapter). Next: read the file at the line.", echo(query), st.Back.Name())}
	if capped {
		out = append(out, fmt.Sprintf("route walk stopped at %d routes", len(routes)))
	}
	if noFront {
		out = append(out, "WEBSCOPE_FRONT is not set: the answer has backend routes only, with no front calls")
	}
	hits := 0
	for _, r := range routes {
		file, ln, handler := splitNodeAction(r.action)
		fit := strings.Contains(r.uri, query) || matches(query, r.uri) || matches(query, handler) || matches(query, filepath.Base(file))
		if captured {
			fit = (reqMethod == "" || r.method == reqMethod || r.method == "ANY") && uriFits(r.uri, query)
		}
		if !fit {
			continue
		}
		hits++
		at, _ := filepath.Rel(root, file)
		l := fmt.Sprintf("api %s %s -> %s:%s %s", r.method, r.uri, filepath.ToSlash(at), ln, handler)
		if cross := calls[r.method+" "+r.uri]; len(cross) > 0 {
			l += "  <- " + strings.Join(cross[:min(2, len(cross))], ", ")
		}
		out = append(out, l)
		cacheKey := file
		if isJvmNetBack(st.Back) {
			cacheKey = file + ":" + ln
		}
		tables, cached := tableCache[cacheKey]
		if !cached {
			lnNum := 0
			fmt.Sscanf(ln, "%d", &lnNum)
			switch {
			case isPyBack(st.Back):
				tables = pyTables(root, file)
			case st.Back.Name() == "aspnet":
				tables = aspnetTables(nIdx, file, lnNum, handler)
			case st.Back.Name() == "spring":
				tables = springTables(nIdx, file, lnNum, handler)
			default:
				tables = nodeTables(root, file, pmap)
			}
			tableCache[cacheKey] = tables
		}
		if len(tables) > 0 {
			out = append(out, "  tables: "+strings.Join(tables, ", "))
		}
	}
	if hits == 0 {
		out = append(out, fmt.Sprintf("no route matches «%s» in the backend. Next: try a part of the API address", echo(query)))
	}
	return capOut(strings.Join(out, "\n")), nil
}
