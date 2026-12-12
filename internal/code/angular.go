package code

import (
	"fmt"
	"regexp"
	"strings"
)

// angularStd is the exact frontend adapter of an Angular project: Routes arrays with component, loadComponent and loadChildren entries.
type angularStd struct{}

func (angularStd) Name() string { return "angular" }
func (angularStd) Exact() bool  { return true }
func (angularStd) Modules(base string) (map[string]*frontModule, []string, error) {
	return stdModules(base, angularRoutes)
}

var (
	angularPath      = regexp.MustCompile(`\bpath\s*:\s*['"]([^'"]*)['"]`)
	angularRedirect  = regexp.MustCompile(`\bredirectTo\s*:`)
	angularComponent = regexp.MustCompile(`\bcomponent\s*:\s*([A-Za-z_$][\w$.]*)`)
	angularLoadComp  = regexp.MustCompile(`\bloadComponent\s*:[\s\S]*?\.then\(\s*\(?[A-Za-z_$]\w*\)?\s*=>\s*[A-Za-z_$]\w*\.([A-Za-z_$]\w*)`)
)

// angularRoutes reads route objects from files that declare Angular Routes or call RouterModule.forRoot, RouterModule.forChild or provideRouter.
// Wildcard ('**') and redirectTo entries are skipped; each route reads its view only from its own slice (up to the next path:, at most 400 bytes).
func angularRoutes(rel, text string) []frontRoute {
	if !strings.Contains(text, "Routes") && !strings.Contains(text, "RouterModule.forRoot") &&
		!strings.Contains(text, "RouterModule.forChild") && !strings.Contains(text, "provideRouter") {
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
		path := text[m[2]:m[3]]
		if path == "**" {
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
		if path == "" {
			path = "/"
		}
		out = append(out, frontRoute{
			path: path,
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
