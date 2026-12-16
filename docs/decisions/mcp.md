# Decisions: mcp

Decisions about the MCP server, secret values over MCP, and step screenshots over MCP (upload links). Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-01 (owner confirmed): the MCP server

- testgem is an MCP server, so that an outside AI tool (for example Claude Code) can analyze, find duplicates, improve and write cases. It reuses the API: each tool is one API route, with the same behavior. testgem has no duplicate finder of its own; the outside AI reads the cases and decides.
- Test work only: projects, groups, folders, cases, shared steps, data sets, run types, runs, the AI inbox, and the tasks of the AI of testgem. Not offered: admin work (members, the AI key, the GitHub token, security, the audit log, API tokens, members of a project, backup, delete of a project), sign-in, personal settings, files, and the Playwright report. (Since 2026-12-04 the owner asked for one exception: an AI tool can add a step screenshot with a one-time upload link. See the decisions of 2026-12-04 below.)
- Secret values are always hidden over MCP, also for a tester or a lead token (`hideSecrets`): the mask "•••" in place of a secret test data value, as for a viewer (also in the answer of a save: `writeShared`, `writeDataSet`), and "[secret]" for a secret value in the free text of the answer (`scrubJSON`). IDs, keys, dates, roles, states, commit hashes and links stay as they are (`plainField`), so that a value such as "2026" does not change the dates. A test data value is always free text, also in a column with a name such as "email" or "status" (`namedByUser`). A save with the mask keeps the real value.
- save_case, save_shared_step, save_data_set and update_folder (since 2026-12-02: the description and the preconditions) put the stored text back where a text came back unchanged with "[secret]" (`mcpUnscrub`; steps match by place, rows by row key). A changed or new text with "[secret]" is refused, and so is each other write that holds "[secret]" (also in an escaped form). Two values of a list (tags, options) that show the same text get their stored values in their order when all of them came back; when only some came back, the save is refused (`unscrubList`). The content of a shared step inside a case (`steps[].shared`) is removed from each input before the check, because the server ignores it, and so are the name, type and size of a step screenshot (`dropIgnored`).
- A mask "•••" with no stored value to keep is refused, for each member and for the MCP server (`keepSecrets`, `keepSharedSecrets`): a new row, a new parameter, a parameter with a new name, a new case, data set or shared step. Before, such a save emptied the value with no word. A shared step now keeps its secret default when the mask comes back. (Built with the MCP server; the owner has not reviewed this rule.)
- The AI tool can type a new secret value, but it never reads one.

## Decisions from 2026-12-04 (owner confirmed): screenshots over MCP

- The owner asked that an AI tool can add step screenshots over MCP ("let's build the mcp"), after research of how MCP servers take files (2026-12-04). MCP tool inputs are JSON only. A picture as base64 text costs the model tens of thousands of tokens and breaks files (Box). The official MCP file extension (`io.modelcontextprotocol/files`) is an experimental draft, and Claude sends files only to connectors of the Connectors Directory, so a testgem on its own server cannot use it. The usual way (Box, monday.com, FutureSearch, Browserless) is a one-time upload link that the agent sends the file to with curl. testgem does this.

## Decisions made in the upload link build (the owner has not reviewed these)

- The MCP tool `get_screenshot_upload_link` runs `POST …/step-images/links` (a tester, a lead or an admin). The answer (`StepImageLink`) has the link, its end, the largest size and a curl command. The AI tool sends the picture to the link (`POST /api/step-image-uploads/{token}`, a form with the field "file"), and gets the screenshot with its ID. Then it saves the step with `"image": {"id": …}` through save_case, save_shared_step or update_folder. The upload route is in `mcpNotOffered`.
- The link is the sign-in of the upload route: no session, no API token. It holds a claim that `secret.Box` seals (AES-GCM, so nobody can make or change one): the purpose, the project, the member, the ID of the new picture and the end. testgem stores nothing for a link. The ID in the claim makes the link single-use: a second upload finds the row or the file of that ID (409). A file that is not a picture does not use the link.
- A link works for 15 minutes (`uploadLinkLife`). The upload checks again that the member is on and can still add screenshots in the project (403), because the role can change after the link was made. It checks the link before it reads the file. The same picture rules as the screens: PNG, JPEG, GIF or WebP of 10 MB or less, the type from the bytes. A picture that no save uses goes away after 24 hours, as for the screens.
- A deleted API token does not stop a link that it made before (15 minutes at most).
- The link uses `TESTGEM_PUBLIC_URL`. The answer fields `url` and `command` are plain fields of the MCP scrub: a secret value in the address does not change the link.
- The screenshots of a run (files of a result) still have no MCP tool.

## Folder description as Markdown (2026-12-15, build decisions, the owner has not reviewed these)

- A folder description is Markdown. The tool texts of `create_folder`, `update_folder`, `list_folders` and `search_project`, and the instructions (a "Folders:" part), say so, so an outside AI tool writes formatted text on purpose. `list_folders` and the folder tools take and give the raw Markdown; `search_project` gives the text without the marks. No new tool or route. The secret rules are the same: they work on the raw text, and the search hides the secret values before it strips the marks, so a secret with a Markdown character (`P*ss_w0rd!`) stays "[secret]", and its stripped form finds nothing.

## The cases of a run (2026-12-16, build decisions, the owner has not reviewed these)

- `list_run_items` gives the cases of a run with no steps, and `get_run_item` gives one of them in full. For a large run they cost an AI tool much less than `get_run`, which did not change.
- `save_result` takes only the fields to change and keeps the others (2026-12-17). Before, each call replaced the note and the step marks.
