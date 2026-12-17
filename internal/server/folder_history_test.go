package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// The history of a folder has each change of its name, its description and its preconditions, and
// an old name or description can come back. The text from before the first change is kept too.
func TestFolderHistory(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Other", Key: "OTH"}, nil)
	text := func(s string) *string { return &s }
	first := "Line one.\nLine two.\nLine three."

	for _, kind := range []api.FolderKind{api.FolderCase, api.FolderShared} {
		var f, other api.Folder
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: kind, Description: &first}, &f)
		a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Cart", Kind: kind}, &other)
		path := fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID)
		history := func(want ...string) []api.FolderHistoryItem {
			t.Helper()
			var items []api.FolderHistoryItem
			a.must(200, "GET", path+"/changes", nil, &items)
			var got []string
			for _, x := range items {
				got = append(got, x.Summary)
				if x.Author == nil || x.Author.Name == "" {
					t.Errorf("%s: the change %q has no author", kind, x.Summary)
				}
			}
			if strings.Join(got, "|") != strings.Join(want, "|") {
				t.Fatalf("%s: the history is %q, want %q", kind, got, want)
			}
			return items
		}
		folder := func() api.Folder {
			t.Helper()
			var x api.Folder
			a.must(200, "GET", path, nil, &x)
			return x
		}
		// A new folder has no change, and a save with the same text is no change.
		history()
		a.must(204, "PATCH", path, api.FolderUpdate{Name: text("Payment"), Description: text(first + " ")}, nil)
		history()

		// One save of both fields is one change for each field.
		a.must(204, "PATCH", path, api.FolderUpdate{Name: text("Pay"), Description: text("Line one.\nLine 2.\nLine three.\nLine four.")}, nil)
		a.must(204, "PATCH", path, api.FolderUpdate{Description: text("")}, nil)
		items := history("Removed the description", "Changed the description: 2 lines added, 1 line removed", "Changed the name")
		if c := items[2].Changes; len(c) != 1 || c[0].Old != "Payment" || c[0].New != "Pay" {
			t.Errorf("%s: the change of the name: %+v", kind, c)
		}
		var lines api.FolderTextChange
		a.must(200, "GET", fmt.Sprintf("%s/changes/%d", path, items[1].ID), nil, &lines)
		got := ""
		for _, l := range lines.Lines {
			got += l.Op + ":" + l.Text + "|"
		}
		if want := "same:Line one.|removed:Line two.|added:Line 2.|same:Line three.|added:Line four.|"; got != want {
			t.Errorf("%s: the lines %q, want %q", kind, got, want)
		}

		// The restore puts back the text from before the change, as a new change. The other field stays.
		for i, x := range items {
			if !x.CanRestore {
				t.Errorf("%s: the change %d cannot be restored", kind, i)
			}
		}
		a.must(204, "POST", fmt.Sprintf("%s/changes/%d/restore", path, items[1].ID), nil, nil)
		if x := folder(); x.Description != first || x.Name != "Pay" {
			t.Fatalf("%s: after the restore: %+v", kind, x)
		}
		after := history("Restored an old description", "Removed the description", "Changed the description: 2 lines added, 1 line removed", "Changed the name")
		if after[2].CanRestore || !after[0].CanRestore {
			t.Errorf("%s: the old text of the change is the text of now (%v), and the restore can be undone (%v)", kind, after[2].CanRestore, after[0].CanRestore)
		}
		// A second click changes nothing.
		a.must(204, "POST", fmt.Sprintf("%s/changes/%d/restore", path, items[1].ID), nil, nil)
		history("Restored an old description", "Removed the description", "Changed the description: 2 lines added, 1 line removed", "Changed the name")
		a.must(204, "POST", fmt.Sprintf("%s/changes/%d/restore", path, items[2].ID), nil, nil)
		if x := folder(); x.Name != "Payment" || x.Description != first {
			t.Fatalf("%s: after the restore of the name: %+v", kind, x)
		}

		// A change belongs to its folder and its project.
		for _, p := range []string{fmt.Sprintf("/api/projects/CHK/folders/%d", other.ID), fmt.Sprintf("/api/projects/OTH/folders/%d", f.ID)} {
			a.must(404, "GET", fmt.Sprintf("%s/changes/%d", p, items[1].ID), nil, nil)
			a.must(404, "POST", fmt.Sprintf("%s/changes/%d/restore", p, items[1].ID), nil, nil)
		}
		a.must(404, "GET", fmt.Sprintf("/api/projects/OTH/folders/%d/changes", f.ID), nil, nil)
		if x := folder(); x.Description != first {
			t.Fatalf("%s: a restore over another folder changed the text: %q", kind, x.Description)
		}
		// The history goes with the folder.
		a.must(204, "DELETE", path, nil, nil)
		a.must(404, "GET", path+"/changes", nil, nil)
	}
}

// The preconditions are in the same history, with no restore. A viewer reads the history, and cannot restore.
func TestFolderHistoryPreconditionsAndRoles(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase}, &f)
	path := fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID)
	rev := 0
	a.must(204, "PATCH", path, api.FolderUpdate{Preconditions: &[]api.Precondition{{Text: "The card is saved."}}, PreconditionsRev: &rev}, nil)
	desc := "Card payments."
	a.must(204, "PATCH", path, api.FolderUpdate{Description: &desc}, nil)

	viewer, _ := a.member(t, "Vic", api.RoleViewer)
	var items []api.FolderHistoryItem
	viewer.must(200, "GET", path+"/changes", nil, &items)
	if len(items) != 2 || items[0].Summary != "Added the description" || items[1].Summary != "Changed the preconditions: added 1" ||
		items[1].Kind != "preconditions" || items[1].ID != 0 || items[1].CanRestore || len(items[1].Changes) != 1 || items[1].Changes[0].New != "The card is saved." {
		t.Fatalf("the history: %+v", items)
	}
	viewer.must(403, "POST", fmt.Sprintf("%s/changes/%d/restore", path, items[0].ID), nil, nil)
	var now api.Folder
	a.must(200, "GET", path, nil, &now)
	if now.Description != desc {
		t.Errorf("a viewer restored the description: %q", now.Description)
	}
	a.must(204, "POST", fmt.Sprintf("%s/changes/%d/restore", path, items[0].ID), nil, nil)
	a.must(200, "GET", path, nil, &now)
	if now.Description != "" || len(now.Preconditions) != 1 {
		t.Errorf("after the restore of the empty description: %+v", now)
	}
}

// A script can save Windows line ends, and a browser sends the same text with plain ones. The
// history shows only the lines that really changed.
func TestFolderHistoryIgnoresWindowsLineEnds(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Checkout Web", Key: "CHK"}, nil)
	windows, plain, fixed := "Line one.\r\nLine two.\r\nLine three.", "Line one.\nLine two.\nLine three.", "Line one.\nLine 2.\nLine three."
	var f api.Folder
	a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: "Payment", Kind: api.FolderCase, Description: &windows}, &f)
	path := fmt.Sprintf("/api/projects/CHK/folders/%d", f.ID)
	save := func(text string) []api.FolderHistoryItem {
		t.Helper()
		a.must(204, "PATCH", path, api.FolderUpdate{Description: &text}, nil)
		var items []api.FolderHistoryItem
		a.must(200, "GET", path+"/changes", nil, &items)
		return items
	}
	if items := save(plain); len(items) != 0 {
		t.Fatalf("other line ends alone are no change: %+v", items)
	}
	items := save(fixed)
	if len(items) != 1 || items[0].Summary != "Changed the description: 1 line added, 1 line removed" {
		t.Fatalf("the history after one changed line: %+v", items)
	}
	var lines api.FolderTextChange
	a.must(200, "GET", fmt.Sprintf("%s/changes/%d", path, items[0].ID), nil, &lines)
	got := ""
	for _, l := range lines.Lines {
		got += l.Op + ":" + l.Text + "|"
	}
	if want := "same:Line one.|removed:Line two.|added:Line 2.|same:Line three.|"; got != want {
		t.Errorf("the lines %q, want %q", got, want)
	}
	// The old text is back, with plain line ends: there is nothing to restore from that change.
	items = save(plain)
	if len(items) != 2 || items[1].CanRestore || !items[0].CanRestore {
		t.Errorf("the restore after the old text came back: %+v", items)
	}
}
