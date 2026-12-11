package server_test

// The map of test cases to code: the save of each mode, the check of changed
// files, the mark of the sync, and the read routes.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/server"
)

const leadPHP = "<?php\nclass Lead {\n  function save() {}\n  function export() {}\n}\n"

var (
	commitA = strings.Repeat("a", 40)
	commitB = strings.Repeat("b", 40)
)

// mapApp is codeApp with the file src/lead.php in the repository.
func mapApp(t *testing.T) (*app, *fakeGitHub) {
	t.Helper()
	a, gh := codeApp(t)
	gh.mu.Lock()
	gh.files["src/lead.php"] = leadPHP
	gh.files["src/util.php"] = "<?php\n"
	gh.mu.Unlock()
	return a, gh
}

func unit(file int, hash, lines string, cases ...string) api.CodeUnitIn {
	return api.CodeUnitIn{File: file, Hash: hash, Range: lines, Cases: cases}
}

func (a *app) saveMap(t *testing.T, in api.CodeMapSave) api.CodeMapSaved {
	t.Helper()
	if in.Commit == "" {
		in.Commit = commitA
	}
	var out api.CodeMapSaved
	a.must(200, "POST", "/api/projects/CHK/code-map", in, &out)
	return out
}

func (a *app) codeMap(t *testing.T) api.CodeMap {
	t.Helper()
	var out api.CodeMap
	a.must(200, "GET", "/api/projects/CHK/code-map", nil, &out)
	return out
}

func (a *app) caseMap(t *testing.T, n int) api.CaseCodeMap {
	t.Helper()
	var out api.CaseCodeMap
	a.must(200, "GET", fmt.Sprintf("/api/projects/CHK/cases/%d/code-map", n), nil, &out)
	return out
}

func (a *app) mapWork(t *testing.T) api.CodeMapWork {
	t.Helper()
	var out api.CodeMapWork
	a.must(200, "GET", "/api/projects/CHK/code-map/work", nil, &out)
	return out
}

// mapAttention gives the line of the code map in "Needs attention", or nil.
func (a *app) mapAttention(t *testing.T) *api.Attention {
	t.Helper()
	var o api.Overview
	a.must(200, "GET", "/api/projects/CHK/overview", nil, &o)
	for i := range o.Attention {
		if o.Attention[i].Title == "The code map needs an update" {
			return &o.Attention[i]
		}
	}
	return nil
}

func leadFile() api.CodeMapFileIn {
	return api.CodeMapFileIn{Path: "src/lead.php", SHA: blobSHA(leadPHP)}
}

func TestCodeMapSave(t *testing.T) {
	a, _ := mapApp(t)
	if m := a.codeMap(t); m.HasMap || m.LastSave != nil || m.CasesWithNoCodeCount != 0 || a.caseMap(t, 1).HasMap {
		t.Fatalf("no map yet: %+v", m)
	}

	// The list of files first: each file is "not mapped yet".
	got := a.saveMap(t, api.CodeMapSave{Tool: "map skill 1", Replace: "list",
		Files: []api.CodeMapFileIn{leadFile(), {Path: "src/util.php", SHA: blobSHA("<?php\n")}}})
	if got.Files != 2 || got.Units != 0 {
		t.Fatalf("list: %+v", got)
	}
	if m := a.codeMap(t); !m.HasMap || m.Totals.Files != 2 || m.Work.NotMapped != 2 || len(m.NotMapped) != 2 || m.LastSave == nil || m.LastSave.Tool != "map skill 1" {
		t.Fatalf("after the list: %+v", m)
	}

	// The units of one file: cases (each form of a case ID), a decision, and
	// feature code with no case.
	lib := api.CodeUnitIn{File: 0, Hash: "h-lib", Range: "1-5", Decision: "library"}
	gap := api.CodeUnitIn{File: 0, Hash: "h-export", Range: "32-40", Symbol: "Lead::export", Note: "Exports the leads as CSV."}
	got = a.saveMap(t, api.CodeMapSave{Replace: "files", Files: []api.CodeMapFileIn{leadFile()},
		Units: []api.CodeUnitIn{unit(0, "h-save", "10-20", "CHK-TC1"), unit(0, "h-mail", "22,23-30", "@chk-tc2", "CHK-3", "CHK-TC3:2"), lib, gap}})
	if got.Units != 4 || got.Links != 3 || len(got.Skipped) != 0 {
		t.Fatalf("files: %+v", got)
	}
	m := a.codeMap(t)
	if m.Totals.Units != 3 || m.Totals.Lines != 11+9+9 || m.Totals.CoveredUnits != 2 || m.Totals.CoveredLines != 20 || m.Work.NotMapped != 1 ||
		m.GapCount != 1 || m.Gap[0].Hash != "h-export" || m.Gap[0].Note != "Exports the leads as CSV." || m.Gap[0].Range != "32-40" ||
		m.CasesWithNoCodeCount != 1 || m.CasesWithNoCode[0].Number != 4 {
		t.Fatalf("totals: %+v", m)
	}
	cm := a.caseMap(t, 1)
	if !cm.HasMap || cm.LastSave == nil || cm.LastSave.Commit != commitA || len(cm.Units) != 1 || cm.Units[0].Range != "10-20" ||
		cm.Units[0].URL != "https://github.com/acme/shop/blob/"+commitA+"/src/lead.php#L10-L20" ||
		len(cm.Units[0].Cases) != 1 || cm.Units[0].Cases[0].Number != 1 {
		t.Fatalf("the code of case 1: %+v", cm)
	}
	if cm := a.caseMap(t, 2); len(cm.Units) != 1 || len(cm.Units[0].Cases) != 2 {
		t.Fatalf("a unit with two cases: %+v", cm)
	}

	// A refused save names each problem and stores nothing.
	var e api.Error
	bad := api.CodeMapSave{Replace: "files", Commit: commitA, Files: []api.CodeMapFileIn{leadFile(), {Path: "../x", SHA: "abc"}},
		Units: []api.CodeUnitIn{unit(0, "h1", "20-10"), unit(0, "h2", "1", "CHK-TC99"), unit(0, "h2", "2"), unit(0, "bad hash!", "3"),
			{File: 0, Hash: "h3", Range: "4", Cases: []string{"CHK-TC1"}, Decision: "library"}, unit(0, "h4", "5", "SHOP-TC1")}}
	a.must(422, "POST", "/api/projects/CHK/code-map", bad, &e)
	for _, want := range []string{"../x", "full git hash", "20-10", "CHK-TC99 does not exist", "two units with the hash h2", "bad hash", "not both", "SHOP-TC1"} {
		if !strings.Contains(e.Error, want) {
			t.Errorf("the message must name %q: %s", want, e.Error)
		}
	}
	a.must(422, "POST", "/api/projects/CHK/code-map", api.CodeMapSave{Replace: "list", Commit: commitA,
		Files: []api.CodeMapFileIn{leadFile()}, Units: []api.CodeUnitIn{unit(0, "h1", "1")}}, &e)
	if !strings.Contains(e.Error, `replace "list" has files only`) {
		t.Fatalf("units in a list: %s", e.Error)
	}
	if m := a.codeMap(t); m.Totals.Units != 3 {
		t.Fatalf("a refused save changed the map: %+v", m.Totals)
	}

	// An archived case gets no link, and the answer says why.
	a.must(200, "PATCH", "/api/projects/CHK/cases/3", api.CaseMove{Archived: ptr(true)}, nil)
	got = a.saveMap(t, api.CodeMapSave{Replace: "files", Files: []api.CodeMapFileIn{leadFile()},
		Units: []api.CodeUnitIn{unit(0, "h-save", "10-20", "CHK-TC1"), unit(0, "h-mail", "22-30", "CHK-TC2", "CHK-TC3")}})
	if got.Links != 2 || len(got.Skipped) != 1 || got.Skipped[0].Case != "CHK-TC3" || got.Skipped[0].Why != "It is archived." {
		t.Fatalf("an archived case: %+v", got)
	}

	// New links for some cases: the old links of cases 1 and 2 go, the links
	// of the units come. Case 2 is in ran only, so it has no code now.
	got = a.saveMap(t, api.CodeMapSave{Replace: "cases", Files: []api.CodeMapFileIn{leadFile()},
		Units: []api.CodeUnitIn{unit(0, "h-mail", "22-30", "CHK-TC1"), unit(0, "h-new", "41-45")}, Ran: []string{"CHK-TC2"}})
	if got.Links != 1 {
		t.Fatalf("cases: %+v", got)
	}
	if cm := a.caseMap(t, 1); len(cm.Units) != 1 || cm.Units[0].Hash != "h-mail" {
		t.Fatalf("case 1 has only its new unit: %+v", cm.Units)
	}
	if m := a.codeMap(t); len(a.caseMap(t, 2).Units) != 0 || m.Totals.Units != 3 || m.Totals.CoveredUnits != 1 || m.GapCount != 2 {
		t.Fatalf("after new links for cases 1 and 2: %+v", m)
	}
	// New links on a file that changed are refused: the units are for the
	// stored hash.
	a.must(422, "POST", "/api/projects/CHK/code-map", api.CodeMapSave{Replace: "cases", Commit: commitB,
		Files: []api.CodeMapFileIn{{Path: "src/lead.php", SHA: blobSHA("other")}}, Units: []api.CodeUnitIn{unit(0, "h-save", "1", "CHK-TC1")}}, &e)
	if !strings.Contains(e.Error, "Send a check of the file first") {
		t.Fatalf("new links on a changed file: %s", e.Error)
	}

	// A new list without src/util.php: that file goes, src/lead.php keeps its units.
	a.saveMap(t, api.CodeMapSave{Replace: "list", Files: []api.CodeMapFileIn{leadFile()}})
	if m := a.codeMap(t); m.Totals.Files != 1 || m.Totals.Units != 3 || m.Work.NotMapped != 0 {
		t.Fatalf("a new list: %+v", m)
	}

	// A viewer reads the map but cannot change it.
	a.must(201, "POST", "/api/users", api.UserCreate{Name: "Priya", Email: "priya@example.test", Role: api.RoleViewer, Password: "viewer pass 1"}, nil)
	v := newClient(t, a.base)
	v.must(200, "POST", "/api/login", api.LoginRequest{Email: "priya@example.test", Password: "viewer pass 1"}, nil)
	v.must(200, "GET", "/api/projects/CHK/code-map", nil, nil)
	v.must(403, "POST", "/api/projects/CHK/code-map", api.CodeMapSave{}, nil)
	v.must(403, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{}, nil)
}

func TestCodeMapCheckAndSync(t *testing.T) {
	a, gh := mapApp(t)
	a.saveMap(t, api.CodeMapSave{Replace: "files", Files: []api.CodeMapFileIn{leadFile()},
		Units: []api.CodeUnitIn{unit(0, "h-save", "10-20", "CHK-TC1"), unit(0, "h-mail", "22-30", "CHK-TC2"),
			{File: 0, Hash: "h-export", Range: "32-40", Note: "Exports the leads."}}})

	// A project with a map and no test folders reads the list of files.
	if msgs := a.sync(t); gh.treeReads != 1 || slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "code map") }) {
		t.Fatalf("a sync with the same file: %d file lists, %v", gh.treeReads, msgs)
	}
	if w := a.mapWork(t); len(w.Check) != 0 {
		t.Fatalf("nothing to check: %+v", w)
	}
	if at := a.mapAttention(t); at != nil {
		t.Fatalf("no line in the overview with nothing to update: %+v", at)
	}

	// The file changes on GitHub: the sync marks it, and the units still count.
	newPHP := "<?php\n// a new line\nclass Lead {\n  function save() {}\n  function export() { return 1; }\n}\n"
	gh.mu.Lock()
	gh.files["src/lead.php"] = newPHP
	gh.mu.Unlock()
	msgs := a.sync(t)
	if !slices.Contains(msgs, "1 file of the code map changed on GitHub. Run the code map tool to check it.") {
		t.Fatalf("the sync message: %v", msgs)
	}
	w := a.mapWork(t)
	if len(w.Check) != 1 || w.Check[0].Path != "src/lead.php" || w.Check[0].Units != 3 {
		t.Fatalf("the file to check: %+v", w.Check)
	}
	if m := a.codeMap(t); m.Work.FilesToCheck != 1 || m.Totals.CoveredUnits != 2 || a.caseMap(t, 1).Units[0].FileState != "changed" {
		t.Fatalf("a changed file that is not checked yet still counts: %+v", m)
	}
	if at := a.mapAttention(t); at == nil || at.Count != 1 || at.Text != "1 file changed on GitHub. Run the map tool." || at.Link != "/help/code-map" {
		t.Fatalf("the line of the overview: %+v", at)
	}

	// The check: h-save moved down one line, h-export changed, h-mail is gone
	// from the file, h-import is new.
	var res api.CodeMapChecked
	a.must(200, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{Commit: commitB, Files: []api.CodeCheckFile{{
		Path: "src/lead.php", SHA: blobSHA(newPHP),
		Units: []api.CodeCheckUnit{{Hash: "h-save", Symbol: "Lead::save", Range: "11-21"}, {Hash: "h-export2", Range: "33-42"}, {Hash: "h-import", Range: "44-50"}},
	}}}, &res)
	f := res.Files[0]
	if !f.Mapped || f.Kept != 1 || len(f.New) != 2 || len(f.Changed) != 2 {
		t.Fatalf("the check: %+v", f)
	}
	if !slices.ContainsFunc(f.Changed, func(u api.CodeUnitView) bool {
		return u.Hash == "h-mail" && len(u.Cases) == 1 && u.Cases[0].Number == 2
	}) {
		t.Fatalf("a changed unit keeps its cases as a hint: %+v", f.Changed)
	}
	cm := a.caseMap(t, 1)
	if len(cm.Units) != 1 || cm.Units[0].Range != "11-21" || cm.Units[0].Symbol != "Lead::save" || cm.Units[0].Commit != commitB ||
		cm.Units[0].FileState != "current" || cm.Units[0].State != "current" {
		t.Fatalf("a unit with the same hash takes the new lines: %+v", cm.Units)
	}
	m := a.codeMap(t)
	if m.Work.FilesToCheck != 0 || m.Work.ChangedUnits != 2 || m.Totals.CoveredUnits != 2 {
		t.Fatalf("after the check: a changed unit still counts with its case: %+v", m)
	}
	if w := a.mapWork(t); len(w.Changed) != 1 || w.Changed[0].Units != 2 {
		t.Fatalf("the changed units to save: %+v", w.Changed)
	}
	if msgs := a.sync(t); slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "code map") }) {
		t.Fatalf("a checked file is current at the next sync: %v", msgs)
	}

	// A new version of case 1: its link waits for a look.
	var c api.Case
	a.must(200, "GET", "/api/projects/CHK/cases/1", nil, &c)
	c.Title = "Pay with a saved card, now with 3-D Secure"
	a.must(200, "PUT", "/api/projects/CHK/cases/1", api.CaseSave{BaseVersion: c.Version, CaseContent: c.CaseContent}, nil)
	if w := a.mapWork(t); len(w.CaseChanged) != 1 || w.CaseChanged[0].Hash != "h-save" || !w.CaseChanged[0].Cases[0].CaseChanged {
		t.Fatalf("the link of a changed case: %+v", w.CaseChanged)
	}
	if m := a.codeMap(t); m.Work.CaseChanged != 1 {
		t.Fatalf("the count of cases that changed after the map: %+v", m.Work)
	}
	if at := a.mapAttention(t); at == nil || at.Count != 3 || at.Text != "2 parts to check again · 1 case changed after the map. Run the map tool." {
		t.Fatalf("the line of the overview: %+v", at)
	}

	// The file moves: the sync says it is gone, and a check of the new path
	// moves each unit with its hash and cases.
	gh.mu.Lock()
	delete(gh.files, "src/lead.php")
	gh.files["src/leads/lead.php"] = newPHP
	gh.mu.Unlock()
	msgs = a.sync(t)
	if !slices.Contains(msgs, "1 file of the code map is not on the branch any more.") {
		t.Fatalf("a gone file: %v", msgs)
	}
	if m := a.codeMap(t); m.Totals.Units != 0 || m.Work.GoneFiles != 1 || len(a.mapWork(t).Gone) != 1 {
		t.Fatalf("the units of a gone file do not count: %+v", m)
	}
	a.must(200, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{Commit: commitB, Files: []api.CodeCheckFile{{
		Path: "src/leads/lead.php", SHA: blobSHA(newPHP), Units: []api.CodeCheckUnit{{Hash: "h-save", Range: "11-21"}},
	}}}, &res)
	if f := res.Files[0]; f.Moved != 1 || !f.Mapped {
		t.Fatalf("a moved file: %+v", f)
	}
	if cm := a.caseMap(t, 1); len(cm.Units) != 1 || cm.Units[0].Path != "src/leads/lead.php" {
		t.Fatalf("the unit of case 1 moved: %+v", cm.Units)
	}

	// A cut list of files changes no state.
	gh.mu.Lock()
	gh.truncated = true
	delete(gh.files, "src/leads/lead.php")
	gh.mu.Unlock()
	msgs = a.sync(t)
	if !slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "did not check the files of the code map") }) ||
		a.caseMap(t, 1).Units[0].FileState != "current" {
		t.Fatalf("a cut list: %v", msgs)
	}
}

// The fixes of the code review of 2026-12-11.
func TestCodeMapReviewFixes(t *testing.T) {
	a, gh := mapApp(t)
	util := api.CodeMapFileIn{Path: "src/util.php", SHA: blobSHA("<?php\n")}
	a.saveMap(t, api.CodeMapSave{Replace: "list", Files: []api.CodeMapFileIn{leadFile(), util}})
	// The parts of the file, not in the order of the code, and with hashes
	// that sort in another order.
	a.saveMap(t, api.CodeMapSave{Replace: "files", Files: []api.CodeMapFileIn{leadFile()},
		Units: []api.CodeUnitIn{unit(0, "h-a", "120-148", "CHK-TC1"), unit(0, "h-c", "7-20", "CHK-TC1"), unit(0, "h-b", "35-60", "CHK-TC1"),
			{File: 0, Hash: "h-lib", Range: "1-5", Decision: "library"}}})

	t.Run("the parts are in the order of the lines", func(t *testing.T) {
		ranges := []string{}
		for _, u := range a.caseMap(t, 1).Units {
			ranges = append(ranges, u.Range)
		}
		if !slices.Equal(ranges, []string{"7-20", "35-60", "120-148"}) {
			t.Fatalf("the order: %v", ranges)
		}
	})

	t.Run("a cases save cannot link a library part", func(t *testing.T) {
		var e api.Error
		a.must(422, "POST", "/api/projects/CHK/code-map", api.CodeMapSave{Replace: "cases", Commit: commitA,
			Files: []api.CodeMapFileIn{leadFile()}, Units: []api.CodeUnitIn{unit(0, "h-lib", "1-5", "CHK-TC2")}}, &e)
		if !strings.Contains(e.Error, `The unit "h-lib" of src/lead.php has the decision "library"`) || e.Field != "map" {
			t.Fatalf("the message: %+v", e)
		}
		if len(a.caseMap(t, 2).Units) != 0 {
			t.Fatal("a refused save added a link")
		}
	})

	t.Run("a refused save names the map, not the units", func(t *testing.T) {
		var e api.Error
		a.must(422, "POST", "/api/projects/CHK/code-map", api.CodeMapSave{Replace: "list", Commit: "abc", Files: []api.CodeMapFileIn{leadFile()}}, &e)
		if e.Field != "map" || !strings.Contains(e.Error, "commit") {
			t.Fatalf("the error: %+v", e)
		}
	})

	t.Run("a file with no parts needs no check", func(t *testing.T) {
		a.sync(t)
		gh.mu.Lock()
		gh.files["src/util.php"] = "<?php\n// new\n"
		gh.mu.Unlock()
		msgs := a.sync(t)
		if slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "code map") }) {
			t.Fatalf("a message for a file with no parts: %v", msgs)
		}
		if w := a.mapWork(t); len(w.Check) != 0 || len(w.NotMapped) != 1 || w.NotMapped[0].Path != "src/util.php" {
			t.Fatalf("the work: %+v", w)
		}
		if at := a.mapAttention(t); at != nil {
			t.Fatalf("a line in the overview for a file with no parts: %+v", at)
		}
		// It has the new hash: a cases save on it is not refused.
		a.saveMap(t, api.CodeMapSave{Replace: "files", Files: []api.CodeMapFileIn{{Path: "src/util.php", SHA: blobSHA("<?php\n// new\n")}}})

		gh.mu.Lock()
		delete(gh.files, "src/util.php")
		gh.mu.Unlock()
		msgs = a.sync(t)
		if slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "code map") }) {
			t.Fatalf("a message for a gone file with no parts: %v", msgs)
		}
		if m := a.codeMap(t); m.Work.GoneFiles != 0 || len(a.mapWork(t).Gone) != 0 || a.mapAttention(t) != nil {
			t.Fatalf("a gone file with no parts needs no work: %+v", m.Work)
		}
	})

	t.Run("a check during the sync stays", func(t *testing.T) {
		newPHP := leadPHP + "// changed\n"
		gh.mu.Lock()
		gh.files["src/lead.php"] = newPHP
		gh.mu.Unlock()
		restore := server.SetAfterCodeMapRead(func() error {
			a.must(200, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{Commit: commitB, Files: []api.CodeCheckFile{{
				Path: "src/lead.php", SHA: blobSHA(newPHP),
				Units: []api.CodeCheckUnit{{Hash: "h-c", Range: "7-20"}, {Hash: "h-b", Range: "35-60"}, {Hash: "h-a", Range: "120-148"}, {Hash: "h-lib", Range: "1-5"}},
			}}}, nil)
			return nil
		})
		msgs := a.sync(t)
		restore()
		if slices.ContainsFunc(msgs, func(m string) bool { return strings.Contains(m, "changed on GitHub") }) {
			t.Fatalf("the sync marked a checked file: %v", msgs)
		}
		if w := a.mapWork(t); len(w.Check) != 0 {
			t.Fatalf("a checked file to check again: %+v", w.Check)
		}
	})

	t.Run("a failed check of the map does not stop the sync of the test code", func(t *testing.T) {
		a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{"e2e"}}, nil)
		restore := server.SetAfterCodeMapRead(func() error { return errors.New("the database is busy") })
		msgs := a.sync(t)
		restore()
		if !slices.Contains(msgs, "testgem could not check the files of the code map. It tries again at the next sync.") {
			t.Fatalf("the messages: %v", msgs)
		}
		if _, code := a.caseState(t, 1); code.File != "e2e/pay.spec.ts" {
			t.Fatalf("the test code was not synced: %+v", code)
		}
		a.must(200, "PATCH", "/api/projects/CHK", api.ProjectUpdate{PlaywrightDirs: &[]string{}}, nil)
	})

	t.Run("a check moves a part only to one place", func(t *testing.T) {
		// x.php and y.php each have a part with the hash h-dup; x.php also has
		// h-x, and z.php has h-z.
		gh.mu.Lock()
		for _, f := range []string{"src/x.php", "src/y.php", "src/z.php"} {
			gh.files[f] = "<?php // " + f + "\n"
		}
		gh.mu.Unlock()
		file := func(path string) api.CodeMapFileIn {
			return api.CodeMapFileIn{Path: path, SHA: blobSHA("<?php // " + path + "\n")}
		}
		a.saveMap(t, api.CodeMapSave{Replace: "files", Files: []api.CodeMapFileIn{file("src/x.php"), file("src/y.php"), file("src/z.php")},
			Units: []api.CodeUnitIn{unit(0, "h-dup", "1-2", "CHK-TC2"), unit(0, "h-x", "3-4"), unit(1, "h-dup", "1-2", "CHK-TC3"), unit(2, "h-z", "1-2", "CHK-TC4")}})
		gh.mu.Lock()
		delete(gh.files, "src/x.php")
		delete(gh.files, "src/y.php")
		delete(gh.files, "src/z.php")
		gh.files["src/new.php"] = "<?php // new\n"
		gh.mu.Unlock()
		a.sync(t)

		// Two gone parts with one hash: neither moves, the part is new.
		var res api.CodeMapChecked
		a.must(200, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{Commit: commitB, Files: []api.CodeCheckFile{{
			Path: "src/new.php", SHA: blobSHA("<?php // new\n"), Units: []api.CodeCheckUnit{{Hash: "h-dup", Range: "3-4"}},
		}}}, &res)
		if f := res.Files[0]; f.Moved != 0 || len(f.New) != 1 {
			t.Fatalf("a hash of two gone parts: %+v", f)
		}
		if p2, p3 := a.caseMap(t, 2).Units, a.caseMap(t, 3).Units; len(p2) != 1 || p2[0].Path != "src/x.php" || len(p3) != 1 || p3[0].Path != "src/y.php" {
			t.Fatalf("the parts stay: %+v %+v", p2, p3)
		}

		// x.php comes back in the same check as other.php, which has h-x too:
		// x.php keeps its part, and other.php does not take it.
		a.must(200, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{Commit: commitB, Files: []api.CodeCheckFile{
			{Path: "src/x.php", SHA: blobSHA("<?php // src/x.php\n"), Units: []api.CodeCheckUnit{{Hash: "h-dup", Range: "1-2"}, {Hash: "h-x", Range: "3-4"}}},
			{Path: "src/other.php", SHA: blobSHA("<?php // other\n"), Units: []api.CodeCheckUnit{{Hash: "h-x", Range: "3-4"}}},
		}}, &res)
		if res.Files[0].Kept != 2 || res.Files[1].Moved != 0 || len(res.Files[1].New) != 1 {
			t.Fatalf("a file of the check keeps its parts: %+v", res.Files)
		}
		if !slices.ContainsFunc(a.codeMap(t).Gap, func(u api.CodeUnitView) bool { return u.Hash == "h-x" && u.Path == "src/x.php" }) {
			t.Fatalf("h-x stays in x.php: %+v", a.codeMap(t).Gap)
		}

		// z.php moves to new.php: the old path has no part left, so it needs no
		// work. y.php still has its part, so it is the only gone file.
		a.must(200, "POST", "/api/projects/CHK/code-map/check", api.CodeMapCheck{Commit: commitB, Files: []api.CodeCheckFile{{
			Path: "src/new.php", SHA: blobSHA("<?php // new\n"), Units: []api.CodeCheckUnit{{Hash: "h-z", Range: "1-2"}},
		}}}, &res)
		if res.Files[0].Moved != 1 {
			t.Fatalf("the move of h-z: %+v", res.Files[0])
		}
		if g := a.mapWork(t).Gone; len(g) != 1 || g[0].Path != "src/y.php" || a.codeMap(t).Work.GoneFiles != 1 {
			t.Fatalf("an empty gone file is still in the work: %+v", g)
		}
	})
}
