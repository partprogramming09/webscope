package code

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

// ruleReader is implemented by non-Laravel exact backend adapters (express, nest) to read validation rules for contract.
type ruleReader interface {
	Rules(root string, r backRoute) (rs ruleSet, label, fileLoc, noneWhy string, err error)
}

var (
	nestBodyParamRe   = regexp.MustCompile(`@Body\([^)]*\)\s+\w+\s*:\s*([A-Z]\w*)`)
	tsClassRe         = regexp.MustCompile(`\bclass\s+(\w+)\b`)
	tsPropRe          = regexp.MustCompile(`^\s*(?:readonly\s+)?([A-Za-z_$][\w$]*)(\?)?\s*:\s*([^;=]+)`)
	expressValidateRe = regexp.MustCompile(`(?:^|[^.\w])validate\w*\(\s*([A-Za-z_$][\w$]*)`)
	zodParseRe        = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\.(?:safeParse|parse)\(\s*req\.body\b`)
	zodKeyRe          = regexp.MustCompile(`^\s*['"]?([A-Za-z_$][\w$]*)['"]?\s*:\s*(.*)$`)
	joiHintRe         = regexp.MustCompile(`\bJoi\.object\(|\.validate\(\s*req\.body\b`)
	evHintRe          = regexp.MustCompile(`\bvalidationResult\(\s*req\b|\bexpress-validator\b`)
)

// findImportedSymbol locates symbol in file or its direct imports within realRoot.
// found=false with importedOutside=true means an import existed but resolved outside realRoot.
func findImportedSymbol(realRoot, file, text, sym string) (targetFile, targetText string, found bool) {
	if regexp.MustCompile(`\b(?:class|const|let|var)\s+` + regexp.QuoteMeta(sym) + `\b`).MatchString(text) {
		return file, text, true
	}
	imps := nodeImports(realRoot, file, text)
	if f := imps[sym]; f != "" {
		if raw, err := os.ReadFile(f); err == nil {
			return f, string(raw), true
		}
	}
	return "", "", false
}

// braceBlock returns the substring inside the matching { ... } starting at openIdx, plus its 1-based starting line.
func braceBlock(text string, openIdx int) (body string, startLine int, ok bool) {
	if openIdx < 0 || openIdx >= len(text) || text[openIdx] != '{' {
		return "", 0, false
	}
	depth := 0
	for i := openIdx; i < len(text); i++ {
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[openIdx+1 : i], lineAt(text, openIdx), true
			}
		}
	}
	return "", 0, false
}

func (nestBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	raw, err := os.ReadFile(file)
	if err != nil {
		return ruleSet{}, handler, loc, "", err
	}
	text := string(raw)
	lines := strings.Split(text, "\n")
	ln := 0
	fmt.Sscanf(lnStr, "%d", &ln)
	if ln < 1 || ln > len(lines) {
		return ruleSet{literal: true}, handler, loc, "method line not found", nil
	}
	// Scan method signature (up to 8 lines after decorator) for @Body() dto: XDto.
	end := min(len(lines), ln+8)
	sig := strings.Join(lines[ln-1:end], "\n")
	m := nestBodyParamRe.FindStringSubmatch(sig)
	if m == nil {
		return ruleSet{literal: true}, handler, loc, "no @Body() DTO in the method", nil
	}
	dtoName := m[1]
	dtoFile, dtoText, ok := findImportedSymbol(root, file, text, dtoName)
	if !ok {
		return ruleSet{source: dtoName, file: "", literal: true}, handler, loc, "", nil
	}
	return parseNestDTO(dtoName, dtoFile, dtoText), handler, loc, "", nil
}

func parseNestDTO(name, file, text string) ruleSet {
	rs := ruleSet{source: name, file: file, literal: true}
	re := regexp.MustCompile(`\bclass\s+` + regexp.QuoteMeta(name) + `\b[^{]*\{`)
	loc := re.FindStringIndex(text)
	if loc == nil {
		return rs
	}
	body, startLine, ok := braceBlock(text, loc[1]-1)
	if !ok {
		return rs
	}
	optional := false
	depth := 0
	for i, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if depth == 0 {
			if strings.Contains(t, "@IsOptional(") {
				optional = true
			} else if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "@") {
				// keep decorator state across stacked decorators
			} else if pm := tsPropRe.FindStringSubmatch(line); pm != nil && !strings.HasPrefix(t, "constructor") {
				req := !optional && pm[2] == ""
				null := strings.Contains(pm[3], "null")
				rs.rules = append(rs.rules, rule{name: pm[1], required: req, nullable: null, line: startLine + i})
				optional = false
			} else {
				optional = false
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
	}
	return rs
}

func (expressBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	raw, err := os.ReadFile(file)
	if err != nil {
		return ruleSet{}, handler, loc, "", err
	}
	text := string(raw)
	lines := strings.Split(text, "\n")
	ln := 0
	fmt.Sscanf(lnStr, "%d", &ln)
	routeLine := ""
	if ln >= 1 && ln <= len(lines) {
		routeLine = lines[ln-1]
	}

	// 1) validate(XSchema) on the route line
	if m := expressValidateRe.FindStringSubmatch(routeLine); m != nil {
		return readZodSchema(root, file, text, m[1]), handler, loc, "", nil
	}
	// 2) XSchema.parse(req.body) / safeParse(req.body) in the route file or imported handler file
	searchFiles := []struct{ f, t string }{{file, text}}
	if obj, _, ok := strings.Cut(handler, "."); ok {
		if hf := nodeImports(root, file, text)[obj]; hf != "" {
			if hraw, err := os.ReadFile(hf); err == nil {
				searchFiles = append(searchFiles, struct{ f, t string }{hf, string(hraw)})
			}
		}
	} else if handler != "" && handler != "inline" {
		if hf := nodeImports(root, file, text)[handler]; hf != "" {
			if hraw, err := os.ReadFile(hf); err == nil {
				searchFiles = append(searchFiles, struct{ f, t string }{hf, string(hraw)})
			}
		}
	}
	for _, sf := range searchFiles {
		if m := zodParseRe.FindStringSubmatch(sf.t); m != nil {
			return readZodSchema(root, sf.f, sf.t, m[1]), handler, loc, "", nil
		}
	}
	for _, sf := range searchFiles {
		if joiHintRe.MatchString(sf.t) {
			return ruleSet{literal: true}, handler, loc, "Joi schema is not read (zod only)", nil
		}
		if evHintRe.MatchString(sf.t) {
			return ruleSet{literal: true}, handler, loc, "express-validator middleware is not read (zod only)", nil
		}
	}
	return ruleSet{literal: true}, handler, loc, "no zod schema found in the route or handler", nil
}

func readZodSchema(root, fromFile, fromText, schemaName string) ruleSet {
	sFile, sText, ok := findImportedSymbol(root, fromFile, fromText, schemaName)
	if !ok {
		return ruleSet{source: schemaName, file: "", literal: true}
	}
	rs := ruleSet{source: schemaName, file: sFile, literal: true}
	declRe := regexp.MustCompile(`\b(?:const|let|var)\s+` + regexp.QuoteMeta(schemaName) + `\s*=\s*([^\n;]+)`)
	dm := declRe.FindStringSubmatchIndex(sText)
	if dm == nil {
		rs.literal = false
		return rs
	}
	after := sText[dm[0]:]
	zObjRe := regexp.MustCompile(`z\.object\(\s*\{`)
	zl := zObjRe.FindStringIndex(after)
	if zl == nil || zl[0] > 80 {
		rs.literal = false
		return rs
	}
	body, startLine, ok := braceBlock(sText, dm[0]+zl[1]-1)
	if !ok {
		rs.literal = false
		return rs
	}
	// Check if .extend( / .merge( follows or spread ... is inside.
	endIdx := dm[0] + zl[1] + len(body) + 1
	tail := ""
	if endIdx < len(sText) {
		tail = sText[endIdx:min(len(sText), endIdx+60)]
	}
	if strings.Contains(body, "...") || strings.Contains(tail, ".extend(") || strings.Contains(tail, ".merge(") {
		rs.literal = false
	}
	depth := 0
	for i, line := range strings.Split(body, "\n") {
		if depth == 0 {
			if km := zodKeyRe.FindStringSubmatch(line); km != nil {
				expr := km[2]
				opt := strings.Contains(expr, ".optional()") || strings.Contains(expr, ".nullish()")
				null := strings.Contains(expr, ".nullable()") || strings.Contains(expr, ".nullish()")
				rs.rules = append(rs.rules, rule{name: km[1], required: !opt, nullable: null, line: startLine + i})
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
	}
	return rs
}
