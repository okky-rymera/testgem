# Plan: the map of test cases to code

Status: the backend is built (2026-12-10, changed on 2026-12-11). The screens wait for the OK of the design.

## 1. Goal

Show which product code each test case covers, and which code no case covers (the case gap).

- testgem keeps the map, keeps it up to date with the repository, and shows it.
- testgem does not decide which code belongs to which case. Local tools decide and send the map through the API or MCP.
- The map is not in the product repository. No new files go into that repository.

### Owner decisions (2026-12-10)

- This work is the mapping system in testgem only. The local tools come later, in a testgem plugin of the Claude plugin marketplace:
  - coverage scripts, one for each project type: they run the tests, record the code that each test runs, and send "case → code"
  - a skill that maps code to cases with AI when no script exists for the project type
- testgem's own AI (the Anthropic key of the install) does no mapping. Local skills or agents do it, with the user's own Claude login.
- The map goes directly into testgem, not through the AI inbox.
- A piece of code (a function, or the code outside functions) is known by its content hash. A sync marks the changed files. The tool then finds the changed functions by their hashes.

### Owner decisions (2026-12-11)

- testgem keeps one map: code → case. The link case → automation is the `@KEY-TCn` tag that exists already.
- How the tool finds the links (AI that reads the code, a script that runs the tests, or both) is the business of the tool. testgem does not know it. So there are no map kinds ("ai", "measured"), and a save names cases, not tests.
- The share of code with a case shows on the Overview, not on a page of its own. The case gap shows on the Overview too.
- Cost, named to the owner: testgem cannot warn "the AI gave this code to the case, but its test does not run it". A tool that wants that check does it itself.

### Research behind this plan

- Teamscale stores the coverage of each test in its own database. Outside profilers make it and upload it. Its format names lines as range text, for example `"20-24,26"`.
- Teamscale counts a method as covered until the next change of that method.
- automation-tracker keeps a content hash of each function, without comments and white space (`server/code-fingerprint.ts`). After a sync, only the code that changed goes back to the AI.

## 2. Words

- **Unit:** one piece of code: a function, or the code outside all functions of a file.
- **Hash:** the content hash of a unit, from the tool. testgem does not make it and does not read its content. It only compares it.
- **File hash:** the git blob hash of a file. The sync reads it from GitHub.

## 3. What testgem keeps

New tables, in `migrations/postgres` and `migrations/sqlite` with the same number (0034).

**`code_map_uploads`**: one row for each upload or check.

- project, commit, tool name (free text), member, time, kind (save or check), counts.
- For the activity log and the screens ("map of commit 4f2a1c, 2 days ago").

**`code_map_files`**: each file of the map.

- project, path, file hash, commit of the last save or check.
- state:
  - `current`: the file hash is the same as on the branch.
  - `changed`: the sync found a new file hash. The units wait for a check by the tool.
  - `gone`: the file is not on the branch now.

**`code_units`**: each unit.

- file, hash, symbol (optional, for example `WWP_Lead_Capture::save`), lines at the commit (range text, for display and for the GitHub link), commit.
- decision: empty, `library` (start-up, helpers, glue) or `unused` (nothing calls it). A unit with a decision has no cases.
- note (optional): one sentence about what the code does. The gap list shows it, so a person knows which case to write.
- state: `current`, or `changed` (a check of its file did not find its hash).
- Unique: file, hash. A file cannot have two units with the same hash; testgem refuses such an upload.

**`code_unit_cases`**: the links of a unit to its cases.

- unit, case, and the case version when the tool saved the link. A new version of the case marks the link "case changed after the map".

A unit with no case is feature code with no case. This is the case gap. So a tool sends each unit of a file, also the units with no case. Then the share of lines with a case needs no other count of lines.

Other rules:

- A link names the case only. A data row part of a tag (`@KEY-TC12-2`) is accepted and dropped. Since 2026-12-18 the old forms of a tag (`@KEY-12`, `@KEY-TC12:2`) are refused, as in test code.
- Draft cases and archived cases get no links. The links of a case that is archived later stay, and the screens do not count them.

## 4. Save: the tool sends units and their cases

`POST /api/projects/{key}/code-map`

```json
{
  "commit": "4f2a1c…",
  "tool": "php-coverage 1.0",
  "replace": "files",
  "files": [
    { "path": "includes/class-wwp-lead-capture.php", "sha": "9c1e…" }
  ],
  "units": [
    { "file": 0, "hash": "a81f…", "symbol": "WWP_Lead_Capture::save", "range": "120-148", "cases": ["WWP-TC12"] },
    { "file": 0, "hash": "03bd…", "symbol": "WWP_Lead_Capture::__construct", "range": "20-35", "decision": "library" },
    { "file": 0, "hash": "77c2…", "range": "150-170", "cases": ["WWP-TC12", "WWP-TC14"] },
    { "file": 0, "hash": "e410…", "symbol": "WWP_Lead_Capture::export", "range": "180-210", "note": "exports the leads as CSV" }
  ]
}
```

- `cases` takes case IDs or tags. Old IDs and any letter case work (`case-ids.md`).
- `replace`:
  - `list`: the full list of the files, with no units. testgem removes the files that are not in the list, keeps the units of the files that stay, and adds the new files as "not mapped yet". A file with units and a new `sha` becomes `changed`. A tool sends this first.
  - `files`: all units of the files in the upload.
  - `cases`: new links for some cases only (for example after a run of some of the tests). testgem removes the old links of those cases (named in `ran` or in the units), then adds the new ones. The links of other cases stay. The `sha` of each file must be the stored one; else testgem asks for a check of the file first.
  - `parts`: some units of the files only (added 2026-12-11, after a check). Each unit of the upload is added, or replaces the stored unit with its hash, with its cases, decision and note. The units in `remove` (`{ "file": 0, "hash": "…" }`) go with their links. The other units of the file stay. The `sha` of each file must be the stored one, as for `cases`. The file must have units in the map already: a few units of a new file would hide its other units from the case gap, so a new file needs a `files` upload. A `cases` or `parts` upload to a `gone` file is refused, because its units do not count. A hash in `remove` that the map does not have is skipped, so the same upload can be sent again; the answer counts the units that went (`removed`).
- testgem refuses the whole upload, and names each problem, when:
  - a case ID is not of this project, or the case does not exist
  - a range is not valid
  - a unit has both cases and a decision
  - a file has two units with the same hash
- testgem does not refuse, and says so in the answer: a case that is an AI draft or archived (`skipped`: the case gets no link).
- The saved files become `current`.
- Role: tester or higher, the same guard as the Playwright report (`write`, `server.go:163`).
- Size: the JSON limit is 4 MB (`server.go:343`, `token_guard.go:133`). A tool splits a large map into a `list` upload with no units, then `files` uploads.

## 5. Check: the tool tells testgem the hashes of a changed file

The tool splits a changed file into units again and sends their hashes. No AI is needed for this step, and no test runs.

`POST /api/projects/{key}/code-map/check`

```json
{
  "commit": "9b07e2…",
  "files": [
    {
      "path": "includes/class-wwp-lead-capture.php",
      "sha": "d3a0…",
      "units": [
        { "hash": "a81f…", "symbol": "WWP_Lead_Capture::save", "range": "131-159" },
        { "hash": "5c9e…", "symbol": "WWP_Lead_Capture::export", "range": "191-230" }
      ]
    }
  ]
}
```

For each stored unit of the file:

- Its hash is in the list: the unit did not change. It keeps its cases, gets the new lines and commit, and stays `current`.
- Its hash is not in the list: the unit changed or is gone. It becomes `changed`.

A hash of the list that is not stored for this path, but is stored for a `gone` file, is a moved unit. testgem moves it to the new path with its cases. It does not move a unit when two gone units have that hash, or when the file of the unit is in the same check.

The file becomes `current`. The answer lists:

- the new hashes: the units that need a decision (a save)
- the `changed` units, with their old symbol and cases, as a hint for the tool

Then the tool sends a `parts` save: the new units with their cases, and the hashes of the changed units in `remove`. So a change of one function in a file of 60 functions sends 1 unit, not 60, and the tool does not need the links of the 59 others.

The plugin must make the hash in one way for all its tools. testgem does not check how the hash is made.

## 6. The sync

At each sync (each 15 minutes, and "Sync now"):

1. testgem already reads the file list of the branch, with the file hash of each file (`code_sync.go:203`). This costs no new GitHub call.
2. For each mapped file:
   - the same file hash: no change
   - a new file hash: the file becomes `changed`
   - not in the list: the file becomes `gone`
   - a file with no unit takes the new hash and stays `current`: it has nothing to check. A gone file with no unit needs no work, and does not count as gone.

Two changes to the sync:

- Today the code sync stops before it calls GitHub when the project has no test folders and no linked automated case (`code_sync.go:183-194`). It must also run when the project has a map. Else a project with only manual cases is never checked.
- testgem reads the file list before the write transaction (the SQLite rule in `CLAUDE.md`).

When GitHub gives only part of the file list (a very large repository), testgem changes no state and shows a message. Without a GitHub connection, the map stays as the tools sent it.

## 7. What counts

| State | A unit with a case |
|---|---|
| `current`, file `current` | counts |
| file `changed`, not checked yet | counts, marked "file changed" |
| unit `changed` (after a check) | counts, marked "check again" |
| file `gone` | does not count |

Units with the decision `library` or `unused` do not count.

## 8. Read routes and MCP

- `GET /api/projects/{key}/code-map`: totals, the case gap, the cases with no code, the counts of the work (for the Overview).
- `GET /api/projects/{key}/cases/{n}/code-map`: the units of one case.
- `GET /api/projects/{key}/code-map/work`: the work for a tool:
  - files `changed` (they need a check)
  - new hashes and `changed` units (they need a save)
  - files "not mapped yet"
  - cases changed after the map (a case counts one time, for all its links)
- MCP tools: `save_code_map`, `check_code_map`, `get_code_map`, `get_case_code_map`, `get_code_map_work`. `TestMCPCoversEachRoute` checks that each route has a tool.
- Token rules: each route has a tool, so it needs no entry in `tokenRules` (`token_guard.go:59`). The routes read JSON with `readJSON`, so they need no `lateBody` check and no `bigTransfer`.
- The shapes in `types.go`, then `make types`.

## 9. Screens

Design first (owner rule of 2026-12-02): these go on the design canvas first, and the code waits for the OK.

**The case: a new tab "Code"**, next to "Automation".

- The units of the case, by file: path, symbol, lines, size, state.
- Each line range links to GitHub at the commit of the unit, for example `…/blob/4f2a1c/path#L120-L148`. testgem stores no code text.
- An empty state that says how a map is made, with a link to the help page.

**The Overview of the project** (owner, 2026-12-11: no page of its own):

- The bar "Code with a case" in the Test cases card: the share of lines with a case. Library and unused units do not count.
- One line in "Needs attention" when the map needs an update: files changed on GitHub, units to check again, cases changed after the map, files not on the branch any more. Files not mapped yet are not in it. It links to the help page.
- The part "Case gap": the 10 largest units with no case, with their notes, and "Show all" (up to 200) in place.
- "Cases with no code", opened in place. Such a case can be too vague, or its code is not mapped yet.
- The last save, with its commit and time.

**Help:** a new help page "Code map": what it shows, the states, how a tool sends a map, the two request shapes.

## 10. Tests

- API tests (`internal/server`, real database, SQLite and PostgreSQL):
  - a save of each replace mode (`parts`: `TestCodeMapPartsSave`)
  - each refused save, with its message
  - a new case version marks the AI link
  - a check: the same hash keeps the cases and takes the new lines; a missing hash makes the unit `changed`; a hash of a `gone` file moves the unit
  - the counts of section 7 in the project route
  - the role guard, and a non-member gets 404 (`TestClosedProjectHidesEachRoute`)
- Sync tests, with the GitHub stand-in: the same file hash, a new file hash, a removed file, a cut file list, a project with only a map and no test folders.
- Unit tests (`unit_test.go`): the range text (read, write, count of lines).
- Browser test (`e2e/`): send a map through the API, then open the case tab and the Overview.
- Each new test fails once with its rule broken, then passes.

## 11. Order of work

1. The owner gives the OK for this plan.
2. Migration 0034, the save and check routes, their MCP tools, the API tests.
3. The sync step, and its tests.
4. The read routes and the work route, and their tests.
5. The design canvas: the "Code" tab and the code map on the Overview. Wait for the OK.
6. The screens as the approved design, the help page, the browser test.
7. `docs/decisions/code-map.md`, a line in `CLAUDE.md`, `make test`, `make lint`, `make e2e`.

Steps 2 to 4 do not depend on the design, so they can go on while the owner reviews step 5.

## 12. Left out

- The map is not in the backup of a project (`backup.go`): the backup holds the content that people wrote, and a new run of the map tool makes the map again.

- The plugin: the coverage scripts and the skill. They come later and use the routes of this plan.
- The way the hash is made. The plugin defines it. testgem only compares it.
- Changes to the map by hand in the screens. A new run of the tool replaces the map.
- A list of the code that changed since a date and that no test ran (the Teamscale "test gap" view). It needs the history of each unit.
