package db

import (
	"strings"
	"testing"
)

// The definition of a table is one cell, and cut at 200 characters it does not say the columns.
func TestOnlyADefinitionIsShownWhole(t *testing.T) {
	for stmt, want := range map[string]int{
		"SHOW CREATE TABLE t": maxDefinition, "  show\n create  view v": maxDefinition,
		"SELECT 'show create table t'": maxCell, "SHOW TABLES": maxCell, "SELECT 1": maxCell,
	} {
		if got := cellLimit(stmt); got != want {
			t.Errorf("%q: %d, want %d", stmt, got, want)
		}
	}
	long := strings.Repeat("ñ", maxDefinition+50)
	if got := cellUpTo(long, maxDefinition); len([]rune(got)) != maxDefinition+1 || !strings.HasSuffix(got, "…") {
		t.Errorf("a definition is still capped: %d", len([]rune(got)))
	}
}
