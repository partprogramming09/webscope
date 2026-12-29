package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/partprogramming09/webscope/internal/input"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	mssql "github.com/microsoft/go-mssqldb"
	_ "modernc.org/sqlite"
)

const (
	defaultLimit = 50
	maxLimit     = 500
	maxCell      = 200 // runes in one cell
	QueryTimeout = 15 * time.Second
)

// Source is the database named by WEBSCOPE_DB_URL, opened the first time a query needs it.
type Source struct {
	URL         string
	TenantQuery string
	mu          sync.Mutex
	fmu         sync.Mutex // guards form, which Tenancy finds with the central connection
	form        string
	dbs         map[string]*sql.DB // by database name; "" is the one in the URL
	driver      string
}

// QueryArgs are the arguments of the query tool.
type QueryArgs struct {
	SQL    string `json:"sql" jsonschema:"one read-only statement"`
	Tenant string `json:"tenant,omitempty" jsonschema:"tenant host or name; omit for the URL's database"`
	Limit  int    `json:"limit,omitempty" jsonschema:"rows, default 50, max 500"`
}

// HynTenantQuery is the default way to find a tenant's database: Hyn Tenancy keeps it in websites.uuid. WEBSCOPE_TENANT_QUERY replaces it.
const HynTenantQuery = `SELECT w.uuid, w.managed_by_database_connection FROM hostnames h JOIN websites w ON w.id = h.website_id WHERE h.fqdn = ? AND h.deleted_at IS NULL AND w.deleted_at IS NULL`

// conn returns the connection to database, opened the first time; "" is the database in the URL.
func (s *Source) conn(database string) (*sql.DB, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if db, ok := s.dbs[database]; ok {
		return db, s.driver, nil
	}
	raw, key := s.URL, database
	if s.TemplateInUserinfo() { // Redact only knows the password as written, so a {tenant} in it would leak the real one
		return nil, "", errors.New("WEBSCOPE_DB_URL has {tenant} in the user or password")
	}
	if s.Template() { // no central database: the tenant is the name in the URL, and nothing else may reach a connection
		switch {
		case database == "":
			return nil, "", errNoTenantForTemplate
		case !ValidTenant(database):
			return nil, "", fmt.Errorf("%q is not a valid tenant name (letters, digits, _ and -; at most 64 bytes; not starting with -)", database)
		}
		raw, database = strings.ReplaceAll(raw, templateMark, database), ""
	}
	db, driver, err := openDB(raw, database)
	if err != nil {
		return nil, "", err
	}
	if s.dbs == nil {
		s.dbs = map[string]*sql.DB{}
	}
	if key != "" {
		s.evictTenantConns()
	}
	s.dbs[key], s.driver = db, driver
	return db, driver, nil
}

// maxTenantConns bounds the pools kept besides the URL's own: any valid name opens one, so a caller cycling names would never stop.
const maxTenantConns = 16

// evictTenantConns closes tenant pools until there is room for one more. A query running on an evicted pool may fail; the next call reopens it.
func (s *Source) evictTenantConns() {
	for len(s.dbs) > maxTenantConns {
		for k, d := range s.dbs {
			if k != "" {
				d.Close()
				delete(s.dbs, k)
				break
			}
		}
	}
}

// TemplateInUserinfo is true when {tenant} sits in the user or password: the text before the last @ of the authority.
func (s *Source) TemplateInUserinfo() bool {
	_, rest, ok := strings.Cut(s.URL, "://")
	if !ok {
		return false
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	i := strings.LastIndex(rest, "@")
	return i >= 0 && strings.Contains(rest[:i], templateMark)
}

// Ping runs SELECT 1 on the URL's database: nil when it answers, else the error as the driver gave it (it may carry the password: redact before showing).
func (s *Source) Ping(ctx context.Context) error {
	conn, _, err := s.conn("")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	var one int
	return conn.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// Open is the connection to the URL's database, or to the database of tenant (an fqdn) found in the central one.
func (s *Source) Open(ctx context.Context, tenant string) (*sql.DB, string, error) {
	if s.Template() {
		return s.conn(tenant)
	}
	db, driver, err := s.conn("")
	if err != nil || tenant == "" {
		return db, driver, err
	}
	lookup, err := s.lookupQuery(ctx, driver)
	if err != nil {
		return nil, "", err
	}
	name, err := tenantDatabase(ctx, db, driver, lookup, tenant)
	if err != nil {
		return nil, "", err
	}
	return s.conn(name)
}

// TenantNames are up to 4 host names of the tenants in the central database (Hyn Tenancy or stancl), or none when it cannot tell: with a TenantQuery of its own the
// layout is not known.
func (s *Source) TenantNames(ctx context.Context) []string {
	rows, cancel := s.hostRows(ctx, 4)
	if rows == nil {
		return nil
	}
	defer cancel()
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	return names
}

// hostRows reads up to n host names from the central database: hostnames.fqdn (Hyn Tenancy) or domains.domain (stancl). It is nil for the other forms, which
// do not say where the names are. The caller closes the rows and calls cancel.
func (s *Source) hostRows(ctx context.Context, n int) (*sql.Rows, context.CancelFunc) {
	form := s.Tenancy(ctx)
	if form != TenancyHyn && form != TenancyStancl {
		return nil, nil
	}
	db, driver, err := s.conn("")
	if err != nil {
		return nil, nil
	}
	cols, from := "fqdn", "hostnames WHERE deleted_at IS NULL ORDER BY id"
	if form == TenancyStancl {
		cols, from = "d.domain", "domains d JOIN tenants t ON t.id = d.tenant_id ORDER BY d.id"
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	rows, err := db.QueryContext(ctx, For(driver).Select(n, cols, from))
	if err != nil {
		cancel()
		return nil, nil
	}
	return rows, cancel
}

// OnlyTenant is the host name of the tenant when the central database (Hyn Tenancy) has exactly one, or "" when it has none, several, or cannot tell.
func (s *Source) OnlyTenant(ctx context.Context) string {
	rows, cancel := s.hostRows(ctx, 2)
	if rows == nil {
		return ""
	}
	defer cancel()
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

// TenantHint is what to add to the error of a call with no tenant when a table is missing: the tables of the app are in the tenant's database, with the host
// names of the central one. It is "" with a tenant and for any other error.
func (s *Source) TenantHint(ctx context.Context, msg, tenant string) string {
	if tenant != "" || !(strings.Contains(msg, "Error 1146") || strings.Contains(msg, "no such table") || strings.Contains(msg, "SQLSTATE 42P01") || strings.Contains(msg, "Invalid object name")) {
		return ""
	}
	if s.Tenancy(ctx) == TenancyNone { // one database for all: there is no tenant to pass
		return ""
	}
	hint := "; the call named no tenant, so it read the central database: pass tenant to read the one of the app"
	if names := s.TenantNames(ctx); len(names) > 0 {
		hint += " (host names: " + strings.Join(names, ", ") + ")"
	}
	return hint
}

// Check is CheckSQLFor with the engine the URL names, known before any connection: the text is read under PostgreSQL's or T-SQL's rules only when that engine
// will run it, and under the blind MySQL-and-SQLite pair otherwise. Every read of user SQL goes through it.
func (s *Source) Check(stmt string) (string, error) {
	driver := ""
	if l := strings.ToLower(s.URL); strings.HasPrefix(l, "postgres://") || strings.HasPrefix(l, "postgresql://") {
		driver = "postgres"
	} else if strings.HasPrefix(l, "sqlserver://") || strings.HasPrefix(l, "mssql://") {
		driver = "sqlserver"
	}
	return CheckSQLFor(driver, stmt)
}

// Answer checks the statement, runs it and returns the text for the agent; no error text carries the password of the URL.
func (s *Source) Answer(ctx context.Context, in QueryArgs) (string, error) {
	pw := Password(s.URL)
	fail := func(err error) (string, error) { return "", errors.New(Redact(err.Error(), pw)) }
	stmt, err := s.Check(in.SQL)
	if err != nil {
		return fail(err)
	}
	db, driver, err := s.Open(ctx, in.Tenant)
	if err != nil {
		return fail(err)
	}
	out, err := runQuery(ctx, db, driver, stmt, rowLimit(in.Limit))
	if err != nil {
		return "", s.Annotate(ctx, db, driver, stmt, in.Tenant, err)
	}
	return out, nil
}

// QueryError is the failure of a statement that reached the database; Tenant is the one the call named.
type QueryError struct{ Msg, Tenant string }

func (e *QueryError) Error() string { return e.Msg }

// Annotate turns the error of a statement run on conn into a QueryError: the text gains the real columns or the tenant hint, and loses the URL password.
func (s *Source) Annotate(ctx context.Context, conn *sql.DB, driver, stmt, tenant string, err error) error {
	msg := err.Error() + tableHint(ctx, conn, driver, err.Error()) + columnHint(ctx, conn, driver, stmt, err.Error()) + s.TenantHint(ctx, err.Error(), tenant)
	return &QueryError{Msg: Redact(msg, Password(s.URL)), Tenant: tenant}
}

var (
	fromTable   = regexp.MustCompile("(?i)\\b(?:from|join)\\s+((?:[`\"]?[\\p{L}\\p{N}_$]+[`\"]?\\.)?[`\"]?[\\p{L}\\p{N}_$]+[`\"]?)")
	badColumn   = regexp.MustCompile(`Unknown column '([^']+)'|no such column: (\S+)|column "([^"]+)" does not exist|Invalid column name '([^']+)'`)
	maxHintCols = 40 // column names shown in all, spread over the tables
	maxHintTabs = 5
)

// columnHint is the text appended to an unknown-column or unknown-table error: the real columns of the tables in the statement's FROM and JOIN
// that exist, those that resemble the missing column first. "" when the error is another one or no table is found; commas in FROM are not read.
func columnHint(ctx context.Context, db *sql.DB, driver, stmt, msg string) string {
	if !strings.Contains(msg, "Error 1054") && !strings.Contains(msg, "no such column") && !strings.Contains(msg, "Error 1146") && !strings.Contains(msg, "no such table") && !strings.Contains(msg, "SQLSTATE 42703") && !strings.Contains(msg, "SQLSTATE 42P01") && !strings.Contains(msg, "Invalid column name") && !strings.Contains(msg, "Invalid object name") {
		return ""
	}
	want := ""
	if m := badColumn.FindStringSubmatch(msg); m != nil {
		want = strings.ToLower(m[1] + m[2] + m[3] + m[4])
		want = want[strings.LastIndex(want, ".")+1:]
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	q := For(driver).Columns()
	var names, parts, every []string
	for _, m := range fromTable.FindAllStringSubmatch(stmt, -1) {
		if name := strings.Trim(m[1][strings.LastIndex(m[1], ".")+1:], "`\""); !slices.Contains(names, name) && len(names) < maxHintTabs {
			names = append(names, name)
		}
	}
	for _, name := range names {
		rows, err := db.QueryContext(ctx, q, name)
		if err != nil {
			continue
		}
		var near, rest []string
		for rows.Next() {
			var c string
			if rows.Scan(&c) != nil {
				break
			}
			if l := strings.ToLower(c); want != "" && (strings.Contains(l, want) || strings.Contains(want, l)) {
				near = append(near, c)
			} else {
				rest = append(rest, c)
			}
		}
		rows.Close()
		every = append(every, near...)
		every = append(every, rest...)
		cols := append(near, rest...)
		if len(cols) == 0 {
			continue
		}
		if room := max(10, maxHintCols/len(names)); len(cols) > room {
			cols = append(cols[:room], "…")
		}
		parts = append(parts, name+"("+strings.Join(cols, ", ")+")")
	}
	if len(parts) == 0 {
		return ""
	}
	return closest(want, every) + ". Columns of the tables in FROM/JOIN: " + strings.Join(parts, "; ")
}

var badTable = regexp.MustCompile(`Table '(?:[^'.]*\.)?([^']+)' doesn't exist|no such table: (\S+)|relation "(?:[^".]*\.)?([^"]+)" does not exist|Invalid object name '(?:[^'.]*\.)*([^']+)'`)

const maxHintPrefixTables = 15

// tableHint is the text appended to an unknown-table error: the nearest existing table and the tables that share the missing one's prefix up to its first
// underscore. "" when the error is another one or nothing is close.
func tableHint(ctx context.Context, db *sql.DB, driver, msg string) string {
	m := badTable.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	want := strings.ToLower(m[1] + m[2] + m[3] + m[4])
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	rows, err := db.QueryContext(ctx, For(driver).Tables())
	if err != nil {
		return ""
	}
	defer rows.Close()
	var every, same []string
	prefix, _, ok := strings.Cut(want, "_")
	for rows.Next() {
		var n string
		if rows.Scan(&n) != nil {
			break
		}
		every = append(every, n)
		if ok && strings.HasPrefix(strings.ToLower(n), prefix+"_") && len(same) < maxHintPrefixTables {
			same = append(same, n)
		}
	}
	out := closest(want, every)
	if len(same) > 0 {
		out = strings.TrimSuffix(out, ".") + map[bool]string{true: " ", false: ". "}[strings.HasSuffix(out, "?")] + "Tables with prefix «" + prefix + "_»: " + strings.Join(same, ", ")
	}
	return out
}

// closest is ". Did you mean «col»?" for the column nearest to want (a few edits away, or the only one that contains it or is contained in it), "" when none is close.
func closest(want string, cols []string) string {
	if want == "" {
		return ""
	}
	best, bestD, within := "", 1<<30, []string{}
	for _, c := range cols {
		l := strings.ToLower(c)
		if strings.Contains(l, want) || strings.Contains(want, l) {
			within = append(within, c)
		}
		if d := editDistance(want, l); d < bestD {
			best, bestD = c, d
		}
	}
	if bestD <= max(2, len(want)/4) && bestD < len([]rune(want)) {
		return ". Did you mean «" + best + "»?"
	}
	if len(within) == 1 {
		return ". Did you mean «" + within[0] + "»?"
	}
	return ""
}

// editDistance is the Levenshtein distance between a and b, in letters.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cur := row[j]
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			row[j] = min(row[j]+1, row[j-1]+1, prev+cost)
			prev = cur
		}
	}
	return row[len(y)]
}

// openDB opens mysql://user:password@host:port/db, postgres://user:password@host:port/db, sqlserver://user:password@host:1433?database=db or sqlite:///path/to/file.db. The SQLite
// file is opened with query_only on. A non-empty database replaces the one in the URL: the MySQL database name, the PostgreSQL schema (search_path), the SQL Server database
// (a connection parameter) or the SQLite file <database>.db in the same folder.
func openDB(raw, database string) (*sql.DB, string, error) {
	if raw == "" {
		return nil, "", errors.New("WEBSCOPE_DB_URL is not set")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, "", errors.New("WEBSCOPE_DB_URL is not a valid URL")
	}
	switch u.Scheme {
	case "mysql":
		cfg := mysql.NewConfig()
		cfg.User = u.User.Username()
		cfg.Passwd, _ = u.User.Password()
		cfg.Net, cfg.Addr, cfg.DBName = "tcp", u.Host, strings.TrimPrefix(u.Path, "/")
		if database != "" {
			cfg.DBName = database
		}
		cfg.Timeout, cfg.ReadTimeout = 5*time.Second, QueryTimeout
		c, err := mysql.NewConnector(cfg)
		if err != nil {
			return nil, "", err
		}
		return sql.OpenDB(c), "mysql", nil
	case "postgres", "postgresql":
		cfg, err := pgx.ParseConfig(raw)
		if err != nil { // pgx quotes the URL in its error: say nothing of it, it carries the password
			return nil, "", errors.New("WEBSCOPE_DB_URL is not a valid PostgreSQL URL (postgres://user:password@host:5432/db)")
		}
		cfg.ConnectTimeout = 5 * time.Second
		cfg.RuntimeParams["default_transaction_read_only"] = "on" // the session is read-only; runQuery also opens each query with BEGIN READ ONLY
		cfg.RuntimeParams["standard_conforming_strings"] = "on"   // the guard reads 'a\b' without escapes, as the server must
		cfg.RuntimeParams["statement_timeout"] = strconv.Itoa(int(QueryTimeout.Milliseconds()))
		if database != "" { // a tenant is a schema: the server sets it, the statement of the user never does
			if !ValidTenant(database) {
				return nil, "", errors.New("the schema name of the tenant is not valid")
			}
			cfg.RuntimeParams["search_path"] = `"` + strings.ReplaceAll(database, `"`, `""`) + `"`
		}
		return sql.OpenDB(stdlib.GetConnector(*cfg)), "postgres", nil
	case "sqlserver", "mssql":
		q := u.Query()
		if database != "" { // a tenant is a database, chosen by the connection and never by a USE the statement of the user could not reach
			if !ValidTenant(database) {
				return nil, "", errors.New("the database name of the tenant is not valid")
			}
			q.Set("database", database)
		}
		for k, v := range map[string]string{"connection timeout": "5", "dial timeout": "5"} {
			if !q.Has(k) {
				q.Set(k, v)
			}
		}
		u.Scheme, u.RawQuery = "sqlserver", q.Encode()
		c, err := mssql.NewConnector(u.String())
		if err != nil { // the driver may quote the URL in its error: say nothing of it, it carries the password
			return nil, "", errors.New("WEBSCOPE_DB_URL is not a valid SQL Server URL (sqlserver://user:password@host:1433?database=db)")
		}
		return sql.OpenDB(c), "sqlserver", nil
	case "sqlite":
		path := u.Host + u.Path
		if database != "" {
			path = filepath.Join(filepath.Dir(path), database+".db")
		}
		db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)") // mode=ro: the file is never written or created
		return db, "sqlite", err
	}
	return nil, "", fmt.Errorf("unsupported database URL scheme %q: use mysql or sqlite, postgres or sqlserver", u.Scheme)
}

// Password is the password inside a database URL, or "". The {tenant} mark of a template is read as a name.
func Password(raw string) string {
	if u, err := url.Parse(strings.ReplaceAll(raw, templateMark, "x")); err == nil && u.User != nil {
		pw, _ := u.User.Password()
		return pw
	}
	return ""
}

// Redact hides every occurrence of secret in msg.
func Redact(msg, secret string) string {
	if secret == "" {
		return msg
	}
	return strings.ReplaceAll(msg, secret, "***")
}

// rowLimit is the number of rows to show: the default when n is not positive, never more than maxLimit.
func rowLimit(n int) int {
	switch {
	case n <= 0:
		return defaultLimit
	case n > maxLimit:
		return maxLimit
	}
	return n
}

// runQuery runs one checked statement in a read-only transaction that is always rolled back (the second layer after CheckSQL: on MySQL the
// transaction is READ ONLY, on SQLite the file is opened with query_only) and returns a TSV table with a header and a closing line that says
// whether rows were left out.
func runQuery(ctx context.Context, db *sql.DB, driver, stmt string, limit int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: For(driver).ReadOnly()})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, stmt)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	norm := For(driver).Normalizer(rows)
	var b strings.Builder
	header := strings.Join(cols, "\t") // every column name stays: the values are positional; only an absurd header is cut
	if len(header) > input.MaxAnswer/2 {
		n := input.MaxAnswer / 2
		for n > 0 && !utf8.RuneStart(header[n]) {
			n--
		}
		header = header[:n] + "…"
	}
	b.WriteString(header + "\n")
	vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	n, more, cut, width := 0, false, false, cellLimit(stmt)
	for rows.Next() {
		if n == limit {
			more = true
			break
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", err
		}
		cells := make([]string, len(cols))
		for i, v := range vals {
			cells[i] = cellUpTo(norm(i, v), width)
		}
		row := strings.Join(cells, "\t") + "\n"
		if b.Len()+len(row) > input.MaxAnswer {
			if n == 0 { // the first row alone is too big: show its start rather than nothing, and never more than input.MaxAnswer
				room := max(0, input.MaxAnswer-b.Len())
				for room > 0 && !utf8.RuneStart(row[room]) {
					room--
				}
				b.WriteString(row[:room] + "\n")
				n++
			}
			cut = true
			break
		}
		b.WriteString(row)
		n++
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	switch {
	case cut:
		fmt.Fprintf(&b, "(%d rows shown, cut at %d bytes: select fewer columns or add WHERE)", n, input.MaxAnswer)
	case more:
		fmt.Fprintf(&b, "(%d rows shown, more exist: add WHERE or select fewer rows)", n)
	default:
		fmt.Fprintf(&b, "(%d rows)", n)
	}
	return b.String(), nil
}

// maxDefinition is the cell of a SHOW CREATE, in runes: the answer is that one text, and the byte cap of an answer still rules.
const maxDefinition = 6000

var showCreate = regexp.MustCompile(`(?i)^\s*show\s+create\s`)

// cellLimit is how many runes of each cell the answer of stmt shows.
func cellLimit(stmt string) int {
	if showCreate.MatchString(stmt) {
		return maxDefinition
	}
	return maxCell
}

// cell is one value as text, at most maxCell runes.
func cell(v any) string { return cellUpTo(v, maxCell) }

// cellUpTo is one value as text: \N for NULL, no tabs or line breaks, at most limit runes.
func cellUpTo(v any, limit int) string {
	var s string
	switch x := v.(type) {
	case nil:
		return `\N`
	case []byte:
		if !utf8.Valid(x) {
			return fmt.Sprintf("<binary %d bytes>", len(x))
		}
		s = string(x)
	case time.Time:
		s = x.Format("2006-01-02 15:04:05")
	default:
		s = fmt.Sprint(x)
	}
	if len(s) > 4*limit { // cut before the conversion: a 60 MB value must not cost 240 MB of runes
		n := 4 * limit
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
	}
	s = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s)
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit]) + "…"
	}
	return s
}

var writeVerb = regexp.MustCompile(`(?i)must start with .* not "(insert|update|delete|replace|create|alter|drop|truncate|merge|call|grant|revoke)"`)

// ConnKind sorts a failure of the connection into db_env (the URL is missing or malformed), db_conn (nothing answers at the address) or db_perm (the user was refused); "" when the message is none of them.
func ConnKind(msg string) string {
	switch {
	case strings.Contains(msg, "WEBSCOPE_DB_URL is not"):
		return "db_env"
	case strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") || (strings.Contains(msg, "dial tcp") && strings.Contains(msg, "i/o timeout")):
		return "db_conn" // a read that timed out (no "dial tcp") is a slow query, not a host that does not answer
	case strings.Contains(msg, "Error 1045") || strings.Contains(msg, "SQLSTATE 28P01") || strings.Contains(msg, "SQLSTATE 28000") || strings.Contains(msg, "Login failed for user"):
		return "db_perm" // 1044 is access denied to one database (a tenant's), not a wrong user or password
	}
	return ""
}

// Failure is the text of a failed call: what happened and what to do next. tenant is the one the call named, if any.
func Failure(err error, tenant string) string {
	next := "fix the statement or the connection (WEBSCOPE_DB_URL) and call again."
	switch msg := err.Error(); {
	case ConnKind(msg) == "db_env":
		next = "set WEBSCOPE_DB_URL to a valid URL of the read-only database (mysql://user:password@host:3306/db, postgres://user:password@host:5432/db) and restart the server; code(doctor) checks the whole setup in one call."
	case ConnKind(msg) == "db_conn":
		next = "the database is not reachable at that address: start it or open its tunnel, check the host and port in WEBSCOPE_DB_URL; code(doctor) checks the setup in one call."
	case ConnKind(msg) == "db_perm":
		next = "the read-only user or its password was refused: check the user and password in WEBSCOPE_DB_URL and that the user may SELECT from this database; code(doctor) checks the setup in one call."
	case strings.Contains(msg, "WEBSCOPE_DB_URL is a template"):
		next = "pass tenant (the name that replaces {tenant})."
	case strings.Contains(msg, "has {tenant} in the user or password"):
		next = "put {tenant} in the database name or the host of WEBSCOPE_DB_URL."
	case strings.Contains(msg, "is not a valid tenant name"):
		next = "pass tenant as the name that replaces {tenant} in WEBSCOPE_DB_URL."
	case strings.Contains(msg, "central database has no tenant tables"):
		next = "this database is not a central one: omit tenant, or set WEBSCOPE_TENANT_QUERY to the query that finds the database of a tenant (one ? for the tenant, one column back)."
	case writeVerb.MatchString(msg) || strings.Contains(msg, " is a write"):
		next = "webscope never writes to the database: make the change through the screen (test rows start with ZZ_) and read the result with query."
	case strings.Contains(msg, "Error 1054") || strings.Contains(msg, "no such column") || strings.Contains(msg, "SQLSTATE 42703") || strings.Contains(msg, "Invalid column name"):
		next = "that column does not exist: code(fields {table}) or SHOW COLUMNS FROM table lists the real ones; then call again."
	case strings.Contains(msg, "Error 1146") || strings.Contains(msg, "no such table") || strings.Contains(msg, "SQLSTATE 42P01") || strings.Contains(msg, "Invalid object name"):
		next = "that table does not exist: SHOW TABLES LIKE '%word%' lists the tables; then call again."
		if tenant != "" {
			next = "that table does not exist in the database of tenant " + tenant + ": SHOW TABLES LIKE '%word%' lists its tables; a central table is read by calling without tenant."
		}
	}
	return "Failed: " + strings.TrimRight(err.Error(), ". ") + ". Next: " + next
}
