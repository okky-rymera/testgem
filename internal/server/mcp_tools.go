package server

// The tools of the MCP server (mcp.go). Each tool is one route of server.go.
// A route that is not a tool must be in mcpNotOffered with the reason. A test
// walks the router and fails for a route that is in neither list.

import (
	"net/http"
	"slices"

	"github.com/testgem/testgem/internal/api"
)

// maxMCPText is the longest text that the MCP server sends as its instructions or as the description
// of a tool, in UTF-16 units. Claude Code cuts a longer one at its end and tells nobody: at 4,096 for
// the instructions and for a tool that loads at the start, and at 2,048 before its version 2.1.296
// (https://code.claude.com/docs/en/mcp). TestMCPTextsFit checks each text.
const maxMCPText = 2048

// mcpInstructions are only what is true for many tools. What is about one tool is in its description.
const mcpInstructions = `testgem is a test management app: test cases, shared steps, runs, results and test code. These tools act as the member who owns the API token, with the role of that member (a viewer can only read).

IDs:
- Give the key of the project, for example CHK, as "project".
- A case is CHK-TC12 and a shared step is CHK-S3: the tools take the number. An old case ID (CHK-12) is the same case.
- A Playwright test or a Gherkin scenario names its case with the tag @CHK-TC12, or one data row with @CHK-TC12-2: 2 is the "number" of the row, which stays when the row moves.

Changes:
- save_case and save_shared_step replace the full content, and a new folder description replaces all of the old one. Read the item with its get tool, change that, and send all of it. Lists and searches can give only a part of a text.
- Send back the version that you read: base_version (a case, a shared step), description_rev and preconditions_rev (a folder). testgem refuses a save over a newer change: read the item again.
- The restore tools put old content back.

Secret values:
- "•••" stands for a secret test data value. Send it back unchanged to keep the real value.
- "[secret]" stands for a secret value in other text. Send that text back unchanged. testgem refuses a new or changed text with "[secret]" in it.

Definitions:
- [[name]] in a step, a precondition or a data row mentions a definition: an object that the tests need, with its details, for example a product with its prices. The step stays short, and the tester sees the details. Look in list_definitions before you make one.

Where to start:
- Find cases: search_project, or find_similar_cases for duplicates.
- Results and health: get_overview, get_automation, get_case_results.
- Which code each case covers: get_code_map, then get_code_map_work for what to do next.
- The tools that start with ask_ai give a task to the AI of testgem. The result comes later, in the matching list tool or in list_ai_inbox.`

// caseParts says what the content of a case is made of, for the tools that write one.
const caseParts = `A step has kind "inline" (with action and expected) or "shared" (with shared_number). params are the parameters: a key and a type (text, list with options, or secret); a step uses one as {key}. rows are the data rows, with values (parameter key to value): the case runs one time for each row. definitions are the ones of this case only. `

// caseListQuery are the query values of the case list. The names are the ones
// that listCases reads.
var caseListQuery = []mcpQuery{
	{name: "q", desc: `Search text. It also takes filters: priority:high, automated:yes|no, status:manual|automated|draft|drifted|flaky, tag:smoke, tag:area:checkout (a tag can have a colon), owner:me, owner:none, owner:"part of a name".`},
	{name: "folder", desc: `A folder ID (the cases directly in that folder), or "none" for cases with no folder.`},
	{name: "priority", desc: "Only cases with this priority.", enum: []string{"high", "medium", "low"}},
	{name: "automation", desc: "Only manual or only automated cases.", enum: []string{"manual", "automated"}},
	{name: "review_state", desc: "Only AI drafts or only accepted cases.", enum: []string{"draft", "accepted"}},
	{name: "sync_state", desc: "Only automated cases whose test follows the case (in_sync; not the ones whose check waits for the AI) or does not (drifted), or cases with no test code (none).", enum: []string{"none", "in_sync", "drifted"}},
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
		desc: "Make a project. The key has 2 to 16 letters or digits. Lead or admin."},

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
		desc: "Get the Automation page: Playwright results, flaky cases, tests with no case, CI pipelines, the cases with data rows that no test covers (partly_cases), and the cases with a data row that more than one test covers (clashing_cases: see clashes in get_case_code)."},
	{name: "get_automation_rating", method: mGet, path: "/projects/{key}/automation/rating",
		desc: "Get the state of the \"ready to automate\" rating of the manual cases."},
	{name: "rate_automation", method: mPost, path: "/projects/{key}/automation/rating",
		desc: "Ask the AI of testgem to rate which manual cases are ready to automate (ready or not ready, with a reason). Lead or admin."},
	{name: "list_code_checks", method: mGet, path: "/projects/{key}/code-checks",
		desc: "List the checks of the changed tests of a project, the newest first: what changed (old_code is the approved code before, new_code the code that was checked), the result and its reason. Results: ai_ok (the AI said that the test still follows the case), review (the change went to a person), member_ok (a person said that the test is fine), update (a person accepted an update of the case from the code), not_ok (a lead took an OK back).",
		query: []mcpQuery{{name: "result", desc: "Only checks with this result.", enum: []string{"ai_ok", "review", "member_ok", "update", "not_ok"}},
			{name: "limit", desc: "How many checks (1 to 200, default 50)."}, {name: "offset", desc: "How many checks to skip, for the next page."}}},
	{name: "reject_code_check", method: mPost, path: "/projects/{key}/code-checks/{id}/not-ok",
		desc: "Take back an OK of a changed test (a check with can_revert true): the approved code goes back to what it was before, and the case waits for a person again. Lead or admin."},
	{name: "get_code_map", method: mGet, path: "/projects/{key}/code-map",
		desc: "Get the code map of a project (which code each case covers): the last save, the totals (units and lines with a case), the case gap (units with no case, the most lines first), the files not mapped yet, the counts of the work, and the cases with no code. A tool outside testgem finds the links, in its own way (it reads the code, or records what each test runs), and sends them with save_code_map. testgem keeps one map, and each sync marks the files that changed on GitHub."},
	{name: "save_code_map", method: mPost, path: "/projects/{key}/code-map", body: api.CodeMapSave{},
		desc: `Save a part of the code map. The first map: one save with replace "list" (all the files), then saves with replace "files" (the units of the files). A save is 4 MB at most. commit is the full commit hash that the tool read. replace: "list" (the full list of files, no units: a file not in the list goes, a new file is "not mapped yet", the other files keep their units), "files" (all units of the files of the save), "cases" (new links for some cases only: the old links of the cases in ran and in the units go, then the links of the units are added), or "parts" (some units of the files only, for example after check_code_map: each unit of the save is added, or replaces the unit with its hash with its cases, decision and note; the units in remove (file and hash) go; the other units of the files stay; each file must have units in the map already (send a new file with "files"), and its sha must be the one of the last save or check). A "cases" or "parts" save to a file that is not on the branch is refused. sha of a file is its git blob hash at the commit (git rev-parse <commit>:<path>). A unit is one function, or the code outside all functions of a file. It has file (its place in files), hash (of its content, made by the tool in the same way each time), range (the lines, for example "120-148"), and cases (case IDs such as CHK-TC12), or a decision ("library", "unused"), or neither: feature code with no case, with a note that says what it does. testgem refuses the whole save when a case does not exist or an input is not valid. Drafts and archived cases get no link (see skipped). The answer counts the files, the units, the links and the removed units. Tester, lead or admin.`},
	{name: "check_code_map", method: mPost, path: "/projects/{key}/code-map/check", body: api.CodeMapCheck{},
		desc: "Tell testgem the units of files that changed: for each file its new blob hash (sha) and each unit now (hash, symbol, range). A unit with the same hash keeps its cases and takes the new range; a unit whose hash is not in the check becomes changed; a unit of a file that is gone moves to the file with its hash, when only one gone unit has that hash and its file is not in the check. The answer lists for each file the new units (they need a save) and the changed units with their old cases. Tester, lead or admin."},
	{name: "get_code_map_work", method: mGet, path: "/projects/{key}/code-map/work",
		desc: "Get the work of the code map tools: check (files that changed on GitHub: send check_code_map), changed (files with changed units: save them), not_mapped (files with no unit yet: save them), case_changed (units whose case has a newer version than when the link was saved: check the links), gone (files not on the branch now). For a changed file, send check_code_map with all its units now, then save_code_map with replace \"parts\": only the new units with their cases, and the hashes of the changed units in remove. 500 entries at most in each list."},
	{name: "sync_with_github", method: mPost, path: "/projects/{key}/sync",
		desc: "Compare the project with its GitHub repository now: linked issues, story issues, test code and repeated steps. Lead or admin."},

	// ---- folders and tags --------------------------------------------------
	{name: "list_folders", method: mGet, path: "/projects/{key}/folders",
		desc:   "List the folders of the cases, or of the shared steps. A folder of cases has its own preconditions and preconditions_rev, and its own tags. Each case in the folder and in the folders inside it gets these preconditions, and counts as having these tags (run types, search, the tag filter). A description is Markdown; the screens show it formatted. A folder with a long description has no description here, only description_start: its first 200 characters. get_folder gives all of it.",
		always: map[string]string{"description": "short"},
		query:  []mcpQuery{{name: "kind", desc: "Folders of cases (default) or of shared steps.", enum: []string{"case", "shared"}}}},
	{name: "get_folder", method: mGet, path: "/projects/{key}/folders/{id}",
		desc: "Get one folder, of cases or of shared steps: its full description (Markdown) with its code description_rev, its preconditions and preconditions_rev, its tags and the number of cases or shared steps directly in it."},
	{name: "list_folder_changes", method: mGet, path: "/projects/{key}/folders/{id}/changes",
		desc: "List the changes of the name, the description and the preconditions of a folder, the newest first (200 at most): who, when, and a short summary. A change of the name or the description has an id: get_folder_change gives its lines, and restore_folder_change puts the old text back."},
	{name: "get_folder_change", method: mGet, path: "/projects/{key}/folders/{id}/changes/{change}",
		desc: "Get one change of the name or the description of a folder, line by line: each line is same, added or removed. The old text is the lines that are same or removed."},
	{name: "restore_folder_change", method: mPost, path: "/projects/{key}/folders/{id}/changes/{change}/restore",
		desc: "Put back the name or the description that a folder had before a change (the id of list_folder_changes). Use it to repair a wrong save. The restore is a new change, so it can be undone in the same way. Tester, lead or admin."},
	{name: "create_folder", method: mPost, path: "/projects/{key}/folders", body: api.FolderInput{},
		desc: "Make a folder. kind is \"case\" or \"shared\". parent_id makes it a folder in a folder. description is optional Markdown (headings, **bold**, _italic_, lists, [links](url), `code`, code blocks; a single line break is a line break; no HTML or pictures: testgem does not show them), 10000 characters at most. The screens show its first lines, and the rest after \"Show more\": put what the folder is for first. Tester, lead or admin."},
	{name: "update_folder", method: mPatch, unscrubs: true, path: "/projects/{key}/folders/{id}", body: api.FolderUpdate{},
		desc: "Rename or move a folder, or change its description (Markdown, as in create_folder, 10000 characters at most), or its preconditions. parent_id moves it, with all that is in it, into another folder of the same kind; no_parent true moves it to the top level. It cannot go into itself or into a folder inside it. A new description replaces all of the old one: read the folder with get_folder, make your change in its full description, and send the description_rev of that answer with it. list_folders and search_project do not give description_rev, because they cut a long description. A folder with no description needs no description_rev. testgem refuses the save when another member changed the description first. Send only the field to change: no name keeps the name, no description keeps it, and \"\" removes the description. preconditions replaces the full list of the folder (folders of cases only) and needs preconditions_rev, as list_folders or get_folder gave it; testgem refuses the save when another member changed the list first. Each precondition is a state in one line (text), with optional setup steps (steps) that make it true. A precondition with shared_step true is a shared step: its steps are that one shared step (kind shared, shared_number), and its text is the title of the shared step (testgem sets it). tags replaces the tags of the folder (folders of cases only, 50 at most; [] removes all): each case in the folder and in the folders inside it counts as having them. Tester, lead or admin."},
	{name: "delete_folder", method: mDelete, path: "/projects/{key}/folders/{id}",
		desc: "Delete a folder and the folders in it. Their cases and shared steps stay, with no folder. Tester, lead or admin."},
	{name: "list_tags", method: mGet, path: "/projects/{key}/tags",
		desc: "List the tags that the cases and the folders of cases of the project use."},

	// ---- cases -------------------------------------------------------------
	{name: "list_cases", method: mGet, path: "/projects/{key}/cases", query: caseListQuery,
		desc: "List the cases of a project, one page at a time, with the total. Each case has its number, title, priority, tags, folder, owner and states. Use get_case for the steps. To find weak cases, read the pages (limit and offset), then get_case for the ones to compare."},
	{name: "search_project", method: mGet, path: "/projects/{key}/search",
		desc: "Search the folders and the cases of a project in one list, as the search page does. A folder is found by its name or description; a case by its ID, its title, or the name of its folder or a folder above it. A folder is found by the words of its description without the Markdown marks, and description_excerpt of a found folder is that plain text: of a long description only the part with the words, with \"…\" where it is cut. get_folder gives the full Markdown. Best match first. The answer has the count of each kind and of each filter option (facets). Folders show only for words with no filter of status, priority, owner or tag. With no words and no filter the answer is empty.",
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
		desc:     "Make a new case. " + caseParts + "Tester, lead or admin."},
	{name: "save_case", method: mPut, unscrubs: true, path: "/projects/{key}/cases/{number}", body: api.CaseSave{},
		bodyDesc: "The full content of the case, as get_case gives it, with your changes. base_version is the version that get_case gave.",
		desc: "Save a case: this replaces its content and makes a new version. Send all fields; a field that you leave out becomes empty, except definitions: no definitions keeps them. A save with no change makes no version. " + caseParts +
			"Keep the row_key of each row that exists, and the id of each definition that exists, so that the mentions stay linked to it. Send 0 as the number of a new row: testgem gives it its number. A definition that you send with no category loses its category. " +
			"A step with no image keeps the screenshot of the old step with the same action. Tester, lead or admin."},
	{name: "get_screenshot_upload_link", method: mPost, path: "/projects/{key}/step-images/links",
		desc: "Get a one-time link to upload one picture: the screenshot of the expected screen of a step (a step of a case, a line of a shared step, or a setup step). " +
			"Send the file with the command of the answer (curl, with the path of your picture in place of /path/to/picture.png): a POST of a form with the field \"file\". " +
			"The link takes one picture, until expires_at (15 minutes). PNG, JPEG, GIF or WebP of max_bytes or less. " +
			"The upload answers with the screenshot: put {\"id\": \"<its id>\"} as the \"image\" of the step, and save the case, the shared step or the folder. " +
			"A picture that no save uses goes away after a day. You cannot read a screenshot. Tester, lead or admin."},
	{name: "move_case", method: mPatch, path: "/projects/{key}/cases/{number}", body: api.CaseMove{},
		desc: "Move a case to a folder (folder_id, or no_folder), or archive it (archived true, for example a duplicate) or take it out of the archive (archived false). Tester, lead or admin."},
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
		caseListQueryOf("sort"), caseListQueryOf("dir"),
	}, desc: "Get the place of a case in the case list (position of total) and the previous and next case, in the order of sort and dir (by number by default)."},
	{name: "get_case_code", method: mGet, path: "/projects/{key}/cases/{number}/code", query: []mcpQuery{testQuery},
		desc: "Get the tests of an automated case (Playwright or Gherkin scenarios), as the last sync stored them. A case can have more than one test, for example one for each data row: tests lists each one with its rows (all_rows, or the row numbers; rows_unknown when the test computes its row and no CI report named it yet) and its compare. rows.untested are the data rows that no test covers: CI runs leave them out, and a person tests them in a manual run. clashes are the rows with more than one test (rows is empty for a case with no rows): one row must have one test, so merge the tests, split the row, or make a new case. The other fields are about one test (test_id): the one of the input test, else the one that most needs a person. steps are the steps of the code; background is the lines of the Background of a Gherkin scenario. code of a Playwright test starts with the beforeAll and beforeEach blocks of its file that run for it. compare says if the test follows the case: same, differs (a person must look: findings say why, each with the step of guide that it is about, or step 0 for the whole test), waiting (the check waits for the AI: wait says why), off, gone. testgem checks each change of the test against approved_code, the code at the last OK: fewer checks or steps, or a new skip, always go to a person; the AI judges each other change (note is its reason). guide is the steps of the case. pre_diffs and step_diffs are the rows whose words differ: the preconditions next to the Background, and the steps of the case next to the steps of the code. Other words are no drift by themselves. same_rows counts the same rows."},
	{name: "get_case_code_map", method: mGet, path: "/projects/{key}/cases/{number}/code-map",
		desc: "Get the code of a case in the code map: each unit that links the case, with its range of lines, state, the other cases of the unit and a link to the lines on GitHub, and the last save of the map."},
	{name: "update_case_from_code", method: mPost, path: "/projects/{key}/cases/{number}/code-update", query: []mcpQuery{testQuery},
		desc: "Ask the AI of testgem to change a case so that it says what its test code does, for a case whose compare is differs. The own preconditions of the case come from the Background of a Gherkin scenario, with no model call when only they differ. The proposal comes to the AI inbox and always waits for a lead or an admin: its accept takes the code now as the approved code. Tester, lead or admin."},
	{name: "accept_case_code", method: mPost, path: "/projects/{key}/cases/{number}/code-ok", body: api.CodeAccept{}, query: []mcpQuery{testQuery},
		desc: "Say that the test of a case is right as it is (\"This is fine\"), for a case whose compare is differs. Send the review_rev that get_case_code gave: testgem refuses when the test or the case changed after that. testgem takes the code now as the approved code, and compares the next change with it. Use it only when a person decided so. Lead or admin."},
	{name: "draft_code_issue", method: mPost, path: "/projects/{key}/cases/{number}/code-issue-draft", query: []mcpQuery{testQuery},
		desc: "Get a draft of a GitHub issue (title and body) that asks to change the test of a case, for a case whose compare is differs. It files nothing. Tester, lead or admin."},
	{name: "file_code_issue", method: mPost, path: "/projects/{key}/cases/{number}/code-issue", body: api.CodeIssue{}, query: []mcpQuery{testQuery},
		desc: "File a GitHub issue in the repository of the project that asks to change the test of a case, and link it to the case. The case still shows differs until the test changes. Tester, lead or admin."},
	{name: "get_case_results", method: mGet, path: "/projects/{key}/cases/{number}/results",
		desc: "Get the results of a case in its last 50 runs, and the last result of each data row."},
	{name: "set_case_quarantine", method: mPut, path: "/projects/{key}/cases/{number}/quarantine", body: api.QuarantineRequest{},
		desc: "Put a case in quarantine (on true) or take it out (on false). A case in quarantine runs, but it does not count for the pass rule. Lead or admin."},
	{name: "list_case_issues", method: mGet, path: "/projects/{key}/cases/{number}/issues",
		desc: "List the GitHub issues linked to a case, with their title and state."},
	{name: "link_case_issue", method: mPost, path: "/projects/{key}/cases/{number}/issues", body: api.IssueLinkRequest{},
		bodyDesc: `issue is "#12" or the address of the issue.`,
		desc:     "Link a GitHub issue to a case. Tester, lead or admin."},
	{name: "unlink_case_issue", method: mDelete, path: "/projects/{key}/cases/{number}/issues/{issue}",
		query: []mcpQuery{{name: "repo", desc: "owner/name of the repository of the link, when the case has the same issue number in two repositories."}},
		desc:  "Remove the link between a case and a GitHub issue. Tester, lead or admin."},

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
			{name: "kind", desc: "Only the proposals of one kind. The list has the newest 200, so use it when counts says that more wait.", enum: []string{"draft", "gap", "stale", "label", "dup", "drift"}},
		}},
	{name: "decide_ai_proposal", method: mPost, path: "/projects/{key}/inbox/{id}/{action}", body: api.SuggestionEdit{}, bodyOptional: true,
		bodyDesc: "Only for accept of a proposal that updates a case: the title, preconditions and steps to use in place of the proposal. Leave it out for a plain accept.",
		desc:     "Accept, reject or undo a proposal of the AI of testgem. A tester decides case drafts and failure labels; a lead or admin decides the others."},
	{name: "reject_ai_proposals", method: mPost, path: "/projects/{key}/inbox/reject", body: api.InboxReject{},
		bodyDesc: `Give kind (draft, gap, stale, label or dup) for all waiting proposals of that kind, or ids for 500 proposals or less. With kind, up_to leaves the proposals with a higher ID.`,
		desc: "Reject many waiting proposals of the AI inbox in one step. All of them change or none, and a reject has no undo. A reject of a case draft archives the draft. IDs that do not wait any more are skipped. " +
			"The proposals about test code (kind drift) need a decision for each one. A tester rejects case drafts and failure labels; a lead or admin rejects the others."},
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
		desc: "List the definitions that a text can mention with [[name]]: named descriptions of the objects that the tests need, for example a product with its prices. With all: each definition of the project and of its folders, the ones of the project first. With no folder and no case: the definitions of the project. With folder: the ones of that folder and the folders above it (the nearest first), then the project. With case: the own definitions of the case first, then the ones of its folders and the project. When two have one name, the first one in the list is the one that a mention finds. " +
			"A definition with a category has it before its name in a mention: [[Product: Blue mug]]. The name alone finds it too, and the save adds the category. " +
			"When the text of a definition is a JSON object or list, a mention can point to one value in it: [[Order.items.0.price]] (a dot before each key; a list item is its number, from 0).",
		query: []mcpQuery{
			{name: "folder", desc: "The ID of a folder of cases."},
			{name: "case", desc: "The number of a case: 12 for CHK-TC12."},
			{name: "all", desc: "true: each definition of the project and of its folders."},
		}},
	{name: "get_definition", method: mGet, path: "/projects/{key}/definitions/{id}",
		desc: "Get a definition: its text, the cases, shared steps, folders and data sets that mention it now, and its changes."},
	{name: "create_definition", method: mPost, path: "/projects/{key}/definitions", body: api.DefinitionInput{},
		desc: "Make a definition of the project, or of a folder of cases with folder_id (for each case in that folder and in the folders inside it). A definition of one case is part of the case: send it in the definitions of save_case. It can have the name of a definition of the project, and takes its place in that case. " +
			"Give a category when the name alone does not say what the object is: a word such as Product, Coupon or Page. Use one that the project has (list_definitions with all) before a new one. " +
			"The category is part of the sentence: write \"Add the [[Product: Blue mug]]\", not \"Add the product [[Product: Blue mug]]\". Tester, lead or admin."},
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

// testQuery is the input of the tools about one test of a case.
var testQuery = mcpQuery{name: "test", desc: "The ID of a test of the case (tests[].id of get_case_code). Without it: the test that most needs a person."}
