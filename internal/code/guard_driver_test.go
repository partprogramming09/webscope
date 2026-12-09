package code

import (
	"context"
	"strings"
	"testing"

	"github.com/partprogramming09/webscope/internal/db"
)

// With a postgres URL the guard must read the statement as PostgreSQL does, before any connection is opened: these two pass the blind
// MySQL-and-SQLite reading and PostgreSQL would run the function (the advisory lock survives the rollback).
func TestSnapReadsUnderThePostgresGuardForAPostgresSource(t *testing.T) {
	cases := []string{
		"SELECT $$ ' $$, pg_sleep(100) -- '",
		"SELECT $a$ ' $a$ , pg_advisory_lock(1) -- '",
	}
	c := &Tool{Src: &db.Source{URL: "postgres://u:pw@127.0.0.1:1/d"}}
	for _, sql := range cases {
		_, err := c.snapSave(context.Background(), map[string]any{"name": "zz", "sql": sql})
		if err == nil || !strings.Contains(err.Error(), "is not allowed") {
			t.Errorf("snap %q: want the guard to refuse it, got %v", sql, err)
		}
	}
}
