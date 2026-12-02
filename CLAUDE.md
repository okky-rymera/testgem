# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Status

All 5 phases of version one are built. The Go tests and the browser tests (`make e2e`) pass.

1. Sign-in, members, projects, test cases with versions, shared steps.
2. Manual runs: run types with pass rules, results for each data row, close and report.
3. Playwright results: API tokens, the reporter package in `reporter/`, the Automation page.
4. AI: admin settings (encrypted key, models, auto-accept rules, monthly limit), the job queue, the AI inbox with undo.
5. GitHub with a personal token: issue links, sync of issues and test code, bug filing.
6. Test code and steps (2026-12-01): the test folders and the branch of a project, the `@KEY-n` tags in Playwright tests and Gherkin scenarios, the compare of the steps of the code with the steps of the case, "Update the case from the code".
7. Preconditions (2026-12-02): a list of states with optional setup steps, for a case and for a folder, and the marks "met" and "not met" in a run.

Never checked against the real service (only against local stand-ins and the real SDK):

- A real MCP client such as Claude Code. The tests use the client of the official Go SDK (`modelcontextprotocol/go-sdk`) against the real server.
- The Claude API. No key was available. The request shape comes from `anthropic-sdk-go/v2`. This also covers the image blocks of "Send screenshots to the model".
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
make db        # start PostgreSQL in Docker on port 5433, and make the test database
make dev-api   # Go server on :8787 (API only)
make dev-web   # screens with live reload on :5173, /api goes to :8787
make types     # make web/src/api/types.ts again from internal/api/types.go
make build     # one program file with the screens inside: bin/testgem
make test      # Go tests (need `make db`), the TypeScript check, and the reporter tests (Node)
make lint
go test ./internal/server -run TestCaseVersions -count=1   # one test
make e2e                    # browser tests (Playwright) of the whole app, in e2e/
make e2e ARGS=03-cases      # one file of the browser tests
```

The browser tests (`e2e/`):

- `make e2e` builds the app and starts it on port 8788 with its own database (`testgem_e2e`, emptied at each start) and its own data folder (`e2e/.data`). The normal database and `data/` stay untouched.
- The Claude API and the GitHub API are local stand-ins (`e2e/standins/server.mjs`, ports 8790 and 8791). A test controls them with `fakeAI` and `fakeGitHub` from `e2e/tests/lib.ts`.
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

## Architecture

- `cmd/testgem` starts the server. `internal/db` opens the pool and applies the SQL files in `internal/db/migrations` (goose, embedded) at each start.
- `internal/server` is the HTTP API (chi + pgx, hand-written SQL, no ORM). One file for each area: `auth.go`, `tokens.go`, `projects.go`, `cases.go`, `case_views.go`, `search.go`, `datasets.go`, `shared.go`, `runs.go`, `playwright.go`, `settings.go`, `jobs.go`, `inbox.go`, `sync.go`, `code_sync.go`, `codesteps.go`, `code_views.go`, `overview.go`, `preconds.go`. Routes and role guards are in `server.go`.
- A request signs in with the session cookie (browser) or with `Authorization: Bearer tgm_…` (API token, acts as its member).
- Access to a project is decided in one place: `loadProject` (`projects.go`, with `access.go`). It gives 404 to a member who cannot open the project, and it puts the member in the request with the role for that project. So `requireRole` and `currentUser(r).Role` inside `/api/projects/{key}` are the project role. `installRole(r)` is the role of the install. A route that is not below `/api/projects/{key}` and shows project data must check the access itself (`canOpen`, `canOpenProject`, `roleIn`): the list of projects, the two `/attachments/{id}` routes, the key check, the AI status. `TestClosedProjectHidesEachRoute` walks the router and tries each project route as a non-member.
- `mcp.go` is the MCP server at `/mcp` (official Go SDK, stateless, JSON answers). It takes an API token only, never the session cookie. Each tool (`mcp_tools.go`) runs one API route inside the server with the same token (`runTool`), so the roles, `loadProject`, the input checks and the activity log are the ones of the route. A route that is not a tool must be in `mcpNotOffered` with the reason: `TestMCPCoversEachRoute` walks the router. A new API route needs a tool or an entry there.
- `internal/ai` is the only code that calls the model. It has the `Provider` interface and the Anthropic one (official Go SDK, structured JSON output). Tests use a fake provider. `internal/github` is a small GitHub client (issues, file contents). `internal/secret` encrypts stored secrets.
- AI work is a queue in the table `ai_jobs`. One worker (`Server.RunWorker` in `jobs.go`) takes jobs in order. A key error pauses all AI work and the jobs wait; an overload makes the job try again later. Tests call `Server.WorkAll` in place of the worker.
- Each AI result is a row in `ai_suggestions` (`inbox.go`). `addSuggestion` applies the auto-accept rule. `decide` is the one path for accept, reject and undo, for people and for rules. The payload type (`case`, `label`, `update`, `deleted`, `shared`) says what an accept does; `ruleKind` maps it to a rule.
- A draft of the AI is a real case with `review_state = 'draft'`. It has a number, but runs skip it until it is accepted.
- `sync.go` compares a project with GitHub (linked issues, issues with the story label) and looks for steps that repeat. The code part is `syncCode` in `code_sync.go`: it reads the test files, links each case to the test with its tag, and compares the steps (`recheckCode`). The parsers of Playwright steps and Gherkin scenarios and the compare are in `codesteps.go`. The worker runs the sync every 15 minutes; "Sync now" runs it at once.
- `web/src/lib/helpers.ts` holds helpers with no screen parts. Component files export components only (the lint rule for live reload).
- `reporter/` is the npm package `@testgem/playwright` (plain JavaScript, no build step). It posts one report per Playwright process to `POST /api/projects/{key}/playwright`. It is not published to npm yet.
- `internal/api/types.go` is the one source of the JSON shapes. `make types` (tygo) writes the TypeScript copy. Do not edit `web/src/api/types.ts` by hand. An embedded struct needs the tag `tstype:",extends"`.
- `web/` is the React app (Vite, Tailwind 4, shadcn/ui, TanStack Query, React Router). `web/src/api/hooks.ts` holds all server calls. `web/embed.go` puts `web/dist` into the Go program.
- The server refuses JSON with unknown fields. A screen must send the exact request shape.
- A handler returns `errField(...)` or `errStatus(...)` for a message that the person can read. All other errors go to the log and show a general message.
- Tests in `internal/server/server_test.go` run the real HTTP handler on a real database (`testgem_test`). They drop and make the schema again for each test. Do not add mocks of the database.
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

## UI changes: design first (owner rule of 2026-12-02)

For each change to a screen, do these steps in this order:

1. Change the design canvas first. Change the screen (artboard) that the change is on, or add a state of it (for example, the edit state of a control).
2. Follow UI and UX best practice: the `ui-design` skill (`~/.claude/skills/ui-design/SKILL.md`) holds the default rules. Research the usual pattern in modern products before you draw it. Do not invent a pattern when a known one fits. In testgem: the components are in `web/src/components/ui`, the color tokens in `web/src/index.css`, messages use sonner, and dates use the date helpers of `helpers.ts`.
3. Give the owner the link to the changed screen (`<canvas url>#artboard-<name>`). Then stop and wait for the OK of the owner.
4. Change the code only after the OK. The code must look and behave as the approved design.
5. Keep the design up to date. When the code differs from the design for a reason, change the design to match, or ask the owner which one to follow.

Do not change the code of a screen before step 3. A screenshot of the built screen does not replace the design step.

## Decisions for version one (owner confirmed)

- **Audience:** one team on its own server. One company per install. No billing, no plans, no sign-up for other companies.
- **Backend:** one Go server.
- **Database:** PostgreSQL.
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

## Decisions from the code review (owner confirmed on 2026-11-30)

- A Playwright report ignores a test with the tag of an AI draft: no result, no change to the draft, and not "a test with no case". The first report after the accept counts the test.
- The pass rule "no new failures" also needs a result for each case: a case with no result or a blocked case fails the rule, and so does a run where no case counts.
- A secret value of 1 to 3 characters is removed from the text for the model as a whole word only (`scrubWord` in `jobs.go`). A longer value is removed from each place. No secret value is refused on save.
- A person who takes a rejected AI draft out of the archive accepts it. A draft with a proposal that still waits stays a draft.
- A tester cannot undo an AI change to a case, from the AI inbox or from the case history (`refuseTester` in `inbox.go`).
- On GitHub Actions the run key is `github-<run id>`, with no attempt number. "Re-run failed jobs" reports into the first run and replaces the old results.
- "File a bug" checks that the result is a failure of the run before it makes the GitHub issue.
- When the sync finds a test again that was gone, testgem drops the "test is gone" proposal and compares the steps again. A dropped proposal can come again. (Before 2026-12-01 this rule was also about code drift updates; the sync makes those no more.)
- A rejected "make a shared step" proposal stays rejected while it has the same steps in the same places of the same cases. A proposal that waits for the same steps with other places is out of date, and the next sync replaces it. Two groups with the same first step have the same title and each keeps its own proposal.
- The state of the AI (ok, delayed, paused) is the settings row `ai_state`, apart from the row `ai` with the key. A result of a model call changes the state only when the key that the call used is still the stored key (`setAIState`).

## Decisions from 2026-11-30 (owner confirmed): build the design gaps

- The owner asked for all items of "Not built (compared with the design)" that are not in the agreed "leave out" list. The work is on the branch `feat/design-gaps`, one screen area for each commit. An item leaves the list above when it is built.
- testgem still sends no email. "Forgot password" stays out. A notification that needs email or chat is not built as a substitute.
- "Fill with AI" for data rows: build it. The AI gets the rows of that one case, without the secret values. This replaces the older rule "the AI never gets test data rows".
- "Send screenshots to the model": build the switch, off by default, screenshots only (no videos). When it is on, the AI gets the screenshots of a failed result for failure triage.
- "Two approvals for shared steps": leave it out. A change to a shared step goes live at once.
- Members for each project: build it. A project can be for "project members only", with a role for each member in that project. Admins always have access.
- Admin › General and Admin › Security have no content in the design. Build this: General has the name of the install (in the menu and the browser tab). Security has the shortest password that is allowed, how many days a sign-in lasts, "sign a member out on all devices", and a list of all API tokens with a delete.
- Language: English only. "Your settings" gets no language field, because a field with one choice does nothing.
- "Manual cases ready to automate": build the rating alone. The AI says which manual cases are easy to automate, with a reason. testgem writes no test code and opens no pull request.
- "AI picks cases for what changed": build it for runs that a person starts. The AI reads which files changed in the GitHub repository since the last run of that type, and proposes the cases with a reason for each. The person can change the list before the run starts. CI decides what CI runs, so this is not for CI runs.

## Decisions from 2026-12-01 (owner confirmed): the MCP server

- testgem is an MCP server, so that an outside AI tool (for example Claude Code) can analyze, find duplicates, improve and write cases. It reuses the API: each tool is one API route, with the same behavior. testgem has no duplicate finder of its own; the outside AI reads the cases and decides.
- Test work only: projects, groups, folders, cases, shared steps, data sets, run types, runs, the AI inbox, and the tasks of the AI of testgem. Not offered: admin work (members, the AI key, the GitHub token, security, the audit log, API tokens, members of a project, backup, delete of a project), sign-in, personal settings, files, and the Playwright report.
- Secret values are always hidden over MCP, also for a tester or a lead token (`hideSecrets`): the mask "•••" in place of a secret test data value, as for a viewer (also in the answer of a save: `writeShared`, `writeDataSet`), and "[secret]" for a secret value in the free text of the answer (`scrubJSON`). IDs, keys, dates, roles, states, commit hashes and links stay as they are (`plainField`), so that a value such as "2026" does not change the dates. A test data value is always free text, also in a column with a name such as "email" or "status" (`namedByUser`). A save with the mask keeps the real value.
- save_case, save_shared_step, save_data_set and update_folder (since 2026-12-02: the description and the preconditions) put the stored text back where a text came back unchanged with "[secret]" (`mcpUnscrub`; steps match by place, rows by row key). A changed or new text with "[secret]" is refused, and so is each other write that holds "[secret]" (also in an escaped form). Two values of a list (tags, options) that show the same text get their stored values in their order when all of them came back; when only some came back, the save is refused (`unscrubList`). The content of a shared step inside a case (`steps[].shared`) is removed from each input before the check, because the server ignores it (`dropSharedContent`).
- A mask "•••" with no stored value to keep is refused, for each member and for the MCP server (`keepSecrets`, `keepSharedSecrets`): a new row, a new parameter, a parameter with a new name, a new case, data set or shared step. Before, such a save emptied the value with no word. A shared step now keeps its secret default when the mask comes back. (Built with the MCP server; the owner has not reviewed this rule.)
- The AI tool can type a new secret value, but it never reads one.

## Decisions from 2026-12-02 (owner confirmed): design sync

- The design canvas and the app were compared screen by screen. The owner approved the changed screens ("yes build it").
- The word of a closed run is "Passed" (the pass rule is met) or "Failed" (it is not met), not "Rule met" (`RunStatus` in `run-bits.tsx`).
- The AI does not draft a bug report for each failure by itself. A person asks for a bug draft.
- "AI picks cases for what changed" does not add the failed cases of the last run.
- A change to a shared step makes no version of a case (as before). The History tab of each case that uses it shows the change as a line "Shared step · not a version", with the changed lines and a link to the history of the shared step (`GET …/cases/{n}/shared-changes`, `listCaseSharedChanges` in `overview.go`, MCP tool `list_case_shared_changes`). A version 2 or later of a shared step counts for a case when the case version that was current at that time used the shared step, and when its title, steps or parameters (defaults included) differ from the version before. A version with a new owner only does not count. The parameter changes show names and types only, never a default, because a default can be secret. The line of a shared step that was deleted or converted back to steps later stays, with `gone` (`SharedChange.gone`) and no link, because its page does not open. When the changes of shared steps do not load, the History tab says that the list can miss some, with "Try again". The buttons of the History tab have `type="button"`: the tab is inside the form of the case, and a submit saves the case.
- The folder heading (cases and shared steps) edits the name and the description in place, each on its own, with no "Save" or "Cancel" button (as Linear and Notion do). Enter or a click outside saves. Esc puts the saved text back. Shift+Enter makes a new line in the description. An empty name puts the old name back. "Saving…", then "Saved" for 2 seconds, shows after the text. A failed save shows a message and opens the field again with the text and a red border. The name and the description at rest use the same parts: a hover background that hugs the text, "Saving…" and "Saved" right after the text, and the pencil inside the background at its right end (for the description, on its first line; always on a touch screen). The background is never wider than the field. The description field keeps the room of the pencil on its right, so its lines wrap at the same words as at rest. An empty description is the muted link "Add a description" (no box, no pencil). The field takes the full width of the column, and its text is at the place of the text at rest, so a click does not move the page. A drag that selects text in the description does not open the field. The owner saw the design (version 69) and kept auto-save for the description, with no Save and Cancel buttons. The count of characters shows from 1,800. It counts as the server does (an emoji is one character), and a longer paste is cut at 2,000 (`cutText`). The count of cases or shared steps is at the end of the search row. Each save sends only its own field (`FolderUpdate`: no name or no description keeps the stored one), so a save of the description does not undo a new name that another member saved. Enter and Esc inside an input method (Chinese, Japanese, Korean) only pick or drop the word. Selected text in another part of the page does not stop the name or the description from opening.
- Shared steps have a list page (`SharedSteps.tsx`: a table with the ID, title, steps, used in, parameters and last change) and an editor page (`SharedStepEditor.tsx`, `/p/KEY/shared/n`), as the cases do. The editor shows the shared step, and "Edit" opens the fields. Its tabs are Steps, "Used in" (each case with its last run) and History (`?tab=history`). The arrows go through the shared steps of the same folder. As in the case editor, a newer version that another member saved does not replace the changes that the person types (`Loaded` in `SharedStepEditor.tsx`): an amber notice below the top bar offers "Load version N", and a save on top of it is refused. The case editor shows its notice in the same place (owner, 2026-12-02).

## Decisions from 2026-12-02 (owner confirmed): preconditions

- The owner approved the design (canvas version 82): "looks good. build it".
- A precondition is a state in one line ("The customer is signed in"). It can have setup steps: how a tester makes it true. A setup step is an action with an expected result, or a shared step, as a step of a case is.
- A folder of cases can have preconditions. Each case in the folder and in the folders inside it gets them.
- The own preconditions of a case and the ones from its folders look different. The ones from the folders are one closed line ("2 from the folders Checkout and Payment"). They never show as rows that look like steps.
- The setup steps open in a popup, not in a side panel.

- The folder heading (owner, 2026-12-02, canvas version 90): with no description and no precondition, "Add a description" and "Add a precondition" share one row. Both links are 13 px with a plus, smaller than the 14 px text that they add (`AddLink` in `Preconditions.tsx`; the shared steps folder uses it too). A click on "Add a description" opens the field in the place of the row, and "Add a precondition" goes to the next line. The heading of the list is "Preconditions" (14 px, semibold), not "Preconditions for each case". One hover background holds the whole line of a precondition: the text, the pencil, "N setup steps" and the icons (in the folder and in the case editor).

## Decisions made in the preconditions build (the owner has not reviewed these)

- Storage (`preconds.go`, migration `0028`): `case_version_preconds` and `case_version_setup_steps` for a case version, `folder_preconds` and `folder_setup_steps` for a folder. The migration makes one precondition of each line of the old text (a list mark at the start goes away), also in the copies of open runs and in the waiting AI proposals. The setup steps of a precondition are part of the case version: a change makes a version.
- Limits: 50 preconditions for a case or a folder, 500 characters for each. A precondition with setup steps and no text is refused. The limits are for new and changed preconditions only (`cleanPreconds` gets the stored list): a stored precondition of more than 500 characters, or a stored list of more than 50, still saves as it is, because the migration made them from the old text with no limit. A list can get shorter, but not longer. An empty line in the screen is a delete.
- The preconditions of a folder have no versions. The saves of one screen run one after the other, each on the newest list; a save finds its line by the text and setup steps that the person saw, not by its place, so a quick second delete does not hit another line (`placeOf` in `FolderPreconditions.tsx`). Each line saves on its own, as the name of the folder does (Enter or a click outside saves, Esc puts the old text back). A delete offers "Undo" in a message. The save sends the whole list with the count of changes that the screen read (`FolderUpdate.preconditions_rev`, `folders.preconds_rev`). When another member changed the list first, the save is refused (409). A tester, a lead or an admin changes them, as the name of the folder.
- Each change of the preconditions of a folder is kept (`folder_precond_changes`). Its summary and its lines match the lines by their text (`diffLines`), so a new first line is one added line. The History tab of each case in the folder or in a folder inside it shows it as a line "Folder · not a version", from the day the case was made (`GET …/cases/{n}/folder-changes`, `listCaseFolderChanges`, MCP tool `list_case_folder_changes`, 200 lines at most).
- A run copies the preconditions when it starts: the ones of the case first, then the ones of the folders (top folder first), each with the name of its folder, with the shared steps written out. A tester marks each one "met" or "not met" (`run_results.pre_marks`, one set of marks for each data row). No value in a save keeps the marks; `{}` removes them. A "not met" precondition shows a note and "Mark this case blocked" (or "Mark row N blocked"). The marks do not change the result by themselves.
- A shared step that a precondition of a folder uses cannot be deleted (409, with the names of the folders). "Used in" and the history of a case count the setup steps as a use. "Convert back to steps" writes the shared step out in the setup steps of the cases and of the folders too. In a folder, a `{name}` stays when each case in the folder (and in the folders inside it) has it as test data, and gets its default when no case has it; when only some cases have it, the convert is refused (409) with a case to fix (`folderWriteOutParams`). A secret `{name}` always stays.
- The model gets the preconditions of the folders of a case, with the ones of the case, in each AI task that reads a case (update, rating, acceptance check, "/" command, "Fill with AI"). A bug draft reads the copy of the run, so it gets them too, with the mark of each one that the tester marked "not met". A draft of new cases gets the preconditions of its folder with "do not repeat them". A draft of the AI has preconditions as texts, with no setup steps. "Update the case from the code" changes the own preconditions of a Gherkin case only (see the Background build below). In "Edit first", each line is one precondition, and a line that keeps its text keeps its setup steps.
- MCP: `update_folder` takes the preconditions. A folder description or a precondition that comes back unchanged with "[secret]" keeps its stored text (`mcpUnscrub`). Before, a folder description with "[secret]" was refused. A changed or new text with "[secret]" is still refused.
- The backup has the preconditions of each folder, and of each case version.

## Decisions made in the build (the owner has not reviewed these)

- Made in the build of the design sync of 2026-12-02. The approved design of the shared step page showed these, and the app does not build them. The design (version 66) was changed to match the app: no "Review N cases" AI block (testgem has no such check), "Delete" in the "More actions" menu in place of "archive" (a shared step has no archive), no drag handle to put the steps in another order, and the hint about `{name}` in place of "Type { to insert a parameter". The owner of a shared step shows as text; the editor has no field to change it.
- The "Used in" tab gives the result of each case in its newest run (`SharedUsage.last_run`: passed, failed, blocked, skipped, untested, or "" for no run). Over MCP it is a plain field (`plainFields`).
- The word "Passed" or "Failed" of a run has a tooltip: "The pass rule of the run is met" or "is not met".
- The path at the top of each page is a navigation with the name "Breadcrumb" (`PageBar`).

- The case list has bulk actions for the selected cases of one page: move to a folder, set the priority, set the owner, add a tag, remove a tag, archive. The design shows the checkboxes, but no actions. One request changes all the cases or none (`bulkCases` in `cases.go`, 200 cases at most). A change of priority, owner or tags makes a version of each case that it changes, with the member as the author. A viewer gets no checkboxes.
- A folder of the case list shows its own cases only (`folder=` of `listCases`, also for the MCP tool `list_cases`). The folders inside it show as rows above the cases, on the first page and with no search or filter. "All test cases" shows all cases. A search or a filter in a folder looks in that folder only; "No cases match" offers "Look in all folders" (it keeps the search and the filters). A folder row shows only its name; the tree on the left has the counts. The heading counts the folders inside and the cases of the whole folder, not of one page. A folder of a run type still takes the cases of the folders inside it (`scopeWhere` in `runs.go`), and the run type screen says so. (Owner decisions of 2026-12-01; before, a folder of the list also showed the cases of the folders inside it.)
- A folder (of cases or of shared steps) can have a description: plain text, 2000 characters at most (`folders.description`, `folderDescription` in `projects.go`). It shows below the name of the open folder: in the heading of the case list, and above the list of shared steps. A tester, a lead or an admin clicks the name or the description to change it in place (`FolderHeading.tsx`). See the decisions of 2026-12-02 for the edit rules. "New folder" in the folder menu asks for the name only; the menu has no "Rename". An update with no description keeps it; "" removes it. It is in the backup. The owner asked for the description and approved the plan on 2026-12-01, with this rule: the AI of testgem does not get it. The owner has not reviewed the limit of 2000 characters and the places on the screen.
- "2 of 24" and the previous and next links of a case are for the cases of its folder (or the cases with no folder), in the order of their numbers, without the archived cases.
- The Automation tab (it was the Code tab) shows the code of the one test of the case, as the last sync stored it (`code_text`), with a link to the file on GitHub on the branch of the project. See the decisions of 2026-12-02 (Background and the Automation tab) for its layout. testgem does not read the repository when a person opens the tab. A viewer gets "[secret]" in place of a secret test data value inside the code, the steps, the Background and the differences.
- The Results tab shows the case in its last 50 runs. The test data table shows the last result of each data row (the newest result that is not "to do").
- A parameter can get another name, another place and another type. A new name also changes `{name}` in the steps of the case, not in shared steps. A secret parameter that becomes a text or a list loses its values, on the screen and on the server (`dropRetypedSecrets` in `cases.go`). A value that is not an option of a new list type is removed.
- "Import CSV" adds the lines of a file as data rows, in the browser (`parseCSV` in `helpers.ts`). The first line holds the parameter names. A name that is new becomes a text parameter. Nothing is saved until the person saves the case.
- A data set is test data (parameters and rows) with a name, for one project (`datasets.go`, table `data_sets`). "Make reusable" makes a data set from the test data of a case. A case version that uses a data set stores only the link (`case_versions.data_set_id`); `loadContent` reads the parameters and rows from the data set as it is now. A change to a data set changes each case that uses it and makes no version of a case, as a shared step does. A data set has no versions. A run copies the rows when it starts. "Use own rows" gives the case a copy. A data set that a case uses cannot be deleted; a lead or an admin deletes one that no case uses. The secret rules of a case apply (mask for a viewer, `secretValues` for the texts for the model). The data sets have no page of their own: a person manages them from the test data of a case.
- A project has a list of environment names (project settings, a lead or an admin). "New run" offers them, with "Other" for a name that is not in the list. The runs list has a filter for the environment.
- "New run" can take a data set for this run only (`useDataSet` in `runs.go`). A case runs with the rows of the data set when the data set has each parameter of the case. A case with no parameters, or with a parameter that the data set does not have, keeps its own rows. The cases do not change. The run keeps the name of the data set.
- On the run page, the keys 1 to 9 give the step with that number the mark "passed", or take the mark away.
- "Export PDF" of a closed run opens the print window of the browser (the person chooses "Save as PDF"). testgem does not make the PDF file on the server. On paper the menu and the buttons are hidden, and a table shows each case with its result.
- The trend next to the report of a closed run is the pass rate of the last 14 closed runs with the same run type name, up to that run (`runTrend`). A run with no type is compared with the other runs with no type. One run is not a trend, so the chart needs two.
- Two saves of results in one run go one after the other (`scope` of the mutation in `hooks.ts`). Each answer holds the full run, so the answer of an older save must not come last. Each save starts from the newest result that the screen has when the save starts, not from the result at the click (`ResultSave`): it sends only what the click changes, and a mark of a step or a precondition toggles on the newest marks. So a quick second click (a mark just after "Passed") does not undo the first one.
- A star on a project is for one member (`project_stars`). "My projects" are the projects that the member made, where the member owns a case, where the member has a case in an open run, or where the member has a row in the members of the project (`project_members`). This list is not a permission: access comes from `loadProject`.
- The health word on a project card comes from the last closed run (`projectHealth` in `projects.go`): "Needs triage" when a failure has no cause label, then "Failing" when the pass rule is not met, else "Healthy". A project with no closed run has no health word. The card data (`ProjectCard`) is in the list of projects only.
- A lead or an admin drags a project card onto a group, or onto "No group". A group with no projects shows for them as a place to drop. The group field in the project settings does the same without a mouse.
- The list of projects sorts by name, by last closed run, or by number of cases. The sort is not saved.
- Shared steps have folders (one level in the screen), a search by title, and "Duplicate" (`shared_more.go`). A move to a folder is saved at once and is not a version. A copy stays in the folder of the original.
- "Compare" shows an old version of a shared step next to the current one. "Restore" adds a new version with the old content; each case that uses the shared step changes with it.
- "Convert back to steps" is for a lead or an admin. Each case that uses the shared step (archived cases too) gets the lines written out, as a new version by that member. Then the shared step is archived. All cases change or none. A parameter of the shared step that the case does not have gets its default in the text; a secret default never goes into the text, its `{name}` stays (`writeOut`).
- Admin › Audit log shows the activity log (table `activity`) in pages of 50, with filters for the member or the AI, the project and the text, and a CSV download with the same filters (10,000 entries at most; `csvSafe` stops a text from being read as a formula). The log also records: a new member, a change of role, name, password or on/off state of a member, a new or deleted API token, a new or deleted project, a closed or reopened run, and a change of the AI model, limit or rules. A password is never in the log. The entries of a project go away with the project; one entry "Deleted the project" stays.
- Members for each project (`access.go`, tables `project_members`, `projects.visibility`). A project is for all members of the install (the default) or for its members only. A member row gives a role in that one project: lead, tester or viewer. It replaces the role of the install in that project, up or down, in an open project too. An admin of the install is an admin in each project; "admin" is not a project role. A project that a member cannot open answers as a project that does not exist (404), also for an old key and for an API token.
- A member who is a lead in a project only (not a lead or admin of the install) can change its name, story label, environments, run types and members. The key, the repository, the group, the archive state and the delete are for a lead or an admin of the install: the repository decides what testgem reads with the GitHub token of the install.
- A member who changes the members of a project must stay a lead of it after the change (an admin is free of this rule). A member who can no longer open a project loses the cases of its open runs. A run cannot give a case to a member who cannot open the project. A person cannot make such a member the owner of a case (new case, save, bulk change; `checkNewOwner`). An owner that a case has already stays after the member loses the access, so the case can still be saved, restored and changed by the AI.
- On a page of a project the screens use the project role (`useMe` in `hooks.ts`; `useInstallRole` for the install). While the project loads, the role is "viewer".
- "Fill with AI" (`rows.go`, job kind `suggest_rows`, table `row_suggestions`) asks the AI for up to 5 new data rows for one case. The text for the model has the steps and the rows, with no place for a secret parameter (`rowsForModel`); the general scrub of secret values is a second protection. The answer is cleaned (`cleanSuggestedRows`): no value for a secret, for a name that is not a parameter, or for a list value that is not an option; no row that the case has. A suggestion is not a proposal of the AI inbox and changes nothing: a member adds the row in the case editor and saves the case. The button is off while the case has changes that are not saved, and it is not there for a case that uses a data set (the rows belong to all cases of the data set).
- Admin › AI has a "Guardrails" section. "Mask secrets before sending" shows as "Always on", with no switch. "Send screenshots to the model" is a switch, off on a new install (`aiConfig.SendScreenshots`). When it is on, the failure triage sends the pictures of the failed results that have no cause yet (`failureScreenshots` in `jobs.go`): PNG, JPEG, GIF and WebP only, 3.5 MB each at most, 2 for each failure and 8 for each run, and 18 MB for one request (`pickShots`: the provider takes 32 MB, and base64 adds a third). A file goes only when its bytes are a picture, with the type of the bytes: the type that the browser gave at the upload can be wrong. No video and no other file goes. The scrub of secret values cannot see inside a picture, and the text of the switch says so. `ai.Request.Images` holds the pictures; the Anthropic provider sends each as a base64 image block after a caption. The design also has "Two approvals for shared steps" in this section; the owner said to leave it out.
- An admin can download a backup of a project (`backup.go`, `GET /api/projects/{key}/backup`): one JSON file with the folders, each version of each case and shared step, the data sets, the run types, and the runs with their items and results. The values of secret parameters show as the mask, because a file on a disk is read by more people than the app is. The files of results are not in it, only their names and sizes. testgem has no restore from this file. The download is in the audit log. The link is in the danger zone of the project settings and in the delete dialog.
- The help (`web/src/pages/Help.tsx`, `/help`) is written from what the app does today, not from the help text of the design (that text has other AI providers, a key in an environment variable and personal keys, which testgem does not have). It has a search over the titles, in place of the "Ask testgem help" box of the design (the chat is left out). When a behavior changes, change its help page in the same change.
- Quarantine (`quarantine.go`): a lead or an admin puts a case in quarantine, or takes it out. The case still runs and shows its results, but it counts like a skipped case for the pass rule (`itemStatusRule` reads `run_items.quarantined`). A run item copies the state when the run starts. A change of the quarantine changes the items of open runs, and never a closed run. With "Put flaky cases in quarantine automatically" on (a project setting, off by default), testgem quarantines each flaky case when a run closes; this changes the next runs, not the run that just closed. Only a person takes a case out. The flaky rule itself stays fixed.
- "CI pipelines" on the Automation page are the runs that CI reported, grouped by run type name and branch (`pipelines`), with the state of the last run of each. testgem does not start a pipeline and has no list of pipelines to connect; "add a pipeline" is to set up the reporter in it.
- Admin › General and Admin › Security (`install.go`, the settings row `install`). General has the name of the install; it shows in the menu and in the browser tab. Security has the shortest password (8 to 64, default 10; for each new password, an old password keeps working), how many days a sign-in lasts (1 to 90, default 30; a shorter time also ends older sign-ins), "Sign out on all devices" for a member (the API tokens stay), and the API tokens of all members with a delete. `/api/session` gives the name and the password length to each visitor, also before the sign-in.
- "Your settings" has an appearance (as the device, light, dark) and a time zone, for one member (`users.theme`, `users.time_zone`; `/api/session` gives them as `prefs`). `usePrefs` in `hooks.ts` puts the class `dark` on the page and sets the time zone for the date helpers (`formatDate`, `formatDateTime`, `formatDay` in `helpers.ts`). Use these helpers for each date that a screen shows. An empty time zone is the time zone of the browser. The program holds the time zone names (`time/tzdata`).
- Colours: a screen uses the colour names of `web/src/index.css` (for example `bg-surface-soft`, `border-line-soft`, `text-purple`, `bg-code`), not a fixed colour such as `bg-[#FAFAF8]`. A fixed colour does not change in the dark appearance. The dark panel of the sign-in page is the one exception: it is dark in both.
- "Your settings" also says which model the install uses ("AI assistant"). `/api/ai/status` gives the model name to each member.
- The overview of a project shows a setup list until its 4 needed steps are done, or until a lead or an admin hides it (`projects.setup_hidden`). The steps are: the project, an AI key, the first accepted case, a Playwright report; optional: the GitHub repository, a second member. A step is done when testgem finds its result (`setupSteps` in `setup.go`); nobody ticks a step. The design has "Link a Jira project" and "Invite your team" by email; testgem has the repository and "add your team" in their place.
- "Open the sample project" (a lead or an admin of the install) makes the project "Sample project" with the key DEMO (DEMO2 and so on when the key is in use): 6 cases, a shared step, test data, two closed "Full" runs and one open "Smoke" run. `createSample` makes it through the API of testgem itself, as the member who asks, so the sample follows each rule of a real project. A second request gives the same project. It is a normal project; an admin deletes it.
- A run type says how it starts (`run_types.started_by`: a person, or CI on a schedule, on each pull request, or after a deploy) and can have a branch. testgem does not start CI. A Playwright report gets its run type by the name that it sends; a report with no name gets the run type of its branch, when exactly one run type that CI starts has that branch (`startCIRun`). With two such run types, the run has no type. A run type that a person starts has no branch.
- A run type with tags or folders can always include the cases with given tags (`run_types.always_tags`, `scopeWhere`). The design shows a fixed checkbox for the tag "smoke"; testgem takes any tags.
- "Edit first" for a proposal that updates a case: the accept takes the title, the preconditions and the steps that the person changed (`SuggestionEdit`, the optional body of `POST …/inbox/{id}/accept`). It is the same accept path (`decide`): the base version check, the tester rule and the undo stay. The test data and the data set of the new version come from the case as it is now, never from the browser. The version stays a version of the AI that a person accepted, and its summary says that a person changed the proposal. A case draft has "Edit first" as a link to the case, as before.
- The AI panel of the case editor (`AIPanel.tsx`) shows the proposals that wait for that case (`GET …/inbox?case=n`): the ones that change the case, and the "shared step" proposals that use its steps. A person decides them there through the same path as in the AI inbox (`decide`), with the same tester rule. The panel makes no model call of its own. The accept of a change to the case is off while the case has changes that are not saved. The panel is at the end of the page, below the tabs, so that it does not push the case down; a chip at the top ("N AI suggestions", `AIJump`) goes to it (owner, 2026-12-02, canvas version 92).
- The acceptance check (`criteria.go`, job kind `check_criteria`): on a linked issue of a case, a member asks the AI which step of the case covers each acceptance criterion of the issue. The check reads the issue from the repository of the link, also when the project has another repository now. A case can have the same issue number in two repositories, so "check" and "remove" take `?repo=owner/name` (`linkRepo`); the value only chooses a link that exists. The result is stored on the link (`case_issues.criteria`) with the hash of the issue text and the version of the case; it shows as old when the case has another version, or when the sync found another issue text after the check. testgem does not run the check by itself, so it costs a model call only when a member asks. A step number that the case does not have counts as "no step". The check informs only: it changes no case and is not a proposal of the AI inbox. For a criterion with no step, the screen offers the existing "Draft cases with AI" for that issue.
- The "/" command (`steps_ai.go`, job kind `write_steps`, table `step_suggestions`): a member says what new steps must do, and the AI writes them. "/" starts the command only as the first character of an empty action, because steps have "/" in their text (`{base_url}/login`); the button "Ask AI for steps" does the same. The AI gets the saved case and the names of its parameters, never a data row. The steps are a suggestion in the case editor, not a proposal of the AI inbox: the member adds them and saves the case. An answer with no steps shows as a failed AI task with a reason.
- The weekly summary (`summary.go`, job kind `week_summary`, `projects.week_summary`): 2 or 3 sentences about the last 7 days on the overview. The model gets counts and the names of runs and cases only (`weekFacts`): no steps, no test data, no notes, no error text. The worker asks for a new one every 7 days, only for a project with a closed run in that time (`QueueWeekSummaries`, called from `RunWorker` with the sync; `WorkAll` does not call it, so a test has no model call that it did not ask for). After a failed summary, the worker waits 24 hours before it asks again; "Write again" and "Try again" do not wait. The runs of the week are the runs that started or closed in the last 7 days (`runOfWeek`). A lead or an admin can ask for one at any time ("Write again").
- A part of a screen that can leave the page when its own request is done must use the promise of the mutation for its message (`mutateAsync().then(…)`), not the callbacks of `mutate`: the callbacks of a part that is gone do not run.
- "Ready to automate" (`rating.go`, job kind `rate_automation`): a lead or an admin asks the AI to rate the manual cases that have no rating for their current version, 40 cases for each model call and 400 for each request. Each case gets "ready" or "not ready" with one reason (`test_cases.automation_rating`). The model gets the titles and the steps, no data rows. A new version of a case has no rating. testgem does not rate by itself. The Automation page lists the ready cases, the overview counts them, and the case list has the filter "Ready to automate".
- "AI picks cases for what changed" (`picks.go`, job kind `pick_cases`, table `case_picks`): a run type can have the scope `ai`, only when a person starts its runs. In "New run" a member (not a viewer) asks the AI. The worker reads the newest commit of the branch of the run type, else of the branch in the "Test code" settings of the project, else of the default branch, and the files that changed since the commit of the last run of that type (`runs.commit_sha`; GitHub gives 300 files at most). The model gets the file names and, for each accepted case (the 400 with the lowest numbers, `maxPickCases`), the number, title, tags, folder and test file: no steps and no test data. The pick has a reason for each case; the cases with an "always" tag of the run type come with it, from all cases. The note of the pick says when the model did not get all cases. The commit to compare with comes only from a run that a person started from a pick, not from a run that CI reported with the name of the type. The first run of the type has no commit to compare with and takes all cases (with no limit), with no model call; the same when GitHub does not have the old commit any more (another repository, a changed history). No new commit gives the "always" cases only, with no model call. The person can take a case out or add one, then starts the run with the list and the pick (`RunCreate.PickID`, `usePick`). The run keeps the commit of the pick, and each item keeps its reason (`run_items.pick_reason`; "A person added this case to the run." for a case that the AI did not pick). A run of such a type with no list of cases is refused. A pick is not a proposal of the AI inbox. A request that fails shows its reason in "New run".
- "Change photo" (`photo.go`): a member sets the own photo in "Your settings", or removes it. It is a PNG, JPEG, GIF or WebP picture of 1 MB or less; the type comes from the bytes, not from the browser. The photo is in the database (`users.photo`), not in the data folder. Each signed-in member can get the photo of each member (`GET /api/users/{id}/photo`), as each member can read the list of members. `User.photo` is the address, with a part that changes for each new photo; `UserRef` has no photo, so `Avatar` finds it in the list of members by the ID. testgem does not crop or shrink the picture.
- The search box of the case list reads filters from the text (`parseCaseSearch` in `search.go`): `priority:high`, `automated:yes|no`, `status:manual|automated|draft|drifted|flaky` (also `is:`), `tag:smoke`, `owner:me`, `owner:none`, `owner:"part of a name"`. A word that is not a valid filter stays search text.

- A shared step belongs to one project. The design shows one shared step used by two projects.
- testgem sends no email. An admin sets each password by hand.
- A viewer gets a mask in place of secret test data values. The history never shows them.
- A save with no change makes no version.
- A run copies each case when it starts (steps with the shared steps written out). An open run does not change when the case changes.
- Run counts are per case, not per data row. The design counts data rows.
- A skipped case does not count for or against the pass rule. A case with no result counts as not passed.
- A Playwright test with the tag `@KEY-n:2` reports for data row 2 of the case. A test with `@KEY-n` reports for each row. The result of a row is the worst of its tests and browsers.
- Attachments are files in `data/attachments`, with a row in `run_attachments`. HTML and other types that a browser can run are refused.
- The reporter sends file paths from the top folder of the git repository. The sync finds a test in its file by the `@KEY-n` tag, then by the test title. The stored line number is not trusted.
- With no AI key, testgem adds no AI jobs. A change that the sync finds stays "not seen" (the old hash stays), so the first sync after a key is set finds it again.
- A CI run closes by itself when all shards reported. The reporter sends results only when the `CI` variable is set.
- An API token belongs to a member. There are no project tokens.
- Models: the default is `claude-sonnet-5-5`, failure triage uses `claude-haiku-5-5`. An admin can change both. These follow the design.
- The auto-accept rule follows what an accept does. A new case always uses the "case drafts" rule, also when it comes from a test with no case. "The test is gone" always waits for a person.
- "Accept and notify" accepts at once and keeps a notice in the AI inbox until someone marks it as seen. "Accept automatically" only logs.
- A flaky case: in its last 10 runs a Playwright test passed only after a retry, or the result changed between passed and failed 3 times or more.
- Before a text goes to the model, each known secret value of the project is replaced with "[secret]" (`scrub` in `jobs.go`). This covers free text: tester notes, error text, test code.
- An AI task that fails for a reason that is not the key shows in Admin › AI and in the AI inbox, with a "Try again" for admins.
- A proposal to change a case is for one version of the case. When the case gets a newer version first, testgem drops the proposal and asks the AI again.
- A failure with the label "Environment" does not count against the pass rule.
- A tester can decide case drafts and failure labels. A lead or an admin decides the other kinds.
- The AI gets test data rows in two places only, and never a secret value: a bug draft gets the values of one row, and "Fill with AI" gets the rows of its one case (owner decision of 2026-11-30).
- Model calls use the server-side refusal fallback of the Claude API (`fallbacks: "default"`).
- The story label is one GitHub label for each project. testgem drafts cases for open issues with that label that have no case.
- "Drifted" means: the code of the test does not follow the steps of the case, or testgem cannot find the test (owner decision of 2026-12-01). It is not "the code changed" any more.
- A second Playwright report with the same run key (a CI job that runs again) replaces the old result of the same test (same file, title and browser). The run is judged again. When the run was closed already, its AI summary and its waiting label proposals are dropped, and the AI looks at the new failures.
- A failure label and a linked issue belong to one failure. They go away when the result is not "failed" any more.
- A proposal that a person rejected does not come back at the next sync. "The test is gone" stays rejected until a newer Playwright result names the case.
- A test with no case is known by its file and its title, not by its line. It gets one draft, also after a reject.
- An undo of an AI update is refused when the case has a newer version. The person restores the old version by hand.
- A tester decides by what the accept does (a new case, a failure label), not by the kind of the proposal. The `type` field of a proposal says it.
- A viewer gets a mask for the secret default of a shared step parameter, in the shared step and in each case that uses it.
- One test can have tags for more than one data row of a case (`@KEY-n:1` and `@KEY-n:2`).

## Decisions from 2026-12-01 (owner confirmed): test code and steps

- Goal: track if the automated test follows the steps of its case in testgem. Later the owner may want a sync of code from testgem, or the other way; for now testgem only shows a difference.
- The project settings have "Test code": one branch (empty: the default branch), the Playwright folders, the Gherkin folders, and a compare switch for each kind (`projects.code_branch`, `playwright_dirs`, `gherkin_dirs`, `compare_playwright`, `compare_gherkin`). The owner asked for the name "Gherkin", not "Cypress": the folders hold `.feature` files for any runner. Plain-JavaScript Cypress tests are not read.
- A tag `@KEY-n` found in the code makes the case automated, also with no Playwright report.
- The compare uses step names, no AI. Playwright: each `test.step('…')` name against the action of the case step; the expected result is not compared. The steps are matched in their order (since 2026-12-02, see below). Gherkin: a Given or When line is an action; the Then lines after it, and the And or But lines after them, are the expected result of that one step, one line each.
- "Update the case from the code" asks the AI on demand. The proposal goes to the AI inbox. It replaces the proposal that the sync made by itself when the code changed.
- One test for each case. When the tag is in more than one test, the case shows a warning (`test_cases.code_warning`).
- When a test is gone, "the test is gone" waits for a person, as before.
- "AI picks cases for what changed" reads the branch of the settings too.
- The Automation tab always shows the linked test, also when the steps are the same.

## Decisions made in the test code build (the owner has not reviewed these)

- A test file is read again from GitHub only when its content hash changed (table `code_files`). One sync reads 2000 files of the folders at most, and no file over 1 MB. A list of files that GitHub cut (a very large repository), a branch that is not there, or no file at all found makes no "test is gone" proposal.
- The sync and a Playwright report choose the same test for a case: the test in the file that the case has now, else the first by file and line (`pickReported`). Tags for data rows only (`@KEY-n:1`, `@KEY-n:2`) give no warning.
- A tag on the `Feature:` line or a `Rule:` counts for each scenario under it. The lines of the `Background` of the feature, then the lines of the `Background` of its `Rule`, are the Background of each scenario (`test_cases.code_background`); they are not steps (since 2026-12-02). The `Background` of one Rule never counts for another Rule. Tables, doc strings and `Examples` (with their tags) are not steps. A Then with no step before it is a step with an empty action. A `test.step` inside a `test.step` is part of the outer step. The small reader of JavaScript skips strings, comments and regex literals.
- A tag on a `describe` or `test.describe` line links the case to the first test inside the group (as a Playwright report does), not to the whole group.
- These differences do not count in the compare: upper and lower case, spaces, the kind of quote, the punctuation at the end, and `<name>` or `${name}` in place of `{name}`. A shared step counts as its lines.
- A test that is not in the code is `gone` ("Drifted") at each sync, also when a person rejected "the test is gone". The rejected proposal only stops new proposals.
- `test_cases.code_compare` holds the result: '' (not compared yet), `off`, `no_steps`, `same`, `differs`, `gone`. `sync_state` is `drifted` for `differs` and `gone`. With the switch off, or with no step names, a case is not drifted and shows no mark of "same".
- The compare runs at each sync, and at once after a new version of the case (`insertVersion`), a new version of a shared step that it uses (`insertSharedVersion`), a change of a compare switch, a move of the case to another folder (`moveCaseTx`), a change of the preconditions of a folder above it (`recheckFolderTree`), and the delete of a folder above it. A change of the folders or the branch counts from the next sync.
- Both compare switches are on in a new project.
- The status word of a case is "Follows steps" (green) for an automated case whose code follows its steps, in the case list and the header of the case. "Drifted" stays the word for a case whose code differs or whose test is gone. With the compare off, or with no step names, the word stays "Automated". (`caseStatus` in `helpers.ts`; `Case.code_compare`, `CaseSummary.code_compare`.)
- With the compare off, the Automation tab shows the steps of the code with the flag "Not compared" and no differences. (The rule of 2026-12-01, the steps side by side with no marks, is replaced by the owner request of 2026-12-02.)
- The screens do not name Cypress: a Gherkin folder holds `.feature` files, whatever runs them (owner, 2026-12-01).
- A project with no test folders and no linked test makes no GitHub call for code at the sync.
- A waiting "Update from the code" proposal is asked again after each new version of the case (the rule of all update proposals). When the case follows its code at that time, the task ends with no model call.
- "Update the case from the code" (`POST …/cases/{n}/code-update`, job kind `drift_case`, MCP tool `update_case_from_code`) is for a tester, a lead or an admin. It is refused for a draft, for a manual case, for a case with no code or a gone test, for a case whose code follows it already, and while one waits. The AI gets the code (150 lines at most) and the step names, and must give one case step for each step name. The proposal uses the rule "Updates from the code" (the old "drift" rule) and the same accept and undo path. When the AI finds nothing to change, or the test went away while the task waited, the task fails with that reason. The model sees the lines of each shared step of the case, and that a shared step counts as its lines.
- A case with a code hash from before the migration counts as read before, so the first sync after the upgrade still says when its file is gone.
- The migration drops the waiting code drift proposals and the queued or failed `drift_case` tasks, and marks a case with a waiting "test is gone" as `gone`.
- The place of the test code is for a lead or an admin of the install, as the repository.

## Decisions from 2026-12-02 (owner confirmed): Background and the Automation tab

- The owner chose to compare the lines of a Gherkin `Background` with the preconditions of the case ("b"). A Playwright test has no Background, so its preconditions are not compared.
- The Automation tab shows only the steps of the test as the code has it (Gherkin: "Background", then "Scenario" with the words Given, When, Then, And in gray; Playwright: "Steps"), and one flag. "Follows the steps" is plain text. "Differs from the steps · N differences" is a button that opens a popup with the differences. The other flags ("Not compared", "No step names", "Test not found", "Not compared yet") are plain text, with one line that says why.
- The popup uses the compare table of the app, with only the rows that differ: "Preconditions" (precondition of the case, line of the Background) and "Steps" (step of the case, step of the code). The number of a row is its place in the full compare. "N other rows are the same." shows below. The owner approved the design (canvas version 87): "OK looks good for now. Let's build it".

## Decisions made in the Background build (the owner has not reviewed these)

- The lines of the Background match the preconditions of the case in any order: first the ones of its folders, then the own ones of the case (`casePres`, `comparePre`), as `preFromBackground` does. So an own precondition with the words of a folder precondition is the difference, and the update takes it out (code review fix, 2026-12-02; before, the own ones matched first). Each line matches one precondition. A line with no precondition, and a precondition with no line, are each one difference. A precondition of a folder shows "From the folder X" in the popup.
- The steps are matched in their order with the longest common run (`alignSteps`): a step that only one side has is one difference, and the steps after it still match. Two steps that differ at the same place between matched steps are one row. The state is "same" only when each row is the same.
- The API gives the differences only (`CaseCode.pre_diffs`, `step_diffs`, `same_rows`), the Background (`background`), and the steps of the code with their Gherkin lines (`steps[].lines`). Migration `0029` adds `test_cases.code_background`; the next sync fills it. Until that sync, each Gherkin case with a test (not a gone one, also with the compare off) has no kind and shows "Not compared yet" (the stored steps still hold the Background): a save does not compare it, and "Update the case from the code" is refused with "Sync the project".
- "Update the case from the code" is only in the popup now (with Close), not in the header of the tab. So it is not on the screen when the compare is off; the MCP tool still takes it. It is off while the case has changes that are not saved, with the text "Save the case first: the AI reads the saved case."
- The update takes the own preconditions of the case from the Background (`preFromBackground`): a line that is a precondition of a folder is skipped (the update never changes a folder); a line that matches an own precondition keeps it with its setup steps; another line becomes a new precondition with a capital first letter and a period at the end. When only the preconditions differ, testgem makes the proposal with no model call. The model is told that the preconditions are not its work. A precondition of a folder that the Background does not have is a difference that the update cannot fix: when it is the only difference, the request is refused at once with a message that names it (change the folder or the Background), and a task that waits ends with the same reason. When the steps change too, the proposal says that the case still differs after the accept.
- The code is closed by default ("Show the code · N lines"). It is open when the test has no steps to show.

## Domain rules taken from the design

These rules affect the data model across many screens.

- **IDs:** each project has a short key (2 to 6 characters, unique). Cases are `KEY-n`, shared steps are `KEY-Sn`, the Playwright tag is `@KEY-n`. When a key changes, the old IDs must keep working.
- **Versions:** each save of a case or shared step makes a new version. A restore adds a new version. A result stays attached to the case version it ran on.
- **Data rows:** a case can have parameters (text, list, secret) and rows. The case runs one time per row. The result of the case is its worst row (fail, then blocked, then skip, then pass). Secret values are never sent to the AI model.
- **Shared steps:** a change to a shared step changes every case that uses it. Open runs keep the old version until they close.
- **Run types:** each project defines run types (for example Nightly, Smoke, Regression). A run type sets which cases run and the pass rule. A run keeps the pass rule that was in effect when it was judged.
- **Case fields:** automated or manual, AI draft or accepted, and in sync or drifted are separate fields. The design shows them in one "Status" column, but they can overlap.
- **One name per concept:** failure labels are "Product bug", "Test issue", "Environment". The design uses "Test issue" and "Test problem" for the same label; use "Test issue".
