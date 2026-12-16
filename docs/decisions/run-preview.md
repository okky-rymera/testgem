# Decisions: "Preview run" in the case editor (2026-12-15)

## Owner requirements (from the task)

- "Preview run" in the case editor opens a popup that shows the case as the run screen shows it: steps with shared steps written out, expected results, step screenshots, preconditions, `[[definition]]` mentions, and the test data values.
- One page for each data row, with Previous / Next and "Row N of M". A case with no rows has one page.
- It looks the same as the run screen: the run page and the preview render from the same components, not copies.
- Read-only: no marks, no results, no uploads, nothing saved.

## Decisions of the build (the owner has not reviewed these)

1. The preview shows the current draft of the editor, also the changes that are not saved, so the person can check a change before the save. A new case that was never saved can be previewed too.
2. A new route builds the preview on the server: `POST /api/projects/{key}/cases/preview` (`case_preview.go`). The run copy (shared steps at their current version, the folder preconditions first, the defaults of shared step parameters, the data set rows, the run names of the mentions for each owner) is `runCopy` in `runs.go`, which `addRunItem` also uses. So the preview cannot drift from a run. `TestCasePreviewMatchesRun` compares the preview of a saved case with the item of a run.
3. The answer is a `RunItem`, with one untested result for each data row, so the run components take it with no other shape.
4. Secret values follow the rule of a run (`hideSecrets`): a viewer and an API token get `•••` for secret row values and secret shared step defaults (`maskItemSecrets`, also used by `writeRun`). The row line of the pager never shows a secret value (`rowSummary`).
5. Each member who can open the project can preview, viewers too. No write guard.
6. The route is not an MCP tool (`mcpNotOffered`: "a preview for the case editor screen; get_case gives the case"). Its token rule is `{}`.
7. The texts of the draft are not linked yet: the preview links them as a save would (`draftScope`, the order of `caseScope`), and writes nothing. A definition of the draft that is not one of the case yet gets a negative ID for the preview. Its run name has the case ID, or "new case" for a case that was never saved. The texts of folders, shared steps and data sets keep their stored links, as in a run.
8. The draft goes through `cleanContent`, so a draft that a save refuses shows the same message in the popup. An empty title is allowed; the popup shows "Untitled case".
9. A case with a data set shows the rows of the data set as it is now.
10. No data rows: one page, no pager (the run has one result with no values).

## Screens

- The shared parts are in `web/src/components/RunCase.tsx`: `Filled`, `RunCaseHead`, `RunPreconditions` (marks through optional props) and `RunStepList` (with the heading "Test steps"; the marks, screenshots and drop area of the run come in through slots). `RunPage.tsx` and `case-editor/PreviewRun.tsx` both use them.
- The pager uses `aria-disabled`, not `disabled`, on Previous and Next, so the focus stays on the button at the first or last row and the arrow keys keep working.
- ← and → change the row when the key comes from inside the preview: a key of a screenshot view or a mention card (a portal) is not for the rows. A key in a text field is not either.
- Esc closes the top layer first (Radix): the card of a mention or the screenshot, then the preview.
- ~~The part Definitions is above the part Preconditions in the preview and on the run page~~ (2026-12-15). Replaced on 2026-12-16 (owner): the run page and the preview have no list "Definitions"; the card of each mention has the details. A heading "Test steps", in the style of "Preconditions", is above the steps. Order: case head, Preconditions (when any), the row tabs (run page, many rows), Test steps. On the run page the row tabs stay below the preconditions.
- The steps are the main part of the case: the step list is the white card with a light shadow, and the rows of Preconditions have no fill, only a soft outline (reviewer, 2026-12-15). The met and not met tints of a precondition stay. The run page uses the same components, so it follows.
- A filled test data value in a run and in the preview is plain step text (no blue chip, not bold), so that it is not taken for a `[[definition]]`. A missing value keeps the amber chip (task of 2026-12-16).
