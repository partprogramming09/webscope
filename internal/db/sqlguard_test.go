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

// The T-SQL guard needs no server: it is a reading of text. Each row is one input and what the guard must say.
func TestMSSQLGuardRefuses(t *testing.T) {
	for name, c := range map[string]struct{ sql, want string }{
		"second statement without semicolon":    {"SELECT 1 DELETE FROM t", "DELETE"},
		"keyword stuck to a number":             {"SELECT 1DELETE FROM t", "DELETE"},
		"keyword after a bracket":               {"SELECT [a]DELETE FROM t", "DELETE"},
		"keyword after a string":                {"SELECT 'a'UPDATE t SET a = 1", "UPDATE"},
		"cte that ends in a write":              {"WITH a AS (SELECT 1 x) DELETE FROM t", "DELETE"},
		"nested comment closed early":           {"SELECT 1 /* a /* b */ */ DROP TABLE t", "DROP"},
		"doubled bracket stays inside the name": {"SELECT [a]]b] DELETE FROM t", "DELETE"},
		"N string closes with a quote":          {"SELECT N'a' DELETE FROM t", "DELETE"},
		"backslash does not escape in T-SQL":    {`SELECT 'a\' DELETE FROM t --'`, "DELETE"},
		"hash is not a comment":                 {"SELECT 1 # \nDELETE FROM t", "DELETE"},
		"double dash needs no space":            {"SELECT 1 --x\nEXEC sp_who", "EXEC"},
		"CR ends a line comment too":            {"SELECT 1 --x\rDELETE FROM t", "DELETE"},
		"backtick hides nothing":                {"SELECT ` DELETE FROM t `", "DELETE"},
		"exec":                                  {"SELECT 1 EXEC('DROP TABLE t')", "EXEC"},
		"declare":                               {"SELECT 1 DECLARE @a int", "DECLARE"},
		"set":                                   {"SELECT 1 SET NOCOUNT ON", "SET"},
		"waitfor":                               {"SELECT 1 WAITFOR DELAY '00:00:10'", "WAITFOR"},
		"while":                                 {"SELECT 1 WHILE 1 = 1 SELECT 1", "WHILE"},
		"select into":                           {"SELECT * INTO t2 FROM t", "INTO"},
		"openrowset":                            {"SELECT * FROM OPENROWSET('SQLNCLI', 'x', 'SELECT 1')", "OPENROWSET"},
		"opendatasource":                        {"SELECT * FROM OPENDATASOURCE('a','b').db.dbo.t", "OPENDATASOURCE"},
		"xp call":                               {"SELECT xp_cmdshell('dir')", "XP_CMDSHELL"},
		"sp call":                               {"SELECT sp_x ('a')", "SP_X"},
		"bracketed openquery call":              {"SELECT * FROM [OPENQUERY](a, 'b')", "OPENQUERY"},
		"bracketed sp call":                     {"SELECT * FROM [sp_foo](1)", "SP_FOO"},
		"next value for":                        {"SELECT NEXT VALUE FOR s", "NEXT VALUE"},
		"updlock hint":                          {"SELECT * FROM t WITH (UPDLOCK)", "UPDLOCK"},
		"tablockx hint":                         {"SELECT * FROM t WITH (TABLOCKX)", "TABLOCKX"},
		"holdlock hint":                         {"SELECT * FROM t WITH (HOLDLOCK)", "HOLDLOCK"},
		"starts with exec":                      {"EXEC sp_who", "must start with"},
		"starts with show":                      {"SHOW TABLES", "must start with"},
		"starts with explain":                   {"EXPLAIN SELECT 1", "must start with"},
		"starts with a parenthesis":             {"(SELECT 1)", "must start with"},
		"inner semicolon":                       {"SELECT 1; SELECT 2", "one statement"},
		"unterminated string":                   {"SELECT 'a", "unterminated"},
		"unterminated bracket":                  {"SELECT [a", "unterminated"},
		"unterminated nested comment":           {"SELECT 1 /* a /* b */", "unterminated"},
		"empty":                                 {" ; ", "empty"},
		"verb stuck to a hex number":            {"SELECT 0x1TRUNCATE TABLE t", "TRUNCATE"},
		"verb stuck to a float":                 {"SELECT 1e0WAITFOR DELAY '0:0:5'", "WAITFOR"},
		"insert stuck to hex":                   {"SELECT 0x1FINSERT t VALUES (1)", "INSERT"},
		"next stuck to a number":                {"SELECT 1NEXT VALUE FOR s", "NEXT VALUE"},
		"goto loop":                             {"SELECT 1 a: GOTO a", "GOTO"},
		"receive from a queue":                  {"SELECT 1 RECEIVE * FROM q", "RECEIVE"},
		"end conversation":                      {"SELECT 1 END CONVERSATION @h", "CONVERSATION"},
		"disable trigger":                       {"SELECT 1 DISABLE TRIGGER tr ON t", "DISABLE TRIGGER"},
		"setuser":                               {"SELECT 1 SETUSER 'x'", "SETUSER"},
		"revert":                                {"SELECT 1 REVERT", "REVERT"},
		"raiserror with log":                    {"SELECT 1 RAISERROR('x',10,1) WITH LOG", "RAISERROR"},
		"serializable hint":                     {"SELECT * FROM t WITH (SERIALIZABLE)", "SERIALIZABLE"},
		"repeatableread hint":                   {"SELECT * FROM t WITH (REPEATABLEREAD)", "REPEATABLEREAD"},
		"fn_dblog":                              {"SELECT * FROM fn_dblog(NULL, NULL)", "FN_DBLOG"},
		"vertical tab before a call":            {"SELECT * FROM sys.fn_dblog\v(NULL, NULL)", "FN_DBLOG"},
		"form feed before a bracketed call":     {"SELECT * FROM sys.[fn_dblog]\f(NULL, NULL)", "FN_DBLOG"},
		"add sensitivity classification":        {"SELECT 1 ADD SENSITIVITY CLASSIFICATION TO t.a WITH (LABEL='x')", "ADD SENSITIVITY"},
		"add signature":                         {"SELECT 1 ADD SIGNATURE TO p BY CERTIFICATE c", "ADD SIGNATURE"},
		"open symmetric key":                    {"SELECT 1 OPEN SYMMETRIC KEY k DECRYPTION BY CERTIFICATE c", "OPEN SYMMETRIC"},
		"close master key":                      {"SELECT 1 CLOSE MASTER KEY", "CLOSE MASTER"},
		"trace file":                            {"SELECT * FROM sys.fn_trace_gettable('x.trc', 1)", "FN_TRACE_GETTABLE"},
	} {
		if _, err := CheckSQLFor("sqlserver", c.sql); err == nil {
			t.Errorf("%s: %q was accepted", name, c.sql)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", name, err, c.want)
		}
	}
}

func TestMSSQLGuardAccepts(t *testing.T) {
	for name, q := range map[string]string{
		"top":                          "SELECT TOP 5 * FROM t ORDER BY id",
		"cte":                          "WITH a AS (SELECT 1 x) SELECT x FROM a",
		"cte with a leading comment":   "-- note\nWITH a AS (SELECT 1 x) SELECT x FROM a",
		"column named update":          "SELECT [update], [delete] FROM t",
		"quoted identifier":            `SELECT "exec" FROM "set"`,
		"text with a verb":             "SELECT 'delete from t; drop table x' AS w",
		"N string":                     "SELECT N'it''s; fine'",
		"backslash is text":            `SELECT 'a\' AS b, 'c'`,
		"doubled bracket name":         "SELECT [a]]; DELETE] FROM t",
		"hash in a name":               "SELECT * FROM #tmp",
		"comment with a verb":          "SELECT 1 /* a /* b */ DELETE */ -- insert",
		"nolock hint":                  "SELECT * FROM t WITH (NOLOCK)",
		"rowlock alone":                "SELECT * FROM t WITH (ROWLOCK)",
		"column sp_total":              "SELECT sp_total, xp_level FROM t",
		"bracketed sp column":          "SELECT [sp_x] FROM t",
		"words that contain a verb":    "SELECT updated_at, deleted, settings, usered FROM t",
		"trailing semicolons":          "SELECT 1 ;; ",
		"for json":                     "SELECT a FROM t FOR JSON AUTO",
		"numbers and case end":         "SELECT 1e3, 0x1F, 12 AS n, CASE WHEN a = 1 THEN 2 END, enabled FROM t",
		"columns named like key words": "SELECT signature, master, [add], enable FROM t",
		"offset fetch":                 "SELECT a FROM t ORDER BY a OFFSET 10 ROWS FETCH NEXT 5 ROWS ONLY",
	} {
		if _, err := CheckSQLFor("sqlserver", q); err != nil {
			t.Errorf("%s: %q was refused: %v", name, q, err)
		}
	}
}

func TestSourceCheckReadsTheEngineOfTheURLBeforeConnecting(t *testing.T) {
	for url, refuses := range map[string]bool{
		"sqlserver://u:p@h:1433?database=d": true, "SQLSERVER://u:p@h": true, "mssql://u:p@h": true,
		"mysql://u:p@h/d": false, "postgres://u:p@h/d": false,
	} {
		// two statements with no ';': only T-SQL reads it as two
		if _, err := (&Source{URL: url}).Check("SELECT 1 DELETE FROM t"); (err != nil) != refuses && refuses {
			t.Errorf("%s: err=%v", url, err)
		}
	}
	if _, err := (&Source{URL: "sqlserver://u:p@h"}).Check("SHOW TABLES"); err == nil {
		t.Error("SHOW is not T-SQL")
	}
	if _, err := (&Source{URL: "mysql://u:p@h/d"}).Check("SHOW TABLES"); err != nil {
		t.Errorf("MySQL still reads SHOW: %v", err)
	}
}
