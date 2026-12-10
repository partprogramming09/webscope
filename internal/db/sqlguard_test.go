package db

import (
	"database/sql"
	"strings"
	"testing"
)

func TestCheckSQLAccepts(t *testing.T) {
	for _, q := range []string{
		"SELECT 1", "select * from t;", "  SELECT 1 ;; ", "WITH a AS (SELECT 1) SELECT * FROM a",
		"SHOW TABLES", "DESCRIBE t", "DESC t", "EXPLAIN SELECT 1",
		"SELECT ';' AS x",                                  // a ; inside a string is not a second statement
		"SELECT 'it''s; fine'",                             // doubled quote inside a string
		"SELECT 'into' AS w",                               // INTO inside a string is only text
		"SELECT `into` FROM t",                             // and so is a quoted identifier
		"SELECT 1 -- ; DROP TABLE t",                       // a comment runs to the end of the line
		"SELECT 1 # ; DROP TABLE t",                        // MySQL's # comment too
		"SELECT 1 /* ; DELETE */",                          // a block comment
		"-- note\nSELECT 1",                                // a comment before the statement
		"SELECT updated_at FROM t WHERE action = 'delete'", // words that merely contain or sit next to a verb
	} {
		if _, err := CheckSQL(q); err != nil {
			t.Errorf("%q was refused: %v", q, err)
		}
	}
}

func TestCheckSQLRefuses(t *testing.T) {
	for q, want := range map[string]string{
		"UPDATE t SET a = 1":                    "must start with",
		"DELETE FROM t":                         "must start with",
		"INSERT INTO t VALUES (1)":              "must start with",
		"DROP TABLE t":                          "must start with",
		"CREATE TABLE x (a int)":                "must start with",
		"TRUNCATE t":                            "must start with",
		"ALTER TABLE t ADD c int":               "must start with",
		"CALL proc()":                           "must start with",
		"SET @a = 1":                            "must start with",
		"(SELECT 1) UNION ALL (SELECT 2)":       "SQLite rejects a parenthesized",
		"-- hi\nDELETE FROM t":                  "must start with",
		"":                                      "empty",
		"  ;  ":                                 "empty",
		"SELECT 1; DROP TABLE t":                "one statement",
		"SELECT 1;SELECT 2":                     "one statement",
		"SELECT * INTO OUTFILE '/tmp/x' FROM t": "INTO",
		"SELECT 1 INTO @v":                      "INTO",
		"/*!50000 DROP TABLE t */ SELECT 1":     "executable comment",
		"SELECT 1 /*! ; DROP TABLE t */":        "executable comment",
		"SELECT 'unterminated":                  "unterminated",
		"SELECT 1 /* open":                      "unterminated",
	} {
		_, err := CheckSQL(q)
		if err == nil {
			t.Errorf("%q was accepted", q)
		} else if !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %q does not mention %q", q, err, want)
		}
	}
}

func TestCheckSQLReturnsTheStatementWithoutTrailingSemicolons(t *testing.T) {
	got, err := CheckSQL("  SELECT 1 ;; ")
	if err != nil || got != "SELECT 1" {
		t.Fatalf("got %q, %v; want %q", got, err, "SELECT 1")
	}
}

func TestTheGuardReadsAStatementUnderTheRulesOfBothEngines(t *testing.T) {
	for _, q := range []string{
		"SELECT 1 AS [a']; COMMIT; PRAGMA query_only=0; DELETE FROM t; SELECT 1 AS [b']", // SQLite: a quote inside [identifier]
		"SELECT 'a\\'; DELETE FROM t; SELECT 'b\\'",                                      // SQLite: no backslash escape, so these are three statements
		"SELECT [unterminated",
	} {
		if out, err := CheckSQL(q); err == nil {
			t.Errorf("%q was let through as %q", q, out)
		}
	}
	for _, q := range []string{"SELECT '[x]' AS a, \"[y]\" AS b", "SELECT 'it''s' ; ", "SELECT json_extract(j, '$[0]') FROM t"} {
		if _, err := CheckSQL(q); err != nil {
			t.Errorf("%q is one read and was refused: %v", q, err)
		}
	}
}

func TestIntoStuckToAnAtSignIsStillInto(t *testing.T) {
	for _, q := range []string{"SELECT 1 INTO@x", "select 1 into@@session.x", "SELECT 1 FROM t INTO OUTFILE'/tmp/x'", "SELECT 1 INTO/**/DUMPFILE'/tmp/x'"} {
		if out, err := CheckSQL(q); err == nil {
			t.Errorf("%q was let through as %q", q, out)
		}
	}
	if _, err := CheckSQL("SELECT @a, @@version, 'INTO' AS w"); err != nil {
		t.Errorf("variables and the word in a string are reads: %v", err)
	}
}

func TestADoubleDashIsACommentForSQLiteEvenWithoutASpaceAfterIt(t *testing.T) {
	for _, q := range []string{"SELECT 1 --'\n;DELETE FROM items;'", "SELECT 1 --\"\n;DELETE FROM items;\"", "SELECT 1 --`\n;DELETE FROM items;`", "SELECT 1 --[\n;DELETE FROM items;]"} {
		if out, err := CheckSQL(q); err == nil {
			t.Errorf("%q was let through as %q", q, out)
		}
	}
	if _, err := CheckSQL("SELECT 1 -- a comment\n, 2"); err != nil {
		t.Errorf("a comment with a space is a comment: %v", err)
	}
}

func TestPragmaIsRefusedWhereverItAppears(t *testing.T) {
	for _, q := range []string{"EXPLAIN PRAGMA query_only=0", "explain pragma writable_schema=1", "EXPLAIN PRAGMA journal_mode=wal"} {
		if _, err := CheckSQL(q); err == nil {
			t.Errorf("%q was let through", q)
		}
	}
	if _, err := CheckSQL("SELECT name FROM pragma_table_info('items')"); err != nil {
		t.Errorf("the table function pragma_table_info is a read: %v", err)
	}
}

func TestAFunctionNameBetweenQuotesIsStillTheFunction(t *testing.T) {
	for _, q := range []string{"SELECT `load_file`('/etc/hosts')", "SELECT `GET_LOCK`('a', 1)", "SELECT \"load_file\"('/etc/hosts')", "SELECT [pragma]"} {
		if _, err := CheckSQL(q); err == nil {
			t.Errorf("%q was let through", q)
		}
	}
	if _, err := CheckSQL("SELECT `name` FROM `items` WHERE `code` = 'x'"); err != nil {
		t.Errorf("ordinary quoted names are fine: %v", err)
	}
}

// Whatever the guard accepts must not write, even without the read-only open of SQLite: every combination of quote and comment characters
// around a hidden DELETE is run on a scratch in-memory database when CheckSQL lets it through.
func TestNoStatementTheGuardAcceptsWritesInSQLite(t *testing.T) {
	alphabet := []string{"'", "\"", "`", "[", "]", "-", "#", "/", "*", "\\", "\n", " ", "!"}
	var words []string
	var build func(prefix string, left int)
	build = func(prefix string, left int) {
		words = append(words, prefix)
		if left == 0 {
			return
		}
		for _, c := range alphabet {
			build(prefix+c, left-1)
		}
	}
	build("", 3)
	tails := append([]string{""}, alphabet...)
	for _, c := range alphabet {
		tails = append(tails, c+c, c+"\n")
	}
	db, err := sql.Open("sqlite", "file:fuzz?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("CREATE TABLE t (a)"); err != nil {
		t.Fatal(err)
	}
	accepted, tried := 0, 0
	for _, p := range words {
		for _, q := range tails {
			for _, stmt := range []string{"SELECT 1 " + p + ";\nDELETE FROM t;\n" + q, "SELECT 1 " + p + "\n;DELETE FROM t;" + q, "SELECT 1 " + p + "\nDELETE FROM t;" + q} {
				tried++
				if _, err := CheckSQL(stmt); err != nil {
					continue
				}
				accepted++
				if _, err := db.Exec("INSERT INTO t VALUES (1)"); err != nil {
					t.Fatal(err)
				}
				rows, err := db.Query(stmt)
				if err == nil {
					rows.Close()
				}
				var n int
				db.QueryRow("SELECT count(*) FROM t").Scan(&n)
				if n == 0 {
					t.Fatalf("CheckSQL accepted %q and it deleted the rows", stmt)
				}
				db.Exec("DELETE FROM t")
				db.Exec("CREATE TABLE IF NOT EXISTS t (a)")
			}
		}
	}
	t.Logf("%d statements tried, %d accepted by the guard, none wrote", tried, accepted)
}

func TestAWithThatEndsInAWriteIsRefusedByTheGuardItselfAndATableFunctionIsNot(t *testing.T) {
	for _, q := range []string{
		"WITH x AS (SELECT 1) DELETE FROM t", "with x as (select 1) update t set a = 99", "WITH x AS (SELECT 1) INSERT t SELECT * FROM x",
		"WITH x AS (SELECT 1) REPLACE t SELECT * FROM x", "EXPLAIN ATTACH DATABASE 'f.db' AS evil", "SELECT 1 FROM t FOR UPDATE", "SELECT 1; DETACH evil",
	} {
		if out, err := CheckSQL(q); err == nil {
			t.Errorf("%q was let through as %q", q, out)
		}
	}
	for _, q := range []string{
		"WITH x AS (SELECT 1 AS a) SELECT REPLACE(a, '1', '2'), INSERT('abc', 1, 1, 'x') FROM x", "WITH updates AS (SELECT 1 AS deleted) SELECT deleted FROM updates",
		"SELECT `update`, `delete` FROM t", "WITH x AS (SELECT 'DELETE UPDATE' AS w) SELECT w FROM x",
	} {
		if _, err := CheckSQL(q); err != nil {
			t.Errorf("%q is a read and was refused: %v", q, err)
		}
	}
}

func TestGuardRefusesPostgresAttacks(t *testing.T) {
	cases := []struct{ name, sql string }{
		{"with delete", "WITH x AS (DELETE FROM t RETURNING *) SELECT 1"},
		{"with merge", "WITH x AS (MERGE INTO t USING s ON true WHEN MATCHED THEN DELETE RETURNING 1) SELECT 1"},
		{"pg_read_file", "SELECT pg_read_file('/etc/passwd')"},
		{"pg_ls_dir", "SELECT pg_ls_dir('.')"},
		{"copy", "COPY t TO PROGRAM 'id'"},
		{"set_config", "SELECT set_config('search_path','x',false)"},
		{"nextval", "SELECT nextval('s')"},
		{"nested comment hides a statement", "SELECT 1 /* /* */ ; DELETE FROM t; */"},
		{"hash operator then a second statement", "SELECT 1 # 2\n; DELETE FROM t"},
		{"for no key update", "SELECT * FROM t FOR NO KEY UPDATE"},
		{"for key share", "SELECT * FROM t FOR KEY SHARE"},
		{"explain analyze", "EXPLAIN ANALYZE SELECT 1"},
		{"advisory lock", "SELECT pg_advisory_lock(1)"},
		{"terminate", "SELECT pg_terminate_backend(1)"},
		{"sleep", "SELECT pg_sleep(100)"},
		{"large object", "SELECT lo_import('/etc/passwd')"},
		{"dblink", "SELECT dblink('x','DELETE FROM t')"},
		{"quoted function", `SELECT "pg_read_file"('/etc/passwd')`},
		{"dollar quote hides nothing", "SELECT $$a$$; DELETE FROM t"},
	}
	for _, c := range cases {
		if _, err := CheckSQL(c.sql); err == nil {
			t.Errorf("%s: CheckSQL(%q) passed", c.name, c.sql)
		}
		// PostgreSQL alone reads the nested comment as one comment, so that text is a harmless read there; the blind reading must still refuse it.
		if _, err := CheckSQLFor("postgres", c.sql); err == nil && c.name != "nested comment hides a statement" {
			t.Errorf("%s: CheckSQLFor(postgres, %q) passed", c.name, c.sql)
		}
	}
}

func TestGuardAcceptsPostgresReads(t *testing.T) {
	cases := []struct{ name, driver, sql string }{
		{"dollar quote", "postgres", "SELECT $$a;b$$"},
		{"dollar tag", "postgres", "SELECT $q$ it's; \\ $q$, 1"},
		{"escape string", "postgres", `SELECT E'a\';b'`},
		{"plain backslash string", "postgres", `SELECT 'a\'`},
		{"nested comment", "postgres", "SELECT 1 /* a /* b */ ; */"},
		{"quoted keyword", "", `SELECT "select" FROM t`},
		{"column that starts with lo_", "postgres", "SELECT lo_total FROM t"},
		{"cast", "postgres", "SELECT '1'::int"},
	}
	for _, c := range cases {
		if _, err := CheckSQLFor(c.driver, c.sql); err != nil {
			t.Errorf("%s: %q refused: %v", c.name, c.sql, err)
		}
	}
}

// A double quote inside a literal or a comment must not shift which text counts as a quoted name, and every function the session must not run
// is refused bare, quoted and with its schema in front.
func TestGuardRefusesQuotedAndMoreFunctionsInPostgres(t *testing.T) {
	cases := []struct{ name, sql string }{
		{"quote in literal then quoted sleep", `SELECT '"', "pg_sleep"(10)`},
		{"quote in literal then quoted read", `SELECT '"', "pg_read_file"('/etc/passwd')`},
		{"quote in literal then quoted set_config", `SELECT '"', "set_config"('default_transaction_read_only','off',false)`},
		{"quote in comment then quoted sleep", "SELECT 1 /* \" */, \"pg_sleep\"(10)"},
		{"quote in dollar string then quoted sleep", `SELECT $$"$$, "pg_sleep"(10)`},
		{"pg_stat_file", "SELECT pg_stat_file('/etc/passwd')"},
		{"pg_ls_logdir", "SELECT * FROM pg_ls_logdir()"},
		{"pg_ls_waldir", "SELECT * FROM pg_ls_waldir()"},
		{"pg_read_binary_file", "SELECT pg_read_binary_file('/x')"},
		{"pg_file_write", "SELECT pg_file_write('/tmp/x','y',false)"},
		{"pg_reload_conf", "SELECT pg_reload_conf()"},
		{"pg_rotate_logfile", "SELECT pg_rotate_logfile()"},
		{"pg_promote", "SELECT pg_promote()"},
		{"pg_switch_wal", "SELECT pg_switch_wal()"},
		{"pg_create_restore_point", "SELECT pg_create_restore_point('x')"},
		{"pg_log_backend_memory_contexts", "SELECT pg_log_backend_memory_contexts(1)"},
		{"pg_cancel_backend", "SELECT pg_cancel_backend(1)"},
		{"query_to_xml", "SELECT query_to_xml('DELETE FROM t RETURNING 1', false, false, '')"},
		{"query_to_xml_and_xmlschema", "SELECT query_to_xml_and_xmlschema('SELECT 1', false, false, '')"},
		{"cursor_to_xml", "SELECT cursor_to_xml('c', 1, false, false, '')"},
		{"schema in front", "SELECT pg_catalog.pg_sleep(10)"},
		{"schema in front, quoted", `SELECT "pg_catalog"."pg_stat_file"('/x')`},
		{"quoted family", `SELECT "query_to_xml"('SELECT 1', false, false, '')`},
		{"space before the paren", "SELECT pg_ls_dir ('.')"},
	}
	for _, c := range cases {
		if _, err := CheckSQLFor("postgres", c.sql); err == nil {
			t.Errorf("%s: CheckSQLFor(postgres, %q) passed", c.name, c.sql)
		}
	}
	// Engine-blind readings (MySQL and SQLite) read the same quoted names: the literal-with-a-quote trick must not work there either.
	for _, sql := range []string{`SELECT '"', "pg_sleep"(10)`, "SELECT '\"', `load_file`('/etc/passwd')", "SELECT 1 /* \" */, `get_lock`('x', 1)"} {
		if _, err := CheckSQL(sql); err == nil {
			t.Errorf("CheckSQL(%q) passed", sql)
		}
	}
}

func TestGuardKeepsAcceptingQuotesInsideLiteralsAndComments(t *testing.T) {
	for _, sql := range []string{`SELECT '"', "a" FROM t`, `SELECT 'it''s "x"' FROM t`, "SELECT 1 /* \" */, \"b\" FROM t", `SELECT query_total, lo_total FROM t`} {
		if _, err := CheckSQLFor("postgres", sql); err != nil {
			t.Errorf("postgres refused %q: %v", sql, err)
		}
	}
}

func TestParamsNumbersOnlyRealPlaceholders(t *testing.T) {
	cases := []struct{ driver, in, want string }{
		{"postgres", `SELECT "a" FROM "t" WHERE "x" = ? AND "y" = ?`, `SELECT "a" FROM "t" WHERE "x" = $1 AND "y" = $2`},
		{"postgres", `SELECT '?' FROM t WHERE x = ?`, `SELECT '?' FROM t WHERE x = $1`},
		{"postgres", `SELECT 'it''s ?' FROM t WHERE "a?b" = ?`, `SELECT 'it''s ?' FROM t WHERE "a?b" = $1`},
		{"mysql", "SELECT '?' FROM t WHERE x = ?", "SELECT '?' FROM t WHERE x = ?"},
		{"sqlite", "SELECT 1 WHERE x = ?", "SELECT 1 WHERE x = ?"},
	}
	for _, c := range cases {
		if got := For(c.driver).Params(c.in); got != c.want {
			t.Errorf("%s Params(%q) = %q, want %q", c.driver, c.in, got, c.want)
		}
	}
}

func TestGuardQuotedNamesRefuseFamiliesOnlyWhenCalled(t *testing.T) {
	cases := []struct {
		driver, sql string
		ok          bool
	}{
		{"", "SELECT `lo_id` FROM orders", true},
		{"", `SELECT "lo_id" FROM orders`, true},
		{"", `SELECT * FROM logs WHERE msg = "pg_sleep"`, true},
		{"postgres", `SELECT "lo_id" FROM orders`, true},
		{"postgres", `SELECT "pg_stat_reset_x" FROM orders`, true},
		{"postgres", `SELECT "lo_import"(1)`, false},
		{"postgres", `SELECT "pg_sleep"(1)`, false},
		{"postgres", `SELECT "pg_sleep" /* c */ (1)`, false},
		{"postgres", `SELECT "pg_stat_file"`, false},
		{"postgres", `SELECT pg_stat_reset()`, false},
		{"postgres", `SELECT pg_stat_reset_shared('bgwriter')`, false},
		{"postgres", `SELECT "pg_stat_reset_single_table_counters"(1)`, false},
	}
	for _, c := range cases {
		_, err := CheckSQLFor(c.driver, c.sql)
		if (err == nil) != c.ok {
			t.Errorf("%s %q: ok=%v, err=%v", c.driver, c.sql, c.ok, err)
		}
	}
}

func TestQuoteDoublesTheQuoteOfTheEngine(t *testing.T) {
	cases := []struct{ driver, in, want string }{
		{"postgres", `a"b`, `"a""b"`},
		{"mysql", "a`b", "`a``b`"},
		{"sqlite", "a`b", "`a``b`"},
		{"postgres", "t", `"t"`},
	}
	for _, c := range cases {
		if got := For(c.driver).Quote(c.in); got != c.want {
			t.Errorf("%s Quote(%q) = %q, want %q", c.driver, c.in, got, c.want)
		}
	}
}
