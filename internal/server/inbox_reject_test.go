package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// repeatCases makes cases that all have the same steps, then a step of their own.
func (a *app) repeatCases(group string, steps, cases int) {
	same := []api.Step{}
	for i := range steps {
		same = append(same, api.Step{Kind: api.StepInline, Action: fmt.Sprintf("%s step %d.", group, i+1)})
	}
	for i := range cases {
		title := fmt.Sprintf("%s case %d", group, i+1)
		a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: title,
			Steps: append(append([]api.Step{}, same...), api.Step{Kind: api.StepInline, Action: title + "."})}}, nil)
	}
}

// 2 steps in 2 cases are too small for a shared step. 2 steps in 3 cases, or
// 3 steps in 2 cases, give a proposal.
func TestSmallRepeatsGiveNoProposal(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.repeatCases("Small", 2, 2)
	a.repeatCases("Wide", 2, 3)
	a.repeatCases("Long", 3, 2)
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	titles := []string{}
	for _, it := range a.inbox(t, "CHK", "").Items {
		titles = append(titles, it.Title)
	}
	all := strings.Join(titles, "\n")
	if len(titles) != 2 || !strings.Contains(all, "Wide step 1") || !strings.Contains(all, "Long step 1") {
		t.Fatalf("proposals: %q", titles)
	}
}

// At most 20 "make a shared step" proposals wait. The next ones come after a
// person decided some, and one that is out of date takes no place.
func TestWaitingDuplicatesHaveALimit(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for i := range 23 {
		a.repeatCases(fmt.Sprintf("Group %02d", i), 3, 2)
	}
	sync := func(times int) []api.Suggestion {
		t.Helper()
		for range times {
			a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
		}
		return a.inbox(t, "CHK", "").Items
	}
	items := sync(6) // 5 new ones at each sync
	if len(items) != 20 {
		t.Fatalf("%d proposals wait, want 20", len(items))
	}

	// A case of the first group changes, so its steps do not repeat any more.
	// Its proposal leaves the inbox, and the place goes to a new group.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	edit := c.CaseContent
	edit.Steps = []api.Step{{Kind: api.StepInline, Action: "Something else."}}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	items = sync(1)
	if len(items) != 20 {
		t.Fatalf("after a change: %d proposals wait, want 20", len(items))
	}
	for _, it := range items {
		if strings.Contains(it.Title, "Group 00") {
			t.Fatalf("a proposal that nobody can accept still waits: %s", it.Title)
		}
	}
	a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/reject", items[0].ID), nil, nil)
	if items = sync(1); len(items) != 20 {
		t.Fatalf("after a reject: %d proposals wait, want 20", len(items))
	}
	// One more group is left for the place of the next reject, then none.
	a.must(200, "POST", "/api/projects/CHK/inbox/reject", api.InboxReject{Kind: "dup"}, nil)
	if items = sync(2); len(items) != 1 {
		t.Fatalf("rejected proposals came back: %d wait, want 1", len(items))
	}
}

// One request rejects all waiting proposals of a kind, or the ones of a list.
func TestRejectManyProposals(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(202, "POST", "/api/projects/CHK/ai/draft", api.DraftRequest{Text: "Klarna must show for orders of $35 or more, and stay hidden below $35."}, nil)
	a.srv.WorkAll(ctx)
	for i := range 4 {
		a.repeatCases(fmt.Sprintf("Group %d", i), 3, 2)
	}
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	in := a.inbox(t, "CHK", "")
	if in.Counts["draft"] != 2 || in.Counts["dup"] != 4 {
		t.Fatalf("the inbox at the start: %v", in.Counts)
	}
	dups, drafts := []int64{}, []int64{}
	draftCase := 0
	for _, it := range in.Items { // the newest first
		if it.Kind == "dup" {
			dups = append(dups, it.ID)
		} else {
			drafts = append(drafts, it.ID)
			draftCase = *it.CaseNumber
		}
	}
	path := "/api/projects/CHK/inbox/reject"
	a.must(400, "POST", path, api.InboxReject{}, nil)
	a.must(400, "POST", path, api.InboxReject{Kind: "dup", IDs: dups}, nil)
	a.must(422, "POST", path, api.InboxReject{Kind: "drift"}, nil)
	a.must(422, "POST", path, api.InboxReject{Kind: "other"}, nil)
	a.must(422, "POST", path, api.InboxReject{IDs: make([]int64, 501)}, nil)

	// A tester cannot reject duplicates, also not in a list with a draft: nothing changes.
	lena := a.tester(t)
	lena.must(403, "POST", path, api.InboxReject{Kind: "dup"}, nil)
	lena.must(403, "POST", path, api.InboxReject{IDs: []int64{drafts[0], dups[0]}}, nil)
	if got := a.inbox(t, "CHK", "").Counts; got["draft"] != 2 || got["dup"] != 4 {
		t.Fatalf("a refused request changed the inbox: %v", got)
	}

	// A proposal of another project stays.
	var out api.InboxRejected
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	a.must(200, "POST", "/api/projects/OTH/inbox/reject", api.InboxReject{IDs: dups}, &out)
	if out.Rejected != 0 {
		t.Fatalf("a request of another project rejected %d", out.Rejected)
	}

	// up_to keeps the proposals that the person did not see.
	logged := a.count(t, `select count(*) from activity`)
	a.must(200, "POST", path, api.InboxReject{Kind: "dup", UpTo: dups[1]}, &out)
	if out.Rejected != 3 {
		t.Fatalf("rejected %d duplicates, want 3", out.Rejected)
	}
	if n := a.count(t, `select count(*) from activity`) - logged; n != 1 {
		t.Fatalf("%d lines in the activity log, want 1", n)
	}
	if got := a.inbox(t, "CHK", "").Counts; got["draft"] != 2 || got["dup"] != 1 {
		t.Fatalf("after the reject of 3 duplicates: %v", got)
	}
	// A list skips the ones that do not wait any more.
	a.must(200, "POST", path, api.InboxReject{IDs: dups}, &out)
	if out.Rejected != 1 {
		t.Fatalf("rejected %d of the list, want 1", out.Rejected)
	}
	// A reject by a person holds: the next sync does not make them again.
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	if got := a.inbox(t, "CHK", "").Counts; got["dup"] != 0 {
		t.Fatalf("the duplicates came back: %v", got)
	}

	// A tester rejects the drafts. Their cases leave the lists.
	lena.must(200, "POST", path, api.InboxReject{Kind: "draft"}, &out)
	var c api.Case
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d", draftCase), nil, &c)
	if out.Rejected != 2 || !c.Archived {
		t.Fatalf("rejected %d drafts, archived %v", out.Rejected, c.Archived)
	}
}

// A proposal about test code needs its own decision, so a list with one is
// refused, for each type of proposal.
func TestRejectManyRefusesTestCode(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.repeatCases("Group", 3, 2)
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	dup := a.inbox(t, "CHK", "").Items[0].ID
	for _, typ := range []string{"review", "deleted", "update", "case"} {
		id := a.addProposal(t, "drift", "pending", fmt.Sprintf(`{"type":%q,"case_number":1}`, typ))
		a.must(409, "POST", "/api/projects/CHK/inbox/reject", api.InboxReject{IDs: []int64{dup, id}}, nil)
	}
	if n := a.count(t, `select count(*) from ai_suggestions where status = 'pending'`); n != 5 {
		t.Fatalf("%d proposals wait, want 5", n)
	}
}

// addProposal writes a proposal of the project CHK to the database.
func (a *app) addProposal(t *testing.T, kind, status, payload string) int64 {
	t.Helper()
	var id int64
	if err := a.pool.QueryRow(ctx, `
		insert into ai_suggestions (project_id, kind, title, why, source, source_url, model, payload, status, decided_at, undo_until)
		select id, $1, 'A proposal', '', '', '', '', $2, $3, case when $3 <> 'pending' then now() end, case when $3 = 'accepted' then now() + interval '7 days' end
		from projects where key = 'CHK' returning id`, kind, payload, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// The list has 200 proposals. Many of one kind must not hide the ones of
// another kind, or an accepted one that a person can still undo.
func TestInboxWithMoreThan200Proposals(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.repeatCases("Group", 3, 2)
	draft := a.addProposal(t, "draft", "pending", `{"type":"case","case_number":1}`)
	accepted := a.addProposal(t, "stale", "accepted", `{"type":"update","case_number":1}`)
	for range 205 {
		a.addProposal(t, "dup", "pending", `{"type":"shared"}`)
	}
	list := func(query string) []api.Suggestion {
		t.Helper()
		var in api.Inbox
		a.must(200, "GET", "/api/projects/CHK/inbox?"+query, nil, &in)
		return in.Items
	}
	if n := len(list("")); n != 200 {
		t.Fatalf("all kinds: %d, want 200", n)
	}
	if n := len(list("kind=dup")); n != 200 {
		t.Fatalf("duplicates: %d, want 200", n)
	}
	if got := list("kind=draft"); len(got) != 1 || got[0].ID != draft {
		t.Fatalf("the old draft: %+v", got)
	}
	a.must(422, "GET", "/api/projects/CHK/inbox?kind=other", nil, nil)

	a.must(200, "POST", "/api/projects/CHK/inbox/reject", api.InboxReject{Kind: "dup"}, nil)
	got := list("show=done")
	if len(got) != 201 || got[200].ID != accepted {
		t.Fatalf("decided: %d, want the newest 200 and the one with an undo", len(got))
	}
	if n := len(list("show=done&kind=dup")); n != 200 {
		t.Fatalf("decided duplicates: %d, want 200", n)
	}
}

// A new step above the steps that repeat moves them. The new proposal takes
// the place of the old one, also when the limit is reached and for more than
// 5 groups in one sync.
func TestMovedStepsKeepTheirProposalAtTheLimit(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	for i := range 22 {
		a.repeatCases(fmt.Sprintf("Group %02d", i), 3, 2)
	}
	for range 5 {
		a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	}
	// More than 20 wait, as in a project from before the limit.
	for range 10 {
		a.addProposal(t, "dup", "pending", `{"type":"shared"}`)
	}
	for i := range 7 { // the first case of 7 groups
		path := fmt.Sprintf("/api/projects/CHK/cases/%d", 2*i+1)
		var c api.Case
		a.must(200, "GET", path, nil, &c)
		edit := c.CaseContent
		edit.Steps = append([]api.Step{{Kind: api.StepInline, Action: fmt.Sprintf("Start %d.", i)}}, edit.Steps...)
		a.must(200, "PUT", path, api.CaseSave{BaseVersion: c.Version, CaseContent: edit}, nil)
	}
	a.must(200, "POST", "/api/projects/CHK/sync", nil, nil)
	items := a.inbox(t, "CHK", "").Items
	titles := map[string]int64{}
	for _, it := range items {
		titles[it.Title] = it.ID
	}
	if len(items) != 30 {
		t.Fatalf("%d proposals wait, want 30", len(items))
	}
	for i := range 7 {
		id := titles[fmt.Sprintf(`Make "Group %02d step 1" a shared step`, i)]
		if id == 0 {
			t.Fatalf("group %d lost its proposal: %v", i, titles)
		}
		a.must(204, "POST", fmt.Sprintf("/api/projects/CHK/inbox/%d/accept", id), nil, nil)
	}
}
