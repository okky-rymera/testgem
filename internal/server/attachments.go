package server

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

const maxAttachment = 100 << 20 // 100 MB

// Kinds of files that a result can have. The browser shows images and videos
// in the page; it downloads all other files.
var attachmentTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"video/mp4": true, "video/webm": true, "video/quicktime": true,
	"text/plain": true, "application/zip": true, "application/json": true, "text/markdown": true,
}

func (s *Server) attachmentPath(id string) string {
	return filepath.Join(s.cfg.DataDir, "attachments", id)
}

// postAttachment adds a file to a result. The body is a form with one field
// "file". A member and the Playwright reporter both use it.
func (s *Server) postAttachment(w http.ResponseWriter, r *http.Request) {
	p := currentProject(r)
	number, _ := pathInt(r, "number")
	resultID, _ := pathInt(r, "result")
	var ok bool
	if err := s.pool.QueryRow(r.Context(), `
		select exists(select 1 from run_results rr join run_items i on i.id = rr.run_item_id join runs x on x.id = i.run_id
		              where rr.id = $3 and x.project_id = $1 and x.number = $2)`, p.ID, number, resultID).Scan(&ok); err != nil {
		fail(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "No such result.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachment+1<<20)
	file, head, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "This file is too large. The limit is 100 MB.")
			return
		}
		writeError(w, http.StatusBadRequest, "The request has no file.")
		return
	}
	defer file.Close()
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	ctype, _, _ := mime.ParseMediaType(head.Header.Get("Content-Type"))
	if !attachmentTypes[ctype] {
		// The browser does not always know the type. Use the file name.
		ctype, _, _ = mime.ParseMediaType(mime.TypeByExtension(strings.ToLower(filepath.Ext(head.Filename))))
	}
	if !attachmentTypes[ctype] {
		writeError(w, http.StatusUnsupportedMediaType, "testgem takes images (PNG, JPEG, GIF, WebP), videos (MP4, WebM, MOV), text files and ZIP files.")
		return
	}
	id := uuid.NewString()
	if err := os.MkdirAll(filepath.Dir(s.attachmentPath(id)), 0o700); err != nil {
		fail(w, r, err)
		return
	}
	dst, err := os.OpenFile(s.attachmentPath(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fail(w, r, err)
		return
	}
	size, err := io.Copy(dst, file)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	name := filepath.Base(strings.ReplaceAll(head.Filename, `\`, "/"))
	if err == nil {
		_, err = s.pool.Exec(r.Context(), `
			insert into run_attachments (id, result_id, name, content_type, size, created_by) values ($1, $2, $3, $4, $5, $6)`,
			id, resultID, name, ctype, size, currentUser(r).ID)
	}
	if err != nil {
		os.Remove(s.attachmentPath(id))
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, api.Attachment{ID: id, Name: name, ContentType: ctype, Size: size})
}

// getAttachment gives the file to a signed-in member.
func (s *Server) getAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusNotFound, "No such file.")
		return
	}
	var name, ctype string
	// A file of a project that the member cannot open gives the same answer as no file.
	err := s.pool.QueryRow(r.Context(), `
		select a.name, a.content_type from run_attachments a
		join run_results rr on rr.id = a.result_id join run_items i on i.id = rr.run_item_id
		join runs x on x.id = i.run_id join projects p on p.id = x.project_id
		where a.id = $1 and `+canOpen("$2"), id, currentUser(r).ID).Scan(&name, &ctype)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "No such file.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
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
	// A file from a member must never run as a page of testgem.
	show := "attachment"
	if strings.HasPrefix(ctype, "image/") || strings.HasPrefix(ctype, "video/") {
		show = "inline"
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(show, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// "sandbox" stops scripts. The rest lets the viewer of the browser show
	// the image or the video itself, and nothing else.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusNotFound, "No such file.")
		return
	}
	// This route is not inside a project route, so it checks the project here:
	// the member must be able to open the project, with a role that can write.
	me := currentUser(r)
	var projectID int64
	var visibility string
	err := s.pool.QueryRow(r.Context(), `
		select p.id, p.visibility from run_attachments a
		join run_results rr on rr.id = a.result_id join run_items i on i.id = rr.run_item_id
		join runs x on x.id = i.run_id join projects p on p.id = x.project_id where a.id = $1`, id).Scan(&projectID, &visibility)
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent) // gone already
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	role, ok, err := roleIn(r.Context(), s.pool, me, projectID, visibility)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "No such file.")
		return
	}
	if role == api.RoleViewer {
		writeError(w, http.StatusForbidden, "Your role does not allow this.")
		return
	}
	tag, err := s.pool.Exec(r.Context(), `delete from run_attachments where id = $1`, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	if tag.RowsAffected() > 0 {
		os.Remove(s.attachmentPath(id))
	}
	w.WriteHeader(http.StatusNoContent)
}

// removeFiles deletes the files of attachments. Call it with the IDs that a
// delete of runs or a project gave back.
func (s *Server) removeFiles(ids []string) {
	for _, id := range ids {
		if err := os.Remove(s.attachmentPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("remove attachment file", "id", id, "err", err)
		}
	}
}
