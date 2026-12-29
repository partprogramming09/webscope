package code

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
	"github.com/partprogramming09/webscope/internal/input"
)

var (
	legacyMention = regexp.MustCompile(`(?i)['"]([A-Za-z0-9_./-]+\.(?:php|aspx|asp|jsp|cfm))\b`)
	sqlTable      = regexp.MustCompile("(?i)\\b(delete\\s+from|insert\\s+(?:ignore\\s+)?into|replace\\s+into|update|from|join)\\s+(?:`?[a-z_][a-z0-9_]*`?\\.)?`?([a-z_][a-z0-9_]*)")
	onDuplicate   = regexp.MustCompile(`(?i)on\s+duplicate\s+key\s+update`)
	newTable      = regexp.MustCompile(`-> table (\w+)`)
	notTables     = map[string]bool{"select": true, "set": true, "dual": true, "where": true, "values": true, "as": true, "table": true, "information_schema": true, "lateral": true}
)

// legacySide is a PHP file of the legacy with the pages that call it and the tables its SQL names.
type legacySide struct {
	rel     string
	callers []string
	writes  []string
	reads   []string
	columns map[string][]string
	ops     map[string]opSet
	rejects []string
}

// legacyDir is path inside WEBSCOPE_LEGACY, resolved: it must stay under the real root, so a link or a ../ cannot lead out of it.
func (c *Tool) legacyDir(path string) (real, dir string, err error) {
	if c.Legacy == "" {
		return "", "", errors.New("WEBSCOPE_LEGACY is not set, set it to the folder of the legacy PHP (the one that holds the module folders)")
	}
	p := filepath.ToSlash(filepath.Clean(path))
	if path == "" || p == "." || strings.HasPrefix(p, "/") || p == ".." || strings.HasPrefix(p, "../") {
		return "", "", errors.New("legacy needs a path inside WEBSCOPE_LEGACY, such as comercial/cotizadorX_new")
	}
	if real, err = filepath.EvalSymlinks(c.Legacy); err != nil {
		return "", "", err
	}
	if dir, err = filepath.EvalSymlinks(filepath.Join(real, p)); err != nil {
		return "", "", fmt.Errorf("no folder %q in WEBSCOPE_LEGACY%s", echo(path), foldersNear(real, p))
	}
	if rel, err := filepath.Rel(real, dir); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", "", errors.New("the path leads out of WEBSCOPE_LEGACY")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", "", fmt.Errorf("%q is not a folder", echo(path))
	}
	return real, dir, nil
}

// foldersNear lists the folders of the nearest parent of rel that exists under root, to say what the path could have been.
func foldersNear(root, rel string) string {
	for rel != "." && rel != "/" {
		if ents, err := os.ReadDir(filepath.Join(root, rel)); err == nil {
			return listDirs(rel, ents)
		}
		rel = filepath.Dir(rel)
	}
	ents, _ := os.ReadDir(root)
	return listDirs(".", ents)
}

// listDirs is the first 15 folder names of ents, as « (folders in rel: a, b)».
func listDirs(rel string, ents []os.DirEntry) string {
	var names []string
	for _, e := range ents {
		if e.IsDir() && len(names) < 15 {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf(" (folders in %s: %s)", echo(rel), strings.Join(names, ", "))
}

// rejectCall matches statements that stop a request: a throw, die or exit, and an explicit 4xx or 5xx status.
var rejectCall = regexp.MustCompile(`(?i)\b(throw\s+new\s+\w+|die\s*\(|exit\s*\(|http_response_code\s*\(\s*[45]\d\d|header\s*\(\s*['"]HTTP/[\d.]+\s+[45]\d\d|response\.status\s*=\s*['"][45]\d\d|response\.senderror\s*\(\s*[45]\d\d)`)

// rejectsOf is the lines of a PHP file that stop a request, as «line: text» with the text cut; comment lines are skipped.
func rejectsOf(file string, all fsx.Lines) []string {
	var out []string
	for _, h := range fsx.Grep(rejectCall, []string{file}, all) {
		if t := h.Text; strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "'") || strings.HasPrefix(t, "<%--") || strings.HasPrefix(t, "<!--") {
			continue
		}
		out = append(out, fmt.Sprintf("%d: %s", h.Line, clipText(h.Text, 90)))
	}
	return out
}

// clipText cuts s to n characters and marks the cut.
func clipText(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n]) + "…"
	}
	return strings.TrimSpace(s)
}

// tablesOf is the tables named by the SQL of a PHP file, in order of appearance: those it writes and those it only reads. Comment lines are skipped.
func tablesOf(file string, all fsx.Lines) (writes, reads []string) {
	w, r := map[string]bool{}, map[string]bool{}
	for _, h := range fsx.Grep(sqlTable, []string{file}, all) {
		if t := h.Text; strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") {
			continue
		}
		for _, m := range sqlTable.FindAllStringSubmatch(onDuplicate.ReplaceAllString(h.Text, ""), -1) {
			name := strings.ToLower(m[2])
			if notTables[name] {
				continue
			}
			kw := strings.ToLower(strings.Fields(m[1])[0])
			if kw == "from" || kw == "join" {
				if !r[name] {
					r[name] = true
					reads = append(reads, name)
				}
			} else if !w[name] {
				w[name] = true
				writes = append(writes, name)
			}
		}
	}
	var onlyRead []string
	for _, n := range reads {
		if !w[n] {
			onlyRead = append(onlyRead, n)
		}
	}
	return writes, onlyRead
}

// isLegacyEndpoint reports whether name has a supported legacy server-page extension.
func isLegacyEndpoint(name string) bool {
	n := strings.ToLower(name)
	return strings.HasSuffix(n, ".php") || strings.HasSuffix(n, ".asp") || strings.HasSuffix(n, ".aspx") || strings.HasSuffix(n, ".jsp") || strings.HasSuffix(n, ".cfm")
}

// callerKind classifies a legacy endpoint reference from the line text before the mention.
func callerKind(before string) string {
	b := strings.ToLower(before)
	switch {
	case strings.Contains(b, "response.redirect") || strings.Contains(b, "sendredirect") || (strings.Contains(b, "header(") && strings.Contains(b, "location:")):
		return "redirect"
	case strings.Contains(b, "action="):
		return "form"
	case strings.Contains(b, "href=") || strings.Contains(b, "location") || strings.Contains(b, "window.open"):
		return "link"
	default:
		return "ajax"
	}
}

// legacyRelAfterBase returns the path after the base folder segment matched case-insensitively without slicing by lowered byte offsets.
func legacyRelAfterBase(target, base string) (string, bool) {
	parts := strings.Split(target, "/")
	for i := 0; i < len(parts)-1; i++ {
		if strings.EqualFold(parts[i], base) {
			return strings.Join(parts[i+1:], "/"), true
		}
	}
	return "", false
}

// legacy lists the endpoints of a legacy folder with their callers and tables and, with module, compares those tables with the new module's: a text estimate.
func (c *Tool) legacy(args map[string]any) (string, error) {
	// shortcut: only the endpoint file is read, not its includes; follow them if tables are missing from a real answer
	path := input.Str(args, "path")
	real, dir, err := c.legacyDir(path)
	if err != nil {
		return "", err
	}
	files, _, err := fsx.WalkFiles(real, func(n string) bool {
		if isLegacyEndpoint(n) {
			return true
		}
		n = strings.ToLower(n)
		return strings.HasSuffix(n, ".js") || strings.HasSuffix(n, ".html") || strings.HasSuffix(n, ".htm")
	})
	if err != nil {
		return "", err
	}
	all := fsx.Lines{}
	wantRejects, _ := args["rejects"].(bool)
	sides := map[string]*legacySide{}
	sidesLower := map[string]*legacySide{}
	var order []string
	for _, f := range files {
		if rel, ok := strings.CutPrefix(f, dir+string(filepath.Separator)); ok && isLegacyEndpoint(f) {
			rel = filepath.ToSlash(rel)
			s := &legacySide{rel: rel}
			s.writes, s.reads = tablesOf(f, all)
			s.columns = columnsOf(f, all)
			s.ops = opsOf(f, all)
			if wantRejects {
				s.rejects = rejectsOf(f, all)
			}
			sides[rel] = s
			sidesLower[strings.ToLower(rel)] = s
			order = append(order, rel)
		}
	}
	slices.Sort(order)
	base := filepath.Base(dir)
	for _, h := range fsx.Grep(legacyMention, files, all) {
		inside := strings.HasPrefix(h.File, dir+string(filepath.Separator))
		locPrefix := fmt.Sprintf("%s:%d", filepath.ToSlash(strings.TrimPrefix(h.File, real+string(filepath.Separator))), h.Line)
		prevEnd := 0
		for _, loc := range legacyMention.FindAllStringSubmatchIndex(h.Text, -1) {
			target := h.Text[loc[2]:loc[3]]
			var rel string
			if r, ok := legacyRelAfterBase(target, base); ok {
				rel = r
			} else if inside {
				rel = strings.TrimPrefix(target, "./")
			}
			s := sides[rel]
			if s == nil {
				s = sidesLower[strings.ToLower(rel)]
			}
			if s == nil { // an address relative to the file that names it
				if r, ok := strings.CutPrefix(filepath.Join(filepath.Dir(h.File), filepath.FromSlash(target)), dir+string(filepath.Separator)); ok {
					s = sidesLower[strings.ToLower(filepath.ToSlash(r))]
				}
			}
			where := locPrefix + " " + callerKind(h.Text[prevEnd:loc[0]])
			prevEnd = loc[1]
			if s != nil && !strings.HasPrefix(h.File, filepath.Join(dir, filepath.FromSlash(s.rel))) && !slicesContains(s.callers, where) {
				s.callers = append(s.callers, where)
			}
		}
	}
	var called, orphans []string
	var lines []string
	legacyTables := map[string]bool{}
	written := map[string][]string{}
	operations := map[string]opSet{}
	for _, rel := range order {
		s := sides[rel]
		for _, t := range append(append([]string{}, s.writes...), s.reads...) {
			legacyTables[t] = true
		}
		for t, cols := range s.columns {
			for _, col := range cols {
				if !slicesContains(written[t], col) {
					written[t] = append(written[t], col)
				}
			}
		}
		for t, ops := range s.ops {
			if operations[t] == nil {
				operations[t] = opSet{}
			}
			for op := range ops {
				operations[t][op] = true
			}
		}
		if len(s.callers) == 0 {
			orphans = append(orphans, rel)
			continue
		}
		called = append(called, rel)
		l := rel + " <- " + s.callers[0]
		if len(s.callers) > 1 {
			l += fmt.Sprintf(" (+%d)", len(s.callers)-1)
		}
		if len(s.writes) > 0 {
			l += "  W " + strings.Join(s.writes, ", ")
		}
		if len(s.reads) > 0 {
			l += "  R " + strings.Join(s.reads, ", ")
		}
		lines = append(lines, l)
	}
	out := []string{fmt.Sprintf("Legacy of «%s»: %d endpoint files, %d with a caller. Text estimate: SQL built from variables or kept in an included file is missed. W = writes, R = only reads.", echo(path), len(order), len(called)), "## endpoints"}
	var tail []string
	if len(orphans) > 0 {
		more := ""
		if len(orphans) > 6 {
			more = fmt.Sprintf(" (+%d)", len(orphans)-6)
		}
		tail = append(tail, "no caller found: "+strings.Join(orphans[:min(6, len(orphans))], ", ")+more+" (pages loaded by address, includes or dead code)")
	}
	if wantRejects {
		var rl []string
		for _, rel := range order {
			if r := sides[rel].rejects; len(r) > 0 {
				rl = append(rl, rel+": "+strings.Join(r[:min(4, len(r))], " | ")+map[bool]string{true: fmt.Sprintf(" (+%d)", len(r)-4)}[len(r) > 4])
			}
		}
		tail = append(tail, "## rejections (throw, die, exit or a 4xx/5xx status, by line; the condition is the code above it)\n"+cutLines(firstNonEmpty(strings.Join(rl, "\n"), "none found"), 2500, "rejections"))
	}
	if module := input.Str(args, "module"); module != "" {
		tail = append(tail, c.againstNew(path, module, legacyTables, written, operations, legacyOutputs(dir, files, all)))
	}
	room := input.MaxAnswer - len(strings.Join(out, "\n")) - len(strings.Join(tail, "\n")) - 80
	if room < 0 { // the comparison comes first while it fits whole; one that does not fit is cut anyway, so the endpoints keep a share
		room = minLegacyRoom
	}
	out = append(out, cutLines(strings.Join(lines, "\n"), room, "endpoints"))
	return strings.Join(append(out, tail...), "\n"), nil
}

// minLegacyRoom is the share of a legacy answer, in bytes, that the endpoints keep when the rest does not fit.
const minLegacyRoom = 2000

// againstNew compares the tables of the legacy with the tables the models of the new module name, and the columns the legacy writes on the shared ones.
func (c *Tool) againstNew(path, module string, legacy map[string]bool, written map[string][]string, operations map[string]opSet, outputs []string) string {
	head := fmt.Sprintf("## against «%s» (tables of all its PHP files, not only the called ones)", echo(module))
	screens, endpoints, found, err := c.flowParts(map[string]any{"module": module})
	if err != nil || !found {
		return head + "\nnot compared: no new module matches it. Next: module is a part of the path of a front module, such as crm/quotes"
	}
	nw := map[string]bool{}
	for _, m := range newTable.FindAllStringSubmatch(endpoints, -1) {
		nw[strings.ToLower(m[1])] = true
	}
	if len(nw) == 0 {
		return head + "\nnot compared: the new module names no table (" + firstNonEmpty(endpoints, "no endpoints") + ")"
	}
	var onlyL, onlyN, both []string
	for t := range legacy {
		if nw[t] {
			both = append(both, t)
		} else {
			onlyL = append(onlyL, t)
		}
	}
	for t := range nw {
		if !legacy[t] {
			onlyN = append(onlyN, t)
		}
	}
	list := func(l []string) string {
		slices.Sort(l)
		if len(l) > 60 {
			return strings.Join(l[:60], ", ") + fmt.Sprintf(" (+%d more)", len(l)-60)
		}
		return firstNonEmpty(strings.Join(l, ", "), "-")
	}
	left := "\nonly in legacy: " + list(onlyL)
	if elsewhere, none := c.namedInBackend(onlyL); c.Backend != "" {
		slices.Sort(none)
		var named []string
		for _, t := range onlyL {
			if n := elsewhere[t]; n > 0 {
				named = append(named, fmt.Sprintf("%s (%d %s)", t, n, map[bool]string{true: "file", false: "files"}[n == 1]))
			}
		}
		left = "\nonly in legacy and named elsewhere in the backend: " + list(named) +
			"\nonly in legacy and not named in the backend: " + list(none)
	}
	out := head + left + "\nonly in new: " + list(onlyN) + "\nboth: " + list(both)
	out += "\n" + c.operationGaps(both, operations, outputs, screens, endpoints)
	if len(both) > 0 {
		out += "\n" + c.columnGaps(both, written, endpoints)
	}
	return out + "\n" + notCompared(path, endpoints)
}

// namedInBackend counts, for each table, the PHP files of WEBSCOPE_BACKEND that name it, and lists the tables no file names.
func (c *Tool) namedInBackend(tables []string) (count map[string]int, none []string) {
	count = map[string]int{}
	if c.Backend == "" || len(tables) == 0 {
		return count, nil
	}
	files, _, err := fsx.PHPFiles(c.Backend)
	if err != nil {
		return count, nil
	}
	quoted := make([]string, len(tables))
	for i, t := range tables {
		quoted[i] = regexp.QuoteMeta(t)
	}
	re := regexp.MustCompile(`\b(?:` + strings.Join(quoted, "|") + `)\b`)
	seen := map[string]bool{}
	for _, h := range fsx.Grep(re, files, fsx.Lines{}) {
		for _, name := range re.FindAllString(h.Text, -1) {
			if k := name + "\x00" + h.File; !seen[k] {
				seen[k] = true
				count[name]++
			}
		}
	}
	for _, t := range tables {
		if count[t] == 0 {
			none = append(none, t)
		}
	}
	return count, none
}
