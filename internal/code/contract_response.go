package code

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// respShape is what a backend endpoint returns statically: source ("OrderResource", "json", "dynamic", or ""),
// the file where it was read, its top-level JSON keys, and whether the returned array was read whole (literal).
type respShape struct {
	source, file string
	keys         []string
	literal      bool
}

var (
	resourceNewRe  = regexp.MustCompile(`\bnew\s+([A-Z]\w*Resource)\s*\(`)
	resourceCallRe = regexp.MustCompile(`\b([A-Z]\w*Resource)::(?:make|collection)\s*\(`)
	respJsonArrRe  = regexp.MustCompile(`response\s*\(\s*\)\s*->\s*json\s*\(\s*\[`)
	respJsonAnyRe  = regexp.MustCompile(`response\s*\(\s*\)\s*->\s*json\s*\(`)
	phpDynamicRe   = regexp.MustCompile(`\barray_merge\s*\(|\bparent::toArray\s*\(|->toArray\s*\(|\.\.\.\$`)
	phpReturnArrRe = regexp.MustCompile(`\breturn\s*\[`)
	phpTopKeyRe    = regexp.MustCompile(`^\s*['"]([A-Za-z0-9_.-]+)['"]\s*=>`)

	// Generic type parameter on a front HTTP call: axios.get<Order>(...), http.post<Resp>(...), $fetch<Order>(...), etc.
	frontGenericCallRe = regexp.MustCompile(`(?:\b[A-Za-z_$][\w$]*\.(?:get|post|put|patch|delete)|\$fetch|\b(?:useFetch|fetch))\s*<`)
	unwrapGenericRe    = regexp.MustCompile(`^(?:Promise|AxiosResponse|ApiResponse|PaginatedResponse|Response|Array|ReadonlyArray)\s*<(.+)>$`)
	dynamicFrontTypeRe = regexp.MustCompile(`^(?:any|unknown|void|never|object|Record\s*<.*>)$`)
)

// responseFor reads the static response keys of method in controllerFile (Laravel API Resource or response()->json([...])).
// Dynamic returns (models, variables, array_merge, parent::toArray) are marked literal=false so no false positives are emitted.
func responseFor(root, controllerFile, method string) (respShape, error) {
	raw, err := os.ReadFile(controllerFile)
	if err != nil {
		return respShape{}, err
	}
	text := blankComments(string(raw), true)
	_, body, bodyAt, ok := methodSpan(text, method)
	if !ok {
		return respShape{}, nil
	}
	// 1. Laravel API Resource: new XxxResource(...) or XxxResource::make/collection(...)
	if name := firstResourceName(body); name != "" {
		f := fileOf(root, classOf(text, name))
		if f == "" {
			cand := filepath.Join(filepath.Dir(filepath.Dir(controllerFile)), "Resources", name+".php")
			if fi, err := os.Lstat(cand); err == nil && fi.Mode().IsRegular() {
				f = cand
			}
		}
		if f == "" {
			return respShape{source: name, literal: false}, nil
		}
		return resourceShape(name, f)
	}
	// 2. Direct response()->json([...])
	if loc := respJsonArrRe.FindStringIndex(body); loc != nil {
		open := bodyAt + loc[1] - 1
		end := closing(text, open)
		if end < 0 {
			return respShape{source: "json", file: controllerFile, literal: false}, nil
		}
		keys, lit := phpArrayKeys(text[open+1 : end])
		if phpDynamicRe.MatchString(text[open : end+1]) {
			lit = false
		}
		return respShape{source: "json", file: controllerFile, keys: keys, literal: lit}, nil
	}
	// 3. Dynamic response()->json($var) or other return
	if respJsonAnyRe.MatchString(body) || strings.Contains(body, "return ") {
		return respShape{source: "dynamic", file: controllerFile, literal: false}, nil
	}
	return respShape{}, nil
}

func firstResourceName(body string) string {
	if m := resourceNewRe.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	if m := resourceCallRe.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	return ""
}

func resourceShape(name, file string) (respShape, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return respShape{}, err
	}
	text := blankComments(string(raw), true)
	_, body, bodyAt, ok := methodSpan(text, "toArray")
	if !ok {
		return respShape{source: name, file: file, literal: false}, nil
	}
	if phpDynamicRe.MatchString(body) {
		// Still extract any literal keys if present, but mark literal=false
		var keys []string
		if loc := phpReturnArrRe.FindStringIndex(body); loc != nil {
			open := bodyAt + loc[1] - 1
			if end := closing(text, open); end > open {
				keys, _ = phpArrayKeys(text[open+1 : end])
			}
		}
		return respShape{source: name, file: file, keys: keys, literal: false}, nil
	}
	loc := phpReturnArrRe.FindStringIndex(body)
	if loc == nil {
		return respShape{source: name, file: file, literal: false}, nil
	}
	open := bodyAt + loc[1] - 1
	end := closing(text, open)
	if end < 0 {
		return respShape{source: name, file: file, literal: false}, nil
	}
	keys, lit := phpArrayKeys(text[open+1 : end])
	return respShape{source: name, file: file, keys: keys, literal: lit}, nil
}

// phpArrayKeys extracts top-level string keys from the inside of a PHP [ ... ] literal.
func phpArrayKeys(inner string) ([]string, bool) {
	var keys []string
	lit := true
	for _, part := range splitTop(inner, false, ',') {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "...") {
			lit = false
			continue
		}
		if m := phpTopKeyRe.FindStringSubmatch(p); m != nil {
			if !slices.Contains(keys, m[1]) {
				keys = append(keys, m[1])
			}
		} else {
			lit = false
		}
	}
	return keys, lit
}

// responseFieldsIn reads the TypeScript response generic on the HTTP call at file:line, if any.
// hasType is false when the call declares no generic response type (so nothing is compared).
func responseFieldsIn(idx *typeIndex, file string, line int) (fields []sent, hasType bool, unresolved []string) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, false, nil
	}
	text := blankComments(string(raw), false)
	from := lineOffset(text, line)
	line1 := text[from:min(len(text), lineEnd(text, from)+1)]
	loc := frontGenericCallRe.FindStringIndex(line1)
	if loc == nil {
		return nil, false, nil
	}
	open := from + loc[1] - 1 // points at '<'
	end := closingAngle(text, open)
	if end < 0 {
		return nil, true, []string{"response generic does not close"}
	}
	t := unwrapResponseType(strings.TrimSpace(text[open+1 : end]))
	if t == "" || dynamicFrontTypeRe.MatchString(t) {
		return nil, true, []string{"response type is " + t}
	}
	r := &frontReader{idx: idx, file: file, before: text[:open], visiting: map[string]bool{}}
	fs, complete := r.typeFields(t, map[string]bool{})
	if len(fs) == 0 {
		return nil, true, []string{"response type " + t + " could not be resolved"}
	}
	if !complete {
		unresolved = append(unresolved, "response type "+t+" is partly dynamic")
	}
	return fs, true, unresolved
}

func closingAngle(text string, open int) int {
	depth := 0
	for i := open; i < len(text); i++ {
		switch text[i] {
		case '<':
			depth++
		case '>':
			if i > 0 && text[i-1] == '=' { // arrow function =>
				continue
			}
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func unwrapResponseType(t string) string {
	for {
		t = strings.TrimSpace(t)
		if strings.HasSuffix(t, "[]") {
			t = strings.TrimSpace(strings.TrimSuffix(t, "[]"))
			continue
		}
		if m := unwrapGenericRe.FindStringSubmatch(t); m != nil {
			t = strings.TrimSpace(m[1])
			continue
		}
		return t
	}
}

// responseSide compares the backend's static response keys with the response types declared by front calls to route.
// Returns nil when no front call declares a response type (keeps existing output clean and backwards-compatible).
func (c *Tool) responseSide(root string, routes []backRoute, route backRoute, resp respShape) []string {
	if c.Front == "" {
		return nil
	}
	base, froot, err := c.frontBase()
	if err != nil {
		return nil
	}
	st := c.stack()
	callRoot := froot
	if st.Front.Name() == "vue-modules" {
		callRoot = base
	}
	mods, names, err := st.Front.Modules(callRoot)
	if err != nil {
		return nil
	}
	snake := caseConverter(froot)
	types := &typeIndex{root: froot}
	how := "(names compared as written)"
	if snake {
		how = "(camelCase -> snake_case: axios-case-converter)"
	}

	type typedCall struct {
		rel        string
		line       int
		fields     []sent
		unresolved []string
	}
	var calls []typedCall
	for _, n := range names {
		for _, call := range mods[n].calls {
			head, where, _ := strings.Cut(call, "  ")
			cm, url, _ := strings.Cut(head, " ")
			key := callKey(url)
			if st.Front.Name() == "templates" {
				key = normalize(url)
			}
			if r, ok := pickRoute(routes, cm, key); !ok || r != route {
				continue
			}
			file, ln := splitWhere(where)
			path := filepath.Join(callRoot, file)
			if !strings.HasPrefix(path, callRoot+string(filepath.Separator)) || testFile.MatchString(file) || commentedOut(path, ln) || isTemplateFile(path) {
				continue
			}
			fields, hasType, unresolved := responseFieldsIn(types, path, ln)
			if !hasType {
				continue
			}
			for i := range fields {
				fields[i].name = wireName(fields[i].name, snake)
			}
			calls = append(calls, typedCall{
				rel:        relTo(froot, path),
				line:       ln,
				fields:     mergeSent(fields),
				unresolved: unresolved,
			})
		}
	}
	if len(calls) == 0 {
		return nil
	}

	var out []string
	switch {
	case resp.source == "" || resp.source == "dynamic":
		out = append(out, "response: incomplete (dynamic return; response fields not compared)")
		return out
	case resp.file == "":
		out = append(out, fmt.Sprintf("response %s (file not found; response fields unknown)", resp.source))
		return out
	default:
		out = append(out, fmt.Sprintf("response %s  %s: %d keys", resp.source, relTo(root, resp.file), len(resp.keys)))
		if !resp.literal {
			out = append(out, "incomplete: response is not a plain [ … ] (array_merge, parent::toArray or spread): keys may be missing, so «expected by front, not in response» is left out")
		}
	}

	respSet := map[string]bool{}
	for _, k := range resp.keys {
		respSet[k] = true
	}

	for _, tc := range calls {
		if len(tc.fields) == 0 && len(tc.unresolved) > 0 {
			out = append(out, fmt.Sprintf("front response %s:%d incomplete: %s", tc.rel, tc.line, strings.Join(tc.unresolved, "; ")))
			continue
		}
		read := ""
		if len(tc.unresolved) > 0 {
			read = " (read incomplete)"
		}
		out = append(out, fmt.Sprintf("front response %s:%d expects %d%s %s", tc.rel, tc.line, len(tc.fields), read, how))
		if resp.literal {
			var missing, near []string
			for _, f := range tc.fields {
				if respSet[f.name] {
					continue
				}
				missing = append(missing, f.name)
				for _, rk := range resp.keys {
					if nearName(f.name, rk) {
						near = append(near, fmt.Sprintf("front %s ~ response %s", f.name, rk))
					}
				}
			}
			if len(missing) == 0 {
				out = append(out, "  response matches front")
			} else {
				out = append(out, "  expected by front, not in response: "+strings.Join(missing, ", "))
				if len(near) > 0 {
					out = append(out, "  near names: "+strings.Join(near, ", "))
				}
			}
		}
		if len(tc.unresolved) > 0 {
			out = append(out, "  incomplete: "+strings.Join(tc.unresolved, "; "))
		}
	}
	return out
}
