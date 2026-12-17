package code

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/fsx"
	"github.com/partprogramming09/webscope/internal/input"
)

// Tool reads the code of the project: the PHP under WEBSCOPE_BACKEND, and the columns of a table through the same read-only connection as query.
type Tool struct {
	Src     *db.Source
	Backend string
	Front   string
	Legacy  string

	snapMu sync.Mutex
	snaps  map[string]*snapshot // in memory only: they are lost when the server restarts
}

const maxConsumed = 25 // files listed by consumers

var writes = regexp.MustCompile(`(?i)\b(update|updateOrCreate|create|firstOrCreate|insert|save|fill|upsert)\w*\s*\(`)

// classify says WRITES when line n assigns the column ($x->COL = v) or holds it as the key of an array ('COL' => v) within 3 lines of an update, create, save, insert, fill or upsert call, READS otherwise: a text estimate.
func classify(ls []string, n int, col string) string {
	q := regexp.QuoteMeta(col)
	if regexp.MustCompile(`->` + q + `\s*(\?\?|[-+.*/])?=(?:[^=>]|$)`).MatchString(ls[n-1]) {
		return "WRITES"
	}
	key := regexp.MustCompile(`['"` + "`" + `]` + q + `['"` + "`" + `]\s*=>`)
	if key.MatchString(ls[n-1]) && writes.MatchString(strings.Join(ls[max(0, n-4):min(len(ls), n+3)], " ")) {
		return "WRITES"
	}
	return "READS"
}

// tableFiles are the PHP files that name the table or the model that declares it ($table = 'name'), and the models.
func tableFiles(table string, files []string, all fsx.Lines) ([]string, []string) {
	var models []string
	var moduleDirs []string // the folder above Models/: its Resources/ read the columns of the model as $this->COLUMN, without naming the table or the model
	for _, h := range fsx.Grep(regexp.MustCompile(`\$table\s*=\s*['"]`+regexp.QuoteMeta(table)+`['"]`), files, all) {
		if name := strings.TrimSuffix(filepath.Base(h.File), ".php"); name != "" {
			models = append(models, name)
		}
		if filepath.Base(filepath.Dir(h.File)) == "Models" {
			moduleDirs = append(moduleDirs, filepath.Dir(filepath.Dir(h.File)))
		}
	}
	slices.Sort(models)
	names := []string{regexp.QuoteMeta(table)}
	for _, m := range models {
		names = append(names, regexp.QuoteMeta(m)) // a file name is not a pattern: "Foo (old.php" must not break the search
	}
	seen := map[string]bool{}
	var used []string
	for _, h := range fsx.Grep(regexp.MustCompile(`\b(`+strings.Join(names, "|")+`)\b`), files, all) {
		if !seen[h.File] {
			seen[h.File] = true
			used = append(used, h.File)
		}
	}
	for _, f := range files {
		for _, d := range moduleDirs {
			if !seen[f] && strings.HasPrefix(f, d+string(filepath.Separator)+"Resources"+string(filepath.Separator)) {
				seen[f] = true
				used = append(used, f)
			}
		}
	}
	return used, slicesCompact(models)
}

func slicesCompact(s []string) []string {
	var out []string
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

func (c *Tool) run(ctx context.Context, in input.Args) (string, error) {
	out, err := c.do(ctx, in)
	if err != nil && input.Str(in.Args, "tenant") == "" && (strings.Contains(err.Error(), "Error 1146") || strings.Contains(err.Error(), "no such table")) {
		if only := c.Src.OnlyTenant(ctx); only != "" { // one tenant in the central database: it is the one the call meant
			retry := map[string]any{"tenant": only}
			for k, v := range in.Args {
				retry[k] = v
			}
			retry["tenant"] = only
			if out2, err2 := c.do(ctx, input.Args{Action: in.Action, Args: retry}); err2 == nil {
				return "(tenant " + only + ": the only one in the central database, used because the call named none)\n" + out2, nil
			}
		}
	}
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "pass tenant to read the one of the app") && !strings.Contains(msg, "(host names: ") { // withTenantHint said it: add the host names that the central database knows
			if names := c.Src.TenantNames(ctx); len(names) > 0 {
				msg += " (host names: " + strings.Join(names, ", ") + ")"
			}
		}
		msg = db.Redact(msg, db.Password(c.Src.URL))
		var qe *db.QueryError
		if errors.As(err, &qe) {
			return "", &db.QueryError{Msg: msg, Tenant: qe.Tenant}
		}
		return "", errors.New(msg)
	}
	return out, nil
}

// withTenantHint adds to a missing-table error of a call without tenant that the table may live in the tenant's database.
func withTenantHint(err error, args map[string]any) error {
	var qe *db.QueryError
	if err == nil || errors.As(err, &qe) || input.Str(args, "tenant") != "" || !strings.Contains(err.Error(), "Error 1146") {
		return err
	}
	return fmt.Errorf("%w; the call named no tenant, so it read the central database: pass tenant to read the one of the app", err)
}

func (c *Tool) do(ctx context.Context, in input.Args) (string, error) {
	switch in.Action {
	case "contract", "flows", "cases":
		if st := c.stack(); (c.Backend != "" || c.Front != "") && (!st.Back.Exact() || !st.Front.Exact()) {
			return "", fmt.Errorf("%s needs an exact adapter; detected %s/%s. Next: map / map_back give the estimate", in.Action, st.Back.Name(), st.Front.Name())
		}
	}
	switch in.Action {
	case "consumers":
		return c.consumers(in.Args)
	case "fields":
		out, err := c.fields(ctx, in.Args)
		return out, withTenantHint(err, in.Args)
	case "snap":
		out, err := c.snapSave(ctx, in.Args)
		return out, withTenantHint(err, in.Args)
	case "snap_diff":
		return c.snapDiff(ctx, in.Args)
	case "leftovers":
		out, err := c.leftovers(ctx, in.Args)
		return out, withTenantHint(err, in.Args)
	case "rows":
		out, err := c.rows(ctx, in.Args)
		return out, withTenantHint(err, in.Args)
	case "map":
		return c.mapFront(in.Args)
	case "map_back":
		return c.mapBack(in.Args)
	case "contract":
		return c.contract(in.Args)
	case "flows":
		return c.flows(in.Args)
	case "cases":
		return c.cases(in.Args)
	case "legacy":
		return c.legacy(in.Args)
	case "doctor":
		return c.doctor(ctx), nil
	case "help":
		return help(in.Args)
	}
	if tool, ok := otherTool[in.Action]; ok {
		return "", fmt.Errorf("%q is not an action of code. Next: %s", echo(in.Action), tool)
	}
	return "", fmt.Errorf("unknown action %q: doctor, fields {table, tenant?}, consumers {table, column} or {column_only}, map {module, walkthrough?}, map_back {query, offset?}, contract {endpoint}, flows {module}, cases {module}, legacy {path, module?}, rows {table, a, b, key?, children?, tenant?}, snap {name, sql, key?, tenant?} or snap_diff {name}, leftovers {table, column or columns[≤10], prefix?, deleted? {column: value}, tenant?}", in.Action)
}

// otherTool maps an action that belongs to another tool to the call that does it: the model reaches for code(query) or code(click) by habit.
var otherTool = map[string]string{
	"query": "call the query tool: query(sql)", "sql": "call the query tool: query(sql)",
	"check": "call the check tool: check(sent, table, where, map)",
	"state": "call the page tool: page(state)", "click": "call the page tool: page(click)", "load": "call the page tool: page(load)",
	"fill": "call the page tool: page(fill)", "open": "call the page tool: page(open)", "upload": "call the page tool: page(upload)", "payloads": "call the page tool: page(payloads)",
}

// consumers lists who reads and who writes a column in the PHP of WEBSCOPE_BACKEND.
func (c *Tool) consumers(args map[string]any) (string, error) {
	if c.Backend == "" {
		return "", errors.New("WEBSCOPE_BACKEND is not set")
	}
	table, col, only := input.Str(args, "table"), input.Str(args, "column"), input.Str(args, "column_only")
	if only != "" {
		col = only
	}
	if col == "" || (only == "" && table == "") {
		return "", errors.New("consumers needs table and column, or column_only")
	}
	if only == "" && !db.ValidName.MatchString(table) {
		return "", fmt.Errorf("the table name %q is not valid: letters, digits and _ only", table)
	}
	files, real, err := fsx.SourceFiles(c.Backend, c.stack().Back.Exts())
	if err != nil {
		return "", err
	}
	all := fsx.Lines{}
	var b strings.Builder
	if only == "" {
		back := c.stack().Back
		var used, models []string
		if isPyBack(back) {
			used, models = pyTableFiles(table, files, all)
		} else if isJvmNetBack(back) {
			used, models = netTableFiles(back, real, table, files)
		} else {
			used, models = tableFiles(table, files, all)
		}
		if len(used) == 0 {
			return "", fmt.Errorf("no backend file uses the table %s", table)
		}
		files = used
		m := strings.Join(models, ", ")
		if isNodeBack(back) || isPyBack(back) || isJvmNetBack(back) {
			if m == "" {
				m = "(no model found; files that name the table)"
			}
			fmt.Fprintf(&b, "model: %s · %d files use the table\n", m, len(used))
			fmt.Fprintf(&b, "NOTE: only the files that name the table were searched; column_only searches the whole backend (more noise)\n")
		} else {
			if m == "" {
				m = "(no model; DB::table)"
			}
			fmt.Fprintf(&b, "model: %s · %d files use the table\n", m, len(used))
			fmt.Fprintf(&b, "NOTE: only the files that name the table or the model, and the Resources of their module, were searched; another file that reads $this->COLUMN may not name them: column_only searches the whole backend (more noise)\n")
		}
	}
	if len([]rune(col)) < 4 {
		fmt.Fprintf(&b, "NOTE: '%s' is short; expect noise\n", col)
	}
	q := regexp.QuoteMeta(col)
	pat := `['"` + "`" + `]` + q + `['"` + "`" + `]|->` + q + `\b`
	if back := c.stack().Back; !back.Exact() || isNodeBack(back) || isPyBack(back) || isJvmNetBack(back) {
		pat += `|\.` + q + `\b`
		if isPyBack(back) {
			pat += `|\b` + q + `\s*=`
		}
		if isJvmNetBack(back) {
			pat += `|(?i)\.` + q + `\b|@Column\s*\([^)]*name\s*=\s*"` + q + `"`
		}
	}
	hits := fsx.Grep(regexp.MustCompile(pat), files, all)
	per := map[string][]fsx.Hit{}
	for _, h := range hits {
		per[h.File] = append(per[h.File], h)
	}
	names := make([]string, 0, len(per))
	for f := range per {
		names = append(names, f)
	}
	slices.SortFunc(names, func(a, b string) int {
		if la, lb := len(per[a]), len(per[b]); la != lb {
			return cmp.Compare(lb, la)
		}
		return strings.Compare(a, b)
	})
	fmt.Fprintf(&b, "BACKEND  %d uses in %d files (an estimate: text search, READS or WRITES by the line of each use: an assignment, or a key of an array next to a write call; not a flow analysis)\n", len(hits), len(per))
	for i, f := range names {
		if i == maxConsumed {
			fmt.Fprintf(&b, "  … and %d more files", len(names)-maxConsumed)
			break
		}
		marks := map[string]bool{}
		for _, h := range per[f] {
			marks[classify(all[f], h.Line, col)] = true
		}
		var ms []string
		for m := range marks {
			ms = append(ms, m)
		}
		slices.Sort(ms)
		rel, _ := filepath.Rel(real, f)
		first, extra := per[f][0], ""
		if len(per[f]) > 1 {
			extra = fmt.Sprintf("  (+%d)", len(per[f])-1)
		}
		fmt.Fprintf(&b, "  %-13s %s:%d  %s%s\n", strings.Join(ms, "/"), rel, first.Line, show70(first.Text), extra)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func show70(s string) string {
	if r := []rune(s); len(r) > 70 {
		return string(r[:70])
	}
	return s
}

// fields is the sheet of a table: type, null, default, rows with a value of each column and, if WEBSCOPE_BACKEND is set, how many PHP files read
// and write each one. Counts only: no stored value is returned.
func (c *Tool) fields(ctx context.Context, args map[string]any) (string, error) {
	table := input.Str(args, "table")
	if !db.ValidName.MatchString(table) {
		return "", fmt.Errorf("the table name %q is not valid: letters, digits and _ only", table)
	}
	conn, driver, err := c.Src.Open(ctx, input.Str(args, "tenant"))
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, db.QueryTimeout)
	defer cancel()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: db.For(driver).ReadOnly()})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	type col struct{ name, kind, null, def string }
	var cols []col
	dl := db.For(driver)
	if driver == "postgres" || driver == "sqlserver" {
		rows, err := tx.QueryContext(ctx, dl.Fields(table))
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var n, t, null string
			var d sql.NullString
			if err := rows.Scan(&n, &t, &null, &d); err != nil {
				rows.Close()
				return "", err
			}
			cols = append(cols, col{n, t, null, d.String})
		}
		rows.Close()
	} else if driver == "mysql" {
		rows, err := tx.QueryContext(ctx, dl.Fields(table))
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var f, t, n, k, e string
			var d sql.NullString
			if err := rows.Scan(&f, &t, &n, &k, &d, &e); err != nil {
				rows.Close()
				return "", err
			}
			cols = append(cols, col{f, t, n, d.String})
		}
		rows.Close()
	} else {
		rows, err := tx.QueryContext(ctx, dl.Fields(table))
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var id, notnull, pk int
			var n, t string
			var d sql.NullString
			if err := rows.Scan(&id, &n, &t, &notnull, &d, &pk); err != nil {
				rows.Close()
				return "", err
			}
			null := "YES"
			if notnull == 1 {
				null = "NO"
			}
			cols = append(cols, col{n, t, null, d.String})
		}
		rows.Close()
	}
	if len(cols) == 0 {
		return "", fmt.Errorf("the table %s has no columns or does not exist", table)
	}
	sel := []string{"COUNT(*)"}
	for _, k := range cols {
		if db.ValidName.MatchString(k.name) {
			sel = append(sel, "SUM(CASE WHEN "+dl.Quote(k.name)+" IS NOT NULL AND CAST("+dl.Quote(k.name)+" AS "+dl.TextType()+") <> '' THEN 1 ELSE 0 END)")
		} else {
			sel = append(sel, "NULL")
		}
	}
	vals := make([]sql.NullString, len(sel))
	ptrs := make([]any, len(sel))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := tx.QueryRowContext(ctx, "SELECT "+strings.Join(sel, ", ")+" FROM "+dl.Quote(table)).Scan(ptrs...); err != nil {
		return "", err
	}
	total := vals[0].String
	var b strings.Builder
	var files []string
	all := fsx.Lines{}
	head := fmt.Sprintf("%s: %s rows", table, total)
	var models []string
	if c.Backend == "" {
		head += " · WEBSCOPE_BACKEND is not set, so no readers or writers"
	} else {
		php, real, err := fsx.SourceFiles(c.Backend, c.stack().Back.Exts())
		if err != nil {
			return "", err
		}
		_ = real
		files, models = tableFiles(table, php, all)
		m := strings.Join(models, ", ")
		if m == "" {
			m = "—"
		}
		head += fmt.Sprintf(" · model %s · %d backend files use it", m, len(files))
	}
	b.WriteString(head + "\ncolumn\ttype\tnull\tdefault\twith value\treaders / writers")
	for i, k := range cols {
		with := "?"
		if vals[i+1].Valid {
			with = vals[i+1].String
		} else if db.ValidName.MatchString(k.name) {
			with = "0"
		}
		users, note := "-", ""
		if c.Backend != "" {
			var uses []fsx.Hit
			if len(files) > 0 && len([]rune(k.name)) >= 3 {
				q := regexp.QuoteMeta(k.name)
				uses = fsx.Grep(regexp.MustCompile(`['"`+"`"+`]`+q+`['"`+"`"+`]|->`+q+`\b`), files, all)
			}
			w, r := map[string]bool{}, map[string]bool{}
			for _, h := range uses {
				if classify(all[h.File], h.Line, k.name) == "WRITES" {
					w[h.File] = true
				}
			}
			for _, h := range uses {
				if !w[h.File] {
					r[h.File] = true
				}
			}
			users = strconv.Itoa(len(r)) + " / " + strconv.Itoa(len(w))
			if len(uses) == 0 && len([]rune(k.name)) >= 3 {
				note = "nobody names it"
			}
		}
		if with == "0" && total != "0" {
			note = strings.TrimLeft(note+"; no value in any row", "; ")
		}
		line := strings.Join([]string{k.name, k.kind, k.null, k.def, with + "/" + total, users}, "\t")
		if note != "" {
			line += "\t← " + note
		}
		b.WriteString("\n" + line)
	}
	out := b.String()
	if len(out) > input.MaxAnswer {
		note := func(shown int) string {
			return fmt.Sprintf("\n(%d of %d columns shown, cut at %d bytes)", shown, len(cols), input.MaxAnswer)
		}
		cut := strings.LastIndex(out[:input.MaxAnswer-tenantLine-len(note(len(cols)))], "\n")
		out = out[:cut] + note(strings.Count(out[:cut], "\n")-1)
	}
	return out, nil
}

// tenantLine is the room that fields leaves for the line run puts first when it picks the only tenant, so that the count of columns is not cut.
const tenantLine = 200

// capWhole cuts the whole answer at input.MaxAnswer; an error keeps its end, which is the next step.
func capWhole(s string) string {
	i := strings.LastIndex(s, ". Next: ")
	if len(s) <= input.MaxAnswer || !strings.HasPrefix(s, "Failed: ") || i < 0 || len(s)-i > input.MaxAnswer/2 {
		return capOutHint(s, "the end did not fit, narrow the call")
	}
	next := " (cut)" + s[i:]
	room := input.MaxAnswer - len(next)
	return s[:max(0, strings.LastIndexAny(s[:room], "\n "))] + next
}

// Handle answers a code call: text on success, and on failure a text that starts with "Failed:" and names the next step, marked as an error.
func (c *Tool) Handle(ctx context.Context, _ *mcp.CallToolRequest, in input.Args) (*mcp.CallToolResult, any, error) {
	text, err := c.run(ctx, in)
	if err != nil {
		var qe *db.QueryError
		if errors.As(err, &qe) {
			text = db.Failure(err, qe.Tenant)
		} else {
			text = "Failed: " + strings.TrimRight(err.Error(), ". ") + ". Next: code(help) lists the actions."
			if msg := err.Error(); strings.Contains(msg, ". Next: ") { // the error already says what to do: do not add a second Next
				text = "Failed: " + msg
			}
		}
	}
	// Each action cuts its own answer where it knows what can go; this covers what is added around it (the tenant line, the parts of legacy, a long error).
	text = capWhole(text)
	return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}
