package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"

	"github.com/testgem/testgem/internal/api"
)

// ---- Groups ----------------------------------------------------------------

var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `select id, name, color from project_groups order by position, name`)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[api.Group])
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func cleanGroup(in *api.GroupInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return errField("name", "Enter a group name.")
	}
	if in.Color == "" {
		in.Color = "#2D55E0"
	}
	if !colorRe.MatchString(in.Color) {
		return errField("color", "Use a color like #2D55E0.")
	}
	return nil
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var in api.GroupInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := cleanGroup(&in); err != nil {
		respondErr(w, r, err)
		return
	}
	g := api.Group{Name: in.Name, Color: in.Color}
	err := s.pool.QueryRow(r.Context(), `
		insert into project_groups (name, color, position)
		values ($1, $2, (select coalesce(max(position), 0) + 1 from project_groups)) returning id`,
		in.Name, in.Color).Scan(&g.ID)
	if isUniqueViolation(err) {
		writeFieldError(w, "name", "A group with this name exists already.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	var in api.GroupInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := cleanGroup(&in); err != nil {
		respondErr(w, r, err)
		return
	}
	tag, err := s.pool.Exec(r.Context(), `update project_groups set name = $2, color = $3 where id = $1`,
		id, in.Name, in.Color)
	if isUniqueViolation(err) {
		writeFieldError(w, "name", "A group with this name exists already.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "No such group.")
		return
	}
	writeJSON(w, http.StatusOK, api.Group{ID: id, Name: in.Name, Color: in.Color})
}

// deleteGroup removes a group. Its projects stay and get no group.
func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	if _, err := s.pool.Exec(r.Context(), `delete from project_groups where id = $1`, id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- Project keys ----------------------------------------------------------

var keyRe = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

// keyOwner gives the name of the project that has the key, as its current key
// or as an old key. ok is false when the key is free.
func keyOwner(ctx context.Context, q pgx.Tx, key string) (id int64, name string, ok bool, err error) {
	err = q.QueryRow(ctx, `
		select p.id, p.name from projects p where p.key = $1
		union all
		select p.id, p.name from project_key_aliases a join projects p on p.id = a.project_id where a.key = $1
		limit 1`, key).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", false, nil
	}
	return id, name, err == nil, err
}

// keyCandidates makes key ideas from a project name, best first. A name of
// two words or more gives the first letter of each word, 6 at most:
// "WooCommerce Wholesale Prices" gives WWP, then WWP2, WWP3 and so on. A name
// of one word gives its first letter and the next consonants: "Checkout"
// gives CHK. Words are made by keyWords; a first word that starts with a digit
// is skipped, because a key starts with a letter.
func keyCandidates(name string) []string {
	words := keyWords(name)
	for len(words) > 0 && (words[0][0] < 'A' || words[0][0] > 'Z') {
		words = words[1:] // a key must start with a letter
	}
	if len(words) == 0 {
		return nil
	}
	var base string
	if len(words) > 1 {
		for _, w := range words[:min(len(words), 6)] {
			base += w[:1]
		}
	} else {
		base = consonantKey(words[0])
	}
	out := []string{base}
	// A suggestion stays short, 6 characters at most, so a long base gives
	// room to the number. A key that a person types can have 16.
	short := base[:min(len(base), 5)]
	for _, n := range "23456789" {
		out = append(out, short+string(n))
	}
	return out
}

// keyWords splits a project name into words for a key, in upper case, with
// only the letters A to Z and the digits. A word is a run of letters and
// digits in any script. An apostrophe stays inside its word ("Bob's" is one
// word), and an accented letter loses its accent ("Résumé" gives RESUME). A
// word with no letter of A to Z and no digit is left out.
func keyWords(name string) []string {
	plain := []rune{}
	for _, r := range norm.NFD.String(name) {
		if unicode.Is(unicode.Mn, r) || r == '\'' || r == '’' || r == 'ʼ' {
			continue // an accent mark or an apostrophe
		}
		plain = append(plain, r)
	}
	words := []string{}
	for _, w := range strings.FieldsFunc(string(plain), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		ascii := strings.Map(func(r rune) rune {
			if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				return r
			}
			return -1
		}, strings.ToUpper(w))
		if ascii != "" {
			words = append(words, ascii)
		}
	}
	return words
}

// consonantKey makes a key of 2 or 3 characters from one word: CHECKOUT
// gives CHK.
func consonantKey(word string) string {
	base := word[:1]
	for _, c := range word[1:] {
		if len(base) == 3 {
			break
		}
		// Skip vowels and letters that are there already.
		if !strings.ContainsRune("AEIOU", c) && !strings.ContainsRune(base, c) {
			base += string(c)
		}
	}
	for _, c := range word[1:] { // not enough consonants: take the letters in order
		if len(base) >= 3 {
			break
		}
		if !strings.ContainsRune(base, c) {
			base += string(c)
		}
	}
	if len(base) < 2 {
		base += "X"
	}
	return base
}

func (s *Server) keyCheck(w http.ResponseWriter, r *http.Request) {
	out := api.KeyCheck{Key: strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("key")))}
	except := r.URL.Query().Get("project") // key of the project that is being edited
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		var exceptID int64
		if except != "" {
			_ = tx.QueryRow(r.Context(), `select id from projects where key = $1`, strings.ToUpper(except)).Scan(&exceptID)
		}
		free := func(key string) (bool, string, error) {
			id, name, used, err := keyOwner(r.Context(), tx, key)
			if err != nil {
				return false, "", err
			}
			if used {
				// The name of a project that the member cannot open stays hidden.
				if ok, err := s.canOpenProject(r.Context(), tx, id, currentUser(r).ID); err != nil {
					return false, "", err
				} else if !ok {
					name = "another project"
				}
			}
			return !used || id == exceptID, name, nil
		}
		out.Valid = keyRe.MatchString(out.Key)
		if out.Valid {
			ok, name, err := free(out.Key)
			if err != nil {
				return err
			}
			out.Available = ok
			if !ok {
				out.UsedBy = name
			}
		}
		for _, c := range keyCandidates(r.URL.Query().Get("name")) {
			ok, _, err := free(c)
			if err != nil {
				return err
			}
			if ok {
				out.Suggestion = c
				break
			}
		}
		return nil
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- Projects --------------------------------------------------------------

const projectSelect = `
	select p.id, p.key, p.name, p.group_id, p.repo_url, p.archived_at is not null, p.story_label, p.synced_at,
	       (select count(*) from ai_suggestions g where g.project_id = p.id and (g.status = 'pending' or (g.notice and g.seen_at is null and g.status = 'auto_accepted'))),
	       coalesce((select array_agg(a.key order by a.created_at) from project_key_aliases a where a.project_id = p.id), '{}'),
	       (select count(*) from test_cases c where c.project_id = p.id and c.archived_at is null),
	       p.created_at, p.environments, p.visibility, p.auto_quarantine,
	       p.code_branch, p.playwright_dirs, p.gherkin_dirs, p.compare_playwright, p.compare_gherkin
	from projects p`

func scanProject(row pgx.Row) (api.Project, error) {
	var p api.Project
	err := row.Scan(&p.ID, &p.Key, &p.Name, &p.GroupID, &p.RepoURL, &p.Archived, &p.StoryLabel, &p.SyncedAt, &p.InboxCount, &p.OldKeys, &p.CaseCount, &p.CreatedAt, &p.Environments, &p.Visibility, &p.AutoQuarantine,
		&p.CodeBranch, &p.PlaywrightDirs, &p.GherkinDirs, &p.ComparePlaywright, &p.CompareGherkin)
	return p, err
}

func currentProject(r *http.Request) api.Project {
	return r.Context().Value(projectKey).(api.Project)
}

// loadProject finds the project of the {key} in the address. An old key works too.
func (s *Server) loadProject(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.ToUpper(chi.URLParam(r, "key"))
		p, err := scanProject(s.pool.QueryRow(r.Context(), projectSelect+`
			where p.key = $1 or p.id = (select project_id from project_key_aliases where key = $1)`, key))
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "No such project.")
			return
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		// A project that the member cannot open gives the same answer as a key
		// that no project has.
		role, ok, err := roleIn(r.Context(), s.pool, currentUser(r), p.ID, p.Visibility)
		if err != nil {
			fail(w, r, err)
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "No such project.")
			return
		}
		p.MyRole = role
		if c := fromMCP(r.Context()); c != nil {
			c.projectID = p.ID // the MCP server takes the secret values of this project out of the answer
		}
		r = withProjectRole(r, role)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), projectKey, p)))
	})
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	rows, err := s.pool.Query(r.Context(), projectSelect+` where `+canOpen("$1")+` order by p.name`, me.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Project, error) { return scanProject(row) })
	if err != nil {
		fail(w, r, err)
		return
	}
	cards, err := s.projectCards(r.Context(), currentUser(r).ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	roles, err := s.memberRoles(r.Context(), me.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	for i := range out {
		if c, ok := cards[out[i].ID]; ok {
			out[i].Card = &c
		}
		var member *api.Role
		if role, ok := roles[out[i].ID]; ok {
			member = &role
		}
		out[i].MyRole, _ = projectRole(me.Role, out[i].Visibility, member)
	}
	if fromMCP(r.Context()) != nil {
		// An AI tool and an API token get each project as get_project gives
		// it: with no secret value of that project in its free text, for
		// example in the name of its last run.
		ids := make([]int64, len(out))
		for i := range out {
			ids[i] = out[i].ID
		}
		secrets, err := s.secretValuesOf(r.Context(), ids)
		if err != nil {
			fail(w, r, err)
			return
		}
		list := make([]json.RawMessage, len(out))
		for i := range out {
			raw, err := json.Marshal(out[i])
			if own := secrets[out[i].ID]; err == nil && len(own) > 0 {
				raw, err = scrubJSON(raw, own)
			}
			if err != nil {
				fail(w, r, err)
				return
			}
			list[i] = raw
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// memberRoles gives the project roles of one member, by project.
func (s *Server) memberRoles(ctx context.Context, userID int64) (map[int64]api.Role, error) {
	rows, err := s.pool.Query(ctx, `select project_id, role from project_members where user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	out := map[int64]api.Role{}
	var id int64
	var role api.Role
	_, err = pgx.ForEachRow(rows, []any{&id, &role}, func() error { out[id] = role; return nil })
	return out, err
}

// projectHealth is the one word on the card of a project. It comes from the
// last closed run: a failure with no cause needs a person first ("needs
// triage"); then the pass rule decides.
func projectHealth(last *api.ProjectLastRun, noCause int) string {
	switch {
	case last == nil:
		return ""
	case noCause > 0:
		return "needs_triage"
	case !last.RuleMet:
		return "failing"
	}
	return "healthy"
}

// projectCards reads what the cards of the list of projects show, for one member.
func (s *Server) projectCards(ctx context.Context, userID int64) (map[int64]api.ProjectCard, error) {
	rows, err := s.pool.Query(ctx, `
		select p.id, x.number, x.name, x.closed_at, x.rule_met,
		       (select count(*) from run_items i where i.run_id = x.id and `+itemStatus+` = 'passed'),
		       (select count(*) from run_items i where i.run_id = x.id and `+itemStatus+` <> 'skipped'),
		       (select count(*) from run_results rr join run_items i on i.id = rr.run_item_id
		        where i.run_id = x.id and rr.status = 'failed' and rr.failure_label is null),
		       (select count(*) from test_cases c where c.project_id = p.id and c.archived_at is null),
		       (select count(*) from test_cases c where c.project_id = p.id and c.archived_at is null and c.automation = 'automated'),
		       (select count(*) from test_cases c where c.project_id = p.id and c.archived_at is null and `+flakyCase+`),
		       exists (select 1 from project_stars st where st.project_id = p.id and st.user_id = $1),
		       (p.created_by is not distinct from $1
		        or exists (select 1 from test_cases c join case_versions v on v.id = c.current_version_id
		                   where c.project_id = p.id and c.archived_at is null and v.owner_id = $1)
		        or exists (select 1 from run_items i join runs x on x.id = i.run_id
		                   where x.project_id = p.id and x.status = 'open' and i.assignee_id = $1)
		        or exists (select 1 from project_members m where m.project_id = p.id and m.user_id = $1))
		from projects p
		-- x is the last closed run of the project.
		left join runs x on x.id = (select y.id from runs y where y.project_id = p.id and y.status = 'closed' order by y.number desc limit 1)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]api.ProjectCard{}
	for rows.Next() {
		var id int64
		var c api.ProjectCard
		var number, passed, counted, noCause *int
		var name *string
		var closedAt *time.Time
		var ruleMet *bool
		var cases, automated int
		if err := rows.Scan(&id, &number, &name, &closedAt, &ruleMet, &passed, &counted, &noCause, &cases, &automated, &c.Flaky, &c.Starred, &c.Mine); err != nil {
			return nil, err
		}
		if cases > 0 {
			c.Automated = int(math.Round(float64(automated) * 100 / float64(cases)))
		}
		if number != nil && closedAt != nil {
			c.LastRun = &api.ProjectLastRun{Number: *number, Name: *name, ClosedAt: *closedAt, RuleMet: ruleMet != nil && *ruleMet}
			if *counted > 0 {
				c.LastRun.PassRate = math.Round(float64(*passed)*1000/float64(*counted)) / 10
			}
			c.Health = projectHealth(c.LastRun, *noCause)
		}
		out[id] = c
	}
	return out, rows.Err()
}

// starProject gives the project a star for the member who asks, or takes it away.
func (s *Server) starProject(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var err error
	if r.Method == http.MethodDelete {
		_, err = s.pool.Exec(r.Context(), `delete from project_stars where user_id = $1 and project_id = $2`, currentUser(r).ID, p.ID)
	} else {
		_, err = s.pool.Exec(r.Context(), `insert into project_stars (user_id, project_id) values ($1, $2) on conflict do nothing`, currentUser(r).ID, p.ID)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	if err := s.withRepoAccess(r.Context(), &p); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

const keyRule = "Use 2 to 16 letters or digits, starting with a letter."

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var in api.ProjectCreate
	if !readJSON(w, r, &in) {
		return
	}
	in.Name, in.Key, in.RepoURL = strings.TrimSpace(in.Name), strings.ToUpper(strings.TrimSpace(in.Key)), strings.TrimSpace(in.RepoURL)
	if in.Name == "" {
		writeFieldError(w, "name", "Enter a project name.")
		return
	}
	if !keyRe.MatchString(in.Key) {
		writeFieldError(w, "key", keyRule)
		return
	}
	var id int64
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// One key change at a time, so two projects cannot take the same key.
		if _, err := tx.Exec(ctx, `lock table projects in share row exclusive mode`); err != nil {
			return err
		}
		if _, name, used, err := keyOwner(ctx, tx, in.Key); err != nil {
			return err
		} else if used {
			return errField("key", in.Key+" is already used by "+name+".")
		}
		err := tx.QueryRow(ctx, `
			insert into projects (key, name, group_id, repo_url, created_by) values ($1, $2, $3, $4, $5) returning id`,
			in.Key, in.Name, in.GroupID, in.RepoURL, currentUser(r).ID).Scan(&id)
		if isForeignKeyViolation(err) {
			return errField("group_id", "This group does not exist.")
		}
		if err != nil {
			return err
		}
		logActivity(ctx, tx, &id, &currentUser(r).ID, fmt.Sprintf("Made the project %s (%s)", in.Name, in.Key))
		return seedRunTypes(ctx, tx, id)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	// Check the repository now, so that the screen can warn at once. The
	// project is made also when testgem cannot read it.
	s.recheckRepoAfterSave(r.Context(), id)
	p, err := scanProject(s.pool.QueryRow(r.Context(), projectSelect+` where p.id = $1`, id))
	if err == nil {
		err = s.withRepoAccess(r.Context(), &p)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	p.MyRole = currentUser(r).Role
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.ProjectUpdate
	if !readJSON(w, r, &in) {
		return
	}
	// The key, the repository, the place of the test code, the group and the
	// archive are for a lead or an admin of the install. A member who is a
	// lead in this project only can change its name, story label,
	// environments and members. The repository, the branch and the folders
	// decide what testgem reads with the GitHub token of the install.
	codePlace := in.CodeBranch != nil || in.PlaywrightDirs != nil || in.GherkinDirs != nil || in.ComparePlaywright != nil || in.CompareGherkin != nil
	if own := installRole(r); own != api.RoleAdmin && own != api.RoleLead &&
		(in.Key != nil || in.RepoURL != nil || in.NoGroup || in.GroupID != nil || in.Archived != nil || codePlace) {
		writeError(w, http.StatusForbidden, "Only a lead or an admin of the install can change the key, the repository, the test code settings, the group or the archive state of a project.")
		return
	}
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if name == "" {
				return errField("name", "Enter a project name.")
			}
			if _, err := tx.Exec(ctx, `update projects set name = $2 where id = $1`, p.ID, name); err != nil {
				return err
			}
		}
		if in.RepoURL != nil {
			// Another address: what testgem knew about the old one says nothing.
			if _, err := tx.Exec(ctx, `
				update projects set repo_url = $2, repo_state = case when repo_url = $2 then repo_state else '' end
				where id = $1`, p.ID, strings.TrimSpace(*in.RepoURL)); err != nil {
				return err
			}
		}
		if in.CodeBranch != nil {
			branch := strings.TrimSpace(*in.CodeBranch)
			if strings.ContainsAny(branch, " ~^:?*[\\") || strings.Contains(branch, "..") || len(branch) > 200 {
				return errField("code_branch", "This is not a branch name. Leave it empty for the default branch.")
			}
			if _, err := tx.Exec(ctx, `update projects set code_branch = $2 where id = $1`, p.ID, branch); err != nil {
				return err
			}
		}
		for _, d := range []struct {
			field, column string
			dirs          *[]string
		}{{"playwright_dirs", "playwright_dirs", in.PlaywrightDirs}, {"gherkin_dirs", "gherkin_dirs", in.GherkinDirs}} {
			if d.dirs == nil {
				continue
			}
			dirs, err := cleanDirs(*d.dirs)
			if err != nil {
				return errField(d.field, err.Error())
			}
			if _, err := tx.Exec(ctx, `update projects set `+d.column+` = $2 where id = $1`, p.ID, dirs); err != nil {
				return err
			}
		}
		if in.ComparePlaywright != nil || in.CompareGherkin != nil {
			if _, err := tx.Exec(ctx, `
				update projects set compare_playwright = coalesce($2, compare_playwright), compare_gherkin = coalesce($3, compare_gherkin)
				where id = $1`, p.ID, in.ComparePlaywright, in.CompareGherkin); err != nil {
				return err
			}
			// The switch decides the result of the compare: compare again now.
			if err := recheckProject(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		if in.Environments != nil {
			envs := []string{}
			for _, e := range *in.Environments {
				if e = strings.TrimSpace(e); e != "" && !slices.Contains(envs, e) {
					envs = append(envs, e)
				}
			}
			if len(envs) > 20 {
				return errField("environments", "Use 20 environments or less.")
			}
			if _, err := tx.Exec(ctx, `update projects set environments = $2 where id = $1`, p.ID, envs); err != nil {
				return err
			}
		}
		if in.AutoQuarantine != nil && *in.AutoQuarantine != p.AutoQuarantine {
			if _, err := tx.Exec(ctx, `update projects set auto_quarantine = $2 where id = $1`, p.ID, *in.AutoQuarantine); err != nil {
				return err
			}
			word := "Turned off"
			if *in.AutoQuarantine {
				word = "Turned on"
			}
			logActivity(ctx, tx, &p.ID, &currentUser(r).ID, word+" the automatic quarantine of flaky cases")
		}
		if in.SetupHidden != nil {
			if _, err := tx.Exec(ctx, `update projects set setup_hidden = $2 where id = $1`, p.ID, *in.SetupHidden); err != nil {
				return err
			}
		}
		if in.StoryLabel != nil {
			if _, err := tx.Exec(ctx, `update projects set story_label = $2 where id = $1`, p.ID, strings.TrimSpace(*in.StoryLabel)); err != nil {
				return err
			}
		}
		if in.NoGroup || in.GroupID != nil {
			_, err := tx.Exec(ctx, `update projects set group_id = $2 where id = $1`, p.ID, in.GroupID)
			if isForeignKeyViolation(err) {
				return errField("group_id", "This group does not exist.")
			}
			if err != nil {
				return err
			}
		}
		if in.Archived != nil {
			if _, err := tx.Exec(ctx, `
				update projects set archived_at = case when $2 then coalesce(archived_at, now()) else null end
				where id = $1`, p.ID, *in.Archived); err != nil {
				return err
			}
		}
		if in.Key != nil {
			key := strings.ToUpper(strings.TrimSpace(*in.Key))
			if !keyRe.MatchString(key) {
				return errField("key", keyRule)
			}
			if key != p.Key {
				if _, err := tx.Exec(ctx, `lock table projects in share row exclusive mode`); err != nil {
					return err
				}
				if id, name, used, err := keyOwner(ctx, tx, key); err != nil {
					return err
				} else if used && id != p.ID {
					return errField("key", key+" is already used by "+name+".")
				}
				// The new key can be one of this project's old keys. The old
				// key of today becomes an alias, so old IDs keep working.
				if _, err := tx.Exec(ctx, `delete from project_key_aliases where key = $1`, key); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `insert into project_key_aliases (key, project_id) values ($1, $2)`, p.Key, p.ID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `update projects set key = $2 where id = $1`, p.ID, key); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if in.RepoURL != nil && strings.TrimSpace(*in.RepoURL) != p.RepoURL {
		s.recheckRepoAfterSave(r.Context(), p.ID)
	}
	out, err := scanProject(s.pool.QueryRow(r.Context(), projectSelect+` where p.id = $1`, p.ID))
	if err == nil {
		err = s.withRepoAccess(r.Context(), &out)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	out.MyRole = p.MyRole
	writeJSON(w, http.StatusOK, out)
}

// deleteProject removes the project and all its data. The person must send the
// project name, as a guard against a delete by accident.
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	if strings.TrimSpace(r.URL.Query().Get("confirm")) != p.Name {
		writeFieldError(w, "confirm", "Type the project name to confirm.")
		return
	}
	var fileIDs []string
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		var err error
		if fileIDs, err = purgeProject(r.Context(), tx, p.ID); err != nil {
			return err
		}
		// The entries of the project went away with it. This one stays, with no project.
		logActivity(r.Context(), tx, nil, &currentUser(r).ID, fmt.Sprintf("Deleted the project %s (%s)", p.Name, p.Key))
		return nil
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	s.removeFiles(fileIDs)
	w.WriteHeader(http.StatusNoContent)
}

// purgeProject deletes a project with all its data. It gives the IDs of the
// files of its results: the caller removes them after the commit.
func purgeProject(ctx context.Context, tx pgx.Tx, projectID int64) ([]string, error) {
	rows, err := tx.Query(ctx, `
		select a.id::text from run_attachments a join run_results rr on rr.id = a.result_id
		join run_items i on i.id = rr.run_item_id join runs x on x.id = i.run_id where x.project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	fileIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	// The step screenshots of the cases and shared steps go with the project.
	rows, err = tx.Query(ctx, `select id::text from step_images where project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	imageIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	fileIDs = append(fileIDs, imageIDs...)
	// Steps of other projects' cases do not point here: a shared step is
	// used only inside its project. Remove the cases first, because a
	// case step (and a setup step of a folder) blocks the removal of the
	// shared step it uses.
	// Runs go first: a run item blocks the removal of the case version it copied.
	for _, sql := range []string{
		`delete from runs where project_id = $1`,
		`delete from test_cases where project_id = $1`,
		`delete from folder_setup_steps where folder_id in (select id from folders where project_id = $1)`,
		`delete from projects where id = $1`,
	} {
		if _, err := tx.Exec(ctx, sql, projectID); err != nil {
			return nil, err
		}
	}
	return fileIDs, nil
}

// ---- Folders ---------------------------------------------------------------

func folderKind(s string) (api.FolderKind, bool) {
	switch api.FolderKind(s) {
	case "", api.FolderCase:
		return api.FolderCase, true
	case api.FolderShared:
		return api.FolderShared, true
	}
	return "", false
}

func (s *Server) listFolders(w http.ResponseWriter, r *http.Request) {
	kind, ok := folderKind(r.URL.Query().Get("kind"))
	if !ok {
		writeError(w, http.StatusBadRequest, "The folder kind is not valid.")
		return
	}
	out, err := s.foldersOf(r, `f.kind = $2`, kind)
	if err != nil {
		fail(w, r, err)
		return
	}
	// The list of a large project has hundreds of descriptions. An AI tool gets the start of each long one.
	if r.URL.Query().Get("description") == "short" {
		// The secret values go before the cut: a cut inside a secret value would leave a part of it.
		plain, err := s.hideSecretText(r.Context(), currentProject(r).ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		short := make([]api.ShortFolder, len(out))
		for i, f := range out {
			short[i] = api.ShortFolder{ID: f.ID, ParentID: f.ParentID, Name: f.Name, Count: f.Count,
				Preconditions: f.Preconditions, PreconditionsRev: f.PreconditionsRev, Tags: f.Tags}
			if text, cut := shortDescription(plain(f.Description)); cut {
				short[i].DescriptionStart = text
			} else {
				short[i].Description = &text
			}
		}
		writeJSON(w, http.StatusOK, short)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// getFolder gives one folder, of cases or of shared steps, with its full description.
func (s *Server) getFolder(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	out, err := s.foldersOf(r, `f.id = $2`, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	if len(out) == 0 {
		writeError(w, http.StatusNotFound, "No such folder.")
		return
	}
	writeJSON(w, http.StatusOK, out[0])
}

// foldersOf gives the folders of the project of the request that match the condition, with
// their preconditions. The condition is SQL of the caller, and $2 is its value.
func (s *Server) foldersOf(r *http.Request, where string, arg any) ([]api.Folder, error) {
	rows, err := s.pool.Query(r.Context(), `
		select f.id, f.parent_id, f.name, f.description,
		       case when f.kind = 'case'
		            then (select count(*) from test_cases c where c.folder_id = f.id and c.archived_at is null)
		            else (select count(*) from shared_steps x where x.folder_id = f.id and x.archived_at is null) end,
		       f.preconds_rev, f.tags
		from folders f where f.project_id = $1 and `+where+`
		order by f.id`, currentProject(r).ID, arg)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Folder, error) {
		f := api.Folder{Preconditions: []api.Precondition{}}
		err := row.Scan(&f.ID, &f.ParentID, &f.Name, &f.Description, &f.Count, &f.PreconditionsRev, &f.Tags)
		if f.Tags == nil {
			f.Tags = []string{}
		}
		return f, err
	})
	if err != nil {
		return nil, err
	}
	out = sortFolderTree(out, func(f api.Folder) (int64, *int64, string) { return f.ID, f.ParentID, f.Name })
	if err := s.folderPrecondsOf(r.Context(), currentProject(r).ID, currentUser(r).Role, out); err != nil {
		return nil, err
	}
	plain, err := s.hideSecretText(r.Context(), currentProject(r).ID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].DescriptionRev = descriptionRev(plain(out[i].Description))
	}
	return out, nil
}

// sortFolderTree puts folders in the order of the tree: each folder by name,
// then the folders inside it, at each level. The names sort with no letter
// case and with numbers as numbers ("Step 2" before "Step 10"), in Go, so both
// databases give the same order. Equal names go by the exact name, then by id.
// A folder with a missing parent is a root; a folder in a loop of parents goes
// at the end, once.
func sortFolderTree[T any](list []T, of func(T) (id int64, parent *int64, name string)) []T {
	c := collate.New(language.Und, collate.IgnoreCase, collate.Numeric)
	ids := make(map[int64]bool, len(list))
	for _, f := range list {
		id, _, _ := of(f)
		ids[id] = true
	}
	byName := func(a, b T) int {
		ai, _, an := of(a)
		bi, _, bn := of(b)
		if n := c.CompareString(an, bn); n != 0 {
			return n
		}
		if n := strings.Compare(an, bn); n != 0 {
			return n
		}
		return cmp.Compare(ai, bi)
	}
	var roots []T
	children := map[int64][]T{}
	for _, f := range list {
		if _, parent, _ := of(f); parent != nil && ids[*parent] {
			children[*parent] = append(children[*parent], f)
		} else {
			roots = append(roots, f)
		}
	}
	out := make([]T, 0, len(list))
	seen := make(map[int64]bool, len(list))
	var walk func(level []T)
	walk = func(level []T) {
		slices.SortFunc(level, byName)
		for _, f := range level {
			id, _, _ := of(f)
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, f)
			walk(children[id])
		}
	}
	walk(roots)
	var rest []T
	for _, f := range list {
		if id, _, _ := of(f); !seen[id] {
			rest = append(rest, f)
		}
	}
	// A loop of parents: each folder in it comes once, by name, with the
	// folders inside it.
	walk(rest)
	return out
}

// folderInProject checks that a folder is in the project and has the kind.
func folderInProject(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, projectID int64, kind api.FolderKind, id *int64) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := q.QueryRow(ctx, `select exists(select 1 from folders where id = $1 and project_id = $2 and kind = $3)`,
		*id, projectID, kind).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errField("folder_id", "This folder does not exist.")
	}
	return nil
}

// maxFolderDescription is the longest description of a folder, in characters.
const maxFolderDescription = 10000

// shortFolderDescription is how many characters of a description the short list gives.
const shortFolderDescription = 200

// shortDescription gives the start of a description, cut after a word and with "…" at its end,
// and says if it cut the text.
func shortDescription(s string) (string, bool) {
	r := []rune(s)
	if len(r) <= shortFolderDescription {
		return s, false
	}
	return strings.TrimSpace(string(r[:wordBefore(r, shortFolderDescription)])) + "…", true
}

// wordBefore gives the place of the last space before the place n, so that a cut there keeps
// whole words. A text with no space near n is cut at n.
func wordBefore(r []rune, n int) int {
	for i := n; i > n-40 && i > 0; i-- {
		if unicode.IsSpace(r[i]) {
			return i
		}
	}
	return n
}

// folderDescription cleans the description of a folder: no spaces at the start
// and the end, and not too long. No value gives "".
func folderDescription(in *string) (string, error) {
	if in == nil {
		return "", nil
	}
	d := strings.TrimSpace(*in)
	if utf8.RuneCountInString(d) > maxFolderDescription {
		return "", errField("description", fmt.Sprintf("Write %d characters or fewer.", maxFolderDescription))
	}
	return d, nil
}

func (s *Server) createFolder(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	var in api.FolderInput
	if !readJSON(w, r, &in) {
		return
	}
	kind, ok := folderKind(string(in.Kind))
	in.Name = strings.TrimSpace(in.Name)
	if !ok || in.Name == "" {
		writeFieldError(w, "name", "Enter a folder name.")
		return
	}
	desc, err := folderDescription(in.Description)
	if err != nil {
		respondErr(w, r, err)
		return
	}
	f := api.Folder{ParentID: in.ParentID, Name: in.Name, Description: desc, Preconditions: []api.Precondition{}, Tags: []string{}}
	err = s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if in.ParentID != nil {
			// The parent cannot be deleted while the new folder goes into it.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		if err := folderInProject(ctx, tx, p.ID, kind, in.ParentID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			insert into folders (project_id, parent_id, kind, name, description, position)
			values ($1, $2, $3, $4, $5, (select coalesce(max(position), 0) + 1 from folders where project_id = $1))
			returning id`, p.ID, in.ParentID, kind, in.Name, desc).Scan(&f.ID)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	plain, err := s.hideSecretText(r.Context(), p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	f.DescriptionRev = descriptionRev(plain(desc))
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) updateFolder(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	var in api.FolderUpdate
	if !readJSON(w, r, &in) {
		return
	}
	name := ""
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			writeFieldError(w, "name", "Enter a folder name.")
			return
		}
	}
	if in.NoParent && in.ParentID != nil {
		writeFieldError(w, "parent_id", "Send parent_id or no_parent, not both.")
		return
	}
	moves := in.NoParent || in.ParentID != nil
	p := currentProject(r)
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if moves {
			// One move at a time in a project, so the check below sees each move that was saved before it.
			// Two opposite moves at the same time (A into B, B into A) would each lock their own row and
			// wait for the other one: PostgreSQL stops one of them as a deadlock, with a server error in
			// place of the reason. A loop of parents would make each tree query run forever.
			if err := s.lockFolders(ctx, tx, p.ID); err != nil {
				return err
			}
		}
		var kind api.FolderKind
		var title, oldDesc string
		var rev int
		var oldTags []string
		var oldParent *int64
		err := tx.QueryRow(ctx, `select kind, name, description, preconds_rev, tags, parent_id from folders where id = $1 and project_id = $2 for update`,
			id, p.ID).Scan(&kind, &title, &oldDesc, &rev, &oldTags, &oldParent)
		if errors.Is(err, pgx.ErrNoRows) {
			return errStatus(http.StatusNotFound, "No such folder.")
		}
		if err != nil {
			return err
		}
		var tags []string
		if in.Tags != nil {
			if kind != api.FolderCase {
				return errField("tags", "Only a folder of cases has tags.")
			}
			if tags, err = folderTags(*in.Tags); err != nil {
				return err
			}
		}
		var old []api.Precondition
		if in.Preconditions != nil {
			if kind != api.FolderCase {
				return errField("preconditions", "Only a folder of cases has preconditions.")
			}
			if in.PreconditionsRev == nil {
				return errField("preconditions_rev", "Send preconditions_rev: the count that you read with the folder.")
			}
			if *in.PreconditionsRev != rev {
				return errStatus(http.StatusConflict, "Another member changed the preconditions of this folder. Reload the page to see them, then make your change again.")
			}
			if old, err = loadPreconds(ctx, tx, folderPreconds, id); err != nil {
				return err
			}
		}
		// Over MCP, a text that came back unchanged with "[secret]" gets its stored text.
		// And a program must have read the full description that its save replaces.
		var unread error
		if err := s.mcpUnscrub(ctx, p.ID, &in, func(secrets []string) {
			if in.Description != nil {
				unread = checkDescriptionRev(in.DescriptionRev, scrub(oldDesc, secrets))
				*in.Description = unscrub(*in.Description, oldDesc, secrets)
			}
			if in.Preconditions != nil {
				unscrubPreconds(*in.Preconditions, old, secrets)
			}
		}); unread != nil {
			return unread
		} else if err != nil {
			return err
		}
		if fromMCP(ctx) != nil && in.Preconditions != nil {
			// An outside AI tool does not handle pictures: a setup step that
			// keeps its action keeps its screenshot.
			*in.Preconditions = keepPrecondImages(old, *in.Preconditions)
		}
		desc, err := folderDescription(in.Description)
		if err != nil {
			return err
		}
		// A field that is not in the request keeps the stored value.
		author := currentUser(r).ID
		if in.Name != nil {
			if err := setFolderText(ctx, tx, p.ID, id, folderFieldName, name, title, name, author, false); err != nil {
				return err
			}
			// The log names the folder as it is after this request.
			title = name
		}
		if in.Description != nil {
			if err := setFolderText(ctx, tx, p.ID, id, folderFieldDesc, title, oldDesc, desc, author, false); err != nil {
				return err
			}
		}
		if in.Tags != nil {
			if err := setFolderTags(ctx, tx, p, id, title, oldTags, tags, author); err != nil {
				return err
			}
		}
		if moves {
			if err := moveFolder(ctx, tx, p.ID, id, kind, title, oldParent, in.ParentID, author); err != nil {
				return err
			}
		}
		if in.Preconditions == nil {
			return nil
		}
		return setFolderPreconds(ctx, tx, p, id, title, old, *in.Preconditions, author)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// lockFolders takes the lock of the folder tree of a project until the end of tx. A folder move and a
// folder delete take it, and each write that puts a case, a shared step or a folder into a folder. So
// the checks of a delete see each item that went into its folders before it, and a write after a
// delete sees that its folder is gone. Take it before any other lock of tx: the delete changes the rows
// of the items in its folders, so a write that holds the row of an item and waits for this lock would
// deadlock with it. (On SQLite it does nothing: one write runs at a time.)
func (s *Server) lockFolders(ctx context.Context, tx pgx.Tx, projectID int64) error {
	return s.pool.TxLock(ctx, tx, "folder-tree-"+strconv.FormatInt(projectID, 10))
}

// moveFolder puts a folder into another folder of the same kind, or at the top level (parent nil).
// The folders and the items inside it move with it. The cases in it get the preconditions and the
// tags of their new folders above, so their tests are compared again. A definition that a text in
// it mentions stays linked until the text is saved again, as when a case moves.
func moveFolder(ctx context.Context, tx pgx.Tx, projectID, id int64, kind api.FolderKind, name string, oldParent, parent *int64, author int64) error {
	if parent != nil {
		var parentName string
		err := tx.QueryRow(ctx, `select name from folders where id = $1 and project_id = $2 and kind = $3`, *parent, projectID, kind).Scan(&parentName)
		if errors.Is(err, pgx.ErrNoRows) {
			return errField("parent_id", "This folder does not exist.")
		}
		if err != nil {
			return err
		}
		// The new parent must not be the folder or a folder inside it. The walk up stops after 1000
		// folders, in case the data already has a loop.
		var inside bool
		if err := tx.QueryRow(ctx, `
			with recursive up as (
				select id, parent_id, 0 as depth from folders where id = $1
				union all select f.id, f.parent_id, up.depth + 1 from folders f join up on f.id = up.parent_id where up.depth < 1000)
			select exists(select 1 from up where id = $2)`, *parent, id).Scan(&inside); err != nil {
			return err
		}
		if inside {
			return errField("parent_id", "A folder cannot move into itself or into a folder inside it.")
		}
		if oldParent != nil && *oldParent == *parent {
			return nil
		}
		if _, err := tx.Exec(ctx, `update folders set parent_id = $2 where id = $1`, id, *parent); err != nil {
			return err
		}
		logActivity(ctx, tx, &projectID, &author, fmt.Sprintf("Moved the folder %s into the folder %s", name, parentName))
	} else {
		if oldParent == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `update folders set parent_id = null where id = $1`, id); err != nil {
			return err
		}
		logActivity(ctx, tx, &projectID, &author, fmt.Sprintf("Moved the folder %s to the top level", name))
	}
	if kind != api.FolderCase {
		return nil
	}
	return recheckFolderTree(ctx, tx, id)
}

// deleteFolder removes a folder and the folders in it. The cases stay in the
// project with no folder.
func (s *Server) deleteFolder(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	err := s.inTx(r.Context(), func(tx pgx.Tx) error {
		// No folder moves into this tree while the checks below run. Else a folder that moves in after
		// them goes with the delete with no check of its definitions and no compare of its cases, or the
		// move fails on its parent with a server error.
		if err := s.lockFolders(r.Context(), tx, currentProject(r).ID); err != nil {
			return err
		}
		// The folder must be of this project before anything else reads its cases.
		var found bool
		if err := tx.QueryRow(r.Context(), `select exists(select 1 from folders where id = $1 and project_id = $2)`, id, currentProject(r).ID).Scan(&found); err != nil {
			return err
		}
		if !found {
			return errStatus(http.StatusNotFound, "No such folder.")
		}
		// The definitions of the folders go with them. One that a case, a shared step or a data set
		// mentions stops the delete, as the delete of that definition does.
		if err := folderDefsInUse(r.Context(), tx, currentProject(r).Key, id); err != nil {
			return err
		}
		// The cases lose the preconditions of the folder: compare their tests again.
		cases, err := folderTreeCases(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `delete from folders where id = $1 and project_id = $2`, id, currentProject(r).ID); err != nil {
			return err
		}
		return recheckCode(r.Context(), tx, cases...)
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
