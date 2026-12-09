# Decisions: github

Decisions about the GitHub connection state (token and repository checks). Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-09 (owner confirmed): the GitHub connection state

- The owner asked for a warning before a sync when GitHub is not connected, or when the token was removed or stops to work. The owner chose the stored state ("option 2") and approved the design (canvas version 149, artboard `GitHubStates`): "go ahead".
- An amber notice below the page bar of the overview and of the Automation page, for each member of the project, as "AI is paused". Not on the other pages: only the sync stops.
- Admin › Integrations shows "Not connected", "Connected as …" or "Token refused", the projects that wait for GitHub, and the repositories that the token cannot see.
- The Repository field (project settings, New project) warns below the field. The warning never blocks the save.
- The repository step of the setup list is done only when testgem can read the repository.

## Decisions made in the GitHub state build (the owner has not reviewed these)

- Storage (`github_state.go`, migration `0032`): the settings row `github_state` (refused, since, the words of GitHub) for the token of the install, and `projects.repo_state` ('' not checked, `ok`, `unseen`) for each project. A new address clears `repo_state`. A new token, no token or another API address clears the refusal and the `repo_state` of each project, in the transaction of the save (`saveGitHubSettings`), because the old states say nothing about the new settings.
- Each answer of GitHub tells the state of the token (`github.Client.OnAuth`, `noteGitHubAuth`): a 401 marks the token refused, and another 2xx or 4xx answer (also 403 and 404) clears the refusal. A 3xx or 5xx answer can come from a proxy or an outage, and changes nothing (code review fix, 2026-12-09). The answer counts only when the call used the token and the API address that are stored now (as `setAIState`). Each answer costs one read; a write comes only with a change. A request that does not reach GitHub changes nothing.
- testgem checks the repository of a project at each sync, at a create or a save with a new address (10 seconds at most, `repoCheckWait`), and for each project after an admin saves a token or selects "Test token" (`recheckAllRepos`). A person waits for that check, so it stops at the first refusal, at the first check with no answer, and after 30 seconds (`repoRecheckBudget`); the sync checks the rest. A check that gets no answer keeps the old state. A check that fails after a save goes to the log, and the save answers with the saved project or settings (code review fix, 2026-12-09).
- `Project.repo_access` (`RepoAccess`: `ok`, `unknown`, `no_token`, `refused`, `unseen`, `bad_address`) is in the answers about one project only (get, create, update), and null for a project with no repository. The setup list counts `unknown` as done, so a project is not marked before the first check.
- `GET /api/github/repo-check?repo=…` (a lead or an admin of the install) checks an address for the field and stores nothing. `POST /api/admin/github/test` asks GitHub again about the saved token. Both are in `mcpNotOffered`; `get_project` gives the access of a project. Over MCP the fields of `repo_access` are plain (`repo` joins `plainFields`), so a secret value does not change the address. `GitHubSettings` has `refused`, `refused_at`, `reason` and `projects`.
- Who gets a button in the notice: an admin for the token ("Connect GitHub", "Add a new token"), a lead or an admin of the install for the address ("Check the address"). The others read who must fix it.
- The field checks a changed address when the person leaves it (`RepoField` in `GitHubNotice.tsx`). "testgem can read this repository." shows only after a change; at rest a good state shows nothing.
- The state `bad_address` (the address is not `owner/name` of a repository) has a notice and a field warning too. The approved design (version 149) did not have it; the design has it since version 151.
- Admin › Integrations leaves a project with a `bad_address` out of the projects that wait for GitHub: a token cannot fix it, and the notice of the project says so.
- A refusal of the token makes no entry in the audit log: the log has no member or AI as its actor.
