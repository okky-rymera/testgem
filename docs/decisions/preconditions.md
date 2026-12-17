# Decisions: preconditions

Decisions about preconditions of cases and folders, and their marks in a run. Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-02 (owner confirmed): preconditions

- The owner approved the design (canvas version 82): "looks good. build it".
- A precondition is a state in one line ("The customer is signed in"). It can have setup steps: how a tester makes it true. A setup step is an action with an expected result, or a shared step, as a step of a case is.
- A folder of cases can have preconditions. Each case in the folder and in the folders inside it gets them.
- The own preconditions of a case and the ones from its folders look different. The ones from the folders are one closed line ("2 from the folders Checkout and Payment"). They never show as rows that look like steps.
- The setup steps open in a popup, not in a side panel.

- The folder heading (owner, 2026-12-02, canvas version 90): with no description and no precondition, "Add a description" and "Add a precondition" share one row. Both links are 13 px with a plus, smaller than the 14 px text that they add (`AddLink` in `Preconditions.tsx`; the shared steps folder uses it too). A click on "Add a description" opens the field in the place of the row, and "Add a precondition" goes to the next line. The heading of the list is "Preconditions" (14 px, semibold), not "Preconditions for each case". One hover background holds the whole line of a precondition: the text, the pencil, "N setup steps" and the icons (in the folder and in the case editor).

## Decisions made in the preconditions build (the owner has not reviewed these)

- Storage (`preconds.go`, migration `0028`): `case_version_preconds` and `case_version_setup_steps` for a case version, `folder_preconds` and `folder_setup_steps` for a folder. The migration makes one precondition of each line of the old text (a list mark at the start goes away), also in the copies of open runs and in the waiting AI proposals. The setup steps of a precondition are part of the case version: a change makes a version.
- Limits: 50 preconditions for a case or a folder, 500 characters for each. A precondition with setup steps and no text is refused. The limits are for new and changed preconditions only (`cleanPreconds` gets the stored list): a stored precondition of more than 500 characters, or a stored list of more than 50, still saves as it is, because the migration made them from the old text with no limit. A list can get shorter, but not longer. An empty line in the screen is a delete.
- The preconditions of a folder have no versions. The saves of one screen run one after the other, each on the newest list; a save finds its line by the text and setup steps that the person saw, not by its place, so a quick second delete does not hit another line (`placeOf` in `FolderPreconditions.tsx`). Each line saves on its own, as the name of the folder does (Enter or a click outside saves, Esc puts the old text back). A delete offers "Undo" in a message. The save sends the whole list with the count of changes that the screen read (`FolderUpdate.preconditions_rev`, `folders.preconds_rev`). When another member changed the list first, the save is refused (409). A tester, a lead or an admin changes them, as the name of the folder.
- Each change of the preconditions of a folder is kept (`folder_precond_changes`). Its summary and its lines match the lines by their text (`diffLines`), so a new first line is one added line. The History tab of each case in the folder or in a folder inside it shows it as a line "Folder · not a version", from the day the case was made (`GET …/cases/{n}/folder-changes`, `listCaseFolderChanges`, MCP tool `list_case_folder_changes`, 200 lines at most).
- A run copies the preconditions when it starts: the ones of the case first, then the ones of the folders (top folder first), each with the name of its folder, with the shared steps written out. A tester marks each one "met" or "not met" (`run_results.pre_marks`, one set of marks for each data row). No value in a save keeps the marks; `{}` removes them. A "not met" precondition shows a note and "Mark this case blocked" (or "Mark row N blocked"). The marks do not change the result by themselves.
- A shared step that a precondition of a folder uses cannot be deleted (409, with the names of the folders). "Used in" and the history of a case count the setup steps as a use. "Convert back to steps" writes the shared step out in the setup steps of the cases and of the folders too. In a folder, a `{name}` stays when each case in the folder (and in the folders inside it) has it as test data, and gets its default when no case has it; when only some cases have it, the convert is refused (409) with a case to fix (`folderWriteOutParams`). A secret `{name}` always stays.
- The model gets the preconditions of the folders of a case, with the ones of the case, in each AI task that reads a case (update, rating, acceptance check, "/" command, "Fill with AI"). A bug draft reads the copy of the run, so it gets them too, with the mark of each one that the tester marked "not met". A draft of new cases gets the preconditions of its folder with "do not repeat them". A draft of the AI has preconditions as texts, with no setup steps. "Update the case from the code" changes the own preconditions of a Gherkin case only (see the Background build below). In "Edit first", each line is one precondition, and a line that keeps its text keeps its setup steps.
- MCP: `update_folder` takes the preconditions. A folder description or a precondition that comes back unchanged with "[secret]" keeps its stored text (`mcpUnscrub`). Before, a folder description with "[secret]" was refused. A changed or new text with "[secret]" is still refused.
- The backup has the preconditions of each folder, and of each case version.

## Decisions from 2026-12-10 (owner confirmed): a shared step as a precondition

- The owner asked for a shortcut on the precondition list: "Add a shared step" next to "Add a precondition". The owner approved the design (canvas version 167, board "Preconditions · states", states F to J): "the design is ok. Let's do it".
- The line of such a precondition has the bullet, the icon of a shared step, the title as a link to the shared step, its ID and "N steps", which opens its lines below the line (as the shared step row of a list of steps). It has no pencil and no "setup steps" link: to change the text, change the shared step. The owner asked for the bullet and the icon, and for no box around the line.
- The owner decided to keep setup steps of plain preconditions. A shared step as a precondition is one more way, not a replacement.

## Decisions made in that build (the owner has not reviewed these)

- Storage (migration `0033`): a mark `shared_step` on `case_version_preconds` and `folder_preconds`, and the shared step as the one setup step of the precondition. So the delete check of a shared step, "Used in", "Convert back to steps", the run copy and the backup work as for a shared step in setup steps. A save with the mark and other setup steps than one shared step is refused (422).
- The text of such a precondition is the current title of the shared step, at each read (`loadPreconds`). The stored text is the title at the save; a save ignores the text that it gets. A new title shows in each case and folder with no new version, and the compare of a save sees no change.
- The run copy keeps the mark (`RunPrecondition.shared_step`). The run screen shows the icon, and "Show N steps" in place of "Show N setup steps".
- The model gets the line as "Title (a shared step)", with no lines. The history of a folder and the compare texts write "Title (shared step KEY-Sn)".
- "Convert back to steps" makes the precondition a plain one: the title is its text, and the lines are its setup steps.
- "Add a shared step" adds at the end of the list. The same shared step can be added more than one time: no rule stops it (not asked for).
- In a folder, the add saves at once, as each line does. The line shows only when the save is done, with "Saved" at the place that the save gave it (another save can run first). A failed add shows its message below the links, and the list stays. In a case, the add changes the draft, and "Save case" saves it.
- A new version of a shared step compares the test code again at once (`recheckShared`) for each case that has it as its own precondition, and for each case in a folder (or in a folder inside it) that has it. It also makes the search text of each case that has it as its own precondition again (`markSharedStale`). The search text has no folder preconditions.
- "Edit first" and the AI tasks match each line by its text (`withTexts`). A text that is in the old list two times keeps both old lines, in their order: the same shared step two times keeps both marks.
- The picker is the shared step picker of the case editor, with its own title ("Add a shared step as a precondition"), description and button ("Add precondition").

## Decisions from 2026-12-15 (owner confirmed): reorder

- The owner decided, by ask_user: a drag handle only, with no arrow buttons, on the preconditions (of a case and of a folder, plain lines and shared step lines), on the steps of each list of steps, and on the test data (the columns and the rows). The arrows "Move step N up/down" and the items "Move left" and "Move right" of the menu of a column are gone.

## Decisions made in that build (the owner has not reviewed these)

- No API change: the saves already write the lists in the order they get them (`position`), and `cleanPreconds` finds the stored lines by their text, so a move of a line over the old limits saves.
- Native HTML5 drag (as the project cards of `Projects.tsx`), no new library: `useReorder` and `moveItem` in `lib/reorder.ts`, `DragHandle`, `DropLine` and `MoveStatus` in `components/DragHandle.tsx`. A drag counts only in the list that it started in. The drop of a screenshot on a step is a drag of files, so the two do not clash.
- A drag-only control fails WCAG 2.2 AA 2.5.7 (dragging movements). So the handle is also a button: a click, Enter or Space opens a menu with "Move up", "Move down", "Move to top", "Move to bottom" ("left", "right", "start", "end" for a column). The menu opens on a click, not on a press, because a press starts the drag. After a move the focus is on the handle at the new place, and a polite live region says the new place (no role "status": the "Saving…" of a line has it).
- The handle shows on hover and on focus in the item, and always on a touch screen. A list of one item has no handle. A viewer, a past version and a linked data set have none. The steps keep their places while a screenshot uploads (the upload follows the place).
- Case: a move changes the draft; "Save case" makes a version. The compare of two versions stays by place, as for the steps: a swap shows as two changed lines.
- Folder: a move saves at once. The new order shows at once with "Saving…" on the moved line, then "Saved"; the handles and the lines wait until the save ends. A failed save puts the saved order back and shows the error. The move finds its two lines by what the person saw (`found`), so a list that another save changed first gives the 409 message.
- The history of a folder change calls a line that left one place and came back the same at another place "moved", not "added" and "removed" (`lineChanges` in `preconds.go`): the summary says "moved N", and the line is "Precondition 3 → 1" with the text, shown with a "Moved" pill in the History tab.
- An open run keeps its copy of the preconditions, so its marks (by place in that copy) stay right. A new run gets the new order.

## Decisions of 2026-12-15 (owner asked: folder preconditions first)

- The preconditions of the folders come first, the top folder first, then the own ones: in a case, in a folder (the folders above it), and in a new run (owner chose "Editor and new runs"). This changes the run order of the build above for new runs. A run made before keeps its order and its marks (`pre_marks` are keyed by the place in each run's own copy).
- They stay one closed line, now above the own lines (not reviewed by the owner): they never show as rows that look like steps, and a long folder list would push the own lines that a person edits far down. Open, the lines are muted, each with its folder name at the right edge, with no edit and no delete.
- The line says "N from the folder X" or "N from the folders A and B", with no "more": it comes first now.
- The Gherkin compare (`casePres`, in any order) and the AI prompt lines (`modelPreconds`) keep their order (own, then folders): the task did not ask for them, and a compare change needs a `compareRule` bump.

## Decisions of 2026-12-16 (owner asked): compact lines with an icon

- Each precondition (own, of a folder, a shared step, a new one that saves) is one compact line with the rhythm of the definitions (`DefinitionLines`): the icon, the text, `py-1`, `gap-0.5` between the lines, `text-sm leading-normal`, and a hover background across the full width.
- The cause of the indent in the owner's screenshot: in a list of 2 or more lines that a person can edit, each line started with the drag handle (28 px and a 4 px gap). It was hidden at rest, but it kept its room, so the own lines started 32 px to the right of the line "N from the folder X" and of the folder lines.
- The handle now shows in the place of the icon (on hover, on focus, on a touch screen, and with its spinner while a new order saves), placed absolutely over the icon, so it takes no room (not reviewed by the owner). This is the pattern of Asana, ClickUp and Things. Not a handle in a gutter outside the column (Notion): the case editor column has only 24 px of padding on a narrow screen, and on a touch screen the handle always shows.
- The bullet dot is replaced by a muted `CircleCheck` (14 px), the size and place of the `BookText` icon of a definition: a precondition is a state that a run marks met or not met. A shared step has the same icon, then its blue `Repeat2` icon (the reviewer asked for the check icon on it too, 2026-12-16); its open lines are indented, their numbers under its title. This replaces the "bullet and the icon" of the shared step line of 2026-12-10. The popup of the setup steps shows the same icon before the text.
- The lines of a viewer and of the folders get the same full-width row and hover as the lines that a person edits, so every line starts at one left edge. The open field keeps the icon and the text at their place.
- The run page and Preview run do not change: they never had the dot (each precondition is a box with "Met" and "Not met").

## The add links of a folder with inherited preconditions (2026-12-18, owner asked)

- A folder with no own precondition that shows the ones of the folders above it ("N from the folder …" under the title Preconditions) has "Add a precondition" and "Add a shared step" on the right of that title, as the case editor does, not in the folder heading. With no precondition at all (none own, none above), they stay in the folder heading.
- One helper, `preconditionsAbove` (`helpers.ts`), gives the lines of the folders above to both places (`Cases.tsx` for the heading, `FolderPreconditions.tsx` for the title), so they cannot disagree.
- "Add a tag" in the heading and `FolderTags inHeading` keep their old rule (no own precondition), so the tags do not move.
