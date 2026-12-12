package code

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

const (
	maxTemplateBytes = 1 << 20 // 1 MiB cap per template file
	maxFormBytes     = 64 << 10
	maxFormTagBytes  = 4 << 10
	maxActionBytes   = 80
)

var (
	formStartRe     = regexp.MustCompile(`(?i)<form(?:\s|>)`)
	formCloseRe     = regexp.MustCompile(`(?i)</form\s*>`)
	tplAttrRe       = regexp.MustCompile(`(?i)([a-zA-Z_:@][\w.:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	bladeMethodRe   = regexp.MustCompile(`(?i)@method\s*\(\s*['"]([a-zA-Z]+)['"]\s*\)`)
	bladeURLRe      = regexp.MustCompile(`^\{\{\s*url\(\s*['"]([^'"]+)['"]\s*\)\s*\}\}$`)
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
			m.calls = append(m.calls, fm.method+" "+fm.action+"  "+rel+":"+strconv.Itoa(fm.line))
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
	method string
	action string
	line   int
	body   string
}

// findFormOpenTag scans from offset for the next <form ...> opening tag, skipping quoted strings and template blocks so '->' inside Blade attributes does not close the tag early.
func findFormOpenTag(text string, from int) (start, openEnd int, attrs string, ok bool) {
	for from < len(text) {
		loc := formStartRe.FindStringIndex(text[from:])
		if loc == nil {
			return 0, 0, "", false
		}
		start = from + loc[0]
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
				end := strings.IndexByte(text[i+1:limit], q)
				if end < 0 {
					i = limit
					continue
				}
				i += 1 + end + 1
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
		from = start + len("<form")
	}
	return 0, 0, "", false
}

// parseTemplateForms extracts all <form> elements from text with a linear scan and a per-form body cap.
func parseTemplateForms(text string) []parsedForm {
	var forms []parsedForm
	pos := 0
	for pos < len(text) {
		start, openEnd, attrs, ok := findFormOpenTag(text, pos)
		if !ok {
			break
		}
		bodyLimit := openEnd + maxFormBytes
		if bodyLimit > len(text) {
			bodyLimit = len(text)
		}
		body := text[openEnd:bodyLimit]
		nextPos := bodyLimit
		if closeLoc := formCloseRe.FindStringIndex(body); closeLoc != nil {
			body = body[:closeLoc[0]]
			nextPos = openEnd + closeLoc[1]
		}
		attrMap := parseTagAttrs(attrs)
		method := strings.ToUpper(strings.TrimSpace(attrMap["method"]))
		if method == "" {
			method = "GET"
		}
		if ov := formMethodOverride(body); ov != "" {
			method = ov
		}
		action := normalizeFormAction(attrMap)
		forms = append(forms, parsedForm{
			method: method,
			action: action,
			line:   lineAt(text, start),
			body:   body,
		})
		pos = nextPos
	}
	return forms
}

// parseTagAttrs parses HTML attributes into a lowercase-keyed map.
func parseTagAttrs(raw string) map[string]string {
	attrs := map[string]string{}
	for _, m := range tplAttrRe.FindAllStringSubmatch(raw, -1) {
		key := strings.ToLower(m[1])
		val := m[2]
		if val == "" && m[3] != "" {
			val = m[3]
		}
		if val == "" && m[4] != "" {
			val = m[4]
		}
		attrs[key] = val
	}
	return attrs
}

// formMethodOverride checks for Blade @method('PUT') or hidden _method inputs inside a form body.
func formMethodOverride(body string) string {
	if m := bladeMethodRe.FindStringSubmatch(body); m != nil {
		return strings.ToUpper(m[1])
	}
	for _, m := range formFieldTagRe.FindAllStringSubmatch(body, -1) {
		if !strings.EqualFold(m[1], "input") {
			continue
		}
		attrs := parseTagAttrs(m[2])
		if strings.EqualFold(attrs["type"], "hidden") && attrs["name"] == "_method" && strings.TrimSpace(attrs["value"]) != "" {
			return strings.ToUpper(strings.TrimSpace(attrs["value"]))
		}
	}
	return ""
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
	if len(raw) > maxActionBytes {
		raw = raw[:maxActionBytes]
	}
	return raw
}

// templateFormFields reads the input/select/textarea field names of the <form> at file:line.
func templateFormFields(file string, line int) ([]sent, []string) {
	text, ok := readTemplateFile(file)
	if !ok {
		return nil, []string{"the file could not be read"}
	}
	for _, fm := range parseTemplateForms(text) {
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
