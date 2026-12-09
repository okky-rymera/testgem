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
- The ID column of the case list is 112 px (it was 88), so an ID of a 6-character key and a 3-digit number stays on one line. Each ID has `whitespace-nowrap`.
