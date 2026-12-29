# Changelog

One entry per version, newest first. Tool names are `query`, `page`, `check` and `code`. Each change says what it is, what was seen that made it necessary, how it was checked and what was not checked. A change in what a tool prints is listed as a change, because a client may read it.

## 0.7.81 — 2026-12-29

**`page state` describes the dialog on top, `page find` reads plain text too, and `code doctor` says when the app does not answer.**

- **What made it necessary.** Testing the saves of a real Vuetify screen: with the question «lower the sequence?» open over a form, `state` described the form and never named the question; `find` answered `No field, button or text matches` for the empty message of a table that was on the screen; and `doctor` said `Ready: nothing to fix` with the app off.
- **Dialogs (`internal/page/page.js`).** The first dialog of the page was taken as the open one. Now the browser is asked which is drawn on top where two of them cross. `state` gives it first, then up to two more as `Dialog behind it`, `Dialog beside it` or `Dialog that is closing`, and lists its buttons and fields first; `fill` takes a name that two dialogs share from the one on top, with the same warning. The `Form:` line of `fill` speaks of the dialog that holds the filled field, and what a click says about a repeated question looks at the dialog of the button: answering no to a question over a form was told as `one with the same question is open again`. A native `<dialog>` now counts as a dialog in every place.
- **`find`.** When no field, button, heading, alert, error or column matches, it gives the visible texts that do, as `[plain text] …`, once each and cut around the match. With any other match the answer is the same as before, so a plain text that also matches is not listed then. 20,000 cells that match take 18 ms.
- **`doctor`.** It opens a connection to each address of `WEBSCOPE_APP_URL` (1.5 s for all, nothing is sent). With none answering the line is `no answer` and it ends asking to start the app; with some, it stays `ok` and names the silent ones. `http://localhost:*`, which `page` accepts, was `FAIL` and is now `ok`.
- **What a client may notice.** The texts above. `tools/list` is unchanged.
- **Limits.** A dialog inside another counts as part of it. Dialogs that do not cross keep the order of the page. `click {text}` still refuses a text that two dialogs share. `doctor` looks from where webscope runs, which may not be where the browser is, uses no proxy, and takes a local proxy that listens in front of an app that is off as an answer. `find` also gives a text with opacity 0, which a tab in the background may keep while it is being shown.
- **Checked:** new tests, failing before, in a real Chrome for `page`, with healthy cases: one dialog, two side by side, one that is closing, a notice over both, a chat over a corner of the form, a hidden text, a 500, one address of two. A blind review by another model before publishing found the time of `find` on a long page (9.4 s), a dialog whose root lets the mouse through, and the order of `fill`; all three have a test.

## 0.7.80 — 2026-12-29

**`page(help, {topic: "save"})` gives the list of cases to try on a form that saves.**

- **What made it necessary.** Agents testing the saves of a real screen with errors put there on purpose did not misread what they saw: they left cases out. The most forgotten were the longest text, a second row that shares a value, child rows and deleting a row whose name begins like another's.
- **Now (`internal/page/save-cases.md`).** One list for create, edit, delete and the form opened after a save, what to compare after each case, and a last line for what was not tried. It is text: it runs nothing and labels nothing. The index of `page(help)` names it in one more line.
- **Measured.** One screen, 10 injected errors, the same model and brief, two runs each: 6 and 7 found without the list, 8 and 9 with it, no false alarm in any, with about the same tokens (105,617 against 109,080 on average).
- **Limits.** One screen and two runs a side, and the list and the errors have the same author. The list was corrected after that measurement, and three cases were added after a second screen: each option of a status on create, two fields that must agree, and answering no to a question. The list as it is now was not measured.
- **Tried and left out.** An action that ran the cases by itself found 10 of 10 on that screen but spent 134,965 tokens, and 5 of 8 on a screen with errors from another author. It is not in this version.
- **What a client may notice.** One more line in `page(help)` and one more topic. `tools/list` is unchanged.
- **Checked:** a new test, failing before; the index stays within its 10 lines and 1500 bytes.

## 0.7.79 — 2026-12-29

**`code cases` asks what the screen shows when a load fails, not only when a write does.**

- **What made it necessary.** On a real migrated screen the list answered 500, the table said there was no data and no message appeared. `cases` had `http error` rows for PUT, DELETE and POST; its two GET had only `empty`, so the list of cases did not lead to it.
- **Now (`internal/code/cases.go`).** Each GET without an id has `http error` next to `empty`. A GET of one record (`quotes/{}`) has it only when a call of the front to it was seen, since `apiResource` declares it even if no screen uses it. The `simulate` it gives names `method: "GET"`, so a write to the same address does not take it.
- **`Verify`.** Says that a GET that fails shows an error and not only the empty message, that the empty case shows no error, and how to load again: a browser reload drops the `simulate`.
- **What a client may notice.** More rows in `cases`, so other `C` numbers; a very large module may reach the cut sooner, and says so. `tools/list` is unchanged.
- **Limits.** `match` is a part of the address: `quotes` also matches `quotes/lines`; `page payloads` names the request that got the 500.
- **Checked:** a new test, failing before, with a repeated endpoint and a record no screen opens; and the real module.

## 0.7.78 — 2026-12-29

**`code legacy` with `module` ends saying what it did not compare, and no longer says `all seen in new`.**

- **What made it necessary.** On a real migrated screen the section `operations` answered `all seen in new`, while people reading both sides listed more than 20 differences: filters, order, rounding, required fields. The line is about the kinds of write only, and could be read as «no differences».
- **Operations (`internal/code/legacy_ops.go`).** `all seen in new: t (insert, update)` is now `kinds of write seen in new, not what they do: t (insert, update)`.
- **Last line.** `not compared: filters, what the list opens with, order, rounding, required fields and lengths, error messages. Next: read …`, with the folder of each side. It is there with gaps and without them; not when no comparison was made (no `module`, or none matches).
- **What a client may notice.** The two texts above. `tools/list` is unchanged.
- **Checked:** new tests, failing before, two of them cases that must not have the line; and the real screen that showed it.

## 0.7.77 — 2026-12-28

**`code fields` on PostgreSQL pairs the columns of a foreign key, and shows keys and relations to a user with `SELECT` only.**

- **What was wrong.** `information_schema` was joined by constraint name. A key of two columns gave four relations; two tables with a constraint of the same name, which PostgreSQL allows, gave each other's columns; and that catalog shows constraints only to the owner of a table, so the read-only user webscope asks for saw no key and no relation at all.
- **Now (`internal/code/fields_meta.go`).** Keys and relations are read from `pg_catalog`, paired by position. A table of another schema is written `schema.table`, and the copies of a key that a partitioned table keeps in its partitions are not repeated.
- **Indexes.** The ones that are not unique are listed too, `INDEX(…)`, with expressions such as `lower(country)`; an index with a `WHERE` says `partial`.
- **What a client may notice.** Different `keys`, `fks` and `referenced by` lines on PostgreSQL only. `tools/list` is unchanged.
- **Limits.** PostgreSQL 11 or later; an older one shows none of the three lines. On SQL Server the relations were already paired by position, and indexes that are not unique are still not listed.
- **Checked:** a new test on a real PostgreSQL 16, failing before, as the owner and as a user with `SELECT` only; the PostgreSQL job of the CI now runs it. Not checked: a production database.

## 0.7.76 — 2026-12-28

**`page audit` measures the contrast of translucent text, says what it could not measure and, with `wcag`, lists the text under the AA minimum.**

- **Contrast (`internal/page/page.js`).** Text with a translucent color, under a parent with opacity or in `oklch()` was skipped, and `No findings` did not say so. Layers and opacity are now composed as the browser does.
- **`not measured`.** A last line says how many texts lie over an image or gradient, and whether a limit was reached: contrast now reads 3000 texts instead of 400.
- **`wcag: true`.** Adds `under WCAG AA`: the text below 4.5:1, or 3:1 when large ([WCAG 2.2, 1.4.3](https://www.w3.org/TR/WCAG22/#contrast-minimum)), one line for each pair of colors. Without it only text under 2:1 is listed, as before.
- **`page parity` (`internal/page/parity.go`).** The kind of a field is compared by the same name as the rest: `Descripción` (textarea) against `DESCRIPCION` (text) was `no differences`.
- **What a client may notice.** `audit` may end with a `not measured` line and may list text it skipped before. `health` does not repeat that line when there is nothing else to say. `tools/list` is unchanged.
- **Checked:** new tests in a real Chrome, failing before, five of them healthy cases; and the login of a real Vuetify application: `No findings`, and with `wcag` one label at 2.8:1. Not checked: a screen behind a login.

## 0.7.75 — 2026-12-28

**`code rows` compares whole child rows and counts them all, `query` shows a `SHOW CREATE` whole, and a missing table is explained the same way in `code`.**

- **Child rows (`internal/code/rows.go`).** Columns were compared one by one, so `(A, 10), (B, 1)` against `(A, 1), (B, 10)` was `the same values in every column`. It now says how many rows have no equal on the other side. With more than 200 on both sides the counts were both 201 and looked equal: they are now the real counts, and the answer says the values were not compared.
- **`SHOW CREATE` (`internal/db/query.go`).** Its one cell was cut at 200 characters, before the third column of a real table; it is now shown up to 6000.
- **Missing table.** `code fields` answered `Next: code(help)`; it now names the nearest table and the ones with its prefix, as `query` does. A database with no tenants is no longer told to pass one.
- **What a client may notice.** The texts above. `tools/list` is unchanged.
- **Checked:** new tests, failing before; `SHOW CREATE` and `fields` on a real MySQL. Not checked: SQL Server.

## 0.7.74 — 2026-12-28

**`code legacy` says which operations and outputs of the old screen are not seen in the new module.**

- **What made it necessary.** On a real migration, a legacy screen adds, edits, deletes and exports one table; the first new version only edited it. `code legacy {path, module}` answered `-` in every group, the same answer it gave for the finished module.
- **Operations and outputs (`internal/code/legacy_ops.go`).** With `module`, a section `operations` gives for each shared table what the SQL of the legacy does (insert, update, delete) and what is not seen in the new one; and the same for excel or csv, pdf or print, and file upload. A folder that only lends a model is named apart: what its services write is not what the screens can do.
- **Callers.** An address such as `../server/save.php` is resolved from the file that names it. On a real quotes module the files with «no caller found» went from 14 to 5.
- **Tables and columns.** `other_db.table` is read as the table, not as the database; `INSERT INTO t SET a = 1` names its columns; a column under `$guarded` no longer counts as written.
- **What a client may notice.** A new section in the answer of `legacy` with `module`, and fewer files without a caller. `tools/list` is unchanged.
- **Limits.** The new side is read for the whole module, not table by table: a delete of another table counts as seen. It needs `app/Modules/`. «Not seen» is a question: a status change may replace a delete. An `INSERT … ON DUPLICATE KEY UPDATE` counts as an insert only.
- **Checked:** new tests, failing before. On the real migration: `not seen in new: insert, delete` and `excel or csv … not seen in new` for the first version, `all seen in new` for the finished one; and no gap reported on 6 other migrated modules. Not checked: a legacy that is not PHP.

## 0.7.73 — 2026-12-28

**`page paste` pastes into a rich-text editor and says what the editor dropped, which `check` cannot see.**

- **No 0.7.72.** The tag `v0.7.72` was published by mistake on the code of 0.7.71, without this change. Use 0.7.73.
- **What made it necessary.** On a real Vue application, an e-mail template with a design (13 backgrounds, 50 paddings) lost all of it on being edited in a Tiptap editor. The page sent it already stripped, so what was sent, stored and read back were equal and `check` found nothing.
- **`paste {field|ref?, html?, as?}` (`internal/page/page.js`).** Pastes `html`, or a sample e-mail layout, over the content of an editor and compares it with what the editor holds. `Lost:` lists tables, images, links and `{{variables}}` that are missing, and backgrounds, spacing, borders and text colors that went to zero; a look that only went down is under `Fewer`, because an editor may join elements. `as:"code"` pastes the source as plain text, as a person who copied the code does, and says when the code is left in sight.
- **What a client may notice.** A new snippet action, also a step of `batch`; `page(help)` names it in `screen`. `tools/list` is unchanged. It replaces the content of the editor on the screen and saves nothing itself; an application that saves by itself while one types would save it.
- **Limits.** An editor inside an iframe (TinyMCE, CKEditor 4) is not found. It reads what the editor shows, not the HTML the page sends later. The paste is a script event: when the editor leaves it to the browser, the content goes in by command and the answer says so.
- **Checked:** a new test in a real Chrome with 12 cases, among them editors that rewrite the markup and lose nothing, a sentence with `<`, and an article about HTML. On the same application, before its fix, it answered `Lost: backgrounds 2→0, spacing 2→0, borders 2→0, colors 1→0`, and for the code, `Shown as text`. Not checked: Quill, CKEditor 5, Lexical and Slate.

## 0.7.71 — 2026-12-28

**`code fields` and `code consumers` see the columns a long array writes, `code contract` reads a column with a default, and copies under `.claude` are not code.**

- **Writes shown as reads (`internal/code/writes.go`).** The key of an array counted as a write only within 3 lines of the call. On a real Laravel table, 12 columns that `create([...])` and `update([...])` save were reported with 0 writers. The array is now followed to the call that holds it, also through `array_filter`, `array_map`, `map`, `collect` or a variable of the same method.
- **What it does not follow.** An array that is the value of another key (a JSON column), one given to any other call, and one given to a service or repository (`(new ItemService)->create([...])`): its keys are request fields, not columns.
- **Columns with a default (`internal/code/contract_limits.go`).** `'notes' => $this->NOTAS ?? ''` in a Resource was not read, so `contract` named the field after `not columns` and did not compare its length. A fixed default is read; `?? $this->OTHER` is not.
- **Copies of the project (`internal/fsx/fsx.go`).** Previews and worktrees under `.claude` were counted as files of the backend. They are left out; a root that is itself inside `.claude` is read as before.
- **What a client may notice.** Fewer readers and more writers in `fields` and `consumers`; `contract` may compare more columns; the header of `consumers` says `next to or inside a write call`. `tools/list` is unchanged.
- **Limits.** Still an estimate by text. The 3-line rule is as before, so a short array given to a service can still read as a write. A service held in a variable whose name does not say so (`$details->create([...])`) counts as a write. PHP only.
- **Checked:** new tests, failing before, with the cases that must stay reads. On the same application, 55,056 array keys: 2232 writes before, 4100 after; for a random sample of 24 of the new ones, the call that opens the array was looked up, and no false write was found. Not checked: `contract limits` against a live MySQL.

## 0.7.70 — 2026-12-27

**`code contract` reads the body an endpoint really returns, `page audit` leaves out what is hidden, and `page payloads` hides credentials.**

- **False «not in response» (`internal/code/contract_response.go`).** The first `Resource` named anywhere in the method was taken for the whole answer. On a real Laravel and Vue application, 192 of 450 calls with a response type were reported with missing fields; at least 189 of those were wrong. Now each `return` of the method is read: `response([...])` and a plain array as well as `response()->json([...])`, a `Resource` inside an array as a value of it, and a `Resource` returned by itself with the `data` envelope Laravel adds (`links` and `meta` for a collection, and the keys of `additional()`).
- **What it leaves out.** Returns with a 4xx or 5xx status and those of closures. Several good returns are read together; when they are of different kinds, or one cannot be read, the answer is `incomplete`. A field the front declares optional is listed apart, `optional in front, not in response:`, and is not a mismatch.
- **Hidden text and loaders (`internal/page/page.js`).** Text with `visibility: hidden` was reported as `text overlap` or `low contrast` (Vuetify draws a floating label twice and hides one), and a hidden or zero-height progress bar as `stuck loader`.
- **Credentials (`internal/page/secrets.go`).** `payloads` and the failed requests of `health` print `<hidden>` for fields named like a token, password, secret, API key or authorization, in JSON, forms and addresses, and for JWT and `Bearer` values anywhere. Empty values, nulls and numbers are shown. The capture keeps the value, so `check` compares as before.
- **What a client may notice.** `contract` may say `envelope matches front (…)` and `optional in front, not in response: …`; `payloads` shows `<hidden>`. `tools/list` is unchanged.
- **Limits.** The fields inside `data` are not compared. `JsonResource::withoutWrapping()` is not read. A credential under another name (a hash, a one-time code) is shown, and `check` prints the values that differ, credentials included. A call with a nested generic (`get<ApiResponse<Order>>`) is still not found by `contract`.
- **Checked:** new tests, failing before; `go vet ./...` and the whole suite with `-race`. On the same application: 450 calls, none reported with a required field missing, and the envelopes of 6 lists compared with what the API answered. Not checked: an application that turns the envelope off.

## 0.7.69 — 2026-12-27

**`code contract` compares the return path on Laravel: backend response keys (`Resource` or `response()->json([...])`) against the frontend's TypeScript response type.**

- **Backend response reader (`internal/code/contract_response.go`).** Reads Laravel API Resources (`new XxxResource`, `::make`, `::collection` → `toArray()` literal keys) and direct `response()->json([...])` arrays. Dynamic returns (`response()->json($model)`, `array_merge`, `parent::toArray`, `->toArray()`, spread `...`) are marked `incomplete` so no missing fields are ever invented.
- **Frontend response generic reader (`internal/code/contract_response.go`).** Reads TypeScript response generics on `GET`/`POST`/`PUT`/`PATCH`/`DELETE` calls (`axios.get<Order>`, `http.get<Order[]>`, `$fetch<ApiResponse<Order>>`, etc.), unwrapping common wrappers (`Promise`, `AxiosResponse`, `ApiResponse`, `Array`, `[]`) and applying `axios-case-converter` snake_case normalization when present. Dynamic front types (`any`, `unknown`, `Record<...>`) are marked `incomplete`.
- **Output (`internal/code/contract.go`).** Only shown when at least one front call declares a response generic (preserving existing output for untyped calls). Lists `expected by front, not in response:`, `near names:` (possible typos or case mismatches), `response matches front` when clean, and `incomplete:` when either side is dynamic.
- **What a client may notice.** `code contract` on Laravel endpoints called with TypeScript response generics appends a `response …` block. `tools/list` is unchanged (2132 bytes).
- **Checked:** new unit tests in `internal/code/contract_response_test.go` (Resource mismatch + near names, collection clean match, POST `response()->json([...])`, dynamic model return, `array_merge`/`parent::toArray` Resource, and `<any>` front type), `go vet ./...` and the full `-race` test suite. Not checked: live real-world Laravel + Vue projects beyond the test fixtures; non-Laravel backends.

## 0.7.68 — 2026-12-27

**`code fields` reports primary keys, unique/regular indexes and foreign keys (outgoing and child tables), and `code contract limits` now supports PostgreSQL and SQL Server.**

- **Structural metadata in `code fields` (`internal/code/fields_meta.go`, `internal/code/code.go`).** Appends up to three read-only lines (`keys:`, `fks:`, `referenced by:`) after the column table when present and within the 8000-byte answer cap, across SQLite, MySQL, PostgreSQL and SQL Server. Never reads or exposes row values; catalog queries that fail under restricted permissions are skipped cleanly.
- **PostgreSQL and SQL Server column lengths (`internal/db/dialect.go`, `internal/code/contract_limits.go`).** `Dialect.Fields` now returns `data_type(character_maximum_length)` when `character_maximum_length > 0` (leaving `text` and `nvarchar(max)` unsized), and `code contract` compares `max:`/`size:` validation rules against those column lengths on PostgreSQL and SQL Server as well as MySQL.
- **What a client may notice.** `code fields` may append `keys:`, `fks:` and `referenced by:` lines; `code contract` on PostgreSQL and SQL Server now compares column length limits instead of saying «only on MySQL». `tools/list` is unchanged (2132 bytes).
- **Checked:** new tests in `internal/code/fields_meta_test.go` (PK, UNIQUE, INDEX, outgoing FK, incoming child FK, zero secret row values leaked, PG/MSSQL `Fields` SQL and `limitGaps`), `internal/db`, `internal/code` and root conformance tests with `-race`. Not checked: live PostgreSQL or SQL Server instances on this machine (covered in CI).

## 0.7.67 — 2026-12-27

**`page audit` detects broken images, empty SVGs, stuck loaders, unreadable contrast and overlapping text, and `page health` summarizes console, network, backend log and audit in one call.**

- **Visual checks in `page audit` (`internal/page/page.js`).** Adds five objective text-only checks without screenshots: `broken img` (visible `<img>` with `naturalWidth === 0`), `empty svg` (visible `<svg>` ≥ 8×8 px with no shape/use/text children), `stuck loader` (visible spinner/skeleton/progressbar with 0 pending requests, skipping completed determinate progressbars), `low contrast` (WCAG luminance ratio `< 2.0:1` on visible leaf text over a solid opaque background, skipping disabled controls and gradient/image backgrounds), and `text overlap` (non-nested visible text blocks overlapping by > 25% of the smaller box).
- **One-call triage (`page health`, `internal/page/page.js`, `internal/page/page.go`).** New snippet action `health {selector?}` (also usable in `batch`) combines `console.error`/uncaught exceptions, failed (4xx/5xx/status 0), repeated or slow requests, backend log error lines (`WEBSCOPE_LOG`, when a 5xx or status 0 occurred), and `audit` findings into one short answer. Answers `Healthy: …` when clean.
- **What a client may notice.** `page audit` may report the five new categories and has a slightly longer `No findings:` line; `page(help, {topic: "audit"})` documents them and `health`. `tools/list` is unchanged (2132 bytes).
- **Checked:** new Chrome tests in `internal/page/audit_visual_health_test.go` covering all 5 visual defects, their healthy counterparts (0 false positives), and clean vs broken `health` (with `WEBSCOPE_LOG`), failing before and passing after; `go vet ./...` and the full `-race` test suite. Not checked: real production screens with custom CSS loaders or dark-mode themes.

## 0.7.66 — 2026-12-27

**`code(help)` adds goal-based playbooks (`debug`, `audit`, `db`, `security`), `page(help)` covers non-extension browser runners, and empty `page payloads` gives a `Next:` hint.**

- **Goal playbooks (`internal/code/help.go`).** `code(help)` only had the `migration` topic, so agents had to guess the tool order for other tasks. It now accepts `debug` (500s and fields that do not save), `audit` (screen checks before a PR), `db` (inspecting an unknown table without customer row values) and `security` (auth and permissions). `tools/list` is unchanged (2132 bytes).
- **Browser-agnostic `page(help)` (`internal/page/page.go`).** The index now states that snippets run in Claude in Chrome's `javascript_tool` or any browser JS runner using `await:false`, keeping the index under 10 lines and 1500 bytes.
- **Empty `page payloads` (`internal/page/page.go`).** When 0 requests were captured and none were refused for a mismatched origin, `payloads` now appends `Next: run page(load) in the app tab, interact with the screen, or check WEBSCOPE_APP_URL with code(doctor).`
- **What a client may notice.** `code(help)` lists the new topics; `page(help)` wording is updated; `page(payloads)` adds a `Next:` line when 0 requests are captured.
- **Checked:** new unit tests in `internal/code/help_test.go` and `internal/page/help_test.go` (failing before the change, passing after), `go vet ./...` and the full test suite with `-race`, including `tools/list` size and plugin version conformance. Not checked: live agent sessions using the new playbooks.

## 0.7.65 — 2026-12-23

**`page state` and `page open` tell a wrong address from an API that does not answer.**

- **What was wrong (`page.js`).** An app that cannot load its settings may draw its not-found page on every address. `state` saw that page and advised changing the address, which was right, while the API was down. `open` said «opened /crm/dashboard» with that page on the screen.
- **What it says now.** When a Vue Router route owns the address, the first line says so and that something else failed. When the last request to a server of the app got no answer or a 5xx, it names the request and the server. An address no route owns keeps the old advice, also with the API down. `open` says when it ends on that page.
- **What it leaves out.** A server that answered later, a request the app cancelled, a server of another site (a blocked tracker), and routes that prove nothing (one that takes anything, the not-found page's own).
- **What a client may notice.** The first line of `state` on such a page still starts with «Looks like a 404», with another ending. `open` may add a sentence after «opened …».
- **Limit.** Requests sent before the helper loaded are not seen: the first `state` says the address is right, and `open` then shows which request fails. Without a Vue Router the first `state` gives the old advice.
- **Checked:** 15 kinds of not-found page in real Chrome, 6 of them failing before, plus a normal screen with a dead API and `open` on both. On a real Laravel and Vue application, with its API down and with it up. The whole suite with `-race`. Not checked: a front in another framework.

## 0.7.64 — 2026-12-23

**The README says what works today and where it was checked, in both languages, and the server's instructions name `access`.**

- **README (`README.md`, `README.es.md`).** They said `map`, `contract`, `flows` and `cases` were tied to Laravel and Vue, though the code has read seven more backends and six more fronts for a while. A new table says what each part works with and whether that was seen on a real application or only on small test projects, with what is not built. There is a diagram of how the parts talk, and the steps for Orca's browser. The Spanish one also lacked `access`, PostgreSQL, SQL Server and tenants.
- **Instructions (`main.go`).** The text a client gets on connecting listed the actions of `code` without `access`.
- **Docs and plugin settings.** `docs/usage.md`, `docs/reference.md` and the folder settings of the plugin name the same stacks.
- **What a client may notice.** The longer instructions. No tool answers differently.
- **Checked:** `map`, `map_back`, `contract`, `flows` and `cases` run on ten minimal projects, one for each backend and front of the table except standard Laravel and templates, which the test suite covers. That showed that the buttons and permissions of a screen are read only from Vue modules, and the README says so. Both diagrams drawn. Not checked: the Orca steps on a real application.

## 0.7.63 — 2026-12-23

**`code contract` finds the calls of every front, not only those in `.ts` and `.vue` files.**

- **What was wrong (`contract.go`).** On a front that is not made of Vue modules, `contract` looked for calls with the reader of Vue modules, which opens only `.ts` and `.vue`. The same `axios.post` gave the right differences in a `.ts` and «no call to this endpoint» in a `.tsx`, `.jsx` or `.js`: a React or Next project looked as if it called nothing. Now each front is read by its own adapter, the one `map` and `map_back` already used.
- **More ways to send (`contract_front.go`).** The fields are also read from `fetch`, `$fetch` and `useFetch` (`body`, with or without `JSON.stringify`), `ky` (`json`) and a client with a name of the project's own (`axios.create`, Angular's `HttpClient`). A type declared in a `.tsx` is found. Options that arrive in a spread or a variable go to `incomplete`.
- **What is left out.** Tests, stories and mocks (`http.post('/api/x', handler)` is how a mock server is written), and a call on a line that is only a comment. An apostrophe in the text of a screen (`Don't`) no longer hides the code after it.
- **What a client may notice.** «no call to this endpoint in WEBSCOPE_FRONT» now ends with which files were read. Fronts other than Vue modules get answers where they had none.
- **Checked:** 13 fronts and ways to call, all failing before, 8 healthy or unreadable cases that must not raise a difference, and a field that is itself named `json`. With the built binary on minimal projects: React against Express, Nest, Django, FastAPI, ASP.NET and Spring, and Express against standard Vue, Next, Nuxt and Angular, each naming the two planted mistakes. On a real Laravel and Vue project, 80 endpoints answered before and after: the only change is the new ending of the «no call» line. The whole suite with `-race`. Not checked: a real React, Next, Nuxt or Angular application.

## 0.7.62 — 2026-12-23

**`code access {module}` says which login and which permission each Laravel endpoint asks for, and lists apart the ones where none was seen.**

- **Who may call it (`access.go`, `access_read.go`).** A screen that hides a button does not protect the endpoint behind it, and seeing that took opening the provider, the route file, the controller and its service for each route. `access` follows that chain and puts each endpoint in one of five groups, writes first. With no module it gives one line of counts per module.
- **It does not accuse.** The words are «not seen», never «open». A middleware written as a closure or held in a variable, or a route file whose loader was not found, goes to «not read whole» with the part named. A 403 with no permission question near goes apart, since it may be a rule of the business. With no login, the line says what else can refuse (a token, a signature).
- **The front.** A module that hides something with `can(…)` and calls a write with no permission seen is named. Which button calls which endpoint is not read.
- **What a client may notice.** A new action and its line in `help`; the description of `code` names it. The other actions answer as before.
- **Checked:** a table of 44 forms, healthy ones included (for another method, in a comment, a group that closed before, `authorize()` that returns true, a permission two calls away). On a real backend, 1102 routes in about 2 s, and 21 of them, picked at random, read by hand: that showed a middleware that looks at the user counted as login only, and a password comparison called a signature; both are fixed. Not checked: against `artisan route:list`, since the PHP of the machine is older than that project asks for; a call with a user who lacks the permission; a standard Laravel beyond the tests.

## 0.7.61 — 2026-12-23

**`page payloads` names repeated and slow requests, and `click {times: 2}` tries a double click.**

- **Repeated and slow (`repeats.go`).** `payloads` had the time of each request but nobody added them up. Now up to three lines come before the list: the same address and body within one second (three reads, or two writes), the same address with another id within one second (five or more, which is often one request per row), and requests of 2 s or more. Addresses are shown without their query string.
- **What is not named.** A request on a timer, two equal reads, the pages of a list (`?page=`), a body the helper cannot read (`FormData`) and four widgets with an id each. The limits (1 s, 3, 5, 2 s) were chosen, not measured on a real project.
- **A double click (`page.js`).** `click {…, times: 2}` clicks again about 120 ms later unless the app stopped it, and says which: the button was disabled, gone or covered. A write that went twice is named, with whether its body was the same.
- **`simulate {delay}`.** A simulated answer came at once, so a button that locks while it waits was free again before the second click. With `delay` (10 s at most) the double click can be tried with nothing saved: `simulate {match, status: 500, times: 2, delay: 800}`.
- **What a client may notice.** The new lines of `payloads`. Without `times` or `delay`, `click` and `simulate` answer as before.
- **Checked:** a table of 4 repeats or slow requests and 9 healthy cases; in Chrome, 7 buttons (unprotected, `FormData`, disables itself, removes itself, covers itself, a guard in its handler, only reads) and the simulated double click, where no request reached the app; the delay measured at the listener. The whole suite with `-race`. Not checked: a real project's screen.

## 0.7.60 — 2026-12-23

**`check` without a `map` proposes one, read from the names and from the backend's code.**

- **A proposed map (`check.go`, `columns.go`).** `map` had to be written by hand for every save, field by field, though the project's code already says it. `check {sent, table}` listed the names of both sides; now it also gives `Proposed map: {…}`, ready to be looked at and passed back. A pair comes from a name both sides share in any letter case or, on Laravel, from the files the route's controller reaches through its `use` lines: a Resource (`'notes' => $this->OBS`) and the code that saves (`'OBS' => $data['notes']`, `$request->notes`, `$row->OBS = …`).
- **Nothing is guessed.** A field with two candidate columns goes under `Not certain`, with both, and stays out of the map; one with none goes under `No column found for`. Nothing is compared until the call carries a `map`.
- **What a client may notice.** The answer of `check` without `map` is longer; its earlier text is the same. With a `map` nothing changes.
- **Checked:** table tests of the proposal (from code, two columns, code against name, no code) and of the reader (Resource, array, request, assignment, a comment, `$this`, a file the controller does not reach). On a real Laravel project, with the real names of the quotes table: 17 of 17 sent fields paired, each one read in its code, where the names alone gave 1; about 50 ms per endpoint. The whole suite with `-race`. `tools/list` is still 2132 bytes. Not checked: a `check` run from a real screen with the proposed map; a standard Laravel project beyond the fixture. Other backends get only the shared names.

## 0.7.59 — 2026-12-23

**`page click` says when another element covers the control, and `await: false` makes a snippet that other browser tools can run.**

- **A covered control (`page.js`).** Seen on a real project: a floating button sat over Save. `click` clicks by script, so Save worked and the answer was only `clicked <button#g> "Save"`, while a person's click opened the other button. Now the answer adds `(covered by <button#x> "…": a mouse click at its centre lands there, not on it)`. The click is made all the same. It uses the check that `audit` already had (`covered`), and also counts an open dialog over a button of the page, which `audit` leaves out.
- **What is not called covered.** Its own icon, label or wrapper; a layer the mouse goes through; a disabled button; a control out of view (it does not scroll to look); a layer that is closing. The last one came from the live test: in a tab whose animations are frozen, a closed Vuetify dialog stays drawn, and the first version reported it.
- **A snippet with no leading `await` (`page.go`).** A browser embedded in an editor evaluates the snippet as a classic script and answered `ReferenceError: await is not defined`. `await: false` in the `args` of any action that returns a snippet leaves the `await` out. Without it nothing changes: `javascript_tool` needs it.
- **What a client may notice.** The first line of `click` may carry the new note. An argument `await` that is true or false is no longer passed to the action; a field of that name goes inside `fields`.
- **Checked:** Chrome tests that failed before: 4 covered controls and 13 healthy ones, and the snippet run as a classic script (`click`, `batch`, `fill`); the whole suite with `-race`. In the embedded browser, on a test page with Vuetify 3.7.6: the covered button is reported, and 19 clicks on buttons, tabs, fields, a menu and a dialog gave the note once, with the dialog open. `tools/list` is still 2132 bytes. Not checked: a control covered only on one side of its centre, which is not reported; the new note on a real project's screen; an answer cut at 1000 characters, which is the limit of `javascript_tool`, is cut for the other tools too (`page(result)` gives it whole).

## 0.7.58 — 2026-12-22

**The server is built with Go 1.27.5, which fixes five known vulnerabilities of the standard library.**

- **Go 1.27.5 (`go.mod`).** `govulncheck` found five vulnerabilities of Go 1.27.3 that the code reaches: GO-2026-7052, GO-2026-7051, GO-2026-7049 and GO-2026-6859 in `net/http`, and GO-2026-7038 in `encoding/json`. Building the server now needs Go 1.27.5 or newer; a Go with the default `GOTOOLCHAIN` downloads it by itself.
- **The wait after a click (`page.js`).** A static analyzer took the loop that waits for pending requests for an endless one, since the counter changes in the request callbacks. The loop is written another way and waits the same: up to 30 turns of 70 ms.
- **Checked:** `govulncheck` goes from 5 to 0 vulnerabilities reached; ESLint's `no-unmodified-loop-condition`, the rule behind the warning, failed before and passes now; the whole suite with `-race`.

## 0.7.57 — 2026-12-22

**`page fill` leaves no select2 menu open, and `click` no longer says that a button that disabled itself ignored the click.**

- **select2 on a page that opens it on focus (`page.js`).** Seen on a real project's screen: after `fill` of a select2 with local data the answer was `ok` and the value was right, but its menu stayed open over the form. That page opens every single select2 when it gets the focus (a common jQuery snippet, so that Tab opens it), and `fill` focused the hidden `<select>`. Now `fill` does not focus a select2's `<select>`, which a user never focuses either.
- **A button that disables itself (`page.js`).** On the same screen an Edit button unlocks the form and disables itself; `click` answered `it is disabled: the app ignores a click on it`, though the form was unlocked, because it looked after the click. Now it looks before.
- **What a client may notice.** That note appears only for a button that was disabled before the click. A select2 with local data no longer receives `focus` and `blur` on its `<select>` when it is filled.
- **Checked:** two Chrome tests that failed before: a page that opens its select2 on focus, with select2 4.0.3 and 4.1.0-rc.0 (4.0.0 did not fail), and a button that disables itself, clicked twice; the whole suite with `-race`. On the real screen (select2 4.1.0-rc.0), nothing saved: two remote menus and a local one filled with none left open, and both answers of the button. chosen 1.8.2 was tried there with 0.7.56, single and multiple, only on two fields added to the page by JavaScript. Not checked: chosen on a project's own screen. `tools/list` is still 2132 bytes.

## 0.7.56 — 2026-12-21

**`page` reads and fills select2 and chosen menus, the ones a Bootstrap 3 page with jQuery uses.**

- **select2 with remote data (`page.js`).** Its options exist only while the menu is open, so `options` gave only the placeholder and `fill` answered `no option`. Now both open the menu, type in its search box, wait for the server and read the rows; `fill` chooses the row as a click does (exact text, its first line, or the only row that contains it; two that fit are not guessed), and says so if the menu did not keep the choice.
- **chosen.** It hides its `<select>`, so `state`, `find` and `fill` did not see the field. Now it is listed by its label, and its box is redrawn after `fill`.
- **Multiple menus.** `fill` on a multiple select2 answered `ok` and removed what was already chosen; now it adds, as in Vuetify, and `state` shows every chosen option. A plain `<select multiple>` is still replaced.
- **What a client may notice.** `state` lists chosen fields and no longer lists the inner boxes of either library as fields or buttons; `options` may end in `(the menu says "…")`; a multiple `<select>` shows all its chosen options, separated by commas.
- **Checked:** 57 steps in a real Chrome with the published files of select2 4.0.0, 4.0.3 and 4.1.0-rc.0, chosen 1.8.2, Bootstrap 3.3.7 and jQuery 3.1.1: local, remote, multiple, empty, disabled, paged and failing menus, a minimum of characters, rows drawn by a template, two rows with the same text, `selectOnClose`, a validator's message between the select and its box, and a menu inside a modal. Not checked: a real project's screen. Known limits: choosing an option already in the `<select>` fires `change` but not `select2:select`; select2 4.0.0 hides a server error and searches for ever, so the answer is `still searching after 10 s`.

## 0.7.55 — 2026-12-21

**`code contract` compares each text rule's `max:` with the size of its column (`limits`), on Laravel with MySQL.**

- **Rule ↔ column limits (`contract_limits.go`).** Seen on a real project: a field validated as `nullable|string` with no `max:` over a `text` column, and `max:255` over a `varchar(191)`, both passed validation and then failed in the database with a 500 that shows the SQL. `contract` read only the names of the rules. Now it reads `max:` and `size:`, `string`, and closed lists (`in:`, `Rule::in`) of each key, and with `WEBSCOPE_DB_URL` compares them with the column in `table` (default: the table of the first `Rule::unique` or `unique:`). A field whose column has another name is found through the `'field' => $this->COLUMN` pairs of the module's Resources, or through `map {field: column}`. The `limits` line says how many text rules it compared, through which name, and which are not columns, so «all fit» never hides that nothing was compared. SQLite (no length enforced) and PostgreSQL or SQL Server (not compared) say so.
- **Rules returned through a variable (`contract_back.go`).** `$rules = [ … ]; … return $rules;` was read as 0 keys with no warning. Now that array is read and marked `incomplete`, since keys may be added to it before the return.
- **Review fixes, before release.** A database that did not answer, or a missing tenant, made the whole `contract` fail, though all but `limits` reads only code: now the line says `not compared: <cause>`. A text rule bounded by `between:`, `digits:`, `uuid`, `exists:`, `date_format:` or an enum was flagged as having no max: `between:` and `digits:` are read, the others are not compared, and a limit that cannot be read as text (`'max:' . self::MAX`, `regex:`, a rule object) is named after `limit not readable`. `code` now matches a column `CODE`, as MySQL does.
- **What a client may notice.** `contract` on Laravel prints a `limits` line (and one indented line per gap) after the rules; `help` lists `contract {endpoint, table?, tenant?, map?}`. `fields` reads its columns through the same function as `limits`; its answer is unchanged.
- **Checked:** table tests of the column sizes per engine, of the rules read (`max`, `size`, `string`, lists, unique table), of the gaps and of the summary (all compared, none a column, some not, no text rules, through a Resource), of the Resource pairs, of the map (and its refusals), of the array returned through a variable, and a SQLite contract, all red before the change; the whole suite with `-race` (one `page` test timed out once on Chrome and passed alone). On the real project, against MySQL: it flags the two 500s already measured by hand (`notes` with no max over `text`; template `content` over `text`, measured again: 65 535 characters → 200, 65 536 → 500) and, with `map`, the name and code of a template (`max:255` over `varchar(191)`), also known; it says «all fit» on one module whose API battery found no length error, and on two more (through their Resources) not yet tried by API. Not checked: values that a service maps to columns of another table without a Resource (key-value settings): those say «nothing compared».

## 0.7.54 — 2026-12-17

**`code map` keeps the whole address of a call built with `+`, such as `'orders/' + id + '/items'`.**

- **A quoted URL followed by `+` (`vue.go`).** Seen on a real Vue project: `flows` said «api without a route in the backend» for a call written like `'search/orders-kind/' + kind + '/' + id`, whose route `search/orders-kind/{kind}/{id}` exists. Only the first quoted piece was read, so the address stopped at its first parameter. Now each following `+ 'text'` or `+ name` (also `order.id` and `ids[0]`) is added, a name as `${name}`, up to the first piece that is neither: a function call (`+ encodeURIComponent(id)`), a parenthesis or a number. A name glued to a word (`'/orders' + qs`) is a query string, not a part, so it ends the address; a sum followed by `?` is the condition of a ternary and leaves the URL as it was. The same reading now runs in every front adapter (`map` of a Vue without `src/modules`, React, Angular, the generic one), and after a URL in backticks too.
- **What a client may notice.** `map` prints those addresses whole: `api GET orders/${id}` where it printed `api GET orders/`. `map_back`, `contract`, `flows` and `cases` match them against the route with the same number of parts, so a call that used to fall on several shorter routes (`GET`, `PUT` and `DELETE orders/{}`) now falls on its own (`PUT orders/{}/close`).
- **Review fixes to 0.7.52 and 0.7.53 (`laravel.go`).** `GET /api` (with no path after it) was read as a route named `api`; it is a search by words again, as before 0.7.52. `Route::match('patch', …)`, with one verb as a text, is read like the list form.
- **Docs.** `docs/reference.md` lists two known limits seen on real projects: a Laravel route whose action is a closure is not read, nor a `Route::match` inside `Route::controller(…)->group`, nor a call whose URL starts with a function call.
- **Checked:** a table test of the pieces read and where the reading stops (glued name, number, call, ternary), a `scanCalls` row for the other adapters, a fixture `Route::match('patch', …)`, a `GET http://host/api` row, and a `map_back` test with a route of two parameters, red before the change; on the real project the false «without a route» is gone and three sampled modules print the same calls with their whole address, no answer cut; `flows` over the 91 modules of that front, against 0.7.53, says «without a route» 40 times instead of 47, more in no module, and cuts no new answer. Not checked: a URL that starts with a function call, which is still not read as a call (5 of 8 calls in one sampled module).

## 0.7.53 — 2026-12-17

**`code` reads `Route::match([...], …)` in Laravel: one route per verb.**

- **`Route::match` (`laravel.go`, both Laravel adapters).** Seen on a real project with `app/Modules`: the adapter read 1068 of the 1072 routes its `Routes/*.php` files declare; the 4 left out were two `Route::match(['put', 'post'], …)`. Now each verb of the list is a route, with the prefix of its group and the controller method, like `Route::put`.
- **What a client may notice.** `map_back` shows those endpoints, and `contract`, `flows` and `cases` read the same routes; before they said nothing of them.
- **Checked:** the laravel-std fixture has a `Route::match` and the route test asks for its two routes; on the real project the adapter reads 1072 of 1072 (the count of `rg` by the rule of the plan), and `map_back` finds the four `PUT`/`POST` routes asked as `METHOD /api/path`. Not checked: a `Route::match` with a closure, which is not read (as with the other closures).

## 0.7.52 — 2026-12-17

**`code map_back` reads a request outside `/api/`, such as `GET /orders/7`.**

- **`METHOD /path` with no `/api/` (`laravel.go`, used by every backend adapter).** Seen on a real standard Laravel project: a route of `routes/web.php` with an invokable controller was found by its words but not by `GET /its/path`, which answered «no module or route contains». Only an address with `/api/` was read as a request. Now a method followed by a non-empty path (with or without host and query string) is read as a request too, and the answer keeps the routes that request fits, as with `/api/`. The same happened in the other adapters: `GET /health` against an ASP.NET route with no `/api/` answered «no route matches» and now gives the route.
- **What a client may notice.** A query such as `GET /orders` used to be searched as text and usually found nothing; now it gives the routes it fits, and the first line echoes the path without the method, as it already did for `/api/`. A path with no method (`/orders`) and `GET /` are still searches by words. The `/api/` prefix is not kept in a route's address, so in laravel-std `GET /orders` also fits a `GET orders` of `routes/api.php`.
- **Checked:** a new table test (laravel-std: `GET /orders`, `get http://host/orders?page=2`, `GET /orders/`, `GET /`; aspnet: `GET /health`); every route of every fixture in `testdata/stacks` asked as `METHOD /path` is found except the two whose method is `ANY`, which a `GET` does reach; on the real project, 7 of its 9 routes are found by `METHOD /path` (6 before). Not checked: the two routes that are left are closures (`function () {…}`), which `map_back` does not read as routes.

## 0.7.51 — 2026-12-17

**No answer of `code` goes over 8000 bytes, and `code legacy` no longer fails when the comparison fills the answer.**

- **The line that tells of a cut counts too (`vue.go`, `flows.go`, `code.go`).** Seen: `fields`, `flows` and `snap_diff` answered 8022 to 8040 bytes, because the text was cut at 8000 and the notice was added after. Each cut now leaves room for its notice, and `Handle` checks the whole answer once more, with the tenant line included. A long error is cut before its `Next:`, never after.
- **`code legacy {module}` (`legacy.go`).** Seen in the test: when the table comparison took more than the whole answer, the room left for the endpoints was negative and the call ended in `Failed: internal error (slice bounds out of range)`, with no data. Now the comparison comes first while it fits whole; when it does not, its end is cut and the endpoints keep 2000 bytes.
- **«only in legacy and named elsewhere in the backend» stops at 60 names**, as `docs/reference.md` already said; it had no limit.
- **What a client may notice.** A cut answer shows one or two lines less than before. New text: `(cut at 8000 bytes: the end did not fit, narrow the call)`; `snap_diff` and `rows` no longer say «ask for a narrower module», which they do not take. When not even one line of a part fits, the notice counts all its lines (it said one less) and has no empty line before it.
- Checked: `TestNoAnswerGoesOverTheCapAndACutSaysSo`, through `Handle`, on `fields`, `rows`, `snap_diff`, `map`, `map_back`, `flows`, `cases` and `legacy`; it failed before the change, and it fails again without the last check in `Handle`, without the room for the notice in `map`, or without the endpoints' 2000 bytes. The older tests that allowed 200 or 300 bytes more now allow none. Not checked: a real legacy folder, and `fields` with the only tenant on MySQL, where the room for the tenant line was only measured on SQLite. Not changed: `query` and `page`, which still add their notice after the limit.

## 0.7.50 — 2026-12-17

**The time limit of the template parser test no longer fails on a slow CI runner.**

- **`TestTemplatesParserLimits` (`templates_test.go`).** Seen: the macOS job failed with the parser taking 207.95 ms against a fixed limit of 200 ms. The two inputs are now three times larger and the limit is 3 s: the real parser takes at most 0.21 s with `-race`, and a parser broken on purpose (no scan budget, line numbers counted from the top) takes from 5.9 s to 26.9 s. Only a test changes; no tool prints anything different.
- **`docs/reference.md`.** Its variables and actions were compared with the code: `WEBSCOPE_UPLOADS`, `code rows` and `code leftovers` were missing and are now described. The "last reviewed" line said 0.7.19.
- Checked: the test against the real and the broken parser, with and without `-race`.

## 0.7.49 — 2026-12-12

**The tool descriptions say what each tool is for, when another one fits, and what it can change.**

- **Descriptions (`main.go`).** `query` names the statements it takes, that it never writes, the TSV format and its row cap; `page` says it returns text or JavaScript for `javascript_tool`, to call `page(help)` first, and that data changes only through the screen on `ZZ_` rows; `code` lists its actions, says it is read-only and never shows row values, and points to `code(help)`; `check` explains `sent`, `table`, `where`, `map` and `after`. Seen: directories such as Glama grade descriptions on purpose, usage guidance, side effects and parameters, and the old ones were one line each. Names, schemas and annotations are unchanged.
- **Budget.** `tools/list` grows from 1584 to 2242 bytes (envelope of revision 2026-07-28 included); the budget in `conformance_test.go` and `main_test.go` moves from 1800 to 2300, under the 2500 of `AGENTS.md`.
- **`glama.json`** names the maintainer, the only field of `https://glama.ai/mcp/schemas/server.json`.
- **README (both languages).** A section «Using webscope with agents» with the cost rules of `docs/module-testing.md`.
- Checked: `go vet ./... && go test -race -count=1 ./...`. Not checked: the score Glama gives after the change.

## 0.7.48 — 2026-12-11

**`code doctor` says which tenancy it sees, and the docs describe the three forms.**

- **`tenancy:` line (`doctor.go`).** `tenancy: hyn | stancl | template | custom query | none`; with Hyn or stancl the database line still lists up to 4 host names or domains. A `{tenant}` URL is not pinged (`WEBSCOPE_DB_URL: template · … no ping`).
- **Docs (`docs/reference.md`, `README.md`).** The three forms, the name pattern, PostgreSQL's tenant as a schema (stancl with `PostgreSQLSchemaManager` fits; one database per tenant uses the template) and `WEBSCOPE_TENANT_QUERY` for another prefix or suffix.
- **Review: connection cap (`query.go`).** Tenant pools are capped at 16 besides the URL's; over it, one is closed before another opens (a query running on it may fail and the next call reopens it).
- **Review: `{tenant}` in the user or password** is refused (`Redact` could not hide the real password); `code doctor` says FAIL without pinging and `Next:` points to the database name or the host.
- **Review: orphan stancl domains.** `domains` is joined with `tenants`, so a domain whose tenant is gone is neither listed nor taken as the only tenant.
- Checked: `TestDoctorSaysWhichTenancyItSees` (hyn, stancl, custom, none, template on SQLite), `go vet`, `gofmt`, `go test -race`.

## 0.7.47 — 2026-12-11

**`WEBSCOPE_DB_URL` can be a template with `{tenant}`: one database per customer, no central one.**

- **Template (`query.go`, `tenant.go`).** If the URL holds `{tenant}`, the `tenant` of the call (a name, not a host) is checked against `^[A-Za-z0-9_][A-Za-z0-9_-]*$` (at most 64 bytes) and replaces the mark; one connection is cached per tenant. A name that fails the check opens nothing. No tenant: `Failed: WEBSCOPE_DB_URL is a template ({tenant}) and the call named no tenant. Next: pass tenant (the name that replaces {tenant}).` `TenantNames`, `OnlyTenant` and `Ping` never touch the literal template. `Password` reads the mark as a name so a template with `{tenant}` in the host still hides the password.
- Checked: SQLite template fixture, a hostile-name table (`../x`, `a/b`, `a;b`, `%7B`, `a b`, `-x`, empty, 65 bytes, `x.db?mode=rwc`, NUL, backslash: error, no connection cached, no file created, nothing written outside the folder), the password never in an error for PostgreSQL, MySQL and SQL Server templates, `go vet`, `gofmt`, `go test -race`. Not checked: a template against a real PostgreSQL, MySQL or SQL Server server.

## 0.7.46 — 2026-12-11

**`query`, `check` and `code` find a tenant's database with stancl/tenancy too, with no `WEBSCOPE_TENANT_QUERY`.**

- **Form found once (`tenant.go`, `main.go`).** With no `WEBSCOPE_TENANT_QUERY`, the central database is probed once (cached): `hostnames`+`websites` mean Hyn Tenancy (the query is exactly the old one), `domains`+`tenants` mean stancl. With the variable set nothing changes. SQL Server is never read as stancl (no portable JSON path). A central with neither says so: `Failed: the central database has no tenant tables (…). Next: …`.
- **stancl lookup.** domain → `tenants.data` key `tenancy_db_name`, else `tenant` + `tenants.id` (the factory prefix); one bound parameter, per dialect (`JSON_EXTRACT`, `::jsonb ->>`, `json_extract`). `TenantNames` and `OnlyTenant` read `domains.domain` (by id, 4 / exactly 1).
- **Name check (`ValidTenant`).** The database name from the lookup is `^[A-Za-z0-9_][A-Za-z0-9_-]*$`, at most 64 bytes, for every engine and for Hyn too: wider than before only by `-` (stancl ids are often UUIDs), and a hyphen never first. Table and column names keep `ValidName`.
- **Schema of `tenant`** now reads "tenant host or name".
- Checked: SQLite fixtures (stancl with and without `tenancy_db_name`, JSON null, hostile names, Hyn without the variable, a database with no tenant tables), `go vet`, `gofmt`, `go test -race`. Not checked: stancl on PostgreSQL (`TestPostgresStanclTenantIsASchema` is written, skipped without `WEBSCOPE_TEST_PG`; no PostgreSQL was running here) and on MySQL.

## 0.7.45 — 2026-12-11

**`code legacy` supports `.asp`, `.aspx`, `.jsp` and `.cfm` endpoints (case-insensitive) and classifies callers as `form`, `link` or `ajax`.**

- **Extensions and caller kind (`legacy.go`).** Recognizes `.php`, `.asp`, `.aspx`, `.jsp` and `.cfm` (any case) as legacy endpoints and scans them alongside `.js`, `.html` and `.htm` for callers, tagging each caller as `form` (`action=`), `link` (`href=`, `location`, `window.open`), `redirect` (`Response.Redirect`, `sendRedirect`, `header("Location: …")`) or `ajax` (default). `rejectsOf` also matches `Response.Status = "4xx/5xx"` and `response.sendError(4xx|5xx)` and skips ASP `'`, `<%--` and `<!--` comment lines.
- **Output change (`legacy.go`, `main.go`, `docs/reference.md`).** The `code legacy` header now reads `N endpoint files` instead of `N PHP files`, and each caller entry includes its kind (`file:line form|link|redirect|ajax`). Output for `map`, `map_back`, `flows`, `contract` and `cases` is unchanged.
- **Review fixes (`legacy.go`, `templates.go`, `py_back.go`, `laravel.go`).** Segment-based base-folder matching avoids UTF-8 byte-offset panics; `callerKind` inspects only text since the previous mention; `parseTagAttrs` treats `{{ }}`/`{!! !!}`/`{% %}` as opaque inside quotes and matches named routes before truncation; unclosed `<form` tags resume at the next `<form` within a 2 MiB scan budget and form bodies stop at the next `<form` or `</form>`; Django `name=` matches only top-level `path()` arguments; Laravel `routeNameAt` skips `;` inside closure parens/braces; named-route lookup prefers method+name before name-only fallback. Known limits: `Route::name()->group` prefixes, resource `->names()`, and duplicate Django names without `app_name` (first wins).
- Checked: `TestLegacyListsEndpointsWithTheirCallersAndTables`, `TestLegacyBeyondPHPAndCallerKinds`, `TestTemplatesNamedRoutes`, `TestTemplatesParserLimits`, `go vet`, `gofmt`, `go test -race`.

## 0.7.44 — 2026-12-11

**Named routes resolved in server-rendered `<form>` templates.** `code map`, `contract` and `flows` now resolve named route expressions to their real backend URI in Blade (`{{ route('...') }}`), Django (`{% url '...' %}` with or without `app_name`) and ASP.NET Razor (`asp-controller`/`asp-action`, defaulting controller to `Views/<X>/` when omitted).

- **Backend route names (`laravel.go`, `py_back.go`, `net_back.go`).** Added `name` to `backRoute` (never printed in `map_back` or other non-template outputs): Laravel reads `->name('...')` and `Route::resource`/`apiResource` action names; Django reads `name='...'` with `app_name:` prefix; ASP.NET indexes `Controller.Action` without the `Controller` suffix.
- **Template resolution (`templates.go`).** `templatesStd.Modules` lazily indexes named routes from the detected backend under the same root and replaces matching form actions with the normalized URI; unmatched names keep the raw expression unchanged.
- **Parser hardening (`templates.go`, `contract.go`).** Unclosed `<form` tags advance past the 4 KiB window and line numbers are counted incrementally so hostile inputs stay linear; `contract` caches parsed template forms per file; `formMethodOverride` strips `<!-- -->`, `{{-- --}}`, `{# #}` and `@* *@` comments; non-letter `method=` values become `?`; action whitespace collapses to one space and truncates on a UTF-8 rune boundary. Known limits: nested `<form>` tags and two forms on the same line are not handled separately.
- Checked: `TestTemplatesNamedRoutes`, `TestTemplatesParserLimits`, `go vet`, `gofmt`, `go test -race`.

## 0.7.43 — 2026-12-11

**`templates` exact frontend adapter for server-rendered `<form>` templates (Blade, Django, ASP.NET Razor).** `code map`, `flows`, `cases` and `contract` now read HTML forms as frontend calls when `WEBSCOPE_FRONT` points to a Laravel, Django or ASP.NET project.

- **Detection and selection (`stack.go`).** When `Detect(WEBSCOPE_FRONT)` finds `laravel-std`, `laravel-modules`, `django` or `aspnet`, the frontend side resolves to `templates` (`<marker> (server-rendered templates)`); `WEBSCOPE_STACK` accepts `templates` on the frontend side and lists it in invalid-value notes. When `WEBSCOPE_FRONT` is unset, the default frontend adapter is unchanged.
- **Template form scanner (`templates.go`).** Scans `resources/views/**/*.blade.php`, `**/templates/**/*.html` and `Views/` / `Pages/**/*.cshtml` (skipping files over 1 MiB and capping unclosed forms at 64 KiB), groups screens and `<form>` calls by first subdirectory under the template root (`shared` at root), defaults missing `method` to `GET`, applies `@method(...)` and hidden `_method` overrides, unwraps `{{ url('...') }}`, uses `-` when `action` is missing and caps expressions at 80 bytes.
- **Contract form fields (`contract.go`, `templates.go`).** `code contract` uses `templatesStd.Modules` when the frontend is `templates` and reads `name=` and Razor `asp-for=` fields from `<input>`, `<select>` and `<textarea>` (excluding `_token`, `_method`, `csrfmiddlewaretoken`, `__RequestVerificationToken` and unnamed submit/button inputs). Output for JS/TS frontends is unchanged.
- **`flows` header filter (`flows.go`).** `code flows` now skips only `Backend of «` and `routes read from: ` header lines instead of dropping the first two lines unconditionally, so non-Laravel backends (Django, ASP.NET, Node, generic) no longer lose their first route.
- Checked: `TestTemplatesFixtures`, `TestTemplatesFormEdges`, `TestTemplatesStackSelection`, `TestFlowsNonLaravelHeaderAndMissingFormLine`, `go vet`, `gofmt`, `go test -race`.

## 0.7.42 — 2026-12-11

**`angular` exact frontend adapter for `map`, `flows`, `cases` and `contract`.** Angular projects no longer fall back to the generic estimate.

- **Detection and selection (`stack.go`).** `Detect` returns exact adapter `angular` for `package.json` with `@angular/core` (checked before Vue); `WEBSCOPE_STACK` accepts `angular` on the frontend side. Output change: `code doctor` on an Angular project now reports `angular` instead of `generic`.
- **Routes (`angular.go`).** Reads route objects from files that import `@angular/router` or call `RouterModule.forRoot`, `RouterModule.forChild` or `provideRouter`, extracting `component: X`, `loadComponent: () => import(...).then(m => m.X)` and `loadChildren` (`view: "-"`), resolving `loadChildren` imports so lazy child routes keep their chained parent path prefix (with cycle depth cap), skipping `redirectTo` and `path: '**'`, and counting lines incrementally so hostile unclosed files stay linear.
- **HTTP calls (`front_calls.go`).** Detects custom `HttpClient` field names from constructor parameters (`name: HttpClient`) and `inject(HttpClient)` alongside `this.http.get<T>(...)` / `post<T>(...)` calls; output for React, Vue, Next and Nuxt is unchanged.
- **Review fixes (`stack.go`, `angular.go`).** `Detect`/`resolve` keeps `nest`/`express` on the backend side and `angular` on the frontend side when `@angular/core` coexists with `@nestjs/core` or `express`; inline `children` routes and nested `loadChildren` inherit parent prefixes; a lazy child file loaded from multiple parents emits routes under each parent prefix; route entries are delimited by their closing `}` (up to 64 KiB, linear scan) instead of a fixed 400-byte window.
- Checked: `TestAdapter`, `TestAngularRoutesEdges`, `TestAngularHttpClientCalls`, `TestAngularRoutesHostile40kLines`, `TestAngularModulesChildrenAndMultiParent`, `TestAngularWithNodeBackend`, `TestDetectStack`, `TestDetectStackFromEnv`, `go vet`, `gofmt`, `go test -race`.

## 0.7.41 — 2026-12-11

**`contract`, `flows` and `cases` read ASP.NET DTOs and Spring validation.**

- **ASP.NET (`net_contract.go`).** Follows `[FromBody] Type` (or the sole custom-class parameter in an `[ApiController]` action) to the DTO class or `record` under `WEBSCOPE_BACKEND`, reading `public` properties (`[Required]` or `required` → required, `Type?` → nullable), `record` parameters and one level of local inheritance; unresolved types mark `literal=false`.
- **Spring (`net_contract.go`).** Follows `@Valid @RequestBody Type` / `@Validated @RequestBody Type` to the Java class or `record` under `WEBSCOPE_BACKEND`, reading fields/components (`@NotNull`, `@NotBlank`, `@NotEmpty` → required) and one level of local inheritance; unresolved types mark `literal=false`.
- **`contract` dispatch.** Adds neutral incomplete-rule wording for `aspnet` and `spring`; `flows` and `cases` work with `aspnet`/`spring` backends and frontend fixtures without panics.
- **Review and security fixes (`stack.go`, `net_back.go`, `net_contract.go`, `node_back.go`).** `Detect` reads manifests via `readManifest` (a regular file, or a link to one, of at most `fsx.MaxBytes`), so a device, a folder or an oversized manifest is not read; a linked `package.json` or `pom.xml` (monorepos) still detects, as before. `consumers` for `aspnet` and `spring` skips `src/test` relative to the backend folder, not to the common folder of its files. `findNetType` uses linear per-file paren/brace indices (`indexParens`/`indexBraces`) and `lineOffsets` to avoid O(N²) scans on unclosed declarations. `methodParamsAtLine` parses full multiline parameter blocks; Spring DTO fields with same-line annotations (`@NotNull private String a;`) are parsed and marked required. `aspnetTables` and `springTables` scope table attribution to each handler body with word-boundary and DbContext-receiver matching. `isNetSource` and `isNodeSource` filter against paths relative to `root`; Spring route mappings read only `value`/`path` or positional literals and support single-line `@GetMapping(...) method()`; ASP.NET route attributes ignore named parameters such as `Name =`; brace-depth tracking ignores braces inside string literals.
- Checked: `TestNetAndSpringContract`, `TestNetAndSpringFlowsAndCases`, `TestNetAndSpringMapBack`, `TestNetAndSpringEdgeCases`, `go vet`, `gofmt`, `go test -race`.

## 0.7.40 — 2026-12-11

**`aspnet` and `spring` exact backend adapters in `map_back`, `consumers` and `fields`.** ASP.NET Core and Spring Boot backends no longer fall back to the generic estimate.

- **Detection and selection (`stack.go`).** `Detect` returns exact adapters `aspnet` (`*.csproj` with `Sdk="Microsoft.NET.Sdk.Web"` or `Microsoft.AspNetCore.*` `PackageReference`) and `spring` (`pom.xml` or `build.gradle`/`build.gradle.kts` with `spring-boot-starter-web` or `org.springframework.boot`), ignoring XML/Gradle comments; `WEBSCOPE_STACK` accepts both on the backend side; plain `.csproj`, plain `pom.xml` and `build.gradle` remain generic.
- **`map_back` output.** For `aspnet` and `spring`, `map_back` prints routes without `(estimate)`, names the adapter in the header (`aspnet adapter` / `spring adapter`), reads ASP.NET `[Route("api/[controller]")]` + `[HttpGet]`…/`[Route]` and Minimal APIs (`MapGroup`/`MapGet`…), Spring `@RestController`/`@Controller` + `@RequestMapping` + `@GetMapping`… (including array paths and `RequestMethod.*`), skips `//`, `/* */`, `"""…"""` and `@"…"` while preserving line numbers, caps walks at `maxNetRoutes` with notice, and prints `  tables: …` per route from EF Core (`DbSet`, `[Table]`, `ToTable`) and JPA (`@Entity`, `@Table`, `JpaRepository`/`CrudRepository`, `@Query(..., nativeQuery = true)`). Output for `laravel-*`, `express`, `nest`, `django`, `fastapi` and `generic` is unchanged.
- **`consumers` and `fields`.** Search `.cs` and `.java` (skipping `bin/`, `obj/`, `target/`, `build/`, `Tests/`, `src/test/`, `*Tests.cs`) and match `.Column`, `"column"` and `@Column(name = "column")` patterns for `aspnet` and `spring`.
- Checked: `TestNetAndSpringMapBack`, `TestNetAndSpringConsumers`, `TestNetAndSpringEdgeCases`, `TestDetectStack`, `go vet`, `gofmt`, `go test -race`.

## 0.7.39 — 2026-12-11

**`contract`, `flows` and `cases` read DRF serializers and Pydantic models.**

- **Django (`py_contract.go`).** Follows `serializer_class = XSerializer` or `XSerializer(data=request.data)` in CBVs, ViewSets and function views to the serializer class under `WEBSCOPE_BACKEND`, reading declared `serializers.*Field(required=False, allow_null=True)` fields and `ModelSerializer` `Meta.fields` (marking undeclared `Meta.fields` and `fields='__all__'` as `literal=false`).
- **FastAPI (`py_contract.go`).** Reads the handler's Pydantic `BaseModel` parameter (local or imported under `WEBSCOPE_BACKEND`), including one level of local `BaseModel` inheritance; marks `Optional[…]`, `X | None` and defaulted fields as optional, and `Optional[…]`/`| None` as nullable.
- **`contract` dispatch.** Passes `root` to `djangoRoutesCapped` and `fastapiRoutesCapped` and matches `ANY` routes in `pickRoute` (only when no exact-method route fits); non-Laravel missing-route and incomplete-rule notices no longer cite Laravel (`Routes/*.php`, `array_merge`, `parent::rules()`).
- **Review fixes.** FastAPI multiline decorators, docstring-safe scanning, and per-variable `include_router` prefixes (`APIRouter(prefix=)` applies only when the router is defined in the same file as its decorators); Django `include(router.urls)`/`include((router.urls, 'ns'))`/`include(var)` without ghost routes, `<X>Router(` guard on `.register(`, `@require_GET`/`@require_POST`/`@require_http_methods` and DRF generic views, `consumers` resolving Django/SQLAlchemy models, `pyTables` ignoring comments/docstrings and `models/` subpackages, DRF `read_only=True`/`default=`, `isPySource` skipping `conftest.py`/`settings*.py`, exact `django`/`fastapi` package detection in `Detect` (ignoring comments/descriptions), and DoS caps (`indexParens` linear paren matching, per-walk import/index cache, and `pyTables` last-file cache).
- Checked: `TestPyContract`, `TestPyFlowsAndCases`, `TestPyReviewFindings`, `go vet`, `gofmt`, `go test -race`.

## 0.7.38 — 2026-12-11

**`django` and `fastapi` exact backend adapters in `map_back`, `consumers` and `fields`.** Django and FastAPI backends no longer fall back to the generic estimate.

- **Detection and selection (`stack.go`).** `Detect` returns exact adapters `django` (`manage.py` or `django` in `pyproject.toml`/`requirements.txt`) and `fastapi` (`fastapi` in `pyproject.toml`/`requirements.txt`); `WEBSCOPE_STACK` accepts both on the backend side; `flask` remains generic.
- **`map_back` output.** For `django` and `fastapi`, `map_back` prints the routes without `(estimate)`, names the adapter in the header (`django adapter` / `fastapi adapter`), resolves `include('mod.urls')` and `include_router(..., prefix=...)` prefixes with cycle guard, `EvalSymlinks` containment and route/visit caps (`maxPyRoutes`/`maxPyVisits`), reads DRF `router.register` (`ModelViewSet` and `ReadOnlyModelViewSet`), `@api_view`, class-based view methods, `APIRouter(prefix=...)`, and prints `  tables: …` per route from Django `models.Model` (`<app>_<model>` or `Meta.db_table`), SQLAlchemy `__tablename__` and SQLModel. Output for `laravel-*`, `express`, `nest` and `generic` is unchanged.
- **`consumers` and `fields`.** Search `.py` (skipping `test_*.py`, `*_test.py`, `tests/`, `migrations/` in route scanning) and match `.column` and `column=` patterns for `django` and `fastapi`.
- Checked: `TestPyMapBackFixtures`, `TestPyBackEdgeCases`, `TestDetectStack`, `go vet`, `gofmt`, `go test -race`.

## 0.7.37 — 2026-12-11

**`contract`, `flows` and `cases` read Nest DTOs and Express zod schemas.**

- **`contract` dispatch.** Non-Laravel exact backend adapters implement an optional `ruleReader` interface; `contract` lists files with `fsx.SourceFiles(c.Backend, back.Exts())` for them while Laravel stays on `rulesFor`/`fileOf` unchanged.
- **Nest (`class-validator` DTOs).** Follows `@Body() dto: XDto` to the imported DTO class under `WEBSCOPE_BACKEND` and reads its top-level properties (`@IsOptional()` or `prop?:` → optional, `| null` → nullable, with line numbers).
- **Express (`zod`).** Reads `validate(XSchema)` on the route or `XSchema.parse(req.body)`/`safeParse(req.body)` in the handler, following local or imported `z.object({ … })` schemas (`.optional()`/`.nullish()` → optional, `.nullable()`/`.nullish()` → nullable; `.extend`/`.merge`/spread → `literal=false`). Joi and `express-validator` report `rules: none` with the cause.
- **Review fixes.** Capped Express router walk (`maxNodeRoutes`/`maxNodeVisits`) with notice, pure router cycles, `fsx.MaxBytes` regular-file guard on direct reads, Nest `@Body` scoped to the method with nested parens, Express middleware before router and multiline ES imports, Nest `@Controller` object/array/non-literal/`@All`/multi-controller forms, DTO inline decorators and `extends` non-literal, zod inline/`.default`/nested/`.partial`, `setGlobalPrefix` ignoring comments and test paths, Express multiline routes and leading-`/` filter, neutral `consumers` wording for Express/Nest, and `WEBSCOPE_STACK=express/<front>` documented in `docs/reference.md`.
- Checked: `TestNodeContract`, `TestNodeFlowsAndCases`, `TestNodeReviewFindings`, `go vet`, `gofmt`, `go test -race`. Not covered: Joi and `express-validator` rules (reported as `rules: none`).

## 0.7.36 — 2026-12-11

**`express` and `nest` exact backend adapters in `map_back`, `consumers` and `fields`.** Express and NestJS backends no longer fall back to the generic estimate.

- **Detection and selection (`stack.go`).** `Detect` returns exact adapters `nest` (`package.json @nestjs/core`) and `express` (`package.json express`), checking Nest before Express; `WEBSCOPE_STACK` accepts both on the backend side; `koa` and `angular` remain generic.
- **`map_back` output.** For `express` and `nest`, `map_back` prints the routes without `(estimate)`, names the adapter in the header, resolves `app.use`/`router.use` prefixes (with cycle guard and real-path containment under `WEBSCOPE_BACKEND`), `router.route(...)` chains, Nest `@Controller` + `@Get`/`@Post`… and `setGlobalPrefix`, and prints `  tables: …` per route from Prisma (`@@map` in `schema.prisma`), TypeORM (`@Entity` / `Repository<Entity>`), Knex and Sequelize. Output for `laravel-modules`, `laravel-std` and `generic` is unchanged.
- **`consumers` and `fields`.** Search `.js`, `.mjs`, `.cjs`, `.ts` (skipping `*.d.ts`, `*.spec.*`, `*.test.*` in route scanning) and match `.column` property access for `express` and `nest`.
- Checked: `TestNodeMapBackFixtures`, `TestNodeBackEdgeCases`, `TestNodeConsumersDotColumn`, `TestDetectStack`, `go vet`, `gofmt`, `go test -race`.

## 0.7.35 — 2026-12-11

**`doctor` warns of a SQL Server login that can write; CI runs SQL Server; docs.** SQL Server has no read-only session, so "the server never writes" there rests on the login.

- **`code(doctor)`.** With a `sqlserver://` URL it asks `HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', p)` for INSERT, UPDATE, DELETE, ALTER and EXECUTE; if any is 1 the `WEBSCOPE_DB_URL` line says `the login can write (…)` and `Next:` asks for a login with only `db_datareader`. It informs and does not block; the other engines print as before.
- **Guard, after review and an attack against a live SQL Server 2022.** `SELECT 0x1TRUNCATE TABLE t` emptied a table and `SELECT 1e0WAITFOR DELAY …` waited: T-SQL starts a new token where a number literal ends, and the guard only cut plain digits. A word that starts with a digit is now read as each of its endings. Also refused anywhere: `GOTO` (`SELECT 1 a: GOTO a` looped forever), `RECEIVE`, `CONVERSATION`, `SETUSER`, `REVERT`, `RAISERROR`, `ENABLE`/`DISABLE TRIGGER`, the `SERIALIZABLE` and `REPEATABLEREAD` hints, and calls to `fn_dblog`, `fn_dump_dblog`, `fn_trace_gettable`, `fn_get_audit_file` and `fn_xe_file_target_read_file`. A second attack round added `ADD SENSITIVITY`/`SIGNATURE`/`COUNTER`, `OPEN`/`CLOSE` `SYMMETRIC`/`MASTER` keys (refused only as those pairs: `signature` and `master` alone are names) and a vertical tab or form feed before a call's `(`. An unbracketed column named like a refused word (`save`, `use`, `goto`) must go between brackets.
- **CI.** Job `sqlserver` (`mcr.microsoft.com/mssql/server:2022-CU28-GDR1-ubuntu-22.04`, pinned; a password of its own) runs `TestSQLServer*` in `internal/db` and `internal/code` and fails if any test reports `--- SKIP`.
- **Docs.** README and `docs/reference.md` name SQL Server, the URL, the `db_datareader` login and why.
- Checked: `TestSQLServerDoctorWarnsOfALoginThatCanWrite` (warns with an admin login, silent with a `db_datareader` one, no password in the answer) against SQL Server 2022. Not checked: the CI job itself (it runs on push).

## 0.7.34 — 2026-12-11

**`query`, `check` and `code` read a SQL Server.** `sqlserver://user:password@host:1433?database=db` (also `mssql://`) opens with go-mssqldb v1.12.0. MySQL, SQLite and PostgreSQL print exactly as before.

- **Driver, measured against SQL Server 2022.** `BeginTx(ReadOnly: true)` fails ("read-only transactions are not supported"), so there the layers are the guard, the rollback and a login with only `db_datareader`. `?` is not a placeholder (`Incorrect syntax near '?'`) and `$1` silently reads a wrong value: the dialect writes `@p1`, `@p2`…
- **Connection.** The tenant is a database set as a connection parameter, never a `USE`; connect and dial timeout of 5 s unless the URL sets them; a URL that does not parse fails without quoting it (it carries the password).
- **Dialect.** `[x]` quoting (`]` doubled), `NVARCHAR(MAX)`, `INFORMATION_SCHEMA` with `SCHEMA_NAME()` for columns, tables and `code fields`, `TOP (n)` where the others use `LIMIT n` (new `Dialect.Select`), and hints for `Invalid object name` / `Invalid column name`.
- **Values.** A `uniqueidentifier` prints as its canonical text (the driver gives 16 bytes in a mixed order), a `bit` as 1 or 0, a `time` and a `date` without the date or time they do not have; `decimal` keeps its scale and NULL stays `\N`. A `datetime2` prints to the second, as the other engines do.
- Checked: `TestSQLServer*` against a SQL Server 2022 container with a fixture of two logins (the URL's builds `zz_*` databases and tables; the `Source` reads as `zz_reader` with only `db_datareader`): TSV and types, tenant, guard and hints, a write that skips the guard dies by permission, no password in a bad-URL error, `check`, `code fields` and `code rows`. Without `WEBSCOPE_TEST_MSSQL` they skip. Not checked: Azure SQL, Windows authentication, `encrypt` settings of a hardened server.

## 0.7.33 — 2026-12-11

**The query guard reads T-SQL.** A `sqlserver://` (or `mssql://`) URL makes `Source.Check` read the statement under SQL Server's rules before any connection; nothing connects to SQL Server yet (0.7.34). MySQL, SQLite and PostgreSQL read exactly as before.

- **Lexicon.** `'…'` closes with `''` and has no backslash escape (`N'…'` too), `[x]` closes with `]]`, `"x"` is an identifier, `/* */` nests, `--` is always a comment (to a LF or CR), `#` is not a comment and the backtick is not a quote.
- **Start.** Only `SELECT` or `WITH`; `SHOW`, `DESCRIBE` and `EXPLAIN` do not exist in T-SQL.
- **No `;` needed.** T-SQL runs `SELECT 1 DELETE FROM t` as two statements, so the write words (`INSERT UPDATE DELETE MERGE EXEC EXECUTE BEGIN COMMIT ROLLBACK SAVE SET USE DECLARE WAITFOR DBCC KILL BACKUP RESTORE SHUTDOWN RECONFIGURE CHECKPOINT BULK CREATE ALTER DROP TRUNCATE GRANT DENY REVOKE READTEXT WRITETEXT UPDATETEXT`), `INTO`, `OPENQUERY/OPENROWSET/OPENDATASOURCE/OPENXML`, the hints `UPDLOCK XLOCK TABLOCKX TABLOCK HOLDLOCK PAGLOCK`, calls to `xp_*` and `sp_*`, `NEXT VALUE FOR` and `WHILE` are refused anywhere outside quotes. A keyword stuck to a number (`1DELETE`) is read as the keyword. A `[name]` or `"name"` is an identifier: a column `[update]` reads; a bracketed function name is refused only when called.
- Checked: `TestMSSQLGuardRefuses` and `TestMSSQLGuardAccepts` (tables of known bypasses and valid reads), `TestSourceCheckReadsTheEngineOfTheURLBeforeConnecting`, `go vet`, `go test -race`. Not checked: against a SQL Server (0.7.34). Known limit: an unbracketed column named like a refused word (`save`, `kill`) must be written `[save]`.

## 0.7.32 — 2026-12-09

**`code map`, `map_back`, `flows` and `cases` read a React, a Next and a Nuxt project.** Projects with `react-router`, `next` or `nuxt` now have an exact adapter instead of the generic estimate, and the three share the file reading that `vue-std` already had.

- **New frontend `react`.** It reads `<Route path="/orders" element={<OrdersPage />} />` tags in any file and `{ path, element: <X /> | Component: X }` objects in the files that call `createBrowserRouter`, `createHashRouter` or `useRoutes`; the view is the component. A child relative path (`:id`) is kept as written.
- **New frontend `next`.** A route is a file: `app/**/page.{js,jsx,ts,tsx}` (the folder is the route, `(group)` folders do not count, `[id]` → `{id}`, `[...slug]` → `{slug}`) and `pages/**` (`index` → `/`; `_app`, `_document`, `_error` and `pages/api/**` are not screens), at the root or under `src`. The view is the relative file.
- **New frontend `nuxt`.** `pages/**/*.vue` and `app/pages/**/*.vue` (Nuxt 4), read like `pages/` of Next.
- **Shared skeleton** (`stdModules` in `vue_std.go`). The `.js .ts .vue .jsx .tsx` files under `src` or the root, the routes in the module of the route's first segment, and the calls, composables and stores in the module of their file or URL. `vue-std` uses it and prints exactly what it did. `routeModule` skips a leading parameter segment and `(group)` folders, so `/{id}` is `home`.
- **Detection.** `next` is checked before `react` and `nuxt` before Vue, because a project has the dependencies of both; each gives `Found{"react"|"next"|"nuxt", label, "package.json <dep>"}`. Angular, Express, Koa and Nest keep `generic`. `WEBSCOPE_STACK=react`, `next` or `nuxt` forces it. A side whose folder is detected as an exact adapter of the other side (a Node backend with `react` in its `package.json`, a backend folder with `vue`) reads as `generic` with `no exact adapter on this side`, instead of the default `laravel-modules`/`vue-modules`, which found nothing there.
- **Review fixes.** `react` reads the attributes of a `<Route>` in any order and a parent route with `children` (each tag or `path:` keeps its own segment, 400 bytes at most); `next` reads `app/` or `pages/` at the root even when a `src/` folder also exists, and the module paths stay relative when the project folder is a symlink; an `axios.create({...})` or `ky.create({...})` takes the `baseURL`/`prefixUrl` of its own object (a nested `headers: {}` before it no longer hides it), a URL that already carries the prefix, with or without a leading `/`, does not get it twice, and an instance without a trailing `;` is read; `laravel-std` reads `Route::get('/x', 'index')->name('x');` inside a controller group.
- Known limits: in Vue, a `meta: {}` or `children` written before `component` leaves the view as `-` (same as `vue-modules`); a single folder with Laravel and React or Vue, or Vue and Express, is detected as `laravel-std` or `generic`, so its front is not read exactly.
- Checked: `TestAdapterReviewEdges`, `TestAdapterNextAppAtRootBesideSrc`, `TestAdapterLaravelStdNamedMethodRoute`, `TestAdapter` for the three fixtures (paths and views, `(shop)` removed, `[id]` → `{id}`, `pages/api` out, a call in its module), `routeModule`, `TestDetectStack`, `go vet`, `go test -race` on `internal/code` and the whole suite. Not checked: no real React, Next or Nuxt project on disk.

## 0.7.31 — 2026-12-09

**`code map`, `map_back`, `flows` and `cases` read a standard Vue project without `src/modules`.** A Vue project with `vue-router` now has an exact adapter, `vue-std`, instead of the generic estimate.

- **New frontend `vue-std`.** It reads `{ path, name, component }` blocks of `router/*.js|ts` or of any file that calls `createRouter`; a module is the first segment of the route (`/orders/:id` → `orders`, `/` → `home`). A call goes to the module named in its file path or URL, else to the folder after a `modules` folder of its path (an app without a router often groups its code that way), else to `shared`; composables and stores likewise. File paths print relative to the project (`src/router/index.js`). Extensions `.js .ts .vue .jsx .tsx`. It reads from `src` when it exists, else from the root.
- **Detection.** `package.json` with `vue` and without `src/modules` gives `vue-std`; `vue-modules` keeps priority, and Nuxt, Next and React keep `generic`. `WEBSCOPE_STACK=vue-std` forces it.
- **Shared HTTP call reading** (`front_calls.go`). `axios.create`, `ky.create` and `ky.extend` instances are read, and a literal `baseURL` or `prefixUrl` goes in front of the URL (`x.get('/orders')` → `GET /api/v1/orders`); a variable or env base leaves the URL as written. `ky.get/post/put/patch/delete` is read too. `generic` uses the same reader and prints what it did.
- Checked: route and module extraction of the fixture, calls with baseURL and ky, `shared`, `map {module: "orders"}`, `TestDetectStack`, `go vet`, `go test -race`. On a real Vue project without a router and with `src/runtime/modules/<name>/`, calls group by that folder (2 modules with 1 call each) instead of all landing in `shared`. Not checked: the walkthrough of `flows`/`cases` on `vue-std` lists no per-view actions, because it looks under `<root>/<module>` and the views live in `src/views`.

## 0.7.30 — 2026-12-09

**`code map_back` and `code contract` read a standard Laravel project.** A backend with `artisan` and `routes/api.php` or `routes/web.php` and no `app/Modules` now has an exact adapter instead of the generic estimate.

- **New backend `laravel-std`.** It reads `routes/api.php` (with `api/` assumed, as before) and `routes/web.php`: `Route::get/post/put/patch/delete`, `apiResource` and `resource` with `only`/`except` (`resource` also has `create` and `edit`), `Route::prefix('x')->group(...)`, `Route::group(['prefix' => 'x'], ...)` and `Route::controller(X::class)->group(...)`. Controllers are resolved with the `use` lines of the route file.
- **Detection.** `artisan` plus a route file and without `app/Modules` gives `laravel-std`; `laravel-modules` keeps priority, and a folder with only `composer.json` still gives `generic`. `WEBSCOPE_STACK=laravel-std` forces it.
- **Changed:** `contract` asks the resolved stack for its routes, so it reads `laravel-std` too. `laravel-modules` and `vue-modules` print exactly what they did. On `laravel-std` the line `routes read from:` of `map_back` and the `contract` error name `routes/api.php and routes/web.php` instead of `Routes/*.php`.
- Checked: route extraction of every form above, `map_back {query: "orders"}` to `OrderController@store`, `contract {endpoint: "POST /api/orders"}` with `StoreOrderRequest`, stack detection, `go vet`, `go test -race`. On a real Laravel project without `app/Modules`, `map_back` found the 7 routes that name a controller (the 3 closures are left out by design). Not checked: `Route::prefix(...)->controller(...)->group(...)` chains, and string actions (`'X@m'`) of Laravel 7 and older.

## 0.7.29 — 2026-12-09

- **Regression fixed.** 0.7.28 refused any quoted name that began with a refused family, so `SELECT `lo_id` FROM orders`, `SELECT "lo_id" FROM orders` and ``WHERE msg = "pg_sleep"`` (a literal in MySQL), which main accepts, failed. A quoted name now counts as a family only when a `(` follows it (a call, comments between them included), as unquoted code already did; the exact list still holds between quotes.
- `pg_stat_reset` and `pg_stat_reset_*` are refused (they erase server statistics).
- `Quote` doubles the engine's quote character inside the name (defence in depth: names already pass `ValidName`).
- Checked: guard and `Quote` tables, `go vet`, `go test -race` on `internal/db`, `internal/code`, `internal/check`. Not checked: a live PostgreSQL.

## 0.7.28 — 2026-12-09

- **Guard bypass closed.** Quoted names were read with a regex over the raw statement, so a `"` inside a literal or a comment shifted the pairs and `SELECT '"', "pg_sleep"(10)` passed. Names between quotes now come out of the same pass that blanks literals and comments, per engine (MySQL, SQLite, PostgreSQL).
- **More PostgreSQL functions refused**, bare, quoted or with a schema (`pg_catalog.x`): `pg_ls_*`, `pg_stat_file`, `pg_read_*`, `pg_file_*`, `pg_reload_conf`, `pg_rotate_logfile`, `pg_promote`, `pg_switch_wal`, `pg_create_restore_point`, `pg_log_backend_*`, and the SQL-running `query_to_xml*` and `cursor_to_xml`.
- **`check` and `code rows` on PostgreSQL.** They wrote backticks and `?`; they now quote identifiers and number placeholders through the dialect. `Params` also leaves a `?` inside a `'…'` literal or a `"…"` identifier as text.
- Checked: guard and `Params` tables, `go vet`, `go test -race` on `internal/db`, `internal/code`, `internal/check`. Not checked: a live PostgreSQL (none on this machine); the CI `postgres` job is the check for `check` and `code rows`.

## 0.7.27 — 2026-12-09

**The SQL guard also reads PostgreSQL.** `query` on `postgres://` is read under PostgreSQL's rules; MySQL and SQLite keep the pair of readings they had.

- **Changed:** `CheckSQLFor(driver, sql)`: for `postgres` the text is read as PostgreSQL reads it (`$$…$$` and `$tag$…$tag$`, `E'…'` with backslash escapes, nested `/* */`, `#` as an operator, `U&"…"` refused). Elsewhere, and for `CheckSQL` (used by `code rows` and `code snap`), it is still MySQL and SQLite at once.
- **Refused in every reading:** `WITH` ending in `MERGE`, `FOR NO KEY UPDATE` and `FOR KEY SHARE`, `EXPLAIN ANALYZE` (also on MySQL: it runs the statement), and the functions `pg_read_file`, `pg_read_binary_file`, `pg_ls_dir`, `lo_*`, `dblink*`, `set_config`, `nextval`, `setval`, `pg_advisory*`, `pg_try_advisory*`, `pg_terminate_backend`, `pg_cancel_backend`, `pg_sleep*`. `COPY` was already refused by the first-word list. The session also sets `standard_conforming_strings=on`.
- **Changed:** `code snap` and `code rows` (leftovers) read the statement under the guard of the source's engine (`Source.Check`), and `check`, `snap` and `rows` open their transaction read-only on PostgreSQL too (`db.For(driver).ReadOnly()`). Before, a postgres source passed `SELECT $$ ' $$, pg_advisory_lock(1) -- '` through the blind guard.
- **Checked:** `go vet`, `go test -race`, a table of attacks and of reads that must pass. **Not checked:** against a live PostgreSQL.

## 0.7.26 — 2026-12-09

**`query` (and what reuses `internal/db`: `check`, `code fields/rows/snap`) opens `postgres://` and `postgresql://` URLs.** MySQL and SQLite print and run exactly what they did.

- **Changed:** `internal/db/dialect.go` holds what differs per engine (catalog queries for the column and table hints, `code fields`, identifier quoting, placeholders, read-only). The session sets `default_transaction_read_only=on` and `statement_timeout` 15 s, and each query runs in `BEGIN READ ONLY`. A tenant is a PostgreSQL schema: the server sets `search_path` to the quoted name (`"` doubled); the user's statement never does. New dependency: `github.com/jackc/pgx/v5` (stdlib driver).
- **Changed:** failures with SQLSTATE 28P01/28000 (access refused), 42P01 (no table) and 42703 (no column) get the same «Next:» and hints as MySQL's. A malformed PostgreSQL URL says nothing of the URL, which carries the password.
- **Checked:** `go vet`, `go test -race`, the password never shown for an unreachable or malformed URL. **Not checked:** anything against a live PostgreSQL (none here; the CI job `postgres` runs the tests with `WEBSCOPE_TEST_PG`). The guard still reads only MySQL and SQLite rules until 0.7.27, so do not point webscope at PostgreSQL with a user that can write before that version.

## 0.7.25 — 2026-12-09

**`map_back` and `map` answer on any stack through a generic adapter, marked as an estimate.** Output for Laravel modules + Vue modules is unchanged (checked byte for byte on a real project).

- **Changed:** `internal/code/generic.go` reads routes by text: Express/Koa, Nest, FastAPI/Flask, Django `urls.py`, Spring, .NET attributes and Laravel `routes/*.php`; and front calls: `fetch`, `$fetch`/`useFetch`, `axios.<verb>` (and `axios.create` instances), `http.<verb>`. Each line ends with `(estimate)` and the header says it is a text estimate. `map_back` with a generic backend lists routes with `file:line` and the front calls that reach them; it names no controller, service or table.
- **Default decision:** `contract`, `flows` and `cases` with a generic stack answer `Failed: <action> needs an exact adapter; detected <back>/<front>. Next: map / map_back give the estimate.` They are not estimated, because a wrong guess about validation rules is worse than none.
- **Changed:** `consumers` and `fields` read the file extensions of the detected backend; for a generic one the column also matches `.column`. `fsx.SourceFiles(root, exts)` is new; `PHPFiles` wraps it. `fsx.BuildDirs` (matched case-sensitively, so a module called `Target` stays) skips `.venv`, `venv`, `__pycache__`, `obj`, `target`, `dist`, `.next`, `.nuxt` and `build`.
- **Checked:** `go vet`, `go test -race ./...`, golden output of `map`, `map_back`, `contract`, `flows` and `cases` equal to 0.7.23. **Not checked:** a real project on each framework; only small samples.

## 0.7.24 — 2026-12-09

**`code` detects the stack and dispatches through adapters.** No tool prints anything different for Laravel modules + Vue modules; `code(doctor)` gains a `Stack:` line.

- **Changed:** `internal/code/stack.go` has the `Backend` and `Frontend` interfaces and `Detect(root)` by marker files (artisan, package.json dependencies, pyproject, csproj, pom.xml, build.gradle…). `WEBSCOPE_STACK=<back>/<front>` forces the adapters. With no marker the Laravel/Vue adapters stay, so a tree without `artisan` or `package.json` keeps its old answers.
- **Checked:** `TestDetectStack`, golden output equal to 0.7.23. **Not checked:** the test was never seen red: before the change the test file did not compile.

## 0.7.23 — 2026-11-26

**`migration-parity` says how to find the legacy folder of a module.** No tool prints anything different.

- **Seen:** running the steps on a real module, the first `code legacy` call failed because the folder guessed was not the legacy one; the answer listed the folders and the right one was found by searching for the table name.
- **Changed:** step 2 of `skills/migration-parity/SKILL.md` says the `path` is relative to `WEBSCOPE_LEGACY` and how to find the folder.
- **Checked:** `go test` on the root package. **Not checked:** that Claude now finds the folder faster.

## 0.7.22 — 2026-11-26

**The four skills share one rules file and stop overlapping.** No tool prints anything different.

- **Seen:** `module-flows`, `screen-audit` and `migration-parity` each repeated the same rules (read only, `ZZ_` rows, no row values, one agent drives Chrome, `page(load)` after each navigation); `migration-parity` steps 3 and 4 repeated `screen-audit`; the descriptions of `screen-audit` and `migration-parity` both claimed "compare old and new screen"; one `screen-audit` bullet nested parentheses three deep.
- **Changed:** the shared rules live in `skills/common-rules.md` and the skills link to it; `migration-parity` step 3 now loads `screen-audit`; each description says when not to use the skill; the `shape`/`parity` bullet became three numbered steps.
- **Checked:** `go test` on the root package (plugin version equals `main.go`), line counts (all skills under 50 lines) and a selection test: a Haiku agent saw only the four descriptions and 12 requests written by us; 11 of 12 went to the expected skill, and the miss (compare the JSON two forms send) led to the `screen-audit` description naming the fields one action sends.
- **Not checked:** real use. The test is a proxy (descriptions only, our own prompts, one run, not repeated after the fix); whether Claude picks the right skill in a real session was not measured.

## 0.7.21 — 2026-11-25

**One release that merges two lines of work: the audit and frame line (`clipped`, `overflow`, port wildcard, PDF download, `page(frame)`) and the measuring line (clear failures, `code(doctor)`, batch upload, `help` as an index, `WEBSCOPE_ACTIONLOG` and `scripts/score.py`).** They were developed apart as 0.7.20 to 0.7.23 and 0.7.21 to 0.7.22, with clashing numbers; none was released, so they ship together as 0.7.21 on top of 0.7.20 (the table-and-short-404 fix).

What each part did, with its own evidence, follows.

### `page(audit)` reports controls cut off by a container (`clipped`) and content wider than its box or the window (`overflow`) (audit and frame line)

What was seen that made it necessary: in an invoices E2E at 360 px, `audit` said nothing about four buttons cut off in a dialog nor about a 516 px document inside a 354 px frame with `overflow: hidden`. The cause: `covered` dropped any control outside the box of a container with `overflow` other than `visible` as «scrolled out of view», and width was never measured.

Now (changed output of `audit`, and its «No findings» line names the new checks):
- `clipped (N)`: a control that less than half shows through an ancestor with `overflow: hidden` or `clip`, so nobody can reach it. `auto` and `scroll` containers are reachable and still not reported. Skipped: `aria-hidden` and `inert` parts, `visibility: hidden`, containers closed to zero size (accordions), controls moved by a transform on a box between them and the container (carousels), and absolutely placed boxes the container does not hold.
- `overflow (N)`: a `hidden`/`clip` box whose `scrollWidth` is more than `clientWidth + 1` (outermost box only), a same-origin iframe whose document is wider than its frame and does not scroll, and the page when it is wider than `innerWidth`. Skipped: `text-overflow: ellipsis`, form controls, boxes whose class or `aria-roledescription` says carousel/slider/swiper/slick/marquee/ticker, and boxes with a transformed child.
- Docs: `leftovers` already takes `prefix` (`"ZZ"`), now in `docs/usage.md`; `docs/patterns.md` gets the new finding and says that webscope's answers must not use key names like `token`, `secret` or `password` (Claude in Chrome blocks them).

How it was checked: `auditclip_test.go`, in a real Chrome. Failed first: a 360 px dialog with four cut buttons, a 516 px document in a 354 px div and in a 354 px iframe, and a page of 2000 px gave «No findings». Healthy cases that must stay clean: a scrolling container with buttons beyond its edge, an `aria-hidden` carousel, a carousel with a transformed track, an ellipsis box, a box that fits and a collapsed box. `tools/list` 1653 bytes (unchanged, old handshake, whole line).

Not checked: the real invoices screen at 360 px (no access to that app); a real Vuetify dialog or carousel; the absolute-position rule and iframes of another origin (the latter are skipped, by design).

### `WEBSCOPE_APP_URL` accepts a port wildcard for the local machine: `http://localhost:*` and `http://127.0.0.1:*` (audit and frame line)

What was seen that made it necessary: in the invoices E2E the app of the branch ran on port 5180, and `payloads` and `simulate` were refused because the variable named another port; the fix was to edit the variable and restart the server each time.

Now: those two exact strings, written by the human in the variable, let the listener answer a tab of any port of that host (1 to 65535, or none) and stop the helper from warning about it. Any other wildcard (`http://other.example:*`, `https://localhost:*`, `http://*`, `*`) is ignored, as is any host that only looks like localhost (`localhost.evil.com`, `evil.localhost.example`). The agent still cannot add origins at run time. Changed output: none (the refusal message lists the wildcard as written).

How it was checked: `origins_test.go`. 6 origins accepted and 18 refused (the three attacks above, other scheme, other host, junk ports, userinfo, other wildcards); the HTTP listener answers 503 to `http://localhost:5180` and 403 to the look-alikes; in a real Chrome a 127.0.0.1 tab under `http://127.0.0.1:*` gets no warning and under `http://localhost:*` it does. `tools/list` unchanged.

Not checked: Claude in Chrome with a real branch app on 5180; IPv6 `[::1]` (not accepted).

### `page(download)` describes a PDF: pages, whether it has text, and its title (audit and frame line)

What was seen that made it necessary: in the invoices E2E the downloaded PDF had to be intercepted by hand to know what it held; `download` said only «type pdf».

Now (changed output of `download {wait:true}` for a PDF): an extra line `pages: 2, text: yes, title: <title>`. Pages count `/Type /Page` and not `/Type /Pages`; `text` looks for a text operator in the page content; the title is the `/Title` of the document (an outline entry, which has a `/Parent`, is skipped), decoded from a literal, hexadecimal or UTF-16 string and cut at 80 characters. Standard library only: the Flate streams (page content, object streams of PDF 1.5) are inflated, within limits (4 MiB a stream, 32 MiB and 3000 streams a file, 16 MiB a file). What sits in a stream that cannot be decoded (another filter, encryption) is said as `pages: not read`, `at least N`, `text: not read` or `title not read`, never as zero or «no title».

How it was checked: `pdf_test.go` with built fixtures (2 pages with a `/Pages` node and `/Type/Page` without spaces, a title with escaped parentheses; an image-only page with no title; a hex UTF-16 title; a zlib content stream; a zlib object stream; a PDF 1.5 object stream under ASCII85+Flate that is not decoded; an encrypted one) and the download flow end to end. Also two PDFs that Chrome itself printed (2 pages, accents in the title; one image-only page): `pages: 2, text: yes, title: Factura número 7 ñandú` and `pages: 1, text: no, title: Solo imagen`. `tools/list` unchanged.

Not checked: PDFs from other producers (Word, wkhtmltopdf, Dompdf, which the invoices app may use), scanned PDFs with an invisible text layer, and a file over 16 MiB.

### `page(frame, {width})`: `audit` or `state` at a phone width, inside a same-origin frame (audit and frame line)

What was seen that made it necessary: in the invoices E2E there was no way to see the screen at 360 px; `resize_window` did not change `innerWidth`, and the check was done by hand with an iframe.

Now: `frame {width, run?, selector?, keep?}` mounts the current address in an iframe of the same origin at `width` px (200 to 2000), loads the helper inside it, waits until its text has stayed still for 600 ms (15 s at most to load, 10 s to draw), and runs `audit` (or `state`) there. The first line says the width and the size of the window inside; the rest is the action's answer. The frame is removed after the run unless `keep: true`; `{close: true}` removes a kept one. It runs in a sandbox without `allow-top-navigation`, so a page that tries to leave its frame cannot take the tab with it. An app that refuses to be framed (`X-Frame-Options`, `frame-ancestors`) or answers from another origin fails with `Failed: … Next: resize the browser window to N px by hand and run audit there.` No new tool and no change to `tools/list`: `frame` is an action of `page`, listed in `page(help)` (whose text now also names the PDF summary of 0.7.22). A batch can run it.

How it was checked: `frame_test.go`, in a real Chrome, on a page whose layout breaks below 550 px. Failed first (`frame is not a function`). Then: in a wide window `audit` says no findings; `frame {width:360}` finds `clipped (2)` and `overflow (1)`; `frame {width:500}` gives exactly what a Chrome window opened at 500 px gives (Chrome does not open a window narrower than about 500 px, so 500 is the narrowest comparison possible, not 360); a page served with `X-Frame-Options: DENY` fails with `Next:`; a width of 50 fails with `Next:`; `keep` leaves a frame of the width asked and `close` removes it. 4 runs in a row, same result.

Not checked: a real app (Vue, Vuetify, a router, a login) inside a frame; an app whose `Content-Security-Policy` forbids the helper script inside the frame (it fails with `Next:`, by code, not seen); a frame taller than the window; media queries on height.

### A failed call says what is wrong and what to do, `code(doctor)` checks the setup in one call, `upload` runs inside `page(batch)`, and `check` compares sent against stored even when the read was cut (measuring line)

What was seen that made it necessary: 508 calls of real sessions on a large web project, 182 of them failed (36 %). The causes that repeated: the helper could not load (about 115: a page policy, a dead listener and an older helper, all said as «its security policy or the listener» with `Next: page(load)`, which loads the same script); the database (44 of 245 `query` calls: `WEBSCOPE_DB_URL` empty, port refused, user refused, all told as «fix the statement»); `check` refusing the whole comparison for a cut read (7 of 10); `code(query)` and similar (the action of another tool); and `upload` refused inside a batch.

Now:
- New `code(doctor)`: reads each `WEBSCOPE_` variable (set or not, and what it points at), runs `SELECT 1`, checks the folders and the app address, lists up to 4 tenants, and ends with one `Next:`. It reads only and never prints a password.
- The helper that cannot load says which: `Failed: the page's security policy (CSP, <directive>) blocked the helper script…` (and does not send the model back to `page(load)`), or `…the helper script did not arrive and no page policy blocked it, so the webscope listener did not answer…` (with `page(load)` and `code(doctor)`).
- Database failures read by cause: URL missing or malformed, nothing answers at the address, user refused; each points at `code(doctor)` and none blames the statement.
- `code` with an action of another tool (`query`, `sql`, `check`, `state`, `click`, `load`, `fill`, `open`, `upload`, `payloads`) says which tool to call. An error that already carries a `Next:` no longer gets a second one in `code` and `page`.
- `page(batch)` accepts `upload` steps (the file is prepared in Go before the snippet runs; a failed one is named `batch step N`). The path error lists the allowed folders.
- `check` with a read that was cut when captured no longer fails: it compares sent against stored and says `read NOT VERIFIED` with the cut mark, in the headline and at the end; `verify` sees that check as unsure, not as a full pass. A sent body that was cut is still refused. The tool contract changed here, so a client that read the old refusal sees a result instead.

A read of the code before the commit found three things that were fixed with a red test each: an unrelated policy violation (an image) was blamed for the helper (only `script-src*` counts now, with a short wait for a late event); error 1044 (a database the user may not open) was told as a wrong password and a read that timed out as an unreachable host; and files prepared by a batch stayed in memory when a later step failed.

How it was checked: tests written red first (`TestFailureNamesTheConnectionProblemAndPointsToDoctor`, `TestDoctor*`, `TestCodeWithTheActionOfAnotherToolNamesThatTool`, `TestBootUnderAScriptPolicy…` and `TestBootWithNoListener…` in real Chrome with a `Content-Security-Policy` header, `TestBatchRunsAnUploadStepAmongOthersInOneSnippet` in real Chrome, `TestCheckRefusesWhatItCannotCompareHonestly` rewritten for the cut read).

Not checked: `code(doctor)` against a real MySQL (tested with SQLite and with a closed port); the CSP message on an app with its own policy; the older-helper case, which still needs a reload (the helper is not reconnected without one; see `docs/plans/2026-11-24-fewer-failures.md`).

### `page(help)` is an index of four topics, and the log of calls says the size of each answer and the cause of each failure (measuring line)

What was seen that made it necessary: in real sessions `page(help)` was called 21 times and each time returned the whole text (7219 bytes); and the log could say that a call failed but not why, so no version could be shown to fail less.

Now:
- `page(help)` returns an index of 9 lines (855 bytes; the `screen` topic is 3544) with the four topics `screen`, `network`, `audit` and `proof`; `page(help, {topic})` returns the lines of that group, the same text as before. An unknown topic lists the valid ones.
- Each line of `WEBSCOPE_ACTIONLOG` ends with `bytes=<n>` (the size of the answer) and, when the call failed, `err=<slug>`: `db_env`, `db_conn`, `db_perm`, `tenant_missing`, `body_cut`, `bad_action`, `upload_path`, `env` or `other`. The slug is chosen from the text and the text is not written. A client that read the old line (`… ok 3ms`) gets the same prefix, with more at the end.
- New `scripts/score.py <log>`: success rate, failures by cause, the share caused by a setup or a wrong call, bytes of an ok answer, calls to `help`.

How it was checked: tests written red first (`TestHelpWithoutATopicIsAShortIndexOfTheTopics`, `TestEveryActionOfPageIsDocumentedInATopic`, `TestErrKindSortsAFailureIntoAFixedSlugWithoutKeepingItsText`, `TestTheCallLineCarriesTheSizeOfTheAnswerAndTheKindOfTheFailureNeverTheText`); the built server run over MCP stdio wrote five real lines and `score.py` read them (2 ok, 3 failed: `bad_action` 2, `db_env` 1), and a fabricated log with old lines too; `tools/list` measured by the conformance test.

Not checked: the baseline of the large project (64 % ok in the 508 calls read by hand) was not recomputed with `score.py`, because those sessions ran before the log had slugs; the next real session gives the first measured number. Failures of the helper inside the page are not in the log.

## 0.7.20 — 2026-11-17

**`page(read)` on a table reads rows of cells separated by ` | `, and `page(state)` recognises a short error page and points to `page(open)`.**

What was seen that made it necessary: testing the Conecta front, `read {selector:"table"}` returned `ID Servicio Servicio Inglés Venta…` with no cell boundaries, so the columns had to be guessed; and a screen opened by typing the address without the tenant prefix showed «No pudimos encontrar la página que buscas», which `state` did not call a 404 (the check looked only at the title and headings, and only for «404», «not found» or «no encontrada»).

Now:
- `read` on a `<table>` gives one line per row with `' | '` between cells; any other element reads as before.
- `state` also calls a page a 404 when its whole text is under 300 characters and says «no pudimos encontrar», «no podemos encontrar» or «could not find»; a long screen that mentions the words is not flagged. The hint now says to use `page(open {path})`, which adds the tenant prefix, and not to type the address by hand.

How it was checked: two new tests in real Chrome (`TestStateRecognizesAShortErrorPageWithoutHeadingsAndPointsToOpen`, `TestReadOfATableSeparatesCellsAndRows`), written red first; `go vet ./...` and `go test -race -count=1 ./...` pass.

Not checked: other apps' 404 texts in languages other than Spanish and English; a table inside a shadow root.

## 0.7.19 — 2026-11-12

**webscope installs as a Claude Code plugin, has a conformance test per MCP revision, and its tools carry a title and `openWorldHint`.**

What was seen that made it necessary: installing meant building by hand and typing a long `claude mcp add`; and nothing in the tests pinned the MCP revisions the server answers (the SDK serves five; revision `2026-07-28` removed `initialize`), the 4096-character cut of Claude Code, or the size of `tools/list` in the new revision, whose answer has more envelope.

Now:
- Plugin: `.claude-plugin/marketplace.json` and `plugin.json` (which holds the `mcpServers` entry: a `.mcp.json` at the repository root would also be read as the project's own MCP configuration and warn about `CLAUDE_PLUGIN_ROOT`), `bin/webscope-launch` (uses `WEBSCOPE_BIN`, else builds the binary from the plugin folder with Go and keeps it per version; writes only to stderr) and the four skills, moved from `.claude/` (not versioned) to `skills/`. Settings (`db_url` sensitive, `app_url`, `backend`, `front`, `legacy`) are plugin options; an empty one leaves its tool off. Decision and options: `docs/adr/0002-plugin-builds-the-binary.md`.
- Other agents: `AGENTS.md` and `docs/install.md` (Cursor, VS Code, Gemini CLI, Codex), each with its source and whether it was tried.
- Changed output of `tools/list`: every tool has a `title`; `query`, `check` and `code` have `openWorldHint: false`; the server no longer announces `logging` (deprecated in `2026-07-28`, no log messages are sent) nor `listChanged` on tools (they are fixed). `tools/list` went from 1476 to 1653 bytes (old revision) and from 1591 to 1763 (`2026-07-28`), both measured as the whole JSON-RPC line over stdio, envelope included (+177 each). With the test's base, the marshalled `tools/list` result, it went from 1551 to 1728. The 1441 given for 0.7.18 was another base and does not compare with these. 3 runs each of the stdio ones, same machine; the budget is 1800 in the test and 2500 in ROADMAP.

How it was checked: `conformance_test.go`. One test per revision of `mcp.SupportedProtocolVersions()` (client pinned to that revision, lists the tools, runs a `query`); raw JSON-RPC for the old handshake and for `server/discover` + `tools/list` of `2026-07-28` (and its `-32602` without `clientCapabilities`); the 4096 limit (https://code.claude.com/docs/en/mcp, read 2026-11-12); titles, `openWorldHint` and capabilities; the plugin version equal to `main.go`; the launcher with no Go prints nothing to stdout and names the next step. Narrowing `SupportedProtocolVersions` in `newServer` to `2026-07-28` makes the tests of `2025-06-18`, `2025-03-26`, `2024-11-05` and the raw old handshake fail; `2025-11-25` still passes because the SDK answers the legacy `initialize` with `2025-11-25` when the list has no handshake-era version (comment of `ServerOptions.SupportedProtocolVersions`, go-sdk v1.8.0). `claude plugin validate .` passes (warning: no icon). Installed in an isolated config dir, from the local marketplace and, after the push, from GitHub (`claude plugin marketplace add partprogramming09/webscope`: copied into the plugin cache, version 0.7.19, server connected): `claude mcp list` shows the server connected, an unset option reaches the server as an empty variable, a set one substituted, and the launcher answered a `query` over stdio. Building: 9.10, 7.63, 7.74 s with an empty build cache and modules downloaded; 14.36, 12.81, 12.87 s with the module cache empty too.

The launcher was attacked by a separate agent (spaces, quotes, newlines and dashes in paths; hostile `version` lines; two first starts at once; a build that fails). Fixed from it: a bad, relative or missing `WEBSCOPE_BIN` (a relative one made the launcher start itself in a loop) and an unwritable or relative `CLAUDE_PLUGIN_DATA` now say `Next:`; `go build` runs without `WEBSCOPE_DB_URL` and `GOFLAGS` in its environment, with a `mktemp` file instead of a predictable name; the guides no longer put the database URL on a command line or in a committed file (a security review of the packaging found it); a failed rebuild starts the cached binary of that version instead of nothing; the "source is newer" check watches `*.go` (not tests), `go.mod`, `go.sum` and the `.js` and `.md` files under `internal/` (embedded in the binary), and skips `node_modules`, `vendor`, `.build` and `.git`; after a failed rebuild it touches the cached binary so the next start does not build again; a failed `mv` of the new binary says `Next:`. A second review of this hardening found those gaps; each has a test (a fake `go` that fails plus a cached binary, and a non-executable `WEBSCOPE_BIN`). Known limits, not fixed: a binary planted in the cache folder is run as is (needs write access to that folder: `CLAUDE_PLUGIN_DATA`, which Claude Code sets outside the plugin folder, or `.build/` when it is not set, and `.build/` is in `.gitignore`, so a clone does not carry one); after a failed rebuild the cached binary of the same version keeps running on later starts, with a warning only on the first; a `.go` file with a future modification time makes it rebuild on every start (deduced, not tried); two first starts at once both build; starting it through a symlink fails with `Next:`; `find -quit` is assumed (macOS, GNU), so an old BusyBox never rebuilds.

Not checked: a model calling the plugin's tool (the isolated config had no login); Cursor, VS Code, Gemini CLI and Codex configurations (read from their docs, not run); Windows. Left out on purpose: `server.json` for the MCP Registry (needs a release with a `.mcpb`), a Codex plugin (format not read), Windsurf.

## 0.7.18 — 2026-11-11

**`page payloads` gives a mark and `after: N`: what a click made with the browser's own tool did can be read.**

What was seen that made it necessary: «what happened after the click» (the requests and the backend log lines) only came when the click was made by `page(click)` or `page(press)`. A click made with Claude in Chrome's own tools left the requests mixed with the earlier ones and no log lines at all. This is the first step of the plan to let `page` observe instead of drive.

Now:
- Every `payloads` answer but `index` starts with `mark N`, N the number of the last capture, before the `Interceptor:` warning when there is one.
- `payloads {after: N}` shows only the requests numbered above N (`no requests after #N (last is #M)` when none, not a failure) and, with `WEBSCOPE_LOG`, the error lines the log wrote since mark N was first given, whatever the status. A mark never given says `no log mark N: log lines not read` instead of reading the end of the log, and a log shorter than at the mark (rotated or cut) says so instead of passing old lines as new. With `after`, the header counts the requests after the mark, `Problems:` counts only those, and requests after the mark already dropped from the 50 kept are named (`requests #A to #B were dropped`). `after` that is not a whole number 0 or more fails; `after: null` is ignored.
- When the list is too long and is cut, the log lines are still shown after the cut (before, they were lost with it), also without `after`. An `index` that is not a whole number now fails instead of being read as the whole part.
- Changed output: `#N` is now a number that keeps growing for the life of the server. Before, it was the position among the 50 kept captures and moved when the oldest were dropped; `index` uses the same numbers, and an index already dropped fails with the range that is kept. `check` does not use these numbers and does not change.
- `page(help)` names `after` and the mark. `tools/list` stays at 1441 bytes (3 runs over stdio).

How it was checked: tests without Chrome for the mark line, `after` over 3 captures, the log lines since a mark (and not the ones before it), `after` past the last, 55 captures (the list starts at #6 and `index: 6` is the sixth that came), a mark never given and an `after` that is negative, a fraction or text. A review found that `Problems:`, the header and dropped captures still counted the requests before the mark, that a cut list lost the log lines, that a rotated log was read as new lines and that `after: null` failed; each has its test. The whole suite with Chrome: 343 tests.

Not checked: a real click with the browser's own tool followed by `payloads {after}` on the real app (that is the measurement of the next step). Known limits: a request still in flight when the mark is given is counted as after it; a log rotated and grown past the mark's size again is not detected, and its lines are shown as new.

## 0.7.17 — 2026-11-11

**New `code contract {endpoint}`: what the front sends to an endpoint against what its Laravel method validates.**

What was seen that made it necessary: to tell whether a form fits its endpoint, an agent opened four to six files (composable, TypeScript type, route, controller, FormRequest). `map` and `map_back` say where each piece is, not which fields each one carries. A field the rules do not declare is dropped by `validated()` without an error, which is the hardest case to find by hand.

Now:
- `contract {endpoint: "POST /api/orders"}` finds the route and method, reads the method's rules (FormRequest `rules()`, or an inline `validate([...])`) and, for each front call to that address, the fields it sends (object literal, a variable holding one, or a parameter with a TypeScript type, following `&` and `|`), in snake_case when the front's `package.json` has `axios-case-converter`.
- It prints only the differences: sent but not in the rules (dropped if the method reads `validated()`), required but not sent (`sometimes|required` is not required), near names, required but optional in the front type; `incomplete` names what it could not read.
- Rules also come from `$this->validate($request, [...])` and `Validator::make(..., [...])`. A FormRequest named in the method whose file is not found prints `rules X (file not found…)`, never «none».
- A front call counts for the route that would answer it (`'orders/main'` for `orders/{order}`, but not when `orders/main` has its own route). A `GET` or `DELETE` call says it has no body and compares nothing. When part of a body could not be read, the line says `(read incomplete)` and required rules show as «not in what could be read», never as «not sent».
- Types are looked up in the whole front folder; when a name is declared more than once, the declaration closest to the call wins, and two equally close ones are reported as incomplete.
- New output: the action is new, no existing answer changed. `code(help)` and the description of `code` name it; `tools/list` goes from 1431 to 1441 bytes (3 runs each over stdio).

How it was checked: unit tests for the rules reader, the front reader and the cross; an adversarial pass (18 failing tests at first: comments and heredocs read as code, `<`/`>` in values taken as brackets, a union member's `?` lost, exponential work on a diamond of types, a non-exact `package.json` key) and a review (a cycle of spreads overflowed the stack and killed the server; a declaration in another function hid a typed parameter), each fixed and pinned by a test (the fixes were checked by tests, not reviewed again; two low findings were left: `nullable` is read but not printed, and a type with an unclosed `<` is scanned to the end of its file); three fuzzers 20 s each; on the real Laravel + Vue app, five write endpoints (a FormRequest with a spread object, a FormRequest with a typed parameter passed as is, a FormRequest with a union of two types where one is an intersection, an inline `validate`, and a file upload sent as `FormData` to a route with parameters), each with its full answer fixed by hand before running: every line matched.

Not checked: scope beyond «the closest declaration before the call wins», grouped `use A\{B, C};`, a fully qualified request type in the signature, the database (columns may carry other names than the request; the service maps them), `GET` query parameters, `FormData` bodies (named as incomplete), rules built with `array_merge` (named as incomplete).

## 0.7.16 — 2026-11-05

**`code map_back` reads a request with its host and answers only the endpoint that request went to.**

What was seen that made it necessary: running 0.7.13–0.7.15 on the real apps (acme at `demo.localhost:5173`, acme-mobile at `localhost:8081`). `page(payloads)` prints `GET http://demo.localhost:8001/api/settings`, and `map_back` with that exact text answered «no module or route contains…». With `GET /api/settings` it worked but listed about 40 endpoints of the controller and every model, though only one endpoint had been captured.

Now:
- A request line may carry `http(s)://host[:port]` before `/api/`.
- A captured request (`/api/…` in the query) that fits a backend route (same method when given; `{param}` segments match any value, so `GET /api/quotes/42` finds `quotes/{}`) answers that endpoint only, with its controller line, service, models, tables and the front calls that reach it. Without a fit it answers as before. A query that is not a request is unchanged.

How it was checked: two new unit tests, red before the change (host; one endpoint for `GET /api/quotes`, `GET /api/quotes/42`, `PUT /api/quotes/approve/7`); `go vet` and `go test -race -count=1 ./...` green (229); then the rebuilt binary on the real acme backend.

Real run (rebuilt binary over MCP stdio, acme backend): `GET http://demo.localhost:8001/api/settings` answers one `api` line (`SettingsController@settings`, `SettingsController.php:25`); `tools/list` is 1389 bytes, 4 tools. The `model` lines are still many for `settings`, because that controller imports 23 models: they come from its code, not from the request.

What was not checked: a route whose parameter segment is mixed with text (`file-{id}.pdf`) does not fit and falls back to the wide answer; a captured request on a prefix the backend routes do not carry (`/api/v2/…`) also falls back.

## 0.7.15 — 2026-11-05

**`query` suggests the nearest table, says a write goes through the screen; `code map_back` takes a captured request and works without the front.**

What was seen that made it necessary: in the two sessions of 2026-11-04 (acme-mobile: 101 webscope calls, 21 failed; acme: 50 calls, 14 failed rows) the agent never used `page`, and lost calls on three things.
- A missing table (`tm_clientes`, `wm_tasks`, `tm_factura_items`, `tm_cotizaciones`, about 9 times) gave only «SHOW TABLES LIKE '%word%'», so the agent spent another call guessing names. Columns already had «Did you mean».
- `UPDATE tm_factura_detalle …` sent through `query` (twice) answered «fix the statement or the connection (WEBSCOPE_DB_URL)», which invites a retry.
- `code(map_back, {query:"GET /api/list/advisors"})` answered `WEBSCOPE_FRONT is not set` although an API address only needs the backend routes, and a query copied as `page` captures it (`GET /api/…`) found no route.

Now:
- An unknown-table error adds «Did you mean «table»?» (a few edits away, or the only table that contains it) and «Tables with prefix «xx_»: …» (up to 15) from the same database, before the existing hint.
- A refused write (a statement that starts with INSERT, UPDATE, DELETE, REPLACE, CREATE, ALTER, DROP, TRUNCATE, MERGE, CALL, GRANT or REVOKE, or a WITH that ends in a write) says «webscope never writes to the database: make the change through the screen (test rows start with ZZ_) and read the result with query». A typo such as `SELEC` keeps the generic text.
- `map_back` drops a leading `GET|POST|PUT|PATCH|DELETE` and `/api/` and any query string, so `GET /api/quotes?page=2` means `quotes`. Without `WEBSCOPE_FRONT` it answers with backend routes only and says so in one line instead of failing.

How it was checked: three new unit tests, each red before the change (tables: SQLite fixture; write text; map_back without front and with request lines); then the built binary over real MCP stdio with a SQLite database and the acme backend folder: `tm_client` gave «Did you mean «tm_clients»?», `UPDATE` gave the new text, `tools/list` is 1389 bytes; `map_back {query:"GET /api/list/advisors?x=1"}` with no front on the acme backend gave `api GET list/advisors -> SettingsController@advisors  …:267` and the one-line notice. `go vet` and `go test -race ./...` pass.

What was not checked: the MySQL branch of the table list (`information_schema.TABLES`) ran only through its query text, not against MySQL; the map_back answer with the front set, in the real acme app, was not repeated (only its unit test).

## 0.7.14 — 2026-11-03

**`state`, `find`, `click` and `audit` read a react-native-web `Pressable` as a button.**

What was seen that made it necessary: on the web build of the acme mobile app (Expo, react-native-web, `http://localhost:8081/select-profile`), the screen showed its texts and two options, but `page(state)` listed no button or text, `page(find, {regex:"freight|importador|perfil"})` answered `No field, button or text matches`, and `page(audit)` answered `No findings` while the page had 0 elements with `role=button`. A react-native-web `Pressable` is a `div` with `tabindex=0`, a pointer cursor and no `button` tag or role. `click {text}` worked, through its fallback to a plain element.

Now an element with `tabindex="0"` and `cursor: pointer` counts as clickable, in the same place as `button`, `a` and `[role=button]`. A focusable element without a pointer cursor (a scroll region, for example) is not one. Those pressables appear in `state` and `find` with a ref, `click` finds them as buttons, and `audit` reports one with no text as `no name`.

How it was checked: the new Chrome test (two pressables, one without text, and a focusable scroll region) fails without the change on the three answers and passes with it; `go vet` and `go test -race -count=1 ./...` pass. On the real mobile web app (`/select-profile`) `state` listed `Buttons: Soy freight forwarder … | Soy importador o exportador …` and `find` returned `b1` and `b2` as buttons, where before it answered that nothing matched.

What was not checked: `audit` on that screen still says `No findings`, which is right (both options have text), but an unnamed pressable was only checked in the test. It does not help a native build (simulator or device): `page` only reads a page in Chrome.

## 0.7.13 — 2026-11-03

**`code rows` with a column that does not exist lists the real columns, as `snap` and `query` do.**

What was seen that made it necessary: 0.7.12 said that the SQL errors of `snap` and `rows` end like those of `query`, but `rows` reads through another function (`readTx`). On the real acme app, `code rows {table:"configuraciones", …, key:"nombre"}` still answered `Unknown column 'nombre' in 'where clause'. Next: code(help) lists the actions.`

Now `readTx` gives its SQL errors the same text as `snap`: the columns of the table and the `Next:` of a missing column or table.

How it was checked: the new test of `rows` with a missing column fails with the 0.7.12 code and passes now; `go vet` and `go test -race -count=1 ./...` pass.

On the real acme app (tenant `demo.localhost`, server reconnected) `code rows` with `{nombre:"x"}` as `a` answered `Unknown column 'nombre' in 'where clause'. Columns of the tables in FROM/JOIN: configuraciones(id, configuracion, tipo, valor, icon, group, params). Next: that column does not exist: code(fields {table}) or SHOW COLUMNS FROM table lists the real ones`.

What was not checked: nothing else here.

## 0.7.12 — 2026-11-03

**A cut `state` says that `max` counts characters, `code` shows the real columns on a SQL error, and the guard says why it refuses a leading «(».**

What was seen that made it necessary (a real session on the acme app, 2026-11-03):
- `page(state)` with `max:40` showed no field and said `9 more lines not shown … kept whole for page(result)`. `max` counts characters, and the cut lines are never kept, so `page(result)` answered `no answer is kept`. The model had read `max` as a number of lines.
- `code snap` with a column that does not exist answered `Next: code(help) lists the actions.`, while `query` lists the real columns of the tables for the same error.
- `(SELECT …) UNION ALL (SELECT …)` was refused with `must start with SELECT … not "("` and no reason.

Now:
- A `state` cut by `max` says `max counts characters (N now), raise it`, without the pointer to `page(result)`; `page(help)` says that `max` of `state` and `read` is characters.
- Errors of the SQL that `code` runs (`snap`, `rows`) end like those of `query`: the real columns or the tenant hint, and the `Next:` of a missing column or table. Other `code` errors keep `Next: code(help) lists the actions.`
- A statement that starts with «(» is refused saying that SQLite rejects a parenthesized SELECT and what to do: drop the parentheses or wrap each part in `SELECT * FROM (…) t`.

How it was checked: the new snap test failed with the old text (`Next: code(help)`) and passes now; the `state` and guard tests assert the new texts; `go vet` and `go test -race -count=1 ./...` pass, including the Chrome tests of `page`.

On the real acme app (tenant `demo.localhost`, server reconnected) `code snap` with the column `nombre` answered with `Columns of the tables in FROM/JOIN: configuraciones(id, configuracion, tipo, valor, icon, group, params)` and the `Next:` of a missing column, and `query` with `(SELECT 1) UNION ALL (SELECT 2)` answered with the new reason.

On the real acme app (`/demo/configs/services`, server 0.7.13), `page(state, {max:40})` answered `(… 8 more lines not shown: max counts characters (40 now), raise it)`, with no pointer to `page(result)`.

What was not checked: `rows` was not run against a missing column in this version (0.7.13 fixes it).

## 0.7.11 — 2026-11-01

**`upload` does not call an input that the app emptied after reading it «0 files».**

What was seen that made it necessary: `upload` on a real file input of the app (bulk upload of clients, `/crm/contacts/clients/bulk-upload`) worked: the app read the file, went to its mapping step (`Cambiar Archivo`, `Importar Contactos`) and sent no request. But the answer said `it now holds 0 file(s)`, because the app empties the input once it has read the file; that reads as a failure.

Now, when the input holds no file after the events, the answer says `the app emptied the input after reading it, as many do` instead of a count; with a file still in the input it says `it holds N file(s)` as before. Nothing else changes.

How it was checked: the Chrome test of `upload` got a case with a page that clears the input in its `change` handler, which fails without the change; the suite passes with `-race`. On the real app (the same screen) the new text came out: `attached ZZ_contactos.csv (40 bytes) to the file input «no name»; the app emptied the input after reading it, as many do`, with no request and the `Importar Contactos` step on screen.

What was not checked: nothing else here. The «Importar Contactos» button was not pressed: nothing was sent or saved.

## 0.7.10 — 2026-11-01

**The server writes one line per call with its action, and one line per action the helper ran with the kind of answer it gave.**

What was seen that made it necessary: a colleague read the log of the MCP server for a day (441 calls, 45 failures) and found it holds only `Calling MCP tool`, `completed` and `failed`: the action of `page` and `code`, and the soft answers (`No effect seen`, `nothing to click`), which are what shows where a tool is hard to use, were not in it.

Now the server writes, on stderr (which the client keeps in the log of the server), one line per call: `webscope: call <tool> <action> ok|failed <n>ms`, with the action for `page`, `code` and `check` and `-` for `query`. And the helper tells the listener, after each action it runs in the page, what kind of answer it gave, from a fixed list: `failed`, `no_effect`, `nothing_to_click`, `not_found`, `click_on_disabled`, `repeated_confirmation`, `form_disabled`, `interceptor`, `fetch_wrapper`, `still_pending`, `new_alerts`, `new_errors`, `cut` (or `ok`); the listener writes `webscope: event page <action> <note>` for each. The client does not keep these lines: on the real run its log held the start-up line of stderr and none of the per-call lines. So, when `WEBSCOPE_ACTIONLOG` names a file, the same lines are also appended there, each with a UTC time (the file is created with mode 600; the variable is optional). A word that is not in the lists is dropped, and a request without the token is refused as every other route. Arguments, field values, SQL, table names, answers and the text of the page are never written. A step of a `batch` writes its own event. New route `/event` of the listener.

How it was checked: three new tests that fail without the change (a call that fails with an argument `Ana` leaves one line with tool, action and result and not the value; a Chrome test where `click` of a button that does not exist and `state` leave `click failed`, `click nothing_to_click` and `state ok` and not the text that was typed; the route writes only listed words and only with the token); the suite passes with `-race`.

On the real run with `WEBSCOPE_ACTIONLOG` set: the file held `call page download failed 1007ms`, `call code snap failed 3ms`, and, for a `click` of a button that does not exist and a `state` in the real app, `event page click failed`, `event page click nothing_to_click` and `event page state cut`, each with its time and no text of the call.

What was not checked: nothing else. Seen on the real run: the log of the client (`mcp-logs-webscope-core`) keeps `stderr: webscope 0.7.x` at start-up only, so stderr alone does not give the lines.

## 0.7.9 — 2026-11-01

**`page upload` attaches a file from an allowed folder to an `<input type=file>`.**

What was seen that made it necessary: a colleague had no way to choose a file in an `<input type=file>` and built a `File` by hand in the page with `DataTransfer`.

New action `upload {path, field|ref|css?}`. The server reads the file and keeps it under a random id; the snippet it returns makes the helper fetch it from the listener (once, with the token and from the app's origin only), build the `File` with its name and type, put it in the input with `DataTransfer` and fire `input` and `change`, then report what the click-like step caused, as `click` does. The input is named by `field` (label, name, id or aria-label), by `ref` (`f<N>` from `find`), or by `css`; with only one file input on the page none is needed, and a hidden input (as most libraries draw it) is found. The file must sit under `WEBSCOPE_UPLOADS` (folders separated by commas) or, when that is not set, under the system temp folder or `/tmp` (symlinks resolved, so a link out of the folder is refused); it must be a regular file of at most 5 MB, and a hidden file (so `.env*`) is refused. It only chooses the file: the save button is not pressed, and nothing is written to the database. It cannot run inside a `batch`. The answer of `page(help)` lists it; the new environment variable is optional.

How it was checked: two new tests (a Chrome test where a hidden file input's `change` handler receives the name, the type and the bytes, by field and with no name; refusals for a path outside the folder, a symlink out of it, a hidden file, a file over 5 MB, a missing file and no path); the suite passes with `-race`, and `tools/list` stays within its size.

On the real app (`demo.localhost`): the helper fetched a file from the listener and attached it to a hidden `<input type=file>` that I put in the page (the app has no harmless screen with one that I found), and the page's `change` handler received the name, the 8 bytes and the type; the input was removed and nothing was saved.

What was not checked: a file input of the app itself; several files in one input; a drop zone that is not an `<input type=file>`.

## 0.7.8 — 2026-11-01

**`query` suggests the nearest column of an unknown one, and `snap` names the columns that could be the key when one repeats.**

What was seen that made it necessary: a colleague's report of 26 failed `query` calls in a day, almost all columns or tables that were guessed, and a `snap` that stopped with `the key t is not unique`. The error already listed the real columns; it did not point at the likely one, and for a repeated key it did not say which column could be the key.

Two changes, both only in error text. An unknown column (`Error 1054`, SQLite `no such column`) now starts its column list with `Did you mean «col»?` when a column of the tables in FROM/JOIN is within a few letters of the one written (up to the larger of 2 and a quarter of its length, and fewer than its whole length), or is the only one that contains it or is contained in it; with no close column nothing is suggested. `snap` with a key that repeats now adds `Candidate keys in this result (all different): …` (up to five columns whose values are all different and not empty), or, if no single column is, `No single column is unique; together these are: key "a,b"`, or says that no column or pair of columns of the result is unique and to compare by `COUNT(*)`. The statement is read-only as before; nothing is written. The report named `code(rows)`, but the message is the one of `snap`.

How it was checked: two new tests that fail without the change (the suggestion for `nmae`, `codee` and `name_x`, and none for `zzzzzz`; the three candidate-key answers); the suite passes with `-race`.

On the real database (`acme`, `users`): `SELECT emial FROM users` answered `Did you mean «email»?`; `SELECT nmae FROM users` suggested nothing (no column is close), as designed.

On the real database: a key `t` that repeats while `id` is different answered `Candidate keys in this result (all different): id`; two results whose rows are all duplicated answered that no column or pair is unique.

What was not checked: the pair answer on the real database.

## 0.7.7 — 2026-11-01

**`page download` says why no file came: partial file, newest file, last file seen, and what Chrome is set to.**

What was seen that made it necessary: a colleague's report of 7 failures of `page download` in a day, all `no file appeared in ~/Downloads within 10-20 s`, with nothing in the answer to tell a click that never ran from a download Chrome was waiting to place.

Now the failure keeps its first sentence and adds what can be known: a `.crdownload` in the folder (Chrome was still writing: wait longer); the newest file there and its age in minutes; the last file this session saw appear (from `page(download, {report:true})`); and, from the `Preferences` file of each Chrome or Chromium profile on this machine, a profile that asks where to save each file (`download.prompt_for_download`) or whose `download.default_directory` is not the watched folder. Only those two keys are read from `Preferences`; nothing else of it is read or printed. The folder itself was already named. A failure with none of these facts reads as before.

How it was checked: a new test that fails without the change (a partial file, an older file, a profile with `prompt_for_download` and another folder, and a secret in another key that must not appear); the suite passes with `-race`.

On the real machine: `page download` with no click answered with the folder and `The newest file there is Reporte_usuarios_2026-10-31.xlsx, 419 min old`; no Chrome profile was reported as asking where to save or saving elsewhere.

On the real machine with a `.crdownload` put in the downloads folder for the test (and removed): the failure said `A partial download is there (ZZ_parcial.xlsx.crdownload): Chrome was still writing it, so wait longer`.

What was not checked: a profile that asks where to save, on the real Chrome (only in the test); profiles outside the standard folders on macOS and Linux; Windows.

## 0.7.6 — 2026-11-01

**`find` reads a text written as /A|B/ as a regular expression and says when a `|` was searched as plain text.**

What was seen that made it necessary: a colleague's report: `find` with `A|B` treated the `|` as plain text and answered `No field, button or text matches`, with no hint that a regex was meant.

Now a `text` written between slashes, `/A|B/`, is read as a regular expression (case-insensitive), on purpose; `regex` works as before. A `text` that holds a `|`, is not between slashes and finds nothing ends with `«text» is searched as written, with the | inside it; for alternatives use find {"regex":"A|B"} or write the text as /A|B/`. A bad expression written between slashes is `Failed: bad regex /…/`. A text that is not between slashes behaves as before.

How it was checked: the Chrome test of `find` got three cases that fail without the change (`/^guard|^cancel/` finds both buttons; `Guardar|Cancelar` finds nothing and says why; `/(/` is a bad regex); the suite passes with `-race`.

On the real app (`demo.localhost`, users screen): `find {text: "/Nuevo|Exportar/"}` listed «Exportar Excel» and «Nuevo Usuario»; `find {text: "Nuevo|Exportar"}` found nothing and gave the hint.

What was not checked: the legacy.

## 0.7.5 — 2026-11-01

**`fill` ends with the state of the form: whether the main button is enabled and which fields show an error.**

What was seen that made it necessary: a colleague's report of the parity of two Acme modules: `fill` answered `ok` for every field while the form stayed invalid and the save button disabled, so a fill that did not enable the form read as done.

Now the answer of `fill` ends with a line such as `Form: «Guardar» is disabled; fields with an error: Correo (Correo no válido).`. The button is the first visible one of the open dialog (or of the page, outside the side menu and the top bar) whose text says save, create, accept, send, update or confirm (Spanish or English). A field shows an error when it has `aria-invalid="true"` or sits in a Vuetify `v-input--error`, `is-invalid` or `has-error` box; its message is the error text of that box, 60 characters at most. With the button disabled and no field in error, the line says that a required or invalid field may be missing and points to `page(state)`. With no such button and no field in error the line is not added. It reads the page, writes nothing and sends nothing.

How it was checked: a new Chrome test that fails without the change (a dialog with a field in error and a disabled `Guardar` that a script enables when the email has an `@`: the first `fill` says disabled and names `Correo (Correo no válido)`, the second says enabled); 211 tests pass with `-race`.

On the real app (`demo.localhost`, users screen, «Nuevo Usuario» open, nothing saved): `fill {Nombre: ZZ_prueba, Correo: no-es-correo}` ended with `Form: «Guardar» is disabled; fields with an error: Correo.`; the error text of the field was not shown there (the app draws it somewhere the helper does not read, or later).

What was not checked: other libraries' markup for an invalid field (only the classes above); a main button whose text is not in the list above (the line is then not added unless a field is in error).

## 0.7.4 — 2026-10-31

**Any `page` action loads the helper again by itself, the interceptor warning tells a wrapper from a stand-in, the refusal of `payloads` says which origin counts, and a cut `state` keeps the dialog.**

What was seen that made it necessary: a colleague's report of the parity of two Acme modules (441 calls and 45 failures in a day; the server log does not see what runs inside the browser). Four items, in her order.

1. Lost helper. After a reload or a navigation the snippet answered `webscope is not loaded in this page` and `page(load)` had to be run about 8 times in a short session. Now every snippet carries the address of the helper: with `window.__ws` present it runs as before; without it, it adds the script, waits for it and runs the action. If the script cannot load (the page's security policy, the listener down) the answer is `Failed: the helper could not load in this page … Next: page(load)`. The snippets are about 200 characters longer. Without `WEBSCOPE_APP_URL` the old failure stays. After `/mcp` (new port and token) a page that still holds the old helper needs `page(load)`: a helper that is there is not replaced.
2. Interceptor warning. The helper only compared `fetch` with its own function, so any later wrapper (a library, an analytics script) read as «what follows is not a real click». Now, when `fetch` was replaced, the helper calls the listener's address through it: if that reaches the helper's `fetch`, the replacement is a wrapper and the answer says `Note: fetch was wrapped by another script … the wrapper calls the helper (checked), so the requests listed are the ones the app sent; whether it changes the answers the app receives is not checked`. If it does not (a stand-in such as `async()=>new Response('{}')`), the old `Interceptor:` warning stays, and so does the downgrade of `verify` to INFERIDO. A wrapper alone does not downgrade `verify`. A replaced `send` or anchor `click` keeps the warning. New route `/ping` of the listener.
3. `payloads` refusal. The report said requests to the API (`:8001`) from an app on `:5173` were refused. Read in the code, the requests come from the helper inside the tab, so their origin is the tab's; the API's origin never reaches the listener, and a test with an API on another origin shows it is captured. The refusal is about the tab's address (`localhost:5173` against `demo.localhost:5173`). The message now says that only the tab's origin counts and that `state` says which address the tab has. The origin itself is still not repeated in the answer (an existing test requires it).
4. `state` cut. The notice said `raise max`, and the whole answer then went through `javascript_tool`'s limit. The notice now says that a longer answer is kept whole for `page(result)`. The order of `state` changed: URL, title, dialog, alerts, errors, console, buttons, headings, then fields (those in a dialog first), tables and footer. Before, `Dialog:` came near the end and was the first thing a cut dropped. Also, `state` with a `max` too small for one long line (the console line, the side menu) used to stop there and drop every line after it, even short ones; now a line that does not fit is skipped and the next ones are tried (seen on the real app: `max:700` on the users screen showed only URL and title).

How it was checked: three new Chrome tests that fail without the change (an action on a page with no helper; a wrapper that calls the helper gives the note and not the warning, and `verify` is not downgraded; a `state` cut at 600 characters on a page with 60 fields and a dialog keeps the dialog, its field and its button, and names `page(result)`), a test that the refusal says only the tab counts, and one that an API on another origin is captured (it passes without the change: it records that such a request is not refused). The suite passes with `-race`.

On the real app (`demo.localhost`, session open): a page with no helper loaded it from `state` and `open` (twice, after a login and after a reload); `payloads` showed `GET demo.localhost:8001/api/settings 200` with only `:5173` and `:8088` in `WEBSCOPE_APP_URL`; no false interceptor warning on the dashboard or the users screen; with «Nuevo Usuario» open, `state {max:800}` kept the dialog, its fields first and the page's after.

What was not checked: the note for a real `fetch` wrapper (none was found in the app) and the legacy; a page whose security policy blocks `127.0.0.1`; a wrapper that calls the helper but changes the answers (the note says so); that the colleague's refusal was a tab on another address, which comes from the code and `patterns.md`, not from her session.

## 0.7.3 — 2026-10-31

**`simulate` takes a body, `fill` takes a CSS selector, and `code` calls with no tenant use the only tenant there is.**

What was seen that made it necessary: the colleague's list still had three open items. `simulate` could set only a status, so an error screen that shows the server's validation text could not be tested. `fill` had no way to name a field with no label, name or id (legacy inputs such as `data-variacion`). `code rows` with no tenant failed on the real project with `Table '…' doesn't exist; the call named no tenant`, although the central database holds one tenant.

What changed. `simulate {match, status, body?}`: `body` is a text or an object (sent as JSON), 2000 characters at most, for a simulated `fetch` and a simulated XMLHttpRequest; without it the short default message stays. `fill {"css:<selector>": value}` fills the first visible field that the selector matches (`not found` when none does, or the selector is not valid). When a `code` call names no tenant, fails because a table is missing (MySQL 1146 or SQLite `no such table`) and the central database (Hyn Tenancy) has exactly one tenant, the call runs again with that tenant and the answer starts with `(tenant X: the only one in the central database, used because the call named none)`; with two tenants or more nothing is guessed and the error is the same as before. A tenant that is named is always used as given. The new arguments are optional.

How it was checked: three new tests that fail without the change (the Chrome test of `simulate` bodies, with fetch, XMLHttpRequest, the default and a body over the limit; the `css:` cases added to the Chrome test of `find`; the one-tenant and two-tenant tests of `rows`); 204 tests pass with `-race`, `go vet` and `gofmt`. On the real app (`demo.localhost`): `code rows {table: app_tipo_tarifario, a: 1, b: 2}` with no tenant answered with the tenant line and the comparison; `fill {"css:#input-56": "ZZ_css"}` put the text in the search field and the next list request carried `search=ZZ_css`; `simulate` of `/api/sales-tariffs` with status 422 and a body made the screen show that body's message in its alert, and `payloads` showed `422 … {"message":"Prueba webscope cuerpo",…}`.

What was not checked: `css:` on the legacy; `simulate` with a body over a request that the app sends through something other than `fetch` or XMLHttpRequest; the tenant default with a central database that uses its own `WEBSCOPE_TENANT_QUERY`.

## 0.7.2 — 2026-10-31

**`page click` tells a repeated confirmation apart from a click that did nothing, and says when the button it pressed is disabled.**

What was seen that made it necessary: the colleague's report that the first click on «Si, Eliminar» did not delete. Reproduced on the real app 6 of 6 times (tariff configurations, rows `ZZ_` created and deleted through the screen): the first click sends no request, the second sends `DELETE`. Cause, read in the front (`TariffConfigurationList.vue`): the data table opens its own delete modal and, on confirm, emits `deleteItem`, whose handler opens a second `ConfirmationModal` with the same question; a `MutationObserver` showed the first dialog closing and another opening. It is not a failure of the click, the delay between calls, or the events sent (a full pointer sequence behaved the same). `click` answered «The screen text changed; no request, alert or URL change», which reads as a click that did not work.

Now, when the button pressed sat in a dialog, is gone from the page after the click, no request was sent and a dialog with the same first line (its question) is open, the answer says: the dialog closed and one with the same question is open again, a repeated confirmation, it did not fail. Two first versions of this check failed on the real app and were corrected: one needed the answer to hold nothing else (an unrelated console error broke it) and one compared the whole text (the two modals differ: the first has an extra message). A click on a disabled button now ends with «(it is disabled: the app ignores a click on it)».

How it was checked: the Chrome test of a dialog that is replaced by another with the same question (the first has an extra paragraph and an unrelated rejected promise happens during the click) fails without the change and passes; a click on a disabled button and one that changes nothing keep their answers; 202 tests pass with `-race`. On the real app: the first «Si, Eliminar» printed the repeated-confirmation text (with an `M_ID` console error in the same answer), the second sent `DELETE …/608`. `check POST /api/configs/tariff-types` against the created row (id 598) gave 4 of 4 fields equal; all rows created for these checks are `BORRADO`.

What was not checked: other screens with a repeated confirmation; a dialog that reopens after a timer; the legacy (its session was at the login).

## 0.7.1 — 2026-10-31

**`page find` also searches the option text that a menu field draws.**

What was seen that made it necessary: on the real app, after `fill {Tarifario: "IMPO AIR"}` (answer `ok`), `find {text: "IMPO AIR"}` found nothing: a Vuetify menu keeps a code in its input (`3`) and draws the option text in another element, and `find` looked only at the input.

Now `find` matches the drawn text too and prints it after the code: `f1 [text] Tarifario #input-46 = "3" shows "IMPO AIR"`. Nothing else changes.

How it was checked: the Chrome test of `find` fills a menu field and looks for its option text; it fails without the change and passes with it; 201 tests pass with `-race`. On the real app (ventas) the same `fill` then `find` gave the line above. Also run on the real app with 0.7.0: `open`, `shape` and `find` on sales, purchase and tariff-configuration screens; `parity` of sales and purchase with a Tarifario chosen showed only the real differences (`V-#` and `C-#` fields and buttons ×10, columns `Contrato` and `compra`), while with no Tarifario both screens had 0 columns and no differences; `fill {f1}` by ref; times in `payloads` for XMLHttpRequest calls.

What was not checked: `fill` by ref and parity against the legacy (its session was at the login, and credentials are the user's); `simulate` with a body.

## 0.7.0 — 2026-10-31

**`page find` and element refs, `payloads` filters and times, `code legacy rejects`, `code leftovers ids`.**

What was seen that made it necessary: a colleague testing the tariffs module reported that `state` and `audit` are cut on screens with many checkboxes, that `fill` on legacy inputs with the same name and no id fills the first one, that `payloads` could not be narrowed or read one request at a time and said nothing about time, that the rejection conditions of each `grabar_*.php` were read by hand, and that `ZZ_` rows left by a test could not be cleaned or even named. (Already fixed in 0.6.x and left alone: `batch` output, `code rows` ids and children, `map_back` by route path, `name#2`.)

What changed. `page find {text|regex, max?}` lists only the fields, buttons, headings, alerts, errors and table headers that match, each field and button with a ref (`f3`, `b5`: its place on the screen as it is now) and the dialog or card it is in. `fill {f3: value}` and `click {ref: "b5"}` take a ref; the `fill` warning about several fields with one name now names their refs. `payloads` numbers each request (`#N`), shows the milliseconds it took, and takes `match` (regex over `METHOD address`), `body` (regex over what was sent and got) and `index` (one request, up to 8000 bytes of each body); the line of a request has a new `#N` first and a time last. `code legacy {rejects: true}` adds the throw, die, exit and 4xx/5xx status lines of each PHP file, comments left out. `code leftovers {ids: "id"}` lists the keys of the live test rows (not the soft-deleted ones, 50 at most) and a `DELETE` for the user to run by hand in a demo tenant; webscope still never writes. Every new argument is optional: without it nothing changes except the `#N` and the time in `payloads`.

How it was checked: four new tests that fail without the change (the Chrome test of `find` and refs, the `payloads` filters, `legacy rejects`, `leftovers ids`); 201 tests pass with `-race`, `go vet` and `gofmt`. Checked on the real app (`demo.localhost:5173`): `find` on the roles screen (`b25 [button] Guardar · Módulos`), `payloads {match, limit}` and `{index: 1}` after `open /pricing/sales-tariffs` (`#1 GET … 200 612 ms`), `code legacy {path: comercial, rejects: true}` on 613 files (throw and die lines by file), `code leftovers {ids: "id", deleted}` on `app_tipo_tarifario` (43 rows, 42 marked, live id 554).

What was not checked: `fill` and `click` by ref on the real app (only in the Chrome fixture); refs on a legacy page; `payloads` times for XMLHttpRequest on the real app; a `leftovers` list of more than 50 live ids. Not done from the colleague's list: `simulate` with a defined body, a legacy `open`, selectors by attribute for `fill`, a default tenant for `code rows`, and performance traces or console traces mapped to source (`javascript_tool` gives no access to them).

## 0.6.5 — 2026-10-31

**`page open` waits for the screen to draw its data before it answers.**

What was seen that made it necessary: on the real app a `batch` of `open /configs/roles`, `shape`, `open /configs/roles/1`, `shape` saved the detail screen with `0 fields`, while the same screen read later had 40: `open` answered as soon as the route changed, before the screen had loaded its data, so the next step of a batch read an empty screen. (`page parity {a, b}` of those two shapes worked, in one snippet and one tab, but compared an empty detail.)

Now, after the route changes, `open` waits until the requests the page sent have answered (about 5 s at most) and the text of the page has stayed the same for two looks of 200 ms; it takes about half a second on a screen that is already still. The answer is the same (`opened /path`, or `redirected from …`). A screen that draws without sending a request, after a timer, is not waited for.

How it was checked: the Chrome test of `open` got a screen that draws `ready` when a `fetch` that takes 900 ms ends and a `batch` of `open` and `read`; it failed before (`2. read: ` empty) and passes now, 3 of 3 times; 197 tests pass. Checked on the real app: the same `batch` (`open /configs/roles`, `shape`, `open /configs/roles/1`, `shape`) saved the list with 11 buttons (1 before) and the detail with 40 fields (0 before), and took 1926 ms for the four steps; `page parity {a, b, kinds: "field,column"}` then gave `field switch-# ×40` and the columns `Pantalla` and `Estado` only in the detail. Not checked: a screen that needs more than 5 s of requests.

## 0.6.4 — 2026-10-31

**`page` answers no longer carry the text that `javascript_tool` blocks: an `=` together with a `;` or an `&`.**

What was seen that made it necessary: on the real app the long `batch` of 0.6.2 (`state`, `shape`, `audit` on a screen with 40 checkboxes) came back as `[BLOCKED: Cookie/query string data]`, which 0.5.81 was meant to prevent. Its short answer had two `id=switch-…` and, in the note that the helper itself wrote, a `;`. Strings returned by `javascript_tool` and measured: `id=a1 id=a2`, `x id=a1 y`, `k1=v1 | k2=v2` and `?page=2` pass; `a=1;b=2`, `a=1&b=2`, `id=a1 y; z`, `id=a1 y & z` and `a=1; b` are blocked; a `;` or an `&` with no `=` pass. So the rule of the filter is an `=` and also a `;` or `&` anywhere in the text, not only a chained query string (0.5.81 read it as that).

Now the text that goes to `javascript_tool` has, when it holds an `=` and a `;` or `&`, a comma for each `;` and the word `and` for each `&` (the `=` stays), after the values of chained query strings are hidden as before; the answer says `query values hidden and separators changed` and `page(result)` has the text as it was. The notes that the helper adds (the pointer to `page(result)`, the summary of a `batch`, the lines about steps not run) have no `;` and no `&`. The changed text is stored in full like any other long answer.

How it was checked: the Chrome test of the result channel got a paragraph `campo id=a1 y; z & w`; it failed before (the answer came back as it was) and passes (`id=a1 y, z and w`), and the test now fails if any answer holds an `=` with a `;` or `&`; it ran 3 of 3 times; 197 tests pass. Checked on the real app: the batch of `state`, `shape` and `audit` on the roles screen (40 checkboxes), blocked before, came back with the three lines and the pointer, and `page(result)` with `offset: 1500` gave the end of `state` and the whole `shape` and `audit`. Known limit: the filter was measured with 12 strings, not read, so another pattern may exist.

## 0.6.3 — 2026-10-31

**`code map_back` finds a module by the route path of one of its screens (`sales-tariffs/bulk-upload`).**

What was seen that made it necessary: `map_back {query: "sales-tariffs/bulk-upload"}` answered `no module or route contains «sales-tariffs/bulk-upload»` (seen on the real project). That text is the path of a screen of the front; `map_back` looked for it in the names of the front modules (`crm/tariffs`) and in the addresses of the backend (`tariffs/{}/{}/bulk/import`), and the path of a screen is in neither.

Now a query with a slash that is part of the path of a route of a front module (compared without case and without the slashes at its ends, so `sales-tariffs/bulk-upload`, `Sales-Tariffs/Bulk-Upload` and `/pricing/sales-tariffs/bulk-upload/:tariffTypeId` all work) finds that module, and the answer is the one that the name of the module would have given: all of its routes, then the endpoints its calls reach. A query without a slash is read as before, so `tariff` finds the same modules. `code(help)` says it.

How it was checked: a new test (a module `crm/tariffs` whose route path has no word of its name in common with the query) failed with the message above for the three forms and passes; a query for another module does not bring it, and a path that no route has is still not found. 197 tests pass. Checked on the real project: `map_back {query: "sales-tariffs/bulk-upload"}` answered the module `crm/tariffs` with its 6 routes, 3 endpoints (`create-quote`, `tariff-columns`, `bulk/interpret`), 4 services and 12 models.

## 0.6.2 — 2026-10-31

**A long `batch` shows the first line of each of its steps to `javascript_tool`, not only the start of the first one.**

What was seen that made it necessary: a `batch` of `state`, `shape` and `audit` on a screen with 40 checkboxes came back with the first 23 checkboxes of `state` and `(… 1500 more chars …)`: the `shape` answer (`saved: 40 fields…`) and the `audit` were not visible until `page(result)` was called, and a user read that as the later steps being lost (they were run; the whole text was in `page(result)`).

Now, when the answer of a `batch` is longer than what `javascript_tool` shows, the short answer is the first line of each step (`1. state: URL: …`, `2. shape: shape «zz-roles» saved: 40 fields, …`, `3. audit: no label (40): …`, each cut at 110 characters) followed by `(first line of each step; javascript_tool cuts at 1000, page(result) gives all)`. If those lines do not fit either, it falls back to the start of the answer, as in 0.5.81. The stored answer is the whole one, as before.

How it was checked: the Chrome test of the result channel got a batch of a long `read`, a short `read` and a `shape`; the short answer failed before (it showed only the long read) and now has the three lines and the pointer, under 1000 characters; it ran 2 of 2 times; 196 tests pass. On the real app the batch of `state`, `shape` and `audit` before this change showed only `1. state` (seen); the new answer, first run, came back `[BLOCKED: Cookie/query string data]` (see 0.6.4); after 0.6.4 it shows `1. state: URL: …`, `2. shape: shape «zz-roles» saved: 40 fields, …`, `3. audit: no label (40): …` and the pointer, and `page(result)` has the whole text.

## 0.6.1 — 2026-10-31

**A missing table in a call with no `tenant` now says to pass the tenant and names the host names that the central database knows, in `query`, `code` and `check`.**

What was seen that made it necessary: `code rows {table: app_tarifario_prov, a: 1, b: 2}` failed with `Table 'acme.app_tarifario_prov' doesn't exist` (the tables of the app are in the tenant's database, and the call read the central one). On the real server `code` already said `pass tenant to read the one of the app`, but `query` and `check` said only `Table … doesn't exist`, and none said which value to pass: the host name (`demo.localhost`, not `demo` and not the uuid) had to be found in `hostnames` by hand.

Now, when the error is a missing table (`Error 1146` or `no such table`), the call named no tenant and the server uses the default tenant lookup of Hyn Tenancy, the error ends with `; the call named no tenant, so it read the central database: pass tenant to read the one of the app (host names: demo.localhost)` (up to 4 names, read with `SELECT fqdn FROM hostnames WHERE deleted_at IS NULL`). With a tenant, with another error or with a `WEBSCOPE_TENANT_QUERY` of its own (the layout is not known) the hint does not come or has no names. The tenant is not guessed: the call still fails and the model decides.

How it was checked: a new test in `db` (no tenant, a table that is not in the central database: the hint and the first host names; with a tenant, a missing column and a tenant query of its own: none) failed before and passes; a test in `check` for the wiring; 196 tests pass. On the real server: `code rows {app_tarifario_prov}` and `query SELECT id FROM app_tarifario_prov` with no tenant ended with `pass tenant to read the one of the app (host names: demo.localhost)`, and `rows` with `tenant: demo.localhost` compared the rows 1 and 2. Not checked: `check` on the real server; a central database with several tenants.

## 0.6.0 — 2026-10-31

**0.6.0 gathers 0.5.65 to 0.5.86: the model no longer types addresses by hand, long answers do not get lost, and the data tools tell what to ask next.** The four tools stay (`query`, `page`, `check`, `code`) and `tools/list` does not grow (1541 bytes at 0.5.65, 1540 at 0.6.0, measured; the budget is 1800); every change below is an optional action or argument, so a call that worked before gives the same answer, except where an entry says that what a tool prints changes.

What was seen that made it a minor version: two users ran the e2e of a module with 0.5.64 and reported what cost them calls, time and wrong results. Each friction was measured before it was changed, on the real app, the real database or a real Chrome, and each change has a test that failed before it. The result:

- **Screens (`page`).** `open {path}` goes to a router path through the app's router and refuses a path that no route owns (the tenant prefix was why a typed address ended in the not-found screen). `options {field, match?, max?, fresh?}` lists the choices of a select or menu: it reads a long list from its top without skipping a row, remembers a list read to its end for 2 minutes, and says `may have more` when it did not see the end (856 cities: the first read 8 s, the next ones 1 ms). `batch {steps}` runs several snippet actions in one `javascript_tool` call and stops before the 45 s limit. `result` gives the whole answer that the helper kept when `javascript_tool` would have cut it at 1000 characters (`[TRUNCATED]`) or blocked it for chained query values (`[BLOCKED: Cookie/query string data]`). `fill` takes `name#2` for the second field with a name. `payloads` says how old its last request is and when to load the helper again. `parity {req_a, req_b, map}` says how many names of the map matched. `download wait` reads the headers of a text sheet (HTML table, tabs, semicolons) as it does of an xlsx.
- **Data (`check`, `code`, `query`).** `check` accepts numbers in `where` and, with no `map`, lists the sent fields, the columns and the names they share. `code map_back` pages its endpoints with `offset`, keeps room for endpoints on the first page and drops services and models in turn. `code rows` takes ids (`key`), names the columns whose values differ in child rows and lists the real columns when one is wrong. `code leftovers` counts several columns and, with `deleted {estado: BORRADO}`, tells the soft-deleted rows from the live ones.
- **What changes in what a tool prints.** `payloads` has `; last one N s ago` on its first line; the cut line of `map_back` says `offset N`; `leftovers` with `deleted` has the counts of marked and live rows; a long answer of a `page` snippet ends in a pointer to `page(result)` and chained query values are hidden in it; `check` with no `map` answers with the names instead of an error.
- **What 0.6.0 does not do.** A first click on a confirmation that did nothing (reported once) was not reproduced and is not changed. The legacy pages that load their lists only through `MDI_CCIAL.php` were not tried. A list of more than 400 scroll steps is cut and says so. `check` was not run end to end against a real row (it needs a real write). The text-sheet headers of `download` were not run on a real legacy file. Clean-up of `ZZ_` rows is still the job of the person.

How it was checked: 194 tests with `-race` pass, `go vet` and `gofmt` are clean, and each entry from 0.5.65 on says what was run on the real app and what was not. Checked on the real app for this release: `state` of a screen with 40 checkboxes through `page(result)`, chained query values, `Proveedor#2`, `parity` with a map, `rows` with child rows of equal count, `leftovers` with `deleted`, `batch`, `options` and `check` without a map.

## 0.5.86 — 2026-10-31

**`page download` gives the headers and the row count of a text sheet (an HTML table or lines with tabs, semicolons or commas), also in Latin-1.**

What was seen that made it necessary: a user's legacy `.xls` was answered with only `type text` and no headers, so an export could not be checked against the new one. A first test showed that the same file written in Latin-1 (what a legacy export writes) was not even called text: `type unknown`.

Now a file with no NUL byte and under 2% control characters is text (UTF-8 or Latin-1). For it, `download wait` reads up to 512 KB and, if it has a `<table`, gives the cells of the first row as `headers:` and the number of rows (`<tr`); if not, it takes the first line and splits it by tab, else by `;`, else by `,`. The answer adds `headers: Cotización, Cliente` and `rows: 3 (header included)`; each header is cut at 40 characters, 30 at most; no value is printed. A text with no table and no separator (one line of prose) gets no headers.

How it was checked: a new test with an HTML `.xls` in Latin-1, tab text, `;` text and plain text failed before (no headers; `type unknown`) and passes: the headers and the count come back, a cell value never shows, and the plain text is given no headers. The download tests pass (13 s); 194 tests pass. Not checked on the real legacy `.xls`. Known limit: a text of prose with commas in its first line is read as a CSV and its words as headers.

## 0.5.85 — 2026-10-31

**`code rows` takes ids for `a` and `b`, names the columns of the child rows that differ, and lists the real columns when a child column is wrong.**

What was seen that made it necessary: `rows` refused `a: 1, b: 2` (it needed `{id: 1}`), `children` only counted the rows that point at each (`a 0, b 5`), and a child column that did not exist answered with the database's `Unknown column 'id_tarifario'`, with no list of the real ones.

Now `a` and `b` may be an id (text or number); the column is `key`, `id` by default (`rows {table, a: 1, b: 2}`, or `key: "name"`). The `{column: value}` maps work as before. For each table of `children`, when both sides have the same number of rows (at most 200), the line adds `; values differ in: qty` (the columns whose sorted values differ, the first column of the child table, its id, left out) or `; the same values in every column`; with different counts it is `a 2, b 1 ≠` as before. A child column that does not exist is refused with `"no_such" is not a column; columns of kid: id, par_id, qty, label`. No value is printed.

How it was checked: a new test (two parents with two children each, one column of values different, one equal; ids as text and as a number; `key`; different counts; a wrong child column; an invalid key; the maps) failed before (`rows needs a: {column: value} that picks one row`) and passes; the first version compared the id column of the child rows too and was fixed before this commit. 192 tests pass. Checked on the real database: `rows` of `app_tarifario` 1 and 2 with `children {app_tarifario_servicios: id_row_tarifario}` gave `a 0, b 5 ≠` with the old code; on the real database the new code gave the same `a 0, b 5 ≠` for 1 and 2 (`rows` with `a: 1, b: 2` worked), `a 5, b 5; values differ in: valor` for the tariffs 2 and 1346, and for the column `id_tarifario` that does not exist `"id_tarifario" is not a column; columns of app_tarifario_servicios: id, id_row_tarifario, id_servicio, id_variacion, valor`.

## 0.5.84 — 2026-10-31

**`page parity {req_a, req_b, map}` says how many entries of the map found their name, and names the ones that did not.**

What was seen that made it necessary: a `map` renames the names of a before they are compared, and an entry with a wrong name changed nothing and showed nothing: the wrong name just appeared as «only in a» with no hint that the rename had not applied.

Now, when there is a `map`, the answer has `map: X of N names matched`, and one line for each entry that did not: `«name»: not in a` (a has no such name, in what it sent or got) or `«name» → «other»: not in b` (a has it, b has no name `other`). Names only, never a value. Without a `map` there is no such line.

How it was checked: a new test (3 entries, 1 matched; 2 of 2; no map) failed before (no `map:` line; `valor_mal` showed only as «sent only in a») and passes; the earlier parity tests pass. 192 tests pass. Checked on the real app with two requests that the dev server answered 404 (field names only): `map: 1 of 3 names matched`, `«nada»: not in a`, `«valor» → «valor_mal»: not in b`.

## 0.5.83 — 2026-10-31

**`code leftovers` takes `deleted {column: value}` and tells the rows that carry the mark of a soft delete from the live ones.**

What was seen that made it necessary: `leftovers` counted every row whose column starts with `ZZ_`, also the ones the screen had already deleted (the app marks them `estado = BORRADO` and keeps them), so a clean test still ended with «they are test rows: clean them through the screen».

Now `deleted: {estado: "BORRADO"}` adds to each count how many of those rows carry that mark: `… : 3 rows (2 marked estado=BORRADO, 1 live)`. The warning to clean through the screen comes only when some are live; when all are marked it says `Every one of them is marked estado=BORRADO: nothing is left to clean.` Without `deleted` the answer is the one it always was. One entry only; the column a plain name, the value 1 to 40 letters, digits, `_` or `-`; anything else is refused.

How it was checked: a new test (3 rows with 2 marked; 2 rows all marked; no `deleted`; four refused forms) failed before and passes; 190 tests pass. On the real database no `ZZ_` row of `tm_proveedores` is `BORRADO` (the one there is `ACTIVO`), so the real case was not run; only that the real counts have not changed is known. Checked on the real database that the answer has the new shape: `tm_proveedores.nombre` gave `1 rows (0 marked estado=BORRADO, 1 live)`; not checked with a row that is marked.

## 0.5.82 — 2026-10-31

**`fill` and `options` take `name#2`, `name#3` to pick one of several fields with the same name.**

What was seen that made it necessary: `fill` warned that two fields answered to `Subtipo`, `Servicio` or `Estado` and the only way to reach the second one was to find its id (the legacy inputs of a service have none).

Now a name that answers to nothing as written is read as `name#N`: the Nth field that answers to `name`, in the order `fill` already uses (a dialog's fields first, then the page's). A name that answers to something is not changed, so a label that really ends in `#2` still works; the warning of a name that fits several fields now says `or write the name with #2 for the second`. `options` takes the same names.

How it was checked: a Chrome test on the fixture, which has a «Nota» in a dialog and another in the page: `Nota` warns and fills the dialog's; `Nota#2` fills the page's (the page's field tells «outside») with no warning; `Nota#3` is not found. It failed before (`Nota#2: not found`) and the page tests pass (28 s). Checked on the real app (new tariff form, two fields called «Proveedor», the page's filter and the form's): `Proveedor` warned `2 fields answer to this name; filled #input-165, the others are #input-49` and the warning now mentions `#2`; `Proveedor#2` picked the other one (`#input-49`; its menu would not open behind the modal form, so the fill failed with `no option … among 0 seen`, which is not a fault of the selection); `Proveedor#3` answered `not found`. The inputs of the legacy service without id are not checked at all (they need the legacy page).

## 0.5.81 — 2026-10-31

**New `page result`: the helper keeps the whole answer of a snippet when `javascript_tool` would cut it or block it, and returns a short one.**

What was seen that made it necessary: two users reported `state` ending in `[TRUNCATED]` and answers replaced by `[BLOCKED: Cookie/query string data]` (3 and 4 times). Measured on the real app with fixed strings returned by `javascript_tool`: it cuts what it returns at exactly 1000 characters and puts `[TRUNCATED]` (the default cap of `state` and `read` is 3000, so any long screen was cut, with 40 checkboxes or none); it blocks text with chained query values (`a=1&b=2`, `?page=2&token=abc`) but not a single `?page=2`, nor `?page&token`, nor e-mail addresses or plain URLs. (That was read too narrowly: 0.6.4 measured that the filter blocks any text with an `=` and also a `;` or an `&`.)

Now the helper loads with the limit (`k`, 900 characters by default; 0 turns it off). When the answer of an action is longer, or has chained query values, the helper posts the whole answer to the local listener (the same token and origin check as the captures) and returns a short one: the first lines, cut at a line, with `(… N more chars: javascript_tool cuts at 1000, page(result) gives all)`; the values of chained query strings are hidden in what it returns (`a&b&c`; the stored answer keeps them) and it says so. `page(result)` gives the stored answer, in parts of about 8000 bytes with `result {offset}` for the next. If the listener cannot be reached, the answer is returned as it was. The steps of a `batch` answer to the batch, which is the answer that is kept. Only the last answer is kept.

How it was checked: a Go test for the route and the action (no token and another origin refused, an answer in parts that add up to the whole, a new one replaces the old) and a Chrome test (a short answer unchanged; a 3200-character one cut under 1000 with the pointer; `?a=1&b=2&c=3` returned as `?a&b&c` with the note and kept as it is). 189 tests pass. Checked on the real app (roles screen with 40 checkboxes): `state` came back to `javascript_tool` as 23 checkboxes and `(… 933 more chars: javascript_tool cuts at 1000, page(result) gives all)`, with no `[TRUNCATED]`, and `page(result)` gave the 40 checkboxes, the buttons and `Tables (rows): 40`; a paragraph with `https://empresa.com/ver?page=2&token=abc&q=x` was returned as `?page&token&q` with `query values hidden; page(result) gives the answer as it is` (the same kind of text was `[BLOCKED]` before), and `page(result)` had it with the values. Not checked: a second answer replacing the first on the real app; the helper loaded with the limit off.

## 0.5.80 — 2026-10-31

**`code map_back` drops services and models in turn when they do not fit, so both stay.**

What was seen that made it necessary: in 0.5.73 the first page of `map_back tariff` gave room to the endpoints by dropping the services first: all 17 services went before a single model (`29 more services and models not shown`), and the answer had no service line at all.

Now lines are dropped from the end, one at a time, always from the kind (service or model) that has more lines left, so the two stay in proportion. The closing line is the same (`(… N more services and models not shown: narrow the query)`).

How it was checked: the test of 0.5.73 (80 services, 80 models, 100 endpoints) got a new assertion that failed (`0 services, 58 models`) and passes now (services are at least a third of the models). 187 tests pass. Checked on the real project: `map_back tariff` showed 13 endpoints, all 17 services and 22 models, and `27 more services and models not shown` (0.5.73 showed 0 services and 29 models dropped).

## 0.5.79 — 2026-10-31

**`check` without `map` lists the fields that were sent and the columns of the table, instead of failing.**

What was seen that made it necessary: to use `check` the names of the sent fields and of the columns had to be known first, and a call without `map` answered `where and map need at least one entry each`, which cost a call to `payloads` and another to `code fields` before the real one.

Now a call with `sent` and `table` but no `map` answers `no map given. Sent fields: …. Columns of <table>: …. Same name on both sides: …. Next: check {sent, table, where, map {sent field: column}}; where {column: value} picks the row.` (the names of the top-level fields of the body that was captured, the columns read with a read-only `SELECT … LIMIT 0`, and the names they share; no value). A call with a `map` and no `where` still fails as before; so do a missing `sent`, an invalid table name and a body that is not JSON or was cut.

How it was checked: a new test fails before (`where and map need at least one entry each`) and passes: with and without `where`, the three lists, no value shown, and the refusals that stay. The test that expected the error for «no map» now expects the list. 187 tests pass. Checked on the real MySQL (tenant `demo.localhost`, table `app_tarifario`): with a captured `POST` of four fields it answered the four sent names, the 11 columns and the two that are the same (`ciudad_origen`, `estado`), with no value. The request was one answered by `simulate` with a 503, which the listing does not mind (the comparison does).

## 0.5.78 — 2026-10-31

**New `page batch {steps, keepGoing?}`: several snippet actions in one snippet, so one `javascript_tool` call replaces two calls per action.**

What was seen that made it necessary: every `page` action costs two calls (the server gives a snippet, `javascript_tool` runs it), and a run of `javascript_tool` is cut at about 45 s (it expired when six `options` calls were chained by hand).

Now `batch` takes `steps: [{action, args}, …]` (the actions that return a snippet: `state`, `read`, `fill`, `click`, `press`, `simulate`, `open`, `options`, `audit`, `shape`) and returns ONE snippet that runs them in order. The answer lists them numbered (`1. fill: Nombre: ok`, `2. read: Ana`). A step that fails (an answer that starts with `Failed:`) stops the rest and says how many were not run, unless `keepGoing: true`. No step starts after 38 s; the answer then says how many are left to run in another call. `payloads`, `parity`, `download` and `verify` are answered by the server and are refused as steps, with the ones that are allowed. A batch inside a batch is refused. `page help` grows by about 450 bytes; `tools/list` does not change.

How it was checked: a Go test for the refusals and for the arguments travelling as JSON (a `</script>` in a value), and a Chrome test (fill and read in one batch; a failed click that stops the next step; the same with `keepGoing`); both failed before and pass now; 186 tests pass. Checked on the real app: one `javascript_tool` run did `fill` of `Tarifario`, `click` of `Nueva Tarifa`, `options` of `Proveedor` (3 suppliers) and an `options` of a field that does not exist, whose failure stopped the last step (`state`) with `(1 steps not run after the failure; keepGoing:true runs them anyway)`. Not checked: the 38 s limit against a real long step; `keepGoing` on the real app.

## 0.5.77 — 2026-10-31

**`page options` remembers a menu that was read to its end for 2 minutes, and scrolls faster.**

What was seen that made it necessary: on the real form every call to `options` took about 16 s on a list of 856 rows, even when the question was a second one on the same field (`AAC`, then `ZHENG`), because the field does not filter its list and each call scrolled the whole list again.

Now a list that was seen to its end is kept for 2 minutes, by field, and the next question on that field (any `match`, any `max`) is answered from it without opening the menu; the answer ends with `(read N s ago: fresh:true reads it again)`, and `fresh: true` reads the menu again. Only an unfiltered list is kept (a search typed into an autocomplete filters its list: that one is not). The scroll loop no longer waits a fixed 70 ms once it is scrolling (it already waits for the page to draw) and makes its step longer, up to 90% of the rows drawn, when half of the rows read were already known; a step with no row in common still goes back and shrinks.

How it was checked: in the Chrome test, a second question on the 2000-row list gives the 111 rows of `R19`, says how old the list is and leaves the menu opened once (a counter of presses on the field); with `fresh: true` it opens it a second time and gives the same rows. The earlier steps of that test that need the menu use `fresh: true`. The test ran 3 of 3 times; 184 tests pass. Checked on the real form (856 cities): the first read, `match "AAC"`, took 8.0 s (15.7 s in 0.5.76) and answered `AACHEN`; then `match "ZHENG"` and `max 2000` answered in 1 ms from memory (`ZHENGJIANG | ZHENGZHOU`; 856 rows, `read 5 s ago`); `fresh: true` read the 856 rows again in 4.4 s. Not checked: a list longer than 400 steps; a list that changes inside the 2 minutes without `fresh`.

## 0.5.76 — 2026-10-31

**`page options` waits for the page to draw the rows after each scroll and goes back when a step left a gap, so it does not skip rows.**

What was seen that made it necessary: on the real form the list of cities has 856 rows (read with slow steps of 40% of the box and 140 ms: 856). With the step of 0.5.75 (60% of the rows drawn, a fixed 70 ms) `options` read 846 and with a step of 90% it read 856, so the same call could miss rows depending on how late the page drew them. The same risk was in 0.5.72 to 0.5.75 (an 80% step with a fixed wait). The time per call was 9 to 13 s on that list.

Now, after each scroll, it waits (up to about 480 ms) until the first row drawn changes, reads the rows and, if none of them was in the window before the step, goes back half the step and halves the step size (down to 10% of the rows drawn). The limit of 400 steps stays.

How it was checked: the Chrome test list of 2000 rows draws its rows only after the list has been still for 300 ms; the question `R19` (111 rows) must give all 111. With the loop of 0.5.75 it failed in some runs (59, 101, 103 of 111; the reproduction depends on the timing of Chrome) and passed in others; with this loop it passed in 6 of 6 runs. The 184 tests pass. Checked on the real form (856 cities): `options` with `max 2000` and no `match` answered exactly 856 rows, from `6TH OF OCTOBER` to `ZZ_E2E_TRY_CIUDAD`, with no «may have more», in 22 s the first time and 15.8 s the second (856 both times). `match "AAC"` answered `AACHEN` in 15.7 s and `match "ZHENG"` answered `ZHENGJIANG | ZHENGZHOU` in 15.8 s. That is slower than 0.5.75 (9 to 13 s), and is the price of reading the whole list without gaps: every call with `match` scrolls the whole list, because this field does not filter its list when a search is typed. A list of 5000 rows would need about 90 s and reach the limit of 400 steps; use a narrower question there. Not checked: a list that long.

## 0.5.75 — 2026-10-31

**`page options` scrolls a menu by the rows already drawn, so a long list is read in far fewer steps.**

What was seen that made it necessary: on the real form (582 cities) each `options` with `match` took about 12 s for one or two rows, and a list of more than about 330 rows was cut at the limit of 400 steps (`PRAGA`). Each step moved the list by 80% of its box (248 px, 3 or 4 rows) while Vuetify keeps about 62 rows (4000 px) drawn around the box.

Now a step is the larger of 80% of the box and 60% of the span of the rows drawn, so no row is left out between steps. The limit of 400 steps stays; it now covers a much longer list. `fill` is not changed.

How it was checked: the Chrome test got a list of 2000 rows (40 drawn, a box of 120 px) and asks for `R1999`; it failed (`(none) … may have more`, cut at 400 steps) and passes now. The 184 tests pass. Checked on the real form: it did not make the calls faster (9.3 to 13.5 s for `AAC` and `ZHENG`), and it could skip rows (846 rows read against 856 in the list); both are in 0.5.76.

## 0.5.74 — 2026-10-31

**`page options` closes a menu that is open before it opens it, and leaves it closed.**

What was seen that made it necessary: on the real form, `options {field: "Ciudad de origen", match: "AAC"}` answered `AACHEN` the first time and `(none)` when the same call was repeated, and also after a call with another `match` on that field. Looking at the page between calls showed the cause: the menu of the first call was still open (a list with 62 rows) and pressing a field that has its menu open closes it, so the second call typed its search with no menu.

Now `options` closes an open menu first (Escape on the field and a click outside, waiting up to about a second for its rows to go) and does the same when it ends, so the next call finds it closed. For an autocomplete or combobox with `match` it also sets the search to an empty text, waits 300 ms and then types `match`. `fill` is not changed.

How it was checked: the Chrome test got an autocomplete that toggles its menu on a press of the field, lists a search only while the menu is open and stays open on a click outside; the second identical call failed with `Ciudad: (none)` (as on the real form) and both pass now. The 184 tests pass. A first version of this change (only the empty search before typing) did not fix the real form: the same `AAC` call still gave `(none)` the second time; that commit was replaced before being pushed. Checked on the real form: `match "AAC"`, `"AAC"`, `"ZHENG"`, `"AAC"` in four separate calls answered `AACHEN`, `AACHEN`, `ZHENGJIANG | ZHENGZHOU`, `AACHEN`. Each took about 12 s: the field did not filter its list when the search was typed (the list kept its 62 rows and 38491 px), so `match` was found by scrolling the whole list; see 0.5.75.

## 0.5.73 — 2026-10-31

**`code map_back` keeps at least 3000 bytes for endpoints on the first page; the services and models give way.**

What was seen that made it necessary: on the real project, `map_back tariff` showed 3 endpoints and `34 more`, because the front routes, the services and 53 models (many of them models of other modules that the services import) took almost all of the 8000 bytes.

Now, on the first page (`offset` 0), if the services and models would leave the endpoints less than 3000 bytes (or less than what they need, when they are fewer), lines of services are dropped from the end first, then lines of models, and the last line says `(… N more services and models not shown: narrow the query)`. Pages after the first are as in 0.5.68. A project whose services and models fit is answered as before.

How it was checked: a new test (a controller that reaches 80 services and 80 models, and 100 more endpoints) failed (1 endpoint on the first page, the answer cut in the middle of the models) and passes now (20 or more endpoints, some tables kept, the cut said, at most 8000 bytes plus the closing line); the earlier test that the tables survive 400 endpoints passes too. The 184 tests pass. Checked on the real project: `map_back tariff` showed 13 endpoints on the first page (3 before) and `24 more … offset 13`; `offset 13` showed 24 endpoints with none of the first 13 (13+24 = 37, as before); the first page dropped all 17 services and 29 models (`29 more services and models not shown`). The dropped models are not reachable by `offset`: only a narrower query shows them; all the services went before any model.

## 0.5.72 — 2026-10-31

**`page options` starts at the top of a menu and says «may have more» when it did not see the whole list.**

What was seen that made it necessary: on the real form (582 cities) `options` with `max 5` and no `match` answered `ZHENGZHOU … ZHUHAI` (the menu opened scrolled down) and, with `max 1` on a short list, the count of `more` was only the rows seen so far, so on a long list it would understate the total.

Now `options` scrolls the newest menu to its top before it reads, and the `(… N more …)` count is given only when the list was seen to its end (a native select, or a menu scrolled to the bottom). When it stopped because it had `max` rows and had not seen the end, the answer says `(… may have more: narrow with match, or raise max)`. `fill` is not changed.

How it was checked: the Chrome test of `options` got a menu that opens scrolled to row 120 and a native select with `max 1`; against the old `page.js` it failed with `PAIS 120 … (… 1 more …)` and with the new one it passes (`PAIS 000 … 004`, `may have more`; `Tipo: uno (… 1 more …)`). The 183 tests pass. Checked on the real screen: `fill` of `Proveedor` with a tariff name right after `fill` and after `options` of `Tarifario` answered `no option … among 3 seen` both times: the rows of the other menu did not mix into `fill` there, so it was left as it is. Checked on the real form (582 cities): `max 5` with no `match` gave `6TH OF OCTOBER | AACHEN | AARHUS | ABIYAN | ABU DABI (… may have more …)`, from the top. With `max 600` the list stopped at `PRAGA` after 400 steps (about 330 of the 582 rows) and said `may have more`: a list that long needs `match`. Seen on the same form: the same `match` twice gave `(none)` the second time (0.5.74).

## 0.5.71 — 2026-10-31

**`page options` lists only the rows of the newest menu.**

What was seen that made it necessary: on the real tariffs screen, `options` of `Proveedor` right after `options` of `Tarifario` answered the 8 tariff names followed by the 3 suppliers: the menu of the first field was still in the page, and `options` read every row of the overlay container.

Now it reads the rows of the last `.v-list` only, which is the one just opened. `fill` is not changed (it reads all the rows; a menu that is leaving could mislead it in the same way, and that was not checked).

How it was checked: the Chrome test of `options` got a step with an older menu earlier in the page (`STALE row`); it failed (`Origen: STALE row`) and passes now. On the real tariffs screen the old helper mixed the rows; with this version `Tarifario`, then `Proveedor`, then each again with `match "ZZ"` gave only the rows of each field (8 tariffs, 3 suppliers, `ZZ_E2E_TARIFF`, `ZZ_E2E Proveedor 2`). The 183 tests pass. Not checked: `fill` after another menu.

## 0.5.70 — 2026-10-31

**`code leftovers` takes `columns` (up to 10) and counts each one on its own line.**

What was seen that made it necessary: `leftovers` took one table and one column per call, so finding which column of a table held the `ZZ_` rows took one call per guess.

Now `columns: ["code", "name", …]` (alone or with `column`) answers one `leftovers table.col starting with ZZ_: N rows` line per column, and the warning to clean through the screen comes once, at the end, when some column has rows. With one `column` the answer is the same as before. More than 10 columns, or an invalid name, is refused. Only counts: no value is shown.

How it was checked: a new test failed (`leftovers needs table and column`) and passes now (3 columns: 2, 2 and 0 rows, the warning once, no value, a bad name and 11 columns refused); the earlier leftovers test still passes. The 183 tests pass. Checked on the real MySQL (tenant `demo.localhost`): 4 columns of `tm_proveedores` in one call gave 1 row in `nombre` and 0 in the other 3, the warning once; one `column` gave the same line as before.

## 0.5.69 — 2026-10-31

**New `page options {field, match?, max?}`: the choices of a select or menu, without choosing one.**

What was seen that made it necessary: when `fill` found no option it listed the first 5 and the count (`no option "AACHEN" among 582 seen`), and there was no way to see the rest or to look for a name.

Now `options` gives all the options of a native select, and of a Vuetify menu the rows seen while it scrolls (an autocomplete or combobox is searched with `match`). With `match` only the rows that contain it are kept; `max` (30 by default) stops the list and says how many more there are. A field that does not exist fails naming it; a field that is not a select or menu says so. `fill` and its error are unchanged. `page help` grows by about 300 bytes; `tools/list` is unchanged.

How it was checked: a new Chrome test fails without the action and passes with it, on a native select, a virtual list of 300 rows (with `match` and with `max`) and an autocomplete that answers a search. The 182 tests pass. The first real use (0.5.69) mixed the rows of two menus; see 0.5.71. Checked on the real form (new tariff, 582 cities, nothing saved: only 2 GET requests were captured): `Ciudad de origen` with `match "AAC"` gave `AACHEN`, with `max 5` it gave 5 rows and `5 more`, `País de origen` with `match "ALEM"` gave `ALEMANIA`. Seen: without `match`, a long list gives the rows in the order they were seen, not the first ones alphabetically (the 5 rows were `ZHENGZHOU` … `ZHUHAI`, the menu opened scrolled; the cause was not found). Not checked: a list longer than 400 scroll steps.

## 0.5.68 — 2026-10-31

**`code map_back` takes `offset` to page through endpoints.**

What was seen that made it necessary: when the endpoints did not fit in 8000 bytes, `map_back` said `… and 34 more endpoints not shown: narrow the query` and there was no way to see them except guessing a narrower query.

Now the cut line reads `(… and N more endpoints not shown: offset M for the next page, or narrow the query)`, and `offset M` starts the list at endpoint M. A page after the first leaves out the services and models (the first page gave them), so it fits more endpoints. An `offset` past the end shows no endpoints and no cut line. `code(help)` says it.

How it was checked: a new test (406 endpoints) failed (one page showed 59) and passes now: following the offsets shows every endpoint exactly once, and later pages carry no `model` line. The 181 tests pass. Checked on the real project: `map_back tariff` showed 3 endpoints and `34 more … offset 3`; `offset 3` showed the other 34, none of the first 3, and no services or models. Not checked: that the endpoints of the second page equal the ones of `flows` one by one. Seen, not changed: the first page shows only 3 endpoints because the services and models take most of the room.

## 0.5.67 — 2026-10-31

**`check` accepts a number as the value of a `where` entry.**

What was seen that made it necessary: `check` with `where {"id": 1341}` failed with the Go text `json: cannot unmarshal number into Go struct field checkArgs.where.id of type string`; only `{"id": "1341"}` worked.

Now a JSON number is read as the digits it was written with (`1341` is `"1341"`, a long number keeps all its digits, a leading zero still needs a text). `null`, `true`, `false`, an object or a list fail with `where "id" must be a text or a number`; the message is Go's, not the `Failed: … Next: …` form, because the arguments are refused before `check` runs.

How it was checked: a new test failed with the exact Go text above and passes now; the 14 tests of the package pass. Checked on the real server: `check` with `where {"id": 1}` and `tenant demo.localhost` no longer fails with the Go text; it reached the next step (`the sent body is not JSON`, the captured request was a GET). Not checked: the comparison itself against a real row (no JSON body was captured without sending a write); the tenant of `check` and `query` is the `fqdn` of the host (`demo.localhost`), not `demo` nor the uuid.

## 0.5.66 — 2026-10-31

**`page payloads` says how long ago the last request was captured, and after 30 s adds how to bring the helper back.**

What was seen that made it necessary: after a full reload of the tab without `page(load)`, `payloads` kept saying «23 requests captured» and showed the last request of the screen before, with nothing that told the helper was gone. A user compared the endpoints of two screens with it.

Now the first line ends with `; last one N s ago` (only when something was captured). From 30 s on it adds `If the page was reloaded since, the helper is gone and nothing new is captured: run page(load) again`. A quiet screen gets the same hint: the server cannot tell a quiet page from a reloaded one, so the text says «if».

How it was checked: a new test with a fake clock fails without the change (it does not build) and passes with it (5 s: age and no hint; 95 s: age and hint); vet and the suite pass. Checked on the real screen (tenant `demo`): with the helper loaded `payloads` said `last one 2 s ago`; after a full reload with no `page(load)` the helper did not exist (`window.__ws` was undefined) and, 45 s later, `payloads` said `last one 45 s ago. If the page was reloaded since… run page(load) again`. A quiet page with the helper (47 s) gets the same hint: the text says «if» for that reason.

## 0.5.65 — 2026-10-31

**New `page open {path}`: goes to a router path through the app's own Vue Router and refuses a path that no route owns.**

What was seen that made it necessary: the model typed the address of a screen taken from `code map` (`/pricing/sales-tariffs`). In the real app that address is a router path, and the URL needs the tenant as its first segment (`router.ts`: `createWebHistory('/<tenant>/')`). The browser took `pricing` as the tenant and the app showed its not-found screen, then the login. Read from the live router: `resolve('/pricing/sales-tariffs').href` was `/pricing/pricing/sales-tariffs` under that wrong base.

Now `open` resolves the path with the router of the page. A known path is opened (the app adds its base) and the answer says where it ended, with `redirected from … : session or permission?` when it is not the path asked. A path that only the catch-all route matches fails with up to 8 similar paths. Without a Vue Router in the page it says so. `help` lists it (about 300 bytes more); `tools/list` is unchanged.

Checked: a new Chrome test (a fake router) fails without the action and passes with it; vet and the 178 tests pass. Checked on the real screen (tenant `demo`, session started by the user): `open /pricing/sales-tariffs` and `/pricing/purchase-tariffs` ended at `/demo/pricing/…`; `/pricing/sales-tariffs/999999` was opened (the router owns the pattern, the record is not looked up); `/pricing/sales-tariff` and `/crm/tariffs` (the folder of the module, not a route) were refused with the similar paths; before login, `/pricing/sales-tariffs` was refused (no route without a tenant). Sizes seen on that screen: `state` 1096 bytes, `read` 382, `audit` 166. Not checked: the `redirected from` text in the real app, and a router that is not Vue Router.

## 0.5.64 — 2026-10-31

**An `opaqueredirect` answer (a `redirect: manual` request) is also shown as opaque and not counted as a failure.**

What was seen that made it necessary: 0.5.63 marked the opaque answer of a `no-cors` request but not the one of a `redirect: manual` request, which the browser also answers with status 0; it was left as a known defect in that entry.

Now a capture whose answer type is `opaque` or `opaqueredirect` is shown as `opaque (no-cors: its status cannot be read)` by `click` and `payloads` and is skipped by the `Problems:` line. A request that got no answer still shows `0 (no answer)`.

How it was checked: a test in a real Chrome that failed before (a `fetch` with `redirect: 'manual'` to a path that answers 302 was shown as `no answer`) and passes after; `go vet` and the suite with `-race` pass (exit code checked); `node --check page.js` is clean.

Checked on the real screen of acme (2026-10-31, with the reconnected MCP server): a `fetch` with `redirect: 'manual'` to a local server that answers 302 showed `GET /go opaque (no-cors: its status cannot be read)` in `click` and in `payloads`, with no `Problems:` line.

## 0.5.63 — 2026-10-31

**An opaque answer (a `no-cors` request to another origin) is shown as opaque and is not counted as a failure.**

What was seen that made it necessary: in the real check of 0.5.60, a request that did finish was counted by `payloads` as `Problems: 1 with no answer (status 0)`, because the browser gives status 0 to the opaque answer of a `no-cors` fetch.

Now the helper marks a capture whose answer type is `opaque`. `click` shows `GET /path opaque (no-cors: its status cannot be read)` instead of `0 (no answer)`, `payloads` shows the same instead of the status, and the `Problems:` line and the backend-log lookup skip it. A request that really got no answer still shows `0 (no answer)` and still counts. `tools/list` does not change.

How it was checked: a test in a real Chrome that failed before: a click whose fetch is `no-cors` to a second server says `opaque` and not `no answer`, and `payloads` has no `Problems:` line; the suite with `-race` passes (exit code checked); `node --check page.js` is clean.

Checked on the real screen of acme (2026-10-31), with the helper of this version served from a local static server (the running MCP server was still the previous build): a `no-cors` fetch to another local server showed `GET /x opaque (no-cors: its status cannot be read)`, and a fetch to a closed port still showed `GET /x 0 (no answer)`. Not checked: an `opaqueredirect` answer (a `redirect: manual` request) was not marked as opaque here; 0.5.64 does it.

## 0.5.62 — 2026-10-31

**`click` and `press` show the URL change with parameter names, never values.**

What was seen that made it necessary: in the real run of 0.5.61, clicking «Nueva Cotización` came back as `[BLOCKED: Cookie/query string data]`: the line `URL: <before> → <after>` still carried the whole query string, which 0.5.56 had removed only from `state`.

Now that line uses the same form as `state` (`/path ?name1,name2 #hash`). The change is still detected by comparing the full addresses, so a change of only a value is reported. `tools/list` does not change.

How it was checked: a test in a real Chrome that failed before (`/next?token=SECRET9&id=7#top` was shown whole) and passes after (`/next ?token,id`); the suite with `-race` passes (exit code checked, not only the last line); `node --check page.js` is clean.

Not checked: the other lines of the answers that can hold an address (alerts, console errors, the text of a dialog): they show what the page wrote and are not cleaned.

## 0.5.61 — 2026-10-31

**`page download {report:true}` lists the files the session saw appear; `code leftovers` counts the test rows left in a table.**

What was seen that made it necessary: twice in this work an export left a file with customer data in `~/Downloads`, and the warning to delete it was written by hand each time; and the rows a test leaves (`ZZ_`) were counted by hand with `query`.

Now `download {report:true}` answers the files that `download wait` reported this session, with their size and the folder, and says that the user can delete them (the server does not). `code leftovers {table, column, prefix?, tenant?}` answers `leftovers table.column starting with ZZ_: N rows` (a count, never a value; `_` and `%` of the prefix are not wildcards) and, when N is not 0, says that they are test rows to clean through the screen and to mention in the report. The prefix is 1 to 20 letters, digits, `_` or `-`; table and column are valid names only. Both only list and count: nothing is deleted. `code(help)` lists the new action; `tools/list` does not change.

How it was checked: 2 tests that failed before: the report is `none` at first and then lists a pdf and an xlsx (with the folder and no cell value); `leftovers` counts the 2 `ZZ_` rows of 5 without showing them, does not take `ZZXC` for a match, says 0 rows for another prefix, and refuses a table name with `;` and a prefix with a quote. The suite with `-race` passes.

Not checked: `leftovers` against MySQL on the real database (the `LIKE … ESCAPE '!'` is standard and was run on SQLite); a file that appeared before `arm` is not listed; the list is lost when the server restarts.

## 0.5.60 — 2026-10-31

**`click` and `press` say when a request was still pending; `payloads` opens with a summary of the failed requests.**

What was seen that made it necessary: `click` waits about 2.5 s for the answers. When a request was slower, it could report `No effect seen` and the agent took the click for dead. And in `payloads`, one failed request among ten is easy to miss: in the real session the console had `Cannot read properties of undefined` and nobody looked.

Now, if any request counted by the helper has not answered when `click` or `press` writes its answer, the answer has `Still pending: N request(s) had not answered when this was written (it waited about 2.5 s), so the effect may be incomplete. Next: page(payloads) later shows how they ended.`, and `No effect seen` is not said. `payloads` adds, under its first line, `Problems: 1 with 4xx, 1 with 5xx, 1 with no answer (status 0) of N captured` when any captured request (all of them, not only the shown ones) failed, and nothing when none did. It is information; nothing is refused. `tools/list` is unchanged.

How it was checked: 2 tests that failed before: in a real Chrome, a click whose request answers in time does not say pending, and with a request left counted by the helper a click with no effect says `Still pending` and not `No effect seen`; and the summary counts 4xx, 5xx and status 0 over all the captures and is absent without failures. The suite with `-race` passes.

Checked later on the real screen of acme (2026-10-31): a button added in memory called a local server that answers after 8 s; `click` answered `Still pending: 1 request(s)…` and not `No effect seen`. The request ended as status 0 (a `no-cors` fetch has an opaque answer, whose status is 0), so `payloads` counted it as «no answer»: a `no-cors` request is shown as a failure. Not checked: a slow request of the app itself; the 2.5 s is the helper's, not configurable.

## 0.5.59 — 2026-10-31

**`page verify` takes `check METHOD address` as evidence: what `check` found about the stored row.**

What was seen that made it necessary: until 0.5.58, `verify` could back a claim only with a captured request or a downloaded file, so «the row was saved as sent» could not be tied to what the database said, which is the thing `check` already finds.

Now `check` tells the page tool, after each comparison, how many fields it compared, how many were different and how many only equivalent (`empty~`, `space~`), by the request it compared (`POST /api/quotes`). `verify {claim, evidence: "check POST /api/quotes"}` answers `OBSERVADO` when the last check of that request found no difference, `NO VERIFICADO` when it found some (`check found N differ of M fields`) or none was run, and `INFERIDO` when the fields were only equivalent or an interceptor was seen since `load`. `check` does not change: its answer and its arguments are the same, and `tools/list` is unchanged (1431 bytes). `query` is not accepted as evidence: a count or a row says nothing about which claim it backs.

How it was checked: 2 tests that failed before (they did not compile): `check` notes 4 fields and 0 differences for an equal row and a difference for another row; `verify` gives each of the five states above, including an interceptor. `go vet` and the whole suite with `-race` pass.

Not checked: on the real screen with a real `check`; a check of the same request run for two different rows counts only the last one; the note lives in memory and is lost when the server restarts.

## 0.5.58 — 2026-10-31

**`WEBSCOPE_LOG`: only the error lines written since the click or key began, not the last ones of the file.**

What was seen that made it necessary: checked on the real screen of acme (a 500 forced with `simulate`), the three lines that 0.5.57 added were errors from the day before and from hours earlier, with no relation to the request: an agent could blame its click for an old error.

Now `click` and `press` ask the listener to note where the log file ends (`/logmark`, which answers the offset) before the action, and the lines added afterwards come from the bytes after that offset (`/log?from=N`); `payloads` uses the offset of the last click or key. No clock and no timestamp format are needed, so it works for any log. Without a mark (`payloads` before any click), or if the file was rotated (it is shorter than the mark), it reads the end of the file as before. Nothing else changes: up to 3 lines, 200 characters each, only on status 0 or 5xx.

How it was checked: a test in a real Chrome that failed before (it showed the old error line): the log has an old error before the click, the failing request writes a new one, and `click` and `payloads` show the new line and not the old one nor the normal lines. The first version of the change deadlocked `payloads` (it held the lock that `logLines` took); the test caught it (timeout) and it is fixed. `go vet` and the whole suite with `-race` pass.

Not checked: on the real screen (needs one more reconnect); a backend that writes its error to the log after the answer reaches the screen (late lines are missed: the helper reads the log about 550 ms after the click); a log written by another process between the mark and the click, which counts as caused by the click; several clicks at once.

## 0.5.57 — 2026-10-31

**`WEBSCOPE_LOG`: when a request ends with status 0 or 5xx, `click`, `press` and `payloads` add the last error lines of the backend log.**

What was seen that made it necessary: in the session of 0.5.53, a request with status 0 was a fatal PHP error, and it took several steps to see it because the log was somewhere else.

Now, with `WEBSCOPE_LOG` set to a file, a click or key that caused a request with no answer (status 0) or a 5xx adds `Backend log (the last error lines of WEBSCOPE_LOG, as the log wrote them):` and up to 3 lines (the last ones that contain fatal, exception, error, panic, stack trace or uncaught; 200 characters each; read from the last 64 KiB of the file). `payloads` adds the same when any request it shows failed. The helper asks the local listener for the lines on a new route, `/log`, which needs the token like the others. Without `WEBSCOPE_LOG`, or without an error line, nothing is added and nothing fails. `tools/list` is unchanged.

How it was checked: 2 tests that failed before (they did not compile). In a real Chrome with a log file: a click whose request answers 200 brings no log, a click whose request answers 500 brings the fatal-error line and not the normal lines, and `payloads` brings it too; with no log configured the lines are empty. `go vet` and the whole suite with `-race` pass.

Not checked: a real PHP log (the format of each project differs; the match is by words, and a line that says «error» without being one shows); a log that rotates between the error and the click; a log on another machine; the lines are the log's own text and can hold data (a SQL with values, an address with a token): they are cut to 200 characters and the README says so, but they are not cleaned.

## 0.5.56 — 2026-10-31

**`page state`: the URL line carries the names of the query parameters, never their values; a 404 screen is said on the first line; over the limit it drops whole lines instead of cutting one.**

What was seen that made it necessary: in the session of 0.5.53, the answer of `state` reached the agent as `URL…(+1043 chars)`: the output of the Chrome tool was cut at the line that began with the URL. A URL with a query string can hold a token, and it is what output filters cut. And with a limit, `state` could stop in the middle of a string (`Title: A title that is long enough to be cut in the m…(+81 chars)`).

Now the line is `URL: /path ?name1,name2 #hash` (the hash is kept without its own query), a title or a heading (`h1` to `h3`) that says 404 or not found puts `Looks like a 404 page of the app … Next: open the right address.` first, and when the answer goes over `max` (3000 characters by default) the lines that do not fit are dropped and the last line says how many (`(… N more lines not shown: raise max)`). A line longer than `max` that is alone is still cut. The format stays text, one fact per line: the plan said JSON with fixed fields, but the text is shorter in tokens and the agents' flows already read it; what cut the answers was the URL and the limit, and both are fixed here.

How it was checked: 2 tests in a real Chrome that failed before (the URL line showed `token=SECRET9`, a 404 title was not said, and the limit cut the title in the middle) and pass after, with a normal screen not called a 404; the rest of the suite with `-race` still passes.

Not checked: that the Chrome tool no longer cuts the answer (the cause was inferred from where it cut; it needs one run on the real screen); `payloads` still shows the whole address of each request, with its query, because the agent needs it to tell requests apart; a hash that holds a router query (`#/p?id=3`) loses it; a legitimate screen that says «not found» in a heading is called a 404.

## 0.5.55 — 2026-10-31

**`page verify {claim, evidence}`: a table of the claims of a report, with a state that the server decides.**

What was seen that made it necessary: the same session as 0.5.53. The final report said what the agent believed, with nothing tying each sentence to something seen.

Now `verify {claim, evidence?}` adds a claim and answers `n. STATE claim`. `evidence` is a reference: `capture METHOD address` (a request `page` captured; the match is the one of `parity`) or `download` (a file that `download wait` found). The state is `OBSERVADO` when the reference exists, `INFERIDO` when a capture exists but an interceptor was seen on the page since the last `load` (the label of 0.5.53 stays on for the rest of that load), and `NO VERIFICADO` when there is no evidence, no request matches, no file was found, or the text is not a reference (free text never counts). The caller cannot set the state. `verify {report:true}` prints the table (`n. STATE claim (evidence: …)`), `{clear:true}` empties it; up to 50 claims of 200 characters. It is answered by the server, optional, and blocks nothing. `tools/list` is unchanged.

How it was checked: 3 tests that failed before (they did not compile) and pass after: a real capture is OBSERVADO, a missing capture, free text and `download` without a found file are NO VERIFICADO, a found file is OBSERVADO, an interceptor downgrades a capture to INFERIDO, and the report lists a claim without evidence as NO VERIFICADO and `clear` empties it. `go vet` and the whole suite with `-race` pass.

Not checked: a session where an agent builds its report from the table; whether `capture` is enough evidence for effects that only the database shows (that is `check` and `query`, whose results `verify` does not see); the table lives in memory and is lost when the server restarts.

## 0.5.54 — 2026-10-31

**`page download`: `{arm:true}` before a real click and `{wait:true}` after it, to prove that a file was downloaded.**

What was seen that made it necessary: the same session as 0.5.53. An export was reported as downloaded after checking only the HTTP answer and the bytes of a file built by the agent; no file had reached the downloads folder.

Now `download {arm:true}` notes the files already in the downloads folder (`WEBSCOPE_DOWNLOADS`, else `~/Downloads`) and `download {wait:true, seconds?}` (10 s by default, at most 60) waits for a new or changed file that stops growing, ignoring `.crdownload`, `.tmp`, `.part` and hidden files. It answers the name, the size, the type by the first bytes (`PK` plus `xl/workbook.xml` is xlsx, `word/document.xml` is docx, `%PDF` is pdf, plain text, or unknown) and the time; for an xlsx also the header names (first row, at most 30, 40 characters each) and the row count. No value of any cell is shown. With no file in time the answer is `Failed: no file appeared in <folder> within N s, so nothing was downloaded…`, marked as an error. It is answered by the server (no snippet) and it is optional: nothing else changes. `page(help)` lists it; `tools/list` is unchanged.

How it was checked: 4 tests that failed before (they did not compile without the action) and pass after, with an xlsx built in the test: the new file with headers and rows and without the cell value, a file that was there before `arm` is not reported, the type comes from the bytes and not from the name, a `.crdownload` alone fails after waiting the limit, and `wait` without `arm` fails. `go vet` and the whole suite with `-race` pass.

Not checked: a download through the real Chrome (the folder Chrome saves to may not be `~/Downloads`: set `WEBSCOPE_DOWNLOADS`); a file that Chrome renames after it ends (`file (1).xlsx` is a new file and is reported as such); xlsx whose first sheet is not `sheet1` by name sorting; `.xls` and `.csv` get only the type.

## 0.5.53 — 2026-10-31

**`page` marks a result as seen through an interceptor when `fetch`, `XMLHttpRequest.send` or the anchor `click` were replaced after the helper loaded.**

What was seen that made it necessary: in one session an agent reported «the export downloads the Excel» when no file had been downloaded. It had swapped the real click for a JavaScript interceptor and checked only the HTTP answer and the content of the file; nothing in the answers of `page` said that the flow was not the real one.

Now the helper keeps the three functions as they are once it is in place and compares them on every action and every 400 ms. When any differs, the answers of every action that goes through the page (`state`, `click`, `fill`, …) start with «Interceptor: <names> replaced after the helper loaded. What follows is what the page did with that patch, not what a real click did: do not report it as a check of the real flow.», and `payloads` starts with the same kind of line (the helper tells the listener by a new route, `/tamper`). It is a label, not a block: nothing is refused, and with no replacement nothing is added. If the patch is undone the label goes away.

How it was checked: a test in a real Chrome (`TestAnInterceptorPutOnTheFetchIsMarkedInStateAndPayloads`) replaces `fetch` after `load`; it failed before the change (no mark in `state` or `payloads`) and passes after, and `state` before the replacement has no mark. `go vet`, the whole suite with `-race` and `tools/list` (1431 bytes) were run.

Not checked: a page that replaces `fetch` before the helper loads (it is taken as the page's own, not marked); `XMLHttpRequest.open` and the constructor, which legacy pages replace themselves; a patch that is put and undone between two ticks of 400 ms; a real agent session. The state of evidence (`verify`) and the download action are still planned (ROADMAP, «Informes honestos»).

## 0.5.52 — 2026-10-30

**`code snap` takes a key of several columns, and `page load` says when the page still holds the helper of an older build.**

What was seen that made it necessary: in the acme sessions of 2026-10-30, 7 `snap` calls failed because the row is identified by several columns (`COTIZACION_ID,CAMPANA_ID,CLIENTE_ID`) and `key` took one. And while checking 0.5.51 on the real screens, `page(load)` run again after a rebuild did nothing in a tab that already had the helper (it installs once), so the tab kept answering with the old code and the new behaviour could not be told from the old one until the page was reloaded.

Now `key` is one column or several separated by commas; the key of a row is their values joined with `|` («changed 1|a: …»), a column of the key that does not exist is named, and a repeated key says to use several columns. The helper carries a version (the first 8 hex digits of the hash of `page.js`); the line that `page(load)` returns stops with «Failed: an older helper is in this page: reload the page, then page(load)» when the page holds a helper of another version, and loads as before otherwise. The line is longer (about 110 bytes).

How it was checked:
- Tests written first and failing: a key `id` that repeats fails, `id, part` works, the diff names rows as `1|a`, a missing column of the key is named; the bootstrap checks the version, passes `v=` and `page.js` records it. The suite passes with `-race`; `go vet` is clean.
- Run after `/mcp` against acme: `snap` with `key: "id_tarifario,id_servicio,id_variacion"` on `app_tipo_tarifario_servicios` (tenant demo) saved 103 rows and `snap_diff` said no changes. In a real tab the helper recorded its version, and with another version set the bootstrap answered «Failed: an older helper is in this page…» (a helper of an older build was simulated by changing the recorded version; no real older helper was left in a tab).
- Not checked: `snap_diff` after a real change with a composite key outside the test database. Not done: running `load` and an action in one step, because the helper is lost at every navigation and the call has to reach the browser through `javascript_tool` anyway.

## 0.5.51 — 2026-10-30

**`page shape` names a field by what the screen shows, leaves out the options of a list and the pagination, and `parity` ignores accents and no longer merges «Flete 1» with «Flete 2».**

What was seen that made it necessary: in the real Tarifario de ventas (legacy against new) the legacy listed fields by their technical name (`lstPaisOrigen_tar_BC`, `cnt_txtVigencia_tar_BC`) next to the labelled ones, nine options of a select2 dropdown as if they were buttons, and the new screen listed «Primera página», «Página siguiente» and a Vuetify field named «Open». 0.5.50 would also have merged «Flete 1» and «Flete 2» into one name.

Now, in `page.js`, a field whose label is only its name or id takes the first line of the text around it when that is 40 characters or less; buttons inside a list of options (`.select2-results`, `[role=listbox]`, `[role=option]`, `.v-list`) or a pagination (`.v-pagination`, `.v-data-table-footer`, `[role=navigation]`) are left out; a field named «Open» is left out. In `parity`, names are compared without accents («Pais» is «País»), and only an id at the end counts as a data row: three digits or more («Ruta 1004»), or any digits after `-`, `_` or `#` («V-2»). «Flete 1» and «Flete 2» stay two names.

How it was checked:
- Test written first and failing: accents and case match, a long row id is one name, and a missing «Flete 2» still shows. 153 tests pass with `-race`; `go vet` is clean.
- Run against the real Tarifario de ventas (IMPO AIR) after `/mcp`: the legacy went from 21 to 12 buttons (the nine options of the select are gone) and the technical names became «Pais Origen ×2», «Ciudad Origen ×2» and so on; `Tarifario` and `Proveedor` still pair with the new screen (`changes` lists them) and `Open` is gone. A first run of this version removed every field with the aria-label «Open», including `Tarifario` and `Proveedor`; the real screens showed it and the filter now looks at the field's own label.
- Not checked: the fields of the new form are «only in legacy» because the dialog was closed in that capture, which is a difference of state and not of screens. The column «LISTA PRECIOS» against «Lista de precios» stays unmatched (the words differ, not the accents). The text around a field is a guess: a layout where the first line of the parent is not its label gives a wrong name. `page.js` has no automated test (it needs Chrome).

## 0.5.50 — 2026-10-30

**`page parity` treats data rows as one name, groups repeated changes and skips labels made only of digits.**

What was seen that made it necessary: run against the real Tarifario de ventas (legacy against new, IMPO AIR), the new screen listed 10 fields «Seleccionar la ruta V-N» and 10 buttons «V-N», one per table row, which are data and not structure; `Proveedor: select-one → text` came out twice; the legacy listed the fields «1», «2», «3», «4» (unlabelled inputs).

Now the digits at the end of a name count as `#` when names are matched and shown, so «V-2» on one side and «V-1» on the other are the same name, and ten of them are one line «V-# ×10». A change of kind that repeats is one line with ×N. A field whose label is only digits is left out. Without those cases the answer is the same as in 0.5.49.

How it was checked:
- Test written first and failing: three buttons V-1..V-3 against V-7 are one name on both sides; digit labels are skipped; a repeated change is one line with ×2. 153 tests pass with `-race`; `go vet` is clean.
- Run against the real Tarifario de ventas (IMPO AIR, legacy and new) after `/mcp`, with `kinds: "field,column"`: «only in new» went from 24 lines to 6 (`Seleccionar la ruta V-# ×10` is one line), `Proveedor: select-one → text ×2` is one line, and the fields «1» to «4» are gone.
- Limit: «Flete 1» and «Flete 2» are also one name, so a missing «Flete 2» is hidden when «Flete 1» exists. Matching by the visible label of a technical name (`lstPaisOrigen_tar_BC`) is still not done.

## 0.5.49 — 2026-10-30

**Failures of `code` say what to do: `legacy` lists the folders that exist, a missing table says to pass `tenant`, and a call with `help:true` or `args` as JSON text is read.**

What was seen that made it necessary: in the acme sessions of 2026-10-30, 3 of 6 `code legacy` calls and 12 of 39 `code fields` calls failed. `legacy` said `no folder "…/tipo_tarifario" in WEBSCOPE_LEGACY` without saying which folders exist; `fields` without `tenant` read the central database and answered `Table 'acme.app_tarifario' doesn't exist`. Two agents also called `code {help: "true", topic: "migration"}` and `args` as a JSON text, and got `unknown action ""`.

Now `legacy` with a missing folder adds the first 15 folders of the nearest parent that exists. A «table doesn't exist» error (1146) of `fields`, `snap` or `rows` called without `tenant` adds «pass tenant to read the one of the app». A call with no action and `help` set to `true` is the action `help`, and `args` given as a text that holds an object is read as that object (`page` takes the same call, so it gets both too). A text that is not an object is still refused.

How it was checked:
- Tests written first and failing: the missing folder lists its siblings (and the root's folders when no parent exists); the hint appears only without `tenant`; `help` flag and `args` as text are read. The full suite passes with `-race`; `go vet` is clean.
- Not checked: against the real acme legacy folder, nor that an agent now gets the call right at the first try. `snap` with a composite key is not done.

## 0.5.48 — 2026-10-30

**`page parity {a, b, kinds?}` shows a repeated name once with ×N, and `kinds` limits what is compared.**

What was seen that made it necessary: in the parity of the CRM tariff screens, «only in legacy» listed 59 lines, almost all the same `chk_id[]` checkbox repeated and the step buttons of a four-step wizard, so the agent had to read the answer by hand to find the real gaps (a missing filter, a select that became a combobox).

Now a name that repeats is printed once with its count («field chk_id[] ×8»), and `[]` at the end of a name is ignored when matching. `kinds` (a list of `field`, `button`, `column`, `tab`, `heading`) compares only those kinds; an unknown kind fails and lists the valid ones. Without `kinds` the answer is the same as before, except for the ×N.

How it was checked:
- Tests written first and failing: a repeated name gives one line with ×3; `kinds: "field"` leaves the buttons out; an unknown kind fails. The tests of the package pass with `-race`; `go vet` is clean.
- Not checked: matching by the visible label when the legacy name is technical (`lstPaisOrigen_tar_BC` against «País de origen»): it needs the label of each field from `page.js`, and is left for another version. Not run against the real acme screens.

## 0.5.47 — 2026-10-30

**`code help {topic?}`: the server tells the agent when and how to use its tools for a migration.**

What was seen that made it necessary: the user asked for parity between an old and a new system many times, and the sessions of the test bed never used `legacy`, `flows`, `cases`, `rows`, `page shape` or `page parity`. The steps and the choice of tool lived in skills and in the project's own `CLAUDE.md`, which a server does not deliver: a session in another project had neither (its `CLAUDE.md` still named the tools of the old server, and the skills were only in this repository). The knowledge has to travel with the server. A second defect on the way: a failed `code` call ended with «Next: code(help) lists the actions», and `code` had no `help`.

Now `code help` lists the actions with what each is for, and `code help {topic: "migration"}` returns the eight steps of a migration (stories, legacy side, screens, requests, writes, cases, unit tests, report) with the tool of each and the limits of each tool; it is embedded in the binary. The instructions of the server add one sentence: for a migration, parity, user stories or test cases, call that first. The skills stay for projects that load them; the text is no longer only there.

How it was checked:
- Tests written first and failing (`undefined: codeActions`): help names every action; every listed action is known to the dispatcher; the playbook names only actions that exist (it caught «legacy code is» read as an action, so the text was reworded); the playbook stays under 4000 bytes; an unknown topic lists the known ones. 56 tests of the package pass with `-race`; `go vet` is clean.
- `tools/list` stays at 1431 bytes (the limit is 2500); the instructions of `initialize` grew to 1571.
- Not checked: that a model in a fresh session of another project reads the sentence and calls `help` when asked for parity; it needs a session after `/mcp`.

## 0.5.46 — 2026-10-29

**`code rows` leaves out the columns that pick the rows whatever their case.**

What was seen that made it necessary: the first run of 0.5.45 on the two `ZZ_` quotes of the test bed (one created by each system, both now `BORRADO`) listed `COTIZACION_ID` as a difference. It was asked with `cotizacion_id` and the database names it in capitals, and the name was compared as typed.

Now the comparison ignores case. The real run gave: 42 columns, 38 equal, 3 differ once the key is out (`MOTIVO_RECHAZO` empty on one side and filled on the other, `DESCRIPCION` with the same length and another text, `USUARIO` in another case) and the same count of child rows on both (1 log, 1 version, 6 general data, 10 instructions, 12 follow-up activities). It is what the by-hand comparison found.

How it was checked:
- A test written first and failing (`2 columns, 0 equal, 2 differ`), with a capitalised column asked in lowercase; 143 tests pass with `-race`, `go vet` is clean.
- Not checked: that the counts of the real run were read after the fix; they are the ones printed by 0.5.45, whose only error was the key column.

## 0.5.45 — 2026-10-29

**`code rows {table, a, b, children?, tenant?}`: how two rows of one table differ, without a value.**

What was seen that made it necessary: the write test on both systems (a `ZZ_` quote on each) was compared by hand with `query`, column by column, and the child rows were counted one table at a time. That found `MOTIVO_RECHAZO` filled by one system and empty in the other, and the case of `USUARIO`, but it is the step a person repeats for every action of every module.

`a` and `b` are `{column: value}` that pick one row each (more than one row is an error that asks for another column). The answer is the count of columns compared, equal and different, then one line per differing column with its class: `a filled, b empty`, `a NULL, b empty`, `case only`, `spaces only`, `same number, other text` (`7` and `007`), or `differs (a N chars, b M chars)`. The columns that pick the rows are not compared and no value is printed. `children` is `{child table: column}`: the rows of each table that carry the first value of `a` and of `b`, with `≠` when the counts differ. It only reads, in a read-only transaction; every name is checked as a plain identifier. The text of `tools/list` grew by about 60 bytes.

How it was checked:
- Tests written first and failing (`unknown action "rows"`): every class of difference, no value in the answer (`SECRET_NOTE` and the others are absent), the children counts with `≠`, two equal rows, and eight refusals (no table, a table with `;`, no `b`, a column with a backtick, no row, two rows, a bad child name, an unknown table). 51 tests of the package and 142 in all pass with `-race`; `go vet` is clean.
- Not checked: on the real quotes of the test bed (it needs `/mcp` to load this version); MySQL types other than text (dates and decimals are compared as the driver returns them as text, so `1.50` and `1.5` are «same number, other text»).

## Note on 0.5.31 — 2026-10-29

The condition of the skill `parity-tests` (the `tester` agent writes tests of a real service that fail on a planted regression) was met in part. On the quotes module of the test bed the agent wrote two tests of `QuoteService::isApprovable` for a rule the legacy code has (`grabar_aprobar_cotiza.php:70-72`: no approval without a client): an empty and a null client give `false`. Both passed, and both failed with the check inverted (`Failed asserting that true is false`); the code was restored and its `git diff` was empty. Checked by hand afterwards.

Limits: the tests use no database, because the `.env` of that project points at a live demo tenant and `phpunit.xml` has no test connection. So the happy case of approving and `create()` (which builds `DocumentSequenceService` inside the method) are not covered. A client of only spaces is left open: the legacy compares `== ""`, the new code rejects it (`filled('  ')` is false); whether the legacy trims the value first is not known.

## 0.5.44 — 2026-10-29

**The columns section of `code legacy` tells a column that is written from one that is only read.**

What was seen that made it necessary: in 0.5.43 a column counted as named when a backend file had it between quotes, so a `'estado' => $this->estado` in a Resource, a validation rule or a `where('estado', …)` hid a column that nothing stores. A false «named» is a missed gap, and the user asked for precision first.

Now three groups: «named nowhere in the backend»; «named only where it is read, never assigned or filled» (a Resource, a Request, a filter); and «written in the backend, but not in the module's folders». A column is written when it is assigned: `'col' =>` in a file that is not a Resource, Request or Collection, `->col =` (also `.=`, `+=`, `-=`, not `==`), or a name in a `$fillable` or `$guarded` list. A column written inside the module's folders is in none of the groups.

How it was checked:
- The test has a column per case: one in a Resource (`solo_lectura`), one in a Request (`en_request`), one in a `where` (`filtro_col`), one in `$fillable` (`rellena`, in none of the groups), one written in a shared folder (`usuario`), one named nowhere. It failed first (the new groups did not exist), then passed; 48 tests pass with `-race`, `go vet` is clean.
- Real quotes legacy: 267 columns on 18 tables, and the three groups are empty, so every column the legacy writes is assigned somewhere in the module's folders.
- Not checked: a write by a path the rules do not see (`DB::table()->insert($data)` with an array built elsewhere, `fill($request->all())`); then the column would show as «only read». A count by hand of which of the 267 are assigned by each rule.

## 0.5.43 — 2026-10-29

**The columns section of `code legacy` splits what it finds in two groups, so a doubtful column is never reported as a gap.**

What was seen that made it necessary: in 0.5.42 a column counted as named when any backend file had it, so common names (`estado`, `usuario`) hid real gaps; naming only the module's files would swap that for false gaps, since shared code outside the module can write a column too.

Now the section prints `checked N columns on M tables; module folders: …` and two groups: «named nowhere in the backend» (the sure ones) and «named in the backend but not in the module's folders (who writes them?)» (to check by hand). The module folders are the `app/Modules/Area/Module/` of the controllers, services and models that `map_back` finds for the module. A name still counts when a read names it.

How it was checked:
- The test now has the three cases: a column named in the module, one named only in a shared folder (`usuario`) and one named nowhere (`chk_flete`, with `chk_flete_nuevo` in the module not hiding it). It was written together with the code, not failing first; it fails on 0.5.42 because the headings do not exist. 48 tests pass with `-race`, `go vet` is clean.
- Real quotes legacy: 267 columns on 18 shared tables, both groups empty, with 20 module folders (the services import models of other modules, so «the module» is wide).
- Not checked: whether the new code writes a column (a read names it too); the `chk_*` flags, which are PHP variables.

## 0.5.42 — 2026-10-29

**`code legacy` reads the columns of SQL that PHP builds by concatenation, and says how many it checked.**

What was seen that made it necessary: the first run of 0.5.41 on the real quotes legacy answered `-`, and the 0.5.41 entry below read that as «the legacy writes through stored procedures». That was wrong. The SQL is inline, in `procedimientos/cotizaciones.php` (`INSERT  INTO  app_cotizaciones  (cotizacion_id, …," .` then the rest of the list on the next line as another string); the parser could not read a list cut by `" . "`.

Now a `" . "` between two strings is read as a space, so a list or a `SET` built in pieces is read whole. The section also prints `checked N columns on M tables`, so an empty answer says what it covered.

How it was checked:
- The test of 0.5.41 grew an `INSERT` and an `UPDATE … SET` split by concatenation and failed (`otra_col`, `campo_union` lost), then passed; 48 tests pass with `-race`, `go vet` is clean.
- Real quotes legacy: the file above gives 33 tables and about 400 columns (`app_cotizaciones` 32 columns, among them `motivo_rechazo`). Every one of the 32 is named somewhere in the backend, so the section is empty for a true reason, but the test is loose: a name such as `estado` or `usuario` is named by any file.
- Not checked: that a column is written by the new module's own services (it counts a name anywhere in the backend); the `chk_*` flags, which are PHP variables of a call and not columns in the file.

## 0.5.41 — 2026-10-29

**`code legacy {path, module}` lists the columns the legacy writes that the new backend never names.**

What was seen that made it necessary: when the old and the new system share one database, a column only the legacy writes is lost without a warning, and until now it was found only if a test action happened to touch it (the seven `chk_*` flags of the quotes were found by hand). `legacy` compared tables, not columns.

Now the answer of `legacy` with `module` ends with a section «columns the legacy writes and the backend never names», one line per shared table. The columns come from the SQL of the legacy files: the list of an `INSERT`, the names assigned by `UPDATE … SET` and by `ON DUPLICATE KEY UPDATE`, comments skipped and names built from a PHP variable left out. A column counts as named when any PHP file of `WEBSCOPE_BACKEND` has it between quotes or after `->`, case apart. It prints names, never values; without `WEBSCOPE_BACKEND` it says it did not compare.

How it was checked:
- A test written first and failing: an `INSERT` spread over lines, an `UPDATE … SET`, a commented statement, a variable in the list and a table only the legacy has; the listed columns are exactly the ones the backend does not name, and `chk_flete_nuevo` in the backend does not hide `chk_flete`.
- `go vet` and `go test -race ./internal/code` pass (48 tests).
- Run on the real quotes legacy: the section answered `-` (see 0.5.42: the parser missed SQL split by `" . "`).
- Not checked: a legacy that writes with inline SQL beyond the fixture.

## 0.5.40 — 2026-10-29

**`page fill` warns when a name fits more than one field.**

What was seen that made it necessary: on the legacy quotes screen the list filters and the form below them share labels (`ORIGEN`, `DESTINO`, `Vendedor`, `Nombre del cliente`). `fill {"ORIGEN": …}` answered `ORIGEN: ok` and had written into the list filter, not into the form, which showed `...` and was found by reading the values one by one. A dialog's field is already chosen before the page's; a page with two panels has no dialog.

Now, when the first of the three ways of finding a field that gives a result (exact label, name, id or placeholder, label that contains the text) gives more than one, `fill` still fills the first (a dialog's before the page's, as before) and the line of that field ends with `(warning: 2 fields answer to this name; filled #e1, the others are #e2. Name one by its id to be sure)`, naming up to three of the others by id, `[name=…]` or label. A name that fits one field answers as before, and an id still picks one without a warning.

How it was checked:
- A real-Chrome test written first and failing (`Estado: ok` and nothing else): two selects labelled `Estado` give the warning with both ids; `fill {"e2": "dos"}` gives `e2: ok` with no warning; a name that fits one field (`Nombre`) gives none.
- `go test -race ./...` passes (138 tests); the existing fill tests (the `Nota` in a dialog and in the page) still pass because the line still starts with `Nota: ok`.
- Not checked: on the legacy screen itself (it needs `/mcp` and a tab); a name that matches fields in a hidden panel (hidden fields are not counted).

## 0.5.39 — 2026-10-29

**`page shape {name, selector?}`: the shape of one part of the screen.**

What was seen that made it necessary: on the real quotes screens the legacy is one page («Pantalla Cotización») with the list and a 12-step form, and the new front splits them, so the shape of the whole screen gave 34 fields, 19 buttons and 12 tabs against 14, 13 and none, and `parity` was almost all noise.

`selector` is a CSS selector, like the one `audit` and `read` take. Fields, buttons, table columns, tabs and headings are then taken only from inside the first element it matches, so the list of the legacy and the list of the new front can be saved and compared without the form. A selector that matches nothing answers `Failed: nothing matches …` and one that is not a selector answers `Failed: bad selector …`; neither saves anything, so an old shape of the same name is not replaced by an empty one. Without `selector` it behaves as before.

How it was checked:
- A test in a real Chrome written first and failing (`shape «none» saved: 8 fields` for a selector that matched nothing): the whole page gives its eight fields; `#clean` gives one field (`Nombre`) and one button (`Enviar`) and no headings; a selector that matches nothing and one that is not a selector both fail and save nothing.
- `go test -race ./...` passes (137 tests).
- Real run on the quotes list (legacy `COTIZA_NEW` on `demo.localhost:8088`, new front on `demo.localhost:5173`, read only, tabs closed afterwards): `div.ibox:has(#grid_tabla)` on the legacy gave 16 fields, 1 button and 10 columns (the whole page: 34 fields, 19 buttons, 12 tabs) and `.v-card-text:has(table)` on the new front gave 14 fields, 12 buttons and 9 columns. `parity` then listed only filters, columns and pager.

What the real comparison says (evidence; a person decides):
- **The list filters have a twin in nearly every case, under another name.** `Estado` / `Filtrar por Estado`, `Solicitud` / `Requerimiento`, `lstServicioBC` / `Servicio`, `lstIncotermBC` / `Filtrar por Incoterm`, `Buscar por` + `Información adicional` / `Campo adicional` + `Valor del campo`, `Fecha` / `Datepicker input`, `Elementos por pagina` / `Open`, and the legacy text fields for quote, client, origin, destination, advisor and DO / the one search box («cotización, cliente, contacto, asesor, campaña, ruta o DO»). The new list adds filters by subtype, office and currency.
- **Sorting.** The legacy has `Ordenar por` and `sentido`; the new columns (Cotización, Cliente, Vendedor, Fecha, Subtipo, Estado, Moneda, Ruta) are sortable by their header, and no sort parameter went in the list request because nobody sorted. Not clicked.
- **Columns.** The legacy has `REQ` and `DO ASOCIADO`; the new list has no such columns and adds `Subtipo`, `Moneda`, `Ruta` and `Acciones`. Where the new list shows the requirement and the DO was not checked.
- **Detail.** `POST cotiza_frm.php` (`cliente_activo`) against `GET /api/quotes/071`: with a map of 27 renamed pairs (`cotizacion_id`→`quote.id`, `fecha_ingreso`→`quote.entry_date`, `do_asociado`→`quote.delivery_order_id`, and so on; the pairs are my reading of the names, not confirmed) the legacy-only fields are `PROFILE`, `archivo`, `cargo_contacto`, the seven `chk_*` flags and `consecutivo` (very likely `quote.consecutive`, not mapped). The new answer adds display names (`advisor_name`, `status_name`, …), `requirement_id`, `shipping_observations`, `created_at`, `updated_at` and `user_id`.
- **The seven `chk_*` flags** (`chk_origen`, `chk_flete`, `chk_seguro`, `chk_destino`, `chk_aduana`, `chk_terrestre`, `chk_condiciones`): in the backend only `Quote.php:65` names `chk_flete` (no read or write besides the model, by `code consumers`), and in the demo tenant none of the 64 quotes has a value in any of the seven. So here they are unused; in a tenant with real data they may not be.
- One click on the new row `071 v.1` made seven requests (`GET /api/quotes/071`, `list/all`, `list/users`, `quote-versions`, `quote-notes/071/SPA`, `quote-conditions/071/1`, `additional-info/quote/071`).
- Not checked: the sort, the write operations, the data in a tenant with real quotes, and whether `PROFILE`, `archivo` and `cargo_contacto` live in another endpoint of the new front.

## 0.5.38 — 2026-10-29

**`page parity {req_a, req_b}` reads the query string of a GET and no longer prints the values of the address. First real comparison of the old screen and the new one.**

What the first real run showed (legacy `comercial/MDI_CCIAL.php?enl_id=COTIZA_NEW` on `demo.localhost:8088` and the new list on `demo.localhost:5173`, two tabs, one session, read only, the same action on both: «Buscar» on the quotes list, default filter `ENPROCESO`):
- A leak I had promised not to have: the request line of `parity` printed the address with its query string (`…/api/quotes?page=1&per_page=10&search=07&filters…`), so the values a user typed (and anything else on an address, like a token) reached the agent. Now it shows the address without the query and the number of parameters (`demo.localhost:8001/api/quotes ?5 params`).
- A `GET` sends its fields in the address, and `parity` read only bodies, so the new side showed no sent fields at all. It now adds the names of the query parameters to the sent names (a list index becomes `[]`: `filters[statuses][]`), for both sides.

How it was checked:
- A test written first and failing: a legacy form `POST` and a modern `GET` with a query string; the values (`secretvalue`, `ENPROCESO`) must not appear anywhere, the line says `?5 params`, and with a `map` that renames three legacy names the only differences are `filters[with_requirement]` and `per_page`. The earlier tests (bodies only) still pass.
- `go test -race ./...` passes (136 tests).
- Real run before the fix, through the registered server: legacy `POST …/server/grid_ppal.php` against modern `GET /api/quotes`.

What the real comparison says (evidence, to be confirmed by a person; none of it is a verdict):
- **One search, two shapes.** The legacy list sends 17 form fields (`txtCotizaBC`, `txtNomClienteBC`, `txtOrigenBC`, `txtDestinoBC`, `txtNomAsesorBC`, `txtDOBC`, `txtFechaIniBC`, `lstEstadoCBC`, `lstRequestCBC`, `lstServicioBC`, `lstIncotermBC`, `lstInforden`, `lstInfordenValor`, `orden`, `sentido`, `itemsPerPage`, `page`); the new one sends `page`, `per_page`, `search`, `filters[statuses][]`, `filters[with_requirement]` and `filters[attribute_value]`. The new list has one search box for quote, client, contact, advisor, campaign, route or DO where the legacy has separate fields; it has no sort control in the request (the legacy sends `orden` and `sentido`).
- **The legacy search does more than a search.** One click on «Buscar» made four requests (`grid_ppal.php`, `cotiza_frm.php`, `preliquidacion.php`, `cotiza_listas.php`): after listing, it loads the form, the pre-settlement and the lists of quote `071`. The new list makes one.
- **Fields of the legacy row with no obvious twin in the new list row:** the seven `chk_*` flags (`chk_origen`, `chk_seguro`, `chk_flete`, `chk_destino`, `chk_aduana`, `chk_terrestre`, `chk_condiciones`), `archivo` and `PROFILE`. The money fields have twins (`compra`, `venta`, `profit` and `purchase_total`, `sales_total`, `profit`). The names are otherwise different in style (Spanish column names against English snake case), so a `map` is needed to compare.
- **A legacy defect, seen and not fixed:** the answer of `server/preliquidacion.php` carries the SQL it ran (`"sql":["SELECT a.* … FROM app_preliquidacion a INNER JOIN …"]`) in its JSON. The new list answer carries no SQL.
- **Screen shape.** `page shape` and `page parity {a, b}` on the two screens gave 34 fields, 19 buttons and 12 tabs against 14, 13 and none, almost all noise: the legacy is one page («Pantalla Cotización») with the list and a 12-step form, and the new front splits them, so the names do not pair. The shape of a part of the screen (a `selector`) would help; it is not built.
- **The table view** `viewc_lstprovees_ope` (read by the legacy supplier list of the pre-settlement) does not exist in the tenant database (`Error 1146`).
- Not checked: a map built from `code fields`, the answer of the detail (`cotiza_frm.php` against `GET /api/quotes/{id}`), the write operations (only reads were done).

## 0.5.37 — 2026-10-29

**`code legacy {module}`: the tables only the legacy has are split into «named elsewhere in the backend» and «not named in the backend».**

What the real run showed (the first one through the registered server, with `WEBSCOPE_LEGACY` and the two-origin `WEBSCOPE_APP_URL` set): `crm/quotes` against the legacy `cotizadorX_new` listed 22 tables as `only in legacy`. A search of the backend for each one found 21 of them named in other PHP files (`tm_awb` in 18 files, `tm_ordenes_infogral` in 21, `tm_bl` in 16, `tm_actividades_oper` in 17, `app_wp_message` in 5, among others) and only `viewc_lstprovees_ope` in none. The 21 are not missing: the new module reaches them through services and models that `flows` does not follow (it reads the models that a controller or a service imports). Reporting all 22 as a possible gap was wrong in 21 cases.

Now, with `WEBSCOPE_BACKEND` set, the answer has two lines instead of one:
- `only in legacy and named elsewhere in the backend:` each table with the number of files that name it (`tm_awb (18 files)`);
- `only in legacy and not named in the backend:` the candidates for a real gap.

A name counts if it appears as a whole word in any `.php` file of the backend (comments and strings too: it is a text search, so a table named only in a comment also counts as named). Without `WEBSCOPE_BACKEND` the answer keeps the old single line. Each list stops at 60 names with a count of the rest.

On the real module the only candidate is `viewc_lstprovees_ope`, a database view that the legacy file `server/preliquidacion_provees_lst.php` reads (`SELECT cedula,nombre,tipo FROM viewc_lstprovees_ope WHERE tipo = …`, the list of suppliers by type for the pre-settlement). No backend file and no migration of either project names it. This is evidence for a question, not a verdict: the new pre-settlement may take its suppliers from `tm_proveedores` (a table both sides use), and nobody has compared the two lists.

How it was checked:
- A test written first and failing (`only in legacy:` was one line): a backend file that names two of the five legacy-only tables, in code and in a comment; the answer gives those two with `(1 file)` and the other three as not named. A test with no `WEBSCOPE_BACKEND` and one with 400 tables, which must keep both lists under the size limit with `(+N more)`.
- `go test -race ./...` passes.
- Real module, read only: the split above (21 named elsewhere, 1 not).
- Not checked: that each of the 21 is used by the flow of the new quotes (a name in the backend is not a flow); the view in the database itself (`SHOW CREATE VIEW` was not run).

## 0.5.36 — 2026-10-29

**`WEBSCOPE_APP_URL` accepts several addresses, separated by commas. The old app and the new one in one session.**

What was seen that made it necessary: in the app where this is tested the legacy answers on `http://localhost:8088` and the new front on `http://demo.localhost:5173`. The listener answered one origin, so a tab of the other one had every capture refused: `payloads` looked empty and `page parity {req_a, req_b}` (0.5.28) could not hold a request from each side.

What changes:
- Each address of the list is read as the browser writes its origin (lowercase, no default port, no path), blanks and duplicates are dropped, and the listener answers the `Origin` of any of them and no other. The `Access-Control-Allow-Origin` it sends is the one that asked.
- `load` carries the list in its `o` parameter (the one-line bootstrap stays under 450 bytes with three addresses); the helper in the page warns about a tab only when the tab's origin is in none of the list, and the warning names the list.
- `payloads` names the list when it says that a request from another origin was refused.
- A list with no usable address fails as before, with the same `WEBSCOPE_APP_URL is not set` text plus a hint about the list.
- One address works exactly as before. The captures of all the origins go to the same list (50 at most), so a legacy request and a modern request can be compared with `page parity {req_a, req_b}`; `page(load)` still has to be run again in each tab and after every navigation of the legacy, which reloads the page.

How it was checked:
- Three tests written first and failing (403 for every origin of a list, `WEBSCOPE_APP_URL is not set`): the listener answers each of three origins (one written with capitals and a path) and refuses a fourth, and `payloads` keeps all three requests and names the list; the bootstrap carries the three origins and stays short, and a list of blanks and a non-address is refused; and a real Chrome where the tab's origin is the second of the list (no warning) and is in none (the warning, with the list).
- `go test -race ./...` passes (134 tests).
- Not checked: with the real legacy and the real new front in two tabs at once (this needs your Chrome and `/mcp`); a legacy page that opens its own windows or frames at another origin.

## 0.5.35 — 2026-10-29

**New: `code legacy {path, module?}`. What the old PHP of a module calls, writes and reads, against what the new module touches.** (It is the version the roadmap called 0.5.29; the number moved on.)

`path` is a folder inside the new variable `WEBSCOPE_LEGACY` (for example `comercial/cotizadorX_new`). The answer has:
- `## endpoints`: each PHP file of the folder that some page or script calls, with the first caller as `file:line` and `(+N)` more, the tables its SQL writes (`W`) and the ones it only reads (`R`); a table written and read is listed once, as written. A caller is a quoted `.php` address in any `.php`, `.js`, `.html` or `.htm` file of the legacy: `folder/server/x.php` from anywhere, or `server/x.php` from a file of the folder itself.
- `no caller found:` the first six files nobody names (pages loaded by address, includes or dead code) and a count.
- With `module` (a front module such as `crm/quotes`): `## against «crm/quotes»` with `only in legacy`, `only in new` and `both`, comparing the tables of all the PHP of the legacy folder with the tables the new module's models name (the ones `flows` prints).

Safety: the path must stay inside `WEBSCOPE_LEGACY` (no `..`, no absolute path, no link that leads out), links are not followed, `.env*`, `vendor`, `node_modules`, `storage` and `.git` are not read, and the answer carries table names, never values. It reads PHP with the SQL inside the file and jQuery calls with a quoted address; other legacy styles will find less, and it says that it is an estimate. It lives in its own file, `internal/code/legacy.go`, like the other pieces tied to a stack.

How it was checked:
- A legacy tree of mentions and traps and six tests written first (they failed with `c.legacy undefined`): endpoints with callers from another folder and from inside the module, the writes, the reads, a table written and read listed once, a comment that says «update the user list from the form» that must not give a table `the`, a same-named file in another module, a `.env`, a `node_modules` and a link out of the root that must not leak; the comparison with the new module; the refusals (no path, `../`, absolute, missing, through a link, no `WEBSCOPE_LEGACY`); the comparison surviving 400 endpoints; and `ON DUPLICATE KEY UPDATE valor = 2` that must not give a table `valor`.
- `go test -race ./...` passes (131 tests); `tools/list` is still under its budget.
- On the real legacy of the app (`comercial/cotizadorX_new`, read only): 81 PHP files, 67 with a caller, the callers with their line, and the comparison with `crm/quotes`: 38 tables on both sides, 5 only in the new (`plantillas`, `app_lista_precios`, `app_lista_precios_detalle`, `app_tipo_cargos`, `tm_quote_links`) and the rest only in the legacy, among them `app_wp_message`, `sgg_consecutivos`, `app_campana_bitacora` and the import and export tables (`tm_importaciones`, `tm_exportaciones`, `tm_bl`, `tm_awb`, `tm_containers`).
- What the real run showed and was fixed here: the comparison was at the end and the 8000-byte cut removed it (the endpoints now take what is left); each line carried two long callers (now one and a count); and `ON DUPLICATE KEY UPDATE valor = …` made `id`, `iva` and `valor` look like tables.
- Not checked, and visible in the real answer: the `grabar_*.php` endpoints show no tables because their SQL is in an included file (`procedimientos/cotizaciones.php`, which does list its tables as `W`); the tables only in the legacy are not proof of a gap (the import and export tables may belong to another new module, and some names may come from SQL kept in strings that are not a query); `app_wp_message` and the others have not been confirmed as missing in the new module.

## 0.5.34 — 2026-10-29

**`flows` shares its endpoint room between tables, endpoints and warnings. Third run on `crm/quotes`.**

What the third run showed (0.5.33 confirmed: `cases` now sees every endpoint, 99 cases for the module, 79 shown before the byte limit, with the write endpoints of `quotes`, `quote-versions`, `quote-taxes` and `quote-conditions`):
- `flows` listed 40 `model … -> table …` lines (the module touches 40 tables, from `app_cotizaciones` to `app_trm`) and nothing else: the 91 lines that were cut were all the endpoints, the front addresses with no route and the services. Tables first had fixed the lost tables and moved the loss to the endpoints.

Now the room under `## endpoints` is shared: 3/10 for the tables, 2/10 for the services and the `api without a route in the backend` warnings, and the rest for the endpoints. Each part says what it cut (`… N more lines of models not shown`).

How it was checked:
- One test written first and failing (`tablesFirst` took no room): 100 tables, 20 endpoints, a warning and a service in 3000 bytes give the first table, the first endpoint in its short form, the warning, the note that tables were cut, tables before endpoints, and no more than 3300 bytes.
- `go test -race ./...` passes (127 tests).
- Real `crm/quotes` with this version: 11 tables (32 more cut), 21 endpoints in their short form (39 more cut), the 10 front addresses with no route, and a note of 17 more lines of services and warnings. Nothing is empty.
- Not checked: whether 3/10 is the right share for a module with few tables and many endpoints (the unused room of one part is not given to another).

## 0.5.33 — 2026-10-29

**`flows` and `cases` use every endpoint, and `flows` keeps the tables. Second real run on `crm/quotes`.**

What the second run showed (after the 0.5.32 fixes, which it confirmed: views first, statuses on top, `INS COTIZA`, required fields grouped, 67 cases with no cut):
- `cases` had only 10 `http error` rows for a module with about 60 endpoints. `map_back` cuts its own endpoint list to fit 8000 bytes («… and 49 more endpoints not shown») and `cases` read that shortened list. The `empty` row of every list endpoint and the error row of every write endpoint after the tenth were never produced.
- `flows` lost the `model … -> table …` lines (47 lines cut): they come after the endpoints, and the cut takes the end.

Now:
- `map_back` takes an internal `uncut` argument and `flows` and `cases` use it, so they see all the endpoints and share the room themselves. What `map_back` prints for a person is the same.
- `flows` puts the models with their table first, then the endpoints, then the rest, so a cut loses the last endpoints and not the tables. Each endpoint line is shortened to `QuoteController.php:234` instead of the whole path and the front file it is called from (about 40 bytes less per line); `map_back` keeps the long form.
- `cases` stops adding rows when the next one would not fit and says `(N cases, M shown: ask for a narrower module)` with the real N. Before it counted rows (150) and the 8000-byte cut came first, so the count line could be lost.

How it was checked:
- Two tests written first, against 400 extra endpoints on top of the fixture: `flows` keeps `-> table app_cotizaciones` and the short controller form (it failed at 8003 bytes with no table); `cases` reports at least 400 cases for 400 write endpoints (it stopped at 49 and lost the count). The test of long screens now expects the table line first under `## endpoints`.
- `go test -race ./...` passes (126 tests).
- Not checked: the real module with this version (the registered server has to be reconnected with `/mcp`); how many cases a module with hundreds of endpoints produces before the 8000-byte limit stops it (the rest is reported by count only).

## 0.5.32 — 2026-10-29

**`flows` and `cases` after the first run on the real quotes module (`crm/quotes`: 25 front files, 53 API calls, 60 endpoints).** Four defects the fixture tests could not show.

- **`flows` lost the endpoints.** The screens used the whole 8000 bytes and the answer was cut before `## endpoints`, so `cases` had no endpoint cases. Now the screens keep 5/9 of the room and the endpoints the rest, each cut on a line with a count of what was left out (`… 49 more lines of screens not shown`).
- **The main screens were the ones cut.** Files were listed in path order, so the 14 components came before `QuoteIndex.vue` and `QuoteShow.vue`. Screens under `/views/` now come first, and the module-level `statuses` line goes to the top.
- **`cases` was too wide.** It repeated the same two long sentences on each of its first 40 rows and filled 8000 bytes. The verification text is now said once, in a `Verify:` line, and the table has four columns (`id`, `flow`, `case`, `run with`); the same case is never listed twice (`rateType` and `minimum` appear twice in the pre-settlement form); and a label that is a translation key (`{{ $t('common.cancel') }}`) is not used to click, because no screen shows it written like that: the row says to click the button that calls the action. The required fields of one screen are one row (`required empty: qty, grossWeight, weightUnit, dimensionUnit`, «fill all but one of them at a time, save»), not one per field. The limit is 150 rows.
- **A permission lost half its name.** `can('INS', 'COTIZA')` was read as `INS`; it is now `INS COTIZA`.

`flows` and `cases` use `map` and `map_back` unchanged; `map` still cuts at 8000 bytes as before (a new internal function gives the others the uncut text).

What the first real run showed about the module (evidence, not verdicts):
- The main list `QuoteIndex.vue` has actions guarded by status (`item.status === 'APROBADA'`) and by permission (`INS`, `UPD`, `DEL`, `MIGR`, `D` on `COTIZA`).
- There are six statuses: `ENPROCESO`, `REQUERIMIENTO`, `APROBADA`, `DO_ASIGNADO`, `RECHAZADA`, `BORRADO`.
- Ten API addresses called by the front have no route in `app/Modules/**/Routes/*.php` (`characteristics/quote/{}`, `pieces/quote/{}`, `quote-notes/{}`, `quote-pre-settlements/table/{}`, the `files/cotizacion/proveedor` family and others). They may be defined elsewhere or be dead calls; not checked.

How it was checked:
- Four new tests, each written against the old behaviour: long screens still leave the endpoints in `flows`; `cases` keeps each case once, groups required fields and drops translation-key labels; views come before components with the statuses on top; a two-part permission keeps both parts.
- `go test -race ./...` passes (124 tests).
- Real quotes module through the registered server, twice (before and after the first three fixes): the endpoints appear and `cases` lists the `http error` rows with the right prefix (`quotes/approve/`).
- Not checked: the last two changes (views first, grouped required fields, two-part permission) on the real module; the row count after grouping; whether the ten addresses without a route are real defects.

## 0.5.31 — 2026-10-29

**New skill `.claude/skills/parity-tests/SKILL.md`. From «the legacy did X» to a plan of unit tests that holds the new code to it.** No Go code changes: what the tools print is the same; only the version number moves.

The comparison tools (`flows`, `parity`, `cases`) say what differs, not who is right; a unit test says it. The skill takes the confirmed stories and the `migration-parity` report and walks the agent through:
- one rule per finding, written as `Legacy: input → output. New: input → output`, with both sides from evidence, and anything deduced from a name marked `unconfirmed` and asked about;
- the lowest layer that owns the rule (service, request or validator, policy, and only then a screen case), found with `code map_back` and read before deciding;
- one case per behaviour: happy, the edge the legacy handled (empty, zero, maximum, a repeated value, `007`) and the refusal;
- whether each test must pass or fail today (a failing one is a confirmed regression), and never changing an expected value to make it pass without asking which side is right;
- following the project: the stack skill, two existing tests as a model, and asking before creating a test structure that does not exist;
- a hand-over to the `tester` agent, not writing and planning in the same pass;
- proof: run the tests, then plant one regression and see its test fail.

Rules it keeps: no row values in tests, the legacy side of a test is a fixed expected value taken from evidence and not a call to the legacy system, no tests on names alone.

What was seen that made it necessary: after the comparison the user wanted «to contrast functionalities» in unit tests, and nothing connected a finding to a test: each session decided by itself the layer, the cases and what to do with a test that failed on the new code.

How it was checked:
- `go vet` and `go test -race ./...` pass; the Go code did not change.
- The skill was read against the layers each stack skill requires (services, request classes, permissions) and against the output of `code cases` and `parity`; every tool and field it names exists.
- Not checked: the roadmap's condition for this version, that the `tester` agent writes tests of a real service from the skill and they fail on a planted regression. There was no real module in this session. The skill has never been run by an agent, so the steps may be too long or too short for one.

## 0.5.30 — 2026-10-29

(There is no 0.5.29: it is the reading of the legacy code, which waits for the answers about where the legacy lives.)

**New: `code cases {module}`. From what a module does to what has to be tested, as a table to run.**

It builds on `flows` and answers one row per case, five columns: `id`, `flow`, `case`, `run with`, `verify with`. The rows it makes:
- `happy: <action>`: run with `page click «text»`, verify with `page payloads` and `check` against the saved `ZZ_` row.
- `permission: <name>`: for each `can('…')` that guards an action or a part of the screen, `page state` as a user without it.
- `required empty: <field>`: for each field marked `*`, fill the rest, save, and look for the error and for no request.
- `status: A, B`: the statuses of the module, with a count by status in the base.
- `http error`: for each POST, PUT, PATCH or DELETE endpoint, `page simulate {match, status: 500}` and repeat the action; the id in the address becomes a prefix (`quotes/approve/`) so it matches the real request.
- `empty`: for each list endpoint (a GET with no id), a filter that matches nothing.

It runs nothing and says so in its first line: it is a list, not a result. Writes only with the user's approval and on `ZZ_` rows. At most 120 rows; it says how many exist. Without `WEBSCOPE_BACKEND` it gives only the screen cases.

**New skill `.claude/skills/migration-parity/SKILL.md`.** Chains the pieces for a migrated module: confirmed flows, the legacy side with `state` and `payloads`, screen `shape` and `parity`, request `parity` with a `map`, `check` of the saved row, then `cases`, adding one case for every difference found, and a report table that ends with what was not checked. It also lists what each tool cannot say (names are not behaviour; a rule in a service is found only by reading). Not tried with a real agent yet.

What was seen that made it necessary: after `flows`, `shape` and `parity` the agent knew what the module does and where it differs, but each session still invented its own list of what to test.

How it was checked:
- Two tests written first and failing (`unknown action "cases"`): the table with a case of each kind, the ones that must not appear (a field that is not required, the `show` endpoint as an empty list), the header and the legend; and the module without backend. After seeing the real output, one more fix: the `simulate` match had `{}` in it and would never match a real request; the test now pins `quotes/approve/`.
- `go test -race ./...` passes.
- Not checked: on the real quotes module (a long list, and whether 120 rows is too many or too few); the cases of a screen whose actions are not `@click` on a button (they are not in `flows` either); that the `run with` phrases are enough for an agent that has not read the skill.

## 0.5.28 — 2026-10-29

**New: `page parity {req_a, req_b, map?}`. Same button on the old screen and the new one: do they send and receive the same fields?**

Press the same action on both screens, then name the two requests: each spec is a method and a part of the address (`POST save.php`, `POST /api/quotes`), and the latest capture that matches is used. The answer has the two request lines, `status: 200 → 201` only if it differs, and the field names that only one side sent (`sent only in a`, `sent only in b`) or received (`got only in a`, `got only in b`). **Never a value**: a test with a value in each body checks that it does not come out.

- JSON bodies: nested names with a dot (`data.status`), a list by its first element (`lines[].qty`), four levels deep, 200 names at most.
- Form bodies (`DESCRIPCION=x&OFICINA=MIA`), which is what the old jQuery pages send.
- A body that was cut by the capture limit says `cut` and is not compared as if it were whole; one that is neither JSON nor a form says `not JSON or form`.
- `map {name in a: name in b}` renames a's names first, because the old pages name fields their own way (`DESCRIPCION` is `notes`). Without a map, every renamed field shows on both sides, which is true but noisy; the skill says to build the map from `code fields` and the screen's field list.
- If no capture matches, it names the spec it could not find and says to run the action and look at `payloads`.

`parity` with `a` and `b` still compares two saved screen shapes (0.5.27); with `req_a` and `req_b` it compares requests.

What was seen that made it necessary: `check` compares what was sent with what was saved, but a migration asks something before that: does the new screen send what the old one sent? Until now the agent read two `payloads` and compared by eye.

How it was checked:
- Two tests written first and failing (`parity needs a and b`): a form request against a JSON one with and without `map` (status, names on each side, no value leaks, a mapped name does not appear); and the failures (no capture matches, `req_b` missing, a cut body called `cut`).
- `go test -race ./...` passes (118 tests).
- Not checked: on the real legacy and modern «Buscar», where the names will not all map; a legacy page that answers HTML (it says `not JSON or form`, but I did not see it on a real answer); a body that holds a JSON string inside a form field (it is one name, not opened).

## 0.5.27 — 2026-10-29

**New: `page shape {name}` and `page parity {a, b}`. Put the old screen and the new one side by side and read only what is different.**

`shape {name}` (a snippet, like `state`) saves what the screen in front of you offers, under a name, in the local listener and in memory: field labels with their kind (`text`, `select-one`, `checkbox`, `editor`), buttons, table columns, tabs and headings. No values. The side menu and the top bar are left out (and tabs are listed as tabs, not as buttons), so a menu that differs between the two apps does not drown the result. It answers with the counts and the next step.

`parity {a, b}` is answered by the server, with no snippet. It compares two saved shapes by name, ignoring case and spaces, and prints:
- `only in a` and `only in b`, one line per `field`, `button`, `column`, `tab` or `heading`;
- `changes`: a field that kept its label and changed kind (`field Estado: select-one → text`);
- `no differences …` when there are none, with the reminder that it compares names, not behaviour.

It lives in `page` and not in `code` (the plan said `code parity`): the shapes are kept by the listener that `page` already runs, and `code` would need a new link to it. Up to 20 shapes, each up to 64 KiB; the 21st name is refused with 409. They are lost when the server restarts.

What was seen that made it necessary: the `screen-audit` skill told the agent to `state` both screens and compare the two lists by eye, which costs two long answers and misses a field in a list of thirty. The comparison now costs one short answer.

How it was checked:
- Four tests written first and failing (`404` on `/shape`, `unknown action "parity"`): the diff with case differences, a kind change and the same-on-both-sides names that must not appear; the two missing-shape errors; the refusals (not JSON, no name, no token); and a real Chrome test where the shape travels from another origin to the listener and holds `Estado` as `select-one` and the buttons `Guardar` and `Cerrar`.
- `go test -race ./...` passes (116 tests); `tools/list` is unchanged in size apart from the word `parity`.
- Not checked: on the real legacy and modern quotes list (needs the helper loaded in your Chrome and the two screens opened with the same filters); a screen whose fields are drawn after a delay (the shape is a photo of the moment); two screens that name the same field in two languages (they show as one `only in` on each side, and the skill says to read them as a pair).

## 0.5.26 — 2026-10-29

**New: `code flows {module}`.** One answer with the evidence for the user stories of a front module: `## screens` (what `map {module, walkthrough}` prints: routes, actions with their `v-if`, permissions, links, fields, statuses) and `## endpoints` (what `map_back {module}` prints: endpoint, controller with `file:line`, the front call, services, models and tables). It drops the duplicated headers and routes of the second part. Without `WEBSCOPE_BACKEND` it gives the screens and says `not available: WEBSCOPE_BACKEND is not set`. A module that does not exist gets the same «no module contains» text as `map`. It prints no stories: it is evidence, and says so in its first line.

**New skill `.claude/skills/module-flows/SKILL.md`.** How to write the stories from that evidence (one per action that changes something or leads to another screen, with the endpoint, controller and table as evidence, and the unknowns marked), how to check one flow in the real screen with `page` and `check`, and that a person confirms each story before tests are written from it. Not tried with a real agent yet.

**Also:** `ROADMAP.md` has a new section, «Migraciones: paridad, flujos y pruebas», with the versions 0.5.26 to 0.5.31 and three open questions about the legacy system.

How it was checked:
- Two tests on the fixture of the `map` tests, written first and failing with `unknown action "flows"`: the join (sections, an endpoint, a table, no secret of a `.env`, `node_modules` or a symlinked folder) and the missing backend. `go test -race ./...` passes (112 tests). `tools/list` is 1526 bytes.
- Not checked: against the real application (the registered server has to be rebuilt and reconnected with `/mcp` first); the size of the answer on a large module (it is cut at 8000 bytes, so the end of `## endpoints` can be missing); that the stories the skill produces are good.

## 0.5.25 — 2026-10-29

**New: `page audit {selector?}`.** Lists what the page itself shows wrong, with no reference screen to compare to:
- `unrendered`: text left as written (`{{ x }}`, `undefined`, `null`, `NaN`, `[object Object]`, `$t(`).
- `covered`: a control whose centre is under another element. Not reported: a modal over the page, the wrapper of the control itself (Vuetify draws one over its native input) and a control scrolled out of a container that clips.
- `no label`: fields that nothing names, with their `name`, `id` and a short CSS path so they can be found.
- `same label`: two fields that answer to the same name (a filter and a form field, say); `fill` takes the first.
- `no name`: buttons and links with no text, `aria-label` or title.

Without findings it says so. `selector` limits it to a part of the screen, such as a dialog. It is a hint, not a verdict: it cannot say what should be there, which is the job of the new skill below.

How it was checked:
- A Chrome test page with each situation, plus a clean part, a scrolled-out field and a field under its own wrapper; each case failed before its fix.
- Legacy quotes list: 3 `select` without label (`lstServicioBC`, `lstIncotermBC`, `sentido`), `Estado` twice and 14 unnamed buttons and links.
- Modern quotes dialog «Nueva Cotización»: first `covered (2)` (Incoterm and Moneda), a false positive: the dialog's scrolling area ends at y=837 and those fields sit at y=924, where the backdrop shows. After the fix it says `No findings`.
- Not checked: the legacy with the final build, and whether the 23 unnamed icon buttons of the modern list are useful findings or noise.

**`page state` and `fill`: a field with an empty `<label>` is named by its `aria-label`, `placeholder`, `name` or `id`.** Before, a field whose first `<label>` had no text printed `(no label)` even with a placeholder. On the legacy quotes list `state` showed 10 such fields (7 text, 3 `select`); now it shows none: the text fields take their placeholder and the selects their `name`. What `state` prints for these fields changes, and `fill` can now find them by that name.

**New skill `.claude/skills/screen-audit/SKILL.md`.** How to review one screen with `state` and `audit`, how to look for fields that are missing or should not be there (against `code fields`, `code map_back` and the other version of the screen), how to compare an old and a new screen, and how to report. It keeps the read-only rules and names no customer. Not tried with a real agent yet.

## 0.5.24 — 2026-10-28

**`page` sees the requests of pages that replaced `window.XMLHttpRequest`, as the legacy pages of the app do.**
- What was seen: on the legacy quotes list, «Buscar» made 4 `xmlhttprequest` requests in the browser, while `click` said `No effect seen: no request` and `payloads` showed 0.
- Cause: the page replaces the constructor; its instances keep the native prototype and have their own `open`, so patching `XMLHttpRequest.prototype` was never reached.
- Now the helper patches the prototype the instances really have and, when the constructor is not native, hooks each instance's own `open` and `send`. A send that reaches both hooks is reported once.
- Result: `click` reports `POST …/grid_ppal.php 200 | …/cotiza_frm.php 200 | …/preliquidacion.php 200 | …/cotiza_listas.php 200`, and `payloads` shows what was sent (form-encoded) and the JSON that came back. `WEBSCOPE_APP_URL` must be the origin of the legacy tab.
- Checked with a Chrome test page that replaces the constructor the same way; it failed before (`0 requests captured`) and passes now.
- Not checked: writes on the legacy (`Nuevo` then `Grabar`), forms that send the whole page instead of an XHR, and requests made from an iframe.

**`page fill` on a native `<select>` lists the options when the one asked for is missing.** Before: `no option 25`. Now: `no option "25" among 4 seen: 5 | 10 | 20 | 50` (the first five), the same shape the Vuetify menus already had.

**Tests only:** the Chrome fixtures wait for the helper script before each step. One run on the Ubuntu runner failed with `webscope is not loaded in this page`; the same message appears when `page.js` is served 1.5 s late, and the wait removes it. The package time on that runner varied from 4.9 s to 38.4 s between runs with almost the same code.

## 0.5.23 — 2026-10-28

**`page click`: when nothing matches, the error lists the dialog's buttons first.**
- What was seen: deleting a test quote, `click {text:"Sí, Eliminar"}` answered `nothing to click` and listed the side menu. The button reads «Si, Eliminar», without the accent, and the typed text had one; the error showed the first 12 buttons in page order, which are the side menu's, so the real text never appeared. (The first reading, that the helper could not see the dialog, was wrong.)
- Now the list is ordered like `state`: the dialog's buttons, then the page's, then the side menu's.

**`page click {text}`: when no button, link or menu item has the text, it clicks the plain element (a `span` or `div` with no child elements) whose text is exactly that.** Two or more matches still fail and name them. No real screen needed it yet; it is checked only on a Chrome test page.

**`page fill` writes into a rich-text editor (`contenteditable`).** It selects the content and inserts the text, as typing would. The field is found by its `aria-label` or id, or as `editor` when it has neither: the real editor of a quote's terms (ProseMirror) has no label, so `fill {"editor": "…"}` is how to reach it (the first one when there are several).
- Checked on the real editor of a quote's terms: `fill` answered `editor: ok` and the editor held `<p>…</p>`; the edit was cancelled and no `PUT` or `POST` was captured.
- Not checked: that the app's own model takes the text, which needs pressing «Guardar» on a row.

**`page state` lists such editors under `Fields:`** as `[editor] <label> = "<text>"` (`editor` when there is no label). Before they were not listed. The help says so.

## 0.5.22 — 2026-10-28

**The code is split into `internal/` packages; `main.go` (95 lines) only registers the four tools.**
- `db`: the connection, the statement guard and the tenant lookup; `page`: the snippets, the embedded `page.js` and the listener that keeps the captures; `check`: the comparison, which reads the captures through a small interface instead of reaching into the page tool; `code`: the dispatch, `fields`, `consumers`, `snap`, and the two files tied to a stack (`laravel.go`, `vue.go`); `fsx`: the file walk that never follows a link; `input`: the shape of a call and the cap of an answer.
- Nothing a tool prints changed. `tools/list` is 1443 bytes before and after (`initialize` 1156), and the tests moved next to the code they cover (107 top-level tests).
- Checked on the real server after the page and the code steps: `query` with a tenant (59 rows), `code fields` (42 columns), `code map` (2 routes), `check` without captures (its error) and `snap_diff` (no changes).
- Not checked at that moment: a full round trip in the browser. It was done afterwards: create a test quote on the screen, `check`, `snap_diff`, delete it.

**New `docs/usage.md`:** the contract of each tool, what it guarantees and what it cannot do, and the recommended order of use (`code fields`, `code map`, `code snap`, `page`, `check`, `code snap_diff`).

## 0.5.21 — 2026-10-28
- `page` accepts its arguments at the top level of the call.
- `page` `fill` takes `{label: value}` without `fields`; its error shows an example and the help says how.
- The help says to repeat `load` after navigating, reloading or `/mcp`.

## 0.5.20 — 2026-10-28
- `query`: an unknown column (1054) or table (1146) error adds the real columns of the tables in `FROM` and `JOIN` (at most 40, the closest names first).

## 0.5.19 — 2026-10-28
- `page`: `state`, `click` and `press` warn when the tab's origin is not `WEBSCOPE_APP_URL`.
- `page`: a request nobody answered shows as `0 (no answer)`.

## 0.5.18 — 2026-10-28
- `query`: a missing table asked with `tenant` says that a central table is read without it.

## 0.5.17 — 2026-10-28
- `page(state)`: the Vuetify pager counts as the page's buttons, not the side menu.

## 0.5.16 — 2026-10-27
- `page(state)`: disabled buttons are marked `(disabled)`; the dialog's buttons come first and the side menu's last.
- Change in output: the `state` line `Buttons:` is now `Buttons (dialog first, side menu last):`.

## 0.5.15 — 2026-10-27
- `page(state)` shows the console lines logged since `load`; `click` and `press` report the new ones (`console.error`, `console.warn`, uncaught errors, rejected promises; no query strings).

## 0.5.14 — 2026-10-27
- Change in output: the requests that `click` and `press` report carry no query string (it can hold a token). `payloads` still shows the full address.

## 0.5.13 — 2026-10-27
- `page`: `click` and `press` say what happened: requests with status, new alerts and errors, URL change, or `No effect seen`.
- Change in behavior: both now wait at least 550 ms for the answer (about 2 s more when a request is pending).

## 0.5.12 — 2026-10-27
- `page(help)` says which tab it needs, how to open it, and to stop at the login.

## 0.5.11 — 2026-10-27
- `query`: an unknown column or table error says how to see the real columns or tables.

## 0.5.10 — 2026-10-27
- `code consumers` judges the line of each use (an assignment or an array key next to a write call), not only the 3 lines around.
- Change in output: a comparison, a filter or a value read next to a write call is now `READS`, so the `WRITES` counts of `consumers` and of `fields` can drop; the `BACKEND` header text changed.

## 0.5.9 — 2026-10-27
- `page` `fill`: an autocomplete is retried with the first word of the text when the server found nothing for the whole text.

## 0.5.8 — 2026-10-27
- `page` `fill`: a Vuetify menu selection is no longer read twice, so a menu field chosen with the whole text of its option is reported `ok`.

## 0.5.7 — 2026-10-27 (no tag)
- `check` lists a field the read does not name as `unread~` instead of `different` when sent and stored agree.
- Change in output: the summary line adds `, N unread~` and a line naming those fields; they no longer count as `equal`.

## 0.5.6 — 2026-10-27
- `code` accepts its arguments at the top level of the call too.

## 0.5.5 — 2026-10-24
- `page(payloads)` says when a request from another origin was refused.

## 0.5.4 — 2026-10-24
- `code map` and `map_back` say what a query can be when nothing matches.
