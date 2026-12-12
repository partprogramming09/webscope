package code

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/partprogramming09/webscope/internal/fsx"
)

const maxNetRoutes = 2000 // routes collected per backend walk

type aspnetBack struct{}
type springBack struct{}

func (aspnetBack) Name() string   { return "aspnet" }
func (aspnetBack) Exact() bool    { return true }
func (aspnetBack) Exts() []string { return []string{".cs"} }
func (springBack) Name() string   { return "spring" }
func (springBack) Exact() bool    { return true }
func (springBack) Exts() []string { return []string{".java"} }
func isJvmNetBack(b Backend) bool { return b.Name() == "aspnet" || b.Name() == "spring" }
func commonDir(files []string) string {
	if len(files) == 0 {
		return ""
	}
	dir := filepath.Dir(files[0])
	for _, f := range files[1:] {
		for dir != "" && dir != "." && dir != string(filepath.Separator) {
			rel, err := filepath.Rel(dir, f)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return dir
}

func (aspnetBack) Routes(files []string, _ fsx.Lines) []backRoute {
	r, _ := aspnetRoutesCapped(commonDir(files), files)
	return r
}
func (springBack) Routes(files []string, _ fsx.Lines) []backRoute {
	r, _ := springRoutesCapped(commonDir(files), files)
	return r
}

func isNetSource(root, f string) bool {
	b := strings.ToLower(filepath.Base(f))
	checkPath := f
	if root != "" {
		if rel, err := filepath.Rel(root, f); err == nil {
			checkPath = rel
		}
	}
	slash := strings.ToLower(filepath.ToSlash(checkPath))
	if strings.HasSuffix(b, "tests.cs") || strings.HasSuffix(b, "test.cs") || strings.HasSuffix(b, "test.java") || strings.HasSuffix(b, "tests.java") ||
		strings.Contains(slash, "/src/test/") || strings.HasPrefix(slash, "src/test/") {
		return false
	}
	for _, seg := range strings.Split(slash, "/") {
		if seg == "bin" || seg == "obj" || seg == "target" || seg == "build" || seg == "tests" {
			return false
		}
	}
	return true
}

func eachNetFile(root string, files []string, fn func(f, clean string) bool) {
	for _, f := range files {
		if isNetSource(root, f) {
			if raw, ok := readNodeFile(f); ok && !fn(f, stripNetCommentsAndText(raw)) {
				return
			}
		}
	}
}

// stripNetCommentsAndText blanks //, /* */, """...""" and C# @"..." while keeping newlines so line numbers stay exact.
func stripNetCommentsAndText(text string) string {
	out := make([]byte, len(text))
	blank := func(a, b int) int {
		if b > len(text) {
			b = len(text)
		}
		for k := a; k < b; k++ {
			if text[k] == '\n' {
				out[k] = '\n'
			} else {
				out[k] = ' '
			}
		}
		return b
	}
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], "//"):
			if end := strings.IndexByte(text[i+2:], '\n'); end >= 0 {
				i = blank(i, i+2+end)
			} else {
				i = blank(i, len(text))
			}
		case strings.HasPrefix(text[i:], "/*"):
			if end := strings.Index(text[i+2:], "*/"); end >= 0 {
				i = blank(i, i+4+end)
			} else {
				i = blank(i, len(text))
			}
		case strings.HasPrefix(text[i:], `"""`):
			if end := strings.Index(text[i+3:], `"""`); end >= 0 {
				i = blank(i, i+6+end)
			} else {
				i = blank(i, len(text))
			}
		case strings.HasPrefix(text[i:], `@"`):
			j := i + 2
			for j < len(text) {
				if text[j] == '"' {
					if j+1 < len(text) && text[j+1] == '"' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			i = blank(i, j)
		case text[i] == '"' || text[i] == '\'':
			q := text[i]
			out[i], i = q, i+1
			for i < len(text) {
				out[i] = text[i]
				if text[i] == '\\' && i+1 < len(text) {
					out[i+1], i = text[i+1], i+2
					continue
				}
				i++
				if text[i-1] == q || text[i-1] == '\n' {
					break
				}
			}
		default:
			out[i], i = text[i], i+1
		}
	}
	return string(out)
}

var (
	netParamRe      = regexp.MustCompile(`\{[^}]+\}`)
	netClassRe      = regexp.MustCompile(`\bclass\s+([A-Za-z_]\w*)\b`)
	netMethodRe     = regexp.MustCompile(`\b(?:public|private|protected|internal)\s+[^{};]*?\b([A-Za-z_]\w*)\s*\(`)
	csAttrRe        = regexp.MustCompile(`\[(HttpGet|HttpPost|HttpPut|HttpDelete|HttpPatch|Route)\b(\s*\()?`)
	csMapGroupRe    = regexp.MustCompile(`\b(?:var|[A-Za-z_]\w*)\s+([A-Za-z_]\w*)\s*=\s*([A-Za-z_]\w*)\.MapGroup\s*\(`)
	csMapVerbRe     = regexp.MustCompile(`\b([A-Za-z_]\w*)\.Map(Get|Post|Put|Delete|Patch)\s*\(`)
	csIdentRe       = regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*$`)
	spCtrlRe        = regexp.MustCompile(`@(?:RestController|Controller)\b`)
	spMapRe         = regexp.MustCompile(`@(GetMapping|PostMapping|PutMapping|DeleteMapping|PatchMapping|RequestMapping)\b(\s*\()?`)
	spMethodRe      = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\(`)
	spReqMethodRe   = regexp.MustCompile(`RequestMethod\.(GET|POST|PUT|DELETE|PATCH)\b`)
	quotedStrRe     = regexp.MustCompile(`"([^"]*)"`)
	csTableAttrRe   = regexp.MustCompile(`\[Table\s*\(\s*"([^"]+)"`)
	csToTableRe     = regexp.MustCompile(`Entity\s*<\s*([A-Za-z_]\w*)\s*>\s*\(\s*\)\s*\.ToTable\s*\(\s*"([^"]+)"`)
	csDbSetRe       = regexp.MustCompile(`\bDbSet\s*<\s*([A-Za-z_]\w*)\s*>\s+([A-Za-z_]\w*)`)
	csSetCallRe     = regexp.MustCompile(`\bSet\s*<\s*([A-Za-z_]\w*)\s*>\s*\(`)
	spEntityRe      = regexp.MustCompile(`@Entity\b`)
	spTableRe       = regexp.MustCompile(`@Table\s*\([^)]*name\s*=\s*"([^"]+)"`)
	spRepoRe        = regexp.MustCompile(`\binterface\s+([A-Za-z_]\w*)\s+extends\s+(?:Jpa|Crud|PagingAndSorting|ListCrud)Repository\s*<\s*([A-Za-z_]\w*)`)
	spNativeQueryRe = regexp.MustCompile(`@Query\s*\([^)]*nativeQuery\s*=\s*true[^)]*\)`)
	sqlFromJoinRe   = regexp.MustCompile(`(?i)\b(?:from|join|into|update)\s+["` + "`" + `]?([A-Za-z_]\w*)`)
)

func netNormURI(prefix, tpl string, rootOverride bool) string {
	tpl = strings.TrimSpace(tpl)
	if rootOverride && (strings.HasPrefix(tpl, "~/") || strings.HasPrefix(tpl, "/")) {
		prefix, tpl = "", strings.TrimPrefix(strings.TrimPrefix(tpl, "~"), "/")
	}
	full := strings.Trim(prefix, "/")
	if t := strings.Trim(tpl, "/"); t != "" {
		if full != "" {
			full += "/" + t
		} else {
			full = t
		}
	}
	return normalize(netParamRe.ReplaceAllString(full, "{}"))
}

func allQuoted(s string) []string {
	ms := quotedStrRe.FindAllStringSubmatch(s, -1)
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m[1]
	}
	return out
}

func firstQuoted(s string) string {
	if qs := allQuoted(s); len(qs) > 0 {
		return qs[0]
	}
	return ""
}

func lineOffsets(text string) []int {
	offs := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			offs = append(offs, i+1)
		}
	}
	return offs
}

func offsetToLine(offs []int, pos int) int {
	lo, hi := 0, len(offs)-1
	for lo < hi {
		if mid := (lo + hi + 1) / 2; offs[mid] <= pos {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo + 1
}

func countCodeBraces(line string) (open, close int) {
	var quote byte
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if quote != 0 {
			if ch == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '{':
			open++
		case '}':
			close++
		}
	}
	return open, close
}

func aspnetAttrTemplate(args string) string {
	for _, part := range splitTopLevel(args) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if k, v, ok := strings.Cut(p, "="); ok {
			if strings.EqualFold(strings.TrimSpace(k), "template") {
				if q := firstQuoted(v); q != "" {
					return q
				}
			}
			continue
		}
		if q := firstQuoted(p); q != "" {
			return q
		}
	}
	return ""
}

func springMappingPaths(args string) []string {
	var paths []string
	for _, part := range splitTopLevel(args) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if k, v, ok := strings.Cut(p, "="); ok {
			key := strings.TrimSpace(k)
			if key == "value" || key == "path" {
				paths = append(paths, allQuoted(v)...)
			}
			continue
		}
		paths = append(paths, allQuoted(p)...)
	}
	if len(paths) == 0 {
		return []string{""}
	}
	return paths
}

// stripLeadingJavaAnns removes leading @Annotation or @Annotation(...) prefixes from a single line.
func stripLeadingJavaAnns(line string) string {
	s := strings.TrimSpace(line)
	for strings.HasPrefix(s, "@") {
		i := 1
		for i < len(s) && (unicode.IsLetter(rune(s[i])) || unicode.IsDigit(rune(s[i])) || s[i] == '_' || s[i] == '.') {
			i++
		}
		if i == 1 {
			break
		}
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i < len(s) && s[i] == '(' {
			depth := 0
			var quote byte
			closed := false
			for j := i; j < len(s); j++ {
				ch := s[j]
				if quote != 0 {
					if ch == '\\' && j+1 < len(s) {
						j++
						continue
					}
					if ch == quote {
						quote = 0
					}
					continue
				}
				switch ch {
				case '"', '\'':
					quote = ch
				case '(':
					depth++
				case ')':
					depth--
					if depth == 0 {
						i = j + 1
						closed = true
					}
				}
				if closed {
					break
				}
			}
			if !closed {
				return ""
			}
		}
		s = strings.TrimSpace(s[i:])
	}
	return s
}

type netAttr struct{ kind, tpl string }

func aspnetRoutesCapped(root string, files []string) ([]backRoute, bool) {
	var routes []backRoute
	capped := false
	add := func(r backRoute) bool {
		if len(routes) >= maxNetRoutes {
			capped = true
			return false
		}
		routes = append(routes, r)
		return true
	}
	eachNetFile(root, files, func(f, clean string) bool {
		parens, offs, groups := indexParens(clean), lineOffsets(clean), map[string]string{}
		for _, m := range csMapGroupRe.FindAllStringSubmatchIndex(clean, -1) {
			if args, _, ok := parens.block(clean, m[1]-1); ok {
				p := firstQuoted(args)
				if base := groups[clean[m[4]:m[5]]]; base != "" {
					p = strings.TrimRight(base, "/") + "/" + strings.TrimLeft(p, "/")
				}
				groups[clean[m[2]:m[3]]] = p
			}
		}
		for _, m := range csMapVerbRe.FindAllStringSubmatchIndex(clean, -1) {
			args, _, ok := parens.block(clean, m[1]-1)
			if !ok {
				continue
			}
			parts := splitTopLevel(args)
			if len(parts) == 0 || (firstQuoted(parts[0]) == "" && !strings.Contains(parts[0], `""`)) {
				continue
			}
			handler := "minimal"
			if len(parts) > 1 && csIdentRe.MatchString(strings.TrimSpace(parts[1])) {
				handler = strings.TrimSpace(parts[1])
			}
			if !add(backRoute{method: strings.ToUpper(clean[m[4]:m[5]]), uri: netNormURI(groups[clean[m[2]:m[3]]], firstQuoted(parts[0]), false), action: fmt.Sprintf("%s:%d %s", f, offsetToLine(offs, m[0]), handler)}) {
				return false
			}
		}
		var pending []netAttr
		className, classPrefix, braceDepth, classDepth := "", "", 0, -1
		for i, line := range strings.Split(clean, "\n") {
			ln, lineOff := i+1, offs[i]
			for _, m := range csAttrRe.FindAllStringSubmatchIndex(line, -1) {
				tpl := ""
				if m[4] >= 0 {
					if args, _, ok := parens.block(clean, lineOff+m[5]-1); ok {
						tpl = aspnetAttrTemplate(args)
					}
				}
				pending = append(pending, netAttr{kind: line[m[2]:m[3]], tpl: tpl})
			}
			if cm := netClassRe.FindStringSubmatch(line); cm != nil && classDepth < 0 {
				className, classPrefix = cm[1], ""
				for _, a := range pending {
					if a.kind == "Route" {
						classPrefix = a.tpl
					}
				}
				pending, classDepth = nil, braceDepth
			} else if className != "" && braceDepth == classDepth+1 && len(pending) > 0 {
				if mm := netMethodRe.FindStringSubmatch(line); mm != nil {
					meth, ctrl := mm[1], strings.ToLower(strings.TrimSuffix(className, "Controller"))
					sub := strings.NewReplacer("[controller]", ctrl, "[Controller]", ctrl, "[action]", strings.ToLower(meth), "[Action]", strings.ToLower(meth)).Replace
					var verbs, routeOnly []netAttr
					for _, a := range pending {
						if strings.HasPrefix(a.kind, "Http") {
							verbs = append(verbs, a)
						} else {
							routeOnly = append(routeOnly, a)
						}
					}
					if len(verbs) == 0 {
						verbs = append(verbs, netAttr{kind: "HttpANY"})
					}
					for _, v := range verbs {
						tpl := v.tpl
						if tpl == "" && len(routeOnly) > 0 {
							tpl = routeOnly[0].tpl
						}
						if !add(backRoute{method: strings.ToUpper(strings.TrimPrefix(v.kind, "Http")), uri: netNormURI(sub(classPrefix), sub(tpl), true), action: fmt.Sprintf("%s:%d %s.%s", f, ln, className, meth), name: strings.TrimSuffix(className, "Controller") + "." + meth}) {
							return false
						}
					}
					pending = nil
				}
			}
			openB, closeB := countCodeBraces(line)
			braceDepth += openB - closeB
			if classDepth >= 0 && braceDepth <= classDepth && closeB > 0 {
				className, classPrefix, classDepth, pending = "", "", -1, nil
			}
		}
		return true
	})
	return routes, capped
}

func springRoutesCapped(root string, files []string) ([]backRoute, bool) {
	var routes []backRoute
	capped := false
	add := func(r backRoute) bool {
		if len(routes) >= maxNetRoutes {
			capped = true
			return false
		}
		routes = append(routes, r)
		return true
	}
	eachNetFile(root, files, func(f, clean string) bool {
		parens, offs := indexParens(clean), lineOffsets(clean)
		type spAnn struct {
			kind         string
			paths, verbs []string
		}
		var pending []spAnn
		isCtrl, className, braceDepth, classDepth := false, "", 0, -1
		var classPrefixes []string
		for i, line := range strings.Split(clean, "\n") {
			ln, lineOff := i+1, offs[i]
			if spCtrlRe.MatchString(line) {
				isCtrl = true
			}
			for _, m := range spMapRe.FindAllStringSubmatchIndex(line, -1) {
				kind, args := line[m[2]:m[3]], ""
				if m[4] >= 0 {
					if blk, _, ok := parens.block(clean, lineOff+m[5]-1); ok {
						args = blk
					}
				}
				verbs := []string{strings.ToUpper(strings.TrimSuffix(kind, "Mapping"))}
				if kind == "RequestMapping" {
					verbs = nil
					for _, rm := range spReqMethodRe.FindAllStringSubmatch(args, -1) {
						verbs = append(verbs, rm[1])
					}
					if len(verbs) == 0 {
						verbs = []string{"ANY"}
					}
				}
				paths := springMappingPaths(args)
				pending = append(pending, spAnn{kind: kind, paths: paths, verbs: verbs})
			}
			if cm := netClassRe.FindStringSubmatch(line); cm != nil && classDepth < 0 {
				className, classPrefixes = cm[1], []string{""}
				for _, a := range pending {
					if a.kind == "RequestMapping" {
						classPrefixes = a.paths
					}
				}
				pending, classDepth = nil, braceDepth
			} else if isCtrl && className != "" && braceDepth == classDepth+1 && len(pending) > 0 {
				if t := stripLeadingJavaAnns(line); t != "" {
					if mm := spMethodRe.FindStringSubmatch(t); mm != nil {
						for _, a := range pending {
							for _, cp := range classPrefixes {
								for _, mp := range a.paths {
									for _, v := range a.verbs {
										if !add(backRoute{method: v, uri: netNormURI(cp, mp, false), action: fmt.Sprintf("%s:%d %s.%s", f, ln, className, mm[1])}) {
											return false
										}
									}
								}
							}
						}
						pending = nil
					}
				}
			}
			openB, closeB := countCodeBraces(line)
			braceDepth += openB - closeB
			if classDepth >= 0 && braceDepth <= classDepth && closeB > 0 {
				className, isCtrl, classDepth, classPrefixes, pending = "", false, -1, nil, nil
			}
		}
		return true
	})
	return routes, capped
}

type netParsedFile struct {
	ok        bool
	clean     string
	offs      []int
	parens    parenIndex
	braces    parenIndex
	dbVars    []string
	repoVars  [][2]string
	namedBody map[string]string
}

type netTableIdx struct {
	propTable, entityTable map[string]string
	repoTables             map[string][]string
	dbContexts             map[string]bool
	files                  map[string]*netParsedFile
}

func (idx netTableIdx) parseFile(file string) *netParsedFile {
	if idx.files != nil {
		if pf, ok := idx.files[file]; ok {
			return pf
		}
	}
	raw, ok := readNodeFile(file)
	pf := &netParsedFile{ok: ok}
	if ok {
		pf.clean = stripNetCommentsAndText(raw)
		pf.offs = lineOffsets(pf.clean)
		pf.parens = indexParens(pf.clean)
		pf.braces = indexBraces(pf.clean)
		pf.namedBody = map[string]string{}
		if len(idx.propTable) > 0 || len(idx.repoTables) > 0 {
			for _, m := range netTypeVarRe.FindAllStringSubmatch(pf.clean, -1) {
				if idx.dbContexts[m[1]] || strings.HasSuffix(m[1], "DbContext") {
					pf.dbVars = append(pf.dbVars, m[2])
				}
				if _, isRepo := idx.repoTables[m[1]]; isRepo {
					pf.repoVars = append(pf.repoVars, [2]string{m[1], m[2]})
				}
			}
		}
	}
	if idx.files != nil {
		idx.files[file] = pf
	}
	return pf
}

var (
	csDbCtxClassRe = regexp.MustCompile(`\bclass\s+([A-Za-z_]\w*)\s*:\s*[A-Za-z_][\w.]*DbContext\b`)
	netTypeVarRe   = regexp.MustCompile(`\b([A-Za-z_]\w*)\s+([A-Za-z_]\w*)\b`)
)

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func hasIdent(s, ident string) bool {
	if ident == "" {
		return false
	}
	for off := 0; off < len(s); {
		i := strings.Index(s[off:], ident)
		if i < 0 {
			return false
		}
		pos := off + i
		before := pos == 0 || !isIdentChar(s[pos-1])
		after := pos+len(ident) == len(s) || !isIdentChar(s[pos+len(ident)])
		if before && after {
			return true
		}
		off = pos + 1
	}
	return false
}

func hasDotProp(s, prop string) bool {
	needle := "." + prop
	for off := 0; off < len(s); {
		i := strings.Index(s[off:], needle)
		if i < 0 {
			return false
		}
		end := off + i + len(needle)
		if end == len(s) || !isIdentChar(s[end]) {
			return true
		}
		off += i + 1
	}
	return false
}

func methodBodyFrom(clean string, start int, parens, braces parenIndex) (string, bool) {
	open := strings.IndexByte(clean[start:], '(')
	if open < 0 {
		return "", false
	}
	_, afterParen, ok := parens.block(clean, start+open)
	if !ok {
		return "", false
	}
	for i := afterParen; i < len(clean); i++ {
		switch clean[i] {
		case '{':
			if blk, _, ok := braces.block(clean, i); ok {
				return blk, true
			}
			return "", false
		case '=':
			if i+1 < len(clean) && clean[i+1] == '>' {
				if semi := strings.IndexByte(clean[i+2:], ';'); semi >= 0 {
					return clean[i+2 : i+2+semi], true
				}
				return "", false
			}
		case ';':
			return "", true
		}
	}
	return "", false
}

func netHandlerBody(pf *netParsedFile, ln int, handler string) (string, bool) {
	if ln < 1 || ln > len(pf.offs) {
		return "", false
	}
	start := pf.offs[ln-1]
	if handler == "minimal" {
		if open := strings.IndexByte(pf.clean[start:], '('); open >= 0 {
			if args, _, ok := pf.parens.block(pf.clean, start+open); ok {
				return args, true
			}
		}
		return "", false
	}
	if handler != "" && !strings.Contains(handler, ".") {
		// Minimal API named method: cache lookup per handler name in this file
		if blk, cached := pf.namedBody[handler]; cached {
			if blk != "" {
				return blk, true
			}
		} else {
			found := ""
			needle := handler + "("
			for off := 0; off < len(pf.clean); {
				i := strings.Index(pf.clean[off:], needle)
				if i < 0 {
					break
				}
				pos := off + i
				if pos == 0 || !isIdentChar(pf.clean[pos-1]) {
					if blk, ok := methodBodyFrom(pf.clean, pos, pf.parens, pf.braces); ok && blk != "" {
						found = blk
						break
					}
				}
				off = pos + 1
			}
			pf.namedBody[handler] = found
			if found != "" {
				return found, true
			}
		}
		if open := strings.IndexByte(pf.clean[start:], '('); open >= 0 {
			if args, _, ok := pf.parens.block(pf.clean, start+open); ok {
				return args, true
			}
		}
		return "", false
	}
	return methodBodyFrom(pf.clean, start, pf.parens, pf.braces)
}

func toSnakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func nativeQueryTables(clean string, dst map[string]bool) {
	for _, qm := range spNativeQueryRe.FindAllString(clean, -1) {
		for _, q := range allQuoted(qm) {
			for _, sm := range sqlFromJoinRe.FindAllStringSubmatch(q, -1) {
				dst[strings.ToLower(sm[1])] = true
			}
		}
	}
}

func buildAspnetTableIdx(root string, files []string) netTableIdx {
	idx, dbSets := netTableIdx{propTable: map[string]string{}, entityTable: map[string]string{}, dbContexts: map[string]bool{}, files: map[string]*netParsedFile{}}, map[string]string{}
	eachNetFile(root, files, func(_, clean string) bool {
		for _, m := range csDbCtxClassRe.FindAllStringSubmatch(clean, -1) {
			idx.dbContexts[m[1]] = true
		}
		for _, m := range csToTableRe.FindAllStringSubmatch(clean, -1) {
			idx.entityTable[m[1]] = m[2]
		}
		for _, m := range csDbSetRe.FindAllStringSubmatch(clean, -1) {
			dbSets[m[2]] = m[1]
		}
		pendingTbl := ""
		for _, line := range strings.Split(clean, "\n") {
			if m := csTableAttrRe.FindStringSubmatch(line); m != nil {
				pendingTbl = m[1]
			} else if cm := netClassRe.FindStringSubmatch(line); cm != nil && pendingTbl != "" {
				idx.entityTable[cm[1]], pendingTbl = pendingTbl, ""
			}
		}
		return true
	})
	for prop, ent := range dbSets {
		if tbl, ok := idx.entityTable[ent]; ok {
			idx.propTable[prop] = tbl
		} else {
			idx.propTable[prop] = prop
		}
	}
	return idx
}

func aspnetTables(idx netTableIdx, file string, ln int, handler string) []string {
	pf := idx.parseFile(file)
	if !pf.ok {
		return nil
	}
	seen := map[string]bool{}
	body, hasBody := netHandlerBody(pf, ln, handler)
	if !hasBody {
		body = pf.clean
	}
	for prop, tbl := range idx.propTable {
		if len(pf.dbVars) > 0 {
			for _, v := range pf.dbVars {
				if hasIdent(body, v+"."+prop) {
					seen[tbl] = true
					break
				}
			}
		} else if hasDotProp(body, prop) {
			seen[tbl] = true
		}
	}
	for _, m := range csSetCallRe.FindAllStringSubmatch(body, -1) {
		if tbl, ok := idx.entityTable[m[1]]; ok {
			seen[tbl] = true
		} else {
			seen[m[1]] = true
		}
	}
	return sortedKeys(seen)
}

func buildSpringTableIdx(root string, files []string) netTableIdx {
	idx := netTableIdx{entityTable: map[string]string{}, repoTables: map[string][]string{}, files: map[string]*netParsedFile{}}
	type repoInfo struct {
		name, entity string
		native       map[string]bool
	}
	var repos []repoInfo
	eachNetFile(root, files, func(_, clean string) bool {
		if spEntityRe.MatchString(clean) {
			if cm := netClassRe.FindStringSubmatch(clean); cm != nil {
				tbl := toSnakeCase(cm[1])
				if m := spTableRe.FindStringSubmatch(clean); m != nil {
					tbl = m[1]
				}
				idx.entityTable[cm[1]] = tbl
			}
		}
		if rm := spRepoRe.FindStringSubmatch(clean); rm != nil {
			nts := map[string]bool{}
			nativeQueryTables(clean, nts)
			repos = append(repos, repoInfo{name: rm[1], entity: rm[2], native: nts})
		}
		return true
	})
	for _, r := range repos {
		if tbl, ok := idx.entityTable[r.entity]; ok {
			r.native[tbl] = true
		} else {
			r.native[toSnakeCase(r.entity)] = true
		}
		idx.repoTables[r.name] = sortedKeys(r.native)
	}
	return idx
}

func springTables(idx netTableIdx, file string, ln int, handler string) []string {
	pf := idx.parseFile(file)
	if !pf.ok {
		return nil
	}
	seen := map[string]bool{}
	body, hasBody := netHandlerBody(pf, ln, handler)
	if hasBody {
		for _, rv := range pf.repoVars {
			if hasIdent(body, rv[1]) {
				for _, t := range idx.repoTables[rv[0]] {
					seen[t] = true
				}
			}
		}
		nativeQueryTables(body, seen)
		return sortedKeys(seen)
	}
	for repo, ts := range idx.repoTables {
		if hasIdent(pf.clean, repo) {
			for _, t := range ts {
				seen[t] = true
			}
		}
	}
	nativeQueryTables(pf.clean, seen)
	return sortedKeys(seen)
}

func netTableFiles(back Backend, root, table string, files []string) ([]string, []string) {
	idx := buildSpringTableIdx(root, files)
	if back.Name() == "aspnet" {
		idx = buildAspnetTableIdx(root, files)
	}
	tokens := []string{table}
	var models, used []string
	for ent, tbl := range idx.entityTable {
		if strings.EqualFold(tbl, table) {
			tokens, models = append(tokens, ent), append(models, ent)
		}
	}
	for prop, tbl := range idx.propTable {
		if strings.EqualFold(tbl, table) {
			tokens = append(tokens, prop)
		}
	}
	for repo, ts := range idx.repoTables {
		for _, tbl := range ts {
			if strings.EqualFold(tbl, table) {
				tokens = append(tokens, repo)
			}
		}
	}
	eachNetFile(root, files, func(f, clean string) bool {
		for _, tok := range tokens {
			if strings.Contains(clean, tok) {
				used = append(used, f)
				break
			}
		}
		return true
	})
	slices.Sort(models)
	return used, models
}
