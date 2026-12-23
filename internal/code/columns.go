package code

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

// maxReached is how many files of the backend FieldColumns opens for one endpoint.
const maxReached = 80

var (
	appUse = regexp.MustCompile(`(?m)^use (App\\[\w\\]+)(?: as \w+)?;`)
	// writePair is 'COLUMN' => $data['field'], $request->field or $request->input('field'); assignPair is $row->COLUMN = the same.
	fromInput  = `(?:\(\w+\)\s*)?\$(\w+)(?:\[['"](\w+)['"]\]|->(?:input|get|string|integer|boolean|validated)\(\s*['"](\w+)['"]|->(\w+)\s*(?:[^\w\s(]|$))`
	writePair  = regexp.MustCompile(`(?m)['"](\w+)['"]\s*=>\s*` + fromInput)
	assignPair = regexp.MustCompile(`(?m)\$\w+->(\w+)\s*=\s*` + fromInput)
)

// FieldColumns is {sent field: columns} for a request, read from the files the controller of its route reaches through its use lines (two steps): the
// Resources ('field' => $this->COLUMN) and the code that saves ('COLUMN' => $data['field']). Only Laravel; nil when the route is not found.
// Both columns are kept when two files disagree, for the caller to say so.
func (c *Tool) FieldColumns(method, path string) map[string][]string {
	if c.Backend == "" {
		return nil
	}
	back := c.stack().Back
	if !strings.HasPrefix(back.Name(), "laravel") {
		return nil
	}
	files, root, err := fsx.PHPFiles(c.Backend)
	if err != nil {
		return nil
	}
	if _, after, ok := strings.Cut(path, "/api/"); ok {
		path = after
	}
	route, ok := pickRoute(back.Routes(files, fsx.Lines{}), method, strings.Trim(path, "/"))
	if !ok {
		return nil
	}
	cls, _, _ := strings.Cut(route.action, "@")
	out := map[string][]string{}
	add := func(field, col string) {
		if field != "" && !slices.Contains(out[field], col) {
			out[field] = append(out[field], col)
		}
	}
	for _, f := range reached(root, fileOf(root, cls)) {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		text := blankComments(string(raw), true)
		if strings.Contains(filepath.ToSlash(f), "/Resources/") {
			for field, col := range resourceAliases(text) {
				add(field, col)
			}
			continue
		}
		for _, re := range []*regexp.Regexp{writePair, assignPair} {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				if m[2] != "this" {
					add(m[3]+m[4]+m[5], m[1]) // only one of the three forms matched
				}
			}
		}
	}
	return out
}

// reached is the file and the App classes it names in its use lines, and theirs, each once.
func reached(root, file string) []string {
	if file == "" {
		return nil
	}
	out := []string{file}
	for step, from := 0, 0; step < 2; step++ {
		end := len(out)
		for _, f := range out[from:end] {
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			for _, m := range appUse.FindAllStringSubmatch(string(raw), -1) {
				if g := fileOf(root, m[1]); g != "" && !slices.Contains(out, g) && len(out) < maxReached {
					out = append(out, g)
				}
			}
		}
		from = end
	}
	return out
}
