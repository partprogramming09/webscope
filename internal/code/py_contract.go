package code

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	drfSerClassRe  = regexp.MustCompile(`\bserializer_class\s*=\s*([A-Za-z_]\w*)`)
	drfSerCallRe   = regexp.MustCompile(`\b([A-Z]\w*Serializer)\s*\(\s*(?:data\s*=\s*)?request\.data\b`)
	drfFieldDeclRe = regexp.MustCompile(`^\s*([a-zA-Z_]\w*)\s*=\s*serializers\.[A-Za-z_]\w*\s*\((.*)$`)
	drfMetaAllRe   = regexp.MustCompile(`\bfields\s*=\s*['"]__all__['"]`)
	drfMetaListRe  = regexp.MustCompile(`\bfields\s*=\s*[\[\(]([^\]\)]*)[\]\)]`)
	pyParamTypeRe  = regexp.MustCompile(`([a-zA-Z_]\w*)\s*:\s*([A-Z]\w*)`)
	pyFieldAnnRe   = regexp.MustCompile(`^\s*([a-zA-Z_]\w*)\s*:\s*([^=#\n]+?)(?:\s*=\s*([^#\n]+))?\s*(?:#.*)?$`)
)

func pyFindClass(realRoot, file, text, name string) (string, string, string, []string, bool) {
	if bases, body, ok := pyClassBody(text, name); ok {
		return file, text, bases, body, true
	}
	if target := pyImports(realRoot, file, text)[name]; target != "" {
		if src, ok := readNodeFile(target); ok {
			if bases, body, ok := pyClassBody(src, name); ok {
				return target, src, bases, body, true
			}
		}
	}
	return "", "", "", nil, false
}

func pyClassStartLine(text, name string) int {
	for i, line := range strings.Split(text, "\n") {
		if m := pyClassRe.FindStringSubmatch(line); m != nil && m[2] == name {
			return i + 1
		}
	}
	return 1
}

func (djangoBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	text, ok := readNodeFile(file)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "route file could not be read", nil
	}
	// Handler may be "views.create_order", "OrderDetailView.get", or "OrderViewSet".
	sym := handler
	if cls, meth, ok := strings.Cut(handler, "."); ok && (meth == "get" || meth == "post" || meth == "put" || meth == "patch" || meth == "delete") {
		sym = cls
	}
	vFile, vText := pyResolveSymbolText(root, file, text, sym)
	short := pyShortName(sym)

	serName := ""
	if _, body, ok := pyClassBody(vText, short); ok {
		bodyStr := strings.Join(body, "\n")
		if m := drfSerClassRe.FindStringSubmatch(bodyStr); m != nil {
			serName = m[1]
		} else if m := drfSerCallRe.FindStringSubmatch(bodyStr); m != nil {
			serName = m[1]
		}
	} else {
		// Function view: scan its indented body.
		lines := strings.Split(vText, "\n")
		defRe := regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+` + regexp.QuoteMeta(short) + `\s*\(`)
		for i, line := range lines {
			dm := defRe.FindStringSubmatch(line)
			if dm == nil {
				continue
			}
			indent := len(dm[1])
			var fnBody []string
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if t != "" && !strings.HasPrefix(t, "#") && len(lines[j])-len(strings.TrimLeft(lines[j], " \t")) <= indent {
					break
				}
				fnBody = append(fnBody, lines[j])
			}
			if m := drfSerCallRe.FindStringSubmatch(strings.Join(fnBody, "\n")); m != nil {
				serName = m[1]
			}
			break
		}
	}
	if serName == "" {
		return ruleSet{literal: true}, handler, loc, "no DRF serializer found in the view", nil
	}
	sFile, sText, _, sBody, ok := pyFindClass(root, vFile, vText, serName)
	if !ok {
		return ruleSet{source: serName, file: "", literal: true}, handler, loc, "", nil
	}
	return parseDRFSerializer(serName, sFile, sText, sBody), handler, loc, "", nil
}

func parseDRFSerializer(name, file, text string, body []string) ruleSet {
	rs := ruleSet{source: name, file: file, literal: true}
	startLine := pyClassStartLine(text, name)
	declared := map[string]bool{}
	inMeta := false
	metaIndent := 0
	for i, line := range body {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		ind := len(line) - len(strings.TrimLeft(line, " \t"))
		if strings.HasPrefix(t, "class Meta") {
			inMeta, metaIndent = true, ind
			continue
		}
		if inMeta && ind <= metaIndent {
			inMeta = false
		}
		if inMeta {
			if drfMetaAllRe.MatchString(t) {
				rs.literal = false
			} else if m := drfMetaListRe.FindStringSubmatch(t); m != nil {
				for _, p := range strings.Split(m[1], ",") {
					if f, ok := pyUnquote(p); ok && f != "" && !declared[f] {
						declared[f] = true
						rs.rules = append(rs.rules, rule{name: f, required: false, nullable: false, line: startLine + i + 1})
						rs.literal = false
					}
				}
			}
			continue
		}
		if fm := drfFieldDeclRe.FindStringSubmatch(line); fm != nil {
			fName, args := fm[1], fm[2]
			if strings.Contains(args, "read_only=True") || strings.Contains(args, "read_only = True") {
				continue
			}
			req := !strings.Contains(args, "required=False") && !strings.Contains(args, "required = False") &&
				!strings.Contains(args, "default=") && !strings.Contains(args, "default =")
			null := strings.Contains(args, "allow_null=True") || strings.Contains(args, "allow_null = True")
			declared[fName] = true
			rs.rules = append(rs.rules, rule{name: fName, required: req, nullable: null, line: startLine + i + 1})
		}
	}
	return rs
}

func (fastapiBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	text, ok := readNodeFile(file)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "route file could not be read", nil
	}
	lines := strings.Split(text, "\n")
	ln := 0
	fmt.Sscanf(lnStr, "%d", &ln)
	if ln < 1 || ln > len(lines) {
		return ruleSet{literal: true}, handler, loc, "handler line not found", nil
	}
	// Collect function signature starting at/after the decorator line.
	var sig strings.Builder
	inDef := false
	for i := ln - 1; i < len(lines) && i < ln+15; i++ {
		if !inDef {
			if pyDefNameRe.MatchString(lines[i]) {
				inDef = true
			} else {
				continue
			}
		}
		sig.WriteString(lines[i])
		sig.WriteByte('\n')
		if strings.Contains(lines[i], "):") || strings.HasSuffix(strings.TrimSpace(lines[i]), ":") {
			break
		}
	}
	sigStr := sig.String()
	openIdx := strings.IndexByte(sigStr, '(')
	if openIdx < 0 {
		return ruleSet{literal: true}, handler, loc, "no Pydantic BaseModel parameter in the handler", nil
	}
	params, _, ok := parenBlock(sigStr, openIdx)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "no Pydantic BaseModel parameter in the handler", nil
	}
	skip := map[string]bool{"Request": true, "Response": true, "BackgroundTasks": true, "Depends": true, "WebSocket": true}
	var candidate string
	for _, p := range splitTopLevel(params) {
		if pm := pyParamTypeRe.FindStringSubmatch(p); pm != nil && !skip[pm[2]] {
			candidate = pm[2]
			break
		}
	}
	if candidate == "" {
		return ruleSet{literal: true}, handler, loc, "no Pydantic BaseModel parameter in the handler", nil
	}
	mFile, mText, bases, body, ok := pyFindClass(root, file, text, candidate)
	if !ok {
		return ruleSet{source: candidate, file: "", literal: true}, handler, loc, "", nil
	}
	return parsePydanticModel(root, candidate, mFile, mText, bases, body), handler, loc, "", nil
}

func parsePydanticModel(root, name, file, text, bases string, body []string) ruleSet {
	rs := ruleSet{source: name, file: file, literal: true}
	seen := map[string]bool{}
	addFields := func(srcText, clsName string, clsBody []string) {
		startLine := pyClassStartLine(srcText, clsName)
		for i, line := range clsBody {
			t := strings.TrimSpace(line)
			if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "def ") || strings.HasPrefix(t, "class ") || strings.HasPrefix(t, "@") {
				continue
			}
			fm := pyFieldAnnRe.FindStringSubmatch(line)
			if fm == nil || strings.HasPrefix(fm[1], "_") || seen[fm[1]] {
				continue
			}
			typ, defVal := strings.TrimSpace(fm[2]), strings.TrimSpace(fm[3])
			nullable := strings.Contains(typ, "Optional[") || strings.Contains(typ, "| None") || strings.Contains(typ, "None |")
			optional := nullable || defVal != ""
			seen[fm[1]] = true
			rs.rules = append(rs.rules, rule{name: fm[1], required: !optional, nullable: nullable, line: startLine + i + 1})
		}
	}
	// Follow one level of local BaseModel inheritance.
	for _, base := range strings.Split(bases, ",") {
		b := strings.TrimSpace(base)
		if b == "" || b == "BaseModel" || strings.HasSuffix(b, ".BaseModel") {
			continue
		}
		if _, pText, _, pBody, ok := pyFindClass(root, file, text, b); ok {
			addFields(pText, b, pBody)
		} else {
			rs.literal = false
		}
	}
	addFields(text, name, body)
	return rs
}
