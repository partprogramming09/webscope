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
		return angularRoutesWithPrefix(rel, text, prefixes[rel])
	})
}

var (
	angularPath         = regexp.MustCompile(`\bpath\s*:\s*['"]([^'"]*)['"]`)
	angularRedirect     = regexp.MustCompile(`\bredirectTo\s*:`)
	angularComponent    = regexp.MustCompile(`\bcomponent\s*:\s*([A-Za-z_$][\w$.]*)`)
	angularLoadComp     = regexp.MustCompile(`\bloadComponent\s*:[\s\S]*?\.then\(\s*\(?[A-Za-z_$]\w*\)?\s*=>\s*[A-Za-z_$]\w*\.([A-Za-z_$]\w*)`)
	angularLoadChildren = regexp.MustCompile(`\bloadChildren\s*:[\s\S]*?import\(\s*['"]([^'"]+)['"]\s*\)`)
)

const maxAngularChildDepth = 16

type angularParentEdge struct {
	parentRel string
	seg       string
}

// angularRouterFile requires @angular/router or an explicit router bootstrap call so unrelated files mentioning "Routes" are ignored.
func angularRouterFile(text string) bool {
	return strings.Contains(text, "@angular/router") ||
		strings.Contains(text, "RouterModule.forRoot") ||
		strings.Contains(text, "RouterModule.forChild") ||
		strings.Contains(text, "provideRouter")
}

// angularChildPrefixes maps each lazy-loaded child route file (relative to base) to its chained parent path prefix.
func angularChildPrefixes(base string) map[string]string {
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
func resolveAngularChildPrefixes(tsFiles map[string]string) map[string]string {
	edges := map[string]angularParentEdge{}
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
		paths := angularPath.FindAllStringSubmatchIndex(text, -1)
		for i, m := range paths {
			p := strings.Trim(text[m[2]:m[3]], "/")
			if p == "**" {
				continue
			}
			end := len(text)
			if i+1 < len(paths) {
				end = paths[i+1][0]
			}
			seg := text[m[0]:min(end, m[0]+400)]
			if angularRedirect.MatchString(seg) {
				continue
			}
			lc := angularLoadChildren.FindStringSubmatch(seg)
			if lc == nil {
				continue
			}
			target := resolveAngularImport(rel, lc[1], tsFiles)
			if target != "" && target != rel {
				if _, exists := edges[target]; !exists {
					edges[target] = angularParentEdge{parentRel: rel, seg: p}
				}
			}
		}
	}
	prefixes := make(map[string]string, len(edges))
	for child := range edges {
		var segs []string
		visited := map[string]bool{child: true}
		cur := child
		for depth := 0; depth < maxAngularChildDepth; depth++ {
			e, ok := edges[cur]
			if !ok {
				break
			}
			if e.seg != "" {
				segs = append(segs, e.seg)
			}
			if visited[e.parentRel] {
				break
			}
			visited[e.parentRel] = true
			cur = e.parentRel
		}
		if len(segs) > 0 {
			slices.Reverse(segs)
			prefixes[child] = strings.Join(segs, "/")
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
// Wildcard ('**') and redirectTo entries are skipped; each route reads its view only from its own slice (up to the next path:, at most 400 bytes).
func angularRoutesWithPrefix(rel, text, prefix string) []frontRoute {
	if !angularRouterFile(text) {
		return nil
	}
	paths := angularPath.FindAllStringSubmatchIndex(text, -1)
	if len(paths) == 0 {
		return nil
	}
	var out []frontRoute
	line, pos := 1, 0 // incremental line count keeps hostile files O(N) instead of O(N^2)
	for i, m := range paths {
		line += strings.Count(text[pos:m[0]], "\n")
		pos = m[0]
		p := text[m[2]:m[3]]
		if p == "**" {
			continue
		}
		end := len(text)
		if i+1 < len(paths) {
			end = paths[i+1][0]
		}
		seg := text[m[0]:min(end, m[0]+400)]
		if angularRedirect.MatchString(seg) {
			continue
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
			view: angularView(seg),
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
