package server

// The tools of the MCP server (mcp.go). Each tool is one route of server.go.
// A route that is not a tool must be in mcpNotOffered with the reason. A test
// walks the router and fails for a route that is in neither list.

import (
	"net/http"
	"slices"

	"github.com/testgem/testgem/internal/api"
)

const mcpInstructions = `testgem is a test management app. These tools act as the member who owns the API token, with the role of that member.

IDs:
- A project has a short key, for example CHK. Each tool of a project takes the key as "project".
- Cases are KEY-TCn (CHK-TC12) and shared steps are KEY-Sn (CHK-S3). The tools take the number n. Old case IDs (CHK-12) name the same case.
- A Playwright test or a Gherkin scenario points to its case with the tag @KEY-TCn (@CHK-TC12), or @KEY-TCn:2 for data row 2.

Cases:
- get_case gives the full case with its version. save_case replaces the full content and needs "base_version": the version that get_case gave. testgem refuses the save when the case has a newer version.
- Each save makes a new version. A save with no change makes no version. restore_case_version adds a version with old content.
- A step has "kind": "inline" (with "action" and "expected") or "shared" (with "shared_number", a shared step).
- An inline step can have "image": the screenshot of the expected screen. A step that you send with no "image" keeps the screenshot of the old step with the same action. You cannot read a screenshot.
- To add a screenshot: get_screenshot_upload_link gives a one-time link. Send the picture file to it with the command of the answer (curl). The answer of the upload has the "id" of the screenshot. Then save the step with "image": {"id": "<that id>"}, in save_case, save_shared_step or update_folder (a setup step).
- Parameters ("params") have a "key" and a "type": text, list (with "options") or secret. A step uses a parameter as {key}. Each data row ("rows") has "values" (parameter key to value) and a "row_key": keep the row_key of a row that exists. The case runs one time for each row.
- To archive a case (for example a duplicate), use move_case with "archived": true.

Folders:
- A folder description is Markdown (headings, bold, italic, lists, links, inline code, code blocks). The screens show it formatted; HTML and pictures are not shown. Write it short: it shows above the list of the folder.

Definitions:
- A definition is a named description of an object that the tests need, for example "Variable – all wholesale" with its variations and prices. A step, a precondition, a setup step or a data row value mentions it with [[name]], for example: Open [[Guest checkout page]].
- Give a definition a "category" when its name alone does not say what the object is: a word such as "Product", "Coupon" or "Page". Use a category that the project has (list_definitions with "all") before you make a new one. A mention shows it before the name: [[Product: Variable – all wholesale]]. The category is part of the sentence, so do not write it again: Add the [[Product: Variable – all wholesale]] to the cart. The name alone finds the definition too, and the save adds the category.
- A definition belongs to the project, to a folder of cases (create_definition with folder_id), or to one case (the "definitions" of the case in get_case and save_case). list_definitions with "case" gives all that a case can mention.
- When the text of a definition is a JSON object or list, a mention can point to one value in it: [[name.key]], with a dot before each key, and the number of a list item (from 0) as a key: [[Order.items.0.price]]. The run shows the value. A name with a dot that is a whole name of a definition finds that definition.
- A mention finds the definition with that name: the case first, then its folders (the nearest first), then the project. A definition of a case can have the name of one of the project: in that case it takes its place.
- Keep the "id" of each definition of a case that you send back: the mentions stay linked to it. A rename or a new category (save_definition) changes each text that mentions it. A definition of a case that you send with no "category" loses its category.
- Use a definition when a step needs an object with many details: the step stays short, and the tester sees the details in the run.

Secret values:
- testgem hides each secret test data value from you. A secret value in a data row shows as "•••". Send "•••" back unchanged: the save keeps the real value.
- A secret value in other text shows as "[secret]". When you save a case, a shared step, a data set or a folder, a text that you send back unchanged keeps its stored text. testgem refuses a changed or new text that contains "[secret]", and each other write that contains it.

Analysis:
- find_similar_cases gives the cases with the nearest meaning to a text or to a case, when the embeddings are on. Use it first to find duplicates.
- To find duplicate or weak cases, read the cases with list_cases (pages of up to 200: use "limit" and "offset"), then get_case for the cases that you want to compare.
- get_case_results, get_case_code, get_automation and get_overview give results, test code and health.

Code map (which code each case covers):
- A tool outside testgem decides which code belongs to which case, and sends it with save_code_map. How the tool finds the links (it reads the code, or it runs the tests and records the code that the test of each case runs) is its own choice. testgem keeps one map for each project, and each sync marks the files that changed on GitHub.
- A unit is one function, or the code outside all functions of a file. Its "hash" is a content hash that the tool makes (the same way each time): testgem only compares it. "range" is the lines at the commit, for example "120-148". "sha" of a file is its git blob hash at the commit (git rev-parse <commit>:<path>).
- Each unit has cases, or a decision ("library", "unused"), or neither: that is feature code with no case (the case gap); give it a "note" that says what the code does.
- The first map: a save with replace "list" (all the files, no units), then saves with replace "files" (each unit of the files). A save is 4 MB at most.
- get_code_map_work says what to do next: files to check, files with changed units, files not mapped yet, links whose case changed. For a changed file, send check_code_map with the hash of each unit now: units with the same hash keep their cases and take the new lines, and the answer lists the new and the changed units. Then send a save with replace "parts": the new units with their cases in units, and the hashes of the changed units in remove. The other units of the file stay as they are, so do not send them again.

The AI of testgem:
- testgem has its own AI. Tools whose name starts with "ask_ai" put a task in its queue. The result comes later: read it with the matching list tool.
- Proposals of that AI wait in the AI inbox: list_ai_inbox, then decide_ai_proposal.

Roles: a viewer can only read. A tester can change cases, shared steps and runs. A lead or an admin can also change projects, folders, run types and quarantine. A tool that the role does not allow gives an error.`

// caseListQuery are the query values of the case list. The names are the ones
// that listCases reads.
var caseListQuery = []mcpQuery{
	{name: "q", desc: `Search text. It also takes filters: priority:high, automated:yes|no, status:manual|automated|draft|drifted|flaky, tag:smoke, tag:area:checkout (a tag can have a colon), owner:me, owner:none, owner:"part of a name".`},
	{name: "folder", desc: `A folder ID (the cases directly in that folder; add subfolders "1" for the cases of the folders inside it too), or "none" for cases with no folder.`},
	{name: "subfolders", desc: `"1": with folder, also the cases of the folders inside it.`, enum: []string{"1"}},
	{name: "priority", desc: "Only cases with this priority.", enum: []string{"high", "medium", "low"}},
	{name: "automation", desc: "Only manual or only automated cases.", enum: []string{"manual", "automated"}},
	{name: "review_state", desc: "Only AI drafts or only accepted cases.", enum: []string{"draft", "accepted"}},
	{name: "sync_state", desc: "Only automated cases whose test code is in sync or changed (drifted), or cases with no test code (none).", enum: []string{"none", "in_sync", "drifted"}},
	{name: "tag", desc: "Only cases with this tag."},
	{name: "owner", desc: `A member ID, or "none" for cases with no owner.`},
	{name: "flaky", desc: `"1": only flaky cases.`, enum: []string{"1"}},
	{name: "quarantined", desc: `"1": only cases in quarantine.`, enum: []string{"1"}},
	{name: "ready", desc: `"1": only manual cases that the AI rated as ready to automate.`, enum: []string{"1"}},
	{name: "archived", desc: `"1": the archived cases in place of the others.`, enum: []string{"1"}},
	{name: "sort", desc: "The order (default id). status: AI draft, drifted, follows steps, automated, manual. priority: high to low. owner: by name, cases with no owner last.", enum: []string{"id", "title", "status", "priority", "owner"}},
	{name: "dir", desc: "asc (default) or desc.", enum: []string{"asc", "desc"}},
	{name: "limit", desc: "How many cases (1 to 200, default 50)."},
	{name: "offset", desc: "How many cases to skip, for the next page."},
}

// caseListQueryOf gives the query value of the case list with this name.
func caseListQueryOf(name string) mcpQuery {
	return caseListQuery[slices.IndexFunc(caseListQuery, func(q mcpQuery) bool { return q.name == name })]
}

const (
	mGet    = http.MethodGet
	mPost   = http.MethodPost
	mPut    = http.MethodPut
	mPatch  = http.MethodPatch
	mDelete = http.MethodDelete
)

var mcpTools = []mcpTool{
	// ---- install -----------------------------------------------------------
	{name: "list_members", method: mGet, path: "/users",
		desc: "List the members of the install: ID, name, email and role. Use an ID as the owner of a case or the assignee of a run item."},
	{name: "get_ai_status", method: mGet, path: "/ai/status",
		desc: "Tell if the AI of testgem is on, delayed or paused, and which model it uses."},
	{name: "list_project_groups", method: mGet, path: "/groups",
		desc: "List the groups of projects."},
	{name: "create_project_group", method: mPost, path: "/groups", body: api.GroupInput{},
		desc: "Make a group of projects. Lead or admin."},
	{name: "update_project_group", method: mPatch, path: "/groups/{id}", body: api.GroupInput{},
		desc: "Change the name or color of a group of projects. Lead or admin."},
	{name: "delete_project_group", method: mDelete, path: "/groups/{id}",
		desc: "Delete a group of projects. Its projects stay, with no group. Lead or admin."},
	{name: "check_project_key", method: mGet, path: "/key-check",
		desc: "Tell if a project key is free, and propose keys for a project name.",
		query: []mcpQuery{
			{name: "key", desc: "The key to check."},
			{name: "name", desc: "A project name, to get proposed keys."},
			{name: "project", desc: "The key of the project that you change, so that its own key counts as free."},
		}},
	{name: "list_projects", method: mGet, path: "/projects",
		desc: "List the projects that you can open, with their key, counts and health."},
	{name: "create_project", method: mPost, path: "/projects", body: api.ProjectCreate{},
		desc: "Make a project. The key has 2 to 6 letters or digits. Lead or admin."},

	// ---- project -----------------------------------------------------------
	{name: "get_project", method: mGet, path: "/projects/{key}",
		desc: "Get a project: name, key, repository, story label, environments and settings."},
	{name: "update_project", method: mPatch, path: "/projects/{key}", body: api.ProjectUpdate{},
		desc: "Change a project. Send only the fields to change. Lead or admin; the key, repository, test code settings (code_branch, playwright_dirs, gherkin_dirs, compare_playwright, compare_gherkin), group and archive need a lead or admin of the install."},
	{name: "get_overview", method: mGet, path: "/projects/{key}/overview",
		desc: "Get the overview of a project: counts, recent runs, pass rates, the weekly summary and the setup steps."},
	{name: "write_week_summary", method: mPost, path: "/projects/{key}/summary",
		desc: "Ask the AI of testgem for a new weekly summary of the project. Lead or admin."},
	{name: "get_automation", method: mGet, path: "/projects/{key}/automation",
		desc: "Get the Automation page: Playwright results, flaky cases, tests with no case, drifted cases and CI pipelines."},
	{name: "get_automation_rating", method: mGet, path: "/projects/{key}/automation/rating",
		desc: "Get the state of the \"ready to automate\" rating of the manual cases."},
	{name: "rate_automation", method: mPost, path: "/projects/{key}/automation/rating",
		desc: "Ask the AI of testgem to rate which manual cases are ready to automate (ready or not ready, with a reason). Lead or admin."},
	{name: "get_code_map", method: mGet, path: "/projects/{key}/code-map",
		desc: "Get the code map of a project: the last save, the totals (units and lines with a case), the case gap (units with no case, the most lines first), the files not mapped yet, the counts of the work, and the cases with no code."},
	{name: "save_code_map", method: mPost, path: "/projects/{key}/code-map", body: api.CodeMapSave{},
		desc: `Save a part of the code map. commit is the full commit hash that the tool read. replace: "list" (the full list of files, no units: a file not in the list goes, a new file is "not mapped yet", the other files keep their units), "files" (all units of the files of the save), "cases" (new links for some cases only: the old links of the cases in ran and in the units go, then the links of the units are added), or "parts" (some units of the files only, for example after check_code_map: each unit of the save is added, or replaces the unit with its hash with its cases, decision and note; the units in remove (file and hash) go; the other units of the files stay; each file must have units in the map already (send a new file with "files"), and its sha must be the one of the last save or check). A "cases" or "parts" save to a file that is not on the branch is refused. Each unit has file (its place in files), hash, range (the lines, for example "120-148"), and cases (case IDs such as CHK-TC12), or a decision ("library", "unused"), or neither with a note. testgem refuses the whole save when a case does not exist or an input is not valid. Drafts and archived cases get no link (see skipped). The answer counts the files, the units, the links and the removed units. Tester, lead or admin.`},
	{name: "check_code_map", method: mPost, path: "/projects/{key}/code-map/check", body: api.CodeMapCheck{},
		desc: "Tell testgem the units of files that changed: for each file its new blob hash (sha) and each unit now (hash, symbol, range). A unit with the same hash keeps its cases and takes the new range; a unit whose hash is not in the check becomes changed; a unit of a file that is gone moves to the file with its hash, when only one gone unit has that hash and its file is not in the check. The answer lists for each file the new units (they need a save) and the changed units with their old cases. Tester, lead or admin."},
	{name: "get_code_map_work", method: mGet, path: "/projects/{key}/code-map/work",
		desc: "Get the work of the code map tools: check (files that changed on GitHub: send check_code_map), changed (files with changed units: save them), not_mapped (files with no unit yet: save them), case_changed (units whose case has a newer version than when the link was saved: check the links), gone (files not on the branch now). 500 entries at most in each list."},
	{name: "sync_with_github", method: mPost, path: "/projects/{key}/sync",
		desc: "Compare the project with its GitHub repository now: linked issues, story issues, test code and repeated steps. Lead or admin."},

	// ---- folders and tags --------------------------------------------------
	{name: "list_folders", method: mGet, path: "/projects/{key}/folders",
		desc:  "List the folders of the cases, or of the shared steps. A folder of cases has its own preconditions and preconditions_rev, and its own tags. Each case in the folder and in the folders inside it gets these preconditions, and counts as having these tags (run types, search, the tag filter). A description is Markdown; the screens show it formatted.",
		query: []mcpQuery{{name: "kind", desc: "Folders of cases (default) or of shared steps.", enum: []string{"case", "shared"}}}},
	{name: "create_folder", method: mPost, path: "/projects/{key}/folders", body: api.FolderInput{},
		desc: "Make a folder. kind is \"case\" or \"shared\". parent_id makes it a folder in a folder. description is optional Markdown (headings, **bold**, _italic_, lists, [links](url), `code`, code blocks; a single line break is a line break; no HTML or pictures: testgem does not show them), 2000 characters at most. Tester, lead or admin."},
	{name: "update_folder", method: mPatch, unscrubs: true, path: "/projects/{key}/folders/{id}", body: api.FolderUpdate{},
		desc: "Rename a folder, or change its description (Markdown, as in create_folder, 2000 characters at most), or its preconditions. Send only the field to change: no name keeps the name, no description keeps it, and \"\" removes the description. preconditions replaces the full list of the folder (folders of cases only) and needs preconditions_rev, as list_folders gave it; testgem refuses the save when another member changed the list first. Each precondition is a state in one line (text), with optional setup steps (steps) that make it true. A precondition with shared_step true is a shared step: its steps are that one shared step (kind shared, shared_number), and its text is the title of the shared step (testgem sets it). tags replaces the tags of the folder (folders of cases only, 50 at most; [] removes all): each case in the folder and in the folders inside it counts as having them. Tester, lead or admin."},
	{name: "delete_folder", method: mDelete, path: "/projects/{key}/folders/{id}",
		desc: "Delete a folder and the folders in it. Their cases and shared steps stay, with no folder. Tester, lead or admin."},
	{name: "list_tags", method: mGet, path: "/projects/{key}/tags",
		desc: "List the tags that the cases and the folders of cases of the project use."},

	// ---- cases -------------------------------------------------------------
	{name: "list_cases", method: mGet, path: "/projects/{key}/cases", query: caseListQuery,
		desc: "List the cases of a project, one page at a time, with the total. Each case has its number, title, priority, tags, folder, owner and states. Use get_case for the steps."},
	{name: "search_project", method: mGet, path: "/projects/{key}/search",
		desc: "Search the folders and the cases of a project in one list, as the search page does. A folder is found by its name or description; a case by its ID, its title, or the name of its folder or a folder above it. A folder is found by the words of its description without the Markdown marks, and the description of a found folder is that plain text (use list_folders for the Markdown). Best match first. The answer has the count of each kind and of each filter option (facets). Folders show only for words with no filter of status, priority, owner or tag. With no words and no filter the answer is empty.",
		query: []mcpQuery{
			{name: "q", desc: `Search words. They also take the filters of list_cases: priority:high, status:flaky, tag:smoke, tag:area:checkout, owner:me.`},
			{name: "kind", desc: "Which results to list (the counts are for both).", enum: []string{"all", "folders", "cases"}},
			{name: "folder", desc: `A folder ID: only what is inside that folder, also in the folders inside it. "none": only cases with no folder.`},
			{name: "status", desc: "A comma list of: manual, automated, draft, drifted, flaky, quarantined, ready. A case with one of them."},
			{name: "priority", desc: "A comma list of: high, medium, low."},
			{name: "owner", desc: `A comma list of member IDs, or "none" for no owner.`},
			{name: "tag", desc: "A comma list of tags. A case with one of them."},
			{name: "sort", desc: "The order (default best: best match).", enum: []string{"best", "id", "title", "updated"}},
			{name: "limit", desc: "How many results (1 to 200, default 50)."},
			{name: "offset", desc: "How many results to skip, for the next page."},
			{name: "folder_limit", desc: "The most folders in the results (0 to 200), for a few folders and a few cases in one answer."},
		}},
	{name: "find_similar_cases", method: mGet, path: "/projects/{key}/cases/similar",
		query: []mcpQuery{
			{name: "q", desc: "A text: find the cases whose meaning is near it. Give q or case, not both."},
			{name: "case", desc: "A case number: find the cases whose meaning is near this case."},
			{name: "limit", desc: "How many cases (1 to 50, default 10)."},
			{name: "drafts", desc: `"1": include the AI drafts.`, enum: []string{"1"}},
		},
		desc: "Find the cases with the nearest meaning to a text or to a case, nearest first, with a score from 0 to 1 (1: the same meaning). Use it to find duplicates, or the cases about a feature. It uses embeddings: an admin turns them on in Admin › AI. missing counts the cases with no embedding yet."},
	{name: "get_case_counts", method: mGet, path: "/projects/{key}/case-counts",
		desc: "Count the cases of a project for each folder and state."},
	{name: "get_case", method: mGet, path: "/projects/{key}/cases/{number}",
		desc: "Get a case: its version, title, preconditions, priority, owner, tags, steps (shared steps written in), parameters and data rows. preconditions are the own preconditions of the case: each is a state (text) with optional setup steps (steps). A precondition with shared_step true is a shared step: its steps are that one shared step, and its text is the current title of the shared step. folder_preconditions are the preconditions that the case gets from its folders; leave folder_preconditions out of save_case (it refuses them), and use update_folder to change them. folder_tags are the tags that the case gets from its folders (a tag that the case has itself is not in it); leave folder_tags out of save_case, and use update_folder to change them."},
	{name: "create_case", method: mPost, path: "/projects/{key}/cases", body: api.CaseCreate{},
		bodyDesc: "The new case. title and steps are needed. priority is high, medium or low.",
		desc:     "Make a new case. Tester, lead or admin."},
	{name: "save_case", method: mPut, unscrubs: true, path: "/projects/{key}/cases/{number}", body: api.CaseSave{},
		bodyDesc: "The full content of the case, as get_case gives it, with your changes. base_version is the version that get_case gave.",
		desc:     "Save a case: this replaces its content and makes a new version. Send all fields; a field that you leave out becomes empty, except definitions: no definitions keeps them. Tester, lead or admin."},
	{name: "get_screenshot_upload_link", method: mPost, path: "/projects/{key}/step-images/links",
		desc: "Get a one-time link to upload one picture: the screenshot of the expected screen of a step (a step of a case, a line of a shared step, or a setup step). " +
			"Send the file with the command of the answer (curl, with the path of your picture in place of /path/to/picture.png): a POST of a form with the field \"file\". " +
			"The link takes one picture, until expires_at (15 minutes). PNG, JPEG, GIF or WebP of max_bytes or less. " +
			"The upload answers with the screenshot: put {\"id\": \"<its id>\"} as the \"image\" of the step, and save the case, the shared step or the folder. " +
			"A picture that no save uses goes away after a day. Tester, lead or admin."},
	{name: "move_case", method: mPatch, path: "/projects/{key}/cases/{number}", body: api.CaseMove{},
		desc: "Move a case to a folder (folder_id, or no_folder), or archive it (archived true) or take it out of the archive (archived false). Tester, lead or admin."},
	{name: "bulk_change_cases", method: mPost, path: "/projects/{key}/cases/bulk", body: api.CaseBulk{},
		desc: "Change up to 200 cases in one step: folder, archive, priority, owner, add tags, remove tags. All cases change or none. Tester, lead or admin."},
	{name: "duplicate_case", method: mPost, path: "/projects/{key}/cases/{number}/duplicate",
		desc: "Make a copy of a case as a new case. Tester, lead or admin."},
	{name: "list_case_versions", method: mGet, path: "/projects/{key}/cases/{number}/versions",
		desc: "List the versions of a case: who made each one, when, and what changed."},
	{name: "list_case_shared_changes", method: mGet, path: "/projects/{key}/cases/{number}/shared-changes",
		desc: "List the changes to shared steps that changed a case. They are not versions of the case: to undo one, restore an older version of the shared step."},
	{name: "list_case_folder_changes", method: mGet, path: "/projects/{key}/cases/{number}/folder-changes",
		desc: "List the changes to the preconditions of the folders that a case is in now (its folder and the folders above it). They are not versions of the case."},
	{name: "restore_case_version", method: mPost, path: "/projects/{key}/cases/{number}/restore", body: api.RestoreRequest{},
		desc: "Add a new version of a case with the content of an old version. Tester, lead or admin."},
	{name: "undo_ai_version", method: mPost, path: "/projects/{key}/cases/{number}/versions/{version}/undo",
		desc: "Undo a change that the AI of testgem made to a case (in 7 days, while it is the newest version). Lead or admin."},
	{name: "get_case_neighbors", method: mGet, path: "/projects/{key}/cases/{number}/neighbors", query: []mcpQuery{
		{name: "folder", desc: `The list: a folder ID, "none" for cases with no folder, or "all" for all cases. Default: the folder of the case. A case that is not in it uses its own folder.`},
		caseListQueryOf("subfolders"), caseListQueryOf("sort"), caseListQueryOf("dir"),
	}, desc: "Get the place of a case in the case list (position of total) and the previous and next case, in the order of sort and dir (by number by default)."},
	{name: "get_case_code", method: mGet, path: "/projects/{key}/cases/{number}/code",
		desc: "Get the test code of an automated case (Playwright or a Gherkin scenario), as the last sync stored it, with a link to the file on GitHub. steps are the steps of the code; background is the lines of the Background of a Gherkin scenario. compare says if the code follows the case (same, differs, off, no_steps, gone). pre_diffs and step_diffs are only the rows that differ: the preconditions of the case (with the ones of its folders, in any order) next to the lines of the Background, and the steps of the case next to the steps of the code. same_rows counts the rows that are the same."},
	{name: "get_case_code_map", method: mGet, path: "/projects/{key}/cases/{number}/code-map",
		desc: "Get the code of a case in the code map: each unit that links the case, with its range of lines, state, the other cases of the unit and a link to the lines on GitHub, and the last save of the map."},
	{name: "update_case_from_code", method: mPost, path: "/projects/{key}/cases/{number}/code-update",
		desc: "Ask the AI of testgem to change a case so that it says what its test code does. The own preconditions of the case come from the Background of a Gherkin scenario, with no model call when only they differ. The proposal comes to the AI inbox. Tester, lead or admin."},
	{name: "get_case_results", method: mGet, path: "/projects/{key}/cases/{number}/results",
		desc: "Get the results of a case in its last 50 runs, and the last result of each data row."},
	{name: "set_case_quarantine", method: mPut, path: "/projects/{key}/cases/{number}/quarantine", body: api.QuarantineRequest{},
		desc: "Put a case in quarantine (on true) or take it out (on false). A case in quarantine runs, but it does not count for the pass rule. Lead or admin."},
	{name: "list_case_issues", method: mGet, path: "/projects/{key}/cases/{number}/issues",
		desc: "List the GitHub issues linked to a case, with the result of the last acceptance check."},
	{name: "link_case_issue", method: mPost, path: "/projects/{key}/cases/{number}/issues", body: api.IssueLinkRequest{},
		bodyDesc: `issue is "#12" or the address of the issue.`,
		desc:     "Link a GitHub issue to a case. Tester, lead or admin."},
	{name: "unlink_case_issue", method: mDelete, path: "/projects/{key}/cases/{number}/issues/{issue}",
		query: []mcpQuery{{name: "repo", desc: "owner/name of the repository of the link, when the case has the same issue number in two repositories."}},
		desc:  "Remove the link between a case and a GitHub issue. Tester, lead or admin."},
	{name: "check_acceptance_criteria", method: mPost, path: "/projects/{key}/cases/{number}/issues/{issue}/check",
		query: []mcpQuery{{name: "repo", desc: "owner/name of the repository of the link, when the case has the same issue number in two repositories."}},
		desc:  "Ask the AI of testgem which step of the case covers each acceptance criterion of a linked issue. Read the result with list_case_issues. Tester, lead or admin."},

	// ---- the AI of testgem, for one case -----------------------------------
	{name: "ask_ai_for_steps", method: mPost, path: "/projects/{key}/cases/{number}/step-suggestions", body: api.StepRequest{},
		bodyDesc: "text says what the new steps must do.",
		desc:     "Ask the AI of testgem to write new steps for a case. Read them with list_step_suggestions. Tester, lead or admin."},
	{name: "list_step_suggestions", method: mGet, path: "/projects/{key}/cases/{number}/step-suggestions",
		desc: "List the steps that the AI of testgem wrote for a case. A suggestion changes nothing: add the steps with save_case."},
	{name: "decide_step_suggestion", method: mPost, path: "/projects/{key}/cases/{number}/step-suggestions/{id}", body: api.RowSuggestionDecide{},
		bodyDesc: `status is "added" or "dismissed".`,
		desc:     "Mark a step suggestion as added or dismissed. This does not change the case. Tester, lead or admin."},
	{name: "ask_ai_for_rows", method: mPost, path: "/projects/{key}/cases/{number}/row-suggestions",
		desc: "Ask the AI of testgem for up to 5 new data rows for a case. Read them with list_row_suggestions. Tester, lead or admin."},
	{name: "list_row_suggestions", method: mGet, path: "/projects/{key}/cases/{number}/row-suggestions",
		desc: "List the data rows that the AI of testgem proposed for a case. A suggestion changes nothing: add the rows with save_case."},
	{name: "decide_row_suggestion", method: mPost, path: "/projects/{key}/cases/{number}/row-suggestions/{id}", body: api.RowSuggestionDecide{},
		bodyDesc: `status is "added" or "dismissed".`,
		desc:     "Mark a row suggestion as added or dismissed. This does not change the case. Tester, lead or admin."},
	{name: "ask_ai_to_draft_cases", method: mPost, path: "/projects/{key}/ai/draft", body: api.DraftRequest{},
		bodyDesc: `Give text (a story or requirement), or issue ("#12" or the address of a GitHub issue). folder_id is optional.`,
		desc:     "Ask the AI of testgem to draft cases from a text or a GitHub issue. The drafts come to the AI inbox. Tester, lead or admin."},

	// ---- the AI inbox ------------------------------------------------------
	{name: "list_ai_inbox", method: mGet, path: "/projects/{key}/inbox",
		desc: "List the proposals of the AI of testgem that wait for a decision, and the notices of auto-accepted changes.",
		query: []mcpQuery{
			{name: "show", desc: `"done": the proposals that were decided in the last 7 days, in place of the waiting ones.`, enum: []string{"done"}},
			{name: "case", desc: "A case number: only the waiting proposals for that case."},
		}},
	{name: "decide_ai_proposal", method: mPost, path: "/projects/{key}/inbox/{id}/{action}", body: api.SuggestionEdit{}, bodyOptional: true,
		bodyDesc: "Only for accept of a proposal that updates a case: the title, preconditions and steps to use in place of the proposal. Leave it out for a plain accept.",
		desc:     "Accept, reject or undo a proposal of the AI of testgem. A tester decides case drafts and failure labels; a lead or admin decides the others."},
	{name: "mark_ai_notice_seen", method: mPost, path: "/projects/{key}/inbox-seen/{id}",
		desc: "Mark a notice of an auto-accepted change as seen. Tester, lead or admin."},

	// ---- shared steps ------------------------------------------------------
	{name: "list_shared_steps", method: mGet, path: "/projects/{key}/shared-steps",
		desc: "List the shared steps of a project, with how many cases use each one."},
	{name: "search_shared_steps", method: mGet, path: "/projects/{key}/shared-steps/search",
		query: []mcpQuery{
			{name: "q", desc: "Search text. It finds the ID (CHK-S4, S4 or 4), the title and the text of the lines, in any letter case. Punctuation does not count: \"sign in\" finds \"sign-in\". It does not search parameter defaults, and it does not find a secret value in the text."},
			{name: "folder", desc: `A folder ID of shared steps (list_folders with kind "shared"), or "none" for shared steps with no folder.`},
			{name: "limit", desc: "How many shared steps (1 to 100, default 25; a larger value gives 100)."},
			{name: "offset", desc: "How many shared steps to skip, for the next part."},
		},
		desc: "Search the shared steps of a project, with the lines and parameters of each one and the total. The ID match comes first, then the title matches, then the line matches. match_step is the place of the first line that matches, when only a line matches."},
	{name: "get_shared_step", method: mGet, path: "/projects/{key}/shared-steps/{number}",
		desc: "Get a shared step: its version, title, lines and parameters."},
	{name: "create_shared_step", method: mPost, path: "/projects/{key}/shared-steps", body: api.SharedCreate{},
		desc: "Make a shared step: lines that many cases can use as one step. Tester, lead or admin."},
	{name: "save_shared_step", method: mPut, unscrubs: true, path: "/projects/{key}/shared-steps/{number}", body: api.SharedSave{},
		bodyDesc: "The full content, as get_shared_step gives it, with your changes. base_version is the version that get_shared_step gave.",
		desc:     "Save a shared step. This changes each case that uses it. Tester, lead or admin."},
	{name: "move_shared_step", method: mPatch, path: "/projects/{key}/shared-steps/{number}", body: api.SharedMove{},
		desc: "Move a shared step to a folder (folder_id, or no_folder). Tester, lead or admin."},
	{name: "duplicate_shared_step", method: mPost, path: "/projects/{key}/shared-steps/{number}/duplicate",
		desc: "Make a copy of a shared step. Tester, lead or admin."},
	{name: "get_shared_step_usage", method: mGet, path: "/projects/{key}/shared-steps/{number}/usage",
		desc: "List the cases that use a shared step."},
	{name: "list_shared_step_versions", method: mGet, path: "/projects/{key}/shared-steps/{number}/versions",
		desc: "List the versions of a shared step."},
	{name: "get_shared_step_version", method: mGet, path: "/projects/{key}/shared-steps/{number}/versions/{version}",
		desc: "Get the content of an old version of a shared step."},
	{name: "restore_shared_step_version", method: mPost, path: "/projects/{key}/shared-steps/{number}/restore", body: api.RestoreRequest{},
		desc: "Add a new version of a shared step with the content of an old version. Tester, lead or admin."},
	{name: "convert_shared_step_to_steps", method: mPost, path: "/projects/{key}/shared-steps/{number}/inline",
		desc: "Write the lines of a shared step into each case that uses it, then archive the shared step. Lead or admin."},
	{name: "delete_shared_step", method: mDelete, path: "/projects/{key}/shared-steps/{number}",
		desc: "Delete a shared step that no case uses (testgem refuses it while a case uses it). Lead or admin."},

	// ---- test data ---------------------------------------------------------
	{name: "list_data_sets", method: mGet, path: "/projects/{key}/data-sets",
		desc: "List the data sets of a project: test data (parameters and rows) with a name, that many cases can use."},
	{name: "create_data_set", method: mPost, path: "/projects/{key}/data-sets", body: api.DataSetInput{},
		desc: "Make a data set. Tester, lead or admin."},
	{name: "save_data_set", method: mPut, unscrubs: true, path: "/projects/{key}/data-sets/{id}", body: api.DataSetInput{},
		desc: "Save a data set. This changes each case that uses it. Send \"•••\" for a secret value to keep it. Tester, lead or admin."},
	{name: "delete_data_set", method: mDelete, path: "/projects/{key}/data-sets/{id}",
		desc: "Delete a data set that no case uses. Lead or admin."},

	// ---- definitions -------------------------------------------------------
	{name: "list_definitions", method: mGet, path: "/projects/{key}/definitions",
		desc: "List the definitions that a text can mention with [[name]]: named descriptions of the objects that the tests need, for example a product with its prices. With all: each definition of the project and of its folders, the ones of the project first. With no folder and no case: the definitions of the project. With folder: the ones of that folder and the folders above it (the nearest first), then the project. With case: the own definitions of the case first, then the ones of its folders and the project. When two have one name, the first one in the list is the one that a mention finds.",
		query: []mcpQuery{
			{name: "folder", desc: "The ID of a folder of cases."},
			{name: "case", desc: "The number of a case: 12 for CHK-TC12."},
			{name: "all", desc: "true: each definition of the project and of its folders."},
		}},
	{name: "get_definition", method: mGet, path: "/projects/{key}/definitions/{id}",
		desc: "Get a definition: its text, the cases, shared steps, folders and data sets that mention it now, and its changes."},
	{name: "create_definition", method: mPost, path: "/projects/{key}/definitions", body: api.DefinitionInput{},
		desc: "Make a definition of the project, or of a folder of cases with folder_id (for each case in that folder and in the folders inside it). A definition of one case is part of the case: send it in the definitions of save_case. Tester, lead or admin."},
	{name: "save_definition", method: mPut, unscrubs: true, path: "/projects/{key}/definitions/{id}", body: api.DefinitionInput{},
		desc: "Change the name, the category or the text of a definition of the project or of a folder. A new name or category changes each mention of it in the cases, shared steps, folders and data sets. With no category, the definition keeps the one it has; \"\" removes it. Tester, lead or admin."},
	{name: "delete_definition", method: mDelete, path: "/projects/{key}/definitions/{id}",
		desc: "Delete a definition that no text mentions (testgem refuses it while a text mentions it). A definition of the project needs a lead or an admin; one of a folder, a tester."},

	// ---- run types ---------------------------------------------------------
	{name: "list_run_types", method: mGet, path: "/projects/{key}/run-types",
		desc: "List the run types of a project: which cases a run gets and its pass rule."},
	{name: "create_run_type", method: mPost, path: "/projects/{key}/run-types", body: api.RunTypeInput{},
		bodyDesc: "scope_kind: all, tags, folders or ai. pass_rule: all_pass, min_share (with pass_share) or no_new_failures. started_by: person, ci_schedule, ci_pr or ci_deploy.",
		desc:     "Make a run type. Lead or admin."},
	{name: "update_run_type", method: mPut, path: "/projects/{key}/run-types/{id}", body: api.RunTypeInput{},
		bodyDesc: "The full run type. scope_kind: all, tags, folders or ai. pass_rule: all_pass, min_share (with pass_share) or no_new_failures. started_by: person, ci_schedule, ci_pr or ci_deploy.",
		desc:     "Change a run type. Lead or admin."},
	{name: "delete_run_type", method: mDelete, path: "/projects/{key}/run-types/{id}",
		desc: "Delete a run type. Its runs stay. Lead or admin."},
	{name: "ask_ai_to_pick_cases", method: mPost, path: "/projects/{key}/run-types/{id}/pick",
		desc: "For a run type with scope \"ai\": ask the AI of testgem to pick the cases for the files that changed in GitHub since the last run. Read the pick with get_case_pick. Tester, lead or admin."},
	{name: "get_case_pick", method: mGet, path: "/projects/{key}/run-types/{id}/pick",
		desc: "Get the last pick of cases of the AI of testgem for a run type, with a reason for each case."},

	// ---- runs --------------------------------------------------------------
	{name: "list_runs", method: mGet, path: "/projects/{key}/runs",
		desc:  "List the runs of a project (the newest 200).",
		query: []mcpQuery{{name: "status", desc: "Only open or only closed runs.", enum: []string{"open", "closed"}}}},
	{name: "create_run", method: mPost, path: "/projects/{key}/runs", body: api.RunCreate{},
		bodyDesc: "name is needed. Give run_type_id for the cases of a run type, or case_numbers for a list of cases, or repeat_run.",
		desc:     "Start a manual run. Tester, lead or admin."},
	{name: "get_run", method: mGet, path: "/projects/{key}/runs/{number}",
		desc: "Get a run: its cases (items) with their steps, and the result of each data row, with the IDs that the result tools need."},
	{name: "list_run_items", method: mGet, path: "/projects/{key}/runs/{number}/items",
		desc: "Get a run with a short line for each case (an item): its ID, title, folder, tester and status, and the IDs and statuses of its results. It has no steps. Use it in place of get_run for a run with many cases, then get_run_item for the steps of one case."},
	{name: "get_run_item", method: mGet, path: "/projects/{key}/runs/{number}/items/{item}",
		desc: "Get one case of a run in full: its steps, preconditions and definitions, and the result of each data row."},
	{name: "save_result", method: mPut, path: "/projects/{key}/runs/{number}/results/{result}", body: api.ResultUpdate{},
		bodyDesc: `Send only what you change: testgem keeps each field that you leave out. status: untested, passed, failed, blocked or skipped. actual: what happened ("" removes the note). set_step_marks: the place of a step (0, 1, 2 …) to "passed" or "failed", or "" to remove the mark. set_pre_marks: the place of a precondition in the preconditions of the run item (0, 1, 2 …) to "met" or "not_met", or "". step_marks and pre_marks replace all marks.`,
		desc:     "Save the result of one data row of a case in an open run. Tester, lead or admin."},
	{name: "assign_run_item", method: mPut, path: "/projects/{key}/runs/{number}/items/{item}/assignee", body: api.AssignRequest{},
		desc: "Give a case of a run to a member (assignee_id), or to nobody (null). Tester, lead or admin."},
	{name: "close_run", method: mPost, path: "/projects/{key}/runs/{number}/close",
		desc: "Close a run. testgem judges it with its pass rule and makes the report. Tester, lead or admin."},
	{name: "reopen_run", method: mPost, path: "/projects/{key}/runs/{number}/reopen",
		desc: "Open a closed run again. Tester, lead or admin."},
	{name: "get_run_trend", method: mGet, path: "/projects/{key}/runs/{number}/trend",
		desc: "Get the pass rate of the last 14 closed runs of the same run type, up to this run."},
	{name: "get_result_history", method: mGet, path: "/projects/{key}/runs/{number}/results/{result}/history",
		desc: "Get the earlier results of the same case and data row."},
	{name: "set_failure_label", method: mPut, path: "/projects/{key}/runs/{number}/results/{result}/label", body: api.LabelRequest{},
		bodyDesc: `label: product_bug, test_issue, environment, or "" to remove it.`,
		desc:     "Set the cause of a failed result. Tester, lead or admin."},
	{name: "link_result_issue", method: mPut, path: "/projects/{key}/runs/{number}/results/{result}/issue", body: api.IssueLinkRequest{},
		bodyDesc: `issue is "#12" or the address of the issue, or "" to remove the link.`,
		desc:     "Link a GitHub issue to a failed result. Tester, lead or admin."},
	{name: "draft_bug", method: mPost, path: "/projects/{key}/runs/{number}/results/{result}/bug-draft",
		desc: "Get a draft of a GitHub bug for a failed result (title and text). It files nothing. Tester, lead or admin."},
	{name: "file_bug", method: mPost, path: "/projects/{key}/runs/{number}/results/{result}/bug", body: api.BugDraft{},
		desc: "File a bug in the GitHub repository of the project for a failed result, and link it to the result. Tester, lead or admin."},
}

// mcpNotOffered are the routes of server.go that are not tools, with the
// reason. The key is "METHOD /api/route".
var mcpNotOffered = map[string]string{
	"GET /api/session":                    "sign-in",
	"POST /api/setup":                     "sign-in",
	"POST /api/login":                     "sign-in",
	"POST /api/logout":                    "sign-in",
	"GET /api/auth/github/start":          "sign-in",
	"GET /api/auth/github/callback":       "sign-in",
	"PATCH /api/me":                       "personal settings",
	"PUT /api/me/photo":                   "file upload",
	"DELETE /api/me/photo":                "personal settings",
	"GET /api/users/{id}/photo":           "picture download",
	"POST /api/users":                     "admin work: members",
	"PATCH /api/users/{id}":               "admin work: members",
	"GET /api/attachments/{id}":           "file download",
	"DELETE /api/attachments/{id}":        "files",
	"GET /api/tokens":                     "API tokens",
	"POST /api/tokens":                    "API tokens",
	"DELETE /api/tokens/{id}":             "API tokens",
	"GET /api/admin/ai":                   "admin work: the Claude key",
	"PATCH /api/admin/ai":                 "admin work: the Claude key",
	"POST /api/admin/ai/test":             "admin work: the Claude key",
	"POST /api/admin/ai/jobs/{id}/retry":  "admin work",
	"GET /api/admin/embeddings":           "admin work: the embedding key",
	"PATCH /api/admin/embeddings":         "admin work: the embedding key",
	"POST /api/admin/embeddings/test":     "admin work: the embedding key",
	"GET /api/admin/github":               "admin work: the GitHub token",
	"PATCH /api/admin/github":             "admin work: the GitHub token",
	"POST /api/admin/github/test":         "admin work: the GitHub token",
	"GET /api/github/repo-check":          "a check for the Repository field of the screens; get_project gives the access to the repository of a project",
	"GET /api/admin/activity":             "admin work: the audit log",
	"GET /api/admin/install":              "admin work: security",
	"PATCH /api/admin/install":            "admin work: security",
	"GET /api/admin/tokens":               "admin work: API tokens",
	"DELETE /api/admin/tokens/{id}":       "admin work: API tokens",
	"POST /api/admin/users/{id}/sign-out": "admin work: security",
	"GET /api/admin/audit":                "admin work: the audit log",
	"GET /api/admin/audit.csv":            "admin work: the audit log",
	"POST /api/sample-project":            "setup of the install",
	"DELETE /api/projects/{key}":          "admin work: delete a project",
	"GET /api/projects/{key}/backup":      "admin work: backup",
	"GET /api/projects/{key}/access":      "admin work: members of a project",
	"PUT /api/projects/{key}/access":      "admin work: members of a project",
	"PUT /api/projects/{key}/star":        "personal settings",
	"DELETE /api/projects/{key}/star":     "personal settings",
	"POST /api/projects/{key}/playwright": "the Playwright reporter sends it",
	"POST /api/projects/{key}/runs/{number}/results/{result}/attachments": "file upload",
	"POST /api/projects/{key}/step-images":                                "file upload: get_screenshot_upload_link gives a link for it",
	"POST /api/step-image-uploads/{token}":                                "file upload: the AI tool sends the file to the link of get_screenshot_upload_link",
	"GET /api/projects/{key}/step-images/{id}":                            "file download",
	"POST /api/projects/{key}/cases/preview":                              "a preview for the case editor screen; get_case gives the case",
}
