package code

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

// laravelStd is the exact backend adapter of a standard Laravel project: routes/api.php and routes/web.php.
type laravelStd struct{}

func (laravelStd) Name() string   { return "laravel-std" }
func (laravelStd) Exact() bool    { return true }
func (laravelStd) Exts() []string { return []string{".php"} }
func (laravelStd) Routes(files []string, all fsx.Lines) []backRoute {
	return fileRoutes(files, all, stdRouteFile, true)
}

// stdRouteFile selects the two route files of a standard Laravel project.
func stdRouteFile(f string) bool {
	p := strings.TrimPrefix(filepath.ToSlash(f), "./")
	is := func(name string) bool { return p == name || strings.HasSuffix(p, "/"+name) }
	return is("routes/api.php") || is("routes/web.php")
}

var (
	resourceCall    = regexp.MustCompile(`(?s)Route::resource\(\s*'([^']*)'\s*,\s*([\w\\]+)::class([^;]*);`)
	methodCall      = regexp.MustCompile(`(?s)Route::(get|post|put|patch|delete)\(\s*'([^']*)'\s*,\s*'(\w+)'\s*\)\s*(?:->[^;]*)?;`)
	prefixGroup     = regexp.MustCompile(`(?s)Route::group\(\s*\[([^\]]*)\]\s*,\s*function\s*\([^)]*\)\s*\{`)
	prefixKey       = regexp.MustCompile(`['"]prefix['"]\s*=>\s*['"]([^'"]+)['"]`)
	controllerGroup = regexp.MustCompile(`(?s)Route::controller\(\s*([\w\\]+)::class\s*\)[^;{]*?->group\(\s*function\s*\([^)]*\)\s*\{`)
	stdResource     = []struct{ name, verb, suffix string }{
		{"index", "GET", ""}, {"create", "GET", "/create"}, {"store", "POST", ""}, {"show", "GET", "/{}"},
		{"edit", "GET", "/{}/edit"}, {"update", "PUT", "/{}"}, {"destroy", "DELETE", "/{}"},
	}
)
