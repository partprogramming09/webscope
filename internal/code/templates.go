package code

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/partprogramming09/webscope/internal/fsx"
)

const (
	maxTemplateBytes  = 1 << 20 // 1 MiB cap per template file
	maxFormBytes      = 64 << 10
	maxFormTagBytes   = 4 << 10
	maxFormScanBudget = 2 << 20
	maxActionBytes    = 80
)

var (
	bladeMethodRe   = regexp.MustCompile(`(?i)@method\s*\(\s*['"]([a-zA-Z]+)['"]\s*\)`)
	bladeURLRe      = regexp.MustCompile(`^\{\{\s*url\(\s*['"]([^'"]+)['"]\s*\)\s*\}\}$`)
	bladeRouteRe    = regexp.MustCompile(`^\{\{\s*route\(\s*['"]([^'"]+)['"]`)
	djangoURLRe     = regexp.MustCompile(`^\{%\s*url\s+['"]([^'"]+)['"]`)
	formFieldTagRe  = regexp.MustCompile(`(?is)<(input|select|textarea)\b([^>]*)/?>`)
	ignoredFormName = map[string]bool{
		"_token":                     true,
		"_method":                    true,
		"csrfmiddlewaretoken":        true,
		"__RequestVerificationToken": true,
	}
)

// templatesStd is the exact frontend adapter for server-rendered templates (Blade, Django, ASP.NET Razor).
type templatesStd struct{}

// Name returns the adapter identifier.
func (templatesStd) Name() string { return "templates" }

// Exact reports that templatesStd is an exact adapter.
func (templatesStd) Exact() bool { return true }

// Modules scans Blade, Django and Razor templates under base and returns their forms as calls grouped by module.
func (templatesStd) Modules(base string) (map[string]*frontModule, []string, error) {
	files, _, err := fsx.WalkFiles(base, isTemplateFile)
	if err != nil {
		return nil, nil, err
	}
	slices.Sort(files)
	mods := map[string]*frontModule{}
	var names []string
	var named map[string]string
	namedLoaded := false
	lookup := func(method, key string) (string, bool) {
		if !namedLoaded {
			named = backendNamedRoutes(base)
			namedLoaded = true
		}
		lk := strings.ToLower(key)
		if uri, ok := named[strings.ToLower(method)+" "+lk]; ok {
			return uri, true
		}
		uri, ok := named[lk]
		return uri, ok
	}
	for _, f := range files {
		rel, err := filepath.Rel(base, f)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		modName, ok := templateModule(rel)
		if !ok {
			continue
		}
		raw, ok := readTemplateFile(f)
		if !ok {
			continue
		}
		forms := parseTemplateForms(raw)
		if len(forms) == 0 {
			continue
		}
		m, exists := mods[modName]
		if !exists {
			m = &frontModule{}
			mods[modName] = m
			names = append(names, modName)
		}
		m.routes = append(m.routes, frontRoute{
			path: "-",
			name: "-",
			view: rel,
			at:   rel + ":" + strconv.Itoa(forms[0].line),
		})
		for _, fm := range forms {
			action := fm.action
			if key := formNamedRouteKey(fm, rel); key != "" {
				if uri, ok := lookup(fm.method, key); ok {
					action = "/" + uri
				}
			}
			m.calls = append(m.calls, fm.method+" "+action+"  "+rel+":"+strconv.Itoa(fm.line))
		}
	}
	return mods, names, nil
}

// isTemplateFile reports whether path has a supported server-rendered template extension.
func isTemplateFile(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".blade.php") ||
		strings.HasSuffix(lower, ".html") ||
		strings.HasSuffix(lower, ".cshtml")
}

// readTemplateFile reads a regular template file up to maxTemplateBytes.
func readTemplateFile(path string) (string, bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxTemplateBytes {
		return "", false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

// templateModule returns the module name for a template path relative to base, or false if outside known template roots.
func templateModule(rel string) (string, bool) {
	lower := strings.ToLower(rel)
	switch {
	case strings.HasSuffix(lower, ".blade.php") && strings.HasPrefix(rel, "resources/views/"):
		return firstSubdirOrShared(strings.TrimPrefix(rel, "resources/views/")), true
	case strings.HasSuffix(lower, ".cshtml") && strings.HasPrefix(rel, "Views/"):
		return firstSubdirOrShared(strings.TrimPrefix(rel, "Views/")), true
	case strings.HasSuffix(lower, ".cshtml") && strings.HasPrefix(rel, "Pages/"):
		return firstSubdirOrShared(strings.TrimPrefix(rel, "Pages/")), true
	case strings.HasSuffix(lower, ".html"):
		parts := strings.Split(rel, "/")
		for i := 0; i < len(parts)-1; i++ {
			if parts[i] == "templates" {
				return firstSubdirOrShared(strings.Join(parts[i+1:], "/")), true
			}
		}
	}
	return "", false
}

// firstSubdirOrShared returns the first directory segment in lowercase, or "shared" for files directly in the root.
func firstSubdirOrShared(sub string) string {
	dir, _, ok := strings.Cut(sub, "/")
	if !ok || dir == "" {
		return "shared"
	}
	return strings.ToLower(dir)
}

type parsedForm struct {
	method        string
	action        string
	rawAction     string
	aspController string
	aspAction     string
	hasActionAttr bool
	line          int
	body          string
}

// indexFormStart finds the next case-insensitive "<form" followed by whitespace or '>' starting at from.
func indexFormStart(text string, from int) int {
	for from < len(text) {
		rel := strings.IndexByte(text[from:], '<')
		if rel < 0 {
			return -1
		}
		i := from + rel
		if i+5 < len(text) && strings.EqualFold(text[i+1:i+5], "form") {
			c := text[i+5]
			if c == '>' || c == ' ' || c == '\t' || c == '\n' || c == '\r' {
				return i
			}
		}
		from = i + 1
	}
	return -1
}

// indexFormClose finds the next case-insensitive "</form...>" in s, returning its [start, end) offsets.
func indexFormClose(s string) (int, int, bool) {
	for pos := 0; pos < len(s); {
		rel := strings.IndexByte(s[pos:], '<')
		if rel < 0 {
			return 0, 0, false
		}
		i := pos + rel
		if i+6 < len(s) && s[i+1] == '/' && strings.EqualFold(s[i+2:i+6], "form") {
			j := i + 6
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
				j++
			}
			if j < len(s) && s[j] == '>' {
				return i, j + 1, true
			}
		}
		pos = i + 1
	}
	return 0, 0, false
}

// findFormOpenTag scans from offset for the next <form ...> opening tag, skipping quoted strings and template blocks so '->' inside Blade attributes does not close the tag early.
func findFormOpenTag(text string, from int, budget *int) (start, openEnd int, attrs string, ok bool) {
	for from < len(text) {
		start = indexFormStart(text, from)
		if start < 0 {
			return 0, 0, "", false
		}
		i := start + len("<form")
		limit := start + maxFormTagBytes
		if limit > len(text) {
			limit = len(text)
		}
		closed := false
		for i < limit {
			switch {
			case strings.HasPrefix(text[i:], "{{"):
				end := strings.Index(text[i+2:limit], "}}")
				if end < 0 {
					i = limit
					continue
				}
				i += 2 + end + 2
			case strings.HasPrefix(text[i:], "{!!"):
				end := strings.Index(text[i+3:limit], "!!}")
				if end < 0 {
					i = limit
					continue
				}
				i += 3 + end + 3
			case strings.HasPrefix(text[i:], "{%"):
				end := strings.Index(text[i+2:limit], "%}")
				if end < 0 {
					i = limit
					continue
				}
				i += 2 + end + 2
			case text[i] == '"' || text[i] == '\'':
				q := text[i]
				i++
				for i < limit {
					if end := skipTemplateBlock(text, i, limit); end > i {
						i = end
						continue
					}
					if text[i] == q {
						i++
						break
					}
					i++
				}
			case text[i] == '>':
				openEnd = i + 1
				attrs = text[start+len("<form") : i]
				closed = true
				i = limit
			default:
				i++
			}
		}
		if closed {
			return start, openEnd, attrs, true
		}
		if budget != nil && *budget > 0 {
			*budget -= limit - start
			from = start + len("<form")
		} else {
			from = limit
		}
	}
	return 0, 0, "", false
}

// skipTemplateBlock skips a {{ ... }}, {!! ... !!} or {% ... %} block starting at i within limit.
func skipTemplateBlock(s string, i, limit int) int {
	switch {
	case strings.HasPrefix(s[i:], "{{"):
		if end := strings.Index(s[i+2:limit], "}}"); end >= 0 {
			return i + 2 + end + 2
		}
		return limit
	case strings.HasPrefix(s[i:], "{!!"):
		if end := strings.Index(s[i+3:limit], "!!}"); end >= 0 {
			return i + 3 + end + 3
		}
		return limit
	case strings.HasPrefix(s[i:], "{%"):
		if end := strings.Index(s[i+2:limit], "%}"); end >= 0 {
			return i + 2 + end + 2
		}
		return limit
	}
	return i
}

// parseTemplateForms extracts all <form> elements from text with a linear scan and a per-form body cap.
func parseTemplateForms(text string) []parsedForm {
	var forms []parsedForm
	pos, line, linePos := 0, 1, 0
	budget := maxFormScanBudget
	for pos < len(text) {
		start, openEnd, attrs, ok := findFormOpenTag(text, pos, &budget)
		if !ok {
			break
		}
		line += strings.Count(text[linePos:start], "\n")
		linePos = start
		bodyLimit := openEnd + maxFormBytes
		if bodyLimit > len(text) {
			bodyLimit = len(text)
		}
		body := text[openEnd:bodyLimit]
		nextPos := bodyLimit
		cs, ce, hasClose := indexFormClose(body)
		nextForm := indexFormStart(body, 0)
		if nextForm >= 0 && (!hasClose || nextForm < cs) {
			body = body[:nextForm]
			nextPos = openEnd + nextForm
		} else if hasClose {
			body = body[:cs]
			nextPos = openEnd + ce
		}
		attrMap := parseTagAttrs(attrs)
		method := strings.ToUpper(strings.TrimSpace(attrMap["method"]))
		if method == "" {
			method = "GET"
		} else if !isASCIIAlpha(method) {
			method = "?"
		}
		if ov := formMethodOverride(body); ov != "" {
			method = ov
		}
		rawAct := strings.TrimSpace(attrMap["action"])
		action := normalizeFormAction(attrMap)
		forms = append(forms, parsedForm{
			method:        method,
			action:        action,
			rawAction:     rawAct,
			aspController: strings.TrimSpace(attrMap["asp-controller"]),
			aspAction:     strings.TrimSpace(attrMap["asp-action"]),
			hasActionAttr: rawAct != "",
			line:          line,
			body:          body,
		})
		pos = nextPos
	}
	return forms
}

// parseTagAttrs parses HTML attributes into a lowercase-keyed map, treating {{ }}, {!! !!} and {% %} as opaque inside quoted values.
func parseTagAttrs(raw string) map[string]string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	attrs := map[string]string{}
	n := len(raw)
	for i := 0; i < n; {
		for i < n && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r' || raw[i] == '/') {
			i++
		}
		if i >= n {
			break
		}
		ks := i
		for i < n && raw[i] != '=' && raw[i] != ' ' && raw[i] != '\t' && raw[i] != '\n' && raw[i] != '\r' && raw[i] != '/' {
			i++
		}
		key := strings.ToLower(raw[ks:i])
		for i < n && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r') {
			i++
		}
		if i >= n || raw[i] != '=' {
			continue
		}
		i++
		for i < n && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		var val string
		if raw[i] == '"' || raw[i] == '\'' {
			q := raw[i]
			i++
			vs := i
			for i < n {
				if end := skipTemplateBlock(raw, i, n); end > i {
					i = end
					continue
				}
				if raw[i] == q {
					val = raw[vs:i]
					i++
					break
				}
				i++
			}
		} else {
			vs := i
			for i < n && raw[i] != ' ' && raw[i] != '\t' && raw[i] != '\n' && raw[i] != '\r' {
				i++
			}
			val = raw[vs:i]
		}
		if key != "" {
			attrs[key] = val
		}
	}
	return attrs
}

// formMethodOverride checks for Blade @method('PUT') or hidden _method inputs inside a form body, ignoring template comments.
func formMethodOverride(body string) string {
	if body == "" {
		return ""
	}
	clean := stripTemplateComments(body)
	if m := bladeMethodRe.FindStringSubmatch(clean); m != nil {
		return strings.ToUpper(m[1])
	}
	for _, m := range formFieldTagRe.FindAllStringSubmatch(clean, -1) {
		if !strings.EqualFold(m[1], "input") {
			continue
		}
		attrs := parseTagAttrs(m[2])
		if strings.EqualFold(attrs["type"], "hidden") && attrs["name"] == "_method" {
			if val := strings.ToUpper(strings.TrimSpace(attrs["value"])); isASCIIAlpha(val) {
				return val
			}
		}
	}
	return ""
}

// stripTemplateComments removes HTML (<!-- -->), Blade ({{-- --}}), Django ({# #}) and Razor (@* *@) comments.
func stripTemplateComments(s string) string {
	if !strings.Contains(s, "<!--") && !strings.Contains(s, "{{--") && !strings.Contains(s, "{#") && !strings.Contains(s, "@*") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		var closeSeq string
		var startLen int
		switch {
		case strings.HasPrefix(s[i:], "<!--"):
			startLen, closeSeq = 4, "-->"
		case strings.HasPrefix(s[i:], "{{--"):
			startLen, closeSeq = 4, "--}}"
		case strings.HasPrefix(s[i:], "{#"):
			startLen, closeSeq = 2, "#}"
		case strings.HasPrefix(s[i:], "@*"):
			startLen, closeSeq = 2, "*@"
		}
		if startLen > 0 {
			if end := strings.Index(s[i+startLen:], closeSeq); end >= 0 {
				i += startLen + end + len(closeSeq)
				continue
			}
			break
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// isASCIIAlpha reports whether s is non-empty and consists only of uppercase ASCII letters.
func isASCIIAlpha(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

// cutUTF8 truncates s to at most max bytes without splitting a UTF-8 rune.
func cutUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

// normalizeFormAction returns the normalized form action, or "-" when missing.
func normalizeFormAction(attrs map[string]string) string {
	raw := strings.TrimSpace(attrs["action"])
	if raw == "" {
		raw = strings.TrimSpace(attrs["asp-action"])
	}
	if raw == "" {
		return "-"
	}
	if m := bladeURLRe.FindStringSubmatch(raw); m != nil {
		raw = m[1]
	}
	raw = strings.Join(strings.Fields(raw), " ")
	if len(raw) > maxActionBytes {
		raw = cutUTF8(raw, maxActionBytes)
	}
	return raw
}

// formNamedRouteKey extracts the named route lookup key from a Blade route(), Django {% url %}, or Razor asp-action form.
func formNamedRouteKey(fm parsedForm, rel string) string {
	if fm.hasActionAttr {
		if m := bladeRouteRe.FindStringSubmatch(fm.rawAction); m != nil {
			return m[1]
		}
		if m := djangoURLRe.FindStringSubmatch(fm.rawAction); m != nil {
			return m[1]
		}
		return ""
	}
	if fm.aspAction != "" {
		ctrl := fm.aspController
		if ctrl == "" && strings.HasPrefix(rel, "Views/") {
			if dir, _, ok := strings.Cut(strings.TrimPrefix(rel, "Views/"), "/"); ok && dir != "" {
				ctrl = dir
			}
		}
		if ctrl != "" {
			return strings.TrimSuffix(ctrl, "Controller") + "." + fm.aspAction
		}
	}
	return ""
}

// backendNamedRoutes detects the backend under base and indexes its named routes by lowercase name.
func backendNamedRoutes(base string) map[string]string {
	bName, _ := resolve(base, "", "laravel-modules", "laravel-std", "express", "nest", "django", "fastapi", "aspnet", "spring")
	var back Backend
	switch bName {
	case "laravel-modules":
		back = laravelModules{}
	case "laravel-std":
		back = laravelStd{}
	case "django":
		back = djangoBack{}
	case "aspnet":
		back = aspnetBack{}
	default:
		return nil
	}
	exts := back.Exts()
	files, _, err := fsx.WalkFiles(base, func(n string) bool {
		for _, ext := range exts {
			if strings.HasSuffix(n, ext) {
				return true
			}
		}
		return false
	})
	if err != nil {
		return nil
	}
	slices.Sort(files)
	out := map[string]string{}
	for _, r := range back.Routes(files, fsx.Lines{}) {
		if r.name != "" {
			key := strings.ToLower(r.name)
			mKey := strings.ToLower(r.method) + " " + key
			if _, exists := out[mKey]; !exists {
				out[mKey] = r.uri
			}
			if _, exists := out[key]; !exists {
				out[key] = r.uri
			}
		}
	}
	return out
}

// templateFormFields reads the input/select/textarea field names of the <form> at file:line.
func templateFormFields(file string, line int) ([]sent, []string) {
	return templateFormFieldsIn(nil, file, line)
}

// templateFormFieldsIn reads the form fields at file:line, reusing parsed forms cached per file when cache is non-nil.
func templateFormFieldsIn(cache map[string][]parsedForm, file string, line int) ([]sent, []string) {
	forms, cached := cache[file]
	if !cached {
		text, ok := readTemplateFile(file)
		if !ok {
			return nil, []string{"the file could not be read"}
		}
		forms = parseTemplateForms(text)
		if cache != nil {
			cache[file] = forms
		}
	}
	for _, fm := range forms {
		if fm.line != line {
			continue
		}
		seen := map[string]bool{}
		var fields []sent
		for _, m := range formFieldTagRe.FindAllStringSubmatch(fm.body, -1) {
			tag := strings.ToLower(m[1])
			attrs := parseTagAttrs(m[2])
			name := strings.TrimSpace(attrs["name"])
			if tag == "input" {
				t := strings.ToLower(strings.TrimSpace(attrs["type"]))
				if (t == "submit" || t == "button") && name == "" {
					continue
				}
			}
			if name == "" {
				name = strings.TrimSpace(attrs["asp-for"])
			}
			if name == "" || ignoredFormName[name] || seen[name] {
				continue
			}
			seen[name] = true
			fields = append(fields, sent{name: name})
		}
		return fields, nil
	}
	return nil, []string{"no form on that line"}
}
