package code

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/partprogramming09/webscope/internal/fsx"
)

const operationSectionMax = 1500

var operationOrder = []string{"insert", "update", "delete"}

// opSet is the operations seen on a table, or in the files of a module.
type opSet map[string]bool

func (o opSet) list() string {
	var l []string
	for _, op := range operationOrder {
		if o[op] {
			l = append(l, op)
		}
	}
	return strings.Join(l, ", ")
}

func isCommentLine(t string) bool {
	return strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "<!--")
}

// opsOf is what the SQL of a file does to each table it writes. An INSERT with ON DUPLICATE KEY UPDATE counts as an insert only.
func opsOf(file string, all fsx.Lines) map[string]opSet {
	out := map[string]opSet{}
	for _, h := range fsx.Grep(sqlTable, []string{file}, all) {
		if isCommentLine(h.Text) {
			continue
		}
		for _, m := range sqlTable.FindAllStringSubmatch(onDuplicate.ReplaceAllString(h.Text, ""), -1) {
			name, op := strings.ToLower(m[2]), strings.ToLower(strings.Fields(m[1])[0])
			if op == "replace" {
				op = "insert"
			}
			if notTables[name] || !slices.Contains(operationOrder, op) {
				continue
			}
			if out[name] == nil {
				out[name] = opSet{}
			}
			out[name][op] = true
		}
	}
	return out
}

var (
	newInsert = regexp.MustCompile(`(?i)(?:->|::)(?:(?:force)?create(?:Many|Quietly|OrFirst)?|firstOrCreate|updateOrCreate|updateOrInsert|insert(?:GetId|OrIgnore|Using)?|upsert|replicate|attach|sync(?:WithoutDetaching)?)\s*\(`)
	newUpdate = regexp.MustCompile(`(?i)(?:->|::)(?:update\w*|save(?:Quietly|OrFail)?|(?:force)?fill|increment|decrement|upsert|push)\s*\(`)
	newDelete = regexp.MustCompile(`(?i)(?:->|::)(?:(?:force)?delete(?:Quietly|OrFail)?|destroy|truncate|detach|sync)\s*\(`)
	// notStored are calls with the same names that act on files, caches, dates or the schema, not on rows.
	notStored = regexp.MustCompile(`(?i)\b(?:Storage|Cache|File|Schema|Carbon\w*|DateTime\w*|Http|Route)::[^;{}]*`)
	modelLine = regexp.MustCompile(`(?m)^model \S*?(\w+)\.php -> table`)
	apiMethod = regexp.MustCompile(`(?m)^api (PUT|PATCH|DELETE) `)
	frontHead = regexp.MustCompile(`(?m)^## (\S+)$`)
)

// outputKinds are what a legacy screen gives or takes besides its tables, and the words that show the new module does it too. The words are wide on purpose:
// a doubt is read as «seen», so that a gap is said only when nothing resembles it.
var outputKinds = []struct {
	name        string
	legacy, new *regexp.Regexp
}{
	{"excel or csv", regexp.MustCompile(`(?i)export_?(?:to_?)?excel|vnd\.ms-excel|spreadsheetml|phpexcel|phpspreadsheet|text/csv|\bfputcsv\b`), regexp.MustCompile(`(?i)excel|xlsx?|csv|spreadsheet`)},
	{"pdf or print", regexp.MustCompile(`(?i)\bnew\s+\\?(?:fpdf|mpdf|tcpdf|dompdf|html2pdf|jspdf)\b|application/pdf|window\.print\s*\(`), regexp.MustCompile(`(?i)pdf|print`)},
	{"file upload", regexp.MustCompile(`(?i)\$_FILES\b|type=\\?["']file\b`), regexp.MustCompile(`(?i)type=["']file|file-?input|FormData|UploadedFile|hasFile\s*\(|->file\s*\(|upload|dropzone|attachment`)},
}

// newModelSaved says whether a text saves a new row of one of models: the variable that got the new object, the object itself, or one given to save() of a relation.
// `new Quote` alone is not enough: (new Quote)->getTable() writes nothing.
func newModelSaved(models string) func(string) bool {
	const save = `->(?:save(?:Quietly|OrFail)?|push)\s*\(`
	direct := regexp.MustCompile(`\bnew\s+(?:` + models + `)\b[^;{}.]*` + save + `|` + save + `\s*new\s+(?:` + models + `)\b`)
	held := regexp.MustCompile(`(\$\w+)\s*=\s*new\s+(?:` + models + `)\b`)
	return func(src string) bool {
		if direct.MatchString(src) {
			return true
		}
		for _, m := range held.FindAllStringSubmatch(src, -1) {
			if regexp.MustCompile(regexp.QuoteMeta(m[1]) + save).MatchString(src) {
				return true
			}
		}
		return false
	}
}

// ownDirs splits the module's folders in those that hold its services (or anything but models) and those that only lend it a model: what a shared folder does
// to its tables is not something the module's screens can do.
func ownDirs(endpoints string) (own, lent []string) {
	var rest []string
	for _, l := range strings.Split(endpoints, "\n") {
		if !strings.HasPrefix(l, "model ") {
			rest = append(rest, l)
		}
	}
	own = moduleDirs(strings.Join(rest, "\n"))
	all := moduleDirs(endpoints)
	if len(own) == 0 {
		return all, nil
	}
	for _, d := range all {
		if !slices.Contains(own, d) {
			lent = append(lent, d)
		}
	}
	return own, lent
}

// newSide is what the files of the new module do: the operations of its write calls and endpoints, on any table, and the text of its files, back and front.
func (c *Tool) newSide(own, lent []string, screens, endpoints string) (ops, lentOps opSet, text string) {
	ops, lentOps = opSet{}, opSet{}
	var models []string
	for _, m := range modelLine.FindAllStringSubmatch(endpoints, -1) {
		models = append(models, regexp.QuoteMeta(m[1]))
	}
	savesNew := func(string) bool { return false }
	if len(models) > 0 {
		savesNew = newModelSaved(strings.Join(models, "|"))
	}
	var b strings.Builder
	files, _, _ := fsx.PHPFiles(c.Backend)
	all := fsx.Lines{}
	for _, f := range files {
		path := filepath.ToSlash(f)
		under := func(d string) bool { return strings.Contains(path, "/"+d) }
		into := ops
		if !slices.ContainsFunc(own, under) {
			if !slices.ContainsFunc(lent, under) {
				continue
			}
			into = lentOps
		}
		fsx.Grep(sqlTable, []string{f}, all)
		src := blankComments(strings.Join(all[f], "\n"), true)
		b.WriteString(src + "\n")
		rows := notStored.ReplaceAllString(src, "")
		into["insert"] = into["insert"] || newInsert.MatchString(rows) || savesNew(rows)
		into["update"] = into["update"] || newUpdate.MatchString(rows)
		into["delete"] = into["delete"] || newDelete.MatchString(rows)
		for _, seen := range opsOf(f, all) {
			for op := range seen {
				into[op] = true
			}
		}
	}
	for _, m := range apiMethod.FindAllStringSubmatch(endpoints, -1) { // the write may be in a service of another folder
		ops[map[bool]string{true: "delete", false: "update"}[m[1] == "DELETE"]] = true
	}
	if strings.Contains(endpoints, "@store ") {
		ops["insert"] = true
	}
	if base, _, err := c.frontBase(); err == nil {
		for _, m := range frontHead.FindAllStringSubmatch(screens, -1) {
			front, _, err := fsx.WalkFiles(filepath.Join(base, filepath.FromSlash(m[1])), func(n string) bool {
				return strings.HasSuffix(n, ".vue") || strings.HasSuffix(n, ".ts") || strings.HasSuffix(n, ".js") || strings.HasSuffix(n, ".tsx") || strings.HasSuffix(n, ".jsx")
			})
			if err != nil {
				continue
			}
			fsx.Grep(sqlTable, front, all)
			for _, f := range front {
				b.WriteString(strings.Join(all[f], "\n") + "\n")
			}
		}
	}
	return ops, lentOps, b.String()
}

// legacyOutputs is the first place of the legacy folder that shows each of outputKinds, as file:line.
func legacyOutputs(dir string, files []string, all fsx.Lines) []string {
	out := make([]string, len(outputKinds))
	var inside []string
	for _, f := range files {
		if strings.HasPrefix(f, dir+string(filepath.Separator)) {
			inside = append(inside, f)
		}
	}
	for i, k := range outputKinds {
		for _, h := range fsx.Grep(k.legacy, inside, all) {
			if !isCommentLine(h.Text) {
				out[i] = fmt.Sprintf("%s:%d", filepath.ToSlash(strings.TrimPrefix(h.File, dir+string(filepath.Separator))), h.Line)
				break
			}
		}
	}
	return out
}

// operationGaps is the section of what the legacy does to the shared tables, and gives or takes as files, that the new module does not seem to do.
func (c *Tool) operationGaps(shared []string, legacyOps map[string]opSet, outputs []string, screens, endpoints string) string {
	head := "## operations (legacy: its SQL; new: the write calls in the module's folders, on any table, and its endpoints)"
	own, lent := ownDirs(endpoints)
	if c.Backend == "" || len(own) == 0 {
		return head + "\nnot compared: no app/Modules/ folder of the new module was found"
	}
	ops, lentOps, text := c.newSide(own, lent, screens, endpoints)
	var gaps, same, fine []string
	for _, t := range shared {
		old := legacyOps[t]
		if len(old) == 0 {
			continue
		}
		miss := opSet{}
		for op := range old {
			if !ops[op] {
				miss[op] = true
			}
		}
		if len(miss) > 0 {
			l := fmt.Sprintf("%s: legacy %s; not seen in new: %s", t, old.list(), miss.list())
			there := opSet{}
			for op := range miss {
				there[op] = lentOps[op]
			}
			if there.list() != "" {
				l += fmt.Sprintf(" (%s seen in %s, which only lends it a model, maybe on another table)", there.list(), strings.Join(lent, ", "))
			}
			gaps = append(gaps, l)
		} else {
			same = append(same, t+" ("+old.list()+")")
		}
	}
	for i, k := range outputKinds {
		if outputs[i] == "" {
			continue
		}
		if k.new.MatchString(text) {
			fine = append(fine, k.name+": legacy "+outputs[i]+"; seen in new")
		} else {
			gaps = append(gaps, k.name+": legacy "+outputs[i]+"; not seen in new")
		}
	}
	if len(same) > 0 {
		fine = append([]string{"kinds of write seen in new, not what they do: " + strings.Join(same, ", ")}, fine...)
	}
	lines := append(gaps, fine...)
	if len(lines) == 0 {
		return head + "\nthe legacy writes none of the shared tables"
	}
	if len(gaps) > 0 {
		lines = append([]string{"«not seen» is a question, not a defect: a status change may replace a delete, or another module may do it"}, lines...)
	}
	return head + "\n" + cutLines(strings.Join(lines, "\n"), operationSectionMax, "operations")
}

// notCompared is the last line of a comparison: what a reader could take for equal because no section names it.
func notCompared(path, endpoints string) string {
	where := "the new module's files"
	if own, _ := ownDirs(endpoints); len(own) > 0 {
		where = strings.Join(own[:min(3, len(own))], ", ") + " and its views"
	}
	return "not compared: filters, what the list opens with, order, rounding, required fields and lengths, error messages. Next: read " + echo(path) + " (legacy) and " + where + " (new) for them"
}
