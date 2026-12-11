package server

// The read routes of the map of test cases to code: the totals and the case
// gap (on the overview), the tab of a case, and the work of the tools.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// mapUnit is a unit with its file, as the read routes use it.
type mapUnit struct {
	storedUnit
	path, fileState string
	// covered: a link to an accepted case that is not archived.
	covered bool
}

// counts says if the unit counts in the totals: not a decision, and not in a
// file that is gone.
func (u mapUnit) counts() bool { return u.decision == "" && u.fileState != "gone" }

func (u mapUnit) view(repoURL string) api.CodeUnitView {
	return u.storedUnit.view(u.path, u.fileState, repoURL)
}

// mapUnits reads the units of a project. With caseID set, only the units
// that link that case.
func mapUnits(ctx context.Context, q querier, projectID int64, caseID int64) ([]mapUnit, error) {
	sql := `
		select f.path, f.state, u.id, u.file_id, u.hash, u.symbol, u.lines, u.line_count, u.commit_sha, u.state, u.decision, u.note,
		       exists(select 1 from code_unit_cases l join test_cases c on c.id = l.case_id
		              where l.unit_id = u.id and c.review_state = 'accepted' and c.archived_at is null)
		from code_units u join code_map_files f on f.id = u.file_id
		where f.project_id = $1`
	args := []any{projectID}
	if caseID != 0 {
		sql += ` and exists(select 1 from code_unit_cases l where l.unit_id = u.id and l.case_id = $2)`
		args = append(args, caseID)
	}
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	units, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapUnit, error) {
		var u mapUnit
		err := row.Scan(&u.path, &u.fileState, &u.id, &u.fileID, &u.hash, &u.symbol, &u.lines, &u.count, &u.commit,
			&u.state, &u.decision, &u.note, &u.covered)
		return u, err
	})
	sortUnits(units)
	return units, err
}

// sortUnits puts units in the order of the code: by file, then by the first
// line. The database would sort the range as text ("120-148" before "7-20").
func sortUnits(units []mapUnit) {
	slices.SortStableFunc(units, func(a, b mapUnit) int {
		return cmp.Or(strings.Compare(a.path, b.path), cmp.Compare(firstLine(a.lines), firstLine(b.lines)), strings.Compare(a.lines, b.lines))
	})
}

// firstLine is the first line of a range such as "120-148" or "3-5,9".
func firstLine(r string) int {
	end := strings.IndexFunc(r, func(c rune) bool { return c < '0' || c > '9' })
	if end < 0 {
		end = len(r)
	}
	n, _ := strconv.Atoi(r[:end])
	return n
}

func (s *Server) getCodeMap(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := api.CodeMap{Gap: []api.CodeUnitView{}, NotMapped: []api.CodeMapPath{}, CasesWithNoCode: []api.CodeUnitCase{}}
	err := func() error {
		var err error
		if out.HasMap, err = hasCodeMap(ctx, s.pool, p.ID); err != nil || !out.HasMap {
			return err
		}
		if out.LastSave, err = lastSave(ctx, s.pool, p.ID); err != nil {
			return err
		}
		units, err := mapUnits(ctx, s.pool, p.ID, 0)
		if err != nil {
			return err
		}
		t := &out.Totals
		gap := []mapUnit{}
		for _, u := range units {
			if !u.counts() {
				continue
			}
			// A unit that changed still counts with its cases: the tool checks
			// it again (Work.ChangedUnits).
			t.Units++
			t.Lines += u.count
			if u.covered {
				t.CoveredUnits++
				t.CoveredLines += u.count
			} else {
				gap = append(gap, u)
			}
		}
		slices.SortStableFunc(gap, func(a, b mapUnit) int {
			if a.count != b.count {
				return b.count - a.count
			}
			return strings.Compare(a.path, b.path)
		})
		out.GapCount = len(gap)
		for _, u := range gap[:min(len(gap), codeGapMax)] {
			out.Gap = append(out.Gap, u.view(p.RepoURL))
		}
		if err := s.scrubUnitViews(ctx, r, p.ID, func(f func(*api.CodeUnitView)) {
			for i := range out.Gap {
				f(&out.Gap[i])
			}
		}); err != nil {
			return err
		}

		if err := s.pool.QueryRow(ctx, `select count(*) from code_map_files where project_id = $1 and state <> 'gone'`, p.ID).Scan(&out.Totals.Files); err != nil {
			return err
		}
		if out.Work, err = codeMapWorkCounts(ctx, s.pool, p.ID); err != nil {
			return err
		}
		if out.NotMapped, _, err = notMappedFiles(ctx, s.pool, p.ID); err != nil {
			return err
		}
		// The accepted cases with no unit in a file that is not gone.
		rows, err := s.pool.Query(ctx, `
			select c.number, v.title from test_cases c join case_versions v on v.id = c.current_version_id
			where c.project_id = $1 and c.review_state = 'accepted' and c.archived_at is null
			  and not exists(select 1 from code_unit_cases l join code_units u on u.id = l.unit_id
			                 join code_map_files f on f.id = u.file_id where l.case_id = c.id and f.state <> 'gone')
			order by c.number`, p.ID)
		if err != nil {
			return err
		}
		all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.CodeUnitCase, error) {
			var c api.CodeUnitCase
			err := row.Scan(&c.Number, &c.Title)
			return c, err
		})
		if err != nil {
			return err
		}
		out.CasesWithNoCodeCount = len(all)
		out.CasesWithNoCode = all[:min(len(all), codeGapMax)]
		if hideSecrets(ctx, currentUser(r).Role) {
			secrets, err := s.secretValues(ctx, p.ID)
			if err != nil {
				return err
			}
			for i := range out.CasesWithNoCode {
				out.CasesWithNoCode[i].Title = scrub(out.CasesWithNoCode[i].Title, secrets)
			}
		}
		return nil
	}()
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// codeMapWorkCounts counts what waits for the map tool. The overview shows
// it as one line of "Needs attention".
func codeMapWorkCounts(ctx context.Context, q querier, projectID int64) (api.CodeMapWorkCounts, error) {
	var w api.CodeMapWorkCounts
	err := q.QueryRow(ctx, `
		select
		  (select count(*) from code_map_files where project_id = $1 and state = 'changed'),
		  (select count(*) from code_units u join code_map_files f on f.id = u.file_id
		     where f.project_id = $1 and f.state <> 'gone' and u.state = 'changed'),
		  (select count(distinct l.case_id) from code_unit_cases l
		     join code_units u on u.id = l.unit_id join code_map_files f on f.id = u.file_id join test_cases c on c.id = l.case_id
		     where f.project_id = $1 and f.state <> 'gone' and l.version_id is not null and l.version_id <> c.current_version_id
		       and c.review_state = 'accepted' and c.archived_at is null),
		  (select count(*) from code_map_files f where f.project_id = $1 and f.state = 'gone'
		     and exists(select 1 from code_units u where u.file_id = f.id)),
		  (select count(*) from code_map_files f
		     where f.project_id = $1 and f.state <> 'gone' and not exists(select 1 from code_units u where u.file_id = f.id))`,
		projectID).Scan(&w.FilesToCheck, &w.ChangedUnits, &w.CaseChanged, &w.GoneFiles, &w.NotMapped)
	return w, err
}

// codeMapAttention is the line of "Needs attention" for the work of the map
// tool: the count of the things to update, and what they are. Files that are
// not mapped yet are not in it: a tool that maps a part of the code on
// purpose would have the line all the time.
func codeMapAttention(w api.CodeMapWorkCounts) (int, string) {
	parts := []string{}
	add := func(n int, one, many string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, plural(n, one, many)))
		}
	}
	add(w.FilesToCheck, "file changed on GitHub", "files changed on GitHub")
	add(w.ChangedUnits, "part to check again", "parts to check again")
	add(w.CaseChanged, "case changed after the map", "cases changed after the map")
	add(w.GoneFiles, "file not on the branch any more", "files not on the branch any more")
	n := w.FilesToCheck + w.ChangedUnits + w.CaseChanged + w.GoneFiles
	if n == 0 {
		return 0, ""
	}
	return n, strings.Join(parts, " · ") + ". Run the map tool."
}

// lastSave gives the last save of the map, or nil.
func lastSave(ctx context.Context, q querier, projectID int64) (*api.CodeMapLastSave, error) {
	var x api.CodeMapLastSave
	var userID *int64
	var userName *string
	err := q.QueryRow(ctx, `
		select m.commit_sha, m.tool, m.created_at, m.user_id, us.name
		from code_map_uploads m left join users us on us.id = m.user_id
		where m.project_id = $1 and m.kind = 'save'
		order by m.created_at desc, m.id desc limit 1`, projectID).Scan(&x.Commit, &x.Tool, &x.At, &userID, &userName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if userID != nil && userName != nil {
		x.By = &api.UserRef{ID: *userID, Name: *userName}
	}
	return &x, nil
}

// notMappedFiles gives the files of a list with no unit yet (500 at most),
// and the count of all.
func notMappedFiles(ctx context.Context, q querier, projectID int64) ([]api.CodeMapPath, int, error) {
	rows, err := q.Query(ctx, `
		select f.path, 0 from code_map_files f
		where f.project_id = $1 and f.state <> 'gone' and not exists(select 1 from code_units u where u.file_id = f.id)
		order by f.path`, projectID)
	if err != nil {
		return nil, 0, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.CodeMapPath])
	if err != nil {
		return nil, 0, err
	}
	return all[:min(len(all), codeMapListMax)], len(all), nil
}

func (s *Server) getCaseCodeMap(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	var caseID int64
	err := s.pool.QueryRow(ctx, `select id from test_cases where project_id = $1 and number = $2`, p.ID, caseNumber(r)).Scan(&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		respondErr(w, r, errStatus(http.StatusNotFound, "No such test case."))
		return
	}
	out := api.CaseCodeMap{Units: []api.CodeUnitView{}}
	err = func() error {
		if err != nil {
			return err
		}
		if out.HasMap, err = hasCodeMap(ctx, s.pool, p.ID); err != nil || !out.HasMap {
			return err
		}
		if out.LastSave, err = lastSave(ctx, s.pool, p.ID); err != nil {
			return err
		}
		units, err := mapUnits(ctx, s.pool, p.ID, caseID)
		if err != nil {
			return err
		}
		for _, u := range units {
			out.Units = append(out.Units, u.view(p.RepoURL))
		}
		if err := addUnitCases(ctx, s.pool, p.ID, out.Units); err != nil {
			return err
		}
		return s.scrubUnitViews(ctx, r, p.ID, func(f func(*api.CodeUnitView)) {
			for i := range out.Units {
				f(&out.Units[i])
			}
		})
	}()
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getCodeMapWork(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	out := api.CodeMapWork{Check: []api.CodeMapPath{}, Changed: []api.CodeMapPath{}, CaseChanged: []api.CodeUnitView{}, Gone: []api.CodeMapPath{}}
	err := func() error {
		paths := func(sql string) ([]api.CodeMapPath, error) {
			rows, err := s.pool.Query(ctx, sql, p.ID)
			if err != nil {
				return nil, err
			}
			all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.CodeMapPath])
			return all[:min(len(all), codeMapListMax)], err
		}
		var err error
		if out.Check, err = paths(`
			select f.path, (select count(*) from code_units u where u.file_id = f.id)
			from code_map_files f where f.project_id = $1 and f.state = 'changed' order by f.path`); err != nil {
			return err
		}
		if out.Changed, err = paths(`
			select f.path, count(*) from code_units u join code_map_files f on f.id = u.file_id
			where f.project_id = $1 and f.state <> 'gone' and u.state = 'changed'
			group by f.path order by f.path`); err != nil {
			return err
		}
		if out.Gone, err = paths(`
			select f.path, count(*) from code_units u join code_map_files f on f.id = u.file_id
			where f.project_id = $1 and f.state = 'gone'
			group by f.path order by f.path`); err != nil {
			return err
		}
		if out.NotMapped, _, err = notMappedFiles(ctx, s.pool, p.ID); err != nil {
			return err
		}
		rows, err := s.pool.Query(ctx, `
			select distinct f.path, f.state, u.id, u.file_id, u.hash, u.symbol, u.lines, u.line_count, u.commit_sha, u.state, u.decision, u.note
			from code_unit_cases l
			join code_units u on u.id = l.unit_id join code_map_files f on f.id = u.file_id join test_cases c on c.id = l.case_id
			where f.project_id = $1 and f.state <> 'gone' and l.version_id is not null and l.version_id <> c.current_version_id
			  and c.review_state = 'accepted' and c.archived_at is null`, p.ID)
		if err != nil {
			return err
		}
		units, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapUnit, error) {
			var u mapUnit
			err := row.Scan(&u.path, &u.fileState, &u.id, &u.fileID, &u.hash, &u.symbol, &u.lines, &u.count, &u.commit,
				&u.state, &u.decision, &u.note)
			return u, err
		})
		if err != nil {
			return err
		}
		sortUnits(units)
		for _, u := range units[:min(len(units), codeMapListMax)] {
			out.CaseChanged = append(out.CaseChanged, u.view(p.RepoURL))
		}
		if err := addUnitCases(ctx, s.pool, p.ID, out.CaseChanged); err != nil {
			return err
		}
		return s.scrubUnitViews(ctx, r, p.ID, func(f func(*api.CodeUnitView)) {
			for i := range out.CaseChanged {
				f(&out.CaseChanged[i])
			}
		})
	}()
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
