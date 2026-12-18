# @testgem/playwright

A Playwright reporter that sends test results to testgem.

## Setup

1. Add the reporter to `playwright.config.ts`:

   ```ts
   reporter: [['list'], ['@testgem/playwright', { project: 'CHK' }]],
   ```

2. Set these variables in your CI secrets:

   - `TESTGEM_URL`: the address of your testgem server, for example `https://testgem.example.com`.
   - `TESTGEM_TOKEN`: an API token. Make one in testgem, in "Your settings".

3. Link each test to its test case with a tag:

   ```ts
   test('pays with a saved card', { tag: '@CHK-TC128' }, async ({ page }) => { /* … */ })
   ```

   The tag is the ID of the case with an `@`. The letter case does not count. A tag with an old key of the project works too. A letter, a digit or `_` just before or after the tag makes it part of another word, so an email address such as `qa@chk-tc3.test` is not a tag.

   testgem does not read the old forms `@CHK-128` (before testgem added `TC` to the IDs) and `@CHK-TC128:2` (the place of a data row). Such a test gets no result. testgem lists it under "in code, no case" with the tag to write.

## Behavior

- The reporter sends results only in CI (`CI` is set). To send from your machine, set `sendLocal: true`.
- All shards of one CI job go in one testgem run. The run closes when the last shard reports.
- Set `TESTGEM_RUN_TYPE=nightly` to use the pass rule of the run type "Nightly".
- For a case with data rows, the tag `@CHK-TC128-2` sends the result to the data row with the ID `CHK-TC128-2`. The case editor shows the ID of each row. A row keeps its ID when it moves. A test with the tag `@CHK-TC128` counts for each row.
- In a loop over the rows, put the row number in the tag: ``{ tag: `@CHK-TC128-${row.id}` }``.
- When a test has the tag of the case and a row tag of the same case, the row tag wins.
- A tag for a data row that the case does not have gives no result. testgem lists the test under "in code, no case".
- The screenshots, videos and traces that Playwright makes for a failed test go to its result in testgem. Set `attachments: 'off'` to stop that.
- A test with no `@KEY-TCn` tag shows in testgem as "in code, no case".
- File paths go to testgem from the top folder of the git repository, also when Playwright runs in a subfolder. If the tests do not run inside a git checkout, set `TESTGEM_REPO_ROOT` to that folder.
- The reporter never changes the exit code of the test run.
