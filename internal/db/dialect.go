package db

import (
	"database/sql"
	"strconv"
	"strings"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

// Dialect holds what differs between the engines webscope reads: the catalog queries behind the hints and `code fields`, and how a name is quoted.
// MySQL and SQLite produce the same SQL as before the type existed.
type Dialect struct{ driver string }

// For is the dialect of a driver name as openDB returns it: "mysql", "sqlite", "postgres" or "sqlserver".
func For(driver string) Dialect { return Dialect{driver} }

// ReadOnly says whether the transaction asks the engine for READ ONLY. SQLite is read-only because its file is opened with query_only. SQL Server has
// no read-only transaction and its driver refuses the option ("read-only transactions are not supported"): there the guard, the rollback and a login
// with db_datareader only are the layers.
func (d Dialect) ReadOnly() bool { return d.driver == "mysql" || d.driver == "postgres" }

// Columns is the query that lists the columns of the table given as its one argument.
func (d Dialect) Columns() string {
	switch d.driver {
	case "mysql":
		return "SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION"
	case "postgres":
		return "SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 ORDER BY ordinal_position"
	case "sqlserver":
		return "SELECT COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = SCHEMA_NAME() AND TABLE_NAME = @p1 ORDER BY ORDINAL_POSITION"
	}
	return "SELECT name FROM pragma_table_info(?)"
}

// Tables is the query that lists the tables and views of the current database (PostgreSQL: of the current schema).
func (d Dialect) Tables() string {
	switch d.driver {
	case "mysql":
		return "SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() ORDER BY TABLE_NAME"
	case "postgres":
		return "SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() ORDER BY table_name"
	case "sqlserver":
		return "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_SCHEMA = SCHEMA_NAME() ORDER BY TABLE_NAME"
	}
	return "SELECT name FROM sqlite_master WHERE type IN ('table','view') ORDER BY name"
}

// Fields is the query behind `code fields`: one row per column of table (a ValidName). MySQL answers SHOW COLUMNS (6 columns), SQLite
// PRAGMA table_info (6 columns), PostgreSQL and SQL Server name, type, is_nullable and default.
func (d Dialect) Fields(table string) string {
	switch d.driver {
	case "mysql":
		return "SHOW COLUMNS FROM `" + table + "`"
	case "postgres":
		return "SELECT column_name, CASE WHEN character_maximum_length IS NOT NULL THEN data_type || '(' || character_maximum_length || ')' ELSE data_type END, is_nullable, column_default FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = '" + table + "' ORDER BY ordinal_position"
	case "sqlserver":
		return "SELECT COLUMN_NAME, CASE WHEN CHARACTER_MAXIMUM_LENGTH > 0 THEN DATA_TYPE + '(' + CAST(CHARACTER_MAXIMUM_LENGTH AS VARCHAR(12)) + ')' ELSE DATA_TYPE END, IS_NULLABLE, COLUMN_DEFAULT FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_SCHEMA = SCHEMA_NAME() AND TABLE_NAME = '" + table + "' ORDER BY ORDINAL_POSITION"
	}
	return "PRAGMA table_info(`" + table + "`)"
}

// Quote writes an identifier (a ValidName) quoted for the engine.
func (d Dialect) Quote(name string) string {
	switch d.driver {
	case "postgres":
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	case "sqlserver":
		return "[" + strings.ReplaceAll(name, "]", "]]") + "]"
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// TextType is the type to CAST a value to for a comparison with ”.
func (d Dialect) TextType() string {
	switch d.driver {
	case "postgres":
		return "TEXT"
	case "sqlserver":
		return "NVARCHAR(MAX)" // CHAR would cut a value at 30 characters
	}
	return "CHAR"
}

// Params writes the placeholders of query as the engine wants them: PostgreSQL numbers them ($1…), SQL Server too (@p1…: its driver does not read "?"), the others keep "?". A "?" inside a '…' literal or a
// "…" identifier is text, not a placeholder, and stays as it is. Params only receives SQL we built: no comments and no $n of its own.
func (d Dialect) Params(query string) string {
	prefix := "$"
	switch d.driver {
	case "postgres":
	case "sqlserver":
		prefix = "@p"
	default:
		return query
	}
	var b strings.Builder
	n := 0
	var quote rune
	for _, c := range query {
		switch {
		case quote != 0:
			if c == quote { // a doubled quote closes and reopens: the same state
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '?':
			n++
			b.WriteString(prefix + strconv.Itoa(n))
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

// Select writes "SELECT cols FROM from" with a cap of n rows: LIMIT n at the end for MySQL, SQLite and PostgreSQL, TOP (n) after SELECT for SQL Server.
// from is everything after FROM (the table, WHERE, ORDER BY).
func (d Dialect) Select(n int, cols, from string) string {
	if d.driver == "sqlserver" {
		return "SELECT TOP (" + strconv.Itoa(n) + ") " + cols + " FROM " + from
	}
	return "SELECT " + cols + " FROM " + from + " LIMIT " + strconv.Itoa(n)
}

// Normalizer returns what to apply to the value of column i of rows before it is shown: for SQL Server a uniqueidentifier arrives as 16 bytes in the
// server's order and becomes its canonical text, a bit becomes 1 or 0 and a time or date loses the date or time it does not have. Other engines are untouched.
func (d Dialect) Normalizer(rows *sql.Rows) func(int, any) any {
	same := func(_ int, v any) any { return v }
	if d.driver != "sqlserver" {
		return same
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return same
	}
	return func(i int, v any) any {
		if i >= len(types) {
			return v
		}
		switch x := v.(type) {
		case []byte:
			var u mssql.UniqueIdentifier
			if types[i].DatabaseTypeName() == "UNIQUEIDENTIFIER" && u.Scan(x) == nil {
				return u.String()
			}
		case bool:
			if x {
				return int64(1)
			}
			return int64(0)
		case time.Time:
			switch types[i].DatabaseTypeName() {
			case "TIME":
				return x.Format("15:04:05.9999999")
			case "DATE":
				return x.Format("2006-01-02")
			}
		}
		return v
	}
}

// ScanText reads the current row of rows into cells as text, NULL as not Valid.
func (d Dialect) ScanText(rows *sql.Rows, cells []sql.NullString) error {
	ptrs := make([]any, len(cells))
	if d.driver != "sqlserver" {
		for i := range cells {
			ptrs[i] = &cells[i]
		}
		return rows.Scan(ptrs...)
	}
	vals := make([]any, len(cells))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return err
	}
	norm := d.Normalizer(rows)
	for i, v := range vals {
		if err := cells[i].Scan(norm(i, v)); err != nil {
			return err
		}
	}
	return nil
}
