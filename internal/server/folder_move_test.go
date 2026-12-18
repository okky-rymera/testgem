package server_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// moveFolder sends a move of a folder and checks the status.
func moveFolder(c *client, want int, project string, id int64, in api.FolderUpdate) {
	c.t.Helper()
	c.must(want, "PATCH", fmt.Sprintf("/api/projects/%s/folders/%d", project, id), in, nil)
}

// moveLines gives the lines of the activity log about folder moves, the newest first.
func moveLines(a *app) []string {
	var acts []api.Activity
	a.must(200, "GET", "/api/admin/activity", nil, &acts)
	var out []string
	for _, x := range acts {
		if strings.HasPrefix(x.Text, "Moved the folder") {
			out = append(out, x.Text)
		}
	}
	return out
}

func parentOf(t *testing.T, c *client, id int64) int64 {
	t.Helper()
	if p := folderOf(t, c, id).ParentID; p != nil {
		return *p
	}
	return 0
}

// A folder moves into another folder or to the top level, with all that is in it. Its cases get the
// preconditions of their new folders above. Each move is in the activity log.
func TestMoveFolder(t *testing.T) {
	// Checkout > Payment, with CHK-TC1 in Payment.
	a, checkout, payment := precondProject(t)
	var shipping, cards api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Shipping", Kind: api.FolderCase}, &shipping)
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Cards", Kind: api.FolderCase, ParentID: &payment}, &cards)
	pre := func(id int64, text string) {
		a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", id), api.FolderUpdate{
			Preconditions: &[]api.Precondition{{Text: text, Steps: []api.Step{}}}, PreconditionsRev: one(0)}, nil)
	}
	pre(checkout, "The cart has one item.")
	pre(shipping.ID, "An address is saved.")
	folderPre := func() []string {
		var c api.Case
		a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
		out := []string{}
		for _, p := range c.FolderPreconditions {
			out = append(out, p.FolderName+": "+p.Text)
		}
		return out
	}
	if got := strings.Join(folderPre(), "|"); got != "Checkout: The cart has one item." {
		t.Fatalf("before the move, the case gets %q", got)
	}

	// Into another folder: the folders inside it and its cases go with it.
	moveFolder(a.client, 204, "CHK", payment, api.FolderUpdate{ParentID: &shipping.ID})
	if got := parentOf(t, a.client, payment); got != shipping.ID {
		t.Fatalf("the parent after the move: %d, want %d", got, shipping.ID)
	}
	if got := parentOf(t, a.client, cards.ID); got != payment {
		t.Fatalf("the folder inside it has the parent %d, want %d", got, payment)
	}
	if got := strings.Join(folderPre(), "|"); got != "Shipping: An address is saved." {
		t.Fatalf("after the move, the case gets %q", got)
	}
	if got := moveLines(a); len(got) != 1 || got[0] != "Moved the folder Payment into the folder Shipping" {
		t.Fatalf("the activity log: %v", got)
	}

	// The same place again changes nothing and logs nothing.
	moveFolder(a.client, 204, "CHK", payment, api.FolderUpdate{ParentID: &shipping.ID})
	if got := moveLines(a); len(got) != 1 {
		t.Fatalf("a move to the same place wrote a line: %v", got)
	}

	// To the top level, with a rename in the same request: the log has the new name.
	name := "Payments"
	moveFolder(a.client, 204, "CHK", payment, api.FolderUpdate{Name: &name, NoParent: true})
	if got := folderOf(t, a.client, payment); got.ParentID != nil || got.Name != "Payments" {
		t.Fatalf("after the move to the top: %+v", got)
	}
	if got := folderPre(); len(got) != 0 {
		t.Fatalf("at the top level, the case still gets %v", got)
	}
	if got := moveLines(a); len(got) != 2 || got[0] != "Moved the folder Payments to the top level" {
		t.Fatalf("the activity log: %v", got)
	}
	moveFolder(a.client, 204, "CHK", payment, api.FolderUpdate{NoParent: true})
	if got := moveLines(a); len(got) != 2 {
		t.Fatalf("a move to the top of a top folder wrote a line: %v", got)
	}

	// Not into itself, nor into a folder inside it at any depth. Nothing changes.
	var saved api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Saved", Kind: api.FolderCase, ParentID: &cards.ID}, &saved)
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &payment})
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &cards.ID})
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &saved.ID})
	// A refused move refuses the whole request: the rename does not save either.
	other := "Other name"
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{Name: &other, ParentID: &saved.ID})
	if got := folderOf(t, a.client, payment); got.ParentID != nil || got.Name != "Payments" {
		t.Fatalf("a refused move changed the folder: %+v", got)
	}
	// A folder inside it can move out, above it.
	moveFolder(a.client, 204, "CHK", saved.ID, api.FolderUpdate{ParentID: &checkout})
	if got := parentOf(t, a.client, saved.ID); got != checkout {
		t.Fatalf("the parent of Saved: %d", got)
	}

	// Both ways at once, a folder that does not exist, a folder of shared steps, a folder of
	// another project.
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &shipping.ID, NoParent: true})
	missing := int64(999999)
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &missing})
	var sharedTop, sharedSub api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Sign in", Kind: api.FolderShared}, &sharedTop)
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &sharedTop.ID})
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	var otherFolder api.Folder
	a.must(201, "POST", "/api/projects/OTH/folders", api.FolderInput{Name: "Elsewhere", Kind: api.FolderCase}, &otherFolder)
	moveFolder(a.client, 422, "CHK", payment, api.FolderUpdate{ParentID: &otherFolder.ID})
	// The folder through another project is not found.
	moveFolder(a.client, 404, "OTH", payment, api.FolderUpdate{ParentID: &otherFolder.ID})
	if got := parentOf(t, a.client, payment); got != 0 {
		t.Fatalf("a refused move changed the parent to %d", got)
	}

	// A folder of shared steps moves into another folder of shared steps.
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Accounts", Kind: api.FolderShared}, &sharedSub)
	moveFolder(a.client, 204, "CHK", sharedSub.ID, api.FolderUpdate{ParentID: &sharedTop.ID})
	moveFolder(a.client, 422, "CHK", sharedSub.ID, api.FolderUpdate{ParentID: &checkout})

	// A tester moves a folder; a viewer cannot.
	moveFolder(a.tester(t), 204, "CHK", payment, api.FolderUpdate{ParentID: &checkout})
	viewer, _ := a.member(t, "Vic", api.RoleViewer)
	moveFolder(viewer, 403, "CHK", payment, api.FolderUpdate{NoParent: true})
	if got := parentOf(t, a.client, payment); got != checkout {
		t.Fatalf("the parent after the moves of the tester and the viewer: %d", got)
	}
}

// Over MCP, update_folder moves a folder, and refuses a move into a folder inside it.
func TestMCPMoveFolder(t *testing.T) {
	a, checkout, payment := precondProject(t)
	tester, _ := a.member(t, "Tess", api.RoleTester)
	m := connectMCP(t, a.base, tester.newToken())
	m.must("update_folder", map[string]any{"project": "CHK", "id": payment, "body": map[string]any{"no_parent": true}}, nil)
	if got := parentOf(t, a.client, payment); got != 0 {
		t.Fatalf("after no_parent over MCP, the parent is %d", got)
	}
	m.must("update_folder", map[string]any{"project": "CHK", "id": checkout, "body": map[string]any{"parent_id": payment}}, nil)
	if got := parentOf(t, a.client, checkout); got != payment {
		t.Fatalf("after parent_id over MCP, the parent is %d", got)
	}
	m.mustFail("update_folder", map[string]any{"project": "CHK", "id": payment, "body": map[string]any{"parent_id": checkout}},
		"cannot move into itself or into a folder inside it")
}

// Two opposite moves at the same time (A into B, B into A) never make a loop of parents: one of them is
// refused with its reason. A loop would make each tree query of the server run forever. On SQLite the
// writes wait for each other anyway; on PostgreSQL the lock of the moves does it.
func TestMoveFolderOppositeMovesAtOnce(t *testing.T) {
	a, _, _ := precondProject(t)
	for i := range 30 {
		var x, y api.Folder
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("X%d", i), Kind: api.FolderCase}, &x)
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("Y%d", i), Kind: api.FolderCase}, &y)
		codes := make([]int, 2)
		var wg sync.WaitGroup
		for j, move := range [][2]int64{{x.ID, y.ID}, {y.ID, x.ID}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[j] = a.do("PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", move[0]), api.FolderUpdate{ParentID: &move[1]}, nil)
			}()
		}
		wg.Wait()
		// One is saved, and the other is refused with its reason, not with a server error (on PostgreSQL, a
		// deadlock of the two rows with no lock of the moves).
		if !(codes[0] == 204 && codes[1] == 422) && !(codes[0] == 422 && codes[1] == 204) {
			t.Fatalf("round %d: the two opposite moves answered %v, want one 204 and one 422", i, codes)
		}
	}
}

// A move into a folder and the delete of that folder at the same time. The delete must see the moved
// folder, or the move must see that the folder is gone. Here the moved folder has a definition that a
// case mentions, so a delete that sees it stops (409). With no lock of the moves in the delete, on
// PostgreSQL the delete checks the folder before the move is saved, and then deletes the moved folder
// with it, its definition in use too (204 and 204), or the move fails with a server error.
func TestMoveFolderIntoAFolderThatIsDeleted(t *testing.T) {
	a, _ := defProject(t)
	for i := range 30 {
		var x, y api.Folder
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("Moved %d", i), Kind: api.FolderCase}, &x)
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("Deleted %d", i), Kind: api.FolderCase}, &y)
		a.newDef(t, fmt.Sprintf("Product %d", i), "Three variations", &x.ID)
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &x.ID, CaseContent: api.CaseContent{Title: fmt.Sprintf("Shop %d", i),
			Steps: []api.Step{{Kind: api.StepInline, Action: fmt.Sprintf("Find [[Product %d]].", i)}}}}, nil)

		var move, del int
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			move = a.do("PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", x.ID), api.FolderUpdate{ParentID: &y.ID}, nil)
		}()
		go func() {
			defer wg.Done()
			del = a.do("DELETE", fmt.Sprintf("/api/projects/CHK/folders/%d", y.ID), nil, nil)
		}()
		wg.Wait()
		// Either the move is saved and the delete stops on the definition, or the delete is saved and
		// the move is refused because its folder is gone.
		if !(move == 204 && del == 409) && !(move == 422 && del == 204) {
			t.Fatalf("round %d: the move answered %d and the delete %d, want 204 and 409, or 422 and 204", i, move, del)
		}
		a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/folders/%d", x.ID), nil, nil)
	}
}

// Each write that puts an item into a folder, at the same time as the delete of that folder. The write
// is saved before the delete (the item goes with the folder, or loses it, with the checks of the
// delete), or after it (refused, 422, because the folder is gone; a copy goes to no folder). With no
// lock of the folder tree in the write, on PostgreSQL the write checks the folder, the delete runs,
// and then the write fails on its folder with a server error.
func TestWriteIntoAFolderThatIsDeleted(t *testing.T) {
	a, _ := defProject(t)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Loose case"}}, nil)
	a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{Title: "Sign in", Steps: []api.SharedLine{{Action: "Sign in."}}}}, nil)
	// put returns the method, the path and the body of a write that puts an item into the folder.
	writes := []struct {
		name    string
		kind    api.FolderKind
		put     func(i int, folder api.Folder) (string, string, any)
		refused int // the answer when the folder is gone; 0 is 422
	}{
		{name: "a new folder", kind: api.FolderCase, put: func(i int, f api.Folder) (string, string, any) {
			return "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("Inner %d", i), Kind: api.FolderCase, ParentID: &f.ID}
		}},
		{name: "a new case", kind: api.FolderCase, put: func(i int, f api.Folder) (string, string, any) {
			return "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &f.ID, CaseContent: api.CaseContent{Title: fmt.Sprintf("New %d", i)}}
		}},
		{name: "a case move", kind: api.FolderCase, put: func(i int, f api.Folder) (string, string, any) {
			return "PATCH", "/api/projects/CHK/cases/1", api.CaseMove{FolderID: &f.ID}
		}},
		{name: "a move of many cases", kind: api.FolderCase, put: func(i int, f api.Folder) (string, string, any) {
			return "POST", "/api/projects/CHK/cases/bulk", api.CaseBulk{Numbers: []int{1}, FolderID: &f.ID}
		}},
		{name: "a copy of a case", kind: api.FolderCase, put: func(i int, f api.Folder) (string, string, any) {
			var c api.Case
			a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{FolderID: &f.ID, CaseContent: api.CaseContent{Title: fmt.Sprintf("Source %d", i)}}, &c)
			return "POST", fmt.Sprintf("/api/projects/CHK/cases/%d/duplicate", c.Number), nil
		}},
		{name: "a new definition", kind: api.FolderCase, refused: 404, put: func(i int, f api.Folder) (string, string, any) {
			return "POST", "/api/projects/CHK/definitions", api.DefinitionInput{Name: fmt.Sprintf("Product %d", i), Text: "Three variations", FolderID: &f.ID}
		}},
		{name: "a new shared step", kind: api.FolderShared, put: func(i int, f api.Folder) (string, string, any) {
			return "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{FolderID: &f.ID, SharedContent: api.SharedContent{Title: fmt.Sprintf("Pay %d", i), Steps: []api.SharedLine{{Action: "Pay."}}}}
		}},
		{name: "a shared step move", kind: api.FolderShared, put: func(i int, f api.Folder) (string, string, any) {
			return "PATCH", "/api/projects/CHK/shared-steps/1", api.SharedMove{FolderID: &f.ID}
		}},
		{name: "a copy of a shared step", kind: api.FolderShared, put: func(i int, f api.Folder) (string, string, any) {
			var x api.SharedStep
			a.must(201, "POST", "/api/projects/CHK/shared-steps", api.SharedCreate{FolderID: &f.ID, SharedContent: api.SharedContent{Title: fmt.Sprintf("Copy source %d", i), Steps: []api.SharedLine{{Action: "Pay."}}}}, &x)
			return "POST", fmt.Sprintf("/api/projects/CHK/shared-steps/%d/duplicate", x.Number), nil
		}},
	}
	for _, w := range writes {
		refused := w.refused
		if refused == 0 {
			refused = 422
		}
		for i := range 30 {
			var f api.Folder
			a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("%s %d", w.name, i), Kind: w.kind}, &f)
			method, path, body := w.put(i, f)
			var write, del int
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				write = a.do(method, path, body, nil)
			}()
			go func() {
				defer wg.Done()
				del = a.do("DELETE", fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID), nil, nil)
			}()
			wg.Wait()
			if del != 204 || !(write >= 200 && write < 300 || write == refused) {
				t.Fatalf("%s, round %d: the write answered %d and the delete %d, want 2xx or %d, and 204", w.name, i, write, del, refused)
			}
		}
	}
}

// The AI drafts cases into a folder that a member deletes at the same time. The drafts go into the
// folder before the delete (and lose it with the delete), or into no folder after it. With no lock of
// the folder tree in the draft, on PostgreSQL the draft checks the folder, the delete runs, and then
// the draft fails on its folder: the job fails and the drafts are lost.
func TestAIDraftIntoAFolderThatIsDeleted(t *testing.T) {
	a, _ := defProject(t)
	a.setKey(t)
	ctx := t.Context()
	for i := range 30 {
		var f api.Folder
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: fmt.Sprintf("Drafts %d", i), Kind: api.FolderCase}, &f)
		a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{FolderID: &f.ID,
			Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
		var del int
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			a.srv.WorkAll(ctx)
		}()
		go func() {
			defer wg.Done()
			del = a.do("DELETE", fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID), nil, nil)
		}()
		wg.Wait()
		var status, failure string
		if err := a.pool.QueryRow(ctx, `select status, coalesce(error, '') from ai_jobs order by id desc limit 1`).Scan(&status, &failure); err != nil {
			t.Fatal(err)
		}
		if del != 204 || status != "done" {
			t.Fatalf("round %d: the delete answered %d, and the job is %s (%s), want 204 and done", i, del, status, failure)
		}
	}
}
