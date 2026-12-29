# Using webscope

**Reader:** people

The contract of each tool: when to use it, what it guarantees, what it cannot do. [reference.md](reference.md) has the full argument reference; this page says how to use the four tools together.

## Guarantees that hold for every tool

- The server never writes to the database. `query` is read-only twice (statement check, read-only session); `check`, `code` and `snap` only read.
- Test writes happen only through the screen (`page`), with the user's approval, on rows prefixed `ZZ_`.
- Answers are short and capped; when something was left out, the answer says so.
- A failure is `Failed: <what happened>. Next: <what to do>.` and is marked as an error. A bug inside a tool answers `Failed: internal error` and the server keeps running.
- Against data that belongs to a customer, ask for the schema and for counts, not for rows.

## The tools

| Tool | Use it to | Never expect |
|---|---|---|
| `query` | Read rows or schema (`SELECT`, `SHOW`, `DESCRIBE`, `EXPLAIN`, `WITH`) | A write, a second statement, `PRAGMA`, `LOAD_FILE`, locks |
| `page` | Read, fill and click a screen in Chrome and see the requests it sent | To drive the browser itself: it returns a snippet that you run with `javascript_tool` (`await: false` for a browser tool that refuses a leading `await`) |
| `check` | Compare what the screen sent, what was stored and what the screen read back | A guess of the field mapping: you give `map` |
| `code` | See who reads and writes a column, the routes and calls of a front module, and what an action wrote | A parsed answer: it searches text, so every answer is an estimate |

### `query(sql, limit?, tenant?)`

- Refine with `WHERE` or fewer columns when the answer says rows or cells were cut (50 rows, at most 500; 200 characters per cell; 8000 bytes).
- Escape a quote by doubling it (`'it''s'`); a backslash escape is refused because MySQL and SQLite read it differently.
- `tenant` is the fqdn of a tenant; the database is found in the central one. A central table is read by calling without `tenant`.

### `page(action, args?)`

Run `page(help)` first: it is an index of five topics; `page(help, {topic})` gives the arguments of `screen`, `network`, `audit` or `proof`, and `save` gives the list of cases to try on a form that saves. The order of a session:

1. `page(load)` and run the snippet. Run it again after every navigation, reload or `/mcp`: the helper is lost and the port changes.
2. `state` to see the screen (a first line says when it looks like a 404, and whether the address or the server is the problem; the URL shows the names of its query parameters, never the values), then `fill`, `click` or `press`. `click` and `press` report the requests (method, path, status), new alerts, field errors and console errors, or `No effect seen`; if a request had not answered after about 2.5 s they say `Still pending` and the effect may be incomplete (look at `payloads` later). `payloads` has a `Problems:` line, right after its `mark N` and count lines, when any captured request (with `after`, any request after the mark) was a 4xx, a 5xx or had no answer.
3. `payloads` for the requests and their answers; `simulate` to force an HTTP error on the next requests to a URL. Each `payloads` answer (but `index`) starts with `mark N`, N the number of the last request captured. Numbers keep growing when the oldest requests are dropped (50 are kept). To read what a click made with the browser's own tool did: `payloads` (note N), the click, then `payloads {after: N}`, which shows only the requests after #N and, with `WEBSCOPE_LOG`, the error lines the log wrote since mark N was first given (`no log mark N` when that mark was never given; `the log is shorter than at mark N` when it was rotated or cut). When requests after the mark were already dropped from the 50 kept, it names them (`requests #A to #B were dropped`). A request still in flight when the mark was given is counted as after it.
4. To compare an old screen and a new one: `shape {name, selector?}` on each (`selector` limits it to a part of the screen), then `parity {a, b}` for what only one side has. To compare what an action sends and receives: do the same action on both and `parity {req_a, req_b, map?}` (field names only, a GET's query names included, never values). `WEBSCOPE_APP_URL` may hold both origins, separated by commas.
5. `fill` warns when a name fits several fields (a list filter and a form field with the same label); name one by its id.
   `audit` also reports `clipped` (a control cut off by an ancestor with `overflow: hidden` or `clip`: nobody can reach it; `auto` and `scroll` containers are reachable and are not reported) and `overflow` (a `hidden`/`clip` box whose content is wider than the box, a same-origin iframe whose document is wider than its frame, a page wider than the window). Left out on purpose: `aria-hidden` and `inert` parts, `text-overflow: ellipsis`, boxes closed to zero size and content moved by a transform (carousels).
   `frame {width}` runs `audit` (or `state`, with `run`) inside a same-origin frame of that width (200 to 2000 px) with the current address, to see a screen as a phone does; it fails with `Next:` when the app refuses to be framed.
6. To prove a download: `download {arm:true}`, the real click in the page, then `download {wait:true}`. It gives the file's name, size, type by bytes and, for an xlsx, header names and row count (no values) and, for a PDF, the pages, whether it has text and its title (`title not read` or `pages: not read` when they sit in a stream webscope cannot decode); no file in time is a failure. An export counts as downloaded only if this finds the file. `download {report:true}` lists the files the session saw appear, to say in the report what was left in the downloads folder; `code(leftovers {table, column, prefix?})` counts the rows a test left in a table whose column starts with the prefix (`ZZ_` by default; `prefix: "ZZ"` also finds `ZZ` followed by anything). Both only list: deleting is the user's.

7. To build the final report: `verify {claim, evidence}` for each thing it will say, with `evidence` as `capture METHOD address`, `check METHOD address` (the last `check` of that request) or `download`; then `verify {report:true}` and write the report from that table. The server gives the state (OBSERVADO, INFERIDO if an interceptor was seen, NO VERIFICADO without a reference it can find).

`paste {field|ref?, html?, as?}` pastes over the content of a rich-text editor and says what it dropped: `check` cannot see it, because the page sends the content already without it. Use it on each editor of a migrated screen; it saves nothing, and reloading the page discards it.

`upload` also runs as a step of `batch` (fill, upload, click in one call). When the helper cannot load, the answer says why: the page's Content-Security-Policy (with its directive; `page(load)` would fail the same way) or no answer from the listener (the port changes after a restart).

Not covered: `v-combobox`, date pickers, menus of other libraries than Vuetify, select2 and chosen, pages whose Content-Security-Policy blocks the helper. If the screen shows the login, stop and ask the user for the session; never type credentials. Use one Chrome agent at a time.

`click {…, times: 2}` tries a double click: with `simulate {match, status: 500, times: 2, delay: 800}` before it, nothing is saved. `payloads` also names requests that were repeated within a second and those of 2 s or more.

### `check(sent, table, where, map, after?, at?, tenant?)`

- `sent` is a request `page` captured (`POST /api/quotes`); `where` picks one row; `map` says which column holds each sent field.
- Without `map` (and with `sent` and `table`) nothing is compared: the answer lists the sent fields and the columns and proposes a map, from the names both sides share and, on Laravel, from the Resources and the saving code the route's controller reaches. Look at it, then call again with it.
- `after` and `at` add what the screen read back (a later `GET` and the path of the object in its answer).
- The answer is counts plus one line per field that differs. `empty~`, `unread~` and `space~` are equivalent or unknown, not equal and not different.
- A sent body cut when captured is refused. A read (`after`) cut when captured is not compared: the answer says `read NOT VERIFIED` and compares sent against stored only.

### `code(action, args?)`

| Action | Answers | Stack |
|---|---|---|
| `doctor` | The setup in one call: each `WEBSCOPE_` variable (set, and what it points at), the database with `SELECT 1`, whether something listens at the address of the app, the folders, the tenants it knows, and one `Next:` listing what to fix; never a password | Any |
| `fields {table, tenant?}` | Per column: type, null, default, rows with a value, PHP files that read and write it | Any database; PHP files for the usage counts |
| `consumers {table, column}` or `{column_only}` | Each read and write of a column, `file:line` | PHP backend |
| `map {module, walkthrough?}` | Routes, HTTP calls, composables, stores; with `walkthrough`, what can be clicked | Any stack with an exact adapter ([list](reference.md#environment-variables)); `walkthrough`, Vue modules (`src/modules`) |
| `map_back {query}` | Endpoint, controller, service and table for a front module or API address | Any stack with an exact adapter ([list](reference.md#environment-variables)); the service, Laravel only |
| `contract {endpoint}` | For `METHOD /path`: what each front call to it sends (`axios`, `fetch`, `ky`, `$fetch`, `HttpClient`; object literal or TypeScript type, in snake_case when the front uses `axios-case-converter`) against the validation rules of the method (in Laravel, its FormRequest or an inline `validate`): sent but not in the rules, required but not sent, near names, required but optional in the front type; `incomplete` names what could not be read. With `WEBSCOPE_DB_URL` on MySQL, `limits` lists the text rules that let through more than their column holds (`table`, `tenant` and `map` are optional); without a database the rest is the same | Any backend and front with an exact adapter ([list](reference.md#environment-variables)); `limits`, Laravel |
| `flows {module}` | Screens with their actions, then endpoints, controllers and tables: evidence for user stories | The same (`map` and `map_back` joined); the actions of a screen, Vue modules |
| `cases {module}` | The test cases of the module as a table (happy path, permission, required field, status, HTTP error of a write and of a load, empty list), each with what runs it; it runs nothing | The same (built on `flows`); outside Vue modules, fewer cases |
| `access {module?}` | The login and the permission each endpoint asks for in the code, with the ones where none was seen apart; with no module, one line of counts per module. It reads code and sends nothing | Laravel (the front part, Vue) |
| `legacy {path, module?}` | The PHP endpoints of a legacy folder with their callers and the tables their SQL writes and reads; with `module`, the tables against the new module's, the operations (insert, update, delete) and outputs (excel, pdf, upload) not seen in it, and the columns the legacy writes that the backend never names (inline `INSERT` and `UPDATE … SET` only); the last line says what it did not compare | Legacy PHP with SQL in the file and jQuery calls (`WEBSCOPE_LEGACY`) |
| `rows {table, a, b, children?, tenant?}` | How two rows of one table differ, column by column, without a value (`a filled, b empty`, `case only`, `same number, other text`), and how many rows of other tables point at each and whether they are the same rows | Any database |
| `leftovers {table, column, prefix?, tenant?}` | How many rows of a table have a column that starts with the test prefix (`ZZ_` by default): what a test left behind, a count and no values | Any database |
| `help {topic?}` | The list of actions and what each is for; `topic: "migration"` gives the steps of a migration with the tool of each | None |
| `snap {name, sql, key?, tenant?}` / `snap_diff {name}` | What a query returned, then only what changed | Any database; snapshots live in memory |

`code` reads at most 20000 `.php` files of 2 MB each and stops there without saying so.

## Recommended flow

To test a screen and know what it really wrote:

1. `code(fields)` and `query` to learn the table and its current counts.
2. `code(map)` or `code(map_back)` to learn which endpoints and tables the screen touches; `code(contract)` on each write endpoint to see, before clicking, which fields the screen sends that the backend drops or which required ones it misses.
3. `code(snap)` the table before the action.
4. `page`: `load`, `state`, `fill`, `click`.
5. `check` the saved row against what was sent and read back.
6. `code(snap_diff)` to see every row the action wrote, child rows included.
7. Clean up through the screen, never through the database.

To migrate a module from a legacy system and keep what it did:

1. `code(flows {module})`, then write the user stories from it and have a person confirm them.
2. `code(legacy {path, module})`: the legacy endpoints, who calls them, and the tables on one side only. A table only the legacy has and the backend names elsewhere is not a gap; one no backend file names is a question.
3. Open the old and the new screen (two tabs): `page(shape)` on the part to compare on each, `page(parity {a, b})`; then the same action on both and `page(parity {req_a, req_b, map})`.
4. `code(cases {module})`: what to test; run the ones you choose with `page`, on `ZZ_` rows, with `snap` before and `snap_diff` after, and `check` the saved row. Compare the row each system wrote with `rows {table, a, b, children}`: `a` and `b` pick each row, `children` is `{child table: column}`.
5. A confirmed difference becomes a unit test in the layer that owns the rule; `code(help {topic: "migration"})` has the whole chain.

[module-testing.md](module-testing.md) is the full procedure for a module; [patterns.md](patterns.md) lists what has been found.

## Reporting a test

webscope tells you what it can check; it does not decide for you and never blocks an action. The report is yours, so keep it honest:

- Split the report into VERIFIED (a real action, its effect observed) and NOT VERIFIED.
- If you replaced the user's action with a JavaScript interceptor (a patched `fetch`, `XMLHttpRequest` or anchor click), say so on the first line of the report. A result seen through an interceptor shows what the page would do, not what a user's click did.
- A download counts only if the file is in the downloads folder. An HTTP answer or the bytes of a file you built yourself do not prove it.
- An HTTP status 0, a 5xx or a network error is a backend failure until shown otherwise: read the backend log before reporting the screen as broken or fine.
- A feature is not finished until it is tested, and the next one does not start before.

What webscope already marks: when `fetch`, `XMLHttpRequest.send` or the anchor `click` are replaced after `page(load)`, the answers of `page` start with `Interceptor: …` (it is a label; nothing is refused). `page(download)` counts a download only when the file is in the downloads folder, and `page(verify)` gives each claim of the report its evidence state. The other rules above are practice, not something the server checks.

## Setup

Set the variables once, as in [reference.md](reference.md#environment-variables): `WEBSCOPE_DB_URL` (required), `WEBSCOPE_APP_URL` (`page`, exact origin of the tab; several origins separated by commas when the old and the new app answer on different addresses), `WEBSCOPE_BACKEND` and `WEBSCOPE_FRONT` (`code`), `WEBSCOPE_LEGACY` (`code legacy`, the folder of the legacy PHP), `WEBSCOPE_TENANT_QUERY` (a tenant lookup other than Hyn Tenancy's), `WEBSCOPE_DOWNLOADS` (where Chrome saves files, for `page download`), `WEBSCOPE_LOG` (the backend log: `click`, `press` and `payloads` add the error lines written since the click or key began, when a request ends with status 0 or 5xx). A missing variable fails with `<NAME> is not set` and does not guess; `fields` without `WEBSCOPE_BACKEND` still answers, but without readers and writers.

## Measuring a session

Set `WEBSCOPE_ACTIONLOG` to a file: each call adds `webscope: call <tool> <action> ok|failed <n>ms bytes=<n>`, and a failed one ends with `err=<slug>` (`db_env`, `db_conn`, `db_perm`, `tenant_missing`, `body_cut`, `bad_action`, `upload_path`, `env` or `other`). It never holds an argument, a value or the text of an answer.
`python3 -I scripts/score.py <log>` prints the success rate, the failures by cause, the share that a setup or a wrong call causes, the average size of an ok answer and the calls to `help`. A helper that cannot load fails in the browser, so the log does not show it.
