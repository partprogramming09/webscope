package code

import (
	_ "embed"
	"fmt"

	"github.com/partprogramming09/webscope/internal/input"
)

//go:embed playbook-migration.md
var migrationPlaybook string

// codeActions are the actions of code, in the order help lists them.
var codeActions = []string{"doctor", "fields", "consumers", "map", "map_back", "contract", "flows", "cases", "access", "legacy", "rows", "snap", "snap_diff", "leftovers", "help"}

const helpText = `code(action, args?) reads the project and the database; it never writes.
doctor: checks the setup in one call (each WEBSCOPE_ variable, the database with SELECT 1, the folders, the tenants); run it first, or when a call fails for the environment.
fields {table, tenant?}: columns of a table, rows with a value, who reads and writes each, plus primary key, unique/indexes and foreign keys (outgoing and child tables).
consumers {table, column} or {column_only}: each read and write of a column, file:line.
map {module, walkthrough?}: routes, calls and screens of a front module.
map_back {query, offset?}: from a screen (its module, or a part of its route path with a slash, such as sales-tariffs/bulk-upload) or an API address to endpoint, controller, service and table; when endpoints do not fit, the last line gives the offset of the next page.
contract {endpoint, table?, tenant?, map?}: endpoint is METHOD /path (POST /api/orders). What each front call to it sends (its object and TypeScript type, in snake_case when the front uses axios-case-converter) against the rules of the Laravel method (its FormRequest or an inline validate): sent but not in the rules (validated() drops them), required but not sent, near names, required but optional in the front type; "incomplete" names what could not be read. On Laravel with MySQL, PostgreSQL or SQL Server, "limits" compares each text rule's max: with its column in table (default: the table of the first unique rule; a field whose column has another name is found through the module's Resources, or map {field: column}): a max above the column, or no max on a sized column, passes validation and fails in the database. On Laravel, when a front call declares a TypeScript response generic (<Order>, <Order[]>), it also compares the response keys (Resource or response()->json([...])) against what the front expects (dynamic returns are marked incomplete).
flows {module}: screens, endpoints and tables together, as evidence for user stories.
cases {module}: the test cases of a module as a list; it runs nothing.
access {module?}: Laravel only. The login and the permission each endpoint asks for in the code: what loads its route file, its groups, its own middleware, its controller, its FormRequest and the code it calls. It lists apart the ones with no login or no permission seen, what could not be read, and the front modules that hide a button with can() over such an endpoint. module is a backend or front module, a part of an address or METHOD /path; with none, one line of counts per module. It reads code and sends nothing: «not seen» is not «open».
legacy {path, module?, rejects?}: endpoints, callers and tables of a legacy PHP folder, against the new module's: tables, columns, and the operations (insert, update, delete) and outputs (excel, pdf, upload) not seen in it; rejects:true adds the lines of each file that stop a request (throw, die, exit, a 4xx/5xx status).
rows {table, a, b, key?, children?, tenant?}: how two rows differ, no values. With no tenant, a table missing from the central database and exactly one tenant there: that tenant is used and the answer says so. a and b are {column: value} or an id (column key, id by default). children {table: column} counts the rows that point at each and, when the counts are equal, names the columns whose values differ, or says that the same values are paired in other rows.
snap {name, sql, key?, tenant?} then snap_diff {name}: what an action changed; key is a column, or several separated by commas.
leftovers {table, column or columns[≤10], prefix?, deleted? {column: value}, ids?, tenant?}: how many rows of a table have a column that starts with the test prefix (ZZ_ by default): what a test left behind; a count, no values. ids is the key column: it lists the live rows' keys (50 at most) and a DELETE for the user to run by hand in a demo tenant; webscope never runs it.
help {topic?}: this list. Topics: migration, debug, audit, db, security.
Migrating a module, parity with a legacy system, user stories or test cases: code(help, {topic: "migration"}) gives the steps and the tool for each.`

const debugPlaybook = `Debugging a 500 error or a field that does not save (read-only; writes only via the screen on ZZ_ rows with approval).

1. Environment. If a tool fails on connection or folders, run ` + "`code doctor`" + ` first.
2. Trace the endpoint. ` + "`code map_back`" + ` with the screen module or API path gives the route, controller, service and tables.
3. Static contract. ` + "`code contract`" + ` on the failing ` + "`METHOD /path`" + ` checks fields sent vs validation rules and column length limits (a common cause of silent drops or 500s).
4. Live screen. Run ` + "`page load`" + ` then ` + "`page state`" + `, reproduce with ` + "`page fill`" + ` and ` + "`page click`" + `.
5. Network & backend log. ` + "`page payloads`" + ` shows status, timing, repeated calls and (with WEBSCOPE_LOG) the backend error lines written since the click; ` + "`page payloads {index}`" + ` shows the full body.
6. Sent vs saved vs read. Run ` + "`check`" + ` without a map first to get a proposed map, then pass it back to see exact differences.
7. Side effects. Wrap the action with ` + "`code snap`" + ` before and ` + "`code snap_diff`" + ` after to see every inserted, updated or deleted row.
8. Report with ` + "`page verify`" + `, separating verified facts from unverified ones.`

const auditPlaybook = `Auditing a screen before a PR or release (read-only unless testing a ZZ_ write with approval).

1. Scope. ` + "`code flows`" + ` and ` + "`code cases`" + ` list the module's screens, endpoints, tables and test cases.
2. Open & inspect. ` + "`page open`" + ` navigates via the app router and waits for data; ` + "`page state`" + ` checks console errors, alerts, fields and buttons.
3. Visual & DOM checks. ` + "`page audit`" + ` flags unrendered text, covered or clipped controls, overflow and unlabeled inputs.
4. Responsive widths. ` + "`page frame`" + ` runs ` + "`page audit`" + ` at narrow widths (e.g. 375, 768) when the app allows framing.
5. Network health. ` + "`page payloads`" + ` flags 4xx/5xx, slow requests (>=2 s) and repeated/N+1 calls.
6. Error handling & double submit. ` + "`page simulate`" + ` tests 500/422 states without touching the server; ` + "`page click`" + ` with ` + "`times:2`" + ` tests double-click protection.
7. Evidence. Record claims with ` + "`page verify`" + ` and print the table with ` + "`page verify {report:true}`" + `.`

const dbPlaybook = `Understanding an unknown table safely (read-only; never print customer row values).

1. Setup. ` + "`code doctor`" + ` confirms the database connection and tenant detection.
2. Table sheet. ` + "`code fields`" + ` gives columns, types, null counts and which backend files touch each column.
3. Counts only. Use ` + "`query`" + ` for ` + "`SELECT COUNT(*)`" + `, ` + "`GROUP BY`" + ` status counts, or schema queries—never dump customer rows.
4. Code readers/writers. ` + "`code consumers`" + ` shows ` + "`file:line`" + ` for who reads and writes a column (estimate).
5. Diffing actions. ` + "`code snap`" + ` before an action and ` + "`code snap_diff`" + ` after show exact row changes; ` + "`code rows`" + ` compares two rows and their child counts without values.
6. Cleanup check. ` + "`code leftovers`" + ` counts remaining ` + "`ZZ_`" + ` test rows.`

const securityPlaybook = `Reviewing authentication and permissions (reads source files only; «not seen» is not proof of «open»).

1. Module overview. ` + "`code access`" + ` (no module) prints one line of counts per Laravel module; pass a module or ` + "`METHOD /path`" + ` for endpoint details.
2. Hidden buttons vs backend guards. Check the endpoints flagged where the front uses ` + "`can()`" + ` (also visible via ` + "`code map`" + ` with ` + "`walkthrough:true`" + `) but no backend permission was seen.
3. Verify the chain. ` + "`code map_back`" + ` locates the controller and service to inspect custom authorization logic or closures marked «not read whole».
4. Live check. Test with a real account that lacks the permission or inspect responses with ` + "`page payloads`" + `, and log verified outcomes via ` + "`page verify`" + `.`

// help answers the list of actions, or the playbook of a topic.
func help(args map[string]any) (string, error) {
	switch topic := input.Str(args, "topic"); topic {
	case "":
		return helpText, nil
	case "migration":
		return migrationPlaybook, nil
	case "debug":
		return debugPlaybook, nil
	case "audit":
		return auditPlaybook, nil
	case "db":
		return dbPlaybook, nil
	case "security":
		return securityPlaybook, nil
	default:
		return "", fmt.Errorf("no topic %q: the topics are migration, debug, audit, db, security. Next: code(help) lists the actions", echo(topic))
	}
}
