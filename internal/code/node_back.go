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

type expressBack struct{}
type nestBack struct{}

func (expressBack) Name() string   { return "express" }
func (expressBack) Exact() bool    { return true }
func (expressBack) Exts() []string { return []string{".js", ".mjs", ".cjs", ".ts"} }
func (nestBack) Name() string      { return "nest" }
func (nestBack) Exact() bool       { return true }
func (nestBack) Exts() []string    { return []string{".js", ".mjs", ".cjs", ".ts"} }

func isNodeBack(b Backend) bool { return b.Name() == "express" || b.Name() == "nest" }
func isNodeSource(f string) bool {
	b := strings.ToLower(filepath.Base(f))
	return !strings.HasSuffix(b, ".d.ts") && !strings.Contains(b, ".spec.") && !strings.Contains(b, ".test.")
}

var (
	nodeImportFromRe   = regexp.MustCompile(`(?m)^\s*import\s+([^;\n]+?)\s+from\s+['"]([^'"]+)['"]`)
	nodeRequireRe      = regexp.MustCompile(`(?m)(?:const|let|var)\s+([^=\n]+?)\s*=\s*require\(\s*['"]([^'"]+)['"]\s*\)`)
	expressVerbRe      = regexp.MustCompile(`\b(?:app|router|\w+Router)\.(get|post|put|patch|delete)\(\s*['"` + "`" + `]([^'"` + "`" + `]*)['"` + "`" + `]([^)]*)\)`)
	expressRouteRe     = regexp.MustCompile(`\b(?:app|router|\w+Router)\.route\(\s*['"` + "`" + `]([^'"` + "`" + `]*)['"` + "`" + `]\s*\)`)
	expressChainRe     = regexp.MustCompile(`\.(get|post|put|patch|delete)\(([^)]*)\)`)
	expressUseRe       = regexp.MustCompile(`\b(?:app|router|\w+Router)\.use\(\s*(?:['"` + "`" + `]([^'"` + "`" + `]*)['"` + "`" + `]\s*,\s*)?([A-Za-z_$][\w$]*)\s*\)`)
	nestGlobalPrefixRe = regexp.MustCompile(`\.setGlobalPrefix\(\s*['"]([^'"]*)['"]`)
	nestControllerRe   = regexp.MustCompile(`@Controller\(\s*(?:['"]([^'"]*)['"]|\{\s*path\s*:\s*['"]([^'"]*)['"][^}]*\})?\s*\)`)
	nestClassRe        = regexp.MustCompile(`\bclass\s+([A-Za-z_$][\w$]*)`)
	nestMethodDecRe    = regexp.MustCompile(`@(Get|Post|Put|Patch|Delete)\(\s*(?:['"]([^'"]*)['"])?\s*\)`)
	nestMethodNameRe   = regexp.MustCompile(`^\s*(?:public\s+|private\s+|protected\s+)?(?:async\s+)?([A-Za-z_$][\w$]*)\s*\(`)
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
	if strings.Contains(rest, "=>") || strings.Contains(rest, "(") || strings.Contains(rest, "function") {
		return "inline"
	}
	for parts := strings.Split(rest, ","); len(parts) > 0; parts = parts[:len(parts)-1] {
		if p := strings.TrimSpace(parts[len(parts)-1]); p != "" {
			return p
		}
	}
	return "inline"
}

func joinPrefix(a, b string) string {
	return strings.Trim(strings.Trim(a, "/")+"/"+strings.Trim(b, "/"), "/")
}

func (expressBack) Routes(files []string, _ fsx.Lines) []backRoute {
	return expressRoutes(commonRealRoot(files), files)
}

func expressRoutes(realRoot string, files []string) []backRoute {
	files = slices.Clone(files)
	slices.Sort(files)
	texts := map[string]string{}
	type mount struct{ prefix, target string }
	mounts, mounted := map[string][]mount{}, map[string]bool{}
	for _, f := range files {
		if !isNodeSource(f) {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		texts[f] = string(raw)
		imp := nodeImports(realRoot, f, texts[f])
		for _, m := range expressUseRe.FindAllStringSubmatch(texts[f], -1) {
			if target := imp[m[2]]; target != "" {
				mounts[f] = append(mounts[f], mount{m[1], target})
				mounted[target] = true
			}
		}
	}
	var routes []backRoute
	var walk func(f, prefix string, seen map[string]bool)
	walk = func(f, prefix string, seen map[string]bool) {
		text, ok := texts[f]
		if !ok || seen[f] {
			return
		}
		seen[f] = true
		defer delete(seen, f)
		routePath := ""
		for i, line := range strings.Split(text, "\n") {
			if rm := expressRouteRe.FindStringSubmatch(line); rm != nil {
				routePath = rm[1]
				rest := line[strings.Index(line, rm[0])+len(rm[0]):]
				for _, cm := range expressChainRe.FindAllStringSubmatch(rest, -1) {
					routes = append(routes, backRoute{strings.ToUpper(cm[1]), genericURI(prefix, routePath), fmt.Sprintf("%s:%d %s", f, i+1, expressHandler(cm[2]))})
				}
				if strings.Contains(rest, ";") {
					routePath = ""
				}
				continue
			}
			if routePath != "" {
				if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, ".") {
					for _, cm := range expressChainRe.FindAllStringSubmatch(trimmed, -1) {
						routes = append(routes, backRoute{strings.ToUpper(cm[1]), genericURI(prefix, routePath), fmt.Sprintf("%s:%d %s", f, i+1, expressHandler(cm[2]))})
					}
					if strings.Contains(trimmed, ";") {
						routePath = ""
					}
					continue
				}
				routePath = ""
			}
			if m := expressVerbRe.FindStringSubmatch(line); m != nil {
				routes = append(routes, backRoute{strings.ToUpper(m[1]), genericURI(prefix, m[2]), fmt.Sprintf("%s:%d %s", f, i+1, expressHandler(m[3]))})
			}
		}
		for _, mt := range mounts[f] {
			walk(mt.target, joinPrefix(prefix, mt.prefix), seen)
		}
	}
	for _, f := range files {
		if _, ok := texts[f]; ok && !mounted[f] {
			walk(f, "", map[string]bool{})
		}
	}
	return routes
}

func (nestBack) Routes(files []string, _ fsx.Lines) []backRoute {
	files = slices.Clone(files)
	slices.Sort(files)
	globalPrefix, texts := "", map[string]string{}
	for _, f := range files {
		if !isNodeSource(f) {
			continue
		}
		if raw, err := os.ReadFile(f); err == nil {
			texts[f] = string(raw)
			if globalPrefix == "" {
				if m := nestGlobalPrefixRe.FindStringSubmatch(texts[f]); m != nil {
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
		cm := nestControllerRe.FindStringSubmatch(text)
		if cm == nil {
			continue
		}
		ctrlPrefix, clsName := joinPrefix(globalPrefix, cm[1]+cm[2]), "Controller"
		if cl := nestClassRe.FindStringSubmatch(text); cl != nil {
			clsName = cl[1]
		}
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			dm := nestMethodDecRe.FindStringSubmatch(line)
			if dm == nil {
				continue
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
			routes = append(routes, backRoute{strings.ToUpper(dm[1]), genericURI(ctrlPrefix, dm[2]), fmt.Sprintf("%s:%d %s", f, i+1, handler)})
		}
	}
	return routes
}

func prismaMaps(realRoot string) map[string]string {
	out := map[string]string{}
	files, _, _ := fsx.WalkFiles(realRoot, func(n string) bool { return n == "schema.prisma" })
	for _, f := range files {
		if raw, err := os.ReadFile(f); err == nil {
			for _, m := range prismaModelBlockRe.FindAllStringSubmatch(string(raw), -1) {
				if mm := prismaMapRe.FindStringSubmatch(m[2]); mm != nil {
					out[strings.ToLower(m[1])] = mm[1]
				}
			}
		}
	}
	return out
}

func nodeTables(realRoot, file string, pmap map[string]string) []string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	scanFiles, seen := []string{file}, map[string]bool{file: true}
	for _, target := range nodeImports(realRoot, file, string(raw)) {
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
		if b, err := os.ReadFile(sf); err == nil {
			s := string(b)
			scan(s)
			if sf != file {
				subImps := nodeImports(realRoot, sf, s)
				for _, m := range typeormRepoRe.FindAllStringSubmatch(s, -1) {
					if ent := subImps[m[1]]; ent != "" && !seen[ent] {
						seen[ent] = true
						if eb, err := os.ReadFile(ent); err == nil {
							scan(string(eb))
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
	routes := st.Back.Routes(files, fsx.Lines{})
	if st.Back.Name() == "express" {
		routes = expressRoutes(root, files)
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
	pmap, tableCache := prismaMaps(root), map[string][]string{}
	out := []string{fmt.Sprintf("Backend of «%s»: routes found in the backend (%s adapter). Next: read the file at the line.", echo(query), st.Back.Name())}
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
		tables, cached := tableCache[file]
		if !cached {
			tables = nodeTables(root, file, pmap)
			tableCache[file] = tables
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
