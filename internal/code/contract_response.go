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
// A Resource returned by itself is wrapped by Laravel: its keys go inside "data", and extra holds what goes beside it.
type respShape struct {
	source, file string
	keys         []string
	literal      bool
	wrapped      bool
	list         bool // a collection: links and meta appear when it is paginated
	extra        []string
}

var (
	resourceExprRe = regexp.MustCompile(`^(?:new\s+([A-Z]\w*Resource)\s*\(|([A-Z]\w*Resource)::(make|collection)\s*\()`)
	responseExprRe = regexp.MustCompile(`^response\s*\(\s*(?:\)\s*->\s*json\s*\(\s*)?`)
	chainCallRe    = regexp.MustCompile(`^\s*->\s*(\w+)\s*\(`)
	returnRe       = regexp.MustCompile(`^return\b`)
	closureRe      = regexp.MustCompile(`^function\s*&?\s*\(`)
	errorStatusRe  = regexp.MustCompile(`^\s*,\s*(?:status\s*:\s*)?(?:[45]\d\d\b|[\w\\]*::HTTP_(?:BAD_REQUEST|UNAUTHORIZED|PAYMENT_REQUIRED|FORBIDDEN|NOT_FOUND|METHOD_NOT_ALLOWED|CONFLICT|GONE|LOCKED|UNPROCESSABLE\w*|TOO_MANY_REQUESTS|INTERNAL_SERVER_ERROR|BAD_GATEWAY|SERVICE_UNAVAILABLE|GATEWAY_TIMEOUT)\b)`)
	wrapPropRe     = regexp.MustCompile(`\bstatic\s+(?:\??\w+\s+)?\$wrap\b`)
	phpDynamicRe   = regexp.MustCompile(`\barray_merge\s*\(|\bparent::toArray\s*\(|->toArray\s*\(|\.\.\.\$`)
	phpReturnArrRe = regexp.MustCompile(`\breturn\s*\[`)
	phpTopKeyRe    = regexp.MustCompile(`^\s*['"]([A-Za-z0-9_.-]+)['"]\s*=>`)

	// Generic type parameter on a front HTTP call: axios.get<Order>(...), http.post<Resp>(...), $fetch<Order>(...), etc.
	frontGenericCallRe = regexp.MustCompile(`(?:\b[A-Za-z_$][\w$]*\.(?:get|post|put|patch|delete)|\$fetch|\b(?:useFetch|fetch))\s*<`)
	unwrapGenericRe    = regexp.MustCompile(`^(?:Promise|AxiosResponse|ApiResponse|PaginatedResponse|Response|Array|ReadonlyArray)\s*<(.+)>$`)
	namedEnvelopeRe    = regexp.MustCompile(`\b(?:ApiResponse|PaginatedResponse|Response)\s*<`)
	dynamicFrontTypeRe = regexp.MustCompile(`^(?:any|unknown|void|never|object|Record\s*<.*>)$`)
)

// responseFor reads the static response keys of method in controllerFile from what it returns: a Laravel API Resource, or an
// array (alone, in response([...]) or in response()->json([...])). A Resource inside an array is a value of it, not the answer.
// Returns with an error status are left out. Dynamic ones (models, variables, spreads) give literal=false, so no key is called missing.
func responseFor(root, controllerFile, method string) (respShape, error) {
	raw, err := os.ReadFile(controllerFile)
	if err != nil {
		return respShape{}, err
	}
	text := blankComments(string(raw), true)
	_, body, _, ok := methodSpan(text, method)
	if !ok {
		return respShape{}, nil
	}
	var shapes []respShape
	for _, expr := range returnsOf(body) {
		s, isError, err := returnShape(root, controllerFile, text, expr)
		if err != nil {
			return respShape{}, err
		}
		if !isError {
			shapes = append(shapes, s)
		}
	}
	if len(shapes) == 0 {
		return respShape{}, nil
	}
	out := shapes[0]
	for _, s := range shapes[1:] {
		if s.source != out.source || s.wrapped != out.wrapped || s.list != out.list {
			return respShape{source: "dynamic", file: controllerFile}, nil // different answers: none of them is «the» response
		}
		out.keys, out.extra = union(out.keys, s.keys), union(out.extra, s.extra)
		out.literal = out.literal && s.literal
	}
	return out, nil
}

func union(a, b []string) []string {
	for _, k := range b {
		if !slices.Contains(a, k) {
			a = append(a, k)
		}
	}
	return a
}

// returnsOf lists what each return of a method body gives, without those of the closures inside it.
func returnsOf(body string) []string {
	var out []string
	for i := 0; i < len(body); i++ {
		switch c := body[i]; {
		case c == '\'' || c == '"' || c == '`':
			i = skipString(body, i)
		case (c == 'f' || c == 'r') && (i == 0 || !wordByte(body[i-1])):
			rest := body[i:]
			if closureRe.MatchString(rest) {
				if brace := strings.IndexByte(rest, '{'); brace >= 0 {
					if end := closing(body, i+brace); end > 0 {
						i = end
					}
				}
			} else if returnRe.MatchString(rest) {
				from := i + len("return")
				end := from + len(splitTop(body[from:], false, ';')[0])
				out = append(out, strings.TrimSpace(body[from:end]))
				i = end
			}
		}
	}
	return out
}

func wordByte(c byte) bool {
	return c == '_' || c == '$' || c == '>' || c == ':' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// returnShape reads one returned expression; isError says its status is a 4xx or 5xx.
func returnShape(root, file, text, expr string) (shape respShape, isError bool, err error) {
	dynamic := respShape{source: "dynamic", file: file}
	if strings.HasPrefix(expr, "(") { // (new XResource($x))->additional([...])
		end := closing(expr, 0)
		if end < 0 {
			return dynamic, false, nil
		}
		expr = strings.TrimSpace(expr[1:end]) + expr[end+1:]
	}
	if m := resourceExprRe.FindStringSubmatchIndex(expr); m != nil {
		shape, end, err := resourceAt(root, file, text, expr, m)
		if err != nil || end < 0 {
			return dynamic, false, err
		}
		shape.wrapped = true
		return withChain(shape, expr[end+1:])
	}
	if expr != "" && expr[0] == '[' {
		return arrayShape(file, expr)
	}
	loc := responseExprRe.FindStringIndex(expr)
	if loc == nil {
		return dynamic, false, nil
	}
	arg := expr[loc[1]:]
	if arg != "" && arg[0] == '[' {
		return arrayShape(file, arg)
	}
	if m := resourceExprRe.FindStringSubmatchIndex(arg); m != nil { // given to response(), a Resource is encoded with no envelope
		shape, end, err := resourceAt(root, file, text, arg, m)
		if err != nil || end < 0 {
			return dynamic, false, err
		}
		after := strings.TrimSpace(arg[end+1:])
		if !strings.HasPrefix(after, ")") && !strings.HasPrefix(after, ",") {
			shape.literal = false
		}
		return shape, errorStatusRe.MatchString(arg[end+1:]), nil
	}
	if parts := splitTop(arg, false, ','); len(parts) > 1 && errorStatusRe.MatchString(","+parts[1]) {
		return dynamic, true, nil
	}
	return dynamic, false, nil
}

// arrayShape reads the array literal expr starts with; what follows it may join more keys to it.
func arrayShape(file, expr string) (respShape, bool, error) {
	end := closing(expr, 0)
	if end < 0 {
		return respShape{source: "json", file: file}, false, nil
	}
	keys, lit := phpArrayKeys(expr[1:end])
	after := strings.TrimSpace(expr[end+1:])
	if after != "" && after[0] != ',' && after[0] != ')' {
		lit = false
	}
	return respShape{source: "json", file: file, keys: keys, literal: lit}, errorStatusRe.MatchString(expr[end+1:]), nil
}

// resourceAt reads the Resource that m (a match of resourceExprRe) names, and where its call closes in expr (-1 when it does not).
func resourceAt(root, controllerFile, text, expr string, m []int) (respShape, int, error) {
	end := closing(expr, m[1]-1)
	if end < 0 {
		return respShape{}, -1, nil
	}
	var name string
	list := false
	if m[2] >= 0 {
		name = expr[m[2]:m[3]]
	} else {
		name, list = expr[m[4]:m[5]], expr[m[6]:m[7]] == "collection"
	}
	f := fileOf(root, classOf(text, name))
	if f == "" {
		cand := filepath.Join(filepath.Dir(filepath.Dir(controllerFile)), "Resources", name+".php")
		if fi, err := os.Lstat(cand); err == nil && fi.Mode().IsRegular() {
			f = cand
		}
	}
	if f == "" {
		return respShape{source: name, list: list}, end, nil
	}
	shape, err := resourceShape(name, f)
	shape.list = list
	return shape, end, err
}

// withChain reads the calls after a Resource: additional() adds keys beside data, and a call it does not know leaves the shape incomplete.
func withChain(shape respShape, rest string) (respShape, bool, error) {
	isError := false
	for strings.TrimSpace(rest) != "" {
		m := chainCallRe.FindStringSubmatchIndex(rest)
		if m == nil {
			shape.literal = false
			break
		}
		end := closing(rest, m[1]-1)
		if end < 0 {
			shape.literal = false
			break
		}
		arg := strings.TrimSpace(rest[m[1]:end])
		switch rest[m[2]:m[3]] {
		case "additional":
			keys, lit := []string(nil), false
			if strings.HasPrefix(arg, "[") {
				if e := closing(arg, 0); e == len(arg)-1 {
					keys, lit = phpArrayKeys(arg[1:e])
				}
			}
			shape.extra = union(shape.extra, keys)
			shape.literal = shape.literal && lit
		case "setStatusCode":
			isError = errorStatusRe.MatchString("," + arg)
		case "response", "header", "withHeaders", "preserveQuery", "withQuery":
		default:
			shape.literal = false
		}
		rest = rest[end+1:]
	}
	return shape, isError, nil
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
	if len(phpReturnArrRe.FindAllStringIndex(body, 2)) > 1 || wrapPropRe.MatchString(text) { // another return, or an envelope of its own
		lit = false
	}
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
// hasType is false when the call declares no generic response type (so nothing is compared). inner says the fields are those of
// what a named wrapper or a list holds (ApiResponse<Order>, Order[]), not those of the body itself.
func responseFieldsIn(idx *typeIndex, file string, line int) (fields []sent, inner, hasType bool, unresolved []string) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, false, false, nil
	}
	text := blankComments(string(raw), false)
	from := lineOffset(text, line)
	line1 := text[from:min(len(text), lineEnd(text, from)+1)]
	loc := frontGenericCallRe.FindStringIndex(line1)
	if loc == nil {
		return nil, false, false, nil
	}
	open := from + loc[1] - 1 // points at '<'
	end := closingAngle(text, open)
	if end < 0 {
		return nil, false, true, []string{"response generic does not close"}
	}
	declared := strings.TrimSpace(text[open+1 : end])
	t := unwrapResponseType(declared)
	inner = t != declared && (strings.HasSuffix(declared, "]") || strings.Contains(declared, "Array<") || namedEnvelopeRe.MatchString(declared))
	if t == "" || dynamicFrontTypeRe.MatchString(t) {
		return nil, false, true, []string{"response type is " + t}
	}
	r := &frontReader{idx: idx, file: file, before: text[:open], visiting: map[string]bool{}}
	fs, complete := r.typeFields(t, map[string]bool{})
	if len(fs) == 0 {
		return nil, false, true, []string{"response type " + t + " could not be resolved"}
	}
	if !complete {
		unresolved = append(unresolved, "response type "+t+" is partly dynamic")
	}
	return fs, inner, true, unresolved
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

// keysFor is the keys a front type is compared with: those of the envelope Laravel puts around a Resource when the type
// declares data, and those of the Resource otherwise (a client that already takes data out).
func (r respShape) keysFor(fields []sent) (keys []string, envelope bool) {
	declares := slices.ContainsFunc(fields, func(f sent) bool { return f.name == "data" })
	if !r.wrapped || !declares || slices.Contains(r.keys, "data") {
		return r.keys, false
	}
	keys = union([]string{"data"}, r.extra)
	if r.list {
		keys = union(keys, []string{"links", "meta"})
	}
	return keys, true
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
		inner      bool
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
			fields, inner, hasType, unresolved := responseFieldsIn(types, path, ln)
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
				inner:      inner,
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
		if resp.literal && resp.source == "json" && tc.inner {
			out = append(out, "  incomplete: the front type is what a wrapper or a list holds, and the response is an array with its own keys: not compared")
		} else if resp.literal {
			keys, envelope := resp.keysFor(tc.fields)
			var missing, optional, near []string
			for _, f := range tc.fields {
				if slices.Contains(keys, f.name) {
					continue
				}
				if f.optional { // the front already allows for its absence
					optional = append(optional, f.name)
					continue
				}
				missing = append(missing, f.name)
				for _, rk := range keys {
					if nearName(f.name, rk) {
						near = append(near, fmt.Sprintf("front %s ~ response %s", f.name, rk))
					}
				}
			}
			if len(missing) == 0 && envelope {
				note := "the fields inside data are not compared"
				if resp.list {
					note += "; links and meta come only when it is paginated"
				}
				out = append(out, "  envelope matches front ("+note+")")
			} else if len(missing) == 0 {
				out = append(out, "  response matches front")
			} else {
				out = append(out, "  expected by front, not in response: "+strings.Join(missing, ", "))
				if len(near) > 0 {
					out = append(out, "  near names: "+strings.Join(near, ", "))
				}
			}
			if len(optional) > 0 {
				out = append(out, "  optional in front, not in response: "+strings.Join(optional, ", "))
			}
		}
		if len(tc.unresolved) > 0 {
			out = append(out, "  incomplete: "+strings.Join(tc.unresolved, "; "))
		}
	}
	return out
}
