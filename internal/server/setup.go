package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// The setup checklist of a project, and the sample project.

// setupSteps says which steps of the checklist are done. Each step is a fact
// of the database: nobody ticks a step by hand.
func (s *Server) setupSteps(ctx context.Context, p api.Project) ([]api.SetupStep, error) {
	var hasCase, hasCI, hasTeam bool
	var repoURL, repoState string
	err := s.pool.QueryRow(ctx, `
		select exists (select 1 from test_cases where project_id = $1 and review_state = 'accepted' and archived_at is null),
		       exists (select 1 from runs where project_id = $1 and source = 'ci'),
		       (select repo_url from projects where id = $1),
		       (select repo_state from projects where id = $1),
		       (select count(*) > 1 from users where disabled_at is null)`, p.ID).Scan(&hasCase, &hasCI, &repoURL, &repoState, &hasTeam)
	if err != nil {
		return nil, err
	}
	// The repository step is done when testgem can read the repository. A
	// repository that testgem has not checked yet counts as done: the next
	// sync tells.
	access, err := s.repoAccess(ctx, repoURL, repoState)
	if err != nil {
		return nil, err
	}
	hasRepo := access != nil && (access.State == "ok" || access.State == "unknown")
	return []api.SetupStep{
		{ID: "project", Done: true},
		{ID: "ai_key", Done: s.aiOn(ctx)},
		{ID: "cases", Done: hasCase},
		{ID: "playwright", Done: hasCI},
		{ID: "repository", Done: hasRepo, Optional: true},
		{ID: "team", Done: hasTeam, Optional: true},
	}, nil
}

// sampleName is the name of the sample project. With its key, it says that a
// project is the sample, so a second request gives the same project.
const sampleName = "Sample project"

// sampleLock is the name of the database lock that lets one sample request work at a time.
const sampleLock = "testgem sample project"

// createSample makes a project with sample data: cases, a shared step, test
// data and runs with results. It makes each thing through the API of testgem,
// as the member who asks. So the sample follows each rule that a real project
// follows, and it needs no code of its own to stay correct.
func (s *Server) createSample(w http.ResponseWriter, r *http.Request) {
	handler := s.Handler()
	call := func(method, path string, body, out any) error {
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				return err
			}
		}
		// A new request with its own context: the context of this request holds
		// the route of this request, and the router must find a new route.
		req := httptest.NewRequest(method, "/api"+path, &buf)
		// The same sign-in as the request: the session cookie, or the API token.
		for _, h := range []string{"Cookie", "Authorization"} {
			if v := r.Header.Get(h); v != "" {
				req.Header.Set(h, v)
			}
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code >= 300 {
			var e struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &e)
			return fmt.Errorf("%s %s: status %d: %s", method, path, rec.Code, e.Error)
		}
		if out != nil {
			return json.Unmarshal(rec.Body.Bytes(), out)
		}
		return nil
	}

	// One sample request at a time: a second request that comes while the
	// first one works waits, and then gives the sample that the first made.
	unlock, err := s.pool.Lock(r.Context(), sampleLock)
	if err != nil {
		fail(w, r, err)
		return
	}
	defer unlock()

	// The key DEMO, or DEMO2 and so on when another project has it, also as an old key.
	key := ""
	for i := 1; i <= 9 && key == ""; i++ {
		k := "DEMO"
		if i > 1 {
			k = fmt.Sprintf("DEMO%d", i)
		}
		var name string
		err := s.pool.QueryRow(r.Context(), `
			select p.name from projects p where p.key = $1
			union all
			select p.name from project_key_aliases a join projects p on p.id = a.project_id where a.key = $1
			limit 1`, k).Scan(&name)
		switch {
		case errors.Is(err, pgx.ErrNoRows): // no project has this key
			key = k
		case err != nil:
			fail(w, r, err)
			return
		case name == sampleName:
			var p api.Project
			if err := call("GET", "/projects/"+k, nil, &p); err == nil {
				writeJSON(w, http.StatusOK, p) // the sample is there already
				return
			}
		}
	}
	if key == "" {
		writeError(w, http.StatusConflict, "The keys DEMO to DEMO9 are in use. Delete a project with one of these keys first.")
		return
	}

	var made api.Project
	err = func() error {
		base := "/projects/" + key
		if err := call("POST", "/projects", api.ProjectCreate{Name: sampleName, Key: key}, &made); err != nil {
			return err
		}
		var checkout, account api.Folder
		if err := call("POST", base+"/folders", api.FolderInput{Name: "Checkout", Kind: api.FolderCase}, &checkout); err != nil {
			return err
		}
		if err := call("POST", base+"/folders", api.FolderInput{Name: "Account", Kind: api.FolderCase}, &account); err != nil {
			return err
		}
		var signIn api.SharedStep
		if err := call("POST", base+"/shared-steps", api.SharedCreate{SharedContent: api.SharedContent{
			Title: "Sign in as a returning customer",
			Steps: []api.SharedLine{
				{Action: "Open the sign-in page.", Expected: "The sign-in form shows."},
				{Action: "Sign in as {email}.", Expected: "The home page shows the name of the customer."},
			},
			Params: []api.SharedParam{{Key: "email", Type: api.ParamText, Default: "returning@example.test"}},
		}}, &signIn); err != nil {
			return err
		}
		shared := api.Step{Kind: api.StepShared, SharedNumber: &signIn.Number}
		step := func(action, expected string) api.Step {
			return api.Step{Kind: api.StepInline, Action: action, Expected: expected}
		}
		cases := []api.CaseCreate{
			{FolderID: &checkout.ID, CaseContent: api.CaseContent{Title: "Pay with a saved card", Priority: "high", Tags: []string{"smoke", "payment"},
				Preconditions: []api.Precondition{
					{Text: "The customer has a saved {card} card.", Steps: []api.Step{shared, step("Open Account › Payment methods and add the test card {card}.", "The list shows the card.")}},
					{Text: "One item is in the cart.", Steps: []api.Step{}},
				},
				Steps: []api.Step{shared, step("Open the cart and select Checkout.", "The payment page shows the saved {card}."),
					step("Select Pay now.", "{outcome}.")},
				Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "outcome", Type: api.ParamText}},
				Rows: []api.DataRow{
					{Values: map[string]string{"card": "Visa", "outcome": "The order is confirmed"}},
					{Values: map[string]string{"card": "Mastercard", "outcome": "The order is confirmed"}},
					{Values: map[string]string{"card": "Expired Visa", "outcome": "The page says that the card is expired"}},
				}}},
			{FolderID: &checkout.ID, CaseContent: api.CaseContent{Title: "Pay with a new card", Priority: "high", Tags: []string{"smoke", "payment"},
				Steps: []api.Step{shared, step("Open the cart and select Checkout.", "The payment page shows."),
					step("Enter a new card and select Pay now.", "The order is confirmed.")}}},
			{FolderID: &checkout.ID, CaseContent: api.CaseContent{Title: "Apply a discount code", Priority: "medium", Tags: []string{"regression"},
				Steps: []api.Step{step("Add an item to the cart.", "The cart shows the item."),
					step("Enter the code SPRING10 and select Apply.", "The total is 10% lower.")}}},
			{FolderID: &checkout.ID, CaseContent: api.CaseContent{Title: "Refund an order", Priority: "medium", Tags: []string{"regression"},
				Steps: []api.Step{shared, step("Open the last order and select Refund.", "The order shows as refunded.")}}},
			{FolderID: &account.ID, CaseContent: api.CaseContent{Title: "Reset the password", Priority: "medium", Tags: []string{"regression"},
				Steps: []api.Step{step("Select \"Forgot password\" on the sign-in page.", "The page asks for an email address."),
					step("Enter the email address and send the form.", "The page says that an email is on its way.")}}},
			{FolderID: &account.ID, CaseContent: api.CaseContent{Title: "Change the delivery address", Priority: "low", Tags: []string{"regression"},
				Steps: []api.Step{shared, step("Open the account page and change the address.", "The new address shows on the account page.")}}},
		}
		for _, c := range cases {
			if err := call("POST", base+"/cases", c, nil); err != nil {
				return err
			}
		}

		// Two closed runs and one open run, so that the overview has a trend.
		// The runs use the run types of a new project: "Full" (all cases) and
		// "Smoke" (the cases with the tag smoke).
		var types []api.RunType
		if err := call("GET", base+"/run-types", nil, &types); err != nil {
			return err
		}
		typeID := func(name string) *int64 {
			for _, t := range types {
				if t.Name == name {
					return &t.ID
				}
			}
			return nil
		}
		run := func(name, runType string, statuses map[int]string, note string, close bool) error {
			id := typeID(runType)
			if id == nil {
				return fmt.Errorf("a new project has no run type %q", runType)
			}
			var x api.Run
			if err := call("POST", base+"/runs", api.RunCreate{Name: name, Environment: "staging", RunTypeID: id}, &x); err != nil {
				return err
			}
			for _, item := range x.Items {
				status, ok := statuses[item.CaseNumber]
				if !ok {
					status = "passed"
				}
				if status == "" {
					continue // this case has no result yet
				}
				for i, res := range item.Results {
					st, actual := status, ""
					if status == "failed" && i < len(item.Results)-1 {
						st = "passed" // only the last data row fails
					}
					if st == "failed" {
						actual = note
					}
					path := fmt.Sprintf("%s/runs/%d/results/%d", base, x.Number, res.ID)
					if err := call("PUT", path, api.ResultUpdate{Status: st, Actual: new(actual)}, nil); err != nil {
						return err
					}
					if st == "failed" {
						if err := call("PUT", path+"/label", api.LabelRequest{Label: "product_bug"}, nil); err != nil {
							return err
						}
					}
				}
			}
			if close {
				return call("POST", fmt.Sprintf("%s/runs/%d/close", base, x.Number), nil, nil)
			}
			return nil
		}
		if err := run("Full · week 1", "Full", map[int]string{1: "failed", 6: "skipped"}, "The page shows \"Payment failed\" for the expired card, with no reason.", true); err != nil {
			return err
		}
		if err := run("Full · week 2", "Full", nil, "", true); err != nil {
			return err
		}
		return run("Smoke · today", "Smoke", map[int]string{2: ""}, "", false)
	}()
	if err != nil {
		// A sample that is half made is of no use: take it away again. Only the
		// project that this request made, with all that it holds.
		if made.ID != 0 {
			var files []string
			delErr := s.inTx(context.WithoutCancel(r.Context()), func(tx pgx.Tx) error {
				var err error
				files, err = purgeProject(context.WithoutCancel(r.Context()), tx, made.ID)
				return err
			})
			if delErr != nil {
				err = errors.Join(err, delErr)
			}
			s.removeFiles(files)
		}
		fail(w, r, err)
		return
	}
	var p api.Project
	if err := call("GET", "/projects/"+key, nil, &p); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}
