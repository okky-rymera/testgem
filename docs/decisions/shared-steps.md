# Decisions: shared steps

Decisions about the shared step picker and the shared step row in a list of steps. Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-07 (owner confirmed): the shared step picker

- The owner approved the design of "Insert shared steps" (canvas version 118, artboard `SharedPickerStates`): "build it". The selected row has the stronger light blue (`blue-soft-hover`) with a thin blue border; the row under the pointer is gray. The owner chose the stronger blue over the pale one.
- The picker opens with the first shared step highlighted, and each new search highlights its first result again (card 1 of the design; card 2B, "nothing selected", was for comparison only).
- A click or an arrow key only highlights a shared step. Enter, a double click or "Insert shared step" inserts it. The focus stays in the search field (the combobox pattern of WAI-ARIA, as the select panel of GitHub).
- "Show 25 more", not pages. The search finds the ID, the title and the text of the steps, never a parameter default.
- A popup does not open a second popup: in the setup steps of a precondition and in "Edit first", the picker takes the place of the content of the popup, with Back and Esc.
- Code review fixes (the owner asked for all of them: "fix all"):
  - Over MCP, the search of shared steps and the title search of `list_cases` read the text that the tool gets, with "[secret]" in place of each secret value (`scrub` before the match; `casesTitled` in `cases.go`). Before, a tool could test a guess of a secret value with the count of the results. A member in the browser still finds the text, because the member can read it.
  - A `limit` over 100 gives 100, not the default. A `folder` that is not an ID or "none" is refused (422).
  - With the key, the ID of a shared step needs the "S": "CHK-4" is the old form of a case ID. "+4" is not an ID.
  - The marks in the picker count the same characters as a digit as the server (`\p{Nd}`, `unicode.IsDigit`), so "²" is not part of a word.
  - A failed reload in the background (the window gets the focus again) keeps the list; "did not load" shows only when nothing loaded.
  - Esc in the search field clears the text first, and the next Esc closes the picker (or goes back). The dialog listens for Esc on the document before the field (capture), so the picker listens on the window.
  - In the two popups, the steps editor inserts the shared step (`sharedView.insert`), so only an upload for the last step keeps that empty step.

## Decisions from 2026-12-08 (owner confirmed): the shared step row

- The owner approved the design (canvas version 127, artboard `SharedStepRowStates`): "approved". The case editor and picker artboards were matched to it in version 129.
- A shared step in the steps editor (case, setup steps of a case or a folder, "Edit first") shows its title (a link to the shared step), its ID, and a toggle with the count of its lines ("2 steps ›"). The lines are closed each time the list shows; each row opens on its own (`SharedRow` in `Steps.tsx`). The toggle is at the right end of the row, small (12 px text, 24 px high) and not primary: gray text, a gray hover background, the count first and then a chevron that turns (owner comment on the design, 2026-12-07). The label does not change when it opens. The open state follows the step itself (`openRows` in `StepsEditor`): a move takes it with the step, and the delete of an open copy does not open another copy of the same shared step. The list of lines stays in the page while it is closed (`hidden`), so the toggle always names a list that exists (`aria-controls`).
- The closed row shows no screenshot icon. The icon of a screenshot shows only on its line, inside the open row (owner, 2026-12-08: "Just on the steps in it").
- No version number on the row, and none in the preview of the picker: a case stores only the link to the shared step (`case_version_steps.shared_step_id`) and always shows its current version (`attachShared`), so the number said nothing. The History tab still lists each change of the shared step. A run still writes the lines out as steps.

## Decisions made in the picker build (the owner has not reviewed these)

- `GET /projects/{key}/shared-steps/search` (`searchShared` in `shared_search.go`, MCP tool `search_shared_steps`): `q`, `folder` (an ID or `none`), `limit` (default 25, 100 at most) and `offset`. The answer (`SharedPickList`) has the current version of each shared step with its lines, parameters, "used in" and `match_step`, and the total. The list route `GET /shared-steps` stays as it was, for the list page and `list_shared_steps`.
- The match is in Go, not in SQL: the lines are a JSON list, and the two databases cannot search in it in the same way. The server reads the current version of each shared step of the project (or the folder) one time for each request, and counts "used in" for the 25 of the answer only.
- The match (`plainWords`): any letter case, and each run of characters that are not a letter or a digit counts as one space. So "sign in" finds "sign-in", and "password" finds "{password}". The ID match comes first, then the title matches, then the line matches, each in the order of the numbers. `sharedNumberIn` reads `KEY-Sn`, `Sn` and `n` with the key or an old key. The screen marks the matches with the same rule (`searchPattern` in `helpers.ts`).
- A secret parameter default shows as the mask for a viewer and over MCP, as in `getShared`.
- The new step takes the place of an empty last step (no text and no screenshot), as the steps of the AI do (`addAtEnd` in `helpers.ts`), unless a screenshot uploads for it. The new row shows the lines and the version of the shared step at once (`sharedStepOf`); before, it showed "version 0" and no lines until the save.
- While a new search loads (the typed text is not searched yet, or the old results still show), Enter does nothing and "Insert shared step" is off: a quick Enter must not insert a row of the old search.
- "Show 25 more" is the last option of the list, so the arrow keys reach it; while it is highlighted, "Insert shared step" is off. When the next part does not load, its red message takes the place of the count, and the button says "Try again". The list keeps its scroll place when more rows come. After "Look in all folders", "Clear search", "Try again" and a choice of folder, the focus goes back to the search field.
- While the picker shows inside a popup, the popup takes the width of the picker (860 px) and keeps the steps editor in the page but hidden, so a screenshot that uploads goes on. When the picker closes, the focus goes to "+ Insert shared steps", and the last step comes into view.
- The plain menu of shared steps for a steps editor in a popup (`SharedMenu`) is gone; the picker replaces it in each place.
