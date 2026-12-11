package code

import (
	"fmt"
	"regexp"
	"strings"
)

// ruleReader is implemented by non-Laravel exact backend adapters (express, nest) to read validation rules for contract.
type ruleReader interface {
	Rules(root string, r backRoute) (rs ruleSet, label, fileLoc, noneWhy string, err error)
}

var (
	nestBodyDecRe     = regexp.MustCompile(`@Body\(`)
	nestBodyTypeRe    = regexp.MustCompile(`^\s*[A-Za-z_$][\w$]*\s*:\s*([A-Z]\w*)`)
	tsPropRe          = regexp.MustCompile(`^\s*(?:readonly\s+)?([A-Za-z_$][\w$]*)(\?)?\s*:\s*([^;=]+)`)
	tsInlineDecRe     = regexp.MustCompile(`^@[A-Za-z_$][\w$]*`)
	expressValidateRe = regexp.MustCompile(`(?:^|[^.\w])validate\w*\(\s*([A-Za-z_$][\w$]*)`)
	zodParseRe        = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\.(?:safeParse|parse)\(\s*req\.body\b`)
	zodKeyRe          = regexp.MustCompile(`^\s*['"]?([A-Za-z_$][\w$]*)['"]?\s*:\s*(.*)$`)
	joiHintRe         = regexp.MustCompile(`\bJoi\.object\(|\.validate\(\s*req\.body\b`)
	evHintRe          = regexp.MustCompile(`\bvalidationResult\(\s*req\b|\bexpress-validator\b`)
)

// findImportedSymbol locates symbol in file or its direct imports within realRoot.
func findImportedSymbol(realRoot, file, text, sym string) (targetFile, targetText string, found bool) {
	if regexp.MustCompile(`\b(?:class|const|let|var)\s+` + regexp.QuoteMeta(sym) + `\b`).MatchString(text) {
		return file, text, true
	}
	imps := nodeImports(realRoot, file, text)
	if f := imps[sym]; f != "" {
		if src, ok := readNodeFile(f); ok {
			return f, src, true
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

// nestMethodSignature returns the text from the route decorator line up to (not including) the method's opening '{'.
func nestMethodSignature(lines []string, startIdx int) string {
	var b strings.Builder
	seenMethod := false
	for i := startIdx; i < len(lines) && i < startIdx+15; i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if i > startIdx && seenMethod && strings.HasPrefix(trimmed, "@") {
			break
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "@") && !strings.HasPrefix(trimmed, "//") {
			seenMethod = true
		}
		if seenMethod {
			if idx := strings.IndexByte(line, '{'); idx >= 0 {
				b.WriteString(line[:idx])
				break
			}
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// extractNestBodyDTO finds the DTO class name after @Body(...) in a method signature, handling nested parens.
func extractNestBodyDTO(sig string) string {
	for _, loc := range nestBodyDecRe.FindAllStringIndex(sig, -1) {
		_, endIdx, ok := parenBlock(sig, loc[1]-1)
		if !ok {
			continue
		}
		if tm := nestBodyTypeRe.FindStringSubmatch(sig[endIdx:]); tm != nil {
			return tm[1]
		}
	}
	return ""
}

func (nestBack) Rules(root string, r backRoute) (ruleSet, string, string, string, error) {
	file, lnStr, handler := splitNodeAction(r.action)
	loc := file + ":" + lnStr
	text, ok := readNodeFile(file)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "controller file could not be read", nil
	}
	lines := strings.Split(text, "\n")
	ln := 0
	fmt.Sscanf(lnStr, "%d", &ln)
	if ln < 1 || ln > len(lines) {
		return ruleSet{literal: true}, handler, loc, "method line not found", nil
	}
	sig := nestMethodSignature(lines, ln-1)
	dtoName := extractNestBodyDTO(sig)
	if dtoName == "" {
		return ruleSet{literal: true}, handler, loc, "no @Body() DTO in the method", nil
	}
	dtoFile, dtoText, ok := findImportedSymbol(root, file, text, dtoName)
	if !ok {
		return ruleSet{source: dtoName, file: "", literal: true}, handler, loc, "", nil
	}
	return parseNestDTO(dtoName, dtoFile, dtoText), handler, loc, "", nil
}

// peelInlineDecorators strips leading @Decorator(...) tokens from a DTO property line and reports if @IsOptional was seen.
func peelInlineDecorators(line string) (rest string, hasOptional bool) {
	s := strings.TrimSpace(line)
	for strings.HasPrefix(s, "@") {
		m := tsInlineDecRe.FindStringIndex(s)
		if m == nil {
			break
		}
		if s[m[0]:m[1]] == "@IsOptional" {
			hasOptional = true
		}
		s = strings.TrimSpace(s[m[1]:])
		if strings.HasPrefix(s, "(") {
			if _, endIdx, ok := parenBlock(s, 0); ok {
				s = strings.TrimSpace(s[endIdx:])
			} else {
				break
			}
		}
	}
	return s, hasOptional
}

func parseNestDTO(name, file, text string) ruleSet {
	rs := ruleSet{source: name, file: file, literal: true}
	re := regexp.MustCompile(`\bclass\s+` + regexp.QuoteMeta(name) + `\b([^{]*)\{`)
	loc := re.FindStringSubmatchIndex(text)
	if loc == nil {
		return rs
	}
	header := text[loc[2]:loc[3]]
	if strings.Contains(header, "extends") {
		rs.literal = false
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
			rest, inlineOpt := peelInlineDecorators(t)
			if inlineOpt {
				optional = true
			}
			if rest == "" || strings.HasPrefix(rest, "//") {
				// keep decorator state across stacked decorators and blank/comment lines
			} else if pm := tsPropRe.FindStringSubmatch(rest); pm != nil && !strings.HasPrefix(rest, "constructor") {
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
	text, ok := readNodeFile(file)
	if !ok {
		return ruleSet{literal: true}, handler, loc, "route file could not be read", nil
	}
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
			if hsrc, ok := readNodeFile(hf); ok {
				searchFiles = append(searchFiles, struct{ f, t string }{hf, hsrc})
			}
		}
	} else if handler != "" && handler != "inline" {
		if hf := nodeImports(root, file, text)[handler]; hf != "" {
			if hsrc, ok := readNodeFile(hf); ok {
				searchFiles = append(searchFiles, struct{ f, t string }{hf, hsrc})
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

// stripNestedBlocks replaces the contents of (...) and {...} with empty () / {} so chained method checks only see top-level calls.
func stripNestedBlocks(expr string) string {
	var b strings.Builder
	depth := 0
	var quote byte
	for i := 0; i < len(expr); i++ {
		ch := expr[i]
		if quote != 0 {
			if ch == '\\' && i+1 < len(expr) {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(', '{':
			if depth == 0 {
				b.WriteByte(ch)
			}
			depth++
		case ')', '}':
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				b.WriteByte(ch)
			}
		default:
			if depth == 0 {
				b.WriteByte(ch)
			}
		}
	}
	return b.String()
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
	// Check if .extend( / .merge( / .partial() follows or spread ... is inside.
	endIdx := dm[0] + zl[1] + len(body) + 1
	tail := ""
	if endIdx < len(sText) {
		tail = sText[endIdx:min(len(sText), endIdx+60)]
	}
	if strings.Contains(body, "...") || strings.Contains(tail, ".extend(") || strings.Contains(tail, ".merge(") {
		rs.literal = false
	}
	isPartial := strings.Contains(tail, ".partial(")
	offset := 0
	for _, entry := range splitTopLevel(body) {
		if idx := strings.Index(body[offset:], entry); idx >= 0 {
			offset += idx
		}
		line := startLine + strings.Count(body[:offset], "\n")
		offset += len(entry)
		trimmed := strings.TrimSpace(entry)
		if km := zodKeyRe.FindStringSubmatch(trimmed); km != nil {
			topExpr := stripNestedBlocks(km[2])
			opt := isPartial || strings.Contains(topExpr, ".optional()") || strings.Contains(topExpr, ".nullish()") || strings.Contains(topExpr, ".default()")
			null := strings.Contains(topExpr, ".nullable()") || strings.Contains(topExpr, ".nullish()")
			rs.rules = append(rs.rules, rule{name: km[1], required: !opt, nullable: null, line: line})
		}
	}
	return rs
}
