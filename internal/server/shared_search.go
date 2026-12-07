package server

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// The search of the picker "Insert shared steps" (case editor, setup steps of
// a precondition, "Edit first").

// searchShared finds shared steps by their ID, their title and the text of
// their lines, 25 at a time (?limit= up to 100, ?offset=), with the lines of
// each one and the count of all matches. The ID match comes first, then the
// title matches, then the line matches, each in the order of the numbers.
// ?folder= is a folder ID or "none". A parameter default is never searched:
// it can be secret. Over MCP the search reads the text that the tool gets,
// with "[secret]" in place of each secret value, so that a tool cannot test a
// guess of a secret value.
//
// The match is in Go, not in SQL: the lines are a JSON list, and the two
// databases cannot search inside it in the same way. A project has some
// hundreds of shared steps at most, so one read of their current versions is
// small.
func (s *Server) searchShared(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	q := r.URL.Query()
	where := "x.project_id = $1 and x.archived_at is null"
	args := []any{p.ID}
	switch f := q.Get("folder"); f {
	case "":
	case "none":
		where += " and x.folder_id is null"
	default:
		id, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			respondErr(w, r, errField("folder", `Give the ID of a folder, or "none" for the shared steps with no folder.`))
			return
		}
		where += " and x.folder_id = $2"
		args = append(args, id)
	}
	limit, offset := 25, 0
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		limit = min(n, 100)
	}
	if n, err := strconv.Atoi(q.Get("offset")); err == nil && n > 0 {
		offset = n
	}

	rows, err := s.pool.Query(r.Context(), `
		select x.id, x.number, x.folder_id, v.title, v.version, v.steps, v.params
		from shared_steps x join shared_step_versions v on v.id = x.current_version_id
		where `+where+` order by x.number`, args...)
	if err != nil {
		fail(w, r, err)
		return
	}
	type hit struct {
		id   int64
		rank int // 0: the ID, 1: the title, 2: a line
		api.SharedPick
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hit, error) {
		var h hit
		err := row.Scan(&h.id, &h.Number, &h.FolderID, &h.Title, &h.Version, &h.Steps, &h.Params)
		return h, err
	})
	if err != nil {
		fail(w, r, err)
		return
	}

	// Over MCP, the secret values are "[secret]" in the text that the tool
	// gets (scrubJSON), so the search reads the same text.
	var secrets []string
	if fromMCP(r.Context()) != nil {
		if secrets, err = s.secretValues(r.Context(), p.ID); err != nil {
			fail(w, r, err)
			return
		}
	}
	words := func(t string) string { return plainWords(scrub(t, secrets)) }
	text := plainWords(q.Get("q"))
	number := sharedNumberIn(q.Get("q"), append([]string{p.Key}, p.OldKeys...))
	hits := []hit{}
	for _, h := range all {
		switch {
		case text == "":
		case h.Number == number:
		case strings.Contains(words(h.Title), text):
			h.rank = 1
		default:
			h.rank = 2
			for j, l := range h.Steps {
				if strings.Contains(words(l.Action), text) || strings.Contains(words(l.Expected), text) {
					h.MatchStep = j + 1
					break
				}
			}
			if h.MatchStep == 0 {
				continue
			}
		}
		hits = append(hits, h)
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return a.rank - b.rank })

	out := api.SharedPickList{Shared: []api.SharedPick{}, Total: len(hits)}
	page := hits[min(offset, len(hits)):min(offset+limit, len(hits))]
	if len(page) == 0 {
		writeJSON(w, http.StatusOK, out)
		return
	}
	// "Used in" for this part only: it is a count over the cases.
	ids := make([]int64, len(page))
	for i, h := range page {
		ids[i] = h.id
	}
	rows, err = s.pool.Query(r.Context(), `select x.id, `+usedIn+` from shared_steps x where x.id = any($1)`, ids)
	if err != nil {
		fail(w, r, err)
		return
	}
	used := map[int64]int{}
	var id int64
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error { used[id] = n; return nil }); err != nil {
		fail(w, r, err)
		return
	}
	hide := hideSecrets(r.Context(), currentUser(r).Role)
	for _, h := range page {
		h.UsedIn = used[h.id]
		if hide {
			maskSharedParams(h.Params)
		}
		out.Shared = append(out.Shared, h.SharedPick)
	}
	writeJSON(w, http.StatusOK, out)
}

// plainWords makes a text ready for the search of shared steps: lower case,
// and each run of characters that are not a letter or a digit is one space.
// So "sign in" finds "Sign in" and "sign-in", and "password" finds
// "{password}".
func plainWords(s string) string {
	var b strings.Builder
	space := true
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// sharedNumberIn reads the number of a shared step from a search text:
// "CHK-S4", "S4" and "4", in any letter case, with the key of the project or
// an old key. It gives 0 when the text is not an ID: "CHK-4" is the old form
// of a case ID, so with the key the "S" must be there.
func sharedNumberIn(text string, keys []string) int {
	t := strings.ToUpper(strings.TrimSpace(text))
	withKey := false
	for _, k := range keys {
		if rest, ok := strings.CutPrefix(t, k+"-"); ok {
			t, withKey = rest, true
			break
		}
	}
	if rest, ok := strings.CutPrefix(t, "S"); ok {
		t = rest
	} else if withKey {
		return 0
	}
	// Digits only: Atoi also takes "+4" and "-4".
	if t == "" || strings.Trim(t, "0123456789") != "" {
		return 0
	}
	n, err := strconv.Atoi(t)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
