# Decisions: the code map

The code map links parts of the product code to the cases that cover them. The plan is in `docs/case-code-map-plan.md`.

## Owner decisions (2026-12-10 and 2026-12-11)

- The link between a test and its case stays the `@KEY-TCn` tag. The code map adds the link from code to case.
- A tool outside testgem makes the map: local skills or scripts now, later a "testgem" plugin of the Claude plugin marketplace. It sends the map through the API or the MCP tools, with an API token. testgem does not use its own AI key for the map.
- The mapping files are not in the product repository. testgem stores the map.
- No line numbers are moved. The sync marks the files that changed (git blob hash). A part of the code is found again by a hash of its content, which the tool makes.
- "For now, let's just work on the mapping system": the testgem side only. The tool is not built.
- 2026-12-11: no new page. The share of the code with a case is on the Overview. testgem does not track the code that a test runs. It keeps one map: code to case. How the tool finds the links is its own choice, and testgem does not need to know it. ("Feature" in the words of the owner is a case.)
- The owner approved the design (canvas version 175, artboards `Overview`, `CodeMapStates`, `CodeTabStates`): "approved".

## Decisions made in the build (the owner has not reviewed these)

- One map for each project. A part of the code is (file, hash). The hash is opaque: testgem only compares it.
- Tables (migration 0034): `code_map_files` (path, blob sha, commit, state current, changed or gone), `code_units` (hash, symbol, range, size, decision `library` or `unused`, note, state), `code_unit_cases` (the case and the case version when the tool saved the link), `code_map_uploads` (a log of each save and check).
- A save has 4 kinds (`replace`):
  - `list`: the list of all files, with no parts. A file not in the list goes. The parts of a file that stays are kept.
  - `files`: the parts of the listed files replace their old parts.
  - `cases`: the links of the named cases (in the parts and in `ran`) are replaced. The stored blob sha of each file must match, else 422 "Send a check of the file first".
  - `parts` (see the section below): only the sent parts and the parts in `remove` change.
- A check (`POST …/code-map/check`) gives the hashes of a changed file now. A part with the same hash keeps its cases and takes the new range. A part with no hash now is "changed". A hash of a part of a gone file moves that part to the checked file. Then the file is current.
- What counts: each part with a case is covered. A changed part, and a part of a file that changed on GitHub, still count with their cases until the tool sends a new map. A part of a gone file does not count. A library or unused part does not count.
- A newer version of a case than the version of its link marks the link "Case changed".
- The sync marks the files from the file tree that it already reads. A truncated tree gives a message and changes no state. A project with a map and no test folders is synced too.
- The JSON field of the lines is `range`, not `lines`: `lines` is a plain field of the test code (`CodeStep.Lines`) for the scrub of secret values.
- The code map is not in the backup of a project.
- Overview: the bar "Code with a case" is a card below the tiles (the built Overview has tiles, not the "Test cases" card of the design). It loads apart from the Overview. "Case gap" lists the 10 largest parts with no case, and "Show all" up to 200. "Cases with no code" lists accepted cases that no part points to.
- "Needs attention" has the line "The code map needs an update" (files changed on GitHub, parts to check again, cases changed after the map, files not on the branch any more). It links to the help page. Files that are not mapped yet are not in it: a tool that maps only a part of the code on purpose would have the line all the time.
- The tab "Code" of a case (after "Automation") lists its parts by file. The notice says how many parts the case changed after, with no version numbers, because the parts of one case can be linked at different old versions. The design was changed to match (canvas version 177).

## Fixes of the code review of 2026-12-11 (the owner asked for all of them: "fix all")

- The sync gives a file with no part the new hash, and keeps it "current": it has nothing to check. Before, it was "changed", and "The code map needs an update" showed with no work to do.
- A gone file counts as gone only when it has parts: in the count, the work list, the sync message and "Needs attention". So a file whose parts all moved, or a listed file that was never mapped, needs no work. The row stays until the next "list" save.
- A check moves a part of a gone file only when one gone part has that hash. A file of the same check is not gone any more, so its parts never move to another file of the check.
- The sync writes the state of a file only when its stored hash is still the one that the sync read. So a check between the read and the write is not undone.
- The parts are in the order of their first line (sorted in Go). The database sorted the range as text.
- A "cases" save refuses links to a part with the decision "library" or "unused".
- An error of the code map check does not stop the sync of the test code: it goes to the log, and the sync shows "testgem could not check the files of the code map".
- A refused save names the field "map". Each problem in the message starts with its own field.
- Not changed: the review said that a case can be deleted during a save. A case is only archived; cases are deleted only with their project.
- Tests: `TestCodeMapReviewFixes`. It uses a hook of the sync (`SetAfterCodeMapRead` in `export_test.go`) to check a file between the read and the write, and to make the check fail.

## The "parts" save (2026-12-11, the owner said "yes")

- The problem: after a check, the tool had to save the new and changed parts of a file. A `files` save deletes all parts of the file first, so the tool had to send all of them again, with links that no route gives back. A `cases` save removes the links of a case in all files.
- The owner chose a fourth kind of save over a route that reads the parts of one file: that route still makes the tool send each part of the file for each small change.
- `replace: "parts"`: each sent part is added, or replaces the stored part with its hash (its cases, decision and note are the ones of the save; testgem deletes the old part and adds the new one). The parts in `remove` (`file`, `hash`) go with their links. The other parts of the file stay with their cases and lines.
- The stored blob sha of each file must match, as for `cases`, because the lines of the other parts are for that version.
- A hash in `remove` that the map does not have is skipped (safe to send the same save again). The answer has `removed`, the count of parts that went, so a tool can see a wrong hash.
- Refused: `remove` with another kind of save, a part in `units` and in `remove`, a `parts` save with no part and no `remove`.
- `replace_mode` of `code_map_uploads` is free text, so "parts" needs no change there.
- Tests: `TestCodeMapPartsSave`.

### Fixes of the code review of the "parts" save (2026-12-11, the owner said "fix all")

- A "parts" save refuses a file with no parts in the map (a new file, or a file of a list that is not mapped yet): "Send all its units with replace "files"". Some of the parts of such a file would take it out of "not mapped yet", and its other parts would never show in the case gap.
- A "parts" or "cases" save refuses a file that is gone from the branch: its parts do not count, so the save would report links that no screen shows. A check of the file, when it is back, makes it current again.
- The checks of a large save use lookup tables, not a search in a list for each entry. A 4 MB save holds the code map lock (and, on SQLite, the one write connection) for a short time only.
- The log of saves keeps the count of removed parts: the column `code_map_uploads.removed` (migration 0035, both databases). No screen reads the counts of the log yet; the review said that one did, which is not the case.
