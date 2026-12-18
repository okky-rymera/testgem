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

# Move a folder (2026-12-18)

The owner asked for a move of a folder in the screens, the API and MCP. The owner approved the screen plan in words (no canvas).

- The API: `PATCH /api/projects/{key}/folders/{id}` takes `parent_id` (into another folder of the same kind) or `no_parent: true` (to the top level), as `folder_id` and `no_folder` of a case move. Both at once are refused. With neither, the folder stays. The MCP tool is `update_folder` (its description starts with "Rename or move"): no new route, so no new MCP tool and no new token rule.
- The folders and the items inside the folder move with it. testgem refuses a move into the folder itself or into a folder inside it (422).
- The screens: "Move to folder…" in the menu ⋯ of a folder of cases opens the dialog "Move to folder" of a case (`MoveToFolderDialog`), with "Top level" in place of "No folder". The folder shows gray, with no folders inside it. Its current place is marked "Current". The message after the move has "Undo" (a move back). The tree opens the new place of the moved folder (`reveal` of `FolderTree`).

Build decisions (the owner has not reviewed these):

- A loop of parents would make each tree query of the server run forever (`folderTreeCases` and the other `with recursive` queries have no limit). So a move takes a lock of the project (`lockFolders`, an advisory lock on PostgreSQL; SQLite has one writer) before the check, and the check reads the saved moves of the others (read committed). Without the lock, two opposite moves at the same time (A into B, B into A) each lock their own row and wait for the other one (the foreign key of `parent_id`): PostgreSQL stops one as a deadlock after 1 s, with a server error in place of the reason. `TestMoveFolderOppositeMovesAtOnce` checks that one move is saved and the other gets its reason (422).
- The delete of a folder takes the same lock before its checks (found in the code review of 2026-12-18). Without it, on PostgreSQL, a folder that moves into the deleted folder after the checks goes with the delete: the definitions of the moved folder go even when a case mentions them, and the cases lose the folder preconditions with no new compare of their tests. Or the move fails with a server error. `TestMoveFolderIntoAFolderThatIsDeleted` checks that either the move is saved and the delete stops on the definition (409), or the delete is saved and the move is refused (422). Without the lock it failed in round 1 or 2 of 30, in both ways.
- Each other write that puts an item into a folder takes the same lock first, before any other lock of its transaction (the owner asked for it on 2026-12-18): a new folder in a folder, a new case, a case move, a move of many cases, a copy of a case, an AI draft into a folder, a new definition of a folder, a new shared step, a shared step move, a copy of a shared step. Before, a write that checked its folder before the delete and saved after it failed with a server error (an AI draft job failed, and its drafts were lost), and a case that went into the folder between the checks of the delete and the delete lost its folder with no new compare of its test. Now the write is saved before the delete, or it is refused after it (422; 404 for a definition; a copy and an AI draft go to no folder). The lock is first because the delete changes the rows of the items in its folders: a write that holds such a row and then waits for the lock would deadlock with it. `TestWriteIntoAFolderThatIsDeleted` and `TestAIDraftIntoAFolderThatIsDeleted` race each write with the delete, 30 times. Without the lock of one write, its part failed with a server error, most in round 0, each in 3 of 3 tries.
- Not changed: a write that changes a folder itself (its name, description, preconditions or tags) locks the folder row first, so a delete waits for it or it answers 404 after the delete. A case save that adds a mention of a definition of a folder that is deleted at the same time can probably still miss the check of the delete (not tested), as a mention can miss the delete of the definition itself. That is a gap of the definitions, older than this change.
- The cases in the folder get the preconditions and the tags of their new folders above. The move compares their tests again (`recheckFolderTree`), as a case move and a folder delete do.
- A link of a mention to a definition of a folder that is no longer above the text stays until the text is saved again. This is the rule of a case move (`definitions.md`).
- An open run keeps the preconditions and the definitions that it copied at its start. Its list of cases groups them by the folders as they are now (as after a case move).
- A move to the place where the folder is changes nothing and writes no line. Each move writes a line in the activity log ("Moved the folder Payment into the folder Shipping", "… to the top level"). A move is not in the History of the folder: that history has a restore for each line, and a move has its Undo in the message.
- A folder of shared steps moves only over the API and MCP: the list of shared steps shows its folders in one flat list, with no folders inside folders.
- Left out: drag and drop of a folder in the tree.
