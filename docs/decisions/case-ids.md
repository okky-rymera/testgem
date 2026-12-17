# Decisions: case ids

Decisions about case IDs (KEY-TCn), tags and the key suggestion. Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-07 (owner confirmed): case IDs with TC, key suggestion

- A case ID is `KEY-TCn` (`WWP-TC123`), and its tag is `@KEY-TCn`. "TC" (test case) tells a case apart from an issue key of the same look (`WWP-123` in Jira). The owner chose `TC` over `C` and `T`. Shared steps stay `KEY-Sn`, runs stay `RUN-n`.
- testgem reads tags in any letter case (`@wwp-tc123`), and the old form `@KEY-n` still works, for the key and each old key. It always writes the new form in upper case. A tag that does not match loses its results with no word, so a loose match is safer.
- The New project dialog shows no example IDs (the owner removed the box).
- The key suggestion (`keyCandidates`): a name of two words or more gives the first letter of each word, 6 at most ("WooCommerce Wholesale Prices" gives `WWP`). A name of one word gives its first letter and the next consonants ("Checkout" gives `CHK`), because one letter is not a valid key. A key in use gets a number (`WWP2` to `WWP9`). The owner approved the design (canvas version 114).

## Decisions made in the TC build (the owner has not reviewed these)

- One helper builds the ID: `caseKey` and `caseTag` in `internal/server/case_id.go`, `caseId` in `web/src/lib/helpers.ts`. Use them for each case ID that a screen, a message, an AI prompt or a log line shows. (`caseID` is a common name of a local variable in the server, so the helper is `caseKey`.)
- The tag readers: `caseTagRe` (`playwright.go`), `codeTagRe` (`code_sync.go`), `hasTag` (`sync.go`, ASCII compare with no letter case), `casesOf` in the reporter. `caseTags` gives the new and the old form for the key and each old key.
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
