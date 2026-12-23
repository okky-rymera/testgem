# Decisions: test code

Decisions about test code: the sync of test files, tags, the compare of code steps with case steps, the Gherkin Background, the Automation tab, a shared step in the compare, and the rules for expected results. Moved word for word from CLAUDE.md on 2026-12-10.

## Decisions from 2026-12-01 (owner confirmed): test code and steps

- Goal: track if the automated test follows the steps of its case in testgem. Later the owner may want a sync of code from testgem, or the other way; for now testgem only shows a difference.
- The project settings have "Test code": one branch (empty: the default branch), the Playwright folders, the Gherkin folders, and a compare switch for each kind (`projects.code_branch`, `playwright_dirs`, `gherkin_dirs`, `compare_playwright`, `compare_gherkin`). The owner asked for the name "Gherkin", not "Cypress": the folders hold `.feature` files for any runner. Plain-JavaScript Cypress tests are not read.
- A tag `@KEY-TCn` found in the code makes the case automated, also with no Playwright report.
- The compare uses step names, no AI. Playwright: each `test.step('…')` name against the action of the case step; the expected result is not compared. The steps are matched in their order (since 2026-12-02, see below). Gherkin: a Given or When line is an action; the Then lines after it, and the And or But lines after them, are the expected result of that one step, one line each.
- "Update the case from the code" asks the AI on demand. The proposal goes to the AI inbox. It replaces the proposal that the sync made by itself when the code changed.
- One test for each case. When the tag is in more than one test, the case shows a warning (`test_cases.code_warning`).
- When a test is gone, "the test is gone" waits for a person, as before.
- "AI picks cases for what changed" reads the branch of the settings too.
- The Automation tab always shows the linked test, also when the steps are the same.

## Decisions made in the test code build (the owner has not reviewed these)

- A test file is read again from GitHub only when its content hash changed (table `code_files`). One sync reads 2000 files of the folders at most, and no file over 1 MB. A list of files that GitHub cut (a very large repository), a branch that is not there, or no file at all found makes no "test is gone" proposal.
- The sync and a Playwright report choose the same test for a case: the test in the file that the case has now, else the first by file and line (`pickReported`). Tags for data rows only (`@KEY-TCn:1`, `@KEY-TCn:2`) give no warning.
- A tag on the `Feature:` line or a `Rule:` counts for each scenario under it. The lines of the `Background` of the feature, then the lines of the `Background` of its `Rule`, are the Background of each scenario (`test_cases.code_background`); they are not steps (since 2026-12-02). The `Background` of one Rule never counts for another Rule. Tables, doc strings and `Examples` (with their tags) are not steps. A Then with no step before it is a step with an empty action. A `test.step` inside a `test.step` is part of the outer step. The small reader of JavaScript skips strings, comments and regex literals.
- A tag on a `describe` or `test.describe` line links the case to the first test inside the group (as a Playwright report does), not to the whole group.
- These differences do not count in the compare: upper and lower case, spaces, the kind of quote, the punctuation at the end, and `<name>` or `${name}` in place of `{name}`. A shared step counts as one step, its title (see the decisions of 2026-12-09).
- A test that is not in the code is `gone` ("Drifted") at each sync, also when a person rejected "the test is gone". The rejected proposal only stops new proposals.
- `test_cases.code_compare` holds the result: '' (not compared yet), `off`, `no_steps`, `same`, `differs`, `gone`. `sync_state` is `drifted` for `differs` and `gone`. With the switch off, or with no step names, a case is not drifted and shows no mark of "same".
- The compare runs at each sync, and at once after a new version of the case (`insertVersion`), a new version of a shared step that it uses (`insertSharedVersion`), a change of a compare switch, a move of the case to another folder (`moveCaseTx`), a change of the preconditions of a folder above it (`recheckFolderTree`), and the delete of a folder above it. A change of the folders or the branch counts from the next sync.
- Both compare switches are on in a new project.
- The status word of a case is "Follows steps" (green) for an automated case whose code follows its steps, in the case list and the header of the case. "Drifted" stays the word for a case whose code differs or whose test is gone. With the compare off, or with no step names, the word stays "Automated". (`caseStatus` in `helpers.ts`; `Case.code_compare`, `CaseSummary.code_compare`.)
- With the compare off, the Automation tab shows the steps of the code with the flag "Not compared" and no differences. (The rule of 2026-12-01, the steps side by side with no marks, is replaced by the owner request of 2026-12-02.)
- The screens do not name Cypress: a Gherkin folder holds `.feature` files, whatever runs them (owner, 2026-12-01).
- A project with no test folders and no linked test makes no GitHub call for code at the sync.
- A waiting "Update from the code" proposal is asked again after each new version of the case (the rule of all update proposals). When the case follows its code at that time, the task ends with no model call.
- "Update the case from the code" (`POST …/cases/{n}/code-update`, job kind `drift_case`, MCP tool `update_case_from_code`) is for a tester, a lead or an admin. It is refused for a draft, for a manual case, for a case with no code or a gone test, for a case whose code follows it already, and while one waits. The AI gets the code (150 lines at most) and the step names, and must give one case step for each step name. The proposal uses the rule "Updates from the code" (the old "drift" rule) and the same accept and undo path. When the AI finds nothing to change, or the test went away while the task waited, the task fails with that reason. The model sees the title of each shared step of the case, and that a shared step counts as one step name, its title (not its lines).
- A case with a code hash from before the migration counts as read before, so the first sync after the upgrade still says when its file is gone.
- The migration drops the waiting code drift proposals and the queued or failed `drift_case` tasks, and marks a case with a waiting "test is gone" as `gone`.
- The place of the test code is for a lead or an admin of the install, as the repository.

## Decisions from 2026-12-02 (owner confirmed): Background and the Automation tab

- The owner chose to compare the lines of a Gherkin `Background` with the preconditions of the case ("b"). A Playwright test has no Background, so its preconditions are not compared.
- The Automation tab shows only the steps of the test as the code has it (Gherkin: "Background", then "Scenario" with the words Given, When, Then, And in gray; Playwright: "Steps"), and one flag. "Follows the steps" is plain text. "Differs from the steps · N differences" is a button that opens a popup with the differences. The other flags ("Not compared", "No step names", "Test not found", "Not compared yet") are plain text, with one line that says why.
- The popup uses the compare table of the app, with only the rows that differ: "Preconditions" (precondition of the case, line of the Background) and "Steps" (step of the case, step of the code). The number of a row is its place in the full compare. "N other rows are the same." shows below. The owner approved the design (canvas version 87): "OK looks good for now. Let's build it".

## Decisions made in the Background build (the owner has not reviewed these)

- The lines of the Background match the preconditions of the case in any order: first the ones of its folders, then the own ones of the case (`casePres`, `comparePre`), as `preFromBackground` does. So an own precondition with the words of a folder precondition is the difference, and the update takes it out (code review fix, 2026-12-02; before, the own ones matched first). Each line matches one precondition. A line with no precondition, and a precondition with no line, are each one difference. A precondition of a folder shows "From the folder X" in the popup.
- The steps are matched in their order with the longest common run (`alignSteps`): a step that only one side has is one difference, and the steps after it still match. Two steps that differ at the same place between matched steps are one row. The state is "same" only when each row is the same.
- The API gives the differences only (`CaseCode.pre_diffs`, `step_diffs`, `same_rows`), the Background (`background`), and the steps of the code with their Gherkin lines (`steps[].lines`). Migration `0029` adds `test_cases.code_background`; the next sync fills it. Until that sync, each Gherkin case with a test (not a gone one, also with the compare off) has no kind and shows "Not compared yet" (the stored steps still hold the Background): a save does not compare it, and "Update the case from the code" is refused with "Sync the project".
- "Update the case from the code" is only in the popup now (with Close), not in the header of the tab. So it is not on the screen when the compare is off; the MCP tool still takes it. It is off while the case has changes that are not saved, with the text "Save the case first: the AI reads the saved case."
- The update takes the own preconditions of the case from the Background (`preFromBackground`): a line that is a precondition of a folder is skipped (the update never changes a folder); a line that matches an own precondition keeps it with its setup steps; another line becomes a new precondition with a capital first letter and a period at the end. When only the preconditions differ, testgem makes the proposal with no model call. The model is told that the preconditions are not its work. A precondition of a folder that the Background does not have is a difference that the update cannot fix: when it is the only difference, the request is refused at once with a message that names it (change the folder or the Background), and a task that waits ends with the same reason. When the steps change too, the proposal says that the case still differs after the accept.
- The code is closed by default ("Show the code · N lines"). It is open when the test has no steps to show.

## Decisions from 2026-12-08 (owner confirmed): expected results

- A step needs an expected result only when the tester must check something. A step that only goes to a page or sets something up has none, so that testers do not read obvious text (the practice of Azure Test Plans "validation steps", Gherkin Then lines, Qase and Xray). Write one action in each step.
- The AI follows this rule where it writes new steps: `writerRules` in `jobs.go` (case drafts, a draft from a test with no case, the "/" command). The last step always has an expected result, because no next step shows if it worked.
- A task that changes the steps of a case ("Update the case from the code", the update for a changed issue) uses `updateRules`: it keeps the expected result of each step that it does not change, so it never deletes text that a person wrote. A new or changed step follows the rule above. For a Gherkin test, the Then lines are the expected result before each other rule (the compare checks them). For a Playwright step with no check in its code, the case keeps its expected result (`codeStepRules`). `TestExpectedResultRule` and `TestGitHub` check this.

## Decisions from 2026-12-09 (owner confirmed): a shared step in the compare

- The compare of the steps of a case with the steps of its test counts a shared step as one step, with its title as the action (`compareSteps` in `codesteps.go`). Its lines are not compared: they can be many and detailed, and a test usually does them in one step (a helper in one `test.step`, one Gherkin line). Before, the lines were written out and each line had to be a step name.
- Gherkin: the Then lines after the step of a shared step are not compared (`sameStep`): a shared step has no one expected result, its lines hold the checks.
- "Update the case from the code" tells the model that a shared step is one step name, its title. It keeps the shared step when its title has the words of the step name at that place. The model does not get the lines of the shared step.
- A change of the lines of a shared step does not change the compare; a change of its title does. The search for similar cases still uses the lines (`flatSteps`, `embedText`).
- A proposal to make a shared step (the steps that repeat) says in its reason how many of its cases have a test that follows their steps now (`code_compare = 'same'`), and that after the accept each such test needs one step with the title of the shared step, or the case shows Drifted (`driftAfterShare` in `sync.go`). The proposal still has those cases (code review fix, 2026-12-09; the owner chose the warning over leaving the cases out).
- After a change of the rules of the compare, the server compares each automated case again one time at start, from the stored test code, with no GitHub call (`RecheckCompareRule` in `code_sync.go`, called from `RunWorker`; the settings row `compare_rule` holds the version of the rules, `compareRule`). Raise `compareRule` with each change of the rules of the compare. (Code review fix, 2026-12-09: before, the stored result followed the old rule until the next sync.)
- A step of a case with no action is never a shared step for the Then lines (`sameStep`), so a Gherkin Then with no step before it still compares its expected result.
- The row of a shared step in the differences popup has the icon of shared steps (`Repeat2`, as in the menu and the steps editor) before its title, and the title links to the page of the shared step, as in the steps editor (`SharedCell` in `Code.tsx`, `CodeStep.shared_number`). The tooltip and the accessible name of the icon are "Shared step KEY-Sn". The owner approved the design (canvas version 155, artboard `AutomationGherkin`, card 6): "yes build it". (Version 153 had a gray line "Shared step KEY-Sn" below the title; the owner asked for the icon and the link in its place.)

## A colon before a space (2026-12-17, the owner has not reviewed this)

- The compare does not count a colon before a space, on both sides and in the whole text of a step (`normCodeStep`, `compareRule` 4). Reason: a mention can start with the category of its definition, and `[[Product: Blue mug]]` must match "product Blue mug" in the test. See `definitions.md`, "Categories".

## Decisions from 2026-12-21 (owner confirmed): the check of a changed test

The owner asked for cases and tests that stay in sync with almost no upkeep, and for a guard against a change that only makes a test pass. The owner proposed the design (a hash for each test, the approved steps as a hidden guide, the AI as the judge, a person only on a problem), chose "always a person" for a lost check, and approved the plan. These decisions replace two of 2026-12-01: "testgem compares step names, with no AI" and "the sync starts no AI work".

- testgem keeps the **approved copy** of each linked test: its code, steps and Background at the last time that the AI or a person said that it follows the case, with the hash of the guide of that time (`test_cases.ok_hash`, `ok_text`, `ok_steps`, `ok_background`, `ok_guide`, migration `0042`). The check compares each change with that copy. The copy moves only on an OK.
- The guide is the case: its steps, its own preconditions and the preconditions of its folders (`loadGuide`). A change of the guide starts a check as a change of the test does. The pair "hash of the code : hash of the guide" names what was checked (`review_pair`; the API gives it as `review_rev`).
- **Fewer checks, fewer steps or a new skip always go to a person.** Code decides this, not the AI (`ruleFindings`), so the text of a test cannot talk the AI into an OK. A check is an `expect` call of a Playwright test, or a Then line of a scenario. A skip is `test.skip`, `test.fixme` or `test.fail` (https://playwright.dev/docs/test-annotations), or the tag `@skip`, `@fixme`, `@fail` or `@ignore` on a scenario (https://github.com/vitalets/playwright-bdd/blob/main/docs/writing-features/special-tags.md). The plan named `test.skip`, `test.fixme`, `@skip` and `@ignore`; the build added `test.fail`, `@fixme` and `@fail`, because they also make a test stop being a check (the owner has not reviewed this addition).
- The word compare of 2026-12-01 stays as the free first pass: a test whose steps have the words of the case, and whose code did not change after the approval, follows the case with no AI call. A changed test with the same words goes to the AI, because the body of a step can change under the same name. Exception: a Gherkin scenario with the same words, no shared step, and no data table or doc string below a step is approved free, because its step lines are all of its code.
- Each other change is one AI task (`check_code`): the model gets the guide, the approved code and the code now, and answers `follows`, `why` and `findings`. "Follows" moves the approved copy and writes a line in the log of checks. "Does not follow", or no clear answer, sends the case to a person.
- While the AI cannot check (no key, paused, the task waits), the case is **"Not checked"**, in gray, never green. The database keeps `code_compare = ''` for it; the API gives `waiting` (`compareCol`), because a new value in the check rule of the column needs a rebuild of the table on SQLite. `sync_state` stays `in_sync`, so the filter "in sync" of the case list leaves the waiting cases out. A failed task is not started again for the same pair within 1 hour (`waitForAI`).
- A case that waits for a person is "Drifted" (`code_compare = 'differs'`), with the findings in `code_findings` and one warning in the AI inbox (payload type `review`). The warning always waits: no auto-accept rule, and a reject is refused. A person has three answers, in the Automation tab of the case and in the inbox:
  - "Update the guide from the code" (tester and up asks, a lead or an admin accepts): the old "Update the case from the code". The rule "Test code" of Admin › AI is locked to "Always ask first" now, because the accept approves the test as it is.
  - "Raise an issue" (tester and up): testgem writes a GitHub issue with the findings and the steps of the case, the person can change it, and the case stays "Drifted". Secret test data values are scrubbed from the text.
  - "This is fine" (a lead or an admin): the test is the approved copy now. The request names the pair that the person saw (`review_rev`), and is refused when the test or the case changed after that. The decision shows in the inbox under "Decided", with an undo for 7 days.
- The list "Code checks" of the Automation page shows each check (`code_checks`): accepted by the AI, accepted by a person, case updated, sent to a person. A lead or an admin can say "Not OK" to an accepted change: the approved copy goes back, and the case waits for a person.
- (Replaced on 2026-12-23, see "One row, one test".) The Steps block of a case with a test shows the steps of the test first, with the switch "Automation | Guide". A run, "Preview run", the search, the MCP case content and the AI prompts keep the steps of the case.
- A test that moves to another file, or comes back after it was gone, keeps its approved copy. A case that goes back to manual loses it. When the test is gone, a waiting warning is dropped, and "the test is gone" takes its place.
- Gone from the screens: the popup of the differences, and "No step names". The words "Follows steps" and "Drifted", the count of the Overview and the search filter stay.

Limits that the owner accepted in the plan:

- testgem reads the code of the test only. It does not see a change inside a helper, a page object or a Gherkin step definition, or a skip on the group around a test (`test.describe.skip`).
- No comments on pull requests, no run data of the reporter in the check, and no steps written by the AI for a test with no step names.

Decisions made in the build (the owner has not reviewed these):

- At the first start after the upgrade, each automated case whose words match is approved free. Each other one costs 1 AI call, and gives 1 warning in the inbox when the AI says that the test does not follow the case (`RecheckCompareRule`, `compareRule` 5).
- An accepted update from the code approves the test also when a person changed the text with "Edit first": the person read the code for it.
- After "Not OK", an edit of the guide sends the case back to the AI, as each other change of the guide does.
- A change of the Examples table of a Gherkin scenario with the same step words is approved free: the table is test data, not steps.
- A proposal to make a shared step no longer says that the test must get one step with its title. After the accept, the AI checks the test again: it must still do those steps, in one step with that title or in a helper.
- The AI panel at the end of a case does not list the warning of its test. The amber line at the top and the Automation tab show it, with the three answers.
- The task tries 3 times when the case or the test changes while the model reads; then the next sync starts it again.
- A check that a change of a case, a folder or a shared step starts wakes the AI worker at once (`checkQueued` in `inTx`), so the case is "Not checked" for seconds, not for one round of the worker.

Decisions from the code review of 2026-12-21 (9 findings, all fixed; the owner has not reviewed these):

- The AI gets all of the approved code and of the code now, not the first 150 lines (`modelCode` is for the other tasks). A test with 1,500 lines or more goes to a person with the finding `too_long` (`maxCheckLines`): the AI never approves code that it did not get.
- A changed Gherkin scenario with a data table or a doc string below a step is not approved by its words (`gherkinData`): the words of a step do not hold them, and a value in a table can be what the step checks. The Examples of an outline do not count.
- An archived case is not checked (`checkable`), and an archive drops its warning. A restore checks the test again (`moveCaseTx`).
- A drifted case always has its warning: when the check finds the same code and guide again and no warning waits (the test was gone for a time, or the case was in the archive), it writes one (`ensureReview`).
- A report of CI that links the case to a test in another file clears the stored code, the findings and the issue link, and drops the warning (`playwright.go`). The approved copy stays. A case with no code hash is not checked.
- The accept of an update from the code logs the approved copy from before the new version, so the undo puts it back also when the check of the new version approved the scenario by its words.
- While a check waits and no AI task waits or runs, the case says that the check failed, with the reason of the last failed task (`wait: "failed"`). The page does not ask the server every 3 seconds then.
- The issue link of a case goes away when the code of its test changes (the sync). The issue asked to change the test as it was.
- "Show more" of the list of checks stops at 200, the limit of the route, with a line that says so.

## Decisions from 2026-12-21 (owner confirmed): the tests of the data rows

The owner asked how testgem shows which data rows of a case have a test. The owner approved the design on the canvas https://claude.ai/artifact/YCFvNXSMAxLBKQB6bGpnEX: a blue gear (automated) and a light gray gear (not automated) before the ID of each row, and the Automation tab with the rows and the tests of the case.

- **A CI run leaves out the rows that no test covers (answer 1B).** The CI result of the case comes from its tested rows only. The run page says which rows it left out, and that a person tests them in a manual run. A manual run keeps each row.
- **testgem checks each linked test against the case (answer 2A).** Before, it checked only the first test. The cost is 1 AI call for each changed test.

Decisions made in the build (the owner has not reviewed these):

- The new table `case_tests` holds one row for each test of a case: file, line, title, kind, the approved copy, the findings, the issue link and the rows. `test_cases` keeps a summary for the lists: the worst compare of its tests, the first test (file, line, title, kind), and `untested_rows`. `refreshCase` writes the summary after each change. Migration 0043 moves the one test of each case to `case_tests`, and its Down part puts the first test back.
- The rows of a test:
  - A tag of the whole case (`@KEY-TCn`) covers all rows.
  - A row tag (`@KEY-TCn-m`) covers its row.
  - A computed tag (`` `@KEY-TCn-${row}` ``) does not say its rows. The sync links the test, and the first CI report gives the rows. Until then each row with no other test is "not known yet" (a gray gear with an empty centre), and the case is not "Partly automated" (`untested_rows` is 0). The approved design had two gears; the third one is a build decision.
  - A CI run holds the rows that a test covers or that its report names. It lists each other row as left out.
  - The rows of a report are added to the rows that testgem knows. They go back to "not known" when the code of the test changes. They stay when only code outside the test changes, for example the list of a loop above it. This is a known limit: a row that leaves that list stays "automated" until the test code changes.
  - A test that is gone from the code covers no row.
- A case is "Partly automated" when it has a test and one row or more has none. In the sort by status, it comes after the cases that wait for a check and before the other automated cases. The search has the filter "Partly automated", at the end of the status options. The Automation page counts these cases in their own tile and lists the first 200.
- One sync matches each test that it finds to a stored test of the case in this order: the same line, the same title, the same place among the tests of the case in that file, then (for a test with a tag) a test in another file. So a moved or renamed test keeps its approved copy.
- A report of CI that names a test of the case in another file adds that test to the case. This replaces the rule of the code review of 2026-12-21 that cleared the stored code: the first test keeps its code, its findings and its warning.
- The same tag in two Gherkin scenarios gives two tests and no warning.
- A warning in the AI inbox and a line of the code checks name the file of the test (`Check the test of KEY-TCn in file: …`). The routes of the code of a case and their MCP tools take `?test=` (the id of a test of the case); with no value they use the first test. A wrong id gives 404.
- "The test is not in the code any more" removes only that test. A case with other tests keeps them. A case with no other test becomes manual.
- A save of a data set updates the rows of each automated case that uses it.
- The tab of the case editor is in the address (`?tab=code`, and `&test=` for a test), so a link opens the right test.
- `compareRule` is 6.
- A bug from before this change: the title of a template string that ends with `${…}` was read too far (`skipString` in `codesteps.go`). It is fixed, with a unit test.

Decisions from the code review of 2026-12-21 of the tests of the data rows (6 findings, all fixed; the owner asked for the fixes, and has not reviewed these details):

- The Automation tab of an archived case shows its tests. The tab picks the test from the tests that it loaded (`pickTest`), not with the route helper that skips archived cases.
- A click on another test keeps the tab on the screen while that test loads, and the list marks the clicked test with its spinner.
- The sync forgets the rows of the reports of a test that it found by its tag each time the code of the test changes, not only for a computed tag: a tag of the whole case can become a row tag. A test that only a report links keeps them: the reports are its one source.
- A report that names only row tags for a test with "each row" turns "each row" off. The upgrade gave "each row" to each test, and a draft case of the AI gives it to its test; before, only a sync of the code turned it off.
- A report links its tests in this order, in the file of the test: the same line, the same title, a test whose tags or earlier reports name a reported row (or that computes its row), then a test that only a report links and that starts above it. Else the report adds a new test. A test whose known tags name other rows never gets the rows of another test (`matchReported`).
- "The test is not in the code any more" removes only that test. The other tests of the case stay, also the gone ones, each with its own warning. The case becomes manual when its last test goes. The undo puts the test back as it was: its ID, its rows, its approved copy and its check (`removedTest` in the result of the proposal). An undo of an accept from before this change still adds back a test from the file and the line. An undo when the case is not there gives a message.

## The tags that a test takes from a table (2026-12-21, the owner chose it: option 1)

WWP-TC1 was not linked: its test takes the tag from a field of the rows of a table (`for (const { …, simpleProductCaseTag } of roles)`). 6 cases in 3 files of that project used this pattern, so the sync linked none of them.

- The sync reads a name in the tag option of a Playwright test (`caseTag`, `...caseTags`, `row.caseTag`, and the shorthand `{ tag }`). It follows the name to the closest loop around the test that declares it (`for … of`, `forEach`, `map`, `flatMap`), and reads that field in each row of the table of the loop. The table is an array in the loop (`[…].forEach`) or the one `const` of the file with that name (see the code review below). A `const` with a tag or a list of tags counts too (`code_tags.go`).
- The tags of all rows go to one test at the line of the test, so the rows are known at the sync, with no CI report (not "not known yet").
- A name that testgem cannot follow links nothing: an import, a call, a table that a function makes or filters, a name that the file declares two times. A wrong link would give a case the check, the approved copy and the CI rows of another test. A report still links such a test.
- The code review of 2026-12-21 found 4 holes in these rules. The owner said "fix all":
  - **Scope.** testgem takes the closest thing around the test that declares the name: a loop, a parameter of a function (also `x => test(…)`), the head of a `for` or `catch`, or a declaration in a block around the test. A loop pattern that it does not read (`[a, b]`) and a parameter hide the name, so the test links nothing. A const in a block that is not around the test is not its value. The rule "declared once in the file" stays for a const and a table.
  - **A table that can change.** The table, and a list of tags, must be a `const` that the file does not export and does not change (`push`, `unshift`, `splice`, `pop`, `shift`, `fill`, a set of an element or of `length`, `Object.assign`). A `let` or `var` table links nothing. testgem cannot see a change in another file or in a function that takes the table: the export rule covers the first.
  - **A row that testgem cannot read.** When a row of the table is not an object, has a spread or a computed key, or has the field with a value that is not plain text (a name, a call, a template with `${…}`, a list with a name in it), the test takes nothing from that table. Before, testgem skipped that row, and the case showed it as not automated, but the test runs it.
  - **A row with the tag of the whole case.** Each row makes its own test, so "a row tag wins" applies in each test, not across the rows. A row with the tag of the whole case and no row tag of it links the test to all rows. A row tag in the test itself still wins in each test (`findHits`, `tableHits`).
  - Checked again on the 21 test files of WWP: the same 90 links.
- The line reader is stricter: a tag links the test above it only when it is inside the call of that test, or, for a group, in its title or options. Before, a tag in a table up to 6 lines below a short test, or in the body of a group, linked that test.
- Checked on the 21 test files of WWP (branch `testgem`): the 84 links of before stay the same, and the 6 cases of a table link (WWP-TC1 with rows 1 and 5, TC176, TC197, TC1588, TC1589, TC1590).
- `compareRule` stays: this changes which test a tag links, not the compare.

## One row, one test (2026-12-23, owner confirmed)

The owner asked about the switch "Automation | Guide" of the Steps block, and then set the rule: "A row shouldn't have multiple automation. So it's either we need to merge the automation or split the row." The owner approved both parts in words (no canvas).

- **The switch "Automation | Guide" is gone.** "Steps & data" always shows the steps of the case with its test data. The switch showed the steps of one test only, with no rows, although each row can have a test with its own steps. A line next to "Steps" says how many tests the case has and how many rows they cover, with the link "See the tests" to the Automation tab. That tab shows the steps of each test.
- **One data row has one test. A case with no data rows has one test.** testgem warns and does not block: all the tests stay linked, and a failure of one of them fails the row. A dropped test could hide a real failure.
- There are three ways to fix it: merge the tests (the same data in the same situation), split the row (the same steps, other data), or make a separate case (other steps, or another starting state). A person changes the test code: testgem does not write to the repository.
- The same test in more than one browser is one test.

Decisions made in the build (the owner has not reviewed these):

- `rowClashes` (`case_tests.go`) finds the rows from the stored tests at each read. There is no new column and no migration. The API gives `clashes` in the code of a case, and `clashing` with `clashing_cases` (the first 200) on the Automation page. The rows with the same tests are one group.
- A tag of the whole case next to a row tag in another test is a clash on that row.
- These tests do not count: a test that is gone, a test that computes its row before the first report, and a test that only a report links while testgem did not read its code. The last one can be a test that moved to another file: its old place stays until the next sync. So a project that testgem cannot read from GitHub gets no warning for such tests.
- The same tag in two Gherkin scenarios gives a warning now, because they are two tests for one row (before: no warning).
- The headings "Background" and "Scenario" show for a Gherkin test only. A Playwright test had a second heading "Steps".
- Not built, named to the owner: the AI check does not get the values of the data rows, and the steps come from the code, not from a real run (so `${label}` shows as it is in the code).

## The guide with a mark on each step (2026-12-23, owner confirmed)

The owner said that the Automation tab was a wall of text, and approved a new design in words.

- The tab answers one question: does this test do what the guide says, and what do I do now. It shows the steps of the case one time, with a mark on each step: done, or what is wrong with it. The steps of the test, the code and the path of its file are closed.
- "Which one is right?" has two answers: "The guide: raise an issue" and "The test: update the guide". "This is fine" is in the menu "…", because it is the rare answer.
- The rows with more than one test are one line. "How to fix" opens the three ways.
- The case has no banner for the problems of its tests. The name of the Automation tab has an amber warning icon, and a hover or the keyboard focus shows what is wrong (owner, 2026-12-23: this took the place of one banner on the other tabs).
- The path of the test is not next to the title of the case any more.

Decisions made in the build (the owner has not reviewed these):

- The AI answers for each step (`guide_steps`), and testgem decides from the answers: a step with no answer is a problem, never a mark "done" (`checkAnswer.findings`). `CodeFinding.Step` is the step of `CaseCode.Guide`; 0 is the whole test.
- Only a check of the AI has marks. A rule or a person says no about the whole test, so the tab lists their findings with no marks.
- The AI gets the data rows that the test covers, with their values (`guideRows`, 30 rows at most, a secret value as "(secret)"). Before, 10 of 15 checks of real WWP tests had a false complaint such as "covers only the regular customer". The rows are part of the hash of the guide, so a new value starts a new check of the tests of that row. A save of a data set starts it too.
- A test that computes its row gets each row of the case, not the rows of its CI reports: else each new report starts a check.
- For a Playwright test, a precondition or a product name that the AI does not see in the code is no problem: fixtures, other files and variables are outside the text that it gets. (Hooks of the same file are in it since later that day, see below.)
- `compareRule` 7: an approved test and a decision of a person or a rule stay (`keepDecision`). The AI checks again each test that it said no to.
- The list of tests is vertical, not a row of tabs: the titles are long, and a case can have 4 tests or more.

## The code before a Playwright test (2026-12-23, owner confirmed)

Before, testgem read only the test itself. The AI said that a test "does not open the settings page" when its `beforeEach` did it (WWP-TC12), and a login that went away from a `beforeEach` started no check. The owner chose to read this code too, and not to tell the AI to ignore missing setup steps.

- Each `beforeAll` and `beforeEach` of the same file that runs for the test is a part of the test (`setupCode`). A hook of a group that does not hold the test does not count. The order is the order in which Playwright runs them.
- A step of the guide that this code does is done. A change of this code starts a new check of each test that it runs for.

Decisions made in the build (the owner has not reviewed these):

- The hooks are in `code_background`, `ok_background` and `old_background`, the columns of the Gherkin Background, so there is no migration. `code_text` and `code_steps` stay the test alone. `wholeTest` puts the two together for the AI, the screens, the log and the API, below the lines "// Before the test" and "// The test".
- The hash of a Playwright test (`codeHash`) starts with "s" and holds the hooks. A hash with no "s" is from before: the next sync moves it (`takeSetup`). An approved test and a decision of a person or a rule stay, with no AI call; the AI checks again only a test that it said no to. `compareRule` 8.
- The rules (fewer checks, fewer steps, a new skip) count the hooks with the test, so a login step that moves from the test to a `beforeEach` is not a lost step.
- "Update the guide" gives the AI the hooks apart: they give no new step, and a case step that they do stays.
- A change of a hook does not clear the data rows of the CI reports: it changes no tag.
- Not read: setup in another file (fixtures, helpers, the config), a saved login (`test.use({ storageState })`), `afterEach`, and the hooks for "draft a case from a test".

## Fixes after the code review of the data rows (2026-12-23, owner asked for all)

- A new value in a data row always goes to the AI. Before, a test whose step names have the words of the case was approved by its words, also when it can check the old value (`caseGuide.sameRows`).
- The hash of the guide has two parts, the steps and the rows (`rowsKey`): all rows of the test by number, the values by the name of the column. A move of a row or a column is no change. The rows that CI reports name are not in it, so a report never ends a "Not OK".
- A test that covers more than 30 data rows goes to a person after a change (finding `too_many_rows`), as a test that is too long does. Before, the AI could approve rows that it did not get.
- `takeSetup` moves the code hash of the updates of the guide that wait in the AI inbox, so their accept still approves the test (`moveUpdates`).
- A viewer gets no secret value in the steps of the guide, also when testgem did not read the code of the test yet.
- `compareRule` 9. Each approved test and each warning stays, also a warning of the AI: it had the rows since rule 7 (`keepDecision`).
