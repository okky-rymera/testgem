package server

// The security headers of each answer, and the time limits of a request.
// (Items 4 and 5 of the security review of 2026-12-09.)

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// pagePolicy is the content security policy of the screens. A page of
// testgem loads its script, styles, fonts and pictures from testgem only,
// and no other site can show it in a frame. So a text that gets into a page
// as HTML by a mistake cannot load a script from another place or run one
// that is in the text.
//
// The screens need two exceptions (checked in the built files):
//   - 'unsafe-inline' for styles: React, the dialogs and the messages put
//     styles on elements and add <style> elements from code.
//   - data: for fonts and pictures: the style sheet holds one font as data.
const pagePolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; font-src 'self' data:; connect-src 'self'; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// apiPolicy is the policy of each other answer. An answer of the API is data,
// not a page: when a browser shows it as a page, it loads and runs nothing.
// A route that gives a file sets its own policy after this one (serveFile,
// getPhoto).
const apiPolicy = "default-src 'none'; frame-ancestors 'none'"

// securityHeaders puts the security headers on each answer.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// The browser uses the type that testgem gives, and never guesses one.
		h.Set("X-Content-Type-Options", "nosniff")
		// No other site shows testgem in a frame, so a hidden frame cannot
		// catch a click. frame-ancestors says the same for new browsers.
		h.Set("X-Frame-Options", "DENY")
		// A link to another site does not tell it the address of the page.
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", apiPolicy)
		next.ServeHTTP(w, r)
	})
}

// The time limits of a request. Each one limits what the other side
// controls: how slowly it sends the request and reads the answer. The work of
// the server between the two has no limit here (a sync with GitHub can take
// minutes).
const (
	// bodyWait is the longest time for the body of a request. A JSON body
	// is 4 MB at most.
	bodyWait = time.Minute
	// answerWait is the longest time for the answer, from its first byte.
	answerWait = 2 * time.Minute
	// fileWait is both limits for a route that takes or gives a file
	// (bigTransfer). A file of a result is 100 MB at most, and a Playwright
	// report 128 MB.
	fileWait = 30 * time.Minute

	// HeaderWait is the longest time for the header of a request, and
	// IdleWait the longest time that a connection with no request stays
	// open. The HTTP server of the program has these two (NewHTTPServer).
	HeaderWait = 10 * time.Second
	IdleWait   = 2 * time.Minute
)

// NewHTTPServer gives the HTTP server of the program for a handler of
// Server.Handler. A connection that sends no header in HeaderWait, or no next
// request in IdleWait, is closed. The limits for the body and the answer are
// in the handler (limitTime), because they differ for each route.
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: HeaderWait,
		IdleTimeout:       IdleWait,
	}
}

type limitKey struct{}

// transfer holds the limits of one request.
type transfer struct {
	rc       *http.ResponseController
	hasBody  bool        // the request has a body
	bodyDone atomic.Bool // the body was read to its end

	// late: the body did not arrive before its deadline.
	late atomic.Bool

	bodyWait time.Duration // the limit for a body, for restOfBody

	mu        sync.Mutex
	wait      time.Duration // the limit for the answer
	started   bool          // the answer has its first byte, and its deadline
	readUntil time.Time     // the deadline for the body
}

// readBy gives the body the deadline now + wait, when that is later than the
// deadline that it has.
func (t *transfer) readBy(wait time.Duration) {
	until := time.Now().Add(wait)
	t.mu.Lock()
	defer t.mu.Unlock()
	if until.After(t.readUntil) {
		t.readUntil = until
		_ = t.rc.SetReadDeadline(until)
	}
}

// restOfBody gives the HTTP server time to take the rest of the body off the
// connection, for a route that did not read the body to its end. The server
// does that before it sends the answer. The first deadline of the body can
// be over by then, because the route worked for longer than it. Without a
// new one, the server cannot read the rest, also when all of it is there:
// it sends the answer and then closes the connection. (Code review,
// 2026-12-09.) A body that was late keeps its end: the connection closes.
func (t *transfer) restOfBody() {
	if t.hasBody && !t.bodyDone.Load() && !t.late.Load() {
		t.readBy(t.bodyWait)
	}
}

// limitTime gives each request the limits bodyWait and answerWait. Without
// them, a connection that sends one byte of a body each minute, or never
// reads its answer, stays open with no end, and many of them fill the server.
func (s *Server) limitTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := &transfer{rc: http.NewResponseController(w), wait: s.answerWait, bodyWait: s.bodyWait,
			hasBody: r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0}
		// The HTTP server takes both deadlines off the connection by
		// itself: the one for the body at the end of the body, and the one
		// for the answer after the answer.
		if t.hasBody {
			t.readBy(s.bodyWait)
			r.Body = &timedBody{ReadCloser: r.Body, t: t}
		}
		tw := &timedWriter{ResponseWriter: w, t: t}
		next.ServeHTTP(tw, r.WithContext(context.WithValue(r.Context(), limitKey{}, t)))
		// The end of the read stops the request (its context), and a
		// handler that sees a stopped request can end with no answer. The
		// other side is still there, so it gets the reason.
		if t.late.Load() && !t.answered() {
			writeError(tw, http.StatusRequestTimeout, slowBodyText)
		}
		// A route that wrote no answer: the server sends the header now.
		t.restOfBody()
	})
}

// bigTransfer gives a route that takes or gives a file the limit fileWait in
// place of bodyWait and answerWait.
func (s *Server) bigTransfer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t, ok := r.Context().Value(limitKey{}).(*transfer); ok {
			if t.hasBody && !t.bodyDone.Load() {
				t.readBy(s.fileWait)
			}
			t.mu.Lock()
			t.wait = s.fileWait
			t.mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

// timedBody notes the end of the body, and gives a clear error for a body
// that did not arrive in time.
//
// At the end of the body the HTTP server takes the deadline off the
// connection, and reads the connection only to learn that the other side
// went away. A new deadline after that point would end that read, and so
// stop the request (its context) while the handler still works.
type timedBody struct {
	io.ReadCloser
	t *transfer
}

func (b *timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	var ne net.Error
	switch {
	case err == io.EOF:
		b.t.bodyDone.Store(true)
	case errors.As(err, &ne) && ne.Timeout():
		b.t.late.Store(true)
		return n, errSlowBody
	}
	return n, err
}

// lateBody says if a read of the body of the request failed because the
// body did not arrive in time. Then the route answers with slowBody, not
// with a message about the content of a body that it did not get. It asks
// the request too, for a reader that does not keep the error of the body.
func lateBody(r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errSlowBody) {
		return true
	}
	t, ok := r.Context().Value(limitKey{}).(*transfer)
	return ok && t.late.Load()
}

// slowBody answers a request whose body did not arrive in time.
func slowBody(w http.ResponseWriter) {
	writeError(w, http.StatusRequestTimeout, slowBodyText)
}

// errSlowBody is the error of a read of a body that did not arrive in time.
// The error of the connection has the addresses of the two machines in its
// text, and a handler can show the text of an error of the body.
var errSlowBody = errors.New("the body of the request did not arrive in time")

const slowBodyText = "The request took too long to arrive. Send it again."

func (t *transfer) answered() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.started
}

// timedWriter starts the limit for the answer at its first byte.
type timedWriter struct {
	http.ResponseWriter
	t *transfer
}

func (w *timedWriter) start() {
	w.t.mu.Lock()
	first := !w.t.started
	if first {
		w.t.started = true
		_ = w.t.rc.SetWriteDeadline(time.Now().Add(w.t.wait))
	}
	w.t.mu.Unlock()
	if first {
		w.t.restOfBody()
	}
}

func (w *timedWriter) WriteHeader(status int) {
	if status >= 200 { // a 1xx answer is not the answer yet
		w.start()
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *timedWriter) Write(p []byte) (int, error) {
	w.start()
	return w.ResponseWriter.Write(p)
}

func (w *timedWriter) Flush() {
	w.start()
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap gives the writer below, for http.ResponseController.
func (w *timedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
