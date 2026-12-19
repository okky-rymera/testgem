package server

// The map of test cases to code (docs/case-code-map-plan.md).
//
// Tools outside testgem decide which code belongs to which case, and send it:
// a save (units and their cases) or a check (the hashes of the units of files
// that changed). testgem keeps the map, the sync marks the files that changed
// on GitHub (checkCodeMap), and the screens show the case gap.
//
// A unit is one function, or the code outside all functions of a file. Its
// hash is the content hash that the tool made: testgem never reads code to
// make one, it only compares them. How a tool finds the links (an AI that
// reads the code, a script that runs the tests) is its own business: testgem
// keeps one map for each project.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
	"github.com/testgem/testgem/internal/github"
)

const (
	codeMapListMax = 500 // entries of each list of the work route
	codeGapMax     = 200 // units of the gap, and cases with no code, on the project route
	codeProblemMax = 10  // problems that the message of a refused save names
)

// ---- line ranges -------------------------------------------------------------

// codeRange is the lines from first to last, both in.
type codeRange struct{ first, last int }

// parseRanges reads lines such as "120-148" or "3-5,9". The ranges must go up
// and must not overlap. It gives the ranges in the shortest form, and the
// count of lines.
func parseRanges(text string) ([]codeRange, string, int, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, "", 0, errors.New("no lines")
	}
	var out []codeRange
	for part := range strings.SplitSeq(text, ",") {
		part = strings.TrimSpace(part)
		a, b, isRange := strings.Cut(part, "-")
		first, err1 := strconv.Atoi(strings.TrimSpace(a))
		last, err2 := first, error(nil)
		if isRange {
			last, err2 = strconv.Atoi(strings.TrimSpace(b))
		}
		if err1 != nil || err2 != nil || first < 1 || last < first || last > 10_000_000 {
			return nil, "", 0, fmt.Errorf("%q is not a line or a range of lines", part)
		}
		if n := len(out); n > 0 {
			if first <= out[n-1].last {
				return nil, "", 0, errors.New("the ranges must go up and must not overlap")
			}
			if first == out[n-1].last+1 {
				out[n-1].last = last
				continue
			}
		}
		out = append(out, codeRange{first, last})
	}
	parts := make([]string, len(out))
	count := 0
	for i, r := range out {
		count += r.last - r.first + 1
		parts[i] = strconv.Itoa(r.first)
		if r.last != r.first {
			parts[i] += "-" + strconv.Itoa(r.last)
		}
	}
	return out, strings.Join(parts, ","), count, nil
}

// githubLinesURL gives the lines of a file on GitHub at a commit, from the
// first line of the first range to the last line of the last range.
func githubLinesURL(repoURL, commit, file, lines string) string {
	u := githubFileURL(repoURL, commit, file, nil)
	ranges, _, _, err := parseRanges(lines)
	if u == "" || err != nil {
		return u
	}
	first, last := ranges[0].first, ranges[len(ranges)-1].last
	u += "#L" + strconv.Itoa(first)
	if last != first {
		u += "-L" + strconv.Itoa(last)
	}
	return u
}

// ---- checks of the input -------------------------------------------------------

var (
	gitHashRe  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	unitHashRe = regexp.MustCompile(`^[A-Za-z0-9:_+/=.-]{1,128}$`)
	// caseRefRe is a case ID or tag in a save: CHK-TC12, @CHK-TC12, the old
	// ID CHK-12, @chk-tc12-2. A data row part is dropped. A tag follows the
	// rules of a tag in test code: @CHK-12 and @CHK-TC12:2 are old forms that
	// testgem refuses (see caseTagRe).
	caseRefRe = regexp.MustCompile(`(?i)^(@?)([A-Z][A-Z0-9]{1,15})-(TC)?(\d+)(?:([-:])\d+)?$`)
)

// problems collects the problems of an input, for one message.
type problems []string

func (p *problems) add(format string, a ...any) { *p = append(*p, fmt.Sprintf(format, a...)) }

func (p problems) err(field, what string) error {
	if len(p) == 0 {
		return nil
	}
	list := p
	more := ""
	if len(list) > codeProblemMax {
		list = list[:codeProblemMax]
		more = fmt.Sprintf(" (and %d more)", len(p)-codeProblemMax)
	}
	return errField(field, fmt.Sprintf("The %s has %d %s%s: %s", what, len(p), plural(len(p), "problem", "problems"), more, strings.Join(list, " ")))
}

// cleanPath checks a path of the repository: relative, with "/", and no "."
// or ".." part.
func cleanPath(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" || len(p) > 1024 || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return p, false
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." {
			return p, false
		}
	}
	return p, true
}

func checkGitHash(errs *problems, where, what, v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if !gitHashRe.MatchString(v) {
		errs.add("%s: the %s must be a full git hash (40 or 64 hex characters).", where, what)
	}
	return v
}

// ---- cases of a save ------------------------------------------------------------

// mapCase is a case that a save names.
type mapCase struct {
	id, version int64
	number      int
	skip        string // why the case gets no link: a draft, archived
}

// caseResolver finds the cases of the case IDs and tags of a save.
type caseResolver struct {
	keys    []string
	byNum   map[int]*mapCase
	skipped []api.CodeMapSkip
	seen    map[int]bool // skipped cases that are in skipped
}

func newCaseResolver(ctx context.Context, q querier, p api.Project) (*caseResolver, error) {
	cr := &caseResolver{keys: append([]string{p.Key}, p.OldKeys...), byNum: map[int]*mapCase{}, seen: map[int]bool{}}
	rows, err := q.Query(ctx, `
		select id, number, current_version_id, review_state, archived_at is not null
		from test_cases where project_id = $1`, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c mapCase
		var version *int64
		var state string
		var archived bool
		if err := rows.Scan(&c.id, &c.number, &version, &state, &archived); err != nil {
			return nil, err
		}
		if version != nil {
			c.version = *version
		}
		switch {
		case state == "draft":
			c.skip = "It is an AI draft."
		case archived:
			c.skip = "It is archived."
		}
		cr.byNum[c.number] = &c
	}
	return cr, rows.Err()
}

// ref gives the case of a case ID or tag, or nil when it gets no link.
func (cr *caseResolver) ref(errs *problems, where, ref string) *mapCase {
	ref = strings.TrimSpace(ref)
	m := caseRefRe.FindStringSubmatch(ref)
	if m == nil || !slices.Contains(cr.keys, strings.ToUpper(m[2])) {
		errs.add("%s: %q is not a case ID of this project (for example %s).", where, ref, caseKey(cr.keys[0], 12))
		return nil
	}
	n, _ := strconv.Atoi(m[4])
	if m[5] == ":" || (m[1] == "@" && m[3] == "") {
		tag := ref
		if m[1] == "" {
			tag = "@" + ref
		}
		if hits := findCaseTags(tag, cr.keys); len(hits) == 1 && hits[0].Old {
			errs.add("%s: %s", where, oldTagReason(cr.keys[0], hits[0], nil, false))
			return nil
		}
	}
	c := cr.byNum[n]
	if c == nil {
		errs.add("%s: the case %s does not exist.", where, caseKey(cr.keys[0], n))
		return nil
	}
	return cr.use(c)
}

// use gives the case, or nil when it gets no link (and notes why).
func (cr *caseResolver) use(c *mapCase) *mapCase {
	if c.skip == "" {
		return c
	}
	if !cr.seen[c.number] {
		cr.seen[c.number] = true
		cr.skipped = append(cr.skipped, api.CodeMapSkip{Case: caseKey(cr.keys[0], c.number), Why: c.skip})
	}
	return nil
}

// ---- save ------------------------------------------------------------------------

// unitIn is a unit of a save after the checks.
type unitIn struct {
	file                      int
	hash, symbol, lines, note string
	decision                  string
	count                     int
	cases                     []*mapCase
}

func (s *Server) saveCodeMap(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	var in api.CodeMapSave
	if !readJSON(w, r, &in) {
		return
	}
	var errs problems
	if !slices.Contains([]string{"list", "files", "cases", "parts"}, in.Replace) {
		errs.add(`replace: use "list", "files", "cases" or "parts".`)
	}
	in.Commit = checkGitHash(&errs, "commit", "commit", in.Commit)
	in.Tool = strings.TrimSpace(in.Tool)
	if len(in.Tool) > 100 {
		errs.add("tool: use 100 characters at most.")
	}
	if len(in.Files) == 0 {
		errs.add("files: the save has no file.")
	}
	paths := map[string]bool{}
	for i := range in.Files {
		f := &in.Files[i]
		where := fmt.Sprintf("files[%d]", i)
		var ok bool
		if f.Path, ok = cleanPath(f.Path); !ok {
			errs.add("%s: %q is not a path of the repository (relative, with \"/\").", where, f.Path)
		} else if paths[f.Path] {
			errs.add("%s: the file %s is in the save two times.", where, f.Path)
		}
		paths[f.Path] = true
		f.SHA = checkGitHash(&errs, where, "sha (the git blob hash of the file)", f.SHA)
	}
	if in.Replace == "list" && len(in.Units) > 0 {
		errs.add(`units: a save with replace "list" has files only. Send the units with replace "files".`)
	}
	if in.Replace != "cases" && len(in.Ran) > 0 {
		errs.add(`ran: only a save with replace "cases" names more cases in ran.`)
	}
	if in.Replace != "parts" && len(in.Remove) > 0 {
		errs.add(`remove: only a save with replace "parts" removes units.`)
	}
	if in.Replace == "parts" && len(in.Units) == 0 && len(in.Remove) == 0 {
		errs.add(`units: a save with replace "parts" has at least one unit or one entry in remove.`)
	}

	cr, err := newCaseResolver(ctx, s.pool, p)
	if err != nil {
		fail(w, r, err)
		return
	}
	units := make([]unitIn, 0, len(in.Units))
	hashes := map[[2]string]bool{}
	for i, u := range in.Units {
		where := fmt.Sprintf("units[%d]", i)
		x := unitIn{file: u.File, hash: strings.TrimSpace(u.Hash), symbol: strings.TrimSpace(u.Symbol), note: strings.TrimSpace(u.Note), decision: u.Decision}
		if u.File < 0 || u.File >= len(in.Files) {
			errs.add("%s: file %d is not in files.", where, u.File)
			continue
		}
		if !unitHashRe.MatchString(x.hash) {
			errs.add("%s: the hash %q must have 1 to 128 letters, digits or the signs : _ + / = . and -.", where, x.hash)
		}
		key := [2]string{in.Files[u.File].Path, x.hash}
		if hashes[key] {
			errs.add("%s: the file %s has two units with the hash %s. Make the hash of each unit of a file different.", where, key[0], x.hash)
		}
		hashes[key] = true
		var lerr error
		if _, x.lines, x.count, lerr = parseRanges(u.Range); lerr != nil {
			errs.add("%s: the lines %q are not valid (%v). Write them as \"120-148\" or \"3-5,9\".", where, u.Range, lerr)
		}
		if len(x.symbol) > 300 {
			errs.add("%s: the symbol has more than 300 characters.", where)
		}
		if len(x.note) > 500 {
			errs.add("%s: the note has more than 500 characters.", where)
		}
		if !slices.Contains([]string{"", "library", "unused"}, x.decision) {
			errs.add(`%s: the decision must be "", "library" or "unused".`, where)
		}
		if x.decision != "" && len(u.Cases) > 0 {
			errs.add("%s: a unit has cases or a decision, not both.", where)
		}
		if in.Replace == "cases" && (x.decision != "" || x.note != "") {
			errs.add(`%s: a save with replace "cases" changes links only. Send the decision and the note with replace "files".`, where)
		}
		seen := map[int64]bool{}
		addCase := func(c *mapCase) {
			if c != nil && !seen[c.id] {
				seen[c.id] = true
				x.cases = append(x.cases, c)
			}
		}
		for _, ref := range u.Cases {
			addCase(cr.ref(&errs, where, ref))
		}
		units = append(units, x)
	}
	// The units that a save with replace "parts" removes, by file.
	remove := make([][]string, len(in.Files))
	removeSet := map[[2]string]bool{}
	for i, u := range in.Remove {
		where := fmt.Sprintf("remove[%d]", i)
		hash := strings.TrimSpace(u.Hash)
		if u.File < 0 || u.File >= len(in.Files) {
			errs.add("%s: file %d is not in files.", where, u.File)
			continue
		}
		if !unitHashRe.MatchString(hash) {
			errs.add("%s: the hash %q must have 1 to 128 letters, digits or the signs : _ + / = . and -.", where, hash)
			continue
		}
		if hashes[[2]string{in.Files[u.File].Path, hash}] {
			errs.add("%s: the unit %s of %s is in units and in remove. Send it in one of them.", where, hash, in.Files[u.File].Path)
			continue
		}
		if key := [2]string{in.Files[u.File].Path, hash}; !removeSet[key] {
			removeSet[key] = true
			remove[u.File] = append(remove[u.File], hash)
		}
	}
	// The cases of a save with replace "cases": their old links go.
	ran := map[int64]*mapCase{}
	for _, ref := range in.Ran {
		if c := cr.ref(&errs, "ran", ref); c != nil {
			ran[c.id] = c
		}
	}
	for _, u := range units {
		for _, c := range u.cases {
			ran[c.id] = c
		}
	}
	if in.Replace == "cases" && len(ran) == 0 && len(errs) == 0 {
		errs.add(`ran: a save with replace "cases" names at least one case, in ran or in the units.`)
	}
	if err := errs.err("map", "map"); err != nil {
		respondErr(w, r, err)
		return
	}

	out := api.CodeMapSaved{Skipped: cr.skipped}
	if out.Skipped == nil {
		out.Skipped = []api.CodeMapSkip{}
	}
	me := currentUser(r).ID
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.pool.TxLock(ctx, tx, codeMapLock(p.ID)); err != nil {
			return err
		}
		fileIDs := make([]int64, len(in.Files))
		switch in.Replace {
		case "list":
			if err := saveMapList(ctx, tx, p.ID, in, fileIDs); err != nil {
				return err
			}
		case "files":
			for i, f := range in.Files {
				if err := tx.QueryRow(ctx, `
					insert into code_map_files (project_id, path, sha, commit_sha, state, updated_at)
					values ($1, $2, $3, $4, 'current', now())
					on conflict (project_id, path) do update
					set sha = excluded.sha, commit_sha = excluded.commit_sha, state = 'current', updated_at = now()
					returning id`, p.ID, f.Path, f.SHA, in.Commit).Scan(&fileIDs[i]); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `delete from code_units where file_id = $1`, fileIDs[i]); err != nil {
					return err
				}
			}
		case "parts":
			if err := storedMapFiles(ctx, tx, p.ID, in, fileIDs, true); err != nil {
				return err
			}
			// A unit of the save replaces the unit with its hash, so its old
			// links, decision and note go with it.
			sent := make([][]string, len(in.Files))
			for _, u := range units {
				sent[u.file] = append(sent[u.file], u.hash)
			}
			for i := range in.Files {
				if len(remove[i]) > 0 {
					tag, err := tx.Exec(ctx, `delete from code_units where file_id = $1 and hash = any($2)`, fileIDs[i], remove[i])
					if err != nil {
						return err
					}
					out.Removed += int(tag.RowsAffected())
				}
				if len(sent[i]) > 0 {
					if _, err := tx.Exec(ctx, `delete from code_units where file_id = $1 and hash = any($2)`, fileIDs[i], sent[i]); err != nil {
						return err
					}
				}
			}
		case "cases":
			if err := storedMapFiles(ctx, tx, p.ID, in, fileIDs, false); err != nil {
				return err
			}
			ids := make([]int64, 0, len(ran))
			for id := range ran {
				ids = append(ids, id)
			}
			if _, err := tx.Exec(ctx, `
				delete from code_unit_cases where case_id = any($1) and unit_id in (
					select u.id from code_units u join code_map_files f on f.id = u.file_id
					where f.project_id = $2)`, ids, p.ID); err != nil {
				return err
			}
		}
		for _, u := range units {
			if in.Replace == "cases" && len(u.cases) > 0 {
				// A library or unused unit does not count, so a link to it would show in
				// the Code tab of the case and not in the totals.
				var decision string
				err := tx.QueryRow(ctx, `select decision from code_units where file_id = $1 and hash = $2`, fileIDs[u.file], u.hash).Scan(&decision)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if decision != "" {
					return errField("map", fmt.Sprintf("The unit %q of %s has the decision %q, so it cannot have cases. Send it with replace \"files\", with cases and no decision.",
						u.hash, in.Files[u.file].Path, decision))
				}
			}
			var unitID int64
			if err := tx.QueryRow(ctx, `
				insert into code_units (file_id, hash, symbol, lines, line_count, commit_sha, decision, note, state)
				values ($1, $2, $3, $4, $5, $6, $7, $8, 'current')
				on conflict (file_id, hash) do update
				set symbol = excluded.symbol, lines = excluded.lines, line_count = excluded.line_count,
				    commit_sha = excluded.commit_sha, state = 'current'
				returning id`, fileIDs[u.file], u.hash, u.symbol, u.lines, u.count, in.Commit, u.decision, u.note).Scan(&unitID); err != nil {
				return err
			}
			for _, c := range u.cases {
				var version *int64
				if c.version != 0 {
					version = &c.version
				}
				if _, err := tx.Exec(ctx, `
					insert into code_unit_cases (unit_id, case_id, version_id) values ($1, $2, $3)
					on conflict (unit_id, case_id) do update set version_id = excluded.version_id`, unitID, c.id, version); err != nil {
					return err
				}
				out.Links++
			}
		}
		out.Files, out.Units = len(in.Files), len(units)
		if _, err := tx.Exec(ctx, `
			insert into code_map_uploads (project_id, kind, replace_mode, commit_sha, tool, user_id, files, units, links, removed)
			values ($1, 'save', $2, $3, $4, $5, $6, $7, $8, $9)`,
			p.ID, in.Replace, in.Commit, in.Tool, me, out.Files, out.Units, out.Links, out.Removed); err != nil {
			return err
		}
		removed := ""
		if in.Replace == "parts" {
			removed = fmt.Sprintf(", %d %s removed", out.Removed, plural(out.Removed, "unit", "units"))
		}
		logActivity(ctx, tx, &p.ID, &me, fmt.Sprintf("Saved the code map: %d %s, %d %s, %d %s%s",
			out.Files, plural(out.Files, "file", "files"), out.Units, plural(out.Units, "unit", "units"),
			out.Links, plural(out.Links, "link to a case", "links to cases"), removed))
		return nil
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// storedMapFiles finds the files of a save that changes some units only
// (replace "cases" or "parts"). The units of a file are for its stored hash,
// so a file with another hash is refused, and so is a file that is gone: its
// units do not count. With needUnits (replace "parts"), a file with no units
// is refused: some of its units only would hide the others from the case
// gap. Else a new file is added.
func storedMapFiles(ctx context.Context, tx pgx.Tx, projectID int64, in api.CodeMapSave, fileIDs []int64, needUnits bool) error {
	for i, f := range in.Files {
		var sha, state string
		var hasUnits bool
		err := tx.QueryRow(ctx, `
			select id, sha, state, exists(select 1 from code_units u where u.file_id = f.id)
			from code_map_files f where project_id = $1 and path = $2`,
			projectID, f.Path).Scan(&fileIDs[i], &sha, &state, &hasUnits)
		switch {
		case err != nil && !errors.Is(err, pgx.ErrNoRows):
			return err
		case needUnits && !hasUnits: // also a new file
			return errField("files", fmt.Sprintf("The file %s has no units in the map yet. Send all its units with replace \"files\".", f.Path))
		case errors.Is(err, pgx.ErrNoRows):
			if err := tx.QueryRow(ctx, `
				insert into code_map_files (project_id, path, sha, commit_sha) values ($1, $2, $3, $4)
				returning id`, projectID, f.Path, f.SHA, in.Commit).Scan(&fileIDs[i]); err != nil {
				return err
			}
		case state == "gone":
			return errField("files", fmt.Sprintf("The file %s is not on the branch, so its units do not count. When the file is back, send a check of it first.", f.Path))
		case sha != f.SHA:
			return errField("files", fmt.Sprintf("The file %s changed since the map has it. Send a check of the file first, or a save with replace \"files\".", f.Path))
		}
	}
	return nil
}

// saveMapList makes the list of files of the map the list of the save. A
// file that stays keeps its units: when its hash is new, it waits for a check.
func saveMapList(ctx context.Context, tx pgx.Tx, projectID int64, in api.CodeMapSave, fileIDs []int64) error {
	paths := make([]string, len(in.Files))
	for i, f := range in.Files {
		paths[i] = f.Path
		var id int64
		var sha string
		err := tx.QueryRow(ctx, `select id, sha from code_map_files where project_id = $1 and path = $2`,
			projectID, f.Path).Scan(&id, &sha)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			err = tx.QueryRow(ctx, `
				insert into code_map_files (project_id, path, sha, commit_sha) values ($1, $2, $3, $4)
				returning id`, projectID, f.Path, f.SHA, in.Commit).Scan(&id)
		case err == nil:
			// The units are for the stored hash. A new hash waits for a check;
			// a file with no unit takes the new hash at once.
			_, err = tx.Exec(ctx, `
				update code_map_files set
				  state = case when sha = $2 then 'current'
				               when exists(select 1 from code_units where file_id = $1) then 'changed' else 'current' end,
				  commit_sha = case when exists(select 1 from code_units where file_id = $1) then commit_sha else $3 end,
				  sha = case when exists(select 1 from code_units where file_id = $1) then sha else $2 end,
				  updated_at = now()
				where id = $1`, id, f.SHA, in.Commit)
		}
		if err != nil {
			return err
		}
		fileIDs[i] = id
	}
	_, err := tx.Exec(ctx, `delete from code_map_files where project_id = $1 and not (path = any($2))`,
		projectID, paths)
	return err
}

func codeMapLock(projectID int64) string { return "code-map-" + strconv.FormatInt(projectID, 10) }

// ---- check -----------------------------------------------------------------------

// storedUnit is a unit as a check reads it.
type storedUnit struct {
	id, fileID   int64
	hash, symbol string
	lines        string
	count        int
	commit       string
	state        string
	decision     string
	note         string
}

func (s *Server) checkCodeMapFiles(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	ctx := r.Context()
	var in api.CodeMapCheck
	if !readJSON(w, r, &in) {
		return
	}
	var errs problems
	in.Commit = checkGitHash(&errs, "commit", "commit", in.Commit)
	if len(in.Files) == 0 {
		errs.add("files: the check has no file.")
	}
	type checkUnit struct {
		api.CodeCheckUnit
		count int
	}
	units := make([][]checkUnit, len(in.Files))
	paths := map[string]bool{}
	for i := range in.Files {
		f := &in.Files[i]
		where := fmt.Sprintf("files[%d]", i)
		var ok bool
		if f.Path, ok = cleanPath(f.Path); !ok {
			errs.add("%s: %q is not a path of the repository (relative, with \"/\").", where, f.Path)
		} else if paths[f.Path] {
			errs.add("%s: the file %s is in the check two times.", where, f.Path)
		}
		paths[f.Path] = true
		f.SHA = checkGitHash(&errs, where, "sha (the git blob hash of the file)", f.SHA)
		hashes := map[string]bool{}
		for j, u := range f.Units {
			uw := fmt.Sprintf("%s.units[%d]", where, j)
			u.Hash, u.Symbol = strings.TrimSpace(u.Hash), strings.TrimSpace(u.Symbol)
			if !unitHashRe.MatchString(u.Hash) {
				errs.add("%s: the hash %q must have 1 to 128 letters, digits or the signs : _ + / = . and -.", uw, u.Hash)
			} else if hashes[u.Hash] {
				errs.add("%s: the file has two units with the hash %s.", uw, u.Hash)
			}
			hashes[u.Hash] = true
			var count int
			var lerr error
			if _, u.Range, count, lerr = parseRanges(u.Range); lerr != nil {
				errs.add("%s: the lines are not valid (%v). Write them as \"120-148\" or \"3-5,9\".", uw, lerr)
			}
			if len(u.Symbol) > 300 {
				errs.add("%s: the symbol has more than 300 characters.", uw)
			}
			units[i] = append(units[i], checkUnit{u, count})
		}
	}
	if err := errs.err("files", "check"); err != nil {
		respondErr(w, r, err)
		return
	}

	out := api.CodeMapChecked{Files: []api.CodeCheckResult{}}
	me := currentUser(r).ID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.pool.TxLock(ctx, tx, codeMapLock(p.ID)); err != nil {
			return err
		}
		// The units of the files that are gone, by hash: a unit with the same
		// hash in a checked file moved there. A file of this check is not gone
		// any more, so its units stay where they are. Two gone units with one
		// hash are not moved: testgem cannot know which one moved.
		gone := map[string][]storedUnit{}
		checked := make([]string, len(in.Files))
		for i, f := range in.Files {
			checked[i] = f.Path
		}
		rows, err := tx.Query(ctx, `
			select u.id, u.file_id, u.hash from code_units u join code_map_files f on f.id = u.file_id
			where f.project_id = $1 and f.state = 'gone' and not f.path = any($2)`, p.ID, checked)
		if err != nil {
			return err
		}
		for rows.Next() {
			var u storedUnit
			if err := rows.Scan(&u.id, &u.fileID, &u.hash); err != nil {
				rows.Close()
				return err
			}
			gone[u.hash] = append(gone[u.hash], u)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for i, f := range in.Files {
			res := api.CodeCheckResult{Path: f.Path, New: []api.CodeCheckUnit{}, Changed: []api.CodeUnitView{}}
			inCheck := map[string]checkUnit{}
			for _, u := range units[i] {
				inCheck[u.Hash] = u
			}
			have := map[string]bool{} // hashes that the map has in this file after the check
			var fileID int64
			err := tx.QueryRow(ctx, `select id from code_map_files where project_id = $1 and path = $2`, p.ID, f.Path).Scan(&fileID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			stored := []storedUnit{}
			if fileID != 0 {
				if stored, err = fileUnits(ctx, tx, fileID); err != nil {
					return err
				}
			}
			for _, u := range stored {
				if c, ok := inCheck[u.hash]; ok {
					if _, err := tx.Exec(ctx, `update code_units set symbol = $2, lines = $3, line_count = $4, commit_sha = $5, state = 'current' where id = $1`,
						u.id, c.Symbol, c.Range, c.count, in.Commit); err != nil {
						return err
					}
					res.Kept++
					have[u.hash] = true
					continue
				}
				if u.state != "changed" {
					if _, err := tx.Exec(ctx, `update code_units set state = 'changed' where id = $1`, u.id); err != nil {
						return err
					}
				}
				view := u.view(f.Path, "current", p.RepoURL)
				view.State = "changed"
				res.Changed = append(res.Changed, view)
			}
			// Units that moved here from a file that is gone.
			for _, u := range units[i] {
				// A hash that the file has is kept above, so it never moves.
				if len(gone[u.Hash]) != 1 || have[u.Hash] {
					continue
				}
				g := gone[u.Hash][0]
				if fileID == 0 {
					if err := tx.QueryRow(ctx, `
						insert into code_map_files (project_id, path, sha, commit_sha) values ($1, $2, $3, $4)
						returning id`, p.ID, f.Path, f.SHA, in.Commit).Scan(&fileID); err != nil {
						return err
					}
				}
				if _, err := tx.Exec(ctx, `
					update code_units set file_id = $2, symbol = $3, lines = $4, line_count = $5, commit_sha = $6, state = 'current'
					where id = $1`, g.id, fileID, u.Symbol, u.Range, u.count, in.Commit); err != nil {
					return err
				}
				delete(gone, u.Hash)
				res.Moved++
				have[u.Hash] = true
			}
			if fileID != 0 {
				res.Mapped = true
				if _, err := tx.Exec(ctx, `update code_map_files set sha = $2, commit_sha = $3, state = 'current', updated_at = now() where id = $1`,
					fileID, f.SHA, in.Commit); err != nil {
					return err
				}
			}
			for _, u := range units[i] {
				if !have[u.Hash] {
					res.New = append(res.New, u.CodeCheckUnit)
				}
			}
			if len(res.Changed) > 0 {
				if err := addUnitCases(ctx, tx, p.ID, res.Changed); err != nil {
					return err
				}
			}
			out.Files = append(out.Files, res)
		}
		_, err = tx.Exec(ctx, `
			insert into code_map_uploads (project_id, kind, commit_sha, user_id, files) values ($1, 'check', $2, $3, $4)`,
			p.ID, in.Commit, me, len(in.Files))
		return err
	})
	if err != nil {
		respondErr(w, r, err)
		return
	}
	if err := s.scrubUnitViews(ctx, r, p.ID, func(f func(*api.CodeUnitView)) {
		for i := range out.Files {
			for j := range out.Files[i].Changed {
				f(&out.Files[i].Changed[j])
			}
		}
	}); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func fileUnits(ctx context.Context, q querier, fileID int64) ([]storedUnit, error) {
	rows, err := q.Query(ctx, `
		select id, file_id, hash, symbol, lines, line_count, commit_sha, state, decision, note
		from code_units where file_id = $1 order by id`, fileID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (storedUnit, error) {
		var u storedUnit
		err := row.Scan(&u.id, &u.fileID, &u.hash, &u.symbol, &u.lines, &u.count, &u.commit, &u.state, &u.decision, &u.note)
		return u, err
	})
}

func (u storedUnit) view(path, fileState, repoURL string) api.CodeUnitView {
	return api.CodeUnitView{Path: path, Hash: u.hash, Symbol: u.symbol, Range: u.lines, LineCount: u.count,
		Commit: u.commit, Decision: u.decision, Note: u.note, State: u.state, FileState: fileState,
		Cases: []api.CodeUnitCase{}, URL: githubLinesURL(repoURL, u.commit, path, u.lines)}
}

// addUnitCases fills the cases of each view, from the unit with the same path
// and hash.
func addUnitCases(ctx context.Context, q querier, projectID int64, views []api.CodeUnitView) error {
	if len(views) == 0 {
		return nil
	}
	type key struct{ path, hash string }
	at := map[key][]int{}
	paths := []string{}
	for i, v := range views {
		k := key{v.Path, v.Hash}
		at[k] = append(at[k], i)
		if !slices.Contains(paths, v.Path) {
			paths = append(paths, v.Path)
		}
	}
	rows, err := q.Query(ctx, `
		select f.path, u.hash, c.number, v.title,
		       l.version_id is not null and l.version_id <> c.current_version_id
		from code_unit_cases l
		join code_units u on u.id = l.unit_id
		join code_map_files f on f.id = u.file_id
		join test_cases c on c.id = l.case_id
		join case_versions v on v.id = c.current_version_id
		where f.project_id = $1 and f.path = any($2) and c.review_state = 'accepted' and c.archived_at is null
		order by c.number`, projectID, paths)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k key
		var c api.CodeUnitCase
		if err := rows.Scan(&k.path, &k.hash, &c.Number, &c.Title, &c.CaseChanged); err != nil {
			return err
		}
		for _, i := range at[k] {
			views[i].Cases = append(views[i].Cases, c)
		}
	}
	return rows.Err()
}

// scrubUnitViews takes the secret test data values out of the notes and the
// case titles for a member who must not read them (each calls f once).
func (s *Server) scrubUnitViews(ctx context.Context, r *http.Request, projectID int64, each func(func(*api.CodeUnitView))) error {
	if !hideSecrets(ctx, currentUser(r).Role) {
		return nil
	}
	secrets, err := s.secretValues(ctx, projectID)
	if err != nil || len(secrets) == 0 {
		return err
	}
	each(func(v *api.CodeUnitView) {
		v.Note = scrub(v.Note, secrets)
		for i := range v.Cases {
			v.Cases[i].Title = scrub(v.Cases[i].Title, secrets)
		}
	})
	return nil
}

// ---- sync ------------------------------------------------------------------------

// checkCodeMap compares the files of the map with the list of files of the
// branch: a new hash makes a file "changed", a file that is not in the list
// is "gone", and a file with the hash of the map is "current" again. It
// costs no GitHub call: the sync read the list already. The caller reads the
// list before; the writes are short.
func (s *Server) checkCodeMap(ctx context.Context, projectID int64, tree []github.TreeEntry, truncated bool) ([]string, error) {
	type mapFile struct {
		id               int64
		path, sha, state string
		hasUnits         bool
	}
	rows, err := s.pool.Query(ctx, `
		select id, path, sha, state, exists(select 1 from code_units u where u.file_id = f.id)
		from code_map_files f where project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	files, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mapFile, error) {
		var f mapFile
		err := row.Scan(&f.id, &f.path, &f.sha, &f.state, &f.hasUnits)
		return f, err
	})
	if err != nil || len(files) == 0 {
		return nil, err
	}
	if afterCodeMapRead != nil {
		if err := afterCodeMapRead(); err != nil {
			return nil, err
		}
	}
	if truncated {
		return []string{"The repository is too big for one list of files, so testgem did not check the files of the code map."}, nil
	}
	inTree := map[string]string{}
	for _, e := range tree {
		inTree[e.Path] = e.SHA
	}
	changed, gone := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		sha, ok := inTree[f.path]
		if ok && !f.hasUnits {
			// A file with no unit has nothing to check: it takes the new hash.
			if sha != f.sha || f.state != "current" {
				if _, err := s.pool.Exec(ctx, `
					update code_map_files set sha = $3, state = 'current', updated_at = now() where id = $1 and sha = $2`,
					f.id, f.sha, sha); err != nil {
					return nil, err
				}
			}
			continue
		}
		state := "gone"
		switch {
		case ok && sha == f.sha:
			state = "current"
		case ok:
			state = "changed"
		}
		if state == f.state {
			continue
		}
		// The map tool can check the file between the read above and this
		// update. Then the stored hash is new, and the state of the check stays.
		tag, err := s.pool.Exec(ctx, `update code_map_files set state = $2, updated_at = now() where id = $1 and sha = $3 and state <> $2`, f.id, state, f.sha)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		// A file with no unit that is gone needs no work, so it gets no message.
		switch {
		case state == "changed":
			changed[f.path] = true
		case state == "gone" && f.hasUnits:
			gone[f.path] = true
		}
	}
	msgs := []string{}
	if n := len(changed); n > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s of the code map changed on GitHub. Run the code map tool to check %s.",
			n, plural(n, "file", "files"), plural(n, "it", "them")))
	}
	if n := len(gone); n > 0 {
		msgs = append(msgs, fmt.Sprintf("%d %s of the code map %s not on the branch any more.", n, plural(n, "file", "files"), plural(n, "is", "are")))
	}
	return msgs, nil
}

// afterCodeMapRead runs in the sync after it reads the files of the map, in
// tests only: a test can change the map at that moment, or make the check fail.
var afterCodeMapRead func() error

// hasCodeMap says if the project has a map.
func hasCodeMap(ctx context.Context, q querier, projectID int64) (bool, error) {
	var has bool
	err := q.QueryRow(ctx, `select exists(select 1 from code_map_files where project_id = $1)`, projectID).Scan(&has)
	return has, err
}
