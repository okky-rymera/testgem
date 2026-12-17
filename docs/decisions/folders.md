# The history of a folder (2026-12-17)

The owner approved the small history in words (no canvas): keep each change of the name and the description, with a restore.

- The table `folder_text_changes` has one row for each field that a save changed: the text before, the text after, the member and the time. The text before the first change is in its row, so a folder that is older than the table loses nothing. A save with no change makes no row.
- The history shows the changes of the preconditions too (`folder_precond_changes`, which was there before). They have no restore. The changes of the tags are only in the activity log, as before.
- A restore puts back the text from before the change. It is a new change, so a person can undo it, and it asks for no confirmation.
- A change of the name or the description is in the activity log now. Before, it was not.
- The history of a deleted folder is gone with the folder.

Build decisions (the owner has not reviewed these):

- "History" is in the menu ⋯ of a folder, for folders of cases and of shared steps. A viewer has no such menu, so a viewer does not see it on the screen; the API gives it to a viewer.
- The list gives the newest 200 changes, with no description text (`GET /folders/{id}/changes`). A click on a change loads its lines (`GET /folders/{id}/changes/{change}`), with 2 lines around each change.
- The compare of two texts first takes off the lines that are the same at the start and the end. When more than 1,000,000 pairs of lines are left, it shows all old lines as removed and all new ones as added (`maxDiffCells`): the compare keeps a number for each pair, and a description can have 10,000 lines.
- The history ignores Windows line ends (`plainLines`): a program can save them, and a browser sends the same text with plain ones, so each line would show as changed. A save that changes only the line ends changes nothing. The stored text keeps the line ends that it came with, because a secret value in it is found by its exact text.
- The code is in `folder_history.go` and `FolderHistory.tsx`. `Changes.tsx` came out of the History tab of a case, so that both use it.
