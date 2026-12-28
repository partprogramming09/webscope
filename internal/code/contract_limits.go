package code

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
)

// tableCol is one column as the engine describes it: name, declared type, YES/NO for null, and its default.
type tableCol struct{ name, kind, null, def string }

// tableColumns reads the columns of table inside tx; driver picks the shape of the answer to dl.Fields.
func tableColumns(ctx context.Context, tx *sql.Tx, driver, table string) ([]tableCol, error) {
	rows, err := tx.QueryContext(ctx, db.For(driver).Fields(table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []tableCol
	for rows.Next() {
		var c tableCol
		var d sql.NullString
		switch driver {
		case "postgres", "sqlserver":
			err = rows.Scan(&c.name, &c.kind, &c.null, &d)
		case "mysql":
			var key, extra string
			err = rows.Scan(&c.name, &c.kind, &c.null, &key, &d, &extra)
		default:
			var id, notnull, pk int
			err = rows.Scan(&id, &c.name, &c.kind, &notnull, &d, &pk)
			c.null = "YES"
			if notnull == 1 {
				c.null = "NO"
			}
		}
		if err != nil {
			return nil, err
		}
		c.def = d.String
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

var sizedType = regexp.MustCompile(`^(?:n?var)?char(?:acter)?(?: varying)?\((\d+)\)`)

// columnLimit is how many characters a text column takes before the engine refuses the write, 0 when it enforces no limit that
// matters here (SQLite never enforces a length; longtext, json and numbers are out of scope). MySQL text types count bytes: a
// multi-byte letter lowers the real limit, so the number is the most the column can hold, never less.
func columnLimit(driver, kind string) int {
	if driver == "sqlite" {
		return 0
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	if m := sizedType.FindStringSubmatch(k); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if driver == "mysql" {
		switch k {
		case "tinytext":
			return 255
		case "text":
			return 65535
		case "mediumtext":
			return 16777215
		}
	}
	return 0
}

// limitGaps are the text rules that let through more than their column holds: a max: above the column size, or no max at all on a
// column with a size. Those values pass validation and then fail in the database (a 500). A closed list, a number, a key that is
// not a column or a rule whose limit was not read is never flagged.
func limitGaps(driver string, rules []rule, cols, alias map[string]string) []string {
	var out []string
	for _, r := range rules {
		col, via := columnFor(r.name, cols, alias)
		if !r.str || r.listed || col == "" {
			continue
		}
		kind, label := cols[col], r.name
		if via {
			label += " (column " + col + ")"
		}
		limit := columnLimit(driver, kind)
		switch {
		case limit == 0 || r.unread:
		case r.max == 0:
			out = append(out, fmt.Sprintf("%s: no max, column %s holds %d -> a longer value passes validation and fails in the database (500)", label, kind, limit))
		case r.max > limit:
			out = append(out, fmt.Sprintf("%s: max:%d, column %s holds %d -> a value of %d..%d passes validation and fails in the database (500)", label, r.max, kind, limit, limit+1, r.max))
		}
	}
	return out
}

// columnFor is the column of a rule key: the key itself, else the column a Resource of the module reads for it (via true); "" when neither is a column.
func columnFor(name string, cols, alias map[string]string) (string, bool) {
	if col := sameColumn(name, cols); col != "" {
		return col, false
	}
	if col := sameColumn(alias[name], cols); col != "" {
		return col, true
	}
	return "", false
}

// sameColumn is the column called name, in any case: MySQL column names do not depend on it.
func sameColumn(name string, cols map[string]string) string {
	if _, ok := cols[name]; ok {
		return name
	}
	for col := range cols {
		if strings.EqualFold(col, name) {
			return col
		}
	}
	return ""
}

var resourcePair = regexp.MustCompile(`['"](\w+)['"]\s*=>\s*\$this->(\w+)\s*(?:\?\?\s*(?:'[^'\n]*'|"[^"\n]*"|-?[\d.]+|\w+|\[\s*\])\s*)?[,\]\n]`)

// resourceAliases are the 'field' => $this->COLUMN pairs of a Laravel API Resource: how the module names a column in its JSON. A fixed default ($this->COLUMN ?? ”) is still that column.
// A field mapped to two different columns is left out rather than guessed.
func resourceAliases(text string) map[string]string {
	out, bad := map[string]string{}, map[string]bool{}
	for _, m := range resourcePair.FindAllStringSubmatch(text, -1) {
		if prev, seen := out[m[1]]; seen && prev != m[2] {
			bad[m[1]] = true
		}
		out[m[1]] = m[2]
	}
	for k := range bad {
		delete(out, k)
	}
	return out
}

// moduleAliases joins the Resource pairs of the module that holds requestFile (its Resources folder, next to Requests).
func moduleAliases(requestFile string) map[string]string {
	dir := filepath.Join(filepath.Dir(filepath.Dir(requestFile)), "Resources")
	files, _ := filepath.Glob(filepath.Join(dir, "*.php"))
	out, bad := map[string]string{}, map[string]bool{}
	for _, f := range files {
		if fi, err := os.Lstat(f); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for k, v := range resourceAliases(blankComments(string(raw), true)) {
			if prev, seen := out[k]; seen && prev != v {
				bad[k] = true
			}
			out[k] = v
		}
	}
	for k := range bad {
		delete(out, k)
	}
	return out
}

// limitLines compares the max: of the rules with the columns of table (args table, else the table of the first unique rule).
// Only a wrong argument is an error: the rest of contract reads code, so a database that fails costs this line and nothing else.
func (c *Tool) limitLines(ctx context.Context, args map[string]any, rs ruleSet) ([]string, error) {
	table := strings.TrimSpace(input.Str(args, "table"))
	if table == "" {
		table = rs.table
	}
	if table == "" {
		return []string{"limits: no table in the rules (no unique:); pass table to compare max: with the columns"}, nil
	}
	if !db.ValidName.MatchString(table) {
		return nil, fmt.Errorf("the table name %q is not valid: letters, digits and _ only", table)
	}
	if c.Src == nil || c.Src.URL == "" {
		return []string{fmt.Sprintf("limits %s: WEBSCOPE_DB_URL is not set, so max: is not compared with the columns", table)}, nil
	}
	alias, err := limitAliases(args, moduleAliases(rs.file))
	if err != nil {
		return nil, err
	}
	notCompared := func(err error) []string {
		return []string{fmt.Sprintf("limits %s: not compared: %s", table, strings.Join(strings.Fields(err.Error()), " "))}
	}
	tenant, _ := args["tenant"].(string)
	conn, driver, err := c.Src.Open(ctx, tenant)
	if err != nil {
		return notCompared(err), nil
	}
	ctx, cancel := context.WithTimeout(ctx, db.QueryTimeout)
	defer cancel()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: db.For(driver).ReadOnly()})
	if err != nil {
		return notCompared(err), nil
	}
	defer tx.Rollback()
	list, err := tableColumns(ctx, tx, driver, table)
	if err != nil {
		return notCompared(withTenantHint(err, args)), nil
	}
	if len(list) == 0 {
		return []string{fmt.Sprintf("limits %s: the table has no columns or does not exist; pass table", table)}, nil
	}
	switch {
	case supportsLimits(driver):
	case driver == "sqlite":
		return []string{fmt.Sprintf("limits %s: sqlite does not enforce column lengths", table)}, nil
	default:
		return []string{fmt.Sprintf("limits %s: column lengths are compared only on MySQL, PostgreSQL and SQL Server (this is %s)", table, driver)}, nil
	}
	cols := map[string]string{}
	for _, k := range list {
		cols[k.name] = k.kind
	}
	return limitSummary(table, driver, rs.rules, cols, alias), nil
}

// supportsLimits reports whether driver enforces declared character column lengths we compare against validation rules.
func supportsLimits(driver string) bool {
	return driver == "mysql" || driver == "postgres" || driver == "sqlserver"
}

// limitAliases is the Resource pairs with the caller's map {field: column} on top: the map is for a field whose JSON name the
// Resource gives differently (name sent, title read). Both sides must be plain names.
func limitAliases(args map[string]any, fromResource map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range fromResource {
		out[k] = v
	}
	raw, given := args["map"]
	if !given || raw == nil {
		return out, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("map must be an object {field: column}")
	}
	for k, v := range m {
		col, ok := v.(string)
		if !ok || !db.ValidName.MatchString(k) || !db.ValidName.MatchString(col) {
			return nil, fmt.Errorf("map %q: field and column must be names (letters, digits and _)", k)
		}
		out[k] = col
	}
	return out, nil
}

// limitSummary is the limits block: how many text rules met a column of the same name, the ones that let through more than it
// holds, and the ones that are not columns, so "all fit" never hides that nothing was compared.
func limitSummary(table, driver string, rules []rule, cols, alias map[string]string) []string {
	var text, missing, viaRes, unread []string
	for _, r := range rules {
		if !r.str || r.listed {
			continue
		}
		text = append(text, r.name)
		col, via := columnFor(r.name, cols, alias)
		if col == "" {
			missing = append(missing, r.name)
			continue
		}
		if via {
			viaRes = append(viaRes, r.name+"->"+col)
		}
		if r.unread && columnLimit(driver, cols[col]) > 0 {
			unread = append(unread, r.name)
		}
	}
	compared := len(text) - len(missing)
	switch {
	case len(text) == 0:
		return []string{fmt.Sprintf("limits %s: no text rules to compare", table)}
	case compared == 0:
		return []string{fmt.Sprintf("limits %s: none of the %d text rules is a column of %s (pass table, or the values are stored elsewhere); nothing compared", table, len(text), table)}
	}
	head := fmt.Sprintf("limits %s: %d of %d text rules compared with their column", table, compared, len(text))
	if len(viaRes) > 0 {
		head += fmt.Sprintf(" (%d through a Resource or map: %s)", len(viaRes), strings.Join(viaRes, ", "))
	}
	head += "; "
	gaps := limitGaps(driver, rules, cols, alias)
	switch {
	case len(gaps) > 0:
		head += fmt.Sprintf("%d let through more than the column holds", len(gaps))
	case len(unread) > 0:
		head += "no gap in the ones read"
	default:
		head += "all fit"
	}
	if len(unread) > 0 {
		head += "; limit not readable: " + strings.Join(unread, ", ")
	}
	if len(missing) > 0 {
		head += "; not columns: " + strings.Join(missing, ", ")
	}
	return append([]string{head}, prefixAll("  ", gaps)...)
}

func prefixAll(p string, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = p + l
	}
	return out
}
