package code

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/microsoft/go-mssqldb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
)

func doctorEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"WEBSCOPE_APP_URL", "WEBSCOPE_UPLOADS", "WEBSCOPE_DOWNLOADS", "WEBSCOPE_LOG"} {
		t.Setenv(k, "")
	}
}

func runDoctor(t *testing.T, c *Tool) string {
	t.Helper()
	out, err := c.run(context.Background(), input.Args{Action: "doctor"})
	if err != nil {
		t.Fatalf("doctor must answer, not fail: %v", err)
	}
	return out
}

func TestDoctorWithAnEmptyEnvironmentListsEveryMissingVariableInOneAnswer(t *testing.T) {
	doctorEnv(t)
	out := runDoctor(t, &Tool{Src: &db.Source{}})
	for _, want := range []string{"WEBSCOPE_DB_URL: MISSING", "WEBSCOPE_APP_URL: MISSING", "WEBSCOPE_BACKEND: not set", "WEBSCOPE_FRONT: not set", "WEBSCOPE_LEGACY: not set", "Next: "} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q in:\n%s", want, out)
		}
	}
}

func TestDoctorWithAWorkingSetupSaysEachPartIsOkAndNeverPrintsAPassword(t *testing.T) {
	doctorEnv(t)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	app := httptest.NewServer(http.NotFoundHandler())
	defer app.Close()
	t.Setenv("WEBSCOPE_APP_URL", app.URL)
	c := &Tool{Src: &db.Source{URL: "sqlite://" + dbPath}, Backend: dir, Front: dir}
	out := runDoctor(t, c)
	for _, want := range []string{"WEBSCOPE_DB_URL: ok", "WEBSCOPE_APP_URL: ok", "WEBSCOPE_BACKEND: ok", "WEBSCOPE_FRONT: ok"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FAIL") || strings.Contains(out, "MISSING") {
		t.Errorf("a working setup has no FAIL or MISSING:\n%s", out)
	}
}

func TestDoctorWithTheDatabaseDownNamesTheCauseAndHidesThePassword(t *testing.T) {
	doctorEnv(t)
	c := &Tool{Src: &db.Source{URL: "mysql://ro:s3cr3tpass@127.0.0.1:1/app"}}
	out := runDoctor(t, c)
	if !strings.Contains(out, "WEBSCOPE_DB_URL: FAIL") || !strings.Contains(out, "not reachable") {
		t.Errorf("the dead port must read FAIL and not reachable:\n%s", out)
	}
	if strings.Contains(out, "s3cr3tpass") {
		t.Errorf("the password leaked:\n%s", out)
	}
}

func TestDoctorFlagsAFolderThatDoesNotExistAndABadAppURL(t *testing.T) {
	doctorEnv(t)
	t.Setenv("WEBSCOPE_APP_URL", "localhost:5173")
	t.Setenv("WEBSCOPE_UPLOADS", filepath.Join(t.TempDir(), "nope"))
	missing := filepath.Join(t.TempDir(), "gone")
	out := runDoctor(t, &Tool{Src: &db.Source{}, Backend: missing})
	for _, want := range []string{"WEBSCOPE_BACKEND: FAIL", "WEBSCOPE_APP_URL: FAIL", "WEBSCOPE_UPLOADS: FAIL"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q in:\n%s", want, out)
		}
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("doctor must not create folders")
	}
}

func TestCodeWithTheActionOfAnotherToolNamesThatTool(t *testing.T) {
	c := &Tool{Src: &db.Source{}}
	for action, want := range map[string]string{"query": "query(sql)", "sql": "query(sql)", "state": "page(state)", "click": "page(click)", "load": "page(load)", "check": "check(sent"} {
		res, _, _ := c.Handle(context.Background(), nil, input.Args{Action: action})
		got := res.Content[0].(*mcp.TextContent).Text
		if !res.IsError || !strings.Contains(got, "Next: ") || !strings.Contains(got, want) || strings.Count(got, "Next:") != 1 {
			t.Errorf("%s: %q", action, got)
		}
	}
}

func TestCodeKeepsTheNextThatAnErrorAlreadyHas(t *testing.T) {
	c := &Tool{Src: &db.Source{}}
	res, _, _ := c.Handle(context.Background(), nil, input.Args{Action: "help", Args: map[string]any{"topic": "zzz"}})
	if got := res.Content[0].(*mcp.TextContent).Text; strings.Count(got, "Next:") != 1 {
		t.Errorf("one Next expected: %q", got)
	}
}

// TestSQLServerDoctorWarnsOfALoginThatCanWrite needs WEBSCOPE_TEST_MSSQL like the tests of internal/db: the URL's login (an admin) must be warned about,
// and zz_doc_reader, a login with db_datareader only, must not.
func TestSQLServerDoctorWarnsOfALoginThatCanWrite(t *testing.T) {
	raw := os.Getenv("WEBSCOPE_TEST_MSSQL")
	if raw == "" {
		t.Skip("WEBSCOPE_TEST_MSSQL is not set: no SQL Server to test against (set it to a sqlserver:// URL of a login that may create databases)")
	}
	doctorEnv(t)
	base, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	withDB := func(u url.URL, database string) string {
		q := u.Query()
		q.Set("database", database)
		u.RawQuery = q.Encode()
		return u.String()
	}
	const dbName = "zz_ws_doc"
	open := func(database string) *sql.DB {
		c, err := sql.Open("sqlserver", withDB(*base, database))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	drop := func(admin *sql.DB) {
		admin.Exec(`IF DB_ID('` + dbName + `') IS NOT NULL BEGIN ALTER DATABASE [` + dbName + `] SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE [` + dbName + `] END`)
		admin.Exec(`IF EXISTS (SELECT 1 FROM sys.server_principals WHERE name = 'zz_doc_reader') DROP LOGIN zz_doc_reader`)
	}
	admin := open("master")
	drop(admin)
	t.Cleanup(func() { drop(open("master")) })
	b := make([]byte, 6)
	rand.Read(b)
	pw := "Zz_" + hex.EncodeToString(b) + "9a"
	for _, q := range []string{`CREATE DATABASE ` + dbName, `CREATE LOGIN zz_doc_reader WITH PASSWORD = '` + pw + `', CHECK_POLICY = OFF`} {
		if _, err := admin.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, q := range []string{`CREATE USER zz_doc_reader FOR LOGIN zz_doc_reader`, `ALTER ROLE db_datareader ADD MEMBER zz_doc_reader`} {
		if _, err := open(dbName).Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	out := runDoctor(t, &Tool{Src: &db.Source{URL: withDB(*base, dbName)}})
	if !strings.Contains(out, "the login can write (INSERT, UPDATE, DELETE, ALTER, EXECUTE)") || !strings.Contains(out, "db_datareader") {
		t.Errorf("an admin login must be warned about, with the login to use:\n%s", out)
	}
	reader := *base
	reader.User = url.UserPassword("zz_doc_reader", pw)
	out = runDoctor(t, &Tool{Src: &db.Source{URL: withDB(reader, dbName)}})
	if !strings.Contains(out, "WEBSCOPE_DB_URL: ok") || strings.Contains(out, "can write") {
		t.Errorf("a db_datareader login must read ok and without a warning:\n%s", out)
	}
	if strings.Contains(out, pw) {
		t.Errorf("the password leaked:\n%s", out)
	}
}
