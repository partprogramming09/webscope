package code

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxSnapRows  = 2000 // rows kept per snapshot
	maxSnapshots = 20
	maxSnapCell  = 4096 // bytes of a value kept whole
)

var snapName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// snapshot is a query and the rows it returned, by key. NULL is kept as \N (shortcut: a text value that is exactly \N is read as NULL).
type snapshot struct {
	sql, key, tenant string
	cols             []string
	rows             map[string][]string
}

// rawCell is a value as text, whole: \N for NULL.
func rawCell(v any) string {
	switch x := v.(type) {
	case nil:
		return `\N`
	case []byte:
		return capCell(string(x))
	case time.Time:
		return x.Format(time.RFC3339Nano)
	}
	return capCell(fmt.Sprint(v))
}

// capCell keeps a value of up to maxSnapCell bytes as it is; a longer one is cut and ends with the hash of the whole, so a change anywhere in it
// still changes what is kept while 2000 rows of LONGTEXT cannot fill the memory.
func capCell(s string) string {
	if len(s) <= maxSnapCell {
		return s
	}
	n := maxSnapCell
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return fmt.Sprintf("%s…#%x", s[:n], sha256.Sum256([]byte(s)))
}

// readAll checks a statement under the guard of the source's engine, runs it read-only and returns it checked with its columns and rows; more than
// maxSnapRows is an error, not a partial snapshot.
func (c *Tool) readAll(ctx context.Context, raw, tenant string) (string, []string, [][]string, error) {
	stmt, err := c.Src.Check(raw)
	if err != nil {
		return "", nil, nil, err
	}
	cols, rows, err := c.readChecked(ctx, stmt, tenant)
	return stmt, cols, rows, err
}

func (c *Tool) readChecked(ctx context.Context, stmt, tenant string) ([]string, [][]string, error) {
	conn, driver, err := c.Src.Open(ctx, tenant)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, db.QueryTimeout)
	defer cancel()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: db.For(driver).ReadOnly()})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, stmt)
	if err != nil {
		return nil, nil, c.Src.Annotate(ctx, conn, driver, stmt, tenant, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	var out [][]string
	norm := db.For(driver).Normalizer(rows)
	vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if len(out) == maxSnapRows {
			return nil, nil, fmt.Errorf("more than %d rows: add a WHERE to keep fewer", maxSnapRows)
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, err
		}
		r := make([]string, len(cols))
		for i, v := range vals {
			r[i] = rawCell(norm(i, v))
		}
		out = append(out, r)
	}
	return cols, out, rows.Err()
}

// keyCols splits key into its column names: one, or several separated by commas.
func keyCols(key string) []string {
	var out []string
	for _, k := range strings.Split(key, ",") {
		out = append(out, strings.TrimSpace(k))
	}
	return out
}

// keyed indexes rows by the key columns; the key of a row is the values of those columns joined with |.
func keyed(cols []string, rows [][]string, key string) (map[string][]string, error) {
	var at []int
	for _, k := range keyCols(key) {
		i := slices.Index(cols, k)
		if i < 0 {
			return nil, fmt.Errorf("the key %q is not a column of the query (%s)", k, strings.Join(cols, ", "))
		}
		at = append(at, i)
	}
	out := make(map[string][]string, len(rows))
	for _, r := range rows {
		var parts []string
		for _, i := range at {
			parts = append(parts, r[i])
		}
		id := strings.Join(parts, "|")
		if _, dup := out[id]; dup {
			return nil, fmt.Errorf("the key %s is not unique (the value %q repeats): choose another with key, or several columns separated by commas. %s", key, input.Show(id), candidateKey(cols, rows))
		}
		out[id] = r
	}
	return out, nil
}

// candidateKey names a column whose values are all different and not empty in rows, or a pair of columns that are together, or says that none is.
func candidateKey(cols []string, rows [][]string) string {
	distinct := func(at ...int) bool {
		seen := make(map[string]bool, len(rows))
		for _, r := range rows {
			var parts []string
			for _, i := range at {
				if r[i] == "" || r[i] == `\N` {
					return false
				}
				parts = append(parts, r[i])
			}
			k := strings.Join(parts, "\x00")
			if seen[k] {
				return false
			}
			seen[k] = true
		}
		return true
	}
	var one []string
	for i, c := range cols {
		if distinct(i) {
			one = append(one, c)
		}
	}
	if len(one) > 0 {
		return "Candidate keys in this result (all different): " + strings.Join(one[:min(len(one), 5)], ", ") + "."
	}
	if len(cols) <= 12 {
		for i := range cols {
			for j := i + 1; j < len(cols); j++ {
				if distinct(i, j) {
					return "No single column is unique; together these are: key \"" + cols[i] + "," + cols[j] + "\"."
				}
			}
		}
	}
	return "No column or pair of columns of this result is unique: compare by COUNT(*) before and after."
}

func (c *Tool) snapSave(ctx context.Context, args map[string]any) (string, error) {
	name := input.Str(args, "name")
	if !snapName.MatchString(name) {
		return "", fmt.Errorf("the snapshot name %q is not valid: letters, digits, _ and - up to 40", name)
	}
	tenant := input.Str(args, "tenant")
	stmt, cols, rows, err := c.readAll(ctx, input.Str(args, "sql"), tenant)
	if err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "", errors.New("the query returns no columns")
	}
	key := input.Str(args, "key")
	if key == "" {
		key = cols[0]
	}
	by, err := keyed(cols, rows, key)
	if err != nil {
		return "", err
	}
	c.snapMu.Lock()
	defer c.snapMu.Unlock()
	if _, ok := c.snaps[name]; !ok && len(c.snaps) >= maxSnapshots {
		return "", fmt.Errorf("%d snapshots are kept already: reuse a name", maxSnapshots)
	}
	if c.snaps == nil {
		c.snaps = map[string]*snapshot{}
	}
	c.snaps[name] = &snapshot{stmt, key, tenant, cols, by}
	return fmt.Sprintf("snap «%s»: %d rows saved, key %s, kept in memory. Next: do the action on the screen, then snap_diff {name}.", name, len(rows), key), nil
}

// val is a value for the answer: ” for an empty text, one line, 40 characters at most.
func val(s string) string {
	if s == "" {
		return "''"
	}
	return input.Show(strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s))
}

func (c *Tool) snapDiff(ctx context.Context, args map[string]any) (string, error) {
	name := input.Str(args, "name")
	c.snapMu.Lock()
	s, ok := c.snaps[name]
	var known []string
	for n := range c.snaps {
		known = append(known, n)
	}
	c.snapMu.Unlock()
	if !ok {
		slices.Sort(known)
		return "", fmt.Errorf("no snapshot named %q (kept: %s)", name, strings.Join(known, ", "))
	}
	_, cols, rows, err := c.readAll(ctx, s.sql, s.tenant)
	if err != nil {
		return "", err
	}
	if !slices.Equal(cols, s.cols) {
		return "", errors.New("the columns of the query changed since the snapshot")
	}
	now, err := keyed(cols, rows, s.key)
	if err != nil {
		return "", err
	}
	var changed, gone, added []string
	for _, k := range slices.Sorted(mapKeys(s.rows)) {
		a, still := now[k]
		if !still {
			gone = append(gone, "deleted "+val(k))
			continue
		}
		var d []string
		for i, col := range cols {
			if s.rows[k][i] != a[i] {
				d = append(d, fmt.Sprintf("%s %s → %s", col, val(s.rows[k][i]), val(a[i])))
			}
		}
		if len(d) > 0 {
			changed = append(changed, fmt.Sprintf("changed %s: %s", val(k), strings.Join(d, ", ")))
		}
	}
	for _, k := range slices.Sorted(mapKeys(now)) {
		if _, was := s.rows[k]; was {
			continue
		}
		var d []string
		for i, col := range cols {
			if !slices.Contains(keyCols(s.key), col) && len(d) < 6 {
				d = append(d, col+"="+val(now[k][i]))
			}
		}
		added = append(added, fmt.Sprintf("new %s: %s", val(k), strings.Join(d, ", ")))
	}
	head := fmt.Sprintf("snap «%s»: %d rows before, %d now", name, len(s.rows), len(now))
	all := append(append(changed, gone...), added...)
	if len(all) == 0 {
		return head + ": no changes", nil
	}
	return capOutHint(head+"\n"+strings.Join(all, "\n"), "take the snap with a WHERE or fewer columns"), nil
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
