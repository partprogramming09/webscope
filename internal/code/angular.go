package code

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

// angularStd is the exact frontend adapter of an Angular project: Routes arrays with component, loadComponent and loadChildren entries.
type angularStd struct{}

func (angularStd) Name() string { return "angular" }
func (angularStd) Exact() bool  { return true }
func (angularStd) Modules(base string) (map[string]*frontModule, []string, error) {
	prefixes := angularChildPrefixes(base)
	return stdModules(base, func(rel, text string) []frontRoute {
		ps := prefixes[rel]
		if len(ps) == 0 {
			return angularRoutesWithPrefix(rel, text, "")
		}
		var out []frontRoute
		for _, p := range ps {
			out = append(out, angularRoutesWithPrefix(rel, text, p)...)
		}
		return out
	})
}

var (
	angularPath         = regexp.MustCompile(`\bpath\s*:\s*['"]([^'"]*)['"]`)
	angularRedirect     = regexp.MustCompile(`\bredirectTo\s*:`)
	angularComponent    = regexp.MustCompile(`\bcomponent\s*:\s*([A-Za-z_$][\w$.]*)`)
	angularLoadComp     = regexp.MustCompile(`\bloadComponent\s*:[\s\S]*?\.then\(\s*\(?[A-Za-z_$]\w*\)?\s*=>\s*[A-Za-z_$]\w*\.([A-Za-z_$]\w*)`)
	angularLoadChildren = regexp.MustCompile(`\bloadChildren\s*:[\s\S]*?import\(\s*['"]([^'"]+)['"]\s*\)`)
)

const (
	maxAngularChildDepth    = 16
	maxAngularChildPrefixes = 32
	maxAngularEntryBytes    = 64 << 10
)

type angularParentEdge struct {
	parentRel string
	seg       string
}

type angularEntry struct {
	pathPos  int
	rawPath  string
	localSeg string
	hasPar   bool
	seg      string
}

// angularScanBraces maps each '{' to its matching '}' (skipping JS/TS strings and comments) and records the enclosing '{' for each path: match in one O(N) pass.
func angularScanBraces(text string, paths [][]int) ([]int, map[int]int) {
	enclosing := make([]int, len(paths))
	closeOf := map[int]int{}
	var openStack []int
	pi := 0
	record := func(pos int) {
		for pi < len(paths) && paths[pi][0] <= pos {
			if len(openStack) > 0 {
				enclosing[pi] = openStack[len(openStack)-1]
			} else {
				enclosing[pi] = -1
			}
			pi++
		}
	}
	n := len(text)
	for i := 0; i < n; i++ {
		record(i)
		c := text[i]
		switch c {
		case '\'', '"', '`':
			quote := c
			for i++; i < n; i++ {
				if text[i] == '\\' {
					i++
					continue
				}
				if text[i] == quote {
					break
				}
			}
		case '/':
			if i+1 < n && text[i+1] == '/' {
				for i += 2; i < n && text[i] != '\n'; i++ {
				}
			} else if i+1 < n && text[i+1] == '*' {
				for i += 2; i+1 < n && !(text[i] == '*' && text[i+1] == '/'); i++ {
				}
				i++
			}
		case '{':
			openStack = append(openStack, i)
		case '}':
			if len(openStack) > 0 {
				openPos := openStack[len(openStack)-1]
				openStack = openStack[:len(openStack)-1]
				closeOf[openPos] = i
			}
		}
	}
	for pi < len(paths) {
		enclosing[pi] = -1
		pi++
	}
	return enclosing, closeOf
}

// angularEntries extracts non-wildcard, non-redirect route entries bounded by their closing '}' (up to maxAngularEntryBytes), inheriting inline children prefixes.
func angularEntries(text string) []angularEntry {
	paths := angularPath.FindAllStringSubmatchIndex(text, -1)
	if len(paths) == 0 {
		return nil
	}
	enclosing, closeOf := angularScanBraces(text, paths)
	type parentFrame struct {
		closePos int
		seg      string
	}
	var parentStack []parentFrame
	out := make([]angularEntry, 0, len(paths))
	for i, m := range paths {
		for len(parentStack) > 0 && m[0] > parentStack[len(parentStack)-1].closePos {
			parentStack = parentStack[:len(parentStack)-1]
		}
		closePos := -1
		if enclosing[i] >= 0 {
			if cp, ok := closeOf[enclosing[i]]; ok && cp > m[0] {
				closePos = cp
			}
		}
		end := len(text)
		if closePos > m[0] {
			end = closePos + 1
			if i+1 < len(paths) && paths[i+1][0] < end {
				end = paths[i+1][0]
			}
		} else if i+1 < len(paths) {
			end = paths[i+1][0]
		}
		seg := text[m[0]:min(end, m[0]+maxAngularEntryBytes)]
		rawPath := text[m[2]:m[3]]
		if rawPath == "**" || angularRedirect.MatchString(seg) {
			continue
		}
		trimmed := strings.Trim(rawPath, "/")
		hasPar := len(parentStack) > 0
		localSeg := trimmed
		if hasPar {
			par := parentStack[len(parentStack)-1].seg
			switch {
			case par == "":
				localSeg = trimmed
			case trimmed == "":
				localSeg = par
			default:
				localSeg = par + "/" + trimmed
			}
		}
		out = append(out, angularEntry{
			pathPos:  m[0],
			rawPath:  rawPath,
			localSeg: localSeg,
			hasPar:   hasPar,
			seg:      seg,
		})
		if closePos > m[0] {
			parentStack = append(parentStack, parentFrame{closePos: closePos, seg: localSeg})
		}
	}
	return out
}

// angularRouterFile requires @angular/router or an explicit router bootstrap call so unrelated files mentioning "Routes" are ignored.
func angularRouterFile(text string) bool {
	return strings.Contains(text, "@angular/router") ||
		strings.Contains(text, "RouterModule.forRoot") ||
		strings.Contains(text, "RouterModule.forChild") ||
		strings.Contains(text, "provideRouter")
}

// angularChildPrefixes maps each lazy-loaded child route file (relative to base) to its chained parent path prefixes.
func angularChildPrefixes(base string) map[string][]string {
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	root := base
	_, appErr := os.Stat(filepath.Join(base, "app"))
	_, pagesErr := os.Stat(filepath.Join(base, "pages"))
	if d, err := filepath.EvalSymlinks(filepath.Join(base, "src")); err == nil && strings.HasPrefix(d, base+string(filepath.Separator)) && appErr != nil && pagesErr != nil {
		root = d
	}
	files, _, err := fsx.WalkFiles(root, func(n string) bool {
		return filepath.Ext(n) == ".ts"
	})
	if err != nil {
		return nil
	}
	slices.Sort(files)
	tsFiles := make(map[string]string, len(files))
	for _, f := range files {
		if raw, err := os.ReadFile(f); err == nil {
			rel, _ := filepath.Rel(base, f)
			tsFiles[filepath.ToSlash(rel)] = string(raw)
		}
	}
	return resolveAngularChildPrefixes(tsFiles)
}

// resolveAngularChildPrefixes extracts loadChildren edges from in-memory .ts files and chains parent prefixes with cycle protection.
func resolveAngularChildPrefixes(tsFiles map[string]string) map[string][]string {
	edges := map[string][]angularParentEdge{}
	rels := make([]string, 0, len(tsFiles))
	for rel := range tsFiles {
		rels = append(rels, rel)
	}
	slices.Sort(rels)
	for _, rel := range rels {
		text := tsFiles[rel]
		if !angularRouterFile(text) {
			continue
		}
		for _, ent := range angularEntries(text) {
			lc := angularLoadChildren.FindStringSubmatch(ent.seg)
			if lc == nil {
				continue
			}
			target := resolveAngularImport(rel, lc[1], tsFiles)
			if target != "" && target != rel {
				edge := angularParentEdge{parentRel: rel, seg: ent.localSeg}
				if !slices.Contains(edges[target], edge) {
					edges[target] = append(edges[target], edge)
				}
			}
		}
	}
	prefixes := make(map[string][]string, len(edges))
	for child := range edges {
		var found []string
		seen := map[string]bool{}
		addPrefix := func(segs []string) {
			if len(segs) == 0 || len(found) >= maxAngularChildPrefixes {
				return
			}
			rev := slices.Clone(segs)
			slices.Reverse(rev)
			p := strings.Join(rev, "/")
			if !seen[p] {
				seen[p] = true
				found = append(found, p)
			}
		}
		var walk func(cur string, visited map[string]bool, depth int, segs []string)
		walk = func(cur string, visited map[string]bool, depth int, segs []string) {
			if len(found) >= maxAngularChildPrefixes {
				return
			}
			if depth >= maxAngularChildDepth {
				addPrefix(segs)
				return
			}
			es := edges[cur]
			if len(es) == 0 {
				addPrefix(segs)
				return
			}
			for _, e := range es {
				nextSegs := segs
				if e.seg != "" {
					nextSegs = append(slices.Clone(segs), e.seg)
				}
				if visited[e.parentRel] {
					addPrefix(nextSegs)
					continue
				}
				visited[e.parentRel] = true
				walk(e.parentRel, visited, depth+1, nextSegs)
				delete(visited, e.parentRel)
			}
		}
		walk(child, map[string]bool{child: true}, 0, nil)
		if len(found) > 0 {
			prefixes[child] = found
		}
	}
	return prefixes
}

func resolveAngularImport(fromRel, imp string, tsFiles map[string]string) string {
	if !strings.HasPrefix(imp, "./") && !strings.HasPrefix(imp, "../") {
		return ""
	}
	base := path.Clean(path.Join(path.Dir(fromRel), imp))
	candidates := []string{base + ".ts", base + "/index.ts"}
	if strings.HasSuffix(base, ".ts") {
		candidates = []string{base}
	}
	for _, c := range candidates {
		if _, ok := tsFiles[c]; ok {
			return c
		}
	}
	return ""
}

// angularRoutes reads route objects from files that import @angular/router or call RouterModule.forRoot, RouterModule.forChild or provideRouter.
func angularRoutes(rel, text string) []frontRoute {
	return angularRoutesWithPrefix(rel, text, "")
}

// angularRoutesWithPrefix reads route objects and prepends prefix (from a parent loadChildren entry) when present.
// Wildcard ('**') and redirectTo entries are skipped; each route reads its view from its own object slice (bounded by '}', at most maxAngularEntryBytes).
func angularRoutesWithPrefix(rel, text, prefix string) []frontRoute {
	if !angularRouterFile(text) {
		return nil
	}
	entries := angularEntries(text)
	if len(entries) == 0 {
		return nil
	}
	var out []frontRoute
	line, pos := 1, 0 // incremental line count keeps hostile files O(N) instead of O(N^2)
	for _, ent := range entries {
		line += strings.Count(text[pos:ent.pathPos], "\n")
		pos = ent.pathPos
		p := ent.rawPath
		if ent.hasPar {
			p = ent.localSeg
		}
		if prefix != "" {
			if p == "" {
				p = "/" + prefix
			} else {
				p = "/" + prefix + "/" + strings.TrimLeft(p, "/")
			}
		} else if p == "" {
			p = "/"
		}
		out = append(out, frontRoute{
			path: p,
			name: "-",
			view: angularView(ent.seg),
			at:   fmt.Sprintf("%s:%d", rel, line),
		})
	}
	return out
}

// angularView returns the component named by component: X or loadComponent: () => import(...).then(m => m.X); loadChildren yields "-".
func angularView(s string) string {
	if m := angularComponent.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if m := angularLoadComp.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return "-"
}
