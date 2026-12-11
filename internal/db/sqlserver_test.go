package db_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	_ "github.com/microsoft/go-mssqldb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/check"
	"github.com/partprogramming09/webscope/internal/code"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
	"github.com/partprogramming09/webscope/internal/page"
)

const (
	msMain   = "zz_ws_main"
	msTenant = "zz_ws_ten"
)

// msSource needs WEBSCOPE_TEST_MSSQL (a sqlserver:// URL of a login that may create databases and logins); without it the test is skipped. Two logins
// are used on purpose: that one only builds the fixture, and the Source reads with zz_reader, a login with db_datareader and nothing else, which is
// what the server relies on to never write.
func msSource(t *testing.T) *db.Source {
	t.Helper()
	raw := os.Getenv("WEBSCOPE_TEST_MSSQL")
	if raw == "" {
		t.Skip("WEBSCOPE_TEST_MSSQL is not set: no SQL Server to test against (set it to a sqlserver:// URL of a login that may create databases)")
	}
	base, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	open := func(database string) *sql.DB {
		u := *base
		q := u.Query()
		q.Set("database", database)
		u.RawQuery = q.Encode()
		c, err := sql.Open("sqlserver", u.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	exec := func(c *sql.DB, qs ...string) {
		t.Helper()
		for _, q := range qs {
			if _, err := c.Exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	}
	drop := func(admin *sql.DB) {
		for _, d := range []string{msMain, msTenant} {
			admin.Exec(`IF DB_ID('` + d + `') IS NOT NULL BEGIN ALTER DATABASE [` + d + `] SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE [` + d + `] END`)
		}
		admin.Exec(`IF EXISTS (SELECT 1 FROM sys.server_principals WHERE name = 'zz_reader') DROP LOGIN zz_reader`)
	}
	admin := open("master")
	drop(admin)
	t.Cleanup(func() { drop(open("master")) })
	b := make([]byte, 6)
	rand.Read(b)
	pw := "Zz_" + hex.EncodeToString(b) + "9a"
	exec(admin, `CREATE DATABASE `+msMain, `CREATE DATABASE `+msTenant, `CREATE LOGIN zz_reader WITH PASSWORD = '`+pw+`', CHECK_POLICY = OFF`)
	for _, d := range []string{msMain, msTenant} {
		c := open(d)
		exec(c, `CREATE USER zz_reader FOR LOGIN zz_reader`, `ALTER ROLE db_datareader ADD MEMBER zz_reader`,
			`CREATE TABLE zz_items (id int, name nvarchar(50), ref uniqueidentifier, price decimal(10,2), made datetime2(3), ok bit, note nvarchar(20) NULL)`)
	}
	exec(open(msMain),
		`INSERT INTO zz_items VALUES (1, N'ZZ_a', '6F9619FF-8B86-D011-B42D-00C04FC964FF', 12.50, '2026-12-11 10:20:30.123', 1, NULL)`,
		`INSERT INTO zz_items VALUES (2, N'ZZ_b', NULL, 3.00, NULL, 0, N'x')`,
		`CREATE TABLE zz_hosts (fqdn nvarchar(50), db_name nvarchar(50))`, `INSERT INTO zz_hosts VALUES (N'a.test', N'`+msTenant+`')`)
	exec(open(msTenant), `INSERT INTO zz_items VALUES (7, N'ZZ_tenant', NULL, 1.00, NULL, 1, NULL)`)

	u := *base
	u.User = url.UserPassword("zz_reader", pw)
	q := u.Query()
	q.Set("database", msMain)
	u.RawQuery = q.Encode()
	return &db.Source{URL: u.String(), TenantQuery: "SELECT db_name FROM zz_hosts WHERE fqdn = ?"}
}

func TestSQLServerQueryReadsTSVAndShowsEachTypeAsText(t *testing.T) {
	src := msSource(t)
	got, err := src.Answer(context.Background(), db.QueryArgs{SQL: "SELECT TOP (2) id, ref, price, made, ok, note FROM zz_items ORDER BY id"})
	// The uniqueidentifier is the canonical text, not the 16 bytes; a decimal keeps its scale; a bit is 1 or 0; NULL is \N.
	want := "id\tref\tprice\tmade\tok\tnote\n1\t6F9619FF-8B86-D011-B42D-00C04FC964FF\t12.50\t2026-12-11 10:20:30\t1\t\\N\n2\t\\N\t3.00\t\\N\t0\tx\n(2 rows)"
	if err != nil || got != want {
		t.Fatalf("got %q, %v\nwant %q", got, err, want)
	}
}

func TestSQLServerTenantIsADatabaseSetByTheConnection(t *testing.T) {
	src := msSource(t)
	got, err := src.Answer(context.Background(), db.QueryArgs{SQL: "SELECT name FROM zz_items", Tenant: "a.test"})
	if err != nil || got != "name\nZZ_tenant\n(1 rows)" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := src.Answer(context.Background(), db.QueryArgs{SQL: "SELECT 1", Tenant: "nobody.test"}); err == nil {
		t.Error("an unknown tenant must be an error")
	}
}

func TestSQLServerGuardRefusesAWriteAndAMissingTableIsHinted(t *testing.T) {
	src := msSource(t)
	if _, err := src.Answer(context.Background(), db.QueryArgs{SQL: "DELETE FROM zz_items"}); err == nil {
		t.Error("the guard must refuse a DELETE")
	}
	_, err := src.Answer(context.Background(), db.QueryArgs{SQL: "SELECT * FROM zz_item"})
	if err == nil || !strings.Contains(err.Error(), "zz_items") {
		t.Errorf("a near table name must be offered: %v", err)
	}
	_, err = src.Answer(context.Background(), db.QueryArgs{SQL: "SELECT nam FROM zz_items"})
	if err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("a near column name must be offered: %v", err)
	}
}

// A statement that never went through the guard still cannot write: the login has db_datareader only.
func TestSQLServerLoginRefusesAWriteWithoutTheGuard(t *testing.T) {
	src := msSource(t)
	conn, driver, err := src.Open(context.Background(), "")
	if err != nil || driver != "sqlserver" {
		t.Fatalf("%v %q", err, driver)
	}
	for name, q := range map[string]string{"insert": "INSERT INTO zz_items (id) VALUES (9)", "ddl": "CREATE TABLE zz_nope (a int)", "update": "UPDATE zz_items SET name = N'x'"} {
		if _, err := conn.Exec(q); err == nil || !strings.Contains(err.Error(), "permission") {
			t.Errorf("%s with the reading login: err = %v", name, err)
		}
	}
}

func TestSQLServerBadURLNeverShowsThePassword(t *testing.T) {
	for _, raw := range []string{"sqlserver://u:s3cret@127.0.0.1:1?database=x", "sqlserver://u:s3cret@host:notaport?database=x", "mssql://u:s3cret@127.0.0.1:1"} {
		_, err := (&db.Source{URL: raw}).Answer(context.Background(), db.QueryArgs{SQL: "SELECT 1"})
		if err == nil || strings.Contains(err.Error(), "s3cret") || strings.Contains(url.QueryEscape(err.Error()), "s3cret") {
			t.Errorf("%s: err = %v", raw, err)
		}
	}
}

type msCaps struct{ caps []page.Capture }

func (f *msCaps) Captures() []page.Capture { return f.caps }

// The check tool is driven through Handle with the argument type it keeps to itself, so the call is built by reflection from JSON.
func msCheck(t *testing.T, c *check.Tool, spec string) string {
	t.Helper()
	m := reflect.ValueOf(c).MethodByName("Handle")
	arg := reflect.New(m.Type().In(2))
	if err := json.Unmarshal([]byte(spec), arg.Interface()); err != nil {
		t.Fatal(err)
	}
	out := m.Call([]reflect.Value{reflect.ValueOf(context.Background()), reflect.Zero(m.Type().In(1)), arg.Elem()})
	return out[0].Interface().(*mcp.CallToolResult).Content[0].(*mcp.TextContent).Text
}

func TestSQLServerCheckComparesSentAndSaved(t *testing.T) {
	src := msSource(t)
	p := &msCaps{caps: []page.Capture{{M: "POST", U: "http://demo.localhost:8001/api/items", S: 200, Req: `{"name":"ZZ_a","price":"12.50","id":1}`}}}
	got := msCheck(t, &check.Tool{Src: src, Page: p}, `{"sent":"POST /api/items","table":"zz_items","where":{"id":1},"map":{"name":"name","price":"price","id":"id"}}`)
	if !strings.Contains(got, "3 fields: 3 equal") {
		t.Fatalf("check on SQL Server: %s", got)
	}
	got = msCheck(t, &check.Tool{Src: src, Page: p}, `{"sent":"POST /api/items","table":"zz_nope","where":{"id":1},"map":{"name":"name"}}`)
	if !strings.Contains(got, "Failed:") {
		t.Fatalf("a missing table must fail: %s", got)
	}
}

func msCode(t *testing.T, c *code.Tool, action string, args map[string]any) string {
	t.Helper()
	res, _, err := c.Handle(context.Background(), nil, input.Args{Action: action, Args: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func TestSQLServerCodeFieldsAndRows(t *testing.T) {
	src := msSource(t)
	c := &code.Tool{Src: src}
	got := msCode(t, c, "fields", map[string]any{"table": "zz_items"})
	for _, want := range []string{"id", "uniqueidentifier", "decimal", "datetime2", "bit", "note"} {
		if !strings.Contains(got, want) {
			t.Errorf("fields lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Failed:") {
		t.Fatalf("fields: %s", got)
	}
	got = msCode(t, c, "rows", map[string]any{"table": "zz_items", "a": map[string]any{"id": "1"}, "b": map[string]any{"id": "2"}})
	if strings.Contains(got, "Failed:") || !strings.Contains(got, "name") || strings.Contains(got, "6F9619FF") {
		t.Fatalf("rows must say how two rows differ and show no values: %s", got)
	}
	got = msCode(t, c, "fields", map[string]any{"table": "zz_items", "tenant": "a.test"})
	if strings.Contains(got, "Failed:") {
		t.Fatalf("fields with a tenant: %s", got)
	}
}
