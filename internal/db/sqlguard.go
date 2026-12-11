package db

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// allowed are the words a read-only statement may start with.
var allowed = map[string]bool{"SELECT": true, "SHOW": true, "DESCRIBE": true, "DESC": true, "EXPLAIN": true, "WITH": true}

// CheckSQL returns stmt without trailing whitespace and semicolons when it is one statement that starts with an allowed word and has no INTO
// outside quotes and comments. It is the first of two layers: the database session is read-only as well (see runQuery), which also stops a
// write that starts with WITH, since this check cannot tell it apart from a read.
func CheckSQL(stmt string) (string, error) { return CheckSQLFor("", stmt) }

// CheckSQLFor is CheckSQL when the engine is known. For "postgres" the text is read under PostgreSQL's lexical rules alone ($$…$$ and $tag$…$tag$,
// E'…' with backslash escapes, nested /* */, # as an operator): the MySQL reading would refuse valid text (a ';' inside $$…$$). For any other value
// it is read under MySQL and SQLite at once (MySQL escapes with a backslash, SQLite has [bracket] identifiers and no backslash escape): it must be
// one safe read under each, because the guard does not know which of them will run it. The word rules (functions, locks, writes) hold in every reading.
func CheckSQLFor(driver, stmt string) (string, error) {
	if driver == "postgres" {
		return checkDialect(stmt, enginePostgres)
	}
	if driver == "sqlserver" {
		return checkMSSQL(stmt)
	}
	out, err := checkDialect(stmt, engineMySQL)
	if err != nil {
		return "", err
	}
	if _, err := checkDialect(stmt, engineSQLite); err != nil {
		return "", err
	}
	return out, nil
}

// engine is the set of lexical rules a statement is read under.
type engine uint8

const (
	engineMySQL engine = iota
	engineSQLite
	enginePostgres
	engineMSSQL
)

func checkDialect(stmt string, eng engine) (string, error) {
	code, names, err := mask(stmt, eng)
	if err != nil {
		return "", err
	}
	end := len(code)
	for end > 0 && (code[end-1] == ';' || code[end-1] == ' ' || code[end-1] == '\n' || code[end-1] == '\t' || code[end-1] == '\r') {
		end--
	}
	code, stmt = code[:end], stmt[:end]
	if strings.TrimSpace(code) == "" {
		return "", errors.New("empty statement")
	}
	if strings.Contains(code, ";") {
		return "", errors.New("one statement only: remove the inner ';'")
	}
	if first := firstWord(code); first == "(" {
		return "", errors.New("the statement must not start with \"(\": SQLite rejects a parenthesized SELECT, and the guard reads under MySQL and SQLite at once. Drop the parentheses, or wrap each part: SELECT * FROM (SELECT …) t")
	} else if !allowed[strings.ToUpper(first)] {
		return "", fmt.Errorf("the statement must start with SELECT, SHOW, DESCRIBE, DESC, EXPLAIN or WITH, not %q", first)
	}
	isWith, isExplain := strings.EqualFold(firstWord(code), "WITH"), strings.EqualFold(firstWord(code), "EXPLAIN")
	var seen []string // the words before the current one, to read FOR NO KEY UPDATE and FOR KEY SHARE
	for _, w := range strings.FieldsFunc(code, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' // '@' separates: INTO@x is INTO followed by a variable
	}) {
		if strings.EqualFold(w, "INTO") {
			return "", errors.New("INTO writes files or variables")
		}
		if isWith && (strings.EqualFold(w, "DELETE") || strings.EqualFold(w, "UPDATE") || strings.EqualFold(w, "MERGE") || ((strings.EqualFold(w, "INSERT") || strings.EqualFold(w, "REPLACE")) && !calledAsFunction(code, w))) {
			return "", fmt.Errorf("a WITH that ends in %s is a write", strings.ToUpper(w))
		}
		if (strings.EqualFold(w, "UPDATE") || strings.EqualFold(w, "SHARE")) && lockClause(seen) {
			return "", errors.New("FOR UPDATE, FOR SHARE, FOR NO KEY UPDATE and FOR KEY SHARE take locks that others wait for")
		}
		if isExplain && (strings.EqualFold(w, "ANALYZE") || strings.EqualFold(w, "ANALYSE")) {
			return "", errors.New("EXPLAIN ANALYZE runs the statement it explains")
		}
		seen = append(seen, w)
		if refused(w) {
			return "", fmt.Errorf("%s is not allowed: it reads files, runs SQL the guard cannot see, takes locks that others wait for or changes the session", strings.ToUpper(w))
		}
	}
	if m := refusedCall.FindString(code); m != "" {
		return "", fmt.Errorf("%s is not allowed: it reads files, opens other connections, takes locks that others wait for or sleeps", strings.ToUpper(strings.TrimRight(m, "( \t\r\n")))
	}
	// A function name can be written between quotes (MySQL runs `load_file`(...)): look inside the quoted names too, as mask read them.
	// An exact name counts anywhere; a family prefix only when called, as refusedCall does: `lo_id` is a column and "pg_sleep" a MySQL literal.
	for _, q := range names {
		n := q.text
		if refused(n) || q.called && refusedPrefix.MatchString(n) {
			return "", fmt.Errorf("%s is not allowed, even between quotes", strings.ToUpper(strings.TrimSpace(n)))
		}
	}
	return strings.TrimSpace(stmt), nil
}

// refusedFamilies are name prefixes: large objects, dblink, advisory locks (they outlive a rollback), sleeping, reading or listing server files
// (pg_ls_*, pg_read_*, pg_file_* of adminpack, which writes files even in a READ ONLY transaction), and the *_to_xml functions that run the text of
// a query or cursor the guard never sees.
const refusedFamilies = `pg_stat_reset|lo_|dblink|pg_advisory|pg_try_advisory|pg_sleep|pg_ls_|pg_read_|pg_file_|pg_log_backend|query_to_xml|cursor_to_xml`

// refusedCall matches the PostgreSQL function families refused by prefix; lo_ starts plenty of column names, so it counts only when called.
var (
	refusedCall   = regexp.MustCompile(`(?i)\b(?:` + refusedFamilies + `)\w*\s*\(`)
	refusedPrefix = regexp.MustCompile(`(?i)^\s*(?:` + refusedFamilies + `)`)
)

// lockClause says whether the words before UPDATE or SHARE end in FOR, FOR NO KEY or FOR KEY.
func lockClause(seen []string) bool {
	n := len(seen)
	at := func(back int, w string) bool { return n >= back && strings.EqualFold(seen[n-back], w) }
	return at(1, "FOR") || (at(1, "KEY") && at(2, "FOR")) || (at(1, "KEY") && at(2, "NO") && at(3, "FOR"))
}

// refused says whether w is a word the guard never lets through: PRAGMA can switch off the read-only mode of SQLite even after EXPLAIN.
// quotedName is an identifier read between quotes; called says a "(" follows it, so it is a function call.
type quotedName struct {
	text   string
	end    int
	called bool
}

func refused(w string) bool {
	switch strings.ToUpper(strings.TrimSpace(w)) {
	case "LOAD_FILE", "GET_LOCK", "PRAGMA", "ATTACH", "DETACH",
		"PG_READ_FILE", "PG_READ_BINARY_FILE", "PG_LS_DIR", "SET_CONFIG", "NEXTVAL", "SETVAL", "PG_TERMINATE_BACKEND", "PG_CANCEL_BACKEND",
		"PG_STAT_FILE", "PG_RELOAD_CONF", "PG_ROTATE_LOGFILE", "PG_PROMOTE", "PG_SWITCH_WAL", "PG_CREATE_RESTORE_POINT", "PG_STAT_RESET":
		return true
	}
	return false
}

// calledAsFunction says whether every occurrence of the word w in code is followed by "(": INSERT(...) and REPLACE(...) are functions that read.
func calledAsFunction(code, w string) bool {
	lower, w := strings.ToLower(code), strings.ToLower(w)
	for from := 0; ; {
		i := strings.Index(lower[from:], w)
		if i < 0 {
			return true
		}
		end := from + i + len(w)
		if end < len(lower) && (lower[end] == '_' || lower[end] >= 'a' && lower[end] <= 'z' || lower[end] >= '0' && lower[end] <= '9') {
			from = end // part of a longer name
			continue
		}
		if start := from + i; start > 0 && (lower[start-1] == '_' || lower[start-1] >= 'a' && lower[start-1] <= 'z' || lower[start-1] >= '0' && lower[start-1] <= '9') {
			from = end
			continue
		}
		rest := strings.TrimLeft(lower[end:], " \t\r\n")
		if !strings.HasPrefix(rest, "(") {
			return false
		}
		from = end
	}
}

// firstWord is the leading run of letters of code, or its first character when it starts with anything else.
func firstWord(code string) string {
	code = strings.TrimLeft(code, " \t\r\n")
	n := 0
	for n < len(code) && (code[n] >= 'a' && code[n] <= 'z' || code[n] >= 'A' && code[n] <= 'Z') {
		n++
	}
	if n == 0 && code != "" {
		return code[:1]
	}
	return code[:n]
}

// mask returns s with the inside of quoted text and the comments replaced by spaces, byte for byte, so a ';' or a verb in a string or comment
// is not read as code. It refuses an unterminated quote or comment, and the executable comments /*! ... */ that MySQL runs as code.
// The rules are those of eng: SQLite has [bracket] identifiers and no backslash escapes; PostgreSQL has $tag$ quotes, E” strings, nested comments
// and # as an operator, and reads plain strings without backslash escapes (the session sets standard_conforming_strings=on).
func mask(s string, eng engine) (string, []quotedName, error) {
	sqlite, pg, mssql := eng == engineSQLite, eng == enginePostgres, eng == engineMSSQL
	b := []byte(s)
	var names []quotedName // what sits between quotes as an identifier, read in the same pass that masks literals and comments
	isIdent := func(k int) bool {
		return k >= 0 && (b[k] == '_' || b[k] == '$' || b[k] >= '0' && b[k] <= '9' || b[k] >= 'a' && b[k] <= 'z' || b[k] >= 'A' && b[k] <= 'Z' || b[k] >= 0x80)
	}
	blank := func(from, to int) {
		for k := from; k < to; k++ {
			b[k] = ' '
		}
	}
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case pg && c == '$' && !isIdent(i-1) && dollarTag(b[i:]) > 0:
			tag := string(b[i : i+dollarTag(b[i:])])
			end := strings.Index(string(b[i+len(tag):]), tag)
			if end < 0 {
				return "", nil, errors.New("unterminated $-quoted string")
			}
			blank(i+len(tag), i+len(tag)+end)
			i += len(tag) + end + len(tag)
		case c == '\'' || c == '"' || c == '`' && !mssql: // T-SQL has no backtick quote: it stays code, so what it would hide is read
			// PostgreSQL: a backslash escapes only inside E'…'; U&"…" can spell a function name with escapes, so it is refused.
			escapes := !sqlite && c != '`' && !pg && !mssql || pg && c == '\'' && i > 0 && (b[i-1] == 'E' || b[i-1] == 'e') && !isIdent(i-2)
			if pg && c == '"' && i >= 2 && b[i-1] == '&' && (b[i-2] == 'U' || b[i-2] == 'u') {
				return "", nil, errors.New("U&\"…\" identifiers are not allowed")
			}
			j := i + 1
			for ; j < len(b); j++ {
				if b[j] == '\\' && escapes {
					j++
					continue
				}
				if b[j] == c {
					if j+1 < len(b) && b[j+1] == c {
						j++
						continue
					}
					break
				}
			}
			if j >= len(b) {
				return "", nil, errors.New("unterminated quote")
			}
			if c != '\'' {
				names = append(names, quotedName{text: strings.ReplaceAll(string(b[i+1:j]), string([]byte{c, c}), string(c)), end: j + 1})
			}
			blank(i+1, j)
			i = j + 1
		case c == '[' && (sqlite || mssql): // an identifier: nothing inside it is code. T-SQL doubles the closing bracket: [a]]b] is one name, a]b.
			j := i + 1
			for j < len(b) && (b[j] != ']' || mssql && j+1 < len(b) && b[j+1] == ']') {
				if b[j] == ']' {
					j++
				}
				j++
			}
			if j >= len(b) {
				return "", nil, errors.New("unterminated [identifier]")
			}
			names = append(names, quotedName{text: strings.ReplaceAll(string(b[i+1:j]), "]]", "]"), end: j + 1})
			blank(i+1, j)
			i = j + 1
		case (c == '#' && !pg && !mssql) || (c == '-' && i+1 < len(b) && b[i+1] == '-' && (sqlite || pg || mssql || i+2 >= len(b) || strings.IndexByte(" \t\r\n", b[i+2]) >= 0)): // MySQL: -- needs a space after it; SQLite: it is always a comment. # is a comment for MySQL and an illegal token for SQLite (the statement fails to prepare, nothing runs).
			j := i
			for j < len(b) && b[j] != '\n' && !(mssql && b[j] == '\r') { // T-SQL: a lone CR may end the line too; reading more code than it does only refuses more
				j++
			}
			blank(i, j)
			i = j
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			if !mssql && i+2 < len(b) && (b[i+2] == '!' || (b[i+2] == 'M' && i+3 < len(b) && b[i+3] == '!')) {
				return "", nil, errors.New("executable comment /*! ... */ is not allowed")
			}
			end := i + 2
			for depth := 1; depth > 0; {
				switch {
				case end+1 >= len(b):
					return "", nil, errors.New("unterminated comment")
				case (pg || mssql) && b[end] == '/' && b[end+1] == '*':
					depth++
					end += 2
				case b[end] == '*' && b[end+1] == '/':
					depth--
					end += 2
				default:
					end++
				}
			}
			blank(i, end)
			i = end
		default:
			i++
		}
	}
	for k := range names { // after masking, comments between the name and its "(" are blanks
		e := names[k].end
		for e < len(b) && strings.IndexByte(" \t\r\n\v\f", b[e]) >= 0 { // T-SQL takes a vertical tab or a form feed as a space too
			e++
		}
		names[k].called = e < len(b) && b[e] == '('
	}
	return string(b), names, nil
}

// dollarTag is the length of the $tag$ opener at the start of b, or 0 when there is none ($1 is a parameter, a tag does not start with a digit).
func dollarTag(b []byte) int {
	for k := 1; k < len(b); k++ {
		switch {
		case b[k] == '$':
			return k + 1
		case b[k] == '_' || b[k] >= 'a' && b[k] <= 'z' || b[k] >= 'A' && b[k] <= 'Z' || b[k] >= 0x80 || k > 1 && b[k] >= '0' && b[k] <= '9':
		default:
			return 0
		}
	}
	return 0
}

// mssqlWords are the words that start a statement that is not a read, or that change the session, take locks or run SQL the guard cannot see.
// T-SQL accepts several statements with no ';' between them (SELECT 1 DELETE FROM t), so they are refused in any position outside quotes.
var mssqlWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`INSERT UPDATE DELETE MERGE EXEC EXECUTE BEGIN COMMIT ROLLBACK SAVE SET USE DECLARE WAITFOR WHILE DBCC KILL BACKUP RESTORE
		SHUTDOWN RECONFIGURE CHECKPOINT BULK CREATE ALTER DROP TRUNCATE GRANT DENY REVOKE OPENQUERY OPENROWSET OPENDATASOURCE OPENXML READTEXT WRITETEXT
		UPDATETEXT UPDLOCK XLOCK TABLOCKX TABLOCK HOLDLOCK PAGLOCK SERIALIZABLE REPEATABLEREAD INTO GOTO RECEIVE CONVERSATION SETUSER REVERT RAISERROR`) {
		mssqlWords[w] = true
	}
}

// mssqlPairs are verbs refused only before these words: alone they are common column names (enable, signature, master).
var mssqlPairs = map[string]map[string]bool{
	"ENABLE":  {"TRIGGER": true},
	"DISABLE": {"TRIGGER": true},
	"ADD":     {"SENSITIVITY": true, "SIGNATURE": true, "COUNTER": true},
	"OPEN":    {"SYMMETRIC": true, "MASTER": true},
	"CLOSE":   {"SYMMETRIC": true, "MASTER": true, "ALL": true},
}

// mssqlCall matches a call to a system procedure family or to a function that reads a log or trace file; mssqlFuncs are the names refused when called between brackets or quotes.
var (
	mssqlCall  = regexp.MustCompile(`(?i)\b(?:xp_\w*|sp_\w*|fn_dblog|fn_dump_dblog|fn_trace_gettable|fn_get_audit_file|fn_xe_file_target_read_file)[\s\v]*\(`)
	mssqlFuncs = map[string]bool{"OPENQUERY": true, "OPENROWSET": true, "OPENDATASOURCE": true, "OPENXML": true}
)

// endings is how T-SQL may read a word: a keyword stuck to a number literal starts a new token where the number ends (1DELETE,
// 1e0WAITFOR and 0x1TRUNCATE run the verb), so a word that starts with a digit is read as each of its endings; it only refuses more.
func endings(w string) []string {
	if w == "" || w[0] < '0' || w[0] > '9' {
		return []string{w}
	}
	out := make([]string, 0, len(w)-1)
	for i := 1; i < len(w); i++ {
		out = append(out, w[i:])
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

// checkMSSQL is the guard under T-SQL's rules alone: one statement that starts with SELECT or WITH and holds none of the words of mssqlWords
// outside quotes, no call to xp_* or sp_* and no NEXT VALUE FOR (it advances a sequence). A [name] or "name" is an identifier: [update] is a column.
func checkMSSQL(stmt string) (string, error) {
	code, names, err := mask(stmt, engineMSSQL)
	if err != nil {
		return "", err
	}
	end := len(code)
	for end > 0 && strings.IndexByte(";  \n\t\r", code[end-1]) >= 0 {
		end--
	}
	code, stmt = code[:end], stmt[:end]
	if strings.TrimSpace(code) == "" {
		return "", errors.New("empty statement")
	}
	if strings.Contains(code, ";") {
		return "", errors.New("one statement only: remove the inner ';'")
	}
	if first := firstWord(code); !strings.EqualFold(first, "SELECT") && !strings.EqualFold(first, "WITH") {
		return "", fmt.Errorf("the statement must start with SELECT or WITH, not %q", first)
	}
	prev := ""
	for _, word := range strings.FieldsFunc(code, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }) {
		ws := endings(strings.ToUpper(word))
		cur := ws[len(ws)-1]
		for _, w := range ws {
			if mssqlWords[w] {
				return "", fmt.Errorf("%s is not allowed: T-SQL runs a second statement with no ';', so a write, a lock, a session change or SQL the guard cannot see is refused anywhere", w)
			}
			if prev == "NEXT" && w == "VALUE" {
				return "", errors.New("NEXT VALUE FOR advances a sequence")
			}
			if mssqlPairs[prev][w] {
				return "", fmt.Errorf("%s %s changes the database or the session", prev, w)
			}
			if w == "NEXT" || mssqlPairs[w] != nil {
				cur = w
			}
		}
		prev = cur
	}
	if m := mssqlCall.FindString(code); m != "" {
		return "", fmt.Errorf("%s is not allowed: system procedures and log readers run SQL or read files the guard cannot see", strings.ToUpper(strings.TrimRight(m, "( \t\r\n")))
	}
	for _, q := range names {
		if n := strings.ToUpper(strings.TrimSpace(q.text)); q.called && (mssqlFuncs[n] || mssqlCall.MatchString(q.text+"(")) {
			return "", fmt.Errorf("%s is not allowed, even between quotes", n)
		}
	}
	return strings.TrimSpace(stmt), nil
}
