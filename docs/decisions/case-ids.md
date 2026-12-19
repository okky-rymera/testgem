# Decisions: case ids

Decisions about case IDs (KEY-TCn), tags and the key suggestion. Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-07 (owner confirmed): case IDs with TC, key suggestion

- A case ID is `KEY-TCn` (`WWP-TC123`), and its tag is `@KEY-TCn`. "TC" (test case) tells a case apart from an issue key of the same look (`WWP-123` in Jira). The owner chose `TC` over `C` and `T`. Shared steps stay `KEY-Sn`, runs stay `RUN-n`.
- testgem reads tags in any letter case (`@wwp-tc123`), and the old form `@KEY-n` still works, for the key and each old key (the owner removed the old form on 2026-12-18, see "Row IDs"). It always writes the new form in upper case. A tag that does not match loses its results with no word, so a loose match is safer.
- The New project dialog shows no example IDs (the owner removed the box).
- The key suggestion (`keyCandidates`): a name of two words or more gives the first letter of each word, 6 at most ("WooCommerce Wholesale Prices" gives `WWP`). A name of one word gives its first letter and the next consonants ("Checkout" gives `CHK`), because one letter is not a valid key. A key in use gets a number (`WWP2` to `WWP9`). The owner approved the design (canvas version 114).

## Decisions made in the TC build (the owner has not reviewed these)

- One helper builds the ID: `caseKey` and `caseTag` in `internal/server/case_id.go`, `caseId` in `web/src/lib/helpers.ts`. Use them for each case ID that a screen, a message, an AI prompt or a log line shows. (`caseID` is a common name of a local variable in the server, so the helper is `caseKey`.)
- The tag readers (before 2026-12-18; now `findCaseTags` in `case_id.go` for the server and the code scan): `caseTagRe` (`playwright.go`), `codeTagRe` (`code_sync.go`), `hasTag` (`sync.go`, ASCII compare with no letter case), `casesOf` in the reporter. `caseTags` gives the new and the old form for the key and each old key.
- A tag is not a tag when a letter, a digit or "_" comes just before the "@" (code review fix, 2026-12-07): with any letter case, the email `qa@chk-3.test` in a test title or in test code would link a case. All four readers follow this rule.
- The receipt of a Playwright report names the key and the old keys of the project (`PlaywrightReceipt.keys`). The reporter matches the tags of the files of failed tests against them, so the files still go up after a key change, when the reporter setting or the tags still have the old key. An older testgem with no `keys` gives the key of the setting only.
- The search of the case list takes `KEY-TCn`, `TCn`, `n`, the tag `@KEY-TCn` and the old `KEY-n`, in any letter case, for the key and each old key of the project. The search lists of "New run" and of "Used in" also match the old form.
- The key suggestion takes the accents off the letters and drops apostrophes ("Bob's Shop" gives `BS`, "Résumé Builder" gives `RB`). A word with no letter A to Z or digit after that (for example "日本") is skipped.
- Stored texts from before the change (version summaries such as "Copied from CHK-12", the audit log) keep the old form.
- The ID column of the case list is 136 px (it was 88, then 112; the copy button sits at its right end), so an ID of a 6-character key and a 3-digit number stays on one line. Each ID has `whitespace-nowrap`.

## Copy an ID (2026-12-16, the owner has not reviewed these)

- A click on an ID copies the plain ID (`CHK-TC12`, `CHK-F3`), the pattern of GitHub (copy a SHA), Linear and Jira. No second control for the tag: the tag is the ID with `@`, and the Code tab shows it.
- `components/CopyId.tsx`: `CopyId` is the ID as a button (case editor ID row, folder heading, shared step and run head): gray text with no fill at rest, a fill and the copy icon on hover and keyboard focus, so a row of IDs and pills is quieter (task of 2026-12-18). Its padding holds the fill, so the text does not move on hover; the place that puts it at the start of a line lines the text up with the title by a negative margin (`FolderPath` with no folders, the run page), and after the last chevron of `FolderPath` its text is as far from the chevron as a folder name. The ID of a case or shared step that is not saved yet is the same text with no button; `CopyIdButton` is a small copy icon next to an ID (run page head, preview run head, case list rows, search page case rows). Both have the label "Copy ID CHK-TC12" and the tooltip "Copy ID". `copyText` in `helpers.ts` puts the text on the clipboard.
- After a copy the icon is a green check for 1.5 s and a toast says "Copied CHK-TC12". When the browser has no clipboard (not HTTPS or localhost) or refuses, a red toast says "Cannot copy CHK-TC12. The browser blocked the clipboard. Select the ID in this message and copy it." (normal duration).
- An ID that is a link stays a link. The copy button is a sibling of the link, never inside it. In the case list it sits over the right end of the ID cell and shows on row hover or focus; in the search page it is after the ID, above the stretched link area (`relative z-10`).
- The preview run shows the ID as the run page does (text and a copy icon), not as a chip, so it looks like a run. A new case shows "New case" with no copy control.
- No copy in the quick search (its rows are combobox options), the case list of a run (each row is a button), the run report, Runs › add cases, Automation, Code map, Definitions "used in" and the shared step usage: there the ID is a label inside another control.

## Row IDs (2026-12-18, owner confirmed)

- Each data row has a permanent number, and its ID is `KEY-TCn-m` (`WWP-TC174-3`). The tag of one row is `@KEY-TCn-m`. The owner chose a dash and a number with no letter: "R1" reads as "row 1" and looks wrong after the row moves, and "D" was not needed.
- The owner removed the old forms `@KEY-n` (no TC) and `@KEY-TCn:2` (the place of a row). testgem, the code scan, the code map and the reporter do not read them. The owner fixes the tags of the WWP project. An ID with no `@` (`CHK-12`) still finds the case in the search and in links.
- When one test has the tag of the case and a row tag of the same case, the row tag wins. Reason: a Gherkin outline gives its tag to each example, and a Playwright group gives its tag to each test.
- A row tag for a number that the case does not have gives no result on any row. A guess could put a result on the wrong row.

## Decisions made in the row ID build (the owner has not reviewed these)

- The number: a new row gets the largest number that the case ever had + 1, so a deleted number never comes back. A row keeps its number in each version (`case_version_rows.number`, by `row_key`). A number that a client sends is kept when no other row of the case had it; else the row gets a new one. A row from the AI, a CSV import or a new row of the screen comes with 0.
- The exception: "Use own rows" on a case whose version before used a data set keeps the numbers of the data set, also a number that an own row of an older version had. The tests tag the rows of the data set at that time. So a case that goes from own rows to a data set and back can give one ID to two rows over time (the old own row and the data set row).
- The rows of a shared data set take their numbers from the data set (`number` in its JSON rows, `data_sets.row_seq` keeps the largest one). "Use own rows", "Make reusable", duplicate and restore keep the numbers.
- Migration 0040: the rows of the current version get their place + 1. Rows found only in older versions get the next numbers, in the order they first came. `run_results.row_number` keeps the number of the row that each result is for, so an old result keeps its row ID after a move.
- A test whose tags link nothing gets a reason (`run_unlinked.reason`): "Old tag form @WWP-TC174:2. Write @WWP-TC174-5, the ID of the row at place 2 now." (the old form named a place, so the reason names the row at that place in the case now, or says that the case has no row there; the code map knows no rows and points to the column "ID"), or "The tag @WWP-TC174-9 names a data row that WWP-TC174 does not have." The Automation page shows it under the test, and the AI drafts no case for such a test (it has a tag, only a wrong one). The code scan puts the same text in the warning of the case; the Automation tab of the case shows it also when no test is linked.
- The receipt of a report has the key `"128-2"` for a row result. The reporter sends the files of a failed row test to that row only (before, a test with both tags sent them to row 1). Its last line in CI says "N tests link no case, see why in <the Automation page>", because a tag can be there and still link nothing. Reporter version 0.3.0.
- Screens: the first column of the test data table is "ID", in place of the place number "#" (owner, 2026-12-18). It shows the row ID as `CopyId` with no "Copy ID" tooltip (in the table the tooltip covers the ID of the row above; the copy icon on hover stays), or a gray "New" for a row that is not saved. Where the rows have no ID (a case that is not saved yet, the data set editor), the column stays "#" with the place. The labels of the controls ("Row 2 card", "Move row 2", "Delete row 2") keep the place. The row tabs of a run and the pager of "Preview run" show the row ID in gray after "Row 2". The hover text of a row bar of the Results tab is "Row 2 (WWP-TC174-1): Passed".
- A move of rows or of columns with no other change now makes a version ("Row order", "Parameter order" in the history). Before, such a save was "no change", and the new order was lost. Found in this build.

## Code review fixes of the row IDs (2026-12-18, the owner asked for all 5)

- A test whose row tags name only rows that the case does not have links nothing: no result, the case does not become "Automated", and the case does not go in the run. The report checks the rows of the case in the run, or its rows now when it is not in the run yet. The code scan follows the same rule (`rowsThere`).
- A run with its own data set: the rows of that data set have no row ID of the case (number 0), so a row tag does not report for a data set row with the same number. A case that uses that same data set keeps the numbers.
- "Use own rows" in the case editor keeps the row IDs only when the saved case uses a data set. A data set that was only in the draft gave no IDs: its rows show "New" until the save, because the save gives them new numbers.
- When the code scan cannot find the linked test of a case, the message adds the reason of each tag of the case in that file that links nothing (an old form, a missing row).
- A row number above 1,000,000,000 from a client is not kept (`maxRowNumber`): the next new row must fit the int column.

## Long project keys (2026-12-18, owner confirmed)

- A project key has 2 to 16 letters or digits, and starts with a letter (before: 2 to 6). The owner asked for keys such as `WCV-BOOKING`, and chose letters and digits only (`WCVBOOKING`) over `_` or `-`, with 16 characters at most.

## Decisions made in the long key build (the owner has not reviewed these)

- No `-` in a key: the `-` splits a case ID (`KEY-TC12-3`), so `@WCV-BOOKING-TC12-3` has two readings. Jira does not take a `-` in a key for the same reason.
- The key suggestion from a name stays at 6 characters at most. A person can type a longer key.
- The migration `0041_long_project_keys` changes the check of `projects.key` and `project_key_aliases.key`. On SQLite it makes the two tables again (a check cannot change), with the foreign keys off and the counter of the project IDs copied (`TestLongKeysMigrationSQLite`).
- The key fields of "New project" and "Change the key" are 192 px wide (`w-48`), so 16 characters show whole.
- The ID column of the case list (136 px), of the shared step list (96 px) and of the quick search (82 px) gets wider for a long key (`idTextWidth` in `helpers.ts`: 7.2 px for each character of `font-mono text-xs`). A short key keeps the old width. The other places that show an ID let it take its own width.
- A reporter that a team installed before this change does not read a tag with a key of more than 6 characters. Such a team needs the new `reporter/index.js`.
