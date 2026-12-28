package code

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/partprogramming09/webscope/internal/db"
)

// tableStructure reads read-only structural metadata (primary key, unique/regular indexes, outgoing foreign keys and incoming child references)
// for table inside tx. Any catalog query that fails (e.g. restricted permissions) is skipped rather than failing `code fields`.
// Never reads or returns row values.
func tableStructure(ctx context.Context, tx *sql.Tx, driver, table string) []string {
	var keys, fks, refs []string
	switch driver {
	case "sqlite":
		keys, fks, refs = sqliteStructure(ctx, tx, table)
	case "mysql":
		keys, fks, refs = mysqlStructure(ctx, tx, table)
	case "postgres":
		keys, fks, refs = postgresStructure(ctx, tx, table)
	case "sqlserver":
		keys, fks, refs = sqlserverStructure(ctx, tx, table)
	}
	var out []string
	if len(keys) > 0 {
		out = append(out, "keys: "+strings.Join(keys, " · "))
	}
	if len(fks) > 0 {
		out = append(out, "fks: "+strings.Join(fks, ", "))
	}
	if len(refs) > 0 {
		out = append(out, "referenced by: "+strings.Join(refs, ", "))
	}
	return out
}

func sqliteStructure(ctx context.Context, tx *sql.Tx, table string) (keys, fks, refs []string) {
	// Primary key from PRAGMA table_info
	type pkCol struct {
		pos  int
		name string
	}
	var pkCols []pkCol
	if rows, err := tx.QueryContext(ctx, "PRAGMA table_info(`"+table+"`)"); err == nil {
		for rows.Next() {
			var cid, notnull, pk int
			var name, kind string
			var def sql.NullString
			if rows.Scan(&cid, &name, &kind, &notnull, &def, &pk) == nil && pk > 0 {
				pkCols = append(pkCols, pkCol{pk, name})
			}
		}
		rows.Close()
	}
	sort.Slice(pkCols, func(i, j int) bool { return pkCols[i].pos < pkCols[j].pos })
	if len(pkCols) > 0 {
		names := make([]string, len(pkCols))
		for i, c := range pkCols {
			names[i] = c.name
		}
		keys = append(keys, "PK("+strings.Join(names, ", ")+")")
	}

	// Unique and regular indexes from PRAGMA index_list + PRAGMA index_info
	type idxEntry struct {
		name   string
		unique bool
	}
	var idxs []idxEntry
	if rows, err := tx.QueryContext(ctx, "PRAGMA index_list(`"+table+"`)"); err == nil {
		for rows.Next() {
			var seq, unique, partial int
			var name, origin string
			if rows.Scan(&seq, &name, &unique, &origin, &partial) == nil {
				if origin == "pk" {
					continue
				}
				idxs = append(idxs, idxEntry{name, unique == 1})
			}
		}
		rows.Close()
	}
	for _, idx := range idxs {
		if !db.ValidName.MatchString(idx.name) {
			continue
		}
		var cols []string
		if rows, err := tx.QueryContext(ctx, "PRAGMA index_info(`"+idx.name+"`)"); err == nil {
			for rows.Next() {
				var seqno, cid int
				var name sql.NullString
				if rows.Scan(&seqno, &cid, &name) == nil && name.Valid && name.String != "" {
					cols = append(cols, name.String)
				}
			}
			rows.Close()
		}
		if len(cols) > 0 {
			label := "INDEX"
			if idx.unique {
				label = "UNIQUE"
			}
			entry := label + "(" + strings.Join(cols, ", ") + ")"
			if !slices.Contains(keys, entry) {
				keys = append(keys, entry)
			}
		}
	}

	// Outgoing foreign keys from PRAGMA foreign_key_list
	if rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_list(`"+table+"`)"); err == nil {
		for rows.Next() {
			var id, seq int
			var refTable, from, to, onUpd, onDel, match string
			if rows.Scan(&id, &seq, &refTable, &from, &to, &onUpd, &onDel, &match) == nil {
				if to == "" {
					to = "id"
				}
				fks = append(fks, fmt.Sprintf("%s -> %s.%s", from, refTable, to))
			}
		}
		rows.Close()
	}

	// Incoming child foreign keys from other tables
	var tables []string
	if rows, err := tx.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"); err == nil {
		for rows.Next() {
			var tname string
			if rows.Scan(&tname) == nil && tname != table && db.ValidName.MatchString(tname) {
				tables = append(tables, tname)
			}
		}
		rows.Close()
	}
	for _, other := range tables {
		if rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_list(`"+other+"`)"); err == nil {
			for rows.Next() {
				var id, seq int
				var refTable, from, to, onUpd, onDel, match string
				if rows.Scan(&id, &seq, &refTable, &from, &to, &onUpd, &onDel, &match) == nil && strings.EqualFold(refTable, table) {
					if to == "" {
						to = "id"
					}
					refs = append(refs, fmt.Sprintf("%s.%s -> %s", other, from, to))
				}
			}
			rows.Close()
		}
	}
	return keys, fks, refs
}

func mysqlStructure(ctx context.Context, tx *sql.Tx, table string) (keys, fks, refs []string) {
	// Keys and indexes via information_schema.STATISTICS
	type idxGroup struct {
		name   string
		unique bool
		cols   []string
	}
	byName := map[string]*idxGroup{}
	var order []string
	if rows, err := tx.QueryContext(ctx,
		"SELECT INDEX_NAME, NON_UNIQUE, COLUMN_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY INDEX_NAME, SEQ_IN_INDEX",
		table); err == nil {
		for rows.Next() {
			var name, col string
			var nonUnique int
			if rows.Scan(&name, &nonUnique, &col) == nil {
				g, ok := byName[name]
				if !ok {
					g = &idxGroup{name: name, unique: nonUnique == 0}
					byName[name] = g
					order = append(order, name)
				}
				g.cols = append(g.cols, col)
			}
		}
		rows.Close()
	}
	// Put PRIMARY first
	sort.SliceStable(order, func(i, j int) bool {
		if order[i] == "PRIMARY" {
			return true
		}
		if order[j] == "PRIMARY" {
			return false
		}
		return order[i] < order[j]
	})
	for _, name := range order {
		g := byName[name]
		label := "INDEX"
		if name == "PRIMARY" {
			label = "PK"
		} else if g.unique {
			label = "UNIQUE"
		}
		keys = append(keys, label+"("+strings.Join(g.cols, ", ")+")")
	}

	// Outgoing FKs
	if rows, err := tx.QueryContext(ctx,
		"SELECT COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND REFERENCED_TABLE_NAME IS NOT NULL ORDER BY ORDINAL_POSITION",
		table); err == nil {
		for rows.Next() {
			var col, rt, rc string
			if rows.Scan(&col, &rt, &rc) == nil {
				fks = append(fks, fmt.Sprintf("%s -> %s.%s", col, rt, rc))
			}
		}
		rows.Close()
	}

	// Incoming child FKs
	if rows, err := tx.QueryContext(ctx,
		"SELECT TABLE_NAME, COLUMN_NAME, REFERENCED_COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE WHERE TABLE_SCHEMA = DATABASE() AND REFERENCED_TABLE_NAME = ? ORDER BY TABLE_NAME, ORDINAL_POSITION",
		table); err == nil {
		for rows.Next() {
			var ct, cc, rc string
			if rows.Scan(&ct, &cc, &rc) == nil {
				refs = append(refs, fmt.Sprintf("%s.%s -> %s", ct, cc, rc))
			}
		}
		rows.Close()
	}
	return keys, fks, refs
}

func postgresStructure(ctx context.Context, tx *sql.Tx, table string) (keys, fks, refs []string) {
	// Primary key & unique constraints
	type cGroup struct {
		kind string
		cols []string
	}
	byName := map[string]*cGroup{}
	var order []string
	if rows, err := tx.QueryContext(ctx,
		`SELECT tc.constraint_name, tc.constraint_type, kcu.column_name
		 FROM information_schema.table_constraints tc
		 JOIN information_schema.key_column_usage kcu
		   ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
		 WHERE tc.table_schema = current_schema() AND tc.table_name = $1
		   AND tc.constraint_type IN ('PRIMARY KEY', 'UNIQUE')
		 ORDER BY tc.constraint_type, tc.constraint_name, kcu.ordinal_position`,
		table); err == nil {
		for rows.Next() {
			var name, ctype, col string
			if rows.Scan(&name, &ctype, &col) == nil {
				g, ok := byName[name]
				if !ok {
					label := "UNIQUE"
					if ctype == "PRIMARY KEY" {
						label = "PK"
					}
					g = &cGroup{kind: label}
					byName[name] = g
					order = append(order, name)
				}
				g.cols = append(g.cols, col)
			}
		}
		rows.Close()
	}
	for _, name := range order {
		g := byName[name]
		keys = append(keys, g.kind+"("+strings.Join(g.cols, ", ")+")")
	}

	// Outgoing FKs
	if rows, err := tx.QueryContext(ctx,
		`SELECT kcu.column_name, ccu.table_name, ccu.column_name
		 FROM information_schema.table_constraints tc
		 JOIN information_schema.key_column_usage kcu
		   ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
		 JOIN information_schema.constraint_column_usage ccu
		   ON ccu.constraint_name = tc.constraint_name AND ccu.table_schema = tc.table_schema
		 WHERE tc.table_schema = current_schema() AND tc.table_name = $1 AND tc.constraint_type = 'FOREIGN KEY'
		 ORDER BY kcu.ordinal_position`,
		table); err == nil {
		for rows.Next() {
			var col, rt, rc string
			if rows.Scan(&col, &rt, &rc) == nil {
				fks = append(fks, fmt.Sprintf("%s -> %s.%s", col, rt, rc))
			}
		}
		rows.Close()
	}

	// Incoming child FKs
	if rows, err := tx.QueryContext(ctx,
		`SELECT tc.table_name, kcu.column_name, ccu.column_name
		 FROM information_schema.table_constraints tc
		 JOIN information_schema.key_column_usage kcu
		   ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
		 JOIN information_schema.constraint_column_usage ccu
		   ON ccu.constraint_name = tc.constraint_name AND ccu.table_schema = tc.table_schema
		 WHERE tc.table_schema = current_schema() AND ccu.table_name = $1 AND tc.constraint_type = 'FOREIGN KEY'
		 ORDER BY tc.table_name, kcu.ordinal_position`,
		table); err == nil {
		for rows.Next() {
			var ct, cc, rc string
			if rows.Scan(&ct, &cc, &rc) == nil {
				refs = append(refs, fmt.Sprintf("%s.%s -> %s", ct, cc, rc))
			}
		}
		rows.Close()
	}
	return keys, fks, refs
}

func sqlserverStructure(ctx context.Context, tx *sql.Tx, table string) (keys, fks, refs []string) {
	// Primary key & unique constraints
	type cGroup struct {
		kind string
		cols []string
	}
	byName := map[string]*cGroup{}
	var order []string
	if rows, err := tx.QueryContext(ctx,
		`SELECT tc.CONSTRAINT_NAME, tc.CONSTRAINT_TYPE, kcu.COLUMN_NAME
		 FROM INFORMATION_SCHEMA.TABLE_CONSTRAINTS tc
		 JOIN INFORMATION_SCHEMA.KEY_COLUMN_USAGE kcu
		   ON tc.CONSTRAINT_NAME = kcu.CONSTRAINT_NAME AND tc.TABLE_SCHEMA = kcu.TABLE_SCHEMA
		 WHERE tc.TABLE_SCHEMA = SCHEMA_NAME() AND tc.TABLE_NAME = @p1
		   AND tc.CONSTRAINT_TYPE IN ('PRIMARY KEY', 'UNIQUE')
		 ORDER BY tc.CONSTRAINT_TYPE, tc.CONSTRAINT_NAME, kcu.ORDINAL_POSITION`,
		table); err == nil {
		for rows.Next() {
			var name, ctype, col string
			if rows.Scan(&name, &ctype, &col) == nil {
				g, ok := byName[name]
				if !ok {
					label := "UNIQUE"
					if ctype == "PRIMARY KEY" {
						label = "PK"
					}
					g = &cGroup{kind: label}
					byName[name] = g
					order = append(order, name)
				}
				g.cols = append(g.cols, col)
			}
		}
		rows.Close()
	}
	for _, name := range order {
		g := byName[name]
		keys = append(keys, g.kind+"("+strings.Join(g.cols, ", ")+")")
	}

	// Outgoing FKs
	if rows, err := tx.QueryContext(ctx,
		`SELECT COL_NAME(fc.parent_object_id, fc.parent_column_id),
		        OBJECT_NAME(fc.referenced_object_id),
		        COL_NAME(fc.referenced_object_id, fc.referenced_column_id)
		 FROM sys.foreign_key_columns fc
		 WHERE fc.parent_object_id = OBJECT_ID(SCHEMA_NAME() + '.' + @p1)
		 ORDER BY fc.constraint_column_id`,
		table); err == nil {
		for rows.Next() {
			var col, rt, rc string
			if rows.Scan(&col, &rt, &rc) == nil {
				fks = append(fks, fmt.Sprintf("%s -> %s.%s", col, rt, rc))
			}
		}
		rows.Close()
	}

	// Incoming child FKs
	if rows, err := tx.QueryContext(ctx,
		`SELECT OBJECT_NAME(fc.parent_object_id),
		        COL_NAME(fc.parent_object_id, fc.parent_column_id),
		        COL_NAME(fc.referenced_object_id, fc.referenced_column_id)
		 FROM sys.foreign_key_columns fc
		 WHERE fc.referenced_object_id = OBJECT_ID(SCHEMA_NAME() + '.' + @p1)
		 ORDER BY OBJECT_NAME(fc.parent_object_id), fc.constraint_column_id`,
		table); err == nil {
		for rows.Next() {
			var ct, cc, rc string
			if rows.Scan(&ct, &cc, &rc) == nil {
				refs = append(refs, fmt.Sprintf("%s.%s -> %s", ct, cc, rc))
			}
		}
		rows.Close()
	}
	return keys, fks, refs
}
