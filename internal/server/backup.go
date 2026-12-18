package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// The backup of a project: one JSON file with its cases, shared steps, data
// sets, run types, runs and results. An admin downloads it, for example
// before the delete of the project.
//
// The values of secret parameters are not in the file: each shows as the
// mask. A file on a disk is read by more people than the app is. The files of
// results (screenshots) are not in it either: it has their names and sizes.

type backupFolder struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Kind     string `json:"kind"` // case | shared
	Name     string `json:"name"`
	Desc     string `json:"description"`
	// Preconditions of a folder of cases. A shared step in the setup steps
	// is its number only: its content is in shared_steps.
	Preconditions []api.Precondition `json:"preconditions"`
	// Tags of a folder of cases.
	Tags []string `json:"tags"`
}

type backupVersion struct {
	Version   int             `json:"version"`
	CreatedAt time.Time       `json:"created_at"`
	Author    string          `json:"author"` // a name, "AI", or empty
	Summary   string          `json:"summary"`
	Content   api.CaseContent `json:"content"`
}

type backupCase struct {
	Number      int             `json:"number"`
	FolderID    *int64          `json:"folder_id"`
	Automation  string          `json:"automation"`
	ReviewState string          `json:"review_state"`
	SyncState   string          `json:"sync_state"`
	CodeFile    string          `json:"code_file"`
	Archived    bool            `json:"archived"`
	Versions    []backupVersion `json:"versions"`
}

type backupSharedVersion struct {
	Version   int               `json:"version"`
	CreatedAt time.Time         `json:"created_at"`
	Summary   string            `json:"summary"`
	Content   api.SharedContent `json:"content"`
}

type backupShared struct {
	Number   int                   `json:"number"`
	FolderID *int64                `json:"folder_id"`
	Archived bool                  `json:"archived"`
	Versions []backupSharedVersion `json:"versions"`
}

type backupResult struct {
	RowPosition  int               `json:"row_position"`
	RowNumber    int               `json:"row_number"`
	RowValues    map[string]string `json:"row_values"`
	Status       string            `json:"status"`
	Actual       string            `json:"actual"`
	FailureLabel string            `json:"failure_label"`
	Source       string            `json:"source"`
	ExecutedAt   *time.Time        `json:"executed_at"`
	IssueURL     string            `json:"issue_url"`
	Files        []backupFile      `json:"files"`
}

type backupFile struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Step        *int   `json:"step,omitempty"` // a screenshot of one step
}

type backupItem struct {
	CaseNumber  int            `json:"case_number"`
	CaseVersion int            `json:"case_version"`
	Title       string         `json:"title"`
	Priority    string         `json:"priority"`
	Steps       []api.RunStep  `json:"steps"`
	Results     []backupResult `json:"results"`
}

type backupRun struct {
	Number      int          `json:"number"`
	Name        string       `json:"name"`
	TypeName    string       `json:"type_name"`
	Status      string       `json:"status"`
	RuleMet     *bool        `json:"rule_met"`
	PassRule    string       `json:"pass_rule"`
	Environment string       `json:"environment"`
	Build       string       `json:"build"`
	Source      string       `json:"source"`
	DataSetName string       `json:"data_set_name"`
	AISummary   string       `json:"ai_summary"`
	CreatedAt   time.Time    `json:"created_at"`
	ClosedAt    *time.Time   `json:"closed_at"`
	Items       []backupItem `json:"items"`
}

type backupFile1 struct {
	Format     string         `json:"format"` // testgem-backup-1
	ExportedAt time.Time      `json:"exported_at"`
	Note       string         `json:"note"`
	Project    api.Project    `json:"project"`
	Folders    []backupFolder `json:"folders"`
	Cases      []backupCase   `json:"cases"`
	Shared     []backupShared `json:"shared_steps"`
	DataSets   []api.DataSet  `json:"data_sets"`
	// Definitions of the project and of the folders. The ones of a case are in its versions.
	Definitions []api.DefinitionEntry `json:"definitions"`
	RunTypes    []api.RunType         `json:"run_types"`
	Runs        []backupRun           `json:"runs"`
}

// maskRunValues hides the row values of the secret parameters of a run item.
func maskRunValues(content runContent, values map[string]string) {
	for _, p := range content.Params {
		if p.Type == api.ParamSecret && values[p.Key] != "" {
			values[p.Key] = secretMask
		}
	}
}

func (s *Server) backupProject(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := backupFile1{Format: "testgem-backup-1", ExportedAt: time.Now().UTC(), Project: p,
		Note:  "The values of secret parameters show as " + secretMask + ". The files of results and the screenshots of steps are not in this backup, only their names.",
		Cases: []backupCase{}, Shared: []backupShared{}, Runs: []backupRun{}}
	out.Project.Card = nil
	// One snapshot of the database for the whole file.
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id, parent_id, kind, name, description, tags from folders where project_id = $1 order by kind, position, id`, p.ID)
		if err != nil {
			return err
		}
		if out.Folders, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (backupFolder, error) {
			var f backupFolder
			err := row.Scan(&f.ID, &f.ParentID, &f.Kind, &f.Name, &f.Desc, &f.Tags)
			if f.Tags == nil {
				f.Tags = []string{}
			}
			return f, err
		}); err != nil {
			return err
		}
		for i := range out.Folders {
			if out.Folders[i].Preconditions, err = loadPreconds(ctx, tx, folderPreconds, out.Folders[i].ID); err != nil {
				return err
			}
		}

		// Cases, with each version.
		rows, err = tx.Query(ctx, `
			select c.id, c.number, c.folder_id, c.automation, c.review_state, c.sync_state, c.code_file, c.archived_at is not null
			from test_cases c where c.project_id = $1 order by c.number`, p.ID)
		if err != nil {
			return err
		}
		caseIDs := []int64{}
		at := map[int64]int{}
		out.Cases, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (backupCase, error) {
			c := backupCase{Versions: []backupVersion{}}
			var id int64
			err := row.Scan(&id, &c.Number, &c.FolderID, &c.Automation, &c.ReviewState, &c.SyncState, &c.CodeFile, &c.Archived)
			at[id] = len(caseIDs)
			caseIDs = append(caseIDs, id)
			return c, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			select v.id, v.case_id, v.version, v.created_at, case when v.author_kind = 'ai' then 'AI' else coalesce(u.name, '') end, v.summary
			from case_versions v left join users u on u.id = v.author_id where v.case_id = any($1) order by v.case_id, v.version`, caseIDs)
		if err != nil {
			return err
		}
		type ver struct {
			id, caseID int64
			v          backupVersion
		}
		vers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ver, error) {
			var x ver
			return x, row.Scan(&x.id, &x.caseID, &x.v.Version, &x.v.CreatedAt, &x.v.Author, &x.v.Summary)
		})
		if err != nil {
			return err
		}
		for _, x := range vers {
			if x.v.Content, err = loadContent(ctx, tx, x.id); err != nil {
				return err
			}
			maskSecrets(&x.v.Content)
			c := &out.Cases[at[x.caseID]]
			c.Versions = append(c.Versions, x.v)
		}

		// Shared steps, with each version.
		rows, err = tx.Query(ctx, `
			select x.number, x.folder_id, x.archived_at is not null
			from shared_steps x where x.project_id = $1 order by x.number`, p.ID)
		if err != nil {
			return err
		}
		if out.Shared, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (backupShared, error) {
			x := backupShared{Versions: []backupSharedVersion{}}
			return x, row.Scan(&x.Number, &x.FolderID, &x.Archived)
		}); err != nil {
			return err
		}
		sharedAt := map[int]int{}
		for i, x := range out.Shared {
			sharedAt[x.Number] = i
		}
		rows, err = tx.Query(ctx, `
			select x.number, v.version, v.created_at, v.summary, v.title, v.owner_id, v.steps, v.params
			from shared_step_versions v join shared_steps x on x.id = v.shared_step_id
			where x.project_id = $1 order by x.number, v.version`, p.ID)
		if err != nil {
			return err
		}
		var number int
		var v backupSharedVersion
		if _, err := pgx.ForEachRow(rows, []any{&number, &v.Version, &v.CreatedAt, &v.Summary,
			&v.Content.Title, &v.Content.OwnerID, &v.Content.Steps, &v.Content.Params}, func() error {
			x := &out.Shared[sharedAt[number]]
			x.Versions = append(x.Versions, v)
			v = backupSharedVersion{}
			return nil
		}); err != nil {
			return err
		}
		for _, x := range out.Shared {
			for _, v := range x.Versions {
				maskSharedParams(v.Content.Params)
			}
		}

		// Data sets and run types.
		rows, err = tx.Query(ctx, `select id, name, params, rows, 0, updated_at from data_sets where project_id = $1 order by lower(name)`, p.ID)
		if err != nil {
			return err
		}
		if out.DataSets, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.DataSet]); err != nil {
			return err
		}
		if out.Definitions, err = queryDefs(ctx, tx, `d.project_id = $1 and d.case_id is null`, p.ID); err != nil {
			return err
		}
		for i := range out.DataSets {
			maskDataSet(&out.DataSets[i])
		}
		rows, err = tx.Query(ctx, `
			select id, name, scope_kind, scope_tags, scope_folder_ids, pass_rule, pass_share, fail_on_high, started_by, branch, always_tags, 0, 0
			from run_types where project_id = $1 and deleted_at is null order by position, id`, p.ID)
		if err != nil {
			return err
		}
		if out.RunTypes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[api.RunType]); err != nil {
			return err
		}

		// Runs, items and results.
		rows, err = tx.Query(ctx, `
			select id, number, name, type_name, status, rule_met, pass_rule, environment, build, source, data_set_name, ai_summary, created_at, closed_at
			from runs where project_id = $1 order by number`, p.ID)
		if err != nil {
			return err
		}
		runAt := map[int64]int{}
		out.Runs, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (backupRun, error) {
			x := backupRun{Items: []backupItem{}}
			var id int64
			err := row.Scan(&id, &x.Number, &x.Name, &x.TypeName, &x.Status, &x.RuleMet, &x.PassRule, &x.Environment, &x.Build, &x.Source, &x.DataSetName, &x.AISummary, &x.CreatedAt, &x.ClosedAt)
			runAt[id] = len(runAt)
			return x, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			select i.id, i.run_id, c.number, v.version, i.title, i.priority, i.content
			from run_items i join runs x on x.id = i.run_id join test_cases c on c.id = i.case_id join case_versions v on v.id = i.case_version_id
			where x.project_id = $1 order by i.run_id, i.position`, p.ID)
		if err != nil {
			return err
		}
		type itemAt struct{ run, item int }
		items := map[int64]itemAt{}
		contents := map[int64]runContent{}
		var itemID, runID int64
		var it backupItem
		var content runContent
		if _, err := pgx.ForEachRow(rows, []any{&itemID, &runID, &it.CaseNumber, &it.CaseVersion, &it.Title, &it.Priority, &content}, func() error {
			run := &out.Runs[runAt[runID]]
			it.Steps, it.Results = content.Steps, []backupResult{}
			items[itemID] = itemAt{runAt[runID], len(run.Items)}
			contents[itemID] = content
			run.Items = append(run.Items, it)
			content = runContent{}
			return nil
		}); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			select rr.run_item_id, rr.row_position, rr.row_number, rr.row_values, rr.status, rr.actual, coalesce(rr.failure_label, ''), rr.source, rr.executed_at, rr.issue_url,
			       coalesce((select jsonb_agg(jsonb_build_object('name', a.name, 'content_type', a.content_type, 'size', a.size, 'step', a.step) order by a.created_at)
			                 from run_attachments a where a.result_id = rr.id), '[]')
			from run_results rr join run_items i on i.id = rr.run_item_id join runs x on x.id = i.run_id
			where x.project_id = $1 order by rr.run_item_id, rr.row_position`, p.ID)
		if err != nil {
			return err
		}
		var res backupResult
		_, err = pgx.ForEachRow(rows, []any{&itemID, &res.RowPosition, &res.RowNumber, &res.RowValues, &res.Status, &res.Actual, &res.FailureLabel, &res.Source, &res.ExecutedAt, &res.IssueURL, &res.Files}, func() error {
			maskRunValues(contents[itemID], res.RowValues)
			where := items[itemID]
			item := &out.Runs[where.run].Items[where.item]
			item.Results = append(item.Results, res)
			res = backupResult{}
			return nil
		})
		return err
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	logActivity(ctx, s.pool, &p.ID, &currentUser(r).ID, "Downloaded a backup of the project")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="testgem-%s-backup.json"`, p.Key))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}
