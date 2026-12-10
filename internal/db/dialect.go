package db

import (
	"strconv"
	"strings"
)

// Dialect holds what differs between the engines webscope reads: the catalog queries behind the hints and `code fields`, and how a name is quoted.
// MySQL and SQLite produce the same SQL as before the type existed.
type Dialect struct{ driver string }

// For is the dialect of a driver name as openDB returns it: "mysql", "sqlite" or "postgres".
func For(driver string) Dialect { return Dialect{driver} }

// ReadOnly says whether the transaction asks the engine for READ ONLY. SQLite is read-only because its file is opened with query_only.
func (d Dialect) ReadOnly() bool { return d.driver == "mysql" || d.driver == "postgres" }

// Columns is the query that lists the columns of the table given as its one argument.
func (d Dialect) Columns() string {
	switch d.driver {
	case "mysql":
		return "SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION"
	case "postgres":
		return "SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 ORDER BY ordinal_position"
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
	}
	return "SELECT name FROM sqlite_master WHERE type IN ('table','view') ORDER BY name"
}

// Fields is the query behind `code fields`: one row per column of table (a ValidName). MySQL answers SHOW COLUMNS (6 columns), SQLite
// PRAGMA table_info (6 columns), PostgreSQL name, type, is_nullable and default.
func (d Dialect) Fields(table string) string {
	switch d.driver {
	case "mysql":
		return "SHOW COLUMNS FROM `" + table + "`"
	case "postgres":
		return "SELECT column_name, data_type, is_nullable, column_default FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = '" + table + "' ORDER BY ordinal_position"
	}
	return "PRAGMA table_info(`" + table + "`)"
}

// Quote writes an identifier (a ValidName) quoted for the engine.
func (d Dialect) Quote(name string) string {
	if d.driver == "postgres" {
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// TextType is the type to CAST a value to for a comparison with ”.
func (d Dialect) TextType() string {
	if d.driver == "postgres" {
		return "TEXT"
	}
	return "CHAR"
}

// Params writes the placeholders of query as the engine wants them: PostgreSQL numbers them ($1…), the others keep "?". A "?" inside a '…' literal or a
// "…" identifier is text, not a placeholder, and stays as it is. Params only receives SQL we built: no comments and no $n of its own.
func (d Dialect) Params(query string) string {
	if d.driver != "postgres" {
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
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}
