import { useState } from 'react'
import { Link, NavLink, useParams } from 'react-router'

import { PageBar, SplitPage } from '@/components/AppShell'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { modKey } from '@/lib/helpers'

// The help of testgem. Each page says what the app does today. When a
// behavior changes, change its page here in the same change.

type Topic = { id: string; title: string; summary: string; body: React.ReactNode }

function Code({ children }: { children: React.ReactNode }) {
  return <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-[13px]">{children}</code>
}

function Block({ label, children }: { label: string; children: string }) {
  return (
    <pre aria-label={label} className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
      {children}
    </pre>
  )
}

function H({ children }: { children: React.ReactNode }) {
  return <h2 className="mt-3 text-lg font-semibold">{children}</h2>
}

const sections: { title: string; topics: Topic[] }[] = [
  {
    title: 'Get started',
    topics: [
      {
        id: 'what-is-testgem',
        title: 'What testgem is',
        summary: 'Test cases, runs and Playwright results in one place, with AI proposals that a person accepts.',
        body: (
          <>
            <p>testgem is a test management program for one team on its own server. It holds:</p>
            <ul>
              <li>Test cases with steps, test data and a history of each version.</li>
              <li>Shared steps that many cases use.</li>
              <li>Manual runs with a pass rule, and a report when a run closes.</li>
              <li>The results of your Playwright tests, linked to the cases.</li>
              <li>Proposals of the AI: case drafts, failure causes and updates of cases. A person accepts each one, or a rule that an admin set accepts it.</li>
            </ul>
            <H>The first steps</H>
            <ol>
              <li>A lead or an admin makes a project on the Projects page.</li>
              <li>Write a case, or let the AI draft cases from a text ("Draft cases with AI" on the case list).</li>
              <li>Start a run on the Runs page, record the results, and close the run.</li>
              <li>Connect Playwright: see "Playwright quickstart".</li>
            </ol>
            <H>When testgem waits for the server</H>
            <ul>
              <li>A button that sends a change shows a turning circle until the server answers. It keeps its name, and a second click sends nothing.</li>
              <li>
                An action from a menu shows the circle on the menu button. A confirmation, such as "Close this run?", stays open until the change is done. When you cancel it
                first and the change then fails, the error shows at the bottom right.
              </li>
              <li>
                A select, a switch, the star and a run result show the new value at once, with "Saving…" and then "Saved". When the save fails, the old value comes back with
                a red message.
              </li>
              <li>A page or a list that takes longer than a moment shows gray bars in its shape. A thin blue line at the top of the page shows each other wait.</li>
              <li>An error with no place next to its control shows at the bottom right, and stays until you close it.</li>
            </ul>
          </>
        ),
      },
      {
        id: 'projects',
        title: 'Projects, keys and groups',
        summary: 'A project has a short key. The key is in each ID.',
        body: (
          <>
            <p>
              A project holds the cases and runs of one product or one code repository. Each project has a key of 2 to 16 letters or digits, for example <Code>CHK</Code>. The key is in each
              ID: the case <Code>CHK-TC12</Code>, the shared step <Code>CHK-S3</Code> and the Playwright tag <Code>@CHK-TC12</Code>. "TC" (test case) tells a case apart from an
              issue with the same key, such as <Code>CHK-12</Code> in Jira.
            </p>
            <p>
              Click an ID (the gray text above the title of a case or the name of a folder) to copy it. In the case list and the search page, point at a row and click the copy
              icon next to its ID. On a run page, the copy icon is next to the ID of the case.
            </p>
            <p>
              testgem suggests a key from the name: the first letter of each word ("WooCommerce Wholesale Prices" gives <Code>WWP</Code>), or for one word its first letters
              without the vowels ("Checkout" gives <Code>CHK</Code>). When the key is in use, it adds a number (<Code>WWP2</Code>).
            </p>
            <p>You can change the key in the project settings. The old IDs, addresses and tags keep working.</p>
            <H>The list of projects</H>
            <ul>
              <li>A group puts related projects together. A lead or an admin drags a project card onto a group, or sets the group in the project settings.</li>
              <li>The star on a card is yours only. The "Starred" tab shows the projects with your star.</li>
              <li>"My projects" are the projects that you made, where you own a case, where you have a case in an open run, or where you are a member of the project.</li>
              <li>
                The word on a card comes from the last closed run: "Needs triage" when a failure has no cause yet, "Failing" when the pass rule is not met, and "Healthy" in the
                other cases.
              </li>
            </ul>
            <H>Archive, backup and delete</H>
            <p>
              "Archive" hides a project from the lists, and you can restore it. An admin can download a backup (one JSON file with each case, run and result, without secret values)
              and can delete a project. A delete cannot be undone.
            </p>
          </>
        ),
      },
      {
        id: 'members',
        title: 'Members and roles',
        summary: 'Four roles. A project can give a member another role, and can be for its members only.',
        body: (
          <>
            <p>
              There is no open sign-up. The first person makes the admin account (on a server: see "Run testgem on a server"). After that an admin adds each member in
              Admin › Members and sets the password. testgem sends no email, so an admin also sets a new password when a member forgot it.
            </p>
            <p>
              Only an admin sees the email addresses of the other members, in Admin › Members and in the members of a project. The other members see the names and the
              roles.
            </p>
            <p>
              After 5 wrong passwords for one account, testgem refuses each sign-in for that account for 1 minute, also with the correct password. Each more wrong password
              doubles the wait, to 15 minutes at most. A sign-in that works clears the count, and so does a new password that an admin sets.
            </p>
            <p>
              The field "Current password" of "Your settings" has the same limit, with a count of its own. So wrong sign-ins from another person do not stop a member
              who is signed in from a change of the password.
            </p>
            <H>The roles</H>
            <ul>
              <li>
                <b>Viewer</b> reads. A viewer gets a mask in place of secret test data values.
              </li>
              <li>
                <b>Tester</b> writes cases, runs runs, and decides case drafts and failure labels of the AI.
              </li>
              <li>
                <b>Lead</b> also manages projects, run types and shared steps, and decides all AI proposals.
              </li>
              <li>
                <b>Admin</b> also manages members, the AI key, GitHub, and can delete a project.
              </li>
            </ul>
            <H>Members of one project</H>
            <p>
              In the project settings, a lead or an admin can give a member a role for that project only: lead, tester or viewer. It replaces the role of the install in that
              project. A project can also be for "project members only": then other members do not see it. An admin always has access.
            </p>
            <p>
              Only a member who can open the project can own its cases or get its cases in a run. When a member loses the access, the cases that the member owns keep that
              owner until a person changes it.
            </p>
            <p>
              A member who is a lead in one project only can change its name, its run types and its members. The key, the repository, the group and the archive are for a lead or an
              admin of the install.
            </p>
            <p>
              Each member can set a photo in <Link to="/settings">Your settings</Link> ("Change photo"): a PNG, JPEG, GIF or WebP picture of 1 MB or less. The other members
              see it next to the name, in place of the initials. "Remove photo" brings the initials back.
            </p>
          </>
        ),
      },
    ],
  },
  {
    title: 'Test cases',
    topics: [
      {
        id: 'cases',
        title: 'Write and change cases',
        summary: 'Each save is a version. Nothing is lost.',
        body: (
          <>
            <p>A case has a title, preconditions, a priority, an owner, tags and steps. Each step has an action. Add an expected result only to a step that the tester must check. A step that only goes to a page or sets something up needs none: the next step shows if it did not work.</p>
            <p>
              A tag is in lower case, with letters, digits, ".", "_", "-" and ":", for example <Code>smoke</Code> or <Code>area:checkout</Code>. Each other sign becomes "-", and
              a "-" or ":" at the start or end goes.
            </p>
            <ul>
              <li>Each save makes a new version. The History tab shows what changed, and "Restore" adds a new version with the old content.</li>
              <li>
                A change to a shared step that the case uses also shows in the History tab, with the mark "Shared step · not a version". It makes no version of the case. To undo
                it, restore an older version of the shared step. A change of the owner of the shared step only does not show, because the case does not change.
              </li>
              <li>A save with no change makes no version.</li>
              <li>When another member saved a newer version, testgem refuses your save and asks you to load the new version first.</li>
              <li>
                The Automation tab shows which data rows have a test, the tests of the case (Playwright or Gherkin), and for each test its steps and if they follow
                the steps of the case. The Results tab shows the case in its last 50 runs.
              </li>
              <li>
                The path above the title of a case names its folders, the top folder first, and ends with the case ID. Click a folder to open it in the list. "Test cases" in the top bar
                opens the whole list. When the path does not fit, the top folders go behind "…"; click "…" to see the whole path.
              </li>
              <li>
                The arrows at the right of the row with the case ID, above the title, go to the previous and the next case of the list
                you opened the case from, in its order: its folder and its sort.
                "5 of 14" says where the case is in that list. A case opened from a link uses its folder, sorted by title.
              </li>
              <li>
                To put a step at another place, drag it by its handle (the six dots before its number). A drop line shows where it lands. Or click the handle and choose
                "Move up", "Move down", "Move to top" or "Move to bottom": this works with the keyboard too. The same handle moves the steps of a shared step, the setup
                steps of a precondition and the steps of "Edit first". While a screenshot uploads, the steps stay in their places.
              </li>
            </ul>
            <H>Step screenshots</H>
            <p>
              A step can have one screenshot: a picture of what the tester must see. A line of a shared step and a setup step of a precondition can have one too.
            </p>
            <ul>
              <li>
                To add one, click the gray picture icon of the step, paste a picture into the action or the expected result, or drop a picture on the step. Use a PNG, JPEG,
                GIF or WebP picture of 10 MB or less.
              </li>
              <li>A green picture icon means that the step has a screenshot. Click it to see the picture, and to replace or remove it while the case is in edit.</li>
              <li>A new, changed or removed screenshot makes a version when you save the case. The History tab names the step, and opens the old and the new picture.</li>
              <li>A picture that you add but do not save goes away after one day.</li>
              <li>
                The AI does not get the screenshots. An AI tool (MCP) can add one, but it cannot see one. When the AI or an AI tool changes the steps, a step that keeps its action keeps its screenshot. testgem cannot hide a
                secret inside a picture: each member who can open the project sees the screenshots.
              </li>
            </ul>
            <H>Preconditions</H>
            <p>
              A precondition is a state that must be true before step 1, in one line: "Payment test mode is on". It is not an action. Click "Add a precondition" (on the right of the
              title Preconditions), type the state, and press Enter. Click a line to change it. An empty line is a delete. Esc puts the old text back.
            </p>
            <ul>
              <li>
                A precondition can have setup steps: how a tester makes it true. "Add setup steps" opens them in a popup. A setup step is an action (with an expected result when the tester must check
                something), or a shared step.
              </li>
              <li>
                A precondition can also be a shared step. Click "Add a shared step", find the shared step, and click "Add precondition". The line shows the icon of a shared
                step, its title as a link to the shared step, its ID and "N steps", which opens its steps below the line. The line always shows the current title: to change
                the text, change the shared step. A shared step that a precondition uses cannot be deleted.
              </li>
              <li>A change to the preconditions of a case is saved with "Save case", and makes a version.</li>
              <li>
                A folder of cases can have preconditions too. Each case in the folder, and in the folders inside it, gets them. In a case they are in one closed line above its
                own preconditions, for example "2 from the folders Checkout and Payment". They come first, the top folder first. Each one ends with the name of its folder.
                Change them in the folder.
              </li>
              <li>
                On a folder, "Add a precondition" and "Add a shared step" are on the right of the title Preconditions when the title shows: the folder has preconditions of its
                own, or the folders above it have some. With none, they are in the folder heading (next to "Add a description" when the folder has no description).
              </li>
              <li>
                On a folder, each line saves on its own, as the name does. A delete offers Undo. A change makes no version of a case: the History tab of each case shows it as
                "Folder · not a version". When another member changed the list first, testgem refuses your change and asks you to reload.
              </li>
              <li>
                Each precondition is one line with a check-circle icon. A shared step has the shared step icon after it, and its steps open indented below it.
              </li>
              <li>
                To change the order, point at a line: its handle (six dots) shows in the place of its icon. Drag the line by the handle, or click the handle for "Move up",
                "Move down", "Move to top" and "Move to bottom". In a case, "Save case" saves the new order and makes a version. In a folder, the new order saves at once. A run copies the preconditions of the case
                first, then the ones of its folders from the top folder down. An open run keeps the order that it started with, and its marks.
              </li>
              <li>A tester, a lead or an admin changes them. A viewer reads them.</li>
            </ul>
            <H>The case list</H>
            <p>
              The folders are a tree at the left. Click the arrow of a folder, or press Right and Left, to open and close it. The tree keeps the open folders for the
              next visit. The button next to "Folders" closes or opens all folders. The number of a folder counts its cases and the cases of the folders inside it.
              The folders show by name, A to Z, at each level, with no letter case, and numbers sort as numbers ("Step 2" before "Step 10"). Each list of folders
              uses this order: the shared steps, "Move to folder", the search, and the cases of a run.
            </p>
            <ul>
              <li>A folder shows its own cases. The number next to a folder in the tree counts the cases of the folders inside it too. To see the cases of a folder and the folders inside it in one list, use Advanced search with that folder.</li>
              <li>A long title shows on up to two lines. When it is longer, point at it or move to the row with the keyboard to see the full title. The cases of a run show their titles the same way.</li>
              <li>"All test cases" shows the cases of all folders. "No folder" shows the cases that are in no folder.</li>
              <li>
                In a case the tree stays at the left, with the folder of the case open. Click a folder to go back to the list at that folder; with changes that are not
                saved, testgem asks first. "Hide folders" hides the tree in the case page, and "Show folders" brings it back; this browser keeps the choice. On a screen
                narrower than 1024 px the case page has no tree: use the path above the title.
              </li>
              <li>The line above the name of an open folder names the folders that it is in, and ends with its ID. Click a folder in it to open that folder.</li>
              <li>
                The list is sorted by title, A to Z. Click the heading ID, Title, Status, Priority or Owner to sort it another way; click it again for the other
                direction. The arrow shows the sorted column. Status
                sorts AI draft, Drifted, Not checked, Partly automated, Follows steps, Automated, Manual; Priority sorts High, Medium, Low; Title and Owner sort A to Z in any letter case, and cases with
                no owner come last. The order stays in the address, also for the next page and another folder.
              </li>
              <li>
                A folder can have tags: click "Add a tag" below its name, type a tag and press Enter. Each add and each remove saves at once. Each case in the folder, and in
                the folders inside it, counts as having these tags: a run type with a tag picks it, and the search page and <Code>tag:</Code> find it. In a case they show after
                its own tags with a folder icon; point at one to see its folder. Change them in the folder. A tester, a lead or an admin changes them; the activity log keeps each change.
              </li>
              <li>With the keyboard: Up and Down move in the tree, Home and End go to the first and the last folder, Enter opens the folder, and a letter goes to the next folder with that letter.</li>
            </ul>
            <H>Search</H>
            <p>
              The box "Search or jump to" at the top of the menu ({modKey === '⌘' ? '⌘K' : 'Ctrl+K'}) finds folders and cases of the project. Type a case ID, a folder ID (<Code>CHK-F12</Code>
              or <Code>F12</Code>), words of a title, or a folder name. Enter opens the result. {modKey === '⌘' ? '⌘Enter' : 'Ctrl+Enter'} opens all results on the search page.
            </p>
            <p>
              "Advanced search" below the box opens the search page. It looks at case titles and IDs, folder names and descriptions (the words of a description, without its Markdown marks), and the folder of each case. It
              does not look in the steps of a case. The filters at the left choose the kind (folders or cases), a folder (with the folders inside it), the status, the
              priority, the owner and the tags (a case has the tags of its folders too). A filter of cases hides the folders. The number next to an option says how many results it gives with the other
              filters. The address keeps the words and the filters, so you can share the link.
            </p>
            <p>The search field also takes filters with the words:</p>
            <Block label="Examples of searches">{`priority:high automated:no saved card
status:draft          (also: manual, automated, drifted, flaky)
tag:smoke owner:me    (also: owner:none, owner:"Maya Reyes")
tag:area:checkout     (a tag with a colon)
CHK-TC128             (a case by its ID; also TC128, 128 or the tag)`}</Block>
            <p>
              A folder can have a description, for example what its cases test. It shows below the name of the open folder. To change the name or the description, click it
              and type. A click on a link in the description follows the link; the pencil after the description opens it too. Each one saves on its own:
            </p>
            <ul>
              <li>Enter, or a click outside the field, saves the text. "Saved" shows for a moment.</li>
              <li>Esc puts the saved text back.</li>
              <li>Shift+Enter makes a new line in the description.</li>
              <li>An empty name puts the old name back.</li>
              <li>A description has 10,000 characters at most. An emoji counts as one character.</li>
            </ul>
            <p>
              A description can use Markdown: <Code># </Code> for a heading, <Code>**bold**</Code>, <Code>_italic_</Code>, <Code>- </Code> for a list,{' '}
              <Code>`code`</Code>, <Code>```</Code> on the lines above and below a code block, and <Code>[text](link)</Code> for a link. Links open in a new tab.
              Pictures and HTML are not shown.
            </p>
            <p>A long description shows its first lines. Choose "Show more" to read all of it.</p>
            <p>
              <b>History of a folder.</b> Open ⋯ next to a folder and choose "History". It lists each change of the name, the description and the preconditions, with the
              person and the time. Open a change to see the lines that it added and removed. "Restore the old description" or "Restore the old name" puts back the text from
              before that change; the restore is a new change, so you can undo it too. A deleted folder takes its history with it.
            </p>
            <p>With no description, choose "Add a description". A folder of shared steps has the same, above its list.</p>
            <p>
              Select cases with the checkboxes, in the case list or on the search page, to move them to a folder, set the priority or the owner, add or remove a tag, or
              archive them. A change of a field makes a version of each case.
            </p>
            <p>
              <b>Move a case to another folder.</b> Open ⋯ at the top of the case editor and choose "Move to folder…". The folders start closed, except the folders above the
              current one, so it shows. Open the others with the arrows, or type part of a name in "Filter folders". Select a folder, or "No folder", and click "Move here" (or double-click the folder). The current folder is marked
              "Current". A move saves at once and makes no new version; changes that are not saved stay in the editor, and the path above the title shows the new folder. In a new case, the same item chooses the folder
              before "Create case".
            </p>
            <p>
              <b>Move a folder.</b> Open ⋯ next to a folder of cases and choose "Move to folder…". Select another folder, or "Top level", and click "Move here". The folders and
              the cases in it move with it. A folder cannot go into itself or into a folder inside it, so the folder shows gray, with no folders inside it. Its cases get the
              preconditions and the tags of their new folders above; an open run keeps the preconditions that it started with. The message after the move has "Undo". A tester, a lead or an
              admin moves a folder; the activity log keeps each move. A link from a step to a definition of a folder that is no longer above it stays until the step is saved again.
            </p>
            <p>
              <b>Preview a case as a run.</b> "Preview run" at the top of the case editor shows the case as a tester sees it in a run: the preconditions of its folders and of the case, the steps
              with each shared step written out at its current version, the expected results and screenshots, and the values of the test data in place of the{' '}
              <Code>{'{names}'}</Code>. A mention of a definition opens its details, as in a run.
            </p>
            <ul>
              <li>It shows what is in the editor now, also the changes that are not saved yet ("Unsaved changes"). It saves nothing, and it has no marks and no results.</li>
              <li>A case with data rows has one page for each row. Previous and Next, or ← and →, go to the row before or after. A case with no rows has one page.</li>
              <li>A secret value shows as in a run: a viewer sees "•••". The line of the row values under the steps never shows a secret value.</li>
              <li>Esc closes the top layer first: the card of a definition or a screenshot, then the preview.</li>
            </ul>
          </>
        ),
      },
      {
        id: 'test-data',
        title: 'Test data, secrets and data sets',
        summary: 'A case runs one time for each data row.',
        body: (
          <>
            <p>
              Write <Code>{'{name}'}</Code> in a step, and add a parameter with that name. Each data row gives the parameter a value, and the case runs one time for each row. The
              result of the case is its worst row.
            </p>
            <ul>
              <li>
                A step or a setup step that you are not editing shows each <Code>{'{name}'}</Code> in colour: green when the case has a parameter with that name, amber when
                it has none. Rest the pointer on it to see its type and its value in each row (a secret shows •••), with a link to the test data (not in the Setup steps window), or
                "Add parameter" for a new name. A click puts the cursor there.
              </li>
              <li>A parameter is a text, a list (each row picks one option) or a secret.</li>
              <li>A text value can have more than one line: Enter adds a new line. A secret value is one line.</li>
              <li>A secret value shows as a mask to viewers and in the history, and it never goes to the AI model.</li>
              <li>A secret that becomes a text or a list loses its values. Type them again.</li>
              <li>"Import CSV" adds the lines of a file as rows. The first line holds the parameter names. A value in quotes can hold new lines.</li>
              <li>"Fill with AI" asks the AI for new rows. The AI gets the rows of that case without the secret values. You add a row, then save the case.</li>
              <li>
                To change the order of the columns or the rows, drag one by its handle (the six dots), or click the handle for the moves. Point at a column name to show
                its handle on the top edge of the table, and its "…" menu (rename, change type, delete) at the right end. While you drag a column, the table shows it
                at its new place; a drop outside the table puts it back. A row has its handle before its ID. A row keeps its last result and its ID when
                it moves.
              </li>
              <li>
                Each row of a saved case has an ID, such as <Code>CHK-TC128-2</Code>, in the first column, "ID", in place of its place number. A click copies it. A new row gets its ID when you save the case.
                No other row of the case gets that ID again, also after a delete. A test reports for the row with the tag <Code>@CHK-TC128-2</Code>.
              </li>
              <li>
                A wide or long table scrolls; its header and the row numbers stay in place. "Expand" opens the test data in a large view. Edit it there as in the page; a
                close keeps the changes in the case, and the case saves as usual. "Expand" in "Edit data set" makes that window large.
              </li>
            </ul>
            <H>Data sets</H>
            <p>
              "Make reusable" makes a data set from the test data of a case. Other cases can use the same data set. A change to a data set changes each case that uses it, and makes
              no new version of a case. "Use own rows" gives a case its own copy again.
            </p>
            <p>A run can also take a data set for that run only: see "Start and do a run".</p>
          </>
        ),
      },
      {
        id: 'definitions',
        title: 'Definitions',
        summary: 'Describe an object one time, and mention it in steps with [[name]].',
        body: (
          <>
            <p>
              A definition gives a short name to an object that the tests need, with its details. For example, the name "Variable product, all wholesale" with the text
              "3 variations, each with a wholesale price". A step or a data value mentions it as <Code>[[Variable product, all wholesale]]</Code>, so the step stays short and
              the tester can read the details in the run.
            </p>
            <ul>
              <li>
                A definition belongs to the project (the page Definitions), to a folder of cases (above the preconditions of the folder), or to one case (the part
                Definitions of the case, above its preconditions). The page Definitions, a folder and a case each list only their own definitions. "Add a definition" is on the right of the title
                Definitions.
              </li>
              <li>
                A category is optional. It is a word of your team for what the object is, such as "Product" or "Coupon". The select box lists the ones that
                the project and its folders use: type to filter them, or choose "Add a new category". A step then shows it before the name, for example <Code>[[Product: Blue mug]]</Code>, so write "Add the", not "Add the
                product". When you set, change or remove the category, each text that mentions the definition changes too. The page Definitions has one group for each
                category.
              </li>
              <li>
                Type <Code>[[</Code> in a step, a precondition or a data value: a list shows the definitions that the text can use. The arrow keys move, and Enter or Tab puts
                in the name. Esc closes the list.
              </li>
              <li>
                A step, a data value or a precondition that is not in use shows each mention as a tag with a book and the name: blue for a definition that the text can
                use, amber for a name with no definition. Rest the pointer on a tag to read its definition. When you type, the field shows the name with its brackets. A
                click on a tag in a step or a data value puts the cursor in the name and opens the list: pick another definition to put it in place of the mention.
              </li>
              <li>
                Details that are JSON (an object or a list) show as a tree: the keys of the top level, and a toggle for each object and list inside. "Open all" opens all of
                them. Other details show as plain text.
              </li>
              <li>
                A mention can point to one value of JSON details: put a dot and the key after the name, for example <Code>[[Order.total]]</Code>. A list item has its
                number, from 0: <Code>[[Order.items.0.price]]</Code>. After the dot, the list shows the keys with their values. The card and the run show the value. A key
                that the details do not have shows in amber. When a whole name has a dot, such as "v2.0 plan", the mention finds that definition first.
              </li>
              <li>
                A mention finds the definition with that name: first in the case, then in its folder and the folders above it (the nearest first), then in the project. So a
                case or a folder can give its own details for a name of the project. Give it the same category too: with another category, it is another object.
              </li>
              <li>
                A shared step and a data set are for many cases: they can mention the definitions of the project only. So "Make reusable" refuses test data that
                mentions a definition of the case or of its folder.
              </li>
              <li>
                Each name is used one time in each place, also with another category: one time in the project, one time in each folder, and one time in each case. Any
                letter case is the same name.
              </li>
              <li>
                A new name or category changes each text that mentions the definition, also the old versions, with no new version. testgem refuses it when a text that
                mentions the definition has a nearer definition with that name: the mention would find the other one.
              </li>
              <li>
                A mention links to its definition when you save the text. A new definition of a folder takes the place of one of the project with the same name at once,
                in the cases and the folders inside it. A name with no definition yet links when you save the text again.
              </li>
              <li>
                A definition that a text mentions cannot be deleted. "Used in" lists each case, shared step, folder and data set that mentions it: on the page Definitions for a definition of the project, and in the dialog of a definition of a folder (it opens when a delete is refused). "History" is next to it. A folder
                whose definitions a case mentions cannot be deleted either.
              </li>
              <li>A bug report from a run has the names with no brackets, and the definitions of the row below the steps.</li>
              <li>The definitions of a case are part of the case: "Save case" saves them, and makes a version.</li>
              <li>
                A folder has an ID, for example <Code>CHK-F12</Code>. It shows above the name of the folder. Click it to copy it.
              </li>
            </ul>
            <H>In a run</H>
            <p>
              A run copies the definitions that its cases mention when it starts. A mention in a precondition or a step is a link: point at it or choose it to see the details.
              A mention of a key shows the value of the key, and "Show the whole definition" opens the rest. A definition of a folder or a case has its place after its name, for example "Simple product –
              CHK-F12" or "Simple product – CHK-TC7", so two definitions with the same name stay apart. A mention that has no definition shows in amber.
            </p>
            <p>
              The AI also gets the definitions that a case can mention, and can mention them in the steps that it writes. The MCP tools can list, read, make, change and delete
              them.
            </p>
          </>
        ),
      },
      {
        id: 'shared-steps',
        title: 'Shared steps',
        summary: 'Steps that many cases use. Change them in one place.',
        body: (
          <>
            <p>
              A shared step is a list of steps with a title, for example "Sign in". A case holds a link to it, not a copy. So a change to a shared step changes each case that uses
              it. An open run keeps the steps that it started with.
            </p>
            <p>
              The list shows the shared steps of a folder, with their steps, the cases that use them, their parameters and the last change. Open a shared step to see it on its
              own page. Choose "Edit" to change it. The page has three tabs: the steps, the cases that use it (with the last run of each case), and the history.
            </p>
            <p>
              To put a shared step in a case, choose "+ Insert shared steps" below the steps. The picker shows 25 shared steps at a time ("Show 25 more" adds the next ones), and
              the steps of the highlighted one on the right. The search finds the ID (<Code>CHK-S4</Code>, <Code>S4</Code> or <Code>4</Code>), the title and the text of the
              steps, but not the default of a parameter. A click or an arrow key only highlights a shared step. Enter, a double click or "Insert shared step" puts it at the end of
              the steps. Esc clears the search; with an empty search, Esc closes the picker. The setup steps of a precondition and "Edit first" in the AI inbox show the
              same picker in their popup; "Back" or Esc goes back.
            </p>
            <p>
              In the steps of a case, in the setup steps of a precondition and in "Edit first", a shared step shows its title, its ID and the count of its steps ("2 steps").
              Choose the count to see its steps, and choose it again to close them. The title opens the shared step. The row has no version number: the case always shows
              the newest version of the shared step. An open run keeps the steps that it started with.
            </p>
            <ul>
              <li>
                A <Code>{'{name}'}</Code> in a shared step is a parameter. Each case fills it from its own test data. A value that a case leaves empty uses the default of the shared
                step. While you edit, each <Code>{'{name}'}</Code> of the steps is green; rest the pointer on it to see its default.
              </li>
              <li>A save makes a new version. Runs that are already open keep the old version until they close. The history of each case that uses it shows the change.</li>
              <li>
                When another member saves a newer version while you edit, your changes stay on the screen, but testgem refuses to save them on top of it. "Load version N" shows the
                newer version, and your changes that are not saved are lost.
              </li>
              <li>The path above the title names the folder of the shared step. Click it to open that folder. "Shared steps" in the top bar opens the whole list.</li>
              <li>The arrows at the right of the row with the ID go to the previous and the next shared step of the same folder.</li>
              <li>"Compare" shows an old version next to the current one. "Restore" makes the old version the current one again.</li>
              <li>"Duplicate" makes a copy that no case uses.</li>
              <li>
                "Convert back to steps" (a lead or an admin) writes the steps into each case that uses the shared step, as a new version of the case. Then the shared step goes away.
                The history of a case still shows its old changes, with no link, because the shared step has no page any more. A folder whose setup steps use the shared
                step gets the steps too. A precondition that is the shared step becomes a plain precondition: its text is the title, and the steps are its setup steps. A{' '}
                <Code>{'{name}'}</Code> stays when each case in the folder has it as test data, and gets its default when no case has it. When
                only some cases have it, testgem stops the convert and names a case to fix: one text in the folder cannot be right for all of them.
              </li>
            </ul>
          </>
        ),
      },
    ],
  },
  {
    title: 'Runs',
    topics: [
      {
        id: 'run-types',
        title: 'Run types and pass rules',
        summary: 'A run type says which cases run, and when the run counts as passed.',
        body: (
          <>
            <p>Each project has run types, for example Smoke, Regression and Nightly. A lead changes them in the project settings. A run type has:</p>
            <ul>
              <li>The cases: all cases, the cases with a tag (also the cases of a folder with that tag), or the cases of folders. A folder of a run type includes the cases of the folders inside it, also when the case list shows them in the inner folder. A run type can also always include the cases with a tag, for example "smoke".</li>
              <li>
                Or "The AI picks the cases for what changed", for a run that a person starts. In "New run" you ask the AI. It reads which files changed in the GitHub repository
                since the last run of this type, and it proposes the cases for these changes, with a reason for each. You can take a case out or add one before the run starts.
                The run page shows the reason of each case. The first run of such a type takes all cases, because there is no earlier commit to compare with. A run that CI reported is not a run to compare with. This needs an AI
                key, the GitHub token and the repository of the project. The AI gets the names of the changed files and the titles, tags, folders and test files of the cases. It
                gets no steps and no test data. In a project with more than 400 cases, the AI reads the 400 cases with the lowest numbers. The cases of an "always" tag
                come with the pick from all cases.
              </li>
              <li>
                How it starts: a person, or your CI. testgem does not start CI. A Playwright report gets a run type when it names the type, or when it names no type and comes
                from the branch of a run type that CI starts.
              </li>
              <li>
                The pass rule: every case passes, a share of the cases passes (for example 98%), or no case fails that passed in the last run of this type. A rule can also say that
                no High-priority case may fail.
              </li>
            </ul>
            <H>How testgem counts</H>
            <ul>
              <li>A skipped case does not count for or against the rule.</li>
              <li>A case with no result, and a blocked case, count as not passed.</li>
              <li>A failure with the cause "Environment" does not count against the rule.</li>
              <li>A case in quarantine does not count for or against the rule.</li>
              <li>A run keeps the pass rule that it started with. A later change of the run type does not change old runs.</li>
              <li>An AI draft is not in a run until someone accepts it.</li>
            </ul>
          </>
        ),
      },
      {
        id: 'runs',
        title: 'Start and do a run',
        summary: 'A run copies each case when it starts.',
        body: (
          <>
            <p>
              "New run" starts a run from a run type, from cases that you pick, or from an earlier run (all its cases, or only the failed ones). You can give the cases to one tester,
              or share them between testers in turn.
            </p>
            <ul>
              <li>
                A run copies each case when it starts, with the shared steps written out. It also copies the preconditions of its folders (the top folder first) and of the
                case, in that order, with their setup steps. A later change of a case or a folder does not change an open run. "Preview run" in the case editor shows a case
                this way before a run.
              </li>
              <li>
                In a step, each {'{name}'} shows the value of the data row as plain text. A {'{name}'} with no value in the row shows in amber. A [[name]] shows as a blue
                link to its definition.
              </li>
              <li>
                The tester marks each precondition "met" or "not met" for each data row. When one is not met, testgem offers "Mark row … blocked". It does not set the result by
                itself. A bug report that you file from the result names the preconditions that were not met.
              </li>
              <li>
                A result, a step mark and a precondition mark show at once, and the run goes to the next row when the server saved the result. When a save fails, the old
                value comes back with a red message under the buttons. The note in "Actual result" saves when you leave the field. When two
                testers work on the same case, a save changes only what you changed, and the field shows the note of the other tester until you type in it. While "Pass all remaining rows" saves its
                rows, the result buttons and the keys P, F, B and S do nothing.
              </li>
              <li>The environment comes from the list of the project (project settings), or you type another name.</li>
              <li>
                "Test data for this run" takes a data set for this run only. A case whose parameters are all in the data set runs with the rows of the data set. The cases do not
                change.
              </li>
            </ul>
            <H>The list of cases in a run</H>
            <ul>
              <li>
                The cases are in their folders, in the same order as in "Test cases". A folder shows how many of its cases are done, for example "12 of 40". Only the
                folder of the open case is open. Click a folder to open or close it. When you go to a case in another folder, that folder opens and the others close. A search opens
                each folder with a match. The button next to "Only my cases" closes or opens all folders. A case that moved to another folder shows in its new folder, also in an old run.
              </li>
              <li>"To do" shows the cases with a data row that has no result yet. "Failed" shows the failed and the blocked cases.</li>
              <li>"Only my cases" shows the cases that are assigned to you. An open run with cases for you starts with it on.</li>
              <li>The search finds words in a title, or a case ID such as CHK-TC12, TC12 or 12.</li>
              <li>
                The arrows at the right of the row with the case ID go to the previous and the next case. They follow the list: its order, its tab and its search. A saved result
                goes to the next case in the same way.
              </li>
            </ul>
            <H>Keys on the run page</H>
            <Block label="Keyboard shortcuts of the run page">{`P  F  B  S     pass, fail, blocked, skip
J  K           next and previous case
[  ]           previous and next data row
1 to 9         the step with that number passes, or has no mark again`}</Block>
            <H>Screenshots in a run</H>
            <ul>
              <li>A green picture icon after "Expected" opens the screenshot of the case: what the tester must see. It is the screenshot of the case version that the run copied.</li>
              <li>
                To add screenshots of what you saw, click the gray picture icon next to Pass and Fail, or drop pictures on the step. A step can have many, and each data row has
                its own. After the first one, the dashed box after the pictures adds more.
              </li>
              <li>Click a picture to see it next to the expected screenshot. The arrows, and the arrow keys, go through the pictures of the step.</li>
              <li>A closed run, a viewer and a Playwright result show the pictures with no add and no remove.</li>
            </ul>
            <p>
              "Screenshots and files" of a result takes images, videos, text files and ZIP files for the whole result. A file that a browser can run, such as an HTML file, is
              refused. A closed run keeps its files and screenshots: reopen the run to delete one.
            </p>
          </>
        ),
      },
      {
        id: 'reports',
        title: 'Close a run and read the report',
        summary: 'The report says if the pass rule is met, and sorts the failures by cause.',
        body: (
          <>
            <p>"Close run &amp; report" judges the run with its pass rule. A closed run shows "Passed" when the pass rule is met, else "Failed". The report shows:</p>
            <ul>
              <li>The failures, grouped by cause: Product bug, Test issue, Environment, or no cause yet. You set the cause in the panel of the case. The AI proposes causes when it has a key.</li>
              <li>For Playwright runs: the results for each browser and the slowest tests.</li>
              <li>The pass rate of the last runs of the same run type.</li>
            </ul>
            <p>
              "Export PDF" opens the print window of your browser. Choose "Save as PDF" there. "Rerun failed" starts a new run with the failed and blocked cases. A tester can file a
              bug on GitHub from a failed result, when the project has a repository.
            </p>
          </>
        ),
      },
    ],
  },
  {
    title: 'Automation',
    topics: [
      {
        id: 'playwright',
        title: 'Playwright quickstart',
        summary: 'A small reporter sends the results of your tests to testgem.',
        body: (
          <>
            <p>
              The reporter is the package <Code>@testgem/playwright</Code>, in the folder <Code>reporter/</Code> of the testgem repository. It is not on npm yet: install it from that
              folder.
            </p>
            <ol>
              <li>Add the reporter to your Playwright config, with the key of your project:</li>
            </ol>
            <Block label="Playwright config">{`reporter: [
  ['list'],
  ['@testgem/playwright', { project: 'CHK' }],
],`}</Block>
            <ol start={2}>
              <li>
                Make an API token in "Your settings". Set <Code>TESTGEM_URL</Code> (the address of this server) and <Code>TESTGEM_TOKEN</Code> in the secrets of your CI.
              </li>
              <li>Run the tests in CI. The Automation page shows the results.</li>
            </ol>
            <ul>
              <li>
                The reporter sends results only when the <Code>CI</Code> variable is set. Set <Code>sendLocal: true</Code> to send from your machine.
              </li>
              <li>
                Set <Code>TESTGEM_RUN_TYPE=nightly</Code> to use the pass rule of the run type "Nightly".
              </li>
              <li>The shards of one CI run go into one run of testgem. The run closes by itself when all shards reported.</li>
              <li>A job that runs again replaces the old results of the same tests.</li>
              <li>The reporter never changes the exit code of your test run.</li>
              <li>An API token acts as its member. The member must be able to open the project.</li>
            </ul>
          </>
        ),
      },
      {
        id: 'linking',
        title: 'Link tests to cases',
        summary: 'A tag on the test names its case.',
        body: (
          <>
            <p>
              Give a test the tag of its case. The next sync finds the tag in the test folders of the project settings, and the case becomes "Automated". A Playwright report
              links the test too.
            </p>
            <Block label="A test with the tag of a case">{`test('pays with a saved card', { tag: '@CHK-TC128' }, async ({ page }) => {
  // …
})`}</Block>
            <ul>
              <li>
                <Code>@CHK-TC128-2</Code> reports for the data row with the ID <Code>CHK-TC128-2</Code> (the column "ID" of the test data). <Code>@CHK-TC128</Code> reports
                for each row.
              </li>
              <li>
                In a loop over the rows, put the number of the row in the tag: <Code>{'{ tag: `@CHK-TC128-${row.id}` }'}</Code>. Such a test does not say its
                rows in the code: testgem learns them from the CI reports, and the case shows "Rows: known after the next CI run" until the first one. Until then,
                each row with no other test is "not known yet": a gray gear with an empty centre, and the case is not "Partly automated". The next CI run holds
                the rows that its report names. A change of the code of the test forgets them until the next report.
              </li>
              <li>
                Write the tag in the <Code>test(</Code> call, on its line or up to 6 lines below it, in the title or the options. A tag in the body of a{' '}
                <Code>test.describe</Code> group, or after the end of a test, links no test.
              </li>
              <li>
                A tag can come from a variable in the same file. testgem follows the name to the loop around the test, and reads that field in each row of the table
                of the loop. The rows of such a test are known at once, with no CI run. A <Code>const</Code> with a tag works too.
                <Block label="A tag from a table">{`const roles = [
  { user: 'admin', caseTag: '@CHK-TC128-1' },
  { user: 'shop_manager', caseTag: '@CHK-TC128-5' },
]
for (const { user, caseTag } of roles) {
  test(\`\${user} sees the price\`, { tag: ['@smoke', caseTag] }, async ({ page }) => {
    // …
  })
}`}</Block>
                The loop can be <Code>for … of</Code>, <Code>forEach</Code> or <Code>map</Code>. The field can hold a tag or a list of tags, and the test can name it
                as <Code>caseTag</Code>, <Code>{'...caseTags'}</Code> or <Code>row.caseTag</Code>. Each row makes its own test, so a row with the tag of the whole
                case covers all rows.
              </li>
              <li>
                Keep the table a <Code>const</Code> that the file does not export or change, and write each tag as plain text. testgem links nothing at the sync when
                it cannot be sure of the rows: a table in another file, a table that a function makes or changes, a row whose tag is not plain text, a name that
                the file declares twice, or a name that a function around the test takes as a parameter. A CI report still links such a test.
              </li>
              <li>When a test has the tag of the case and a row tag of the same case, the row tag wins: the test reports for that row only.</li>
              <li>
                A row tag for a row that the case does not have reports for no row. The test shows on the Automation page under "In code, no case", with the reason.
              </li>
              <li>The letter case does not count: <Code>@chk-tc128</Code> works too. So does a tag with an old key of the project.</li>
              <li>
                testgem does not read the old forms <Code>@CHK-128</Code> (from before the IDs had "TC") and <Code>@CHK-TC128:2</Code> (the place of a row). Such a test
                gets no result. The Automation page shows it under "In code, no case" with the tag to write, and the case shows a warning.
              </li>
              <li>
                A tag needs a space or a sign before the <Code>@</Code>. An email address such as <Code>qa@chk-tc3.test</Code> is not a tag.
              </li>
              <li>One test can have tags for more than one case or row.</li>
              <li>
                A tag on a <Code>test.describe</Code> line counts for each test of the group in a report. For the steps, testgem links the case to the first test of the
                group.
              </li>
              <li>
                A Gherkin scenario (in a <Code>.feature</Code> file) has the tag on the line above <Code>Scenario:</Code>. A tag on the{' '}
                <Code>Feature:</Code> line counts for each scenario of the file.
              </li>
              <li>
                A case can have more than one test, for example one for each data row. The Automation tab lists them, and testgem checks each one against the
                case on its own.
              </li>
              <li>
                One data row has one test, and a case with no data rows has one test. When a row has more, its gear is amber, the Automation tab of the case has a warning icon, and the
                Automation page lists the case. Merge the tests when they use the same data in the same situation. Split the row when the steps are the same but
                the data is not. Make a separate case when a test has other steps or starts in another state. Until then all the tests stay linked, and a failure
                of one of them fails the row. The same test in more than one browser is one test. A test that only a CI report links counts after testgem read its
                code.
              </li>
              <li>
                A data row with no test is "not automated": a gray gear before its ID in the test data. A CI run leaves it out, and its note names it: a person
                tests it in a manual run. An automated case with such rows is "Partly automated", and the Automation page lists it. A row with a test has a blue
                gear, which opens its test.
              </li>
              <li>A test with no tag shows on the Automation page as "a test with no case". The AI drafts a case for it when it has a key.</li>
              <li>A case is "flaky" when, in its last 10 runs, a test passed only after a retry, or the result changed between passed and failed 3 times or more.</li>
              <li>
                A lead or an admin can put a flaky case in quarantine (the "More actions" menu of the case, or the Automation page). The case still runs and shows its results, but it
                does not count for the pass rule of a run. The Automation page can also do this automatically when a run closes.
              </li>
            </ul>
          </>
        ),
      },
      {
        id: 'github',
        title: 'GitHub: issues and test code',
        summary: 'testgem reads your repository. It does not write to it.',
        body: (
          <>
            <p>An admin sets a personal access token in Admin › Integrations. A lead or an admin of the install sets the repository of a project in the project settings. Then testgem:</p>
            <ul>
              <li>Links GitHub issues to a case. They show above the tabs of the case, with their title; closed issues are hidden until you click "N closed".</li>
              <li>Drafts cases for the open issues with the story label of the project that have no case.</li>
              <li>Reads the test code of the project, and compares the steps of each test with the steps of its case.</li>
              <li>Files a bug as a GitHub issue from a failed result.</li>
            </ul>
            <p>The sync runs every 15 minutes. "Sync now" on the Automation page or in the project settings runs it at once. testgem does not start CI runs and does not open pull requests.</p>
            <p>
              When testgem cannot read the repository of a project, the overview and the Automation page show an amber notice with the reason and the fix: GitHub is not
              connected, GitHub refused the token (it expired, or someone revoked it), or the token cannot see the repository. testgem checks the repository when a lead
              or an admin changes the address, at each sync, and when an admin saves a token. Admin › Integrations lists the projects that wait for GitHub, and the
              repositories that the token cannot see. After GitHub refused the token, "Test token" asks GitHub again.
            </p>
          </>
        ),
      },
      {
        id: 'test-code',
        title: 'Does the test follow the case?',
        summary: 'testgem checks each change of a test against its case, and asks a person only when something looks wrong.',
        body: (
          <>
            <p>
              In the project settings, "Test code" says which branch testgem reads (empty: the default branch), the folders with Playwright tests, and the folders with
              Gherkin <Code>.feature</Code> files. testgem keeps a copy of each file and reads a file from GitHub again only when it changed.
            </p>
            <p>
              The case is the guide: its steps say what the test must do, and its expected results say what the test must check. testgem keeps the approved copy of each
              test: its code at the last time that the AI or a person said that it follows the case. The check compares each change with that copy.
            </p>
            <ul>
              <li>
                "Steps & data" always shows the steps of the case: the guide, which you can change. The line next to "Steps" says how many tests the case has and
                how many rows they cover. "See the tests" opens the Automation tab.
              </li>
              <li>
                "Follows steps" (green): the test follows the case. The Automation tab says who checked it: the words of the steps are the same, the AI, or a person.
                "What the test does" and "Code" open its steps and its code.
              </li>
              <li>
                A case with more than one test has the state of the test that most needs a person: "Drifted" when one of its tests is drifted. Each test has its own
                approved copy and its own check, and a change of one test asks the AI about that test only. A warning in the AI inbox names the file of its test.
              </li>
              <li>
                "Not checked" (gray): the test or the case changed, and the AI did not check it yet. With no AI key, or while the AI is paused, the case stays "Not
                checked". When a check of the AI fails, the Automation tab says why, and testgem tries again at a sync, 1 hour after the failure. The case is
                never green before a check.
              </li>
              <li>
                "Drifted" (amber): a person must decide. The Automation tab shows the steps of the case with a mark on each: the test does the step, or
                what is wrong with it. "Show the change" compares the approved test with the test now. A case whose test testgem cannot find is "Drifted" too.
              </li>
            </ul>
            <p>What testgem does after a change of the test or of the case:</p>
            <ul>
              <li>
                <b>The test has fewer checks or fewer steps than the approved copy, or a new skip: a person always decides.</b> testgem finds these itself, with no
                AI, so the text of a test cannot talk the AI into an OK. A check is an <Code>expect</Code> call of a Playwright test, or a <Code>Then</Code> line
                of a scenario (with its <Code>And</Code> and <Code>But</Code> lines). A skip is <Code>test.skip</Code>, <Code>test.fixme</Code> or{' '}
                <Code>test.fail</Code>, or the tag <Code>@skip</Code>, <Code>@fixme</Code>, <Code>@fail</Code> or <Code>@ignore</Code> on a scenario.
              </li>
              <li>
                The words of the steps are the same as the case, and no code changed: the test follows the case, with no AI call. A Playwright step is a{' '}
                <Code>test.step('…')</Code> name. A Gherkin step is a <Code>Given</Code> or <Code>When</Code> line, with the <Code>Then</Code> lines after it as
                its expected result; the lines of the <Code>Background</Code> are the preconditions of the case and of its folders, in any order. Upper and lower
                case, spaces, the kind of quote, the punctuation at the end, and <Code>{'<name>'}</Code> or <Code>{'${name}'}</Code> in place of{' '}
                <Code>{'{name}'}</Code> do not count. A shared step counts as one step, its title. A changed scenario with a data table or a doc string below a step
                goes to the AI: the words of the step do not hold them.
              </li>
              <li>
                Each other change goes to the AI, which reads the case, the data rows that the test covers, the approved test and the test now. A new value in a data row
                starts a new check of the tests of that row; a move of a row does not. A secret value never goes to the AI. Other words, other step names and another order of
                small actions are fine. When the AI says that the test still follows the case, the approved copy moves, and the list "Code checks" of the Automation
                page has a line. When it says no, or is not sure, a person decides. The AI does not see inside helpers, page objects or step definitions. It gets all of the
                test: a test with more than 1,500 lines, or with more than 30 data rows, goes to a person.
              </li>
              <li>
                <b>The code before a Playwright test counts as a part of it.</b> testgem reads each <Code>beforeEach</Code> and <Code>beforeAll</Code> of the same file that runs
                for the test. A step of the case that this code does, for example the login, is done. A change of this code starts a new check of each test that it runs
                for. "Code" in the Automation tab shows it above the test, below the line "Before the test".
              </li>
            </ul>
            <p>A person has three answers to a "Drifted" test, in the Automation tab of the case and in the AI inbox:</p>
            <ul>
              <li>
                "The test: update the guide": the test is right, and the case is old. The AI changes the steps of the case so that they say what the test does.
                The own preconditions of the case come from the lines of the Background that are not preconditions of its folders. The proposal comes to the AI
                inbox and always waits for a lead or an admin: the accept takes the test as approved. testgem never changes the test code or the preconditions of a
                folder.
              </li>
              <li>
                "The guide: raise an issue": the test is wrong. testgem writes a GitHub issue with what it found and what the case says. You can change the text before you
                create it. The case stays "Drifted" until the test changes.
              </li>
              <li>
                "This is fine", in the menu "…" (a lead or an admin): the test and the case are both right as they are. testgem takes the test as approved. The undo is in the AI
                inbox, under "Decided", for 7 days.
              </li>
            </ul>
            <ul>
              <li>
                "Code checks" on the Automation page lists each check: what changed, the result and the reason. A lead or an admin can open what the AI accepted and
                say "Not OK": the approved copy goes back, and the case waits for a person.
              </li>
              <li>
                The check runs at each sync, and at once when the case, a shared step that it uses, the preconditions of its folders, its folder, or a switch
                changes. A test that moves to another file, or comes back after it was gone, keeps its approved copy.
              </li>
              <li>Each kind of test has a switch in the project settings. With the switch off, a test of that kind is linked and shown, but not checked.</li>
              <li>
                The test of an archived case is not checked, and its warning leaves the AI inbox. A restore checks the test again.
              </li>
              <li>
                A GitHub issue that you raised shows on the case while the test stays as it was. After the test changes, a new warning does not show the old
                issue.
              </li>
              <li>
                testgem reads the test and the code before it in the same file. It does not see a change in another file (a helper, a fixture, a page object, a step
                definition), a saved login (<Code>test.use</Code>), or a skip on the group around a test.
              </li>
            </ul>
          </>
        ),
      },
      {
        id: 'code-map',
        title: 'Code map: which code each case covers',
        summary: 'A map tool links parts of the product code to cases. The Overview shows the code with no case.',
        body: (
          <>
            <p>
              The code map links parts of the product code (a function, or the code outside all functions of a file) to the cases that cover them. With it, testgem shows
              the share of the code that has a case, and the case gap: the code that no case covers.
            </p>
            <p>
              testgem does not make the map. A map tool on your computer or in CI makes it and sends it with an API token, through the API or the MCP tools. How the tool
              finds the links is its own choice: it can read the code, or run the tests and record the code that the test of each case runs. testgem keeps one map for each
              project, and does not use its own AI key for it. testgem stores no code: each range of lines opens GitHub at the commit of the map.
            </p>
            <H>Where it shows</H>
            <ul>
              <li>Overview: the bar "Code with a case" (the lines of the map with a case), and the part "Case gap", the largest parts with no case first, with the note of the tool. "Cases with no code" lists the accepted cases that no part points to.</li>
              <li>Overview, "Needs attention": "The code map needs an update" when files changed on GitHub, parts changed, a case changed after the map, or a file is not on the branch any more.</li>
              <li>The tab "Code" of a case: the parts of the case, by file.</li>
            </ul>
            <H>States</H>
            <ul>
              <li>"File changed on GitHub": the sync found a new version of the file. The tool must check it. Its parts still count. A file with no parts needs no check.</li>
              <li>"Changed · check again": the tool checked the file, and the part is not the same code any more. It still counts with its cases until the next map.</li>
              <li>"Case changed": the case has a newer version than when the tool linked the part.</li>
              <li>"Not on the branch": the file is gone. Its parts do not count. A check moves a part of a gone file to the file that has the same hash now, but not when two gone parts have that hash.</li>
              <li>Parts that the tool marks as a library or as unused code do not count.</li>
            </ul>
            <H>How a tool sends a map</H>
            <p>
              Each part has a <Code>hash</Code>: a hash of its content that the tool makes, the same way each time. testgem only compares it. <Code>sha</Code> is the git
              blob hash of the file at the commit (<Code>git rev-parse &lt;commit&gt;:&lt;path&gt;</Code>). The MCP tools are <Code>save_code_map</Code>,{' '}
              <Code>check_code_map</Code>, <Code>get_code_map_work</Code>, <Code>get_code_map</Code> and <Code>get_case_code_map</Code>. A tester, a lead or an admin can
              send a map.
            </p>
            <ol>
              <li>
                Send the list of all files: <Code>POST /api/projects/KEY/code-map</Code> with <Code>"replace": "list"</Code> and no parts. A file that is not in the list
                goes; a new file is "not mapped yet".
              </li>
              <li>
                Send the parts of the files with <Code>"replace": "files"</Code>. Each part has cases, or a decision (<Code>library</Code>, <Code>unused</Code>), or
                neither: then it is code with no case, and a <Code>note</Code> says what it does.
              </li>
              <li>
                After a sync, <Code>GET /api/projects/KEY/code-map/work</Code> lists what to do. For a changed file, send{' '}
                <Code>POST /api/projects/KEY/code-map/check</Code> with the hash of each part now: a part with the same hash keeps its cases and takes the new lines. Then
                save only the new and the changed parts with <Code>"replace": "parts"</Code>: each part of the save is added, or replaces the part with its hash (with
                its cases, decision and note), and the parts in <Code>remove</Code> go. The other parts of the file stay. The file must have the hash of the check, and it
                must have parts in the map already: send a new file with <Code>"replace": "files"</Code>.
              </li>
              <li>
                To give new links to some cases only (for example after a run of some of the tests), send <Code>"replace": "cases"</Code>: the old links of those cases go
                (the cases in the parts, and in <Code>ran</Code>).
              </li>
            </ol>
            <Block label="A save of the code map">{`{
  "commit": "4f2a1c9…",
  "tool": "code-map 0.3",
  "replace": "files",
  "files": [{ "path": "src/checkout/pay.ts", "sha": "9c1e…" }],
  "units": [
    { "file": 0, "hash": "a81f…", "symbol": "payWithSavedCard", "range": "120-148", "cases": ["CHK-TC12"] },
    { "file": 0, "hash": "03bd…", "range": "1-18", "decision": "library" },
    { "file": 0, "hash": "e410…", "symbol": "applyGiftCard", "range": "150-210", "note": "Takes a gift card at checkout." }
  ]
}`}</Block>
            <Block label="A check of a changed file">{`{
  "commit": "9b07e2…",
  "files": [{
    "path": "src/checkout/pay.ts",
    "sha": "d3a0…",
    "units": [
      { "hash": "a81f…", "symbol": "payWithSavedCard", "range": "131-159" },
      { "hash": "7c52…", "symbol": "applyGiftCard", "range": "161-230" }
    ]
  }]
}`}</Block>
            <Block label="A save of the changed parts only">{`{
  "commit": "9b07e2…",
  "tool": "code-map 0.3",
  "replace": "parts",
  "files": [{ "path": "src/checkout/pay.ts", "sha": "d3a0…" }],
  "units": [{ "file": 0, "hash": "7c52…", "symbol": "applyGiftCard", "range": "161-230", "cases": ["CHK-TC31"] }],
  "remove": [{ "file": 0, "hash": "e410…" }]
}`}</Block>
            <p>
              testgem refuses the whole save, and names each problem, when a case does not exist or a value is not valid. An AI draft or an archived case gets no link; the
              answer names it. A save is 4 MB at most: send a large map in more saves.
            </p>
          </>
        ),
      },
    ],
  },
  {
    title: 'AI',
    topics: [
      {
        id: 'ai-key',
        title: 'The AI key, the models and the limit',
        summary: 'An admin gives testgem an Anthropic API key. Without a key, the AI is off.',
        body: (
          <>
            <p>
              testgem uses the Claude API of Anthropic. An admin sets the key in <Link to="/admin/ai">Admin › AI</Link>. testgem tests the key, stores it encrypted, and never shows
              it again. Your Anthropic account pays for the use.
            </p>
            <ul>
              <li>The admin chooses the model, and can choose another model for failure triage, which runs often.</li>
              <li>A monthly limit in US dollars pauses the AI when it is reached. The other parts of testgem keep working.</li>
              <li>When the provider refuses the key, the AI pauses and the work waits. It runs after an admin fixes the key.</li>
              <li>When the provider is busy, testgem tries again by itself.</li>
            </ul>
          </>
        ),
      },
      {
        id: 'embeddings',
        title: 'Embeddings: find similar cases',
        summary: 'With an embedding provider, the AI finds the cases that are near in meaning.',
        body: (
          <>
            <p>
              An embedding is a list of numbers that holds the meaning of a case. With embeddings, the AI gets the cases that are near in meaning when it drafts new cases, so it
              repeats fewer of them. In a large project, "AI picks cases for what changed" reads the cases that are nearest to the changed files first. An AI tool that is connected
              over MCP can ask for the cases that are similar to a text or to a case.
            </p>
            <ul>
              <li>
                An admin chooses the provider in <Link to="/admin/ai">Admin › AI</Link>: Voyage AI (recommended) or Google Gemini, and pastes a key of that provider. The key is
                stored encrypted. Without a provider, the embeddings are off and the AI works as before.
              </li>
              <li>testgem makes the embedding of each case by itself, and again when the case or a shared step in it changes. The card shows how many cases are ready.</li>
              <li>A change of the provider or the model removes all embeddings, and testgem makes them again. A change of the provider also removes the key.</li>
              <li>The provider gets the title, the tags, the preconditions and the steps of each case, with the secret values replaced. It gets no test data.</li>
              <li>When the provider is busy, testgem waits and tries again by itself: first after 1 minute, then longer, up to 30 minutes. A key test that passes tries at once, and a search that works ends the wait.</li>
              <li>The cost shows in "Spend this month". It does not count against the monthly limit of the AI.</li>
              <li>On PostgreSQL, the database needs the pgvector extension. SQLite needs nothing more.</li>
            </ul>
          </>
        ),
      },
      {
        id: 'ai-data',
        title: 'What goes to the model',
        summary: 'The text of the task. Never a secret test data value.',
        body: (
          <>
            <ul>
              <li>The text that the task is about: the steps of a case, the text of a GitHub issue, the code of a Playwright test, the error text of a failed test, and the note of the tester.</li>
              <li>
                With the steps of a case, the model gets its preconditions with their setup steps, and the preconditions of its folders. A draft into a folder gets the
                preconditions of that folder, so that the AI does not repeat them in the new cases.
              </li>
              <li>
                With the steps of a case, and with a draft into a folder, the model also gets the definitions that the text can mention (40 at most, each cut to 200
                characters).
              </li>
              <li>Before a text goes to the model, testgem replaces each value of a secret test data parameter of the project with "[secret]". This cannot be turned off.</li>
              <li>Test data rows go to the model in two places only, and never with a secret value: "Fill with AI" gets the rows of its one case, and a bug draft gets the values of one row.</li>
              <li>
                Screenshots of a run go to the model only when an admin turned on "Send screenshots to the model" in Admin › AI. It is off on a new install. testgem cannot find a
                secret inside a picture. Videos and other files are never sent. The screenshots of the steps of a case never go to the model.
              </li>
            </ul>
            <p>A secret that is not a secret parameter in testgem, for example a password that only the test code holds, is not known to testgem and is not removed.</p>
          </>
        ),
      },
      {
        id: 'ai-inbox',
        title: 'The AI inbox and the rules',
        summary: 'Each AI change waits for a person, or a rule accepts it. Each accept can be undone.',
        body: (
          <>
            <p>
              The AI inbox of a project lists the proposals of the AI: case drafts, failure causes, updates of cases, and shared steps for steps that repeat. It also
              lists each test that does not follow its case, with the reasons and the three answers (see "Does the test follow the case?").
            </p>
            <ul>
              <li>A draft of the AI is a real case, but runs skip it until someone accepts it.</li>
              <li>A tester decides case drafts and failure causes. A lead or an admin decides the other kinds.</li>
              <li>
                An admin sets a rule for each kind in Admin › AI: ask a person, accept and keep a notice in the inbox, or accept and only log. "The test is gone", a test that does not
                follow its case, and an update of a case from its test code always wait for a person.
              </li>
              <li>A change that a rule accepted can be undone for 7 days. A tester cannot undo a change to a case.</li>
              <li>A proposal that a person rejected does not come back at the next sync.</li>
              <li>
                "Reject all" rejects all waiting proposals of the open tab, for example all duplicates. It has no undo. The tab "Test code" does not have it: each
                of those proposals needs its own decision.
              </li>
              <li>
                testgem proposes a shared step for 3 or more steps that are the same in 2 cases, or 2 steps that are the same in 3 cases. At most 20 of these
                proposals wait at one time. The next ones come at a sync after you decide some.
              </li>
              <li>
                A shared step for steps that repeat says when a case has a test that follows its steps. After the accept, the AI checks that test again: it must
                still do those steps, in one step with the title of the shared step or in a helper.
              </li>
            </ul>
          </>
        ),
      },
    ],
  },
  {
    title: 'Reference',
    topics: [
      {
        id: 'api',
        title: 'API tokens and the API',
        summary: 'A token acts as its member.',
        body: (
          <>
            <p>
              Each member makes API tokens in <Link to="/settings">Your settings</Link>. testgem shows a token one time only. A request with the header{' '}
              <Code>Authorization: Bearer tgm_…</Code> acts as that member, with the role of that member in each project.
            </p>
            <ul>
              <li>Only a member who is signed in to testgem in the browser can make a token. A token cannot make a token.</li>
              <li>
                A token cannot add or change a member, sign a member out, set a password, or change the settings of Admin › General and Admin › Security, also not the
                token of an admin. An admin does this in the browser. The reason: a token that leaked must not give a sign-in to testgem.
              </li>
              <li>
                A token cannot change the address of the GitHub API (an install that uses GitHub Enterprise has one). Set that address with{' '}
                <Code>TESTGEM_GITHUB_API</Code> on the server. An address that an admin stored through the API comes before that setting, and only a request
                with a browser sign-in changes it. The reason: testgem sends the GitHub token to that address.
              </li>
              <li>
                A new password removes each API token of that member, when the member changes the password and when an admin sets one. Make new tokens after it, also for
                CI. The reason: a person who got into the account can have made a token.
              </li>
              <li>
                A token never gets a secret test data value, also not the token of a tester, a lead or an admin. A secret value in a data row shows as "•••", and a save
                with "•••" keeps the real value. A secret value in other text shows as "[secret]"; a text that comes back unchanged keeps its stored text, and testgem
                refuses a changed or new text with "[secret]". These are the rules of an AI tool (see "Connect an AI tool"). Only a member in the browser reads a secret
                value.
              </li>
              <li>
                A token cannot download the file of a result or a step screenshot, because testgem cannot hide a secret value inside a file. A token can send files, as the
                Playwright reporter does.
              </li>
            </ul>
            <p>
              The screens use the same API, below <Code>/api</Code>. The Playwright reporter posts to <Code>POST /api/projects/KEY/playwright</Code>. The API refuses JSON with a field
              that it does not know.
            </p>
          </>
        ),
      },
      {
        id: 'mcp',
        title: 'Connect an AI tool (MCP)',
        summary: 'Claude Code and other AI tools can read and change your tests.',
        body: (
          <>
            <p>
              testgem is an MCP server (Model Context Protocol) at <Code>{window.location.origin}/mcp</Code>. An AI tool that connects there can analyze your cases, find
              duplicates, improve cases, write new cases, start runs and save results. It uses the same API as the screens.
            </p>
            <p>
              Make an API token in <Link to="/settings">Your settings</Link>, and give it to the AI tool in the header <Code>Authorization: Bearer tgm_…</Code>. For Claude Code:
            </p>
            <Block label="Add testgem to Claude Code">{`claude mcp add --transport http testgem ${window.location.origin}/mcp \\
  --header "Authorization: Bearer tgm_…"`}</Block>
            <p>For a tool that reads a JSON file of MCP servers:</p>
            <Block label="MCP server settings">{`{
  "mcpServers": {
    "testgem": {
      "type": "http",
      "url": "${window.location.origin}/mcp",
      "headers": { "Authorization": "Bearer tgm_…" }
    }
  }
}`}</Block>
            <ul>
              <li>The AI tool acts as the member of the token, with the role of that member in each project. A viewer token can only read. Each change is in the history of the case and in the audit log, by that member.</li>
              <li>
                The AI tool gets the work on tests: projects, folders, cases, shared steps, test data, run types, runs, the AI inbox, and the tasks of the AI of testgem. It does not get
                admin work (members, the AI key, the GitHub token, security, the audit log, API tokens), the files of results, or the delete of a project.
              </li>
              <li>
                The AI tool can add the screenshot of a step. It asks for a one-time upload link, sends the picture there with a command (curl), and saves the step with the
                screenshot. A link takes one picture and works for 15 minutes, for the member of the token. The token stays in the AI tool, and the picture does not go through
                the text of the AI. The AI tool cannot see a screenshot.
              </li>
              <li>
                The AI tool never gets a secret test data value, also with a tester or lead token. A secret value in a data row shows as "•••", and a save keeps the real value. A secret
                value in other text, for example a title, a step, a note or test code, shows as "[secret]". Dates, IDs and roles stay as they are. When the AI tool saves a case, a
                shared step or a data set, a text that it sends back unchanged keeps its stored text. testgem refuses a changed or new text that contains "[secret]". When two tags or two list options show the same text with "[secret]", the AI tool must keep both or remove both.
              </li>
              <li>
                testgem refuses "•••" where it has no stored value to keep: in a new row, for a new parameter, or for a parameter with a new name. The AI tool can type a new
                secret value there, but it never reads one.
              </li>
              <li>A sign-in in the browser does not work for <Code>/mcp</Code>. Only an API token works.</li>
              <li>
                A program that calls the API below <Code>/api</Code> with a token gets the same rules for secret values (see "API tokens and the API").
              </li>
            </ul>
          </>
        ),
      },
      {
        id: 'server',
        title: 'Run testgem on a server',
        summary: 'HTTPS, the first account, and what testgem protects by itself.',
        body: (
          <>
            <p>
              With its default settings, testgem takes connections from its own machine only (<Code>127.0.0.1:8787</Code>). This page is for the person who puts testgem
              on a server for a team.
            </p>
            <H>Use HTTPS</H>
            <p>
              testgem has no HTTPS of its own. Put a web server with a certificate in front of it (for example Caddy or nginx), and let it forward to testgem. Then set{' '}
              <Code>TESTGEM_PUBLIC_URL</Code> to the address that people type in the browser, for example <Code>https://tests.example.com</Code>.
            </p>
            <ul>
              <li>With an <Code>https://</Code> address, the browser sends the sign-in cookie over HTTPS only.</li>
              <li>
                With an <Code>http://</Code> address that is not of the machine itself, or when testgem takes connections from other machines with no <Code>https://</Code>{' '}
                address, the passwords, the sign-ins and the API tokens cross the network with no encryption. testgem says so in its log at each start.
              </li>
              <li>The Playwright reporter prints a warning when its testgem address is an <Code>http://</Code> address of another machine.</li>
            </ul>
            <H>Make the admin account first</H>
            <p>
              The first person who opens a new testgem makes the admin account, and needs no password for that. So make the admin account before other people can reach
              the address:
            </p>
            <ol>
              <li>Start testgem with its default address (<Code>127.0.0.1:8787</Code>), or behind a firewall.</li>
              <li>
                Open it from the server itself, or through an SSH tunnel (<Code>ssh -L 8787:127.0.0.1:8787 your-server</Code>, then <Code>http://localhost:8787</Code>), and
                make the admin account.
              </li>
              <li>Then open the address to your team.</li>
            </ol>
            <p>When the page "Set up testgem" does not show on a new install, another person made the first account: stop testgem, empty its database, and start again.</p>
            <H>What testgem does by itself</H>
            <ul>
              <li>
                Only the account that runs testgem can read the SQLite database, the key file and the uploaded files (file mode 600). The database holds the password
                hashes and the secret test data. A database file from an older testgem gets this mode at the next start.
              </li>
              <li>
                A request that arrives too slowly is cut: 10 seconds for its first lines, 1 minute for its data, and 30 minutes for a file or a Playwright report. An
                answer that the other side does not read is cut after 2 minutes (a file: 30 minutes). A connection with no request closes after 2 minutes.
              </li>
              <li>
                Each page tells the browser to load scripts, styles and pictures from testgem only, and no other site can show testgem in a frame (a content security
                policy and the usual security headers).
              </li>
            </ul>
            <H>Limit the requests of one address in the web server</H>
            <p>
              testgem cannot see the address of a visitor behind a web server. So it does not limit how many connections or requests one address makes: set such a limit
              in the web server in front of it.
            </p>
            <p>
              Without that limit, a flood of sign-in requests can keep your members out of the sign-in while it lasts. testgem checks only a few passwords at the same
              time, so that a flood cannot take the whole processor, and a sign-in that waits more than 5 seconds gets "The server is busy with other sign-ins". A member
              who is signed in keeps working.
            </p>
          </>
        ),
      },
      {
        id: 'audit',
        title: 'The audit log',
        summary: 'Who changed what, for admins.',
        body: (
          <>
            <p>
              <Link to="/admin/audit">Admin › Audit log</Link> lists what members and the AI changed: members, API tokens, the AI key and rules, GitHub, projects and their members,
              runs that closed, and each AI change that was accepted, rejected or undone. You can filter it and download it as a CSV file.
            </p>
            <p>
              With an API token, one text search (<Code>q</Code>) reads 10,000 entries at most. When older entries are left, the answer has <Code>more</Code> and{' '}
              <Code>before</Code>: ask again with that <Code>before</Code> value.
            </p>
            <p>A password is never in the log. The entries of a project go away when the project is deleted; one entry "Deleted the project" stays.</p>
          </>
        ),
      },
    ],
  },
]

const all = sections.flatMap((s) => s.topics.map((t) => ({ ...t, section: s.title })))

export function Help() {
  const { topic: id = all[0].id } = useParams()
  const [find, setFind] = useState('')
  const at = all.findIndex((t) => t.id === id)
  const topic = all[at]
  const words = find.trim().toLowerCase()
  const shown = (t: Topic) => words === '' || `${t.title} ${t.summary}`.toLowerCase().includes(words)

  return (
    <>
      <SplitPage
        bar={
          <PageBar title="Help" headingBelow={topic !== undefined}>
            <Input type="search" aria-label="Search the help" placeholder="Search the help" className="h-[34px] w-full sm:w-72" value={find} onChange={(e) => setFind(e.target.value)} />
          </PageBar>
        }
        pane={
          <nav aria-label="Help topics" className="flex flex-col gap-4 px-3.5 py-5 text-sm lg:w-[230px]">
            {sections.map((s) => {
              const topics = s.topics.filter(shown)
              if (topics.length === 0) return null
              return (
                <div key={s.title} className="flex flex-col gap-0.5">
                  <span className="px-2.5 pb-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">{s.title}</span>
                  {topics.map((t) => (
                    <NavLink
                      key={t.id}
                      to={`/help/${t.id}`}
                      className={cn('rounded-[7px] px-2.5 py-1.5', t.id === topic?.id ? 'bg-sidebar-accent font-semibold text-foreground' : 'text-ink-soft hover:bg-accent/60')}
                    >
                      {t.title}
                    </NavLink>
                  ))}
                </div>
              )
            })}
            {words !== '' && !all.some(shown) && <p className="px-2.5 text-[13px] text-muted-foreground">No help page matches.</p>}
          </nav>
        }
      >
        <div className="page-col">
          {topic ? (
            <article className="flex max-w-3xl min-w-0 flex-col gap-4 px-6 py-8 text-[15px] leading-relaxed [&_li]:mt-1 [&_ol]:list-decimal [&_ol]:pl-6 [&_ul]:list-disc [&_ul]:pl-6">
              <span className="text-[13px] text-muted-foreground">{topic.section}</span>
              <h1 className="font-display text-3xl font-semibold tracking-tight">{topic.title}</h1>
              <p className="text-base text-ink-soft">{topic.summary}</p>
              {topic.body}
              <div className="mt-6 flex flex-wrap justify-between gap-3 border-t pt-5 text-sm">
                {at > 0 ? (
                  <Link to={`/help/${all[at - 1].id}`} className="flex flex-[1_1_200px] flex-col gap-0.5 rounded-[10px] border px-4 py-3 hover:border-line-strong">
                    <span className="text-xs text-muted-foreground">Previous</span>
                    <span className="font-semibold">{all[at - 1].title}</span>
                  </Link>
                ) : (
                  <span className="flex-[1_1_200px]" />
                )}
                {at < all.length - 1 && (
                  <Link to={`/help/${all[at + 1].id}`} className="flex flex-[1_1_200px] flex-col gap-0.5 rounded-[10px] border px-4 py-3 text-right hover:border-line-strong">
                    <span className="text-xs text-muted-foreground">Next</span>
                    <span className="font-semibold">{all[at + 1].title}</span>
                  </Link>
                )}
              </div>
            </article>
          ) : (
            <div className="flex flex-col gap-3 p-8 text-sm">
              <p>This help page does not exist.</p>
              <Link to="/help" className="text-blue hover:underline">
                Open the first help page
              </Link>
            </div>
          )}
        </div>
      </SplitPage>
    </>
  )
}
