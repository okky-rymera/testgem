# Decisions: definitions and mentions

## The problem (2026-12-14)

The case WWP-TC246 on the live install used short names such as "Variable R" and "Product N". Their meaning was only in the preconditions, so a tester had to read the preconditions again for each step. A full name, such as "Variable product with only 1 variation that has a wholesale price", made each step long. The owner also saw that the case put all checks into the expected results of one step. With good test data, each check is a step, and the data columns are short names (Product, Price range state, Wholesale price range state).

## Owner decisions of 2026-12-14

- A definition is a name with a text, for example "Variable product, all wholesale" with its variations and prices. It is an object that the tests need.
- A definition belongs to the project, to a folder of cases, or to one case. "Global" means the project, not the install.
- A step mentions a definition, with autocomplete. The syntax is `[[name]]` (recommended by Claude, accepted by the owner).
- The names are unique in each place. A deeper place takes the place of a higher one with the same name: the case, then the folder, then the project.
- In a run, a mention is a link. A hover or a click shows the definition.
- In a run, the name of a folder or case definition has its place after it, so that two definitions with one name stay apart. The owner gave the example "Simple product - F-123" and "Simple product - TC-123". The built form is "Simple product – CHK-F123" and "Simple product – CHK-TC123", with the full IDs.
- A folder has an ID, `KEY-Fn` (n is the ID of the folder in the database). The folder screen shows it, as the case editor shows the ID of a case.
- A mention is linked to the definition, not only to the name. A rename changes each mention.
- The MCP tools know the definitions.
- Accepted suggestions of Claude: the name "Definitions", the list "Definitions" of the row at the top of a run (removed on 2026-12-16, see below), a history of each definition (as the history of a folder), no delete while a text mentions the definition, and a run copies the definitions when it starts.
- Later, not built: an automation can make the objects that a case mentions before the test runs.

## Build decisions (the owner has not reviewed these)

Data (migration 0037, in both folders):

- `definitions`: the project, a folder (`folder_id`) or a case (`case_id`), the name, the text (`body`), and who changed it and when. A unique index on the lower-case name in the project and in each folder. A case keeps its names unique in its save. The save of a project or folder definition also compares the names as a mention does (`defNameUsed`), because SQLite makes only the letters A to Z small in the index: without it, "Über Konto" and "über Konto" both went in (code review, 2026-12-14).
- `case_version_defs`: the definitions of each version of a case (ID, name and text, in their order). A case definition is part of the case: "Save case" saves it and makes a version, as with the preconditions.
- `definition_mentions`: which definition each text owner mentions. An owner is a version of a case, a folder (its preconditions and setup steps), a version of a shared step, or a data set.
- `definition_changes`: the history of a project or folder definition (name and text after each save).

Mentions:

- The text keeps the name: `[[Simple product]]`. The link table holds the IDs. Reason: the text stays readable in the API, in the MCP tools, in the AI prompts and in a backup. An ID in the text would need a rewrite on each read.
- At a save, testgem links each mention: first the own definitions of the case, then the folders (the nearest first), then the project. A former name of a definition (from its history) still finds it, and the save writes the current name. An unknown name stays as text, with no link.
- A rename of a project or folder definition writes the new name in each linked text: the steps, setup steps, preconditions and rows of each version of a case (also old versions), the preconditions and setup steps of the folders, each version of a shared step, and the rows of the data sets. It makes no new version. A changed current case gets the code compare again and a stale embedding.
- A new definition of a folder (or a rename to a name) takes the links of a farther definition with that name at once, in the current versions of the cases of the folder and the folders inside it, and in those folders (`takeOverMentions`). Reason: the owner rule "the deeper level overrides". Old versions keep their links.
- Other links stay until their text is saved again: a mention of a name with no definition yet, and a case that moves to another folder (it keeps the link to a definition of the old folder until its next save).
- A rename is refused when a current text that mentions the definition would find another, nearer definition with the new name (`renameCollision`). Reason: the owner asked that a rename keeps each mention on its definition.
- A shared step and a data set are for many cases. They link to definitions of the project only.
- The default value of a parameter of a shared step can mention a definition, as a line can: the save links it, a rename changes it, and a run gives it the run name. Before, a run showed it in amber (code review, 2026-12-14).
- "Make reusable" of the test data of a case refuses rows that mention a definition of the case or of a folder, and names them: the data set would link them to no definition, or to a project definition with the same name (code review, 2026-12-14). Its test found an older bug: the form of the name dialog is inside the form of the case, so "Make data set" also saved a case with changes, and the answer of that save put back the case without the data set. The name dialog now stops its submit, as the other dialogs of the case editor do.
- A case save that has two definitions with one ID makes the second one a new definition. Before, both wrote the same row, and one text was lost. Only an API client can send this (code review, 2026-12-14).
- The text of a definition is plain text. It can hold no mentions.
- The editor of a case renames the mentions of the draft when a definition of the case gets a new name (as with a parameter).
- The compare of test code with the case steps ignores the brackets of a mention (`compareRule` 3).

Runs:

- When a run adds a case, it reads the links of the case version, its shared steps, the folders of its preconditions and its data set. Each mention gets the name of the run ("Simple product – CHK-F12"), and the definitions go into the copy of the case (`definitions` of the run item). A later change to a definition does not change an open run.
- The run page shows a mention as a button. A click opens the definition; the pointer on it for 0.3 s opens it too, and it closes when the pointer leaves. Esc closes it. The part "Definitions" above the preconditions and the steps listed each definition of the row; the owner removed it on 2026-12-16 (see below).
- A mention that the run cannot find shows in amber.

Rights:

- A tester can make and change definitions of the project and of folders, as with shared steps. Only a lead or an admin can delete a definition of the project. A tester can delete a definition of a folder.
- A delete is refused while a text mentions the definition. The message names the places.
- The delete of a folder takes its definitions (and the ones of the folders inside it) with it. It is refused while a case, a shared step or a data set mentions one of them (`folderDefsInUse`). Before this check, the database cascade removed them with no question.

API and MCP:

- Routes: `GET/POST /api/projects/{key}/definitions` (`?folder=`, `?case=` or `?all=true`), `GET/PUT/DELETE /api/projects/{key}/definitions/{id}`. MCP tools: `list_definitions`, `get_definition`, `create_definition`, `save_definition`, `delete_definition`. The MCP instructions explain the levels and the `[[name]]` syntax. `get_case` and `save_case` carry the definitions of a case; no `definitions` in a save keeps them.
- Over an API token, the secret values in a definition text are hidden, as in other text.
- The backup of a project holds the definitions of the project and of the folders. The definitions of a case are in its versions.
- A bug report from a run (the draft, and the GitHub issue) has the mentions as plain names, and a part "Definitions" with the text of each definition that the row mentions. A reader of the issue sees no run.
- "Convert back to steps" of a shared step writes the lines into the cases. Their mentions then link as a save of the case links them (the case first).
- The case editor and a folder list the definitions by name only, with the place tag for a definition of another place. A click opens the text (owner, 2026-12-14).
- The placeholder of the dialog is a general example ("Admin user"), not a shop product (owner, 2026-12-14).
- A step field that is not in use shows each `[[name]]` in the colours of the run, with the same letters and brackets (owner: "keep the text the same with [[]], make sure there's no jump"). How: a copy of the text with the colours lies in the same grid cell as the field, with the padding, border and font of the field; the text of the field is clear. With the focus, the copy goes away and the field shows its own text. No rich text editor: it would change each step field and add a package.
- In a field that is not in use, the pointer on a mention for 0.3 s shows its definition in a card (as in a run; above the pointer since 2026-12-16, see the last entry); the card does not take the focus, stays while the pointer is on the name or the card, and closes with Esc. A click on the plain text starts the edit where it was clicked. A click on a mention starts the edit with the cursor in the name and opens the list, with that definition first (owner, 2026-12-14).
- When the cursor is in a whole mention, a pick from the list takes the place of the whole mention. Before, a click in `[[Order payload]]` opened the list for `[[Order pay` only, and a pick left `load]]` behind (bug that the owner found). The list opens for a whole mention on a click or on typing in it, not when the arrow keys move the cursor into it (Enter must still add a line there). Esc closes it until the cursor goes to another mention.
- Details that parse as a JSON object or list show as a tree, in each place that shows details (the run popup, the run list, the definition page, the read dialog). There is no type field: testgem looks at the text (owner, 2026-12-14). The tree shows the top keys; each object and list inside opens on its own; "Open all" and "Close all". The dialog says when the text is JSON, and says when it starts as JSON but does not parse (after the field is left). The `[[` list shows "JSON · " and the top keys in place of the first line.
- A mention can point to one value of JSON details: `[[Order.total]]`, `[[Order.items.0.price]]` (owner asked, 2026-12-14). Build decisions:
  - A dot separates the keys. A list item has its number from 0. There is no `items[0]` form: a mention can hold no `[` or `]`. A key with a dot in it cannot be reached.
  - A mention finds the whole text as a name first, then the longest name before a dot (`splitMention` on the server, `findMention` on the screens). So a name with a dot ("v2.0 plan") still finds its definition. A new definition named `Order.total` takes the mention `[[Order.total]]` at the next save of the text, as with any new name. The current names come first; a former name (with or without keys) finds a definition only when no current name does.
  - The keys stay as they are written. JSON keys are case-sensitive, so `[[Order.Total]]` does not find `total`. The name gets the letters of the definition, as before.
  - The link is to the definition. testgem does not check the keys at a save: the details can change later. A key that the details do not have is a display state: amber in the field and in the run, and the card says "“Order” has no key “x”." with the whole definition below it.
  - A rename keeps the keys: `[[Old.total]]` becomes `[[New.total]]`. The rename finds the definition of each mention with the same rule, with the names of the other definitions that the text mentions: when the text also mentions a definition "Old.note", `[[Old.note]]` and `[[Old.note.x]]` stay. The case editor does the same for a definition of the case.
  - A run copies the mention with the run name and the keys (`[[Order – CHK-F3.total]]`). The run shows "Order – CHK-F3 › total", and its popup shows the value: a text or a number as it is, an object or a list as a tree. The popup of a key that is there also has a closed "Show the whole definition" (since 2026-12-16; before, the list "Definitions" of the run showed it).
  - The step text of a run shows the name and the key, not the value (owner, 2026-12-14). The value in place of the mention (for a text or a number; the name for an object or a list) was built and then taken out by the owner: "show only the name for now".
  - In a field, a dot after the name of a JSON definition lists the keys at that place, each on one line with its value (`{3 keys}`, `[2 items]` for an object or a list), then the definition names that match. Up to 50 keys; the list scrolls. A pick inserts the whole path. A click on a mention of a key lists the keys with that key first. A dot after a text, a number or details that are not JSON says that it has no keys.
  - The model and the MCP tools are told about the form.
- The read dialog of a definition has a height limit (60 % of the screen, 520 px at most) and scrolls inside. Before, a long text pushed the Close button off the screen.
- Not changed: the AI inbox, the case history and the shared step picker show the `[[name]]` text as it is. The read views of preconditions and of a shared step show a mention as a small tag.

AI:

- The model gets the definitions that a case can mention (at most 40, each text cut to 200 characters) with the preconditions, in each task that sends a case (steps, rows, acceptance criteria, case review, automation rating), and in the drafts of new cases into a folder. A rule of the prompt says it can mention one with `[[its exact name]]` and must not make one up.

Screens:

- A page "Definitions" in the project menu, below "Shared steps": a list at the left with a search and a tag for the place, and the open definition at the right with its text, "Used in" and "History".
- A folder of cases shows its ID above its name, and its own definitions below its preconditions. (Until 2026-12-15 it also showed the definitions of the folders above and of the project in one closed line. See the owner decision below.)
- A case has the part "Definitions" below its preconditions, with the same parts. A mention with no definition gives an amber note with "Create definition".
- Typing `[[` in a step, a precondition or a data value opens a list of the definitions that the text can use, with a tag for the place. It uses the pattern of a combobox (the focus stays in the field, `aria-activedescendant`).
- The quick search and the search page find a folder by its ID (`CHK-F12` or `F12`).
- The folders of shared steps show no ID: no text mentions them.

## Owner decision of 2026-12-15

- The part "Definitions" of a case and of a folder lists only its own definitions. The closed line with the definitions of the folders above and of the project is removed. Reason (owner): the `[[` list in a step, a precondition and a data value already offers them.
- The part "Definitions" is above the part "Preconditions", in a case and in a folder of cases (owner). In the folder heading, "Add a definition" is before "Add a precondition".
- A mention in a step, a data value, a precondition and a line of a shared step shows as a tag with a book and the name, with no brackets (owner). The pointer on a tag opens the card of its definition everywhere, also in a precondition (owner).

## Build decisions of 2026-12-15 (the owner has not reviewed these)

- A step field and a data value keep the brackets of a mention in the copy over the field, with no colour: the book is in the room of `[[`, and the name moves right (a CSS move that takes no room) into the room of `]]`. So the lines wrap at the same words at rest and while you type, and nothing moves when the field takes the focus. A browser test checks the size of the field.
- A folder heading has "Add a definition" while the folder has no own definition, also when the folder has preconditions. Before, it was below the preconditions. Now nothing moves when the first precondition opens.
- A folder with only preconditions of the folders above shows the title "Preconditions" above their closed line: below the part Definitions, the line needs its title.
- A mention in a precondition of a folder above (in a case, in a folder inside it, and in its setup steps) finds the definitions of that folder and the folders above it, not the ones of the case or of the nearer folder (`folderMentionOptions`).
- A line of a shared step in a case shows its mentions as tags, with the definitions of the project only: a shared step can mention only those.
- A member who can only read a case sees the tags and their cards in steps and data values, with no `[[` list.
- A tag whose name wraps to the next line in a step field or a data value has no book and does not move: the move would push its first line past the text. The brackets keep their room as space around it. (Code review of 2026-12-15.)
- Until the definitions of a text are there (or when their load fails), a mention at rest is a blue tag with no card, and a step field shows its own text. Before, a name showed in amber as "no definition". (Code review of 2026-12-15.)
- A click in the card of a mention stays in the card: it does not open the precondition line around the mention for edit. (Code review of 2026-12-15.)
- A line of a shared step finds the definitions of the project from the whole list (`projectOptions`), not from the options of the case: there a definition of the case with the same name takes the place of the one of the project. (Code review of 2026-12-15.)
- The shared step page loads the definitions of the project also for a member who can only read it, for the tags and their cards.

## Placeholder colours (2026-12-15, the owner has not reviewed these)

- A `{name}` in a step field at rest is green when the case (or shared step) has a parameter with that key, and amber when it has none, in the same copy over the field as the mentions. The copy keeps the braces and has only a background, a text colour and a ring (no padding, no mono font, no move), so it wraps at the same letters as the field.
- The card of the parameter is in the same change as the colours: the colour needs the card to explain it. It opens and closes as the card of a mention (one `HoverCard` for both). It shows the type and the value in each row (up to 10, then a count; a secret shows `•••`), "Edit in Test data" (the focus goes to the menu of the column; "Show in Test data" for a member who cannot change the case, and the section takes the focus), and for a missing name "Add parameter", which opens the same dialog as the amber "Create parameter" note.
- `ParamContext` (`ParamProvider`) is only around the Preconditions and the Steps of a case, and the steps of the shared step editor in edit. In the Preconditions it reaches the setup steps of a precondition of the case, not the precondition line at rest (TextChips, always green, no card). Inside the Setup steps dialog the card has no link to the test data (`onShow` unset): the dialog keeps the focus, so the link could not move it to the test data behind. A data value, a precondition of a folder and its setup steps, the EditFirstDialog and the run page keep plain text: they have no parameters of their own.
- In the shared step editor each `{name}` of the steps is a parameter by construction, so it is always green. Its card shows the default, and "Edit in Parameters" focuses its default field.
- A click on a placeholder puts the caret at that letter and opens no list.
- The split of a text into text, mentions and placeholders is `web/src/lib/textParts.ts`, a file with no imports. The web app has no unit test runner, so its unit tests are in a browser test file with no page (`e2e/tests/12-placeholders.spec.ts`), which imports it as `e2e/tests/lib.ts` imports the API types. `placeholders()` of `helpers.ts` and `TextChips` use its pattern.

## Owner feedback (2026-12-16): no list of definitions in a run

- The run page and "Preview run" have no part "Definitions" any more. Reason (owner): a tester can point at or click each mention in a precondition or a step to see its details, so the list repeats them.
- So that no detail is lost: the card of a whole mention shows the whole text (it scrolls); the card of a key that is there shows the value, then a closed "Show the whole definition" (native `<details>`, as the old "Show details") with the whole definition; the card of a key that is not there already shows the whole definition below the note.
- The server keeps the run copy unchanged: the cards read `definitions` of the run item, and the bug report of a run lists them.
- A name with no definition in a run stays the amber text `[[Ghost]]`, with its brackets, so the tester sees that it is not a definition yet (reviewer, 2026-12-16: an amber tag with the icon, as in the case editor, was built and then reverted).

## The place of the hover cards (2026-12-16, task, not reviewed by the owner)

- The card of a mention and of a parameter (`HoverCard` of `Mentions.tsx`), and the definition popup of a run and of Preview run (`RunMentions.tsx`), open above the pointer, centered on its x, with a 6 px gap. Before, they opened below the text, aligned to its start, and covered the lines that the person reads next.
- The x is the place of the pointer when the 0.3 s wait ends, not where it entered: the entry point is the edge of the text. The card does not follow the pointer after it opens, so the pointer can move into it.
- The anchor is a Radix virtual anchor (`Popover.Anchor virtualRef`) from `textAnchor` of `helpers.ts`: a 0-width box on the line of the text under the pointer. It keeps its place in the element and reads the live line box, so the card moves with its text when the page scrolls. In the case editor, a tag on two lines puts the card above the line under the pointer (a run mention is a button, one box, so its card is above its top).
- Near the top of the window the card flips below the line; near a side it shifts to stay 8 px inside (the default collision handling of Radix).
- In a run, a click or a key opens the popup centered above the mention (no pointer place). A click on a popup that the pointer opened keeps it where it is.
- The card has its own colour names `hover-card` and `hover-card-border` (`index.css`), and a large shadow (`shadow-xl`), so it stands out from a white page (reviewer, 2026-12-16). In light, a warm tint (#F7F6F2) and a firm edge (#BDBCB5); in dark, the background of a popover (#202127) and the edge of an input (#40434C; before, the edge was --border #30323A).

## Categories (2026-12-17)

The problem (owner): a name such as "Simple – wholesale" or "save10" does not say what the object is. In the steps, the sentence says it ("the product [[Simple – wholesale]]"), but the lists do not.

Owner decisions of 2026-12-17:

- A definition has an optional category. A person types any word. testgem has no predefined categories.
- A mention shows the category in the step: `Add the [[Product: Simple – wholesale]]`. When the category changes, the text changes too.
- The update changes no data: the definitions that exist have no category, and their steps stay as they are. The owner sets the categories later.
- The category is better than the type in the title (compared on request): a title rule is not followed (3 of the 13 live definitions had the type in the name), and it gives no groups.

Build decisions (the owner has not reviewed these):

- Migration 0038: the column `category` in `definitions`, `case_version_defs` and `definition_changes`. "" is no category.
- The label of a definition is "Category: name", or the name alone (`defLabel`, server and screens). A stored mention that is linked always has the label. So a new, changed or removed category is a rename of the label: it uses `renameMentions`, with no new version of a case. It also changes the old versions, as a rename does.
- The label is in the text, not only on the screen. Reason: a field at rest and in use must have the same letters (owner rule: no jump), and the API, the AI and the bug report show it too.
- What a mention finds: first a label (the nearest place first), then a name alone (for a definition with a category), then a former label or name. The save writes the label. The label comes first in all places, so the next save of a linked text never moves its link to a nearer definition that has the name alone.
- "The deeper place takes the place of the higher one" compares the labels: a folder definition "Gift: Mug" does not take the place of "Product: Mug" of the project.
- A name is still used one time in each place, also with another category: the name alone finds it. A label is used one time too ("A: B" is also "B" in the category "A").
- A category has 40 characters at most and no `[`, `]` or `:`. A mention can have 300 characters (before: 200), so that a category does not break a long path.
- One word is one category in any letter case: "product" becomes "Product" when another definition of the project or its folders has that one. Over the API, the letters of the category can change on the definition itself.
- `category` in `save_definition` and `PUT /definitions/{id}`: no value keeps the category, "" removes it. An older client does not remove it by accident. In the definitions of a case (`save_case`), no value is no category, as for each other field of the content.
- The compare of test code with the steps does not count a colon before a space (`compareRule` 4): `[[Product: Blue mug]]` is "product Blue mug" in the test. A new category can make a step with "the product [[…]]" differ from its test, as a rename can.
- The Definitions page has one group for each category in the order of the alphabet, and "No category" last. With no category in use, the list has no groups. The place tag stays; a long one goes below the name (before, it squeezed the name).
- The category field is a select box with a filter (`CategorySelect`). A click opens the categories at the width of the box, with a filter field at the top, "No category" first and "Add a new category" last; with a text, the last line adds that text. Reason (owner, 2026-12-17): the native list of suggestions of the browser (`datalist`, built first) had its own look and width and no line to add one. It offers the categories of the project, its folders and the open case, not the ones of other cases.
- The title of a group on the Definitions page has the small gray section label of the main menu and the help topics, with the count at the right. Reason (owner, 2026-12-17): the first titles looked like definitions.
- "Create definition" for `[[Product: Mug]]` fills in the category when a definition has that category.
- A name alone does not find a definition whose label a nearer definition has: the next save would move the link. (Code review, 2026-12-17.)
- A save that gives an own definition of a case a new name or category keeps its mentions in each text that comes back as it was (`keepOwnMentions`, in the save and in the preview). Without it, an API client that changed "Mug" to the category "Product" moved `[[Mug]]` to a definition "Mug" of the project. A text that changed is the choice of the person. (Code review, 2026-12-17.)
- The history of a case has its own line for the category. So "Product: Mug" to "Mug" in the category "Product" is a change, and the save makes a version. (Code review, 2026-12-17.)
- After "Add a new category", the list shows only the same word, so Enter adds the typed word. The marked line of the list is kept by its value, not by its place, because the categories can load while the list is open. (Code review, 2026-12-17.)
- Not built: rename a category in all its definitions at once. Each definition changes on its own.

## The Definitions page lists the project only (owner, 2026-12-18)

- The page Definitions lists only the definitions of the project. A definition of a folder shows in its folder only. Reason (owner): the folder definitions on that page looked out of place ("weird").
- The list has no place tag any more: each row is a definition of the project.
- The API and MCP do not change: `GET /definitions?all=true` and `list_definitions` with "all" still give the folder definitions too. The category select of the definition dialog still offers the categories of the folders.
- An old link `?id=` to a folder definition still opens it, with "A definition of the folder …" and a link to the folder. No screen makes such a link.
- "Used in" and "History" of a folder definition were only on this page. They are now in the dialog of the definition in its folder (owner chose it on 2026-12-18, after a code review found the loss): two closed parts with their counts, below the fields, in the dialog to change it and in the dialog to read it. Each list scrolls inside (160 px at most), so the buttons stay on the screen.
- A delete that a mention refuses opens "Used in" and loads it again. Reason: the message of the server names 3 places at most ("… and 2 more").
- `UseLink`, `DefinitionUses` and `DefinitionHistory` moved from the page to `components/Definitions.tsx`, so the page and the dialog show the same lines.
