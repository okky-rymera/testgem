package server

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// The photo of a member ("Change photo" in "Your settings"). A member sets
// the own photo only. Each signed-in member can see the photo of each member,
// as each member can see the list of members.

// maxPhoto is the largest photo, in bytes.
const maxPhoto = 1 << 20

// photoTypes are the picture types that a photo can have. The type comes from
// the bytes of the file, never from what the browser says.
var photoTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// photoSQL gives the address of the photo of the user row "u", or an empty
// text. The address changes with each new photo, so a browser can keep it.
// The time is a whole millisecond (savePhoto), so round gives it exactly on
// both databases (the epoch of SQLite comes from a fraction of a day).
const photoSQL = `coalesce('/api/users/' || u.id || '/photo?v=' || round(extract(epoch from u.photo_at) * 1000)::bigint, '')`

func (s *Server) putPhoto(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxPhoto+64<<10) // the form adds a little to the file
	file, _, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "This picture is too large. The limit is 1 MB.")
			return
		}
		if lateBody(r, err) {
			slowBody(w)
			return
		}
		writeError(w, http.StatusBadRequest, "The request has no file.")
		return
	}
	defer file.Close()
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPhoto+1))
	if err != nil {
		fail(w, r, err)
		return
	}
	if len(data) > maxPhoto {
		writeError(w, http.StatusRequestEntityTooLarge, "This picture is too large. The limit is 1 MB.")
		return
	}
	kind := http.DetectContentType(data)
	if !slices.Contains(photoTypes, kind) {
		writeError(w, http.StatusUnsupportedMediaType, "Use a PNG, JPEG, GIF or WebP picture.")
		return
	}
	// The address of the photo holds the time of the save in milliseconds
	// (photoSQL). A second save in the same millisecond must get another
	// address, or the browser keeps the old picture. SQLite stores
	// milliseconds only, so this happens there in a quick test too.
	at := time.Now().Truncate(time.Millisecond)
	var old *time.Time
	if err := s.pool.QueryRow(r.Context(), `select photo_at from users where id = $1`, me.ID).Scan(&old); err != nil {
		fail(w, r, err)
		return
	}
	if old != nil && !at.Truncate(time.Millisecond).After(old.Truncate(time.Millisecond)) {
		at = old.Truncate(time.Millisecond).Add(time.Millisecond)
	}
	err = s.pool.QueryRow(r.Context(), `
		update users u set photo = $2, photo_type = $3, photo_at = $4 where u.id = $1 returning `+photoSQL,
		me.ID, data, kind, at).Scan(&me.Photo)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, me)
}

func (s *Server) deletePhoto(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	if _, err := s.pool.Exec(r.Context(), `update users set photo = null, photo_type = '', photo_at = null where id = $1`, me.ID); err != nil {
		fail(w, r, err)
		return
	}
	me.Photo = ""
	writeJSON(w, http.StatusOK, me)
}

func (s *Server) getPhoto(w http.ResponseWriter, r *http.Request) {
	id, _ := pathInt(r, "id")
	var data []byte
	var kind string
	err := s.pool.QueryRow(r.Context(), `select photo, photo_type from users where id = $1 and photo is not null`, id).Scan(&data, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "This member has no photo.")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	// The browser must show the bytes as the picture type that testgem found, and as nothing else.
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
