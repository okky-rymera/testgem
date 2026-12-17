# Decisions: the folder tree and the search

## Owner decisions of 2026-12-11 (design canvas version 187)

The owner approved the design of the artboard "FolderTreeSearchStates" and these changes:

- The folders of the case list are a tree that opens and closes. Each folder has the same folder icon. The number of a folder counts its cases and the cases of the folders inside it. Before (2026-12-01), the list showed the folders inside a folder as rows, and the tree showed the own cases only.
- The case list has no search box, no filters, no folder rows and no smart views ("Manual only", "AI drafts to review", "Drifted from code", "Flaky"). The owner removed the smart views on 2026-12-11. The status filter of the search page does the same work.
- A folder shows its own cases. The switch "Include subfolders" adds the cases of the folders inside it. (removed on 2026-12-17)
- The search starts in the box "Search or jump to" at the top of the menu (⌘K or Ctrl+K). The link "Advanced search" is below the box, at the right, in a row of its own that is always there. The link shows on hover, on focus, and always on touch screens. It never covers another control (UI guide rule of the owner).
- The search page has a full-width field, the filters in a column at the left, the count and the sort above the results, and one list of folders and cases. Each result shows where it is, its title, and its details.

## Build decisions (the owner has not reviewed these)

Server:

- The route is `GET /api/projects/{key}/search` (`project_search.go`), and the MCP tool `search_project`. Its params: `q`, `kind` (all, folders, cases), `folder` (an ID or `none`; the folders inside it count too), and the comma lists `status`, `priority`, `owner` (IDs or `none`) and `tag`. Also `sort` (best, id, title, updated), `limit` (1 to 200, 50 by default), `offset`, and `folder_limit` (0 to 200: the most folders in the results; the cases fill the rest).
- With no words, no filter in the words, no filter and no folder, the answer is empty. The page then asks for words or a filter.
- The words can hold the filters of `parseCaseSearch` (`priority:high` and the others), as in the old search box.
- The server reads all cases of the project that are not archived, and matches in Go, not in SQL. Reason: the match also uses the folder path of each case, and the two databases need one query. Cost: each search reads all cases of the project. Look at this again for a project with more than about 10,000 cases.
- The words match as one phrase, with no regard to letter case ("saved card" finds "Pay with a saved card", not "card saved"). Points: a case ID gives 100. A case title with the phrase gives 3. The phrase in the name of the folder of a case, or of a folder above it, gives 1. A folder name gives 3, a folder description 2. "Best match" sorts by the points, then folders before cases, then by number or name.
- The folders show only for words, when no filter of cases is on, and not with `folder=none`. With a folder filter, that folder itself is not a result.
- The counts of a filter group use the choices of the other groups only (a "disjunctive" count, as in most shops). An option shows when its count is more than 0, or when it is chosen.
- A chosen owner with no case in the results keeps the name of the member: the server reads the names of the chosen owners from the members.
- Over MCP, the search matches the text with the secret values hidden, so a search cannot find a secret.
- The case list takes `subfolders=1` with a folder. It then shows the own cases of the folder first, then the cases of the folders inside it, each part by number. (removed on 2026-12-17)

Screens:

- The quick search shows 3 folders and 5 cases, from one request (`folder_limit=3`). It waits 150 ms after the last key. Enter opens the result. While the list is for older words (the request waits, or the pause is not over), Enter opens the search page with the typed words, so it never opens an old result. ⌘Enter or Ctrl+Enter opens the search page with the words.
- ⌘K (Ctrl+K) does nothing while another dialog is open, so it does not take the focus from a form.
- The box "Search or jump to" shows only inside a project, because the search is for one project.
- An old address of the case list with a search or a filter (`q`, `status`, `priority`, `owner`, `tag`) goes to the search page with the same values. The case list sends no request of its list first. An old address with a folder and words now also finds the cases of the folders inside that folder, as the folder filter of the search page does. The Automation page (flaky cases) and the Overview (drifted cases) link to the search page.
- A folder with no own cases, but with cases in the folders inside it, says "No cases directly in this folder" and offers "Include subfolders". (removed on 2026-12-17)
- With "Include subfolders", a case of a folder inside shows the name of its folder on a second line. A click opens that folder. Another folder starts with the switch off. (removed on 2026-12-17)
- A new folder opens after "Create folder", so the tree opens the folders above it.
- The tree keeps the open folders of each project in the browser (`localStorage`). The folders above the selected folder open by themselves. "Collapse all folders" keeps the folders above the selected folder open, so it stays in view.
- The keys of the tree follow the tree pattern of the WAI-ARIA practices: Up, Down, Home, End, Right, Left, Enter, Space, and a letter for type-ahead.
- With "Folders" chosen, a filter of cases (in the column or in the words) shows "All" while it is on, and "Folders" is off. The address keeps "Folders", so it comes back when the filter goes.
- The status filter shows 5 options, then "Show 2 more", as the design shows for each group.
- The two pages change the address with `useSearchChange` (`helpers.ts`). React Router gives its change function the params of the last draw, so two changes before the next draw lost the first one. A browser test in `03-cases` checks it.
- The search field keeps its own text, and writes it to the address 250 ms after the last key. A field that showed the address lost letters of fast typing (a browser test types key by key). A change of the address from outside (a link, Back, the quick search) shows in the field.
- While the members or the tags load, the Owner and the Tag groups show gray bars, not "None".
- The tree of the shared steps did not change. It is not in this design.

## Folder tags (2026-12-14)

Owner decision (2026-12-14): the tags of a folder of cases are inherited. Each case in the folder, and in each folder inside it, counts as having them: the run types (a tag scope and the "always" tags, also of "AI picks"), the search page (the tag filter and its counts), `tag:` in the words and `?tag=` of the case list, and the tag suggestions (`GET /tags`).

Build decisions (the owner has not reviewed these):

- One column `folders.tags` (migration 0036, both databases). A folder has no versions (its name, description and preconditions have none either). A save sends the whole list and replaces it; the last save wins. Each change writes one line in the activity log ("Changed the tags of the folder X: added a; removed b"). It is not in the History tab of a case. A save with the same list writes nothing.
- The tags are cleaned as the tags of a case (`cleanTags`). A folder has 50 tags at most, each 100 characters at most. A folder of shared steps has no tags (422).
- The set of folders that have a tag (itself or through a folder above) is made in Go (`caseFolders.withTags`), from one read of the folders. The SQL then adds `c.folder_id = any($n::bigint[])`, the same on both databases. The search page matches in Go with the own tags and the folder tags of each case (`searchCase.allTags`); its rows show the own tags only.
- `GET case` gives `folder_tags`: the tags from the folders, top folder first, each one time, without a tag that the case has itself. The case editor computes the same list from the folder list, so it changes at once when the case moves.
- The bulk "Remove tag" removes own tags only. A folder tag is changed in its folder.
- The tags show and change only in the folder heading of the case list ("Add a tag", chips with a remove button, "Saving…"/"Saved"), not in the folder tree. With no tag and no precondition, "Add a tag" is in the row "Add a description · Add a precondition · Add a shared step". The new shared `TagInput` (chips, Enter or comma adds, Backspace removes the last, a pick of a suggestion adds at once) is used by the case editor too, with the suggestions of `GET /tags` in a `<datalist>`.
- No new route: the PATCH of a folder (`update_folder` over MCP) takes `tags`.

## Tags with a colon (2026-12-15, build decisions, the owner has not reviewed these)

- A tag of a case or a folder may have ":" (`area:checkout`, `env:staging`). Before, the colon became "-". The one rule is `tagRe` and `cleanTags` (`cases.go`), used by cases, folders (`folderTags`) and the bulk "add a tag"; `cleanTag` of `helpers.ts` is its copy for the tag box.
- A "-" or ":" at the start or end goes (`:smoke` is `smoke`). A ":" next to a sign that becomes "-" goes into that "-" (`env: staging` is `env-staging`, not `env:-staging`). Two colons inside stay (`a::b`).
- The filter `tag:` takes all text after its first colon (`strings.Cut`), so `tag:area:checkout` is the tag `area:checkout` with no parser change. `hasCaseFilter` of the screens matches it already. Run types and folder tags compare tags whole, so they need no change.
- No migration: no stored tag had a colon.

## Sort of the case list (2026-12-15, build decisions, the owner has not reviewed these)

- `GET /api/projects/{key}/cases` takes `sort` (`id`, `title`, `status`, `priority`, `owner`) and `dir` (`asc`, `desc`). Another value is a 400: `Send sort "id", "title", "status", "priority" or "owner".` or `Send dir "asc" or "desc".`. `caseListOrder` (`cases.go`) maps each value to fixed SQL text; no text of the request reaches the SQL. `dir` with no `sort` sorts by ID. The MCP tool `list_cases` takes both.
- Each column: ID by number; Title by `lower(v.title)`; Status by the shown pill, most urgent first (AI draft, Drifted, Follows steps, Automated, Manual), the same precedence as `caseStatus` of `helpers.ts` (a comment in each place names the other; "Quarantined" does not change the order); Priority by rank (High, Medium, Low); Owner by `lower(u.name)`, with the cases with no owner last in both directions. `dir=desc` turns the main key only; the tie-break is always the number ascending, so the pages are stable.
- `lower()` folds only ASCII letters on SQLite, all letters on PostgreSQL: a title or a name with a letter like `É` can sort in another place on the two databases. No `collate`.
- With no `sort`, the order of the API is the old one: by number, or with "Include subfolders" the own cases of the folder first. A sort of a column orders the whole list (each case of a folder inside still shows its folder). (the part of "Include subfolders" removed on 2026-12-17)
- The screen keeps `sort` and `dir` in the address (`caseSortOf` of `helpers.ts`; an unknown value counts as the default and is not sent). Another folder keeps the sort; a new sort goes to page 1 and clears the selection.
- The header row is `role="row"` with `role="columnheader"` cells and `aria-sort` on the sorted one; each sortable heading is a button. The rows stay links, so it is not a full ARIA table. The previous and next case of a case (`/neighbors`) follow the list since 2026-12-16 (see below).
- Reviewer note of 2026-12-15: the default order of the screen is Title, A to Z. With no `sort` in the address the screen sends `sort=title`, also with "Include subfolders" (so the screen no longer shows "this folder first"); Title ascending is the clean address, and a click on ID gives `sort=id`. The API and MCP default stays by number (and folder first with `subfolders=1`), for the clients of the route and of the case neighbors with no `sort`. (removed on 2026-12-17)

## Folder description as Markdown (2026-12-15, build decisions, the owner has not reviewed these)

- A folder description is Markdown (`screens.md`). The search matches its words without the marks, and a found folder gives that text as its description: `markdownText` (`markdown.go`) drops headings, list and quote marks, emphasis, backticks, code fence lines (the code stays), HTML tags and link addresses (the link text stays), and makes one line. `snake_case` keeps its `_`, `\*` gives `*`, a `*` with no other `*` on its line stays (`5*3`), and only a text that looks like an HTML tag goes (`Map<K,V>` stays). Over MCP the secret values are hidden first (`plain`), then the marks go. So "saved card" finds `**saved** card`, and the snippet has no `**` or `#`.

- Since 2026-12-17 a description of more than 240 characters shows only the part with the words, with "…" where it is cut (`textAround`). The field is `description_excerpt`, so that a program does not take it for the description. The search still reads the whole text.

## Previous and next case follow the list (2026-12-16, build decisions, the owner has not reviewed these)

- The owner reported that "7 of 8" and the arrows of the case editor followed the case number, not the order of the list. Now they follow the list the case was opened from: its folder and its sort.
- The list travels in the address of the case, with the names of the case list address: `?folder=<id|none|all>&sub=1&sort=<col>&dir=desc` (`caseListQuery`, `caseListOf` in `helpers.ts`). Chosen over router state: it survives a reload, a new tab and a shared link, and the arrows copy it as is. The defaults stay out (no `sort` is Title A to Z, as in the list). A row of "All test cases" sends `folder=all`. (`sub=1` removed on 2026-12-17)
- A case opened with no list in its address (a pasted link, the search, a run) uses its own folder, Title A to Z.
- `GET /cases/{n}/neighbors` takes `folder` (a folder ID, `none`, `all`; missing = the folder of the case), `subfolders=1`, `sort` and `dir`, with the scope (`caseScope`) and the order (`caseListOrder`, number as the tie-break) of `GET /cases`. It reads the ordered numbers and finds the case in Go: one form for SQLite and PostgreSQL, no window function. With no `sort` and no `dir` the order is by number (own folder first with `subfolders=1`), so the MCP tool and other clients keep the old answer. (`subfolders=1` removed on 2026-12-17; `caseScope` is now `caseListScope`)
- A case that is not in the given list (it moved with "Move to folder…" while the address names the old folder, or a stale link) falls back to its own folder with the same sort. An archived case has `position` 0 (no arrows), as before.
- A bad `sort` or `dir` gives the 400 messages of the case list; a bad `folder` gives `Send folder as a folder ID, "none" or "all".`. A folder of another project gives an empty list, so the fallback applies.
- The nav of the arrows is "Cases of this list" (the list can be "All test cases").

## Folder order (2026-12-17, build decisions, the owner has not reviewed these)

- Folders show by name, A to Z, at each level of the tree, with no letter case and numbers as numbers ("Step 2" before "Step 10"). Before, they showed in the order they were made (`position`, max+1 at create). Folders have no manual reorder.
- The server sorts in Go (`sortFolderTree`, `x/text/collate` with `IgnoreCase` and `Numeric`), not in SQL, so SQLite and PostgreSQL give one order (SQLite `lower()` folds ASCII only, and the two sort text differently).
- The list is in tree order: a folder, then the folders inside it, depth first. So a flat list that shows a path ("Checkout › Cards") reads as the tree. Equal names go by the exact name, then by ID. A folder with a missing parent is a root; a folder in a loop of parents goes at the end, once.
- One rule for `GET /folders` (case and shared folders, MCP `list_folders`) and `caseFoldersOf` (search, quick search, the case list of a run). The screens keep the server order; the folder select of "Insert shared steps" no longer sorts by path on its own.
- `position` no longer orders a list. It stays in the table, is still written at create, and the backup still writes folders in its order (a parent before its children).

## Owner decision of 2026-12-17: no "Include subfolders"

- The owner removed "Include subfolders". A folder of the case list shows only the cases directly in it. The folder tree still counts the cases of the folders inside a folder.
- Removed: the switch above the table, the button "Include subfolders" of the empty state, the folder line under the title of a case of a folder inside, `subfolders` of `GET /cases`, of `GET /cases/{n}/neighbors` and of the MCP tool `list_cases`, and `sub` of the address of the case list and of a case.
- An old `subfolders=1` or `sub=1` is ignored, not refused, as any other unknown query value: an old script or link gets the own cases of the folder. The neighbors of a case of a folder inside fall back to the folder of the case.
- With no `sort`, the API order of a folder is by number again. The scope of the case list and of the neighbors is `caseListScope` (`cases.go`).
- A folder with no own cases but with cases in the folders inside it says "No cases directly in this folder", "The folders inside it have N cases. Open one in the folder list.", and "Write the first case" for a member who can write.
- To see a whole branch in one list, use the folder filter of the search page: it still includes the folders inside (`folders.inside` in `project_search.go`).
- Folder tags still apply to the cases of the folders inside (`folder_tags.go`), in search, run types and suggestions.
