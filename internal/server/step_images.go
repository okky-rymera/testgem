package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// Step screenshots. A step of a case, a line of a shared step and a setup
// step of a precondition can have one screenshot: the picture of what the
// tester must see. In a run, a tester can add many screenshots to each step,
// for each data row: they are files of the result with a step number
// (run_attachments.step).
//
// A screenshot of a case is uploaded before the save, so the editor can show
// it. The save links it to the step and marks it "used". A picture that no
// save used goes away after a day (cleanStepImages). A used picture stays, so
// each old version and each run keeps its screenshot.

// maxStepImage is the largest step screenshot, in bytes.
const maxStepImage = 10 << 20

// stepImageTypes are the picture types of a step screenshot. The type comes
// from the bytes of the file, never from what the browser says.
var stepImageTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

const stepImageRule = "Use a PNG, JPEG, GIF or WebP picture of 10 MB or less."

// readPicture reads the field "file" of a form and checks that it is a
// picture of maxStepImage bytes or less. It writes the error itself and gives
// ok = false.
func readPicture(w http.ResponseWriter, r *http.Request) (data []byte, name, kind string, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxStepImage+1<<20) // the form adds a little to the file
	file, head, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "This picture is too large. "+stepImageRule)
			return nil, "", "", false
		}
		if lateBody(r, err) {
			slowBody(w)
			return nil, "", "", false
		}
		writeError(w, http.StatusBadRequest, "The request has no file.")
		return nil, "", "", false
	}
	defer file.Close()
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	data, err = io.ReadAll(io.LimitReader(file, maxStepImage+1))
	if err != nil {
		fail(w, r, err)
		return nil, "", "", false
	}
	if len(data) > maxStepImage {
		writeError(w, http.StatusRequestEntityTooLarge, "This picture is too large. "+stepImageRule)
		return nil, "", "", false
	}
	kind = http.DetectContentType(data)
	if !slices.Contains(stepImageTypes, kind) {
		writeError(w, http.StatusUnsupportedMediaType, "This file is not a picture. "+stepImageRule)
		return nil, "", "", false
	}
	name = filepath.Base(strings.ReplaceAll(head.Filename, `\`, "/"))
	if name == "." || name == "/" || name == "" {
		name = "screenshot"
	}
	return data, name, kind, true
}

// writeFile stores the bytes of a new file in the data folder.
func (s *Server) writeFile(id string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(s.attachmentPath(id)), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.attachmentPath(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(s.attachmentPath(id))
	}
	return err
}

// postStepImage stores a screenshot for a step of a case or of a shared step.
// It is not a part of a case until a save uses it.
func (s *Server) postStepImage(w http.ResponseWriter, r *http.Request) {
	s.storeStepImage(w, r, currentProject(r).ID, currentUser(r).ID, uuid.NewString())
}

// storeStepImage reads the picture of the form and stores it with the ID id.
// A file with that ID already there is a link that was used (409).
func (s *Server) storeStepImage(w http.ResponseWriter, r *http.Request, projectID, userID int64, id string) {
	data, name, kind, ok := readPicture(w, r)
	if !ok {
		return
	}
	if err := s.writeFile(id, data); err != nil {
		if errors.Is(err, os.ErrExist) {
			writeError(w, http.StatusConflict, linkUsed)
			return
		}
		fail(w, r, err)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		insert into step_images (id, project_id, name, content_type, size, created_by) values ($1, $2, $3, $4, $5, $6)`,
		id, projectID, name, kind, len(data), userID); err != nil {
		os.Remove(s.attachmentPath(id))
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, api.StepImage{ID: id, Name: name, ContentType: kind, Size: int64(len(data))})
}

// ---- Upload links for AI tools ----------------------------------------------
//
// An AI tool that connects over MCP sends JSON only, and a picture as text
// costs it a lot. So the tool get_screenshot_upload_link gives a one-time
// address, and the AI tool sends the file there with a command (curl). The
// API token never leaves the MCP connection, and the picture never goes
// through the text of the AI.
//
// The link holds a sealed claim (secret.Box, AES-GCM, so nobody can make or
// change one): the project, the member, the ID of the new picture and the
// end. The ID makes the link single-use: the second upload finds the file or
// the row of that ID. testgem stores nothing for a link that is not used.

// uploadLinkLife is how long an upload link works. A test changes it.
var uploadLinkLife = 15 * time.Minute

// uploadLinkPurpose marks a sealed claim as an upload link, so that no other
// sealed value of testgem passes as one.
const uploadLinkPurpose = "step-image-upload"

const (
	linkNotValid = "This upload link is not valid. Ask for a new link with get_screenshot_upload_link."
	linkExpired  = "This upload link has expired. Ask for a new link with get_screenshot_upload_link."
	linkUsed     = "This upload link was used already. Each link takes one picture: ask for a new link."
	linkNoAccess = "The member of this upload link cannot add screenshots to this project any more."
)

type uploadClaim struct {
	For     string `json:"for"`
	Project int64  `json:"p"`
	User    int64  `json:"u"`
	Image   string `json:"i"`
	Expires int64  `json:"e"` // Unix seconds
}

// postStepImageLink gives a one-time upload link for one step screenshot.
func (s *Server) postStepImageLink(w http.ResponseWriter, r *http.Request) {
	if s.box == nil {
		fail(w, r, errors.New("upload link: the server has no secret key"))
		return
	}
	end := time.Now().Add(uploadLinkLife).Truncate(time.Second)
	claim, err := json.Marshal(uploadClaim{For: uploadLinkPurpose, Project: currentProject(r).ID, User: currentUser(r).ID,
		Image: uuid.NewString(), Expires: end.Unix()})
	if err != nil {
		fail(w, r, err)
		return
	}
	sealed, err := s.box.Seal(string(claim))
	if err != nil {
		fail(w, r, err)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		fail(w, r, err)
		return
	}
	// URL-safe base64: the standard one has "+", "/" and "=".
	link := s.cfg.PublicURL + "/api/step-image-uploads/" + base64.RawURLEncoding.EncodeToString(raw)
	writeJSON(w, http.StatusCreated, api.StepImageLink{
		URL: link, ExpiresAt: end.UTC(), MaxBytes: maxStepImage,
		Command: `curl -sS -F "file=@/path/to/picture.png" '` + link + `'`,
	})
}

// readUploadLink opens the claim of an upload link. It gives the message for
// the person when the link does not work.
func (s *Server) readUploadLink(token string) (uploadClaim, int, string) {
	var c uploadClaim
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || s.box == nil {
		return c, http.StatusNotFound, linkNotValid
	}
	plain, err := s.box.Unseal(base64.StdEncoding.EncodeToString(raw))
	if err != nil || json.Unmarshal([]byte(plain), &c) != nil || c.For != uploadLinkPurpose {
		return c, http.StatusNotFound, linkNotValid
	}
	if _, err := uuid.Parse(c.Image); err != nil {
		return c, http.StatusNotFound, linkNotValid
	}
	if time.Now().Unix() >= c.Expires {
		return c, http.StatusGone, linkExpired
	}
	return c, 0, ""
}

// postStepImageUpload takes the picture of an upload link. The link is the
// sign-in: the request has no session and no API token.
func (s *Server) postStepImageUpload(w http.ResponseWriter, r *http.Request) {
	// The checks of the link come before the read of the file, so a caller
	// with no valid link cannot make the server read 10 MB.
	c, status, msg := s.readUploadLink(chi.URLParam(r, "token"))
	if status != 0 {
		writeError(w, status, msg)
		return
	}
	ctx := r.Context()
	// The member must still be able to add a screenshot: the role or the
	// access can change after the link was made.
	var u api.User
	var visibility string
	err := s.pool.QueryRow(ctx, `
		select u.id, u.role, p.visibility from users u, projects p
		where u.id = $1 and u.disabled_at is null and p.id = $2`, c.User, c.Project).Scan(&u.ID, &u.Role, &visibility)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusForbidden, linkNoAccess)
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	role, ok, err := roleIn(ctx, s.pool, &u, c.Project, visibility)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !ok || !slices.Contains([]api.Role{api.RoleAdmin, api.RoleLead, api.RoleTester}, role) {
		writeError(w, http.StatusForbidden, linkNoAccess)
		return
	}
	var used bool
	if err := s.pool.QueryRow(ctx, `select exists (select 1 from step_images where id = $1)`, c.Image).Scan(&used); err != nil {
		fail(w, r, err)
		return
	}
	if used {
		writeError(w, http.StatusConflict, linkUsed)
		return
	}
	s.storeStepImage(w, r, c.Project, c.User, c.Image)
}

// getStepImage gives the file of a step screenshot of the project.
func (s *Server) getStepImage(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusNotFound, "No such file.")
		return
	}
	var name, kind string
	err := s.pool.QueryRow(r.Context(), `select name, content_type from step_images where id = $1 and project_id = $2`,
		id, p.ID).Scan(&name, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such file.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	s.serveFile(w, r, id, name, kind)
}

// serveFile sends a stored file. A file from a member must never run as a
// page of testgem: pictures and videos show in the browser, all other files
// download.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, id, name, kind string) {
	f, err := os.Open(s.attachmentPath(id))
	if err != nil {
		writeError(w, http.StatusNotFound, "The file is not on the server any more.")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		fail(w, r, err)
		return
	}
	show := "attachment"
	if strings.HasPrefix(kind, "image/") || strings.HasPrefix(kind, "video/") {
		show = "inline"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(show, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// "sandbox" stops scripts. The rest lets the viewer of the browser show
	// the image or the video itself, and nothing else.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// cleanImage checks the screenshot of a step: it must be a screenshot of the
// project. It gives the stored name, type and size, never the ones of the
// request. where names the step in an error.
func cleanImage(ctx context.Context, q querier, projectID int64, img *api.StepImage, field, where string) (*api.StepImage, error) {
	if img == nil {
		return nil, nil
	}
	if img.ID == "" {
		return nil, nil
	}
	missing := errField(field, where+": testgem cannot find this screenshot. Add it again.")
	if _, err := uuid.Parse(img.ID); err != nil {
		return nil, missing
	}
	out := api.StepImage{ID: img.ID}
	// The lock holds the picture until the save marks it used: the cleanup of
	// unused pictures cannot delete it in the middle of the save.
	err := q.QueryRow(ctx, `select name, content_type, size from step_images where id = $1 and project_id = $2 for update`,
		img.ID, projectID).Scan(&out.Name, &out.ContentType, &out.Size)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, missing
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// imageID gives the ID of a screenshot for a column, or nil.
func imageID(img *api.StepImage) *string {
	if img == nil {
		return nil
	}
	return &img.ID
}

func sameImage(a, b *api.StepImage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ID == b.ID
}

// imageCols reads the screenshot of a step from a left join of step_images.
type imageCols struct {
	id, name, kind *string
	size           *int64
}

func (c *imageCols) dest() []any { return []any{&c.id, &c.name, &c.kind, &c.size} }

func (c *imageCols) image() *api.StepImage {
	if c.id == nil {
		return nil
	}
	img := &api.StepImage{ID: *c.id}
	if c.name != nil {
		img.Name = *c.name
	}
	if c.kind != nil {
		img.ContentType = *c.kind
	}
	if c.size != nil {
		img.Size = *c.size
	}
	return img
}

// imageSelect are the columns of imageCols, for a left join of step_images as "im".
const imageSelect = `im.id::text, im.name, im.content_type, im.size`

// stepsImageIDs gives the IDs of the screenshots of steps.
func stepsImageIDs(steps []api.Step) []string {
	out := []string{}
	for _, st := range steps {
		if st.Image != nil {
			out = append(out, st.Image.ID)
		}
	}
	return out
}

func precondsImageIDs(list []api.Precondition) []string {
	out := []string{}
	for _, p := range list {
		out = append(out, stepsImageIDs(p.Steps)...)
	}
	return out
}

func linesImageIDs(lines []api.SharedLine) []string {
	out := []string{}
	for _, l := range lines {
		if l.Image != nil {
			out = append(out, l.Image.ID)
		}
	}
	return out
}

// markImagesUsed marks the screenshots that a saved version uses, so the
// cleanup keeps them.
func markImagesUsed(ctx context.Context, tx pgx.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, id := range ids {
		b.Queue(`update step_images set used = true where id = $1 and not used`, id)
	}
	return tx.SendBatch(ctx, b).Close()
}

// keepImages gives each step with no screenshot the screenshot of an old
// step with the same action. A rewrite of the steps by the AI, by the code or
// by an outside AI tool does not know the screenshots: a step that keeps its
// action keeps its screenshot. Each old screenshot goes to one step only.
func keepImages(old, cur []api.Step) []api.Step {
	type left struct {
		action string
		img    *api.StepImage
	}
	pool := []left{}
	for _, st := range old {
		if st.Kind == api.StepInline && st.Image != nil {
			pool = append(pool, left{normText(st.Action), st.Image})
		}
	}
	if len(pool) == 0 {
		return cur
	}
	// The steps that have a screenshot already keep it, and their pictures
	// are not given a second time.
	for _, st := range cur {
		if st.Image == nil {
			continue
		}
		pool = slices.DeleteFunc(pool, func(l left) bool { return l.img.ID == st.Image.ID })
	}
	out := make([]api.Step, len(cur))
	copy(out, cur)
	for i := range out {
		st := &out[i]
		if st.Kind == api.StepShared || st.Image != nil || strings.TrimSpace(st.Action) == "" {
			continue
		}
		k := normText(st.Action)
		for j, l := range pool {
			if l.action == k {
				st.Image = l.img
				pool = slices.Delete(pool, j, j+1)
				break
			}
		}
	}
	return out
}

// keepLineImages does the same as keepImages for the lines of a shared step.
func keepLineImages(old, cur []api.SharedLine) []api.SharedLine {
	toSteps := func(l []api.SharedLine) []api.Step {
		out := make([]api.Step, len(l))
		for i, x := range l {
			out[i] = api.Step{Kind: api.StepInline, Action: x.Action, Expected: x.Expected, Image: x.Image}
		}
		return out
	}
	kept := keepImages(toSteps(old), toSteps(cur))
	out := make([]api.SharedLine, len(cur))
	for i, x := range cur {
		x.Image = kept[i].Image
		out[i] = x
	}
	return out
}

// keepPrecondImages does the same as keepImages for the setup steps of the
// preconditions with the same text.
func keepPrecondImages(old, cur []api.Precondition) []api.Precondition {
	byText := map[string][]api.Step{}
	for _, p := range old {
		k := normText(p.Text)
		byText[k] = append(byText[k], p.Steps...)
	}
	out := make([]api.Precondition, len(cur))
	for i, p := range cur {
		out[i] = api.Precondition{Text: p.Text, Steps: keepImages(byText[normText(p.Text)], p.Steps), SharedStep: p.SharedStep}
	}
	return out
}

// normText is a text with no upper case and single spaces, for a match.
func normText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// cleanStepImages deletes the screenshots that no save used after a day:
// uploads that the person did not save.
func (s *Server) cleanStepImages(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `delete from step_images where not used and created_at < now() - interval '24 hours' returning id::text`)
	if err != nil {
		slog.Warn("clean step screenshots", "err", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.Warn("clean step screenshots", "err", err)
		return
	}
	s.removeFiles(ids)
}

// stepWhere names a step in an error of a save.
func stepWhere(field string, i int) string {
	if field == "preconditions" {
		return fmt.Sprintf("Setup step %d", i+1)
	}
	return fmt.Sprintf("Step %d", i+1)
}
