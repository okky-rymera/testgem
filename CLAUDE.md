# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Status

All 5 phases of version one are built. The Go tests and the browser tests (`make e2e`) pass.

1. Sign-in, members, projects, test cases with versions, shared steps.
2. Manual runs: run types with pass rules, results for each data row, close and report.
3. Playwright results: API tokens, the reporter package in `reporter/`, the Automation page.
4. AI: admin settings (encrypted key, models, auto-accept rules, monthly limit), the job queue, the AI inbox with undo.
5. GitHub with a personal token: issue links, sync of issues and test code, bug filing.
6. Test code and steps (2026-12-01): the test folders and the branch of a project, the `@KEY-TCn` tags in Playwright tests and Gherkin scenarios, the compare of the steps of the code with the steps of the case, "Update the case from the code".
7. Preconditions (2026-12-02): a list of states with optional setup steps, for a case and for a folder, and the marks "met" and "not met" in a run.
8. Two databases and embeddings (2026-12-03, branch `feat/sqlite-vectors`): SQLite (the default) or PostgreSQL, both with vector search; embeddings of Voyage AI or Google Gemini, or none. The owner approved the design of the Embeddings card of Admin › AI (canvas version 98), and it is built.
9. Step screenshots (2026-12-04): one screenshot of the expected screen for each step of a case, line of a shared step and setup step, and many screenshots of the tester for each step of a run. The owner approved the design (canvas version 108), and it is built.
10. Case IDs with TC (2026-12-07): a case is `KEY-TCn` and its tag `@KEY-TCn`; old tags and any letter case still work. The key suggestion takes the first letter of each word. The owner approved the design (canvas version 114), and it is built.
11. The shared step picker (2026-12-07): "Insert shared steps" has a search, 25 shared steps at a time, and the steps of the highlighted one. The owner approved the design (canvas version 118), and it is built.
12. The shared step row (2026-12-08): a shared step in a list of steps shows its title, its ID and a toggle "N steps" that opens its lines; no version number. The owner approved the design (canvas version 127), and it is built.
13. Page width (2026-12-08): the content of each page is in a centered column, 1280 px or 840 px. The owner approved the design (canvas version 135), and it is built.
14. Side lists (2026-12-08): the folders of the test cases and the shared steps, the help topics and the cases of a run are at the left edge of the panel, from top to bottom. The owner approved the design (canvas version 140), and it is built.
15. GitHub connection state (2026-12-09): the screens warn before a sync when GitHub is not connected, when GitHub refused the token, or when the token cannot see the repository of a project. The owner approved the design (canvas version 149), and it is built.
16. A shared step in the compare (2026-12-09): the compare of a case with its test counts a shared step as one step, its title. The owner approved the design (canvas version 155), and it is built.
17. A shared step as a precondition (2026-12-10): "Add a shared step" next to "Add a precondition", in a case and in a folder; the line shows the current title of the shared step as a link. The owner approved the design (canvas version 167), and it is built.
18. Loading and busy states (2026-12-10): each click that sends a request shows a spinner or "Saving…" on its control, each load shows gray bars after 0.3 s, a line at the top of the page shows each other wait, and each failure shows a message. The owner approved the design (canvas version 168), and it is built.
19. Code map (2026-12-11): a map tool outside testgem sends which parts of the product code each case covers (API and MCP); the Overview shows the code with a case and the case gap, and a case has the tab "Code". The owner approved the design (canvas version 175), and it is built.
20. Folder tree and search (2026-12-11): the folders of the case list are a tree that opens and closes, the box "Search or jump to" (⌘K) finds folders and cases, and "Advanced search" opens a search page with filters. The case list has no filters and no smart views. The owner approved the design (canvas version 187), and it is built. The owner removed "Include subfolders" on 2026-12-17.
21. Folder tags (2026-12-14): a folder of cases has tags; each case in it and in its subfolders counts as having them (run types, search, suggestions).
22. Definitions (2026-12-14): a name with details for an object that the tests need, at the project, a folder or a case; a step mentions it as `[[name]]`, with autocomplete; a run shows it on hover or click. A folder has the ID `KEY-Fn`. The owner approved the design in words (no canvas), and it is built.
23. Reorder by drag handle (2026-12-15): the preconditions of a case and a folder, the steps of each list, and the columns and rows of the test data move by a handle (drag, or a click for a menu of moves). No arrows. The owner chose it by ask_user, and it is built.
24. Preview run (2026-12-15): "Preview run" in the case editor shows the draft as a tester sees it in a run, one page for each data row, read-only. It uses the components of the run page and the run copy of the server (`POST /cases/preview`). It is built.
25. Folder path (2026-12-16): above the title of a case, of a folder of cases and of a shared step, a breadcrumb with chevrons shows the folders that it is in, then its ID (the last folders that fit, "…" before them for the others, which opens the whole path; a name shows whole while the row has room, and keeps 8 rem when it has none); each folder links to the list at it. It is built.
26. The list of the cases of a run (2026-12-16): the cases are in their folders, with the tabs To do, Failed and All, "Only my cases", a search, and previous and next buttons. The list draws only the rows on the screen, and the page loads the steps of the open case only. The owner approved the plan in words (no canvas), and it is built.
27. Categories of definitions (2026-12-17): an optional word of the team ("Product", "Coupon") that shows before the name in each mention, `[[Product: name]]`, and groups the Definitions page. A change of it changes each text, as a rename does. The owner approved the plan in words (no canvas), and it is built.
28. One header rule (2026-12-17): the top bar looks the same on each page: the name of the section in the main menu, and the actions. On the page of an item the name links to the section, and the path and the ID are above the title of the item, not in the bar. The project is not in the bar. The owner chose it in words (no canvas), and it is built.
29. Long folder descriptions (2026-12-17): a folder description has 10,000 characters at most, a long one shows 8 lines and "Show more", and the MCP tool `list_folders` gives the start of each one (`get_folder` gives all). The owner approved it in words (no canvas), and it is built.
30. Folder history (2026-12-17): "History" in the menu of a folder shows each change of its name, description and preconditions, with a restore of an old name or description. Over MCP and with an API token, a save of a description needs the code of the full text (`description_rev`), so a program cannot save a part over it. The owner approved it in words (no canvas), and it is built.
31. Folder tree in the case editor (2026-12-18): a case and a new case show the folder tree of the case list at the left (from 1024 px up), with the folder of the case selected; a click opens the list at that folder, and "Hide folders" hides it. It is built.
32. Move a folder (2026-12-18): "Move to folder…" in the menu of a folder of cases, `parent_id` or `no_parent` in the folder update of the API, and `update_folder` over MCP. A folder cannot go into itself or into a folder inside it. The owner approved the plan in words (no canvas), and it is built.
33. Row IDs (2026-12-18): each data row has a permanent number; its ID is `KEY-TCn-m` and its tag `@KEY-TCn-m` (the row tag wins over the case tag). The old tag forms `@KEY-n` and `@KEY-TCn:2` link nothing, and a test with one shows the reason. The owner approved the plan in words (no canvas), and it is built.
34. Long project keys (2026-12-18): a project key has 2 to 16 letters or digits (before: 2 to 6), and no `-`. The owner chose it in words (no canvas), and it is built.
35. The check of a changed test (2026-12-21, branch `feat/code-checks`): testgem keeps the approved copy of each linked test. After a change, fewer checks or steps or a new skip go to a person; the AI judges each other change; a case shows "Not checked" while the AI cannot check. A person can update the guide from the code, raise an issue, or say "This is fine". The Automation page lists the checks. The owner approved the plan in words (no canvas), and it is built.
36. The tests of the data rows (2026-12-21, branch `feat/row-tests`): a case has one or more tests, each with its rows and its own check (table `case_tests`). A gear before each row ID says if a test covers it, a CI run leaves out the rows with no test, and a case with such rows is "Partly automated". The owner approved the design (canvas https://claude.ai/artifact/YCFvNXSMAxLBKQB6bGpnEX), and it is built.
37. Linked issues above the tabs (2026-12-23): the linked issues of a case are chips above the tabs, closed ones hidden behind "N closed"; the AI acceptance check is removed (screen, API, MCP, AI job, columns). The owner chose it in words (no canvas), and it is built.
38. One row, one test (2026-12-23): the switch "Automation | Guide" of the Steps block is gone, and "Steps & data" always shows the steps of the case. A data row (or a case with no rows) with more than one test shows a warning on the case, an amber gear, and a list on the Automation page. The owner approved it in words (no canvas), and it is built.
39. The guide with a mark on each step (2026-12-23): the Automation tab shows the steps of the case, each with "done" or what is wrong, and two answers ("The guide: raise an issue", "The test: update the guide"). The AI gets the values of the data rows of the test, and the `beforeAll` and `beforeEach` blocks of its file. A warning icon on the Automation tab shows the problems on hover; the case has no banner. The owner approved it in words (no canvas), and it is built.
40. Reject many proposals (2026-12-23): "Reject all" on a tab of the AI inbox (not "Test code"), `POST /inbox/reject` and the MCP tool `reject_ai_proposals`. The sync proposes a shared step only for 3 steps in 2 cases or 2 steps in 3 cases, and 20 of these proposals wait at most. The owner approved it in words (no canvas), and it is built.

Never checked against the real service (only against local stand-ins and the real SDK):

- A real MCP client such as Claude Code. The tests use the client of the official Go SDK (`modelcontextprotocol/go-sdk`) against the real server.
- The Claude API. No key was available. The request shape comes from `anthropic-sdk-go/v2`. This also covers the image blocks of "Send screenshots to the model".
- The embedding APIs of Voyage AI and Google Gemini. No key was available. The request shapes come from their REST references (read on 2026-12-03). The Gemini reference puts `outputDimensionality` and `taskType` inside `embedContentConfig`; a guide example of Google puts `output_dimensionality` at the top. testgem follows the reference, and accepts any vector size that comes back.
- A PostgreSQL service with pgvector other than the Docker image `pgvector/pgvector:pg17` (Supabase, Neon, RDS).
- The GitHub API. No token was available. (The answer shapes of the commit, file list and file content calls of the test code sync were checked once on a public sample repository with no token, on 2026-12-01.)
- "Continue with GitHub" sign-in. It needs a GitHub OAuth app.

## Not built (compared with the design, screen by screen)

The owner agreed to leave these out of version one: generated docs, the "Ask testgem" chat, Slack and Teams, Jira, import from other tools, traceability export, billing, Google and company single sign-on, magic links, CI starts, pull requests (so also "test fix" proposals, "automate manual cases" and `npx testgem link`).

These are in the design, are not in that list, and are not built:

- **Sign-in:** "forgot password" (testgem sends no email; an admin sets a password). The owner said on 2026-11-30: leave it out for now, maybe a Supabase account later.
- **Overview and Automation:** "Automate manual cases" as the design shows it (the AI writes Playwright code and opens a pull request). The rating alone is built.
- **Case editor:** the AI panel has no "Review PR" kind, because testgem opens no pull requests.
- **Run types:** notifications (they need email or chat).
- **Rules:** "Accept and notify" keeps a notice in the AI inbox. It sends no email or chat message.
- **Your settings:** notifications (they need email or chat). The language field is left out by an owner decision.

## Commands

```sh
./start.sh      # start all: database, build when the code changed, server on :8787
./start.sh dev  # the same in development mode, with live reload on :5173
make db        # start PostgreSQL (with pgvector) in Docker on port 5433, and make the test database
make dev-api   # Go server on :8787 (API only)
make dev-web   # screens with live reload on :5173, /api goes to :8787
make types     # make web/src/api/types.ts again from internal/api/types.go
make build     # one program file with the screens inside: bin/testgem
make test      # Go tests on SQLite, then the server and db tests on PostgreSQL (need `make db`), the TypeScript check, the reporter tests
TESTGEM_TEST_DB=postgres go test ./internal/server -count=1   # the server tests on PostgreSQL
make lint
go test ./internal/server -run TestCaseVersions -count=1   # one test
make e2e                    # browser tests (Playwright) of the whole app on SQLite, in e2e/
make e2e-postgres           # the same on PostgreSQL (needs `make db`)
make e2e ARGS=03-cases      # one file of the browser tests
./scripts/publish.sh        # publish to a server: takes the SSH address from .env or asks, then tests, builds, backs up, installs, restarts and checks
```

`scripts/publish.sh`:

- It reads the SSH address (`PUBLISH_SSH`) and the site to check (`PUBLISH_SITE`) from `.env` at the top of the repository, which git ignores. A note after ` #` is not part of a value. With no value, it asks. With a value for `PUBLISH_SSH`, it stops before it connects when no terminal is open (a job or a Claude session). It keeps no server details in git.
- The top of the script lists what the server must have.
- Its tests are `./scripts/publish.test.sh`. They take about a minute and are not part of `make test`. Run them after each change to `publish.sh`.
- The tests run a fake server with stand-ins for `ssh`, `sudo` and `systemctl`. `TESTGEM_TEST_ROOT` moves the server paths into a test folder.
- Never run the script against a real server from a Claude session. It runs `sudo` there.

The browser tests (`e2e/`):

- `make e2e` builds the app and starts it on port 8788 with its own data folder (`e2e/.data`, emptied at each start) and its own SQLite file in it. `make e2e-postgres` uses the database `testgem_e2e` (emptied at each start). The normal database and `data/` stay untouched. A test that reads the database uses `sql(postgres, sqlite)` of `lib.ts`, with a statement for each database when they differ.
- The Claude API and the GitHub API are local stand-ins (`e2e/standins/server.mjs`, ports 8790 and 8791). A test controls them with `fakeAI` and `fakeGitHub` from `e2e/tests/lib.ts`. The embedding APIs of Voyage AI and Gemini are on the port of the Claude API (`/v1/embeddings`, `:batchEmbedContents`; `/__embeddings` lists what testgem sent). A key with "wrong" in it is refused.
- The tests run one after the other (one server, one AI queue). Each test makes its own project with its own key. The files have numbers because the AI key and the GitHub token are settings of the whole install: `07-ai` and `08-github` run last and remove them at the end.
- A test finds elements by role and visible label. There are no `data-testid` attributes. Give a new control a label.
- After a change in `web/src`, build again before the tests (`make e2e` does it). The tests use `bin/testgem`, not the dev server.
- `e2e/fixtures/shop-tests` is a small Playwright project that `06-playwright-results` runs as a separate process, with the real reporter from `reporter/`.
- The tests cover the main flows of each built screen, not each branch. Not covered: "Continue with GitHub" sign-in, the real Claude and GitHub services, the sync that the server starts by itself every 15 minutes (the tests use "Sync now"), and video or large files as attachments.
- Keep `retries` at 0. Each test makes a project with a fixed key, so a second try in the same session fails on "key already used". Start the session again in its place.
- A session must stay shorter than 15 minutes (the full suite takes 2). After 15 minutes the server syncs each project by itself, and that can race the test code tests.
- Never run `playwright install --with-deps`: it calls `sudo`.

Settings are environment variables. `internal/config/config.go` lists them all. The AI key and the GitHub token are not environment variables: an admin sets them in the app (Admin › AI, Admin › Integrations), and the server stores them encrypted.

The encryption key is `TESTGEM_SECRET_KEY`, or the file `data/secret.key` that the server makes on first start. Without it the stored key and token cannot be read. Do not commit `data/`.

The `data` folder also holds the uploaded files (`data/attachments`). Its default place is the folder where the server starts. Start the server from the same folder each time, or set `TESTGEM_DATA_DIR` to a fixed path.

Never run `sudo` here. PostgreSQL runs in Docker for this reason; do not start the system service.

The image of that PostgreSQL changed on 2026-12-03 from `postgres:17-alpine` to `pgvector/pgvector:pg17`, on the same data. The two images sort text in other orders, so the old text indexes are in the wrong order (a lookup can miss a row, and a unique value can get a copy). `scripts/pg-sort-rules.sh` rebuilds the indexes of each database that the old image made, one time, and stores the version of the sort rules. `./start.sh` and `make db` run it after the container starts. When a copy got in, the script stops and names it.

The database is `TESTGEM_DATABASE_URL`: `postgres://…` for PostgreSQL, or `sqlite:path` for SQLite (a file path with no `?` options: testgem sets the driver options itself). With no value, testgem uses the SQLite file `testgem.db` in the data folder. Before 2026-12-03 no value meant the PostgreSQL of `compose.yaml`. So, with no value and no SQLite file yet, testgem stops with a message when that PostgreSQL holds an install with members (`db.CheckNewDefault`, called in `cmd/testgem`); an empty install would let the first visitor make the admin. `./start.sh` starts that PostgreSQL first when its Docker volume is there. The log names the database at each start (`db.Where`, with no password). `./start.sh` starts Docker only for a PostgreSQL address on this machine. testgem has no tool that moves data from one database to the other (owner, 2026-12-03).

On Supabase, use the direct address or the session pooler (port 5432), not the transaction pooler (port 6543). The transaction pooler does not keep prepared statements (pgx uses them), and it does not keep the session advisory locks of `pool.Lock`. Source: https://supabase.com/docs/guides/troubleshooting/disabling-prepared-statements-qL8lEL. Not tried against Supabase.

## Architecture

- `cmd/testgem` starts the server. `internal/db` opens the database and applies the SQL files of its kind (goose, embedded) at each start: `migrations/postgres` (0001 to now) or `migrations/sqlite` (`0029_base.sql` is the whole schema after PostgreSQL 0029). Each new migration needs a file in both folders, with the same number and name (`TestMigrationFilesAreInSequence`). `TestSchemasMatch` compares the columns of the two schemas.
- Both databases give the interface `db.DB`, with the types of pgx (`pgx.Tx`, `pgx.Rows`), so the server has one set of queries, written for PostgreSQL. On SQLite, `translate.go` rewrites the PostgreSQL words that SQLite does not know (casts, intervals, `= any($1)`, `ilike`, `for update`, `update t x`, `extract(epoch …)`, `jsonb_*` functions). The casts go first, so a cast on the operand of an interval works. Each side of `ilike` can be a chain of `||`; an arithmetic operator next to `ilike` needs brackets. It refuses a form that it cannot rewrite, with a clear error: `distinct on`, `lateral`, `unnest`, `date_trunc`, `generate_series`, advisory locks, `&&`, `@>`. Write such a query in a form that both accept, or ask `pool.Kind()`. Advisory locks are `pool.Lock` and `pool.TxLock`.
- SQLite (`sqlite.go`, `modernc.org/sqlite`, pure Go): WAL, one writer connection (each write transaction waits for the one before it, up to `db.WriteWait`), and up to 8 reader connections that never wait for a write. Times are UTC text (`db.TimeFormat`), lists and objects are JSON text. A RETURNING may name only the table that the statement changes. Do not hold a write transaction during a call to an outside service: on SQLite it stops each other write.
- Vectors: sqlite-vec on SQLite (`modernc.org/sqlite/vec`), pgvector on PostgreSQL. testgem adds the extension and the column `embeddings.vec` at start when it can (`addVectorColumn`); without it, `pool.Vectors()` is false and the embeddings are off. Use `Kind().VectorParam(n)` and `Kind().CosineDistance(a, b)` for the vector SQL; a vector goes as JSON text (`db.VectorText`).
- `internal/server` is the HTTP API (chi + pgx, hand-written SQL, no ORM). One file for each area: `auth.go`, `tokens.go`, `projects.go`, `cases.go`, `case_views.go`, `search.go`, `datasets.go`, `shared.go`, `shared_search.go`, `runs.go`, `playwright.go`, `settings.go`, `jobs.go`, `inbox.go`, `sync.go`, `code_sync.go`, `codesteps.go`, `code_views.go`, `overview.go`, `preconds.go`, `step_images.go`, `code_map.go`, `code_map_views.go`, `project_search.go`, `code_check.go`, `case_tests.go`, `code_tags.go`, `run_list.go`, `folder_tags.go`, `folder_history.go`, `definitions.go`, `case_preview.go`. Routes and role guards are in `server.go`.
- A request signs in with the session cookie (browser) or with `Authorization: Bearer tgm_…` (API token, acts as its member).
- Access to a project is decided in one place: `loadProject` (`projects.go`, with `access.go`). It gives 404 to a member who cannot open the project, and it puts the member in the request with the role for that project. So `requireRole` and `currentUser(r).Role` inside `/api/projects/{key}` are the project role. `installRole(r)` is the role of the install. A route that is not below `/api/projects/{key}` and shows project data must check the access itself (`canOpen`, `canOpenProject`, `roleIn`): the list of projects, the two `/attachments/{id}` routes, the key check, the AI status. `TestClosedProjectHidesEachRoute` walks the router and tries each project route as a non-member.
- `mcp.go` is the MCP server at `/mcp` (official Go SDK, stateless, JSON answers). It takes an API token only, never the session cookie. Each tool (`mcp_tools.go`) runs one API route inside the server with the same token (`runTool`), so the roles, `loadProject`, the input checks and the activity log are the ones of the route. A route that is not a tool must be in `mcpNotOffered` with the reason: `TestMCPCoversEachRoute` walks the router. A new API route needs a tool or an entry there.
- `internal/ai` is the only code that calls the model. It has the `Provider` interface and the Anthropic one (official Go SDK, structured JSON output). Tests use a fake provider. `internal/github` is a small GitHub client (issues, file contents). `internal/secret` encrypts stored secrets.
- AI work is a queue in the table `ai_jobs`. One worker (`Server.RunWorker` in `jobs.go`) takes jobs in order. A key error pauses all AI work and the jobs wait; an overload makes the job try again later. Tests call `Server.WorkAll` in place of the worker.
- Each AI result is a row in `ai_suggestions` (`inbox.go`). `addSuggestion` applies the auto-accept rule. `decide` is the one path for accept, reject and undo, for people and for rules. The payload type (`case`, `label`, `update`, `deleted`, `shared`) says what an accept does; `ruleKind` maps it to a rule.
- A draft of the AI is a real case with `review_state = 'draft'`. It has a number, but runs skip it until it is accepted.
- `sync.go` compares a project with GitHub (linked issues, issues with the story label) and looks for steps that repeat. The code part is `syncCode` in `code_sync.go`: it reads the test files, links each case to the test with its tag, and checks each changed test against its case (`recheckCode` in `code_check.go`: the rules of the code first, then the AI task `check_code`). The parsers of Playwright steps and Gherkin scenarios and the word compare are in `codesteps.go`. The worker runs the sync every 15 minutes; "Sync now" runs it at once.
- `web/src/lib/helpers.ts` holds helpers with no screen parts. Component files export components only (the lint rule for live reload).
- `reporter/` is the npm package `@testgem/playwright` (plain JavaScript, no build step). It posts one report per Playwright process to `POST /api/projects/{key}/playwright`. It is not published to npm yet.
- `internal/api/types.go` is the one source of the JSON shapes. `make types` (tygo) writes the TypeScript copy. Do not edit `web/src/api/types.ts` by hand. An embedded struct needs the tag `tstype:",extends"`.
- `web/` is the React app (Vite, Tailwind 4, shadcn/ui, TanStack Query, React Router). `web/src/api/hooks.ts` holds all server calls. `web/embed.go` puts `web/dist` into the Go program.
- The server refuses JSON with unknown fields. A screen must send the exact request shape.
- A handler returns `errField(...)` or `errStatus(...)` for a message that the person can read. All other errors go to the log and show a general message.
- Tests in `internal/server/server_test.go` run the real HTTP handler on a real database: a new SQLite file for each test, or with `TESTGEM_TEST_DB=postgres` the database `testgem_test` (they drop and make the schema again for each test). A trigger or another SQL of a test that differs between the databases uses `dialect(pg, sqlite)`. Do not add mocks of the database.
- Unit tests: `internal/server/unit_test.go` (the small functions of the server, with no database), and one `_test.go` file in each of `internal/ai`, `internal/github`, `internal/secret`, `internal/config` and `internal/db`. The AI and GitHub tests use a local HTTP server (`httptest`), never the real service. The `internal/db` test makes its own database (`testgem_db_unit`) and removes it, because the server tests empty `testgem_test` at the same time.
- `reporter/index.test.js` holds the unit tests of the reporter (`node --test`, no dependency). A local HTTP server stands in for testgem.

## Tests for each change

- A change in behavior needs a test in the same change. A bug fix needs a test that fails before the fix.
- A change to an API route or to the database: add an API test in `internal/server` (real server, real database).
- A change to a small function with no database: add a case to `internal/server/unit_test.go`, or to the `_test.go` file of that package.
- A change to the reporter: add a test to `reporter/index.test.js`.
- A new screen flow, or a change to a main flow: add or update a browser test in `e2e/`. A small screen change needs no browser test.
- A new test must fail when the rule it checks is broken. Break the rule one time to confirm, then restore it.
- Before you report "done", run `make test` and `make lint`. Run `make e2e` also when `web/src`, an API route or the reporter changed.

## What testgem is

testgem is a test management program. The goals are: simple, easy to use, and AI first.

The design is a claude.ai Design canvas with 29 screens: https://claude.ai/artifact/KSHjrS7wRQYhoztuLCtUMi

- Read it with the Artifact tool (`action: "read"`), not with a web fetch.
- The design is a guide, not a contract. The owner said the design can change as development decisions are made.
- The sample data in the design has mismatches between screens (counts, issue titles). Ignore them.

## UI changes (owner rule of 2026-12-02, changed on 2026-12-11)

Since 2026-12-11, do not draw a screen change in the design canvas before the code. The owner wants faster work.

For each change to a screen:

1. Follow UI and UX best practice: the `ui-design` skill (`~/.claude/skills/ui-design/SKILL.md`) holds the default rules. Research the usual pattern in modern products before you build it. Do not invent a pattern when a known one fits. In testgem: the components are in `web/src/components/ui`, the color tokens in `web/src/index.css`, messages use sonner, and dates use the date helpers of `helpers.ts`.
2. In the plan, write in words what changes on each screen, and each state (empty, loading, error, edit).
3. Build it after the plan is approved. Then take screenshots of the important states, and compare them with the `ui-design` rules.
4. Do not update the canvas. It shows the screens up to canvas version 187. For later changes, the built app is the reference.

## Decisions for version one (owner confirmed)

- **Audience:** one team on its own server. One company per install. No billing, no plans, no sign-up for other companies.
- **Backend:** one Go server.
- **Database:** PostgreSQL. Since 2026-12-03 also SQLite, chosen by the database address (owner).
- **Screens:** a separate JavaScript app (React, Tailwind, shadcn/ui) that talks to the Go server. Go does not render the pages.
- **Features:** projects, test cases with steps and data rows, shared steps, manual runs, run reports, Playwright results, and the AI inbox.
- **Playwright:** a small JavaScript reporter package sends results to testgem. testgem also reads the code repository, so that it can show when a test changed but its case did not. testgem does not write to the repository.
- **AI provider:** Anthropic only. Keep the provider behind an interface so that others can be added later. The admin supplies the key.
- **AI changes:** AI proposals go to the AI inbox. Admins can set auto-accept rules for small changes. Each auto-accepted change is logged and can be undone for 7 days.
- **Issue tracker:** GitHub Issues (read issues to draft cases, file bugs from failed runs).

## More decisions (owner confirmed on 2026-11-28)

- The AI key is set by an admin in the app and stored encrypted (owner decision, 2026-11-28). GitHub access is a personal access token (owner chose this over a GitHub App).
- Left out of version one: generated docs pages, the "Ask testgem" chat panel, Slack and Teams messages, Jira, import from other tools, traceability export, billing. (The MCP server was also on this list. The owner asked for it on 2026-12-01.)
- Sign-in: email with password, plus "Continue with GitHub". No Google, no company single sign-on, no magic link. There is no open sign-up: the first person makes the admin account, then an admin adds members.
- testgem does not start CI runs and does not open pull requests. So there is no "test fix" proposal kind.
- Build order: base, then manual runs, then Playwright results, then AI, then GitHub.
- Not confirmed: the code host is GitHub and the CI is GitHub Actions.

## Domain rules taken from the design

These rules affect the data model across many screens.

- **IDs:** each project has a short key (2 to 16 letters or digits, unique; 2 to 6 before 2026-12-18). Cases are `KEY-TCn`, shared steps are `KEY-Sn`, the Playwright tag is `@KEY-TCn` (since 2026-12-07, see below). When a key changes, the old IDs must keep working.
- **Versions:** each save of a case or shared step makes a new version. A restore adds a new version. A result stays attached to the case version it ran on.
- **Data rows:** a case can have parameters (text, list, secret) and rows. The case runs one time per row. The result of the case is its worst row (fail, then blocked, then skip, then pass). Secret values are never sent to the AI model.
- **Shared steps:** a change to a shared step changes every case that uses it. Open runs keep the old version until they close.
- **Run types:** each project defines run types (for example Nightly, Smoke, Regression). A run type sets which cases run and the pass rule. A run keeps the pass rule that was in effect when it was judged.
- **Case fields:** automated or manual, AI draft or accepted, and in sync or drifted are separate fields. The design shows them in one "Status" column, but they can overlap.
- **One name per concept:** failure labels are "Product bug", "Test issue", "Environment". The design uses "Test issue" and "Test problem" for the same label; use "Test issue".

## Decision logs (read on demand)

The detailed decisions of each build are in `docs/decisions/`, word for word as they were in this file until 2026-12-10. Claude Code does not load them at the start of a session. Before you change an area, read its file. Each heading says if the owner confirmed the decisions or did not review them.

- `general.md`: the code review of 2026-11-30, the design gaps, and the general build log (cases, runs, data sets, projects, members, AI tasks, Admin, help, quarantine, the sample project).
- `screens.md`: the design sync of 2026-12-02 (the folder heading, the shared step pages), the page width, the side lists, the loading and busy states, the list of the cases of a run.
- `mcp.md`: the MCP server, secret values over MCP, screenshots over MCP (upload links).
- `preconditions.md`: the preconditions of cases and folders, and their marks in a run.
- `test-code.md`: the test code sync, the compare of code steps with case steps, the Gherkin Background, the Automation tab, a shared step in the compare, the rules for expected results, the check of a changed test (the approved copy, the rules, the AI task, the three answers of a person), the tests of the data rows (`case_tests`, the rows of a computed tag, the CI run that leaves out a row), the tags that a test takes from a table, one test for each row, the guide with a mark on each step, the code before a Playwright test (`beforeEach`).
- `databases-embeddings.md`: SQLite and PostgreSQL, the embeddings and the search for similar cases.
- `step-screenshots.md`: the step screenshots of cases, and the screenshots of testers in a run.
- `case-ids.md`: case IDs (`KEY-TCn`), tags, the key suggestion, row IDs (`KEY-TCn-m`).
- `shared-steps.md`: the shared step picker, the shared step row.
- `github.md`: the GitHub connection state.
- `code-map.md`: the code map (code to case), its save and check, the Overview parts and the Code tab.
- `search.md`: the folder tree of the case list, the removal of "Include subfolders", the quick search, the search page and its filters, the folder tags.
- `security.md`: the sign-in limit, API tokens, the token guard, the security headers, the time limits, private files, the two code reviews of that work.
- `folders.md`: the history of a folder and the restore, the move of a folder.
- `definitions.md`: the definitions, the `[[name]]` mentions and their links, the categories, the run copy, the folder ID.
- `run-preview.md`: "Preview run" in the case editor, the route `cases/preview`, the run components that the run page and the preview share.

Write a new decision in the file of its area, or in a new file of `docs/decisions/` with a line here. Do not write decision logs in this file: Claude Code warns when its instruction files are more than 150,000 characters together.

## Rules for each change (from the decision logs)

These rules are in the decision logs too. They apply to each new change.

- A new API route needs an MCP tool, or an entry in `mcpNotOffered` and in `tokenRules` (`security.md`).
- The instructions of the MCP server and each tool description have 2,048 characters at most, because a client cuts the rest (`TestMCPTextsFit`). Put a rule about one tool in the description of that tool (`mcp.md`).
- A new route with the token rule `browser` needs the middleware `browserOnly` in `server.go` (`security.md`).
- A new route that takes or gives a file needs `bigTransfer` (`security.md`).
- A new route that reads its body with no `readJSON` must check `lateBody` before its own message (`security.md`).
- The 3 users of the audit search of a token must stay routes of Admin (`adminRoute`), or get the rule `allProjects` (`security.md`).
- A browser test file imports `test` from `./lib`, not from `@playwright/test`. When a screen breaks the content security policy, change the screen, not the policy (`security.md`).
- Do not add the setup code for the first account again without a new owner decision (`security.md`).
- Raise `compareRule` with each change of the rules of the compare or of the check of a changed test (`test-code.md`).
- A new way to say that a test follows its case must go through `approveCode`, and a rule that sends a test to a person must stay in code (`ruleFindings`), not in the AI prompt (`test-code.md`).
- Use `caseKey`, `caseTag` (server) and `caseId` (screens) for each case ID that a screen, a message, an AI prompt or a log line shows (`case-ids.md`).
- Each new page puts its content in a `page-col` (`screens.md`), with `px-6`, and has a `PageBar` with the name of its section; a path or an ID goes above the title in the content, never in the bar (`screens.md`).
- A screen uses the colour names of `web/src/index.css`, not a fixed colour (`general.md`).
- Use the date helpers of `helpers.ts` for each date that a screen shows (`general.md`).
- When a behavior changes, change its help page in the same change (`general.md`).
- A part of a screen that can leave the page when its request is done uses `mutateAsync().then(…)` for its message (`general.md`).
- Each control that sends a request shows that it waits (`Button loading`, `SaveStatus`, or a spinner in the control), and each load shows gray bars from `components/Loading.tsx`, never a blank area or an empty text (`screens.md`).
- A change that ends after a wait changes the newest draft with a function (`applyChange`), never a copy of the list from the click (`general.md`).
