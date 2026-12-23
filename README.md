# webscope

[![go](https://github.com/partprogramming09/webscope/actions/workflows/go.yml/badge.svg)](https://github.com/partprogramming09/webscope/actions/workflows/go.yml)

[Español](README.es.md)

An MCP server that lets an AI agent test a web application and understand its data and code while spending very few tokens. It reads your database, looks at and drives a screen in your browser, checks that what a screen sent is what ended up saved, and reads the project's code. One Go binary, four tools, and it never writes to your database.

## Why it is useful

When you ask an agent to «test the quotes screen», the expensive part is not thinking: it is reading. Whole pages of HTML, hundreds of table rows, the output of a `grep` over a backend. webscope answers with short, capped, structured text instead, so the agent can do the whole round (look at the screen, fill it, save, see what was stored, see what else changed) in a handful of calls.

It works on any web app and any MySQL, SQLite, PostgreSQL or SQL Server database. It was built against a real Laravel + Vue application and its older PHP version, and that is still where `code` sees the most; it also reads other stacks, listed in [What works today](#what-works-today).

## How it works

1. Your agent (Claude Code, or any MCP client) starts webscope as a local program and talks to it over stdio.
2. webscope answers from three places: your database (read-only), your browser (it hands the agent a short JavaScript snippet to run; it does not drive the browser itself) and the folders of your project's code (read-only).
3. Every answer is short and says what it left out. The agent decides what the findings mean; webscope only reports facts it can check.

```mermaid
flowchart LR
  A[AI agent] -->|MCP stdio| W[webscope]
  W -->|read-only| D[(Database)]
  W -->|reads files| C[Backend, front and legacy code]
  W -->|JavaScript snippet| A
  A -->|runs it| B[Chrome or Orca tab]
  B -->|captured requests| L[Local listener 127.0.0.1]
  L --> W
```

## What works today

| Part | Works with | Checked on |
|---|---|---|
| `query`, `check` | MySQL, SQLite, PostgreSQL, SQL Server | Its test suite, which runs PostgreSQL and SQL Server servers in CI; MySQL on a real application |
| `page` in Chrome | Any web app, with the Claude in Chrome extension | A real application and test pages |
| `page` in Orca's browser | Any web app, one command by hand per action ([how](#using-orcas-browser)) | A test page |
| `code map`, `map_back`, `contract`, `flows`, `cases` | Laravel with Vue modules | A real application |
| The same five | Backends: standard Laravel, Express, Nest, Django, FastAPI, ASP.NET, Spring. Fronts: standard Vue, React, Next, Nuxt, Angular, server-rendered templates | Small test projects only |
| `code access` | Laravel | A real application |
| `code legacy` | Older PHP with the SQL inside the file and jQuery calls | A real application |
| What an endpoint answers against the types of the front | Not built | |

Outside Laravel, `map_back` names the route, its handler and the tables of the common ORMs, but not the service. Outside Vue modules (`src/modules`), `flows` and `cases` list fewer things: the buttons, fields and permissions of a screen are read only there. For any other stack `code` searches by text and says its answer is an estimate. The stack is detected from the project's files; `WEBSCOPE_STACK=<backend>/<front>` (for example `express/react`) sets it by hand, and `code(doctor)` says which one is in use.

## What you can ask your agent

With the server registered, ask in plain words:

- «How many rows does `quotes` have, and which columns are always empty?» (`query`, `code fields`)
- «Open the quotes screen, fill the form with test data, save it, and tell me if what the screen sent is what was stored.» (`page`, `check`)
- «What did saving that quote really write? List every row it touched, child tables included.» (`code snap`, `snap_diff`)
- «Make the quotes list answer a 500 and tell me what the screen shows.» (`page simulate`)
- «Audit this screen: text that was not rendered, controls covered by something, fields nobody can name.» (`page audit`)
- «Which endpoint, controller and table does this screen use, and does it send what the endpoint validates?» (`code map_back`, `code contract`)
- «Does the new screen send and receive the same fields as the old one?» (`page shape`, `page parity`)
- «What are the flows of this module, what should I test, and does the migration keep what the legacy did?» (`code flows`, `code cases`, and «Migrating a module» below)
- «Which endpoints of this module ask for no permission, though the screen hides the button?» (`code access`, Laravel)

## The four tools

| Tool | In one line | It needs |
|---|---|---|
| `query` | One read-only SQL statement; the answer is a short table. | `WEBSCOPE_DB_URL` |
| `page` | Read, fill and click a screen in your browser, see the requests it sent, force an HTTP error, audit it, and compare an old screen and a new one. | `WEBSCOPE_APP_URL` and Claude in Chrome (or Orca) |
| `check` | For one saved row: what the screen sent, what the database stored, what the screen read back. Only the differences. | `page` and the database |
| `code` | The sheet of a table, who uses a column, the routes and calls of a screen, what an action changed, the flows and test cases of a module, the login and permission of each endpoint, and what a legacy PHP module calls and writes. | `WEBSCOPE_BACKEND`, `WEBSCOPE_FRONT`, `WEBSCOPE_LEGACY` |

A typical session, in the order that works best:

1. `code fields` and `query`: learn the table and its current counts.
2. `code map` or `code map_back`: learn which endpoints and tables the screen touches.
3. `code snap`: keep the table as it is before the action.
4. `page`: `load`, `state`, `fill`, `click`.
5. `check`: compare the saved row with what was sent and read back.
6. `code snap_diff`: see every row the action wrote.
7. Clean up through the screen, never through the database.

## Getting started

### Requirements

- An MCP client. The steps below use Claude Code; [docs/install.md](docs/install.md) covers Codex, Cursor, VS Code and Gemini CLI.
- Go 1.27.5 or newer, to build the server (`go.mod`).
- For `query`, `check` and `code fields`: a MySQL, SQLite, PostgreSQL or SQL Server database (`sqlserver://user:password@host:1433?database=db`).
- For `page` and `check`: Google Chrome with the Claude in Chrome extension, or Orca's browser, and a tab open on the app you test.
- For `code`: the source folders of the app, in one of the stacks of [What works today](#what-works-today).

### Install as a Claude Code plugin

    claude plugin marketplace add partprogramming09/webscope
    claude plugin install webscope@webscope

Then `/plugin configure webscope@webscope` asks for the database URL (stored as a sensitive value) and the other settings; an empty one leaves its tool off. Do not pass the URL on the command line: it stays in the shell history and shows in `ps`. The plugin brings the server and four skills. The first start builds the binary (8 to 14 s depending on whether Go's module cache is warm; `bin/webscope-launch build` does it ahead of time).

### Or build it yourself

    go build -o webscope .
    claude mcp add webscope \
      -e WEBSCOPE_DB_URL='mysql://user:pass@127.0.0.1:3306/dbname' \
      -e WEBSCOPE_APP_URL='http://localhost:5173' \
      -e WEBSCOPE_BACKEND='/path/to/backend' \
      -e WEBSCOPE_FRONT='/path/to/front' \
      -- /absolute/path/to/webscope

Only `WEBSCOPE_DB_URL` is needed to start (`query`); each other variable switches on one more tool. All of them, with what each does, are in [docs/reference.md](docs/reference.md#environment-variables).

Multi-tenant apps: `tenant` on `query`, `check` and `code` reaches a tenant's database with Hyn Tenancy, stancl/tenancy (found by their tables) or one database per customer (`{tenant}` in `WEBSCOPE_DB_URL`); `code(doctor)` says which one it sees. See [docs/reference.md](docs/reference.md#the-query-tool).

### Check that it works

Reconnect with `/mcp` (a connected client keeps talking to the old process), then ask the agent for `query` with `SELECT 1` and for `page(help)`.

## Using webscope with agents

Each tool's description says what it is for, when another tool fits better, and what it can change; the details of every action come from `page(help)` and `code(help)`. Follow the order of the typical session above. What a session costs is the context the agent re-reads on every call, not what a tool returns, so:

- read a screen as text with `page(state)`, never with screenshots;
- fill a whole form in one call (`fill` with several fields) and send one `check` per request;
- with customer data, ask for the schema and counts, not rows;
- start a new session when the context passes about 500 k tokens.

The full rules are in [docs/module-testing.md](docs/module-testing.md#cost).

### Using Orca's browser

Claude in Chrome is the browser `page` is made for. In [Orca](https://github.com/stablyai/orca)'s embedded browser the same snippets run with two changes:

1. Ask for each `page` action with `await: false` in its `args`; Orca refuses a snippet that starts with `await`.
2. Run what `page` returns with `orca eval --page <browserPageId> --expression '<snippet>' --json`.

webscope does not start or drive Orca: the agent runs each command. A page whose content security policy blocks connections to `127.0.0.1` cannot send its requests to webscope.

## What it guarantees

- **It never writes to the database.** `query` is read-only twice (a statement check, and a read-only session); `check`, `code` and `snap` only read. SQL Server has no read-only session, so there the second layer is the login: give the URL a login with only `db_datareader` (`doctor` warns when it can write).
- **Writes happen only through the screen**, with your approval, on rows prefixed `ZZ_`. Cleaning up is done through the screen too.
- **Answers are small and say what they left out**: 50 rows (at most 500), 200 characters per cell, 8000 bytes per answer. The list of tools the agent has to load stays under 2300 bytes (a test checks it).
- **`page` is local**: a server on `127.0.0.1` with a random port and token, which answers only the origin of your app.
- **No guessing**: `check` takes the field-to-column map from you, and every answer of `code` that comes from searching text says it is an estimate.
- With customer data, ask for the schema and for counts, not for rows.
- **The tool reports, the model decides**: webscope only labels facts it can check and never blocks an action. How to report a test honestly is in [docs/usage.md](docs/usage.md#reporting-a-test).

## Migrating a module from a legacy system

The case this was extended for: a module that exists in an old system and was rebuilt, and you want to know what the new one lacks, adds or changes. It takes two origins (`WEBSCOPE_APP_URL=http://old:8088,http://new:5173`), the legacy folder (`WEBSCOPE_LEGACY`) and two tabs of Chrome with the session started. Everything below reads; the only writes are one test row per system through the screen, prefixed `ZZ_`, and only with your approval.

| Step | Ask the agent | What it runs | What comes back |
|---|---|---|---|
| 1. What the module does | «Give me the flows and user stories of `crm/quotes`» | `code flows` | Screens and actions with their conditions and permissions, then endpoints, controllers and tables, as evidence; the stories are written from it and you confirm them |
| 2. What the old code touches | «What does the legacy quotes module call and write, and which tables does the new one not have?» | `code legacy {path, module}` | Each legacy endpoint with its caller and tables; the tables only one side has, split into «named elsewhere in the backend» and «not named» |
| 3. Screens | «Compare the quotes list of the old and the new screen» | `page shape {name, selector}` on each, `page parity {a, b}` | Only the fields, buttons and columns one side has |
| 4. Requests | «Does the new search send and receive what the old one did?» | the same action on both, `page parity {req_a, req_b, map}` | Status and the field names only one side sends or gets, never values |
| 5. What to test | «List the test cases for this module» | `code cases` | A table: happy path, permission, required field, status, HTTP error and empty list, with what runs each |
| 6. A write on both | «Create a `ZZ_` quote on each system and compare what was saved» | `code snap`, `page fill` and `click`, `code snap_diff`, `code rows`, `query` | The rows each system wrote, their differences, and the child rows by count |
| 7. Unit tests | «Plan the unit tests that pin the old behaviour» | `code help {topic: "migration"}`, step 7 | How to write each confirmed difference as a unit test, in the layer that owns the rule |

The whole chain, step by step, is `code help {topic: "migration"}`; the procedure for a whole module is [docs/module-testing.md](docs/module-testing.md). A real run on a quotes module found, among other things, that 21 of 22 tables «only in the legacy» were in fact used by the new backend and that the old screen was saving a number the new one had already taken (`Duplicate entry … 1062`). `CHANGELOG.md` has the detail of each run and what was not checked.

## Getting help

- **A question or a bug:** open an [issue](https://github.com/partprogramming09/webscope/issues). Say the version (`webscope` prints it on start), what you asked the agent, what you expected and what happened; a failure reads `Failed: <what happened>. Next: <what to do>`, so paste that line.
- **A vulnerability:** do not open an issue; follow [SECURITY.md](SECURITY.md).
- **How to use it:** [docs/usage.md](docs/usage.md) is the contract of each tool and the order to use them in; [docs/patterns.md](docs/patterns.md) lists the findings met while testing screens and how to recognize each.

## Documentation

| Document | What it has |
|---|---|
| [docs/usage.md](docs/usage.md) | The contract of each tool, and how to use the four together. |
| [docs/reference.md](docs/reference.md) | Every variable and argument, what was measured on a real application, known limits and what is not in this version. |
| [docs/install.md](docs/install.md) | Installing in Claude Code (plugin or not) and in other agents. |
| [docs/module-testing.md](docs/module-testing.md) | The procedure to test a module as a user and as an attacker. |
| [CHANGELOG.md](CHANGELOG.md) | One entry per version: what changed, what was seen, how it was checked, what was not. |

## Contributing

Maintained by [partprogramming09](https://github.com/partprogramming09). Changes are welcome: [CONTRIBUTING.md](CONTRIBUTING.md) says how to build, test and change the server (`go vet ./...` and `go test -race -count=1 ./...` are what CI runs on Linux and macOS). Each version is one commit with its changelog entry.

## License

[MIT](LICENSE).
