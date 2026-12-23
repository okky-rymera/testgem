# Decisions: screens

Decisions about screens and layout: the design sync of 2026-12-02 (folder heading, shared step pages), page width, side lists. Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-02 (owner confirmed): design sync

- The design canvas and the app were compared screen by screen. The owner approved the changed screens ("yes build it").
- The word of a closed run is "Passed" (the pass rule is met) or "Failed" (it is not met), not "Rule met" (`RunStatus` in `run-bits.tsx`).
- The AI does not draft a bug report for each failure by itself. A person asks for a bug draft.
- "AI picks cases for what changed" does not add the failed cases of the last run.
- A change to a shared step makes no version of a case (as before). The History tab of each case that uses it shows the change as a line "Shared step · not a version", with the changed lines and a link to the history of the shared step (`GET …/cases/{n}/shared-changes`, `listCaseSharedChanges` in `overview.go`, MCP tool `list_case_shared_changes`). A version 2 or later of a shared step counts for a case when the case version that was current at that time used the shared step, and when its title, steps or parameters (defaults included) differ from the version before. A version with a new owner only does not count. The parameter changes show names and types only, never a default, because a default can be secret. The line of a shared step that was deleted or converted back to steps later stays, with `gone` (`SharedChange.gone`) and no link, because its page does not open. When the changes of shared steps do not load, the History tab says that the list can miss some, with "Try again". The buttons of the History tab have `type="button"`: the tab is inside the form of the case, and a submit saves the case.
- The folder heading (cases and shared steps) edits the name and the description in place, each on its own, with no "Save" or "Cancel" button (as Linear and Notion do). Enter or a click outside saves. Esc puts the saved text back. Shift+Enter makes a new line in the description. An empty name puts the old name back. "Saving…", then "Saved" for 2 seconds, shows after the text. A failed save shows a message and opens the field again with the text and a red border. The name and the description at rest use the same parts: a hover background that hugs the text, "Saving…" and "Saved" right after the text, and the pencil inside the background at its right end (for the description, on its first line; always on a touch screen). The background is never wider than the field. The description field keeps the room of the pencil on its right, so its lines wrap at the same words as at rest. An empty description is the muted link "Add a description" (no box, no pencil). The field takes the full width of the column, and its text is at the place of the text at rest, so a click does not move the page. A drag that selects text in the description does not open the field. The owner saw the design (version 69) and kept auto-save for the description, with no Save and Cancel buttons. The count of characters shows from 1,800. It counts as the server does (an emoji is one character), and a longer paste is cut at 2,000 (`cutText`). The count of cases or shared steps is at the end of the search row. Each save sends only its own field (`FolderUpdate`: no name or no description keeps the stored one), so a save of the description does not undo a new name that another member saved. Enter and Esc inside an input method (Chinese, Japanese, Korean) only pick or drop the word. Selected text in another part of the page does not stop the name or the description from opening.
- Shared steps have a list page (`SharedSteps.tsx`: a table with the ID, title, steps, used in, parameters and last change) and an editor page (`SharedStepEditor.tsx`, `/p/KEY/shared/n`), as the cases do. The editor shows the shared step, and "Edit" opens the fields. Its tabs are Steps, "Used in" (each case with its last run) and History (`?tab=history`). The arrows go through the shared steps of the same folder. As in the case editor, a newer version that another member saved does not replace the changes that the person types (`Loaded` in `SharedStepEditor.tsx`): an amber notice below the top bar offers "Load version N", and a save on top of it is refused. The case editor shows its notice in the same place (owner, 2026-12-02).

## Decisions from 2026-12-08 (owner confirmed): page width

- The owner asked for a largest width for the pages, without the sidebar: on a wide screen, the pages had uneven empty space. The owner approved the design (canvas version 135, artboard `PageWidthStates`): "looks good".
- The content of each page is in a centered column. The wide column is 1280 px (the default of Primer, the design system of GitHub). The narrow column is 840 px, for a page that is one form: the project settings and "Your settings". When the panel is narrower than the column, the page fills it.
- The white panel, and the lines and backgrounds of the page bar, the tabs of Admin, the notices and the run summary, still go to both edges of the panel. The content in them keeps to the column.
- In the code: both widths are in `index.css`. The class `page-col` gives an element the column, centered (1280 px). `AppShell` puts the class `page-narrow` (840 px) on `<main>` for the two form pages, from the address of the page. Each new page puts its content in a `page-col`. A bar with a line or a background that goes to both edges holds a `page-col` inside it (see `PageBar`).
- A part with a narrower text width of its own (Automation, the Admin tabs General, Integrations and Security, the setup list of the overview, a help page) keeps it, on the left edge of the column.
- Changes that show also at 1440 px (a panel of about 1190 px): the two form pages are centered at 840 px (before: on the left, at 768 px and 672 px); the setup list of the overview, and the block "After your first run, this page shows" of a new project, are on the left edge (before: centered); the shared step page fills the panel (before: 1024 px at most).

## Decisions from 2026-12-08 (owner confirmed): side lists at the left edge

- The owner asked to move the folder list of the test cases out of the centered column, so that the center holds only the main content. The owner approved the design (canvas version 140, artboard `SidePaneStates`): "approved".
- A page with a side list (test cases and shared steps: the folders; help: the topics; the run page: the cases of the run) keeps the list at the left edge of the panel, from top to bottom. The page bar and the content use the space to its right, each in a centered column of 1280 px at most (the page layout of Primer, the design system of GitHub, does the same).
- In the code: `SplitPage` in `AppShell.tsx` (a CSS grid with the areas bar, pane and main). The page gives the bar (the `PageBar`, and on the run page the run summary), the list, and the content (in a `page-col`). From 1024 px (`lg`), the list is beside the bar and the content. Below 1024 px: the bar, the list, then the content, as before. The list does not print.
- The white panel fills the window to the top, right and bottom edges, with no gap and no round corners. One line on its left separates it from the menu (on a phone, one line above it). The owner asked for this and approved the design (canvas version 146): "build it".

## Decisions made in the side list build (the owner has not reviewed these)

- The folder lists (test cases and shared steps) are 260 px wide, and grow with the window to 360 px: one fifth of the window, from 1300 px to 1800 px (`clamp(260px, 20vw, 360px)`). So the content never gets narrower in a wider window (code review fix, 2026-12-09; before, the list jumped from 260 px to 360 px at 1280 px). The design drew 220 px; before the side list change, the list grew with the longest name, with no limit. The width does not follow the names, because that moves the page when a folder opens or closes, or when a row becomes bold. A longer name is cut and shows in full as a tooltip. The help topics are 230 px and the cases of a run 340 px, as before.
- The list comes before the page bar in the page code (`SplitPage`), so the Tab key and a screen reader reach the list first, as on a wide screen. `reading-flow: grid-rows` makes them follow the order on the screen at each width (Chrome and Edge since 137; https://developer.chrome.com/blog/reading-flow). Firefox and Safari do not have it yet: below 1024 px they reach the list before the page bar (code review fix, 2026-12-09).
- On the run page, the list of cases now starts at the top, and the summary and the report of a closed run are above the open case. When a person picks a case (in the list, with J or K, or in the report) and the top of the case is below the window or above it, the page scrolls to it (`showDetail` in `RunPage.tsx`; the case above the window is a code review fix of 2026-12-09).

## Decisions from 2026-12-10 (owner confirmed): loading and busy states

- The owner asked that each click that sends a request gives feedback, and that each page that loads shows that it loads. The owner approved the design (canvas version 168, artboard `LoadingStates`): "Design looks good".
- Delay: gray bars and the moving line show when a wait is longer than 0.3 seconds (owner: "Let's do 0.3 for now"). A faster answer shows nothing, so the screen does not flicker. The shared step picker changed from 1 second to 0.3 seconds for the same reason (canvas version 171). In the code: `LOAD_DELAY` and `useDelayed` in `helpers.ts`.
- A button that sends a request: `<Button loading>` (`components/ui/button.tsx`). A spinner takes the place of the leading icon; with no icon, it covers the label (GitHub Primer, Atlassian). The button keeps its width, its colour and its name, says "busy" (`aria-busy`), and a second click or Enter sends nothing. Labels that changed while busy ("Syncing…", "Testing…", "Asking the AI…", "Making the sample project…", "Saving the file…") are gone: the name stays the same.
- A list of rows: only the clicked row shows the spinner. Where two changes conflict (the versions of a case or a shared step), the same button on the other rows is off while one runs.
- A menu closes at the click, so its trigger button (⋯, More) shows the spinner. A confirmation (Close run, Restore as vN, Delete project) stays open with the spinner, shows its error inside, and closes when the change is done. Cancel stays on. The bar of selected cases shows "Moving 12 cases…" with a spinner, and its buttons are off.
- A control that saves at once (selects, switches, radio buttons, the star, a drag to a group, a run result, a step mark, a precondition mark, the "Actual result" note): it shows the new value at once, from the values of the request, with "Saving…" then "Saved" for 2 seconds beside it (`SaveStatus`, `useSaveState`). The request ends when the list is read again (its `onSuccess` returns the promise of the refresh), so the value never jumps back. A failed save shows the old value and a red message next to the control. The star fills at once with no spinner.
- A page or a part that loads for the first time: the page bar shows at once, the content shows static gray bars in its shape (`components/Loading.tsx`: `SkeletonRows`, `SkeletonList`, `SkeletonLines`, `SkeletonBlock`, `SkeletonCount`, `SkeletonPage`). A page bar that waits for its buttons shows a gray bar in their place, so the bar keeps its height. No empty text ("No folders yet", "0 cases", "Not run", "Connect Playwright") and no "Loading…" shows while data loads.
- A list that loads again after a filter, a tab, a search or a page: the old rows stay at 55% and a thin moving line runs on top (`Reloading`). The lists of cases, runs, the AI inbox, the audit log and the picker keep the old data while the new data loads (`placeholderData`), never the data of another project.
- Each other wait: a 2 px blue line at the top of the page panel (`TopLine` in `AppShell`), while a change waits for the server or a page or part loads its first data. A refresh of data that is on the screen (the polls every 10 to 30 seconds) shows nothing. With "reduce motion", the line and the spinners stay still.
- A failure with no place next to its control shows a red message at the bottom right that stays until the person closes it (`showError` in `helpers.ts`). Each `toast.error` of the app uses it.
- A control with "Saving…" and "Saved" beside it shows no other message when the save works. The theme, the time zone (Your settings) and the folder of a case or a shared step lost their old messages ("Saved the appearance", "Saved the time zone", "Moved"): owner, "let's drop them".
- The browser test `e2e/tests/09-loading.spec.ts` holds the answers of the server and checks the spinners, the gray bars, the line, the "Saving…" and "Saved" states and the failures.
- Left out: "Continue with GitHub" and the download links (the browser shows its own loading). A bug found on the way, not fixed: "Make data set" in the case editor probably also sends the form of the case (the name dialog does not stop the submit event).

## Decisions made in the loading build (the owner has not reviewed these)

- Rows that do not conflict (Members, API tokens, the sessions of a member, failed AI tasks, the cards of the AI inbox, the stars and cards of projects) each have their own request, so two rows can work at the same time. The approved design said that the same button on the other rows is off; the canvas text now says this (canvas version 172). The proposals of the AI for one case, the suggested rows and steps, and the linked issues of a case go one at a time, because each answer replaces the whole list.
- The automatic quarantine switch of the Automation page shows "Saving…" and "Saved" in place of the message "Automatic quarantine is on/off".
- "Pass all remaining rows" on the run page stops at the first save that fails, and shows its message under the result buttons.
- The "Save" of the monthly AI limit (Admin › AI) is off when the value did not change.
- On the run page, the errors of "Link" (an issue), "Attach screenshot or video" and the cause and tester selects show in red under their control, not in a message at the bottom right.
- The run page with no data shows its page bar, gray bars for the header, the cases and the case. The page bar of a case, a run and a shared step keeps a gray box in the place of its buttons, so it keeps its height when the data comes.
- Code review fixes (2026-12-10, owner: "fix all"):
  - A confirmation that the person cancels while its change waits ("Close run", the delete or save of a run type) shows the error of that change at the bottom right (`showError`).
  - A shared step folder delete reads the open folder from the address when it ends, as the test cases page does. So a folder that the person opened during the wait stays open.
  - The Folder field of a shared step (the one of a case is gone since 2026-12-16, see below): a failed move puts back the newest folder that the server took, and only when no newer move was sent (`useLastChangeWins` in `helpers.ts`).
  - While "Pass all remaining rows" saves its rows, the keys P, F, B and S send nothing, as the result buttons.
  - A folder create, rename or delete loads the list of folders one time, not two times.
  - The thumbnail of a screenshot in a run shows "removing" only for the remove of that file (the request has the key `attachment-remove`). The "Not run" cells of a case wait only for the results of that case.
  - The knob of a switch uses the new colour name `knob` of `index.css` (white in light, `#ECECE8` in dark), not a fixed white.

## Decisions made in the long title build, 2026-12-11 (the owner has not reviewed these)

- The case list and the list "Cases in this run" show a case title on up to 2 lines (`line-clamp-2`), not one cut line. A title that is still cut ends in "…" and shows in full in a tooltip. `components/ClampedTitle.tsx` measures `scrollHeight > clientHeight + 1` with a `ResizeObserver`, so a title that fits gets no tooltip, and a narrower window can add one.
- The tooltip is the Radix one of `components/ui/tooltip.tsx` (0.5 s delay, above the title, aligned left, at most 420 px wide), not the browser `title`, because the browser `title` never shows on keyboard focus. It opens on hover of the title (not of the whole row, which would be noisy) and when the row (the closest link or button) gets the keyboard focus (`:focus-visible`, so not after a mouse click). Escape closes it. The full title stays in the DOM, so the name of the row link is the full title.
- The other columns of the case list stay centered in a taller row. With "Include subfolders", the title cell gets `pb-[26px]` (folder line + its gap + 3 px), so a 2-line title never covers the folder line. (Removed with "Include subfolders" on 2026-12-17.)
- Left as they are: the search results and the shared step list (the title already wraps in full), and the "Add …" and "By hand" pick lists of the new-run dialog (dense lists in a 224 px box, where 2-line rows would halve what fits).

## Decisions of 2026-12-15 (owner asked): the section header of a case and of a folder

- Each part of the "Steps & data" tab of a case (Definitions, Preconditions, Steps, Test data; Linked issues until 2026-12-23) and the parts Definitions and Preconditions of a folder have one header (`components/SectionHead.tsx`): a 15 px semibold title, the muted hint next to it, and the add links on the right of the title. On a narrow column the links wrap below the title. The 11 px uppercase gray title is gone.
- The parts of the tab are 40 px apart (`gap-10`); the parts of a folder have 32 px above them.
- Since 2026-12-16 the lines of preconditions and of definitions share the row rhythm and one column of leading icons (`docs/decisions/preconditions.md`).
- The lines of preconditions and of definitions use the full width (the 760 px cap is removed). The hover background spans the row, and the icons (add setup steps, delete) and the folder name of a folder line are at the right edge. A click on the empty part of a precondition row opens it too.
- In a case, "Add a definition", "Add a precondition" and "Add a shared step" are in the header, not below the list. "No definitions." and "No preconditions." show when the part is empty. In a folder, the links are in the header when the folder has items of its own; else they stay in the folder heading, as before. Since 2026-12-18 (owner asked), the precondition links are also in the header when the folder has no precondition of its own but shows the ones of the folders above it (the header shows for that line).

## Folder description as Markdown, 2026-12-15 (build decisions; the owner has not reviewed these beyond the plan)

- A folder description (case folders and shared step folders, `FolderHeading.tsx`) shows as formatted Markdown (`components/Markdown.tsx`). The field still edits the raw text.
- Renderer: `react-markdown` (CommonMark) with `remark-breaks`. It builds React elements, so there is no `dangerouslySetInnerHTML` and no sanitizer; `marked` + `DOMPurify` was left out because it puts an HTML string in the page. It needs no change of the content security policy.
- `remark-breaks`: one line break is a line break, as in GitHub comments, so the descriptions saved before (plain text with Shift+Enter lines) look the same.
- No `remark-gfm` (no tables, task lists, strikethrough or bare-URL links), for a small bundle. `<https://…>` and `[text](url)` links work.
- Raw HTML is never shown or run (`skipHtml`). A picture shows as its alt text. The default `urlTransform` drops `javascript:` and `data:` links. Links open in a new tab with `rel="noopener noreferrer"`.
- Headings are one level lower (`#` is an `h2`), because the folder name is the `h1`. All levels are small (15 px for the first, 14 px for the others), so a long text does not push the list down much. A code block scrolls on its own and does not make the column wider.
- The formatted text is not inside a button (a link or a heading in a button loses its role). It is a box: a click on it opens the field, except a click on a link and a drag that selects text. The pencil after it is a real button, "Edit the description", for the keyboard, and gets the focus back after a save or Esc.
- "Saving…" and "Saved" of the description show at the right end of the first line, before the pencil (the pencil stays, so the focus can go back to it).
- The field has a muted hint at its bottom left, "Markdown: **bold**, _italic_, `code`, [link](url), - list, # heading", and keeps the room for it at all times (the count shows at the bottom right from 9,000 characters, since the limit is 10,000). So the field is 20 px higher than the text at rest; the text itself does not move.

## Decisions made in the large test data view build, 2026-12-15 (the owner has not reviewed these)

- The usual pattern (GitHub "Expand" on a file view, Airtable and Notion "expand"): an icon button with a label in the header of the part, and a popup of nearly the whole screen with the same live content. Esc, ×, "Done" and a click outside close it.
- "Expand" (`ExpandButton` in `case-editor/Data.tsx`, label "Expand the test data") shows only when the case has a parameter, also for a viewer and for a case that uses a data set: reading a wide table is the point.
- The popup is 95vw × 90vh. One `DataEditor` is on the screen at a time: in the page, or in the popup (the page shows "The test data is open in a large view."). So the inner dialogs and the "Create parameter" request open once, and the labels of the cells are not there twice.
- The popup edits the case draft, with the same props as the page. A close keeps the edits; the case saves as usual. No save in the popup. Its description says "Read only." for a viewer, and that the changes stay in the case when the case has changes.
- The table scrolls both ways in its box. In the page the box is at most 70vh high; in the popup it takes up to the free height (at least 160 px). The header row and the "#" column are sticky; the line below the header is an inset shadow, because the border of a row does not move with a sticky cell. The drop line of a row move is in the last cell, because a sticky cell would hold it.
- "Edit data set" is already a dialog: its "Expand" grows that dialog to 95vw × 90vh ("Shrink" makes it small again), in place of a second popup on top of it.

## Run case sections (owner, 2026-12-16)

- A case in a run and in "Preview run" has two labelled sections, "Preconditions" (when any) and "Test steps" (always, also with no preconditions or no steps). Both headings use one style (`sectionLabel` in `RunCase.tsx`: small, uppercase, muted), so the steps read as their own part.

## Move to folder in the case editor (2026-12-16, task plan)

- The case editor has no Folder field in its header. ⋯ › "Move to folder…" (first item, then a separator) opens a popup: "Filter folders", a "No folder" row, the folder tree of the case list, "Cancel" and "Move here".
- The move uses the route that the field used (`PATCH /cases/{n}`, `CaseMove`). It saves at once and makes no new version. The answer has the same version, so the editor keeps the changes that are not saved; the popup says so when there are any.
- The popup reuses `FolderTree` with optional props: `heading={false}`, `remember={false}` (nothing kept in the browser; all folders start closed except the folders above `currentId`, so the current folder shows — reviewer, 2026-12-16), `counts={false}`, `filter` (the matches and the folders above them, open, the match in bold; the open folders of the tree come back when it is cleared), `currentId` (marked "Current", `aria-disabled`, cannot be selected) and `onConfirm` (double click, or Enter on the selected row). The defaults keep the case list as it was.
- A selection that the filter hides does not count: "Move here" is disabled while it is hidden.
- The popup is busy while the move saves (Cancel and Escape do nothing), so only one move runs at a time. `useLastChangeWins` and the "Saved" status of the field are gone from the case editor (the shared step editor still uses them). A failed move keeps the popup open with the message.
- A new case shows ⋯ with only "Move to folder…": "Move here" sets the folder of the create, with no request and no message. An archived case (read-only) has no "Move to folder…" item.

## Case navigation in the ID row (2026-12-16, task plan)

- "N of M" and the previous and next case arrows of the case editor moved from the page bar to the right end of the row with the case ID (above the title), with `ml-auto`. The header keeps the room for Preview run, Save, ⋯ and the coming folder breadcrumb.
- The arrows are 32 px (`icon-sm`), so the row with its small badges stays low. The pager stays on one line, and wraps as one piece to its own line in a narrow window. It is hidden in print, as before.
- The labels, the disabled "none" buttons at the ends and the unsaved-changes confirm did not change. The shared step editor got the same place for its arrows on 2026-12-17.
- The ID row has `min-h-8` (the height of the arrows), so the title does not move down when the arrows load after the case, or up when there are none (code review, 2026-12-16).

## One header rule for all pages (owner, 2026-12-17)

The owner saw that "Projects / project / page" repeats the main menu, and that the folder path made the editors different from the other pages. The owner approved this rule in words (no canvas).

- The top bar (`PageBar`) shows the name of the section in the main menu, in the same size and place on each page: a list, a folder, a case, a shared step, a run, Settings, Help. The project is not in it: the main menu shows it, and has "All projects".
- On the page of an item, that name is a link back to the section. The bar holds no path, no ID and no name of the item.
- The path and the ID are above the title, in the content (`FolderPath`): `Wholesale Price › Settings page › WWP-TC2`, then the title, then the status and the version. The page of a case, of a folder of cases (the folders that it is in, then its ID) and of a shared step have this same row. With no folder, the row has the ID alone. A run has no folder: `RUN-n` is alone in its row, above the name of the run.
- The first build (the same day) had the path in the bar of a case and of a shared step: `Test cases › Checkout`. The owner saw that the case page was the only one with a breadcrumb, and that the bar had two looks. A folder three levels deep showed no path. The owner chose the path above the title, the first idea of the owner (2026-12-17). The other choice was one small path in the bar of each page, as the issue pages of GitLab do; there the path shared its row with the buttons, and the folder names were cut.
- Cost: the page of a case is about 35 px taller.
- The path keeps 18 rem ("…", a short folder name and the ID). In a narrow window the previous and next arrows go to the next line.
- Sources: the file browser of GitLab (the same bar in each folder, the folder path above the folder name), Jira (the path and the issue ID above the title), Carbon (the path below the navigation and above the page title).
- The previous and next arrows of a shared step moved from the bar to the right end of the row with its ID, as on the page of a case. "Used in" and the version are in the row below its title.
- The title of a case, and of a shared step in edit, is a field that grows (`TitleField`, `field-sizing`, as the step fields): a long title wraps and shows whole. It stays one line of text: Enter saves as before, and a pasted line break becomes a space (owner, 2026-12-17). In a shared step, Enter in the title also saves when another tab is open, with the checks of the save button; the page then shows the tab "Steps", where the spinner and an error are. Enter in "Filter cases" saves nothing.
- Below 640 px a row of tabs (`TabsList`) goes to a second line. With a sideways scroll in the row, "History" would be almost hidden (owner asked for the fix, 2026-12-17).
- The large title "AI inbox" and the title row of the Projects page went away: the bar has the title and the buttons.
- One `h1` for each page. When the content has its own main heading (the open folder, the definition, the help topic), the title in the bar is a `p` that looks the same (`headingBelow`).
- The run number and the ID of a shared step are ID chips that copy, as the ID of a case.
- On paper the main menu is not there: `AppShell` prints the name of the project above the bar.
- The bar has the height of a button also with no button. An item that fails to load keeps its bar, with the link to its section.
- The content of each page starts 24 px from the edge, as the title in the bar does. Before, it was 20, 24, 32, 36 or 48 px.

## Folder path in the editors (2026-12-16, not reviewed by the owner)

Changed on 2026-12-17 by "One header rule for all pages" (above): the path is above the title and not in the top bar, also on the page of a folder; it ends with the ID; with no folder there is no path; all folders are muted, also in the popover; the path has no `aria-current`. How the path folds did not change: "the bar" below is now this row, and the room is the row less the ID and the previous and next arrows.

The task asked for it; these choices of the build were not reviewed.

- The top bar of a case and of a shared step shows the path of its folders, the top folder first (`FolderPath.tsx`), in place of "Projects / project / Test cases". The sidebar already reaches those pages. Each folder links to the list opened at it (`?folder=ID`).
- No new route: the editor already loads all folders of the project (`useFolders`), and `folderChain` (`helpers.ts`, at most 50 steps) walks up from the folder of the case. The preconditions and tags from the folders use the same walk.
- No root crumb when the case is in a folder (as Linear and Google Drive). With no folder, or a folder that is not in the list (deleted), the path is "All test cases" or "All shared steps", the name of that view in the list.
- Collapse (the collapsed breadcrumb of GitHub, Jira, Google Drive): the bar shows the last folders that fit, the folder of the page first, then each folder above it while it fits. When folders above them do not fit, an "…" button ("Show N more folders") is at the start of the path. No folder is pinned at the start (reviewer, 2026-12-16: before, the first folder stayed, then "…", then the last two; below 640 px only the last one). The same rule at each window width.
- "…" opens a popover (`Popover` of radix, named "Folder path") with the whole path as one breadcrumb, up to 40 rem wide. The path is running text: it fills each line and wraps between words, inside a name too; each chevron is the text "›" right after the name before it, so no line starts with a chevron (an icon there let Chromium break the line before it, also with a word joiner; code review, 2026-12-16). The folder of the page is last, in medium weight. Before the review it was a menu of the hidden folders as an indented tree, then a popover of plain text, then each folder as its own block that broke lines only between folders, which left a long name on lines of its own; the reviewer asked for the continuous text again (2026-12-16).
- The look of a breadcrumb, in the bar and in the popover: a chevron (`ChevronRight`) between two folders, in place of "/"; each folder a segment with a little padding and a gray background on hover; the folders above the last one muted, the last one in medium weight. The other bars of the app keep "/" between their crumbs.
- No case or shared step ID in the bar: it is above the title already (reviewer, 2026-12-16). The path is the only crumb and has `aria-current="page"`; the folders above the last one are muted.
- A folder name shows whole while the bar has room. It is cut only when the folders do not fit, the longest first, down to 8 rem (about 16 letters); the full name is its `title`. Until 2026-12-17 a name was also cut at 12 rem at most (the last one 16 rem), whatever the room; the owner saw "Disable coupons for whol…" next to free room in the bar, so the fixed caps went (owner, 2026-12-17). A name that fits in 8 rem never shrinks (no "…" with a gap after a lost pixel). A longer name shrinks by its length, down to 8 rem. Before the review the minimum was 3 rem (about 6 letters), and "Line tot…" was hard to read (reviewer, 2026-12-16).
- `FolderPath` measures the room of its crumb (the nav less the other crumbs, with a `ResizeObserver`; the nav grows from 0, so the room does not depend on the path) and the width of each name in the font of the bar (a canvas, plus 5 % for the medium weight), and measures again when a web font comes (`document.fonts`), and counts the width of a form: the names (whole or 8 rem, with the padding of a segment), the "…" button and each chevron with its gaps. It takes the most folders from the end that fit; with no room even for the last one, only "…" shows. QA had found that the crumb cut the last folder with no "…" when the smallest widths did not fit.
- `PageBar`: the Breadcrumb nav grows and shrinks (`flex-1 basis-0`, at least 12 rem), so a long path gets shorter before the buttons move; when 12 rem and the buttons do not fit, the buttons go to the next line, as before. The last crumb (the page name, a run) never shortens and has `aria-current="page"`, unless it is the only crumb (the folder path of an editor), which shrinks.
- The path follows a move with ⋯ › "Move to folder…": a move shows the new path at once, and a failed move keeps the old one. In a new case, "Move here" changes the path too. A new case shows the folder of `?folder=` (or "All test cases").
- Loading: a gray bar (`Bar`) in the place of the folders until the case and the folders come; never "All test cases" for a case that is in a folder. A shared step that fails to load shows "All shared steps" as the path, a link back to the list, with its message (no gray bar forever).
- The shared step editor uses the same component; its folders are one level today, so its "…" does not show in practice.
- The `ui-design` skill was not on the machine; the build follows the UI rules of CLAUDE.md and the usual pattern above.

## The list of the cases of a run (owner, 2026-12-16)

A run with 1,556 cases was slow: the page had 11,216 elements, and it downloaded the full run (2.5 MB, all steps) every 10 seconds and after each save. The owner approved this plan in words, after research of other test tools.

- **Folders.** The cases are in the folder tree of the case list. Each folder shows "done of all" for the cases in it and below it. The count does not follow the tab or the search. "No folder" is last. A run with no folder shows no headings.
- The folder is the current folder of the case. The run does not copy it, so no stored data changed. A moved case shows in its new folder, also in an old run.
- **Tabs:** To do, Failed, All. "To do" is a case with a data row that has no result. The switch "Only my cases" took the place of the tab "Mine". It is on at the start of an open run with cases for the member.
- **Search:** a part of the title, or the exact case ID. The numbers of the tabs follow the search and the switch.
- **Previous and next buttons** at the right end of the case ID row, as in the case editor. J and K do the same. Both, and the move after a saved result, follow the order of the list, not the case number.
- The list has its own scroll beside the case. On a narrow window it takes at most 60 % of the height.

Decisions made in the build (the owner has not reviewed these):

- The list draws only the rows on the screen (`@tanstack/react-virtual`, `RunList.tsx`). So the find of the browser (Ctrl+F) does not find a case that is out of view; the search of the list does.
- `GET /runs/{n}/items` gives the list with no steps, and `GET /runs/{n}/items/{item}` gives one case in full. `GET /runs/{n}` did not change, for the API and the MCP tools.
- The screens send `?answer=short` with a change of a run. The answer then has the numbers of the run and the one case that changed (`RunChange`). With no `answer`, a change still gives the full run.
- The list has a tag of its content (`ETag`). The refresh each 10 seconds sends the tag, and the server answers 304 with no content when nothing changed. The page keeps the last answer (`apiKept`); the browser stores nothing (`no-store`).
- The page loads the next and the previous case before the person asks for them. In an open run they refresh every 10 seconds, as the open case does.
- **Two testers on one case (code review, 2026-12-17).** A save of a result names only what the person changed (`ResultUpdate`: no value keeps the stored field; `set_step_marks` and `set_pre_marks` change single marks). Before, each save also sent the note and the marks of the copy on the screen, so an old copy could erase the note of another tester. The full maps `step_marks` and `pre_marks` still replace all marks, for the API.
- The "Actual result" box shows the stored note, also when another tester changes it, until the person types. Then it keeps the typed text, and the last save wins. A box that nobody typed in saves nothing.
- The open case stays open when a search or another tester takes it out of the list; the position then shows "–". A click on a tab or the switch opens the first case of the new list when the open one is not in it.
- On "To do", a case that gets its result stays in the list until the person leaves it.
- Only the folder of the open case is open, with the folders above it (owner, 2026-12-16). A case that opens in another folder, by the buttons, J and K, a saved result or a click, opens its folder and closes the others. The person can open other folders by hand; they stay open until then.
- A search opens all folders, so that no match hides, also when a case opens. When it is cleared, only the folder of the open case is open again, with the ones opened by hand if the case did not change folder.
- A clicked case stays under the mouse when the folders above it close, as far as the list can scroll.
- The heading of the folder at the top of the list stays there while its cases scroll.
- The table "All cases" of the printed report is in the page only during a print (`usePrinting`, `RunPage.tsx`). Before, each closed run drew it on each load, hidden.

## Long folder descriptions (owner, 2026-12-17)

- The limit of a folder description went from 2000 to 10,000 characters (cases and shared steps), the limit of a definition. The reason: on the live project WWP, 102 folders describe a feature (roles, where, settings, notes, out of scope), and the import of the old tracker cut them at 2000. The longest full text was about 4,850 characters.
- No new fields for a folder or a case. Headings in the Markdown do this job, and the other tools that were read (Qase, TestRail, Testmo, Zephyr Scale, PractiTest) showed no fields for roles, settings or scope of a folder.
- A long description shows 8 lines (168 px), a fade and "Show more" (`components/LongText.tsx`). A text that is at most 3 lines longer shows whole. The state is not stored: each folder opens closed.

Build decisions (the owner has not reviewed these):

- The button is below the box that opens the field, so a click on it does not start an edit. The field always has the whole text.
- The focus on a link in the hidden part, and a word that the search of the browser finds there, open the text and move the page to that place. The browser scrolls the cut box in both cases, and `LongText` listens to that scroll.
- The search page shows the part of a long description around the found words, 240 characters (`textAround` in `project_search.go`), because a whole description would fill the page.
- Paper has the whole description, with no fade and no button (code review, 2026-12-17).
- The description field measures its height at one line for a moment at each key press. With a long text the browser moved the page then (444 px in a test), so the field puts the scroll place back (code review, 2026-12-17).
- Enter in the title of a case or a shared step does not save while an input method ends a word, also in Safari (key code 229), as in the other fields (code review, 2026-12-17).

## The pointer cursor (2026-12-18, task plan, not reviewed by the owner)

- Tailwind 4 gives buttons the default cursor (v3 gave the hand). One rule in `@layer base` of `web/src/index.css` gives the hand to buttons, links with `href`, `summary`, `select`, `label[for]`, the clickable kinds of `input`, a label that wraps a checkbox, radio or switch, and the roles `button`, `link`, `tab`, `checkbox`, `switch`, `radio`, `option`, `treeitem`, `menuitem*`, and `combobox` when it is not a text field. A disabled control, and a label that wraps one, get `not-allowed`. A disabled shadcn `Button`, menu item or select item takes no pointer events (`pointer-events-none`), so it shows the arrow of the area under it. A `label[for]` that does not wrap its control still shows the hand when the control is disabled (CSS cannot see the target of `for`); give it a `cursor-*` class where that matters.
- A `cursor-*` class in a component always wins over the base rule (cascade layers), so a control that needs another cursor sets its class: the grab of a drag handle, the text cursor of an editable text, `zoom-in` of a step screenshot, and `cursor-default` of a busy button or the current folder.
- `cursor-default` was removed from the shadcn menu items and select items, and the `cursor-pointer` classes that the rule now gives were removed.
- A new clickable element that is not a button, a link or one of these roles needs a role (better for access) or `cursor-pointer`.

## The folder tree in the case editor (2026-12-18, build decisions, the owner has not reviewed these)

- The case editor (`/cases/N` and `/cases/new`) shows the folder pane of the case list at the left, from 1024 px up. One component, `CaseFolderPane`, draws the pane for both pages ("All test cases", the tree, "No folder"). The case list passes its folder menu and "New folder"; the editor passes none.
- In the editor the tree only moves around: a click on a folder (or "All test cases", "No folder") opens the case list at it. The folder menu and "New folder" stay on the list, so no folder dialog opens above a form with changes that are not saved.
- The click keeps the sort of the list that the case was opened from (`caseListOf` and `caseListQuery`).
- The leave question of the editor (`useBlocker`) asks before the click when there are changes. No new guard.
- The selected folder is the folder of the case, and it follows "Move to folder…". A case with no folder (and a new case with no `?folder=`) selects "No folder". While the case loads, the folder of the address.
- "Hide folders" in the heading of the tree makes the pane a 40 px rail with "Show folders" (a tooltip). Only in the editor; the case list keeps its tree. This browser keeps the choice for all projects (`testgem:case-editor-folders`). The focus goes to the other button after each click.
- When the case does not load (404, no access), the pane hides the error of the folders, as the case list does: the page says it one time.
- Below 1024 px the editor has no pane (`SplitPage paneWideOnly`): the path above the title moves around in its place, and the form starts right below the bar. The usual pattern: the file tree next to a file in the GitHub code view.

## The save of a shared step and its tab (2026-12-21, the owner asked for the fix)

- The router changes the address in a React transition (`startTransition`), so a tab that lives in the address changes a moment after the click. Enter in the title of a shared step right after a click on another tab read the old tab: the save did not switch to "Steps", and its error stayed in a hidden tab. The save of a saved shared step now always asks for "Steps".
- After a save, the shared step page takes the saved version at once (`setQueryData` in `useSaveShared`), as the case editor does. Before, the page went back to the old version in edit mode until the reload came.

## Linked issues above the tabs (2026-12-23, the owner asked)

- The linked GitHub issues of a case are above the tab bar, under Priority / Owner / Tags, so they show on each tab (`case-editor/Issues.tsx`). A new case that is not saved has no block.
- One row of chips (the pattern of the issue sidebars of Linear and GitHub): a dot for the state, `#12` and the title as one link to GitHub (the title cut at 16 rem, whole in the tooltip), and × to remove. Then the input "Paste a GitHub issue link, or type #12" and "Add link". The row wraps on a narrow column.
- Closed issues are hidden by default: a text button "N closed" shows them (gray dot, muted), "Hide closed" hides them again. The screen filters; the API and MCP still give each link. Each page load starts hidden. A link to a closed issue that is hidden gives the message "Linked #N. It is closed, so it is hidden."
- Read-only: the chips with no ×, no input; "No linked issues." or "No open linked issues." when no chip shows.
- The sentence about the AI check of a changed issue moved to an info icon with a tooltip next to the label.
- The AI acceptance check is removed (`general.md`).
