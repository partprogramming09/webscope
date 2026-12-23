// Command webscope is an MCP server over stdio with four tools that keep the agent's token use low: query (read-only SQL answered as short TSV),
// page (snippets for testing a screen in Chrome), check (what the screen sent against what was stored and read back) and code (the project's code).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/partprogramming09/webscope/internal/check"
	"github.com/partprogramming09/webscope/internal/code"
	"github.com/partprogramming09/webscope/internal/db"
	"github.com/partprogramming09/webscope/internal/input"
	"github.com/partprogramming09/webscope/internal/page"
)

const (
	version      = "0.7.64"
	instructions = `query(sql): one read-only statement (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH). The answer is TSV with a header; \N is NULL; rows and cells are capped, so refine with WHERE or fewer columns. page(action,args?): test a screen in Chrome; start with page(help). check(sent,table,where,map,after?,at?,tenant?): sent is a request page captured ("POST /api/quotes"), where {column:value} picks one row, map {sent field:column}, after a later captured read; only differences are shown. code(action,args?): fields {table,tenant?} is the sheet of a table (counts, never values); consumers {table,column} lists who reads and writes a column in the backend (an estimate); map {module,walkthrough?} the routes, calls and screens of a front module; map_back {query} from them to endpoint, controller, service and table; contract {endpoint} what the front sends to an endpoint against what its method validates; flows {module} both in one answer, as evidence for user stories; cases {module} the tests it needs, as a list; access {module?} the login and permission each Laravel endpoint asks for; legacy {path,module?} endpoints, callers and tables of a legacy folder, against the new module's tables; rows {table,a,b,children?} how two rows differ, no values; snap {name,sql,key?,tenant?} keeps a query and snap_diff {name} shows what changed since (new, deleted, before → after). Migrating a module, parity with a legacy system, user stories or test cases: call code(help, {topic:"migration"}) first, it gives the steps and the tool for each. If a tool fails, report it as is.`
)

// query answers a query call: plain text on success, and on failure a text that starts with "Failed:" and names the next step, marked as an error.
func query(s *db.Source) mcp.ToolHandlerFor[db.QueryArgs, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in db.QueryArgs) (*mcp.CallToolResult, any, error) {
		text, err := s.Answer(ctx, in)
		if err != nil {
			text = db.Failure(err, in.Tenant)
		}
		return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	}
}

func newServer(s *db.Source, p *page.Tool) *mcp.Server {
	closed := false // query, check and code touch only local files and the project database
	srv := mcp.NewServer(&mcp.Implementation{Name: "webscope", Version: version}, &mcp.ServerOptions{Instructions: instructions, Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}}})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "query",
		Title:       "Read-only SQL",
		Description: "One read-only SQL statement (SELECT, SHOW, DESCRIBE, EXPLAIN, WITH) on the project database; never writes. Answer: TSV with header, \\N is NULL, rows capped (limit: default 50, max 500). Table shape: code fields.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed},
	}, guarded(traced("query", query(s))))
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "page",
		Title:       "Screen test in Chrome",
		Description: "Test a screen in Chrome: returns text, or JavaScript to run with Claude in Chrome's javascript_tool. Call page(help) first for actions and args. Data changes only through the screen, on rows prefixed ZZ_.",
		InputSchema: input.Schema,
	}, guarded(traced("page", p.Handle)))
	cd := &code.Tool{Src: s, Backend: os.Getenv("WEBSCOPE_BACKEND"), Front: os.Getenv("WEBSCOPE_FRONT"), Legacy: os.Getenv("WEBSCOPE_LEGACY")}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "code",
		Title:       "Project code",
		Description: "Read-only facts on the project's code and tables, never row values: fields, consumers, map, map_back, contract, flows, cases, access, legacy, rows, snap, snap_diff. code(help) gives the args. Use before page.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed},
		InputSchema: input.Schema,
	}, guarded(traced("code", cd.Handle)))
	ck := &check.Tool{Src: s, Page: p, Pairs: cd.FieldColumns}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "check",
		Title:       "Sent vs saved vs read",
		Description: "After a page action: the row in table picked by where {column:value} against the captured request sent (\"POST /api/x\") via map {field:column}; after: a later captured read. Read-only; shows only differences.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed},
		InputSchema: check.Schema,
	}, guarded(traced("check", ck.Handle)))
	return srv
}

// tenantLookup is the query that finds a tenant's database: WEBSCOPE_TENANT_QUERY, or "" to let the source tell Hyn Tenancy from stancl/tenancy by the
// tables of the central database.
func tenantLookup() string { return os.Getenv("WEBSCOPE_TENANT_QUERY") }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Fprintf(os.Stderr, "webscope %s\n", version)
	pg := page.New(os.Getenv("WEBSCOPE_APP_URL"))
	pg.Life = ctx
	traceTo = openTrace()
	pg.Trace = traceTo
	if err := newServer(&db.Source{URL: os.Getenv("WEBSCOPE_DB_URL"), TenantQuery: tenantLookup()}, pg).Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "webscope:", err)
		os.Exit(1)
	}
}

// guarded is the handler h that answers an error instead of panicking: a bug in one tool must not take the whole server down.
func guarded[In, Out any](h mcp.ToolHandlerFor[In, Out]) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (res *mcp.CallToolResult, out Out, err error) {
		defer func() {
			if r := recover(); r != nil {
				res = &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("Failed: internal error (%v). Next: report it with the arguments you sent.", r)}}}
				err = nil
			}
		}()
		return h(ctx, req, in)
	}
}
