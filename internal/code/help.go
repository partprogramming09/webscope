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
fields {table, tenant?}: columns of a table, rows with a value, who reads and writes each.
consumers {table, column} or {column_only}: each read and write of a column, file:line.
map {module, walkthrough?}: routes, calls and screens of a front module.
map_back {query, offset?}: from a screen (its module, or a part of its route path with a slash, such as sales-tariffs/bulk-upload) or an API address to endpoint, controller, service and table; when endpoints do not fit, the last line gives the offset of the next page.
contract {endpoint, table?, tenant?, map?}: endpoint is METHOD /path (POST /api/orders). What each front call to it sends (its object and TypeScript type, in snake_case when the front uses axios-case-converter) against the rules of the Laravel method (its FormRequest or an inline validate): sent but not in the rules (validated() drops them), required but not sent, near names, required but optional in the front type; "incomplete" names what could not be read. On Laravel with MySQL, "limits" compares each text rule's max: with its column in table (default: the table of the first unique rule; a field whose column has another name is found through the module's Resources, or map {field: column}): a max above the column, or no max on a sized column, passes validation and fails in the database.
flows {module}: screens, endpoints and tables together, as evidence for user stories.
cases {module}: the test cases of a module as a list; it runs nothing.
access {module?}: Laravel only. The login and the permission each endpoint asks for in the code: what loads its route file, its groups, its own middleware, its controller, its FormRequest and the code it calls. It lists apart the ones with no login or no permission seen, what could not be read, and the front modules that hide a button with can() over such an endpoint. module is a backend or front module, a part of an address or METHOD /path; with none, one line of counts per module. It reads code and sends nothing: «not seen» is not «open».
legacy {path, module?, rejects?}: endpoints, callers and tables of a legacy PHP folder, against the new module's; rejects:true adds the lines of each file that stop a request (throw, die, exit, a 4xx/5xx status).
rows {table, a, b, key?, children?, tenant?}: how two rows differ, no values. With no tenant, a table missing from the central database and exactly one tenant there: that tenant is used and the answer says so. a and b are {column: value} or an id (column key, id by default). children {table: column} counts the rows that point at each and, when the counts are equal, names the columns whose values differ.
snap {name, sql, key?, tenant?} then snap_diff {name}: what an action changed; key is a column, or several separated by commas.
leftovers {table, column or columns[≤10], prefix?, deleted? {column: value}, ids?, tenant?}: how many rows of a table have a column that starts with the test prefix (ZZ_ by default): what a test left behind; a count, no values. ids is the key column: it lists the live rows' keys (50 at most) and a DELETE for the user to run by hand in a demo tenant; webscope never runs it.
help {topic?}: this list. Topics: migration.
Migrating a module, parity with a legacy system, user stories or test cases: code(help, {topic: "migration"}) gives the steps and the tool for each.`

// help answers the list of actions, or the playbook of a topic.
func help(args map[string]any) (string, error) {
	switch topic := input.Str(args, "topic"); topic {
	case "":
		return helpText, nil
	case "migration":
		return migrationPlaybook, nil
	default:
		return "", fmt.Errorf("no topic %q: the topics are migration. Next: code(help) lists the actions", echo(topic))
	}
}
