package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// Quarantine of flaky cases. A quarantined case stays in its runs, and its
// results show as before. It counts like a skipped case for the pass rule
// (itemStatusRule), so a flaky test does not fail a run. A lead or an admin
// puts a case in quarantine or takes it out. With "auto-quarantine" on,
// testgem puts a case in quarantine when it becomes flaky; a person takes it
// out again.

// setQuarantine changes the state of one case, and of its items in open runs.
func setQuarantine(ctx context.Context, tx pgx.Tx, caseID int64, on bool, reason string) error {
	if _, err := tx.Exec(ctx, `
		update test_cases set quarantined_at = case when $2 then coalesce(quarantined_at, now()) end,
		                      quarantine_reason = case when $2 then $3 else '' end
		where id = $1`, caseID, on, reason); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		update run_items i set quarantined = $2 from runs x
		where i.run_id = x.id and x.status = 'open' and i.case_id = $1`, caseID, on)
	return err
}

func (s *Server) putQuarantine(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number := caseNumber(r)
	var in api.QuarantineRequest
	if !readJSON(w, r, &in) {
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		id, _, _, err := lockCase(ctx, tx, p.ID, number)
		if err != nil {
			return err
		}
		if err := setQuarantine(ctx, tx, id, in.On, "Set by a member"); err != nil {
			return err
		}
		text := "Took %s out of quarantine"
		if in.On {
			text = "Put %s in quarantine"
		}
		logActivity(ctx, tx, &p.ID, &currentUser(r).ID, fmt.Sprintf(text, caseKey(p.Key, number)))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	c, err := s.readCase(r.Context(), p, number, currentUser(r))
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// autoQuarantine puts each flaky case of the project in quarantine, when the
// project has "auto-quarantine" on. It runs after a run closes, so it changes
// the next runs and not the run that just closed.
func (s *Server) autoQuarantine(ctx context.Context, projectID int64) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var on bool
		var key string
		if err := tx.QueryRow(ctx, `select auto_quarantine, key from projects where id = $1`, projectID).Scan(&on, &key); err != nil || !on {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		rows, err := tx.Query(ctx, `
			select c.id, c.number from test_cases c
			where c.project_id = $1 and c.archived_at is null and c.quarantined_at is null and `+flakyCase+` order by c.number`, projectID)
		if err != nil {
			return err
		}
		type found struct {
			ID     int64
			Number int
		}
		flaky, err := pgx.CollectRows(rows, pgx.RowToStructByPos[found])
		if err != nil {
			return err
		}
		for _, c := range flaky {
			if err := setQuarantine(ctx, tx, c.ID, true, "Flaky in its last 10 runs (automatic)"); err != nil {
				return err
			}
			logActivity(ctx, tx, &projectID, nil, fmt.Sprintf("Put %s in quarantine: it is flaky", caseKey(key, c.Number)))
		}
		return nil
	})
	if err != nil {
		slog.Warn("auto-quarantine", "project", projectID, "err", err)
	}
}

// quarantined lists the cases of a project that are in quarantine.
func (s *Server) quarantined(ctx context.Context, projectID int64) ([]api.QuarantinedCase, error) {
	rows, err := s.pool.Query(ctx, `
		select c.number, v.title, c.quarantined_at, c.quarantine_reason
		from test_cases c join case_versions v on v.id = c.current_version_id
		where c.project_id = $1 and c.quarantined_at is not null and c.archived_at is null order by c.number`, projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[api.QuarantinedCase])
}

// pipelines groups the runs that CI reported: one pipeline for each run type
// name and branch. It gives the newest 20.
func (s *Server) pipelines(ctx context.Context, projectID int64) ([]api.Pipeline, error) {
	rows, err := s.pool.Query(ctx, `
		select g.type_name, g.branch, l.number, l.status, l.rule_met, l.created_at, g.runs_7d
		from (select type_name, branch, max(number) as last, count(*) filter (where created_at > now() - interval '7 days') as runs_7d
		      from runs where project_id = $1 and source = 'ci' group by type_name, branch) g
		join runs l on l.project_id = $1 and l.number = g.last
		order by l.created_at desc, l.number desc limit 20`, projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[api.Pipeline])
}
