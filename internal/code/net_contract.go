package code

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

var (
	csFromBodyRe   = regexp.MustCompile(`\[FromBody\]\s*([A-Za-z_]\w*)\b`)
	csParamRe      = regexp.MustCompile(`(?:^|\s)([A-Za-z_]\w*\??)\s+[A-Za-z_]\w*(?:\s*=.*)?$`)
	csClassDeclRe  = regexp.MustCompile(`\bclass\s+([A-Za-z_]\w*)(?:\s*:\s*([A-Za-z_]\w*))?`)
	csRecordDeclRe = regexp.MustCompile(`\brecord\s+(?:class\s+|struct\s+)?([A-Za-z_]\w*)\s*\(`)
	csPropRe       = regexp.MustCompile(`\bpublic\s+(?:(required)\s+)?(?:virtual\s+|override\s+)?([A-Za-z_][\w<>,.\s]*\??)\s+([A-Za-z_]\w*)\s*\{`)
	csRequiredRe   = regexp.MustCompile(`\[Required\b`)
	spReqBodyRe    = regexp.MustCompile(`@RequestBody\b(?:\s*\([^)]*\))?\s+(?:@[A-Za-z_]\w*(?:\s*\([^)]*\))?\s+)*([A-Za-z_]\w*)\b`)
	spClassDeclRe  = regexp.MustCompile(`\bclass\s+([A-Za-z_]\w*)(?:\s+extends\s+([A-Za-z_]\w*))?`)
	spRecordDeclRe = regexp.MustCompile(`\brecord\s+([A-Za-z_]\w*)\s*\(`)
	spFieldRe      = regexp.MustCompile(`^\s*(?:(?:public|private|protected)\s+)?(?:final\s+)?([A-Za-z_][\w<>,.\s]*)\s+([A-Za-z_]\w*)\s*(?:=[^;]*)?;`)
	spNotNullRe    = regexp.MustCompile(`@(?:NotNull|NotBlank|NotEmpty)\b`)
	csBuiltins     = map[string]bool{"int": true, "long": true, "short": true, "byte": true, "bool": true, "string": true, "decimal": true, "double": true, "float": true, "Guid": true, "DateTime": true, "CancellationToken": true, "HttpContext": true, "IFormFile": true}
)

func methodParamsAtLine(clean string, ln int) (string, bool) {
	lines := strings.Split(clean, "\n")
	if ln < 1 || ln > len(lines) {
		return "", false
	}
	var sig strings.Builder
	for i := ln - 1; i < len(lines) && i < ln+10; i++ {
		sig.WriteString(lines[i])
		sig.WriteByte('\n')
		if strings.Contains(lines[i], ")") {
			break
		}
	}
	s := sig.String()
	open := strings.IndexByte(s, '(')
	if open < 0 {
		return "", false
	}
	params, _, ok := parenBlock(s, open)
	return params, ok
}

func findBraceBlock(clean string, start int) (string, int) {
	open := strings.IndexByte(clean[start:], '{')
	if open < 0 {
		return "", 0
	}
	open += start
	depth := 0
	for i := open; i < len(clean); i++ {
		switch clean[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return clean[open+1 : i], strings.Count(clean[:open], "\n") + 1
			}
		}
	}
	return "", 0
}

func findNetType(root string, exts []string, name string, isCS bool) (file, base, body string, startLine int, isRecord, ok bool) {
	files, _, err := fsx.SourceFiles(root, exts)
	if err != nil {
		return
	}
	eachNetFile(root, files, func(f, clean string) bool {
		recRe, clsRe := spRecordDeclRe, spClassDeclRe
		if isCS {
			recRe, clsRe = csRecordDeclRe, csClassDeclRe
		}
		for _, m := range recRe.FindAllStringSubmatchIndex(clean, -1) {
			if clean[m[2]:m[3]] == name {
				if params, _, found := parenBlock(clean, m[1]-1); found {
					file, body, startLine, isRecord, ok = f, params, strings.Count(clean[:m[0]], "\n")+1, true, true
					return false
				}
			}
		}
		for _, m := range clsRe.FindAllStringSubmatchIndex(clean, -1) {
			if clean[m[2]:m[3]] == name {
				if blk, ln := findBraceBlock(clean, m[1]); ln > 0 {
					b := ""
					if m[4] >= 0 {
						b = clean[m[4]:m[5]]
					}
					file, base, body, startLine, ok = f, b, blk, ln, true
					return false
				}
			}
		}
		return true
	})
	return
}

func (aspnetBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	raw, ok := readNodeFile(file)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "route file could not be read", nil
	}
	clean := stripNetCommentsAndText(raw)
	ln := 0
	fmt.Sscanf(lnStr, "%d", &ln)
	params, ok := methodParamsAtLine(clean, ln)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "no [FromBody] DTO parameter in the handler", nil
	}
	dtoName := ""
	if m := csFromBodyRe.FindStringSubmatch(params); m != nil {
		dtoName = m[1]
	} else if strings.Contains(clean, "[ApiController]") {
		var cands []string
		for _, p := range splitTopLevel(params) {
			p = strings.TrimSpace(p)
			if strings.Contains(p, "[FromQuery") || strings.Contains(p, "[FromRoute") || strings.Contains(p, "[FromHeader") || strings.Contains(p, "[FromServices") {
				continue
			}
			if pm := csParamRe.FindStringSubmatch(p); pm != nil {
				typ := strings.TrimSuffix(pm[1], "?")
				if !csBuiltins[typ] {
					cands = append(cands, typ)
				}
			}
		}
		if len(cands) == 1 {
			dtoName = cands[0]
		}
	}
	if dtoName == "" {
		return ruleSet{literal: true}, handler, loc, "no [FromBody] DTO parameter in the handler", nil
	}
	tFile, base, body, startLn, isRec, found := findNetType(root, aspnetBack{}.Exts(), dtoName, true)
	if !found {
		return ruleSet{source: dtoName, file: "", literal: false}, handler, loc, "", nil
	}
	rs := ruleSet{source: dtoName, file: tFile, literal: true}
	seen := map[string]bool{}
	addCSBody := func(blk string, ln0 int, rec bool) {
		if rec {
			for _, p := range splitTopLevel(blk) {
				p = strings.TrimSpace(p)
				reqAttr := csRequiredRe.MatchString(p)
				hasDef := strings.Contains(p, "=")
				cleanP := strings.TrimSpace(strings.Split(p, "=")[0])
				toks := strings.Fields(cleanP)
				if len(toks) < 2 {
					continue
				}
				typ, name := toks[len(toks)-2], toks[len(toks)-1]
				if seen[name] {
					continue
				}
				seen[name] = true
				null := strings.HasSuffix(typ, "?")
				rs.rules = append(rs.rules, rule{name: name, required: reqAttr || (!null && !hasDef), nullable: null, line: ln0})
			}
			return
		}
		pendingReq := false
		for i, line := range strings.Split(blk, "\n") {
			if csRequiredRe.MatchString(line) {
				pendingReq = true
			}
			if pm := csPropRe.FindStringSubmatch(line); pm != nil {
				name, typ := pm[3], strings.TrimSpace(pm[2])
				if !seen[name] {
					seen[name] = true
					rs.rules = append(rs.rules, rule{
						name:     name,
						required: pendingReq || pm[1] == "required",
						nullable: strings.HasSuffix(typ, "?"),
						line:     ln0 + i,
					})
				}
				pendingReq = false
			} else if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "[") {
				pendingReq = false
			}
		}
	}
	if base != "" && base != "object" && base != "ControllerBase" {
		if _, _, pBody, pLn, pRec, ok := findNetType(root, aspnetBack{}.Exts(), base, true); ok {
			addCSBody(pBody, pLn, pRec)
		} else {
			rs.literal = false
		}
	}
	addCSBody(body, startLn, isRec)
	return rs, handler, loc, "", nil
}

func (springBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	raw, ok := readNodeFile(file)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "route file could not be read", nil
	}
	clean := stripNetCommentsAndText(raw)
	ln := 0
	fmt.Sscanf(lnStr, "%d", &ln)
	params, ok := methodParamsAtLine(clean, ln)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "no @RequestBody parameter in the handler", nil
	}
	m := spReqBodyRe.FindStringSubmatch(params)
	if m == nil {
		return ruleSet{literal: true}, handler, loc, "no @RequestBody parameter in the handler", nil
	}
	dtoName := m[1]
	tFile, base, body, startLn, isRec, found := findNetType(root, springBack{}.Exts(), dtoName, false)
	if !found {
		return ruleSet{source: dtoName, file: "", literal: false}, handler, loc, "", nil
	}
	rs := ruleSet{source: dtoName, file: tFile, literal: true}
	seen := map[string]bool{}
	addJavaBody := func(blk string, ln0 int, rec bool) {
		if rec {
			for _, p := range splitTopLevel(blk) {
				req := spNotNullRe.MatchString(p)
				toks := strings.Fields(p)
				if len(toks) < 2 {
					continue
				}
				name := toks[len(toks)-1]
				if seen[name] {
					continue
				}
				seen[name] = true
				rs.rules = append(rs.rules, rule{name: name, required: req, line: ln0})
			}
			return
		}
		pendingReq := false
		for i, line := range strings.Split(blk, "\n") {
			if spNotNullRe.MatchString(line) {
				pendingReq = true
			}
			t := strings.TrimSpace(line)
			if strings.Contains(t, "(") || strings.HasPrefix(t, "@") {
				continue
			}
			if fm := spFieldRe.FindStringSubmatch(line); fm != nil {
				name := fm[2]
				if !seen[name] {
					seen[name] = true
					rs.rules = append(rs.rules, rule{name: name, required: pendingReq, line: ln0 + i})
				}
				pendingReq = false
			} else if t != "" {
				pendingReq = false
			}
		}
	}
	if base != "" && base != "Object" {
		if _, _, pBody, pLn, pRec, ok := findNetType(root, springBack{}.Exts(), base, false); ok {
			addJavaBody(pBody, pLn, pRec)
		} else {
			rs.literal = false
		}
	}
	addJavaBody(body, startLn, isRec)
	return rs, handler, loc, "", nil
}
