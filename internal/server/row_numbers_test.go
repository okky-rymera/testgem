package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// rowNumbers gives the numbers of the data rows of a case, in their order.
func rowNumbers(rows []api.DataRow) []int {
	out := []int{}
	for _, r := range rows {
		out = append(out, r.Number)
	}
	return out
}

func cardRows(cards ...string) []api.DataRow {
	out := []api.DataRow{}
	for _, c := range cards {
		out = append(out, api.DataRow{Values: map[string]string{"card": c}})
	}
	return out
}

// Each data row has a number that stays when the row moves, and that no
// other row of the case gets again.
func TestRowNumbers(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	card := []api.Param{{Key: "card", Type: api.ParamText}}
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Params: card, Rows: cardRows("Visa", "Amex", "Diners")}}, &c)
	if got := rowNumbers(c.Rows); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("new rows: %v", got)
	}
	save := func(rows []api.DataRow) api.Case {
		t.Helper()
		cur := a.getCase(t, 1)
		cur.Rows = rows
		var out api.Case
		a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: cur.Version, CaseContent: cur.CaseContent}, &out)
		return out
	}

	// A move keeps the numbers. The number that the screen sends does not count for a known row.
	moved := []api.DataRow{c.Rows[2], c.Rows[0], c.Rows[1]}
	moved[0].Number = 9
	if got := rowNumbers(save(moved).Rows); !slices.Equal(got, []int{3, 1, 2}) {
		t.Fatalf("after a move: %v", got)
	}
	// Row 1 (Visa) goes; a new row gets 4, not 1.
	c = a.getCase(t, 1)
	c = save(append([]api.DataRow{c.Rows[0], c.Rows[2]}, cardRows("Maestro")...))
	if got := rowNumbers(c.Rows); !slices.Equal(got, []int{3, 2, 4}) {
		t.Fatalf("after a delete and a new row: %v", got)
	}
	// A new row cannot take the number of a deleted row.
	stolen := cardRows("JCB")
	stolen[0].Number = 1
	c = save(append(c.Rows, stolen...))
	if got := rowNumbers(c.Rows); !slices.Equal(got, []int{3, 2, 4, 5}) {
		t.Fatalf("a new row with the number of a deleted row: %v", got)
	}
	// A restore of version 1 brings Visa back with its number.
	a.must(200, "POST", "/api/projects/CHK/cases/1/restore", api.RestoreRequest{Version: 1}, &c)
	if got := rowNumbers(a.getCase(t, 1).Rows); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("after a restore: %v", got)
	}
	if got := rowNumbers(save(append(a.getCase(t, 1).Rows, cardRows("UnionPay")...)).Rows); !slices.Equal(got, []int{1, 2, 3, 6}) {
		t.Fatalf("a new row after a restore: %v", got)
	}

	// A duplicate keeps the numbers.
	var copied api.Case
	a.must(201, "POST", "/api/projects/CHK/cases/1/duplicate", nil, &copied)
	if got := rowNumbers(copied.Rows); !slices.Equal(got, []int{1, 2, 3, 6}) {
		t.Fatalf("the rows of a copy: %v", got)
	}

	// "Make reusable": the data set keeps the numbers of the rows of the case.
	c = a.getCase(t, 1)
	var set api.DataSet
	a.must(201, "POST", "/api/projects/CHK/data-sets", api.DataSetInput{Name: "Cards", Params: card, Rows: c.Rows}, &set)
	if got := rowNumbers(set.Rows); !slices.Equal(got, []int{1, 2, 3, 6}) {
		t.Fatalf("the rows of a new data set: %v", got)
	}
	// A data set row that goes does not give its number to a new row.
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/data-sets/%d", set.ID),
		api.DataSetInput{Name: "Cards", Params: card, Rows: append(set.Rows[:3:3], cardRows("Discover")...)}, &set)
	if got := rowNumbers(set.Rows); !slices.Equal(got, []int{1, 2, 3, 7}) {
		t.Fatalf("the rows of the data set after a delete and a new row: %v", got)
	}

	// A case with the data set shows the numbers of the data set.
	var withSet api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Refund", DataSetID: &set.ID}}, &withSet)
	if got := rowNumbers(withSet.Rows); !slices.Equal(got, []int{1, 2, 3, 7}) {
		t.Fatalf("the rows of a case with a data set: %v", got)
	}
	// "Use own rows": the screen sends the rows of the data set with no row key. They keep their numbers.
	own := slices.Clone(withSet.Rows)
	for i := range own {
		own[i].RowKey = ""
	}
	withSet.DataSetID = nil
	withSet.Rows = own
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", withSet.Number), api.CaseSave{BaseVersion: withSet.Version, CaseContent: withSet.CaseContent}, &withSet)
	if got := rowNumbers(withSet.Rows); !slices.Equal(got, []int{1, 2, 3, 7}) || withSet.DataSetID != nil {
		t.Fatalf("own rows from the data set: %v", got)
	}

	// A case that had own rows 1 to 3 before it used the data set: "Use own
	// rows" keeps the numbers of the data set, which the tests tag now.
	var back api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Exchange",
		Params: card, Rows: cardRows("Visa", "Amex", "Diners")}}, &back)
	back.DataSetID, back.Params, back.Rows = &set.ID, nil, nil
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", back.Number), api.CaseSave{BaseVersion: back.Version, CaseContent: back.CaseContent}, &back)
	own = slices.Clone(back.Rows)
	for i := range own {
		own[i].RowKey = ""
	}
	back.DataSetID, back.Params, back.Rows = nil, card, own
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", back.Number), api.CaseSave{BaseVersion: back.Version, CaseContent: back.CaseContent}, &back)
	if got := rowNumbers(back.Rows); !slices.Equal(got, []int{1, 2, 3, 7}) {
		t.Fatalf("own rows from the data set, in a case that had own rows before: %v", got)
	}
	// A new row after that still gets a number that no row of the case had.
	back.Rows = append(back.Rows, cardRows("JCB")...)
	a.must(200, "PUT", fmt.Sprintf("/api/projects/CHK/cases/%d", back.Number), api.CaseSave{BaseVersion: back.Version, CaseContent: back.CaseContent}, &back)
	if got := rowNumbers(back.Rows); !slices.Equal(got, []int{1, 2, 3, 7, 8}) {
		t.Fatalf("a new row after own rows from the data set: %v", got)
	}
}

// A tag @KEY-TCn-r reports for the row with the number r, also after the
// rows moved. A row tag wins over the tag of the whole case. An old form of
// a tag, or a row that the case does not have, gives no result and a reason.
func TestRowTagsInAReport(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.setKey(t) // the AI drafts a case for a test with no tag only
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var c api.Case
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Pay",
		Params: []api.Param{{Key: "card", Type: api.ParamText}}, Rows: cardRows("Visa", "Amex", "Diners")}}, &c)
	a.must(201, "POST", "/api/projects/CHK/cases", api.CaseCreate{CaseContent: api.CaseContent{Title: "Browse"}}, nil)
	// Amex goes first: the rows are Amex (2), Visa (1), Diners (3).
	c.Rows = []api.DataRow{c.Rows[1], c.Rows[0], c.Rows[2]}
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)

	test := func(title string, status string, tags ...string) api.PlaywrightTest {
		return api.PlaywrightTest{Title: title, File: "tests/pay.spec.ts", Line: len(title), Tags: tags, Status: status}
	}
	st, rec := a.report(t, "CHK", api.PlaywrightReport{RunKey: "ci-1", Tests: []api.PlaywrightTest{
		test("pays with Visa", "passed", "@CHK-TC1-1"),
		// Both tags: the row tag wins, so Amex and Visa get no result from it.
		test("pays with Diners", "failed", "@CHK-TC1", "@CHK-TC1-3"),
		test("pays with a gone card", "passed", "@CHK-TC1-7"),
		test("pays the old way", "passed", "@CHK-TC1:2"),
		test("browses the old way", "passed", "@CHK-2"),
		// CHK-2 has no rows: this test links nothing, and CHK-2 does not go in the run.
		test("browses a row", "passed", "@CHK-TC2-1"),
		test("has no tag", "passed"),
	}})
	if st != 200 || rec.Unlinked != 5 || rec.Linked != 1 {
		t.Fatalf("report: status %d, %+v", st, rec)
	}
	var run api.Run
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/runs/%d", rec.Run), nil, &run)
	if len(run.Items) != 1 {
		t.Fatalf("only CHK-1 is in the run: %d items", len(run.Items))
	}
	r := run.Items[0].Results
	got := []string{}
	for _, x := range r {
		got = append(got, fmt.Sprintf("%d:%s:%d", x.RowNumber, x.Status, len(x.Tests)))
	}
	// Amex (row 2) has no test: the CI run leaves it out.
	if want := []string{"1:passed:1", "3:failed:1"}; !slices.Equal(got, want) || !slices.Equal(run.Items[0].LeftOutRows, []int{2}) {
		t.Fatalf("the results (row number:status:tests): %q, want %q; left out %v", got, want, run.Items[0].LeftOutRows)
	}
	if rec.Results["1-1"] != r[0].ID || rec.Results["1-3"] != r[1].ID || rec.Results["1-2"] != 0 || rec.Results["1:2"] != 0 {
		t.Fatalf("the receipt: %+v", rec.Results)
	}

	var auto api.Automation
	a.must(200, "GET", "/api/projects/CHK/automation", nil, &auto)
	reasons := map[string]string{}
	for _, u := range auto.Unlinked {
		reasons[u.Title] = u.Reason
	}
	want := map[string]string{
		"pays with a gone card": "The tag @CHK-TC1-7 names a data row that CHK-TC1 does not have.",
		"pays the old way":      "Old tag form @CHK-TC1:2. Write @CHK-TC1-1, the ID of the row at place 2 now.",
		"browses the old way":   "Old tag form @CHK-2. Write @CHK-TC2.",
		"browses a row":         "The tag @CHK-TC2-1 names a data row that CHK-TC2 does not have.",
		"has no tag":            "",
	}
	if len(reasons) != len(want) {
		t.Fatalf("the tests with no case: %+v", auto.Unlinked)
	}
	if c2 := a.getCase(t, 2); c2.Automation != "manual" {
		t.Fatalf("a tag of a row that CHK-2 does not have must not make it automated: %s", c2.Automation)
	}
	for title, reason := range want {
		if got, ok := reasons[title]; !ok || got != reason {
			t.Errorf("the reason of %q: %q, want %q", title, got, reason)
		}
	}
	// The AI drafts a case for the test with no tag only.
	rows, err := a.pool.Query(ctx, `select payload->>'test_title' from ai_jobs where kind = 'draft_test'`)
	if err != nil {
		t.Fatal(err)
	}
	var drafted []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		drafted = append(drafted, s)
	}
	if len(drafted) != 1 || !strings.Contains(drafted[0], "has no tag") {
		t.Fatalf("draft tasks: %q", drafted)
	}
}
