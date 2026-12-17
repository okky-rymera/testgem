package server_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/testgem/testgem/internal/api"
)

// The folders of cases and of shared steps come by name at each level of the
// tree, with no letter case and with numbers as numbers, each folder followed
// by the folders inside it. The order is the same on both databases, and a
// rename moves a folder to its new place. The case list of a run follows it.
func TestFoldersSortByName(t *testing.T) {
	a := newFullApp(t, "")
	a.setup()
	a.must(201, "POST", "/api/projects", api.ProjectCreate{Name: "Wholesale", Key: "CHK"}, nil)

	names := func(kind api.FolderKind) []string {
		var list []api.Folder
		a.must(200, "GET", "/api/projects/CHK/folders?kind="+string(kind), nil, &list)
		var out []string
		for _, f := range list {
			out = append(out, f.Name)
		}
		return out
	}
	want := []string{
		"Coupons", "import & Export", "Integration", "Step 2", "Step 10", "wholesale API",
		"Hide retail price", "per-product fixed", "Wholesale price column", "Wholesale price text",
	}
	ids := map[string]int64{}
	for _, kind := range []api.FolderKind{api.FolderCase, api.FolderShared} {
		add := func(name string, parent *int64) int64 {
			var f api.Folder
			a.must(201, "POST", "/api/projects/CHK/folders", api.FolderInput{Name: name, ParentID: parent, Kind: kind}, &f)
			if kind == api.FolderCase {
				ids[name] = f.ID
			}
			return f.ID
		}
		top := add("wholesale API", nil)
		for _, n := range []string{"Integration", "import & Export", "Coupons", "Step 10", "Step 2"} {
			add(n, nil)
		}
		for _, n := range []string{"Wholesale price text", "per-product fixed", "Hide retail price", "Wholesale price column"} {
			add(n, &top)
		}
		if got := names(kind); !reflect.DeepEqual(got, want) {
			t.Errorf("the %s folders: got %q, want %q", kind, got, want)
		}
	}

	name := "zz Coupons"
	a.must(204, "PATCH", fmt.Sprintf("/api/projects/CHK/folders/%d", ids["Coupons"]), api.FolderUpdate{Name: &name}, nil)
	got := names(api.FolderCase)
	if got[len(got)-1] != "zz Coupons" || got[0] != "import & Export" {
		t.Errorf("after a rename to %q: %q", name, got)
	}

	// A run lists its folders in the same order.
	step := []api.Step{{Kind: api.StepInline, Action: "Buy.", Expected: "Bought."}}
	for _, f := range []string{"Step 10", "wholesale API", "Integration", "Step 2"} {
		id := ids[f]
		a.must(201, "POST", "/api/projects/CHK/cases",
			api.CaseCreate{CaseContent: api.CaseContent{Title: "In " + f, Steps: step}, FolderID: &id}, nil)
	}
	a.must(201, "POST", "/api/projects/CHK/runs", api.RunCreate{Name: "All"}, nil)
	var l api.RunList
	a.must(200, "GET", "/api/projects/CHK/runs/1/items", nil, &l)
	if _, folders := listTitles(l); !reflect.DeepEqual(folders, []string{"Integration", "Step 2", "Step 10", "wholesale API"}) {
		t.Errorf("the folders of the run: %q", folders)
	}
}
