package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The limit on wrong passwords.
//
// The count is for one account (the email that the request names), not for
// an address of the network: behind a web server that forwards to testgem,
// each request comes from the same address. An email with no account counts
// in the same way, so the answer does not tell if an account exists.
//
// An account gets loginFreeTries tries. Then each more try must wait: 1
// minute, 2, 4, 8, and 15 minutes at most. During the wait each try is
// refused, also one with the correct password: a guess must not pass because
// it is right. A sign-in that works clears the count, and so does a new
// password that an admin sets. The count is in the memory of the server: a
// restart clears it.
//
// A person who knows the email of a member can keep that member locked out.
// The wait has an upper limit for this reason, and the email addresses of
// the members show to admins only.
const (
	loginFreeTries  = 5
	loginFirstWait  = time.Minute
	loginMaxWait    = 15 * time.Minute
	loginForget     = time.Hour // after the last counted try
	loginMaxEntries = 10000
	// hashWait is how long a sign-in waits for its turn to check a password.
	hashWait = 5 * time.Second
)

type loginTry struct {
	tries int
	last  time.Time // the last counted try
	until time.Time // the end of the wait
}

type loginGuard struct {
	mu    sync.Mutex
	now   func() time.Time
	tries map[string]*loginTry
	// hashing limits how many password checks of visitors run at the same
	// time. A password check is slow on purpose, so a flood of sign-ins must
	// not take the whole processor from the members who work.
	hashing chan struct{}
}

func newLoginGuard() *loginGuard {
	return &loginGuard{now: time.Now, tries: map[string]*loginTry{}, hashing: make(chan struct{}, max(2, runtime.NumCPU()/2))}
}

// loginKey is the name of an account in the guard. The email of an account
// has no letter case. A very long text becomes its hash, so one entry has a
// fixed largest size.
func loginKey(email string) string {
	k := strings.ToLower(strings.TrimSpace(email))
	if len(k) > 320 {
		sum := sha256.Sum256([]byte(k))
		return hex.EncodeToString(sum[:])
	}
	return k
}

// profileKey is the name of a member in the guard of the "current password"
// check (Server.profileTries).
func profileKey(member int64) string { return strconv.FormatInt(member, 10) }

// loginWait gives the wait after the try with that number.
func loginWait(tries int) time.Duration {
	if tries < loginFreeTries {
		return 0
	}
	return min(loginFirstWait<<min(tries-loginFreeTries, 10), loginMaxWait)
}

// locked gives how long the account must still wait, or 0. It counts nothing.
func (g *loginGuard) locked(email string) time.Duration {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.tries[loginKey(email)]; e != nil && now.Before(e.until) {
		return e.until.Sub(now)
	}
	return 0
}

// start counts one try for the account. It gives the wait when the account
// is locked: then the caller must refuse the try and check no password.
// full is true when the guard has no room for one more account: the caller
// must refuse the try then too (busyGuard).
func (g *loginGuard) start(email string) (wait time.Duration, full bool) {
	k := loginKey(email)
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.tries[k]
	if e != nil && now.Sub(e.last) >= loginForget {
		delete(g.tries, k)
		e = nil
	}
	if e != nil && now.Before(e.until) {
		return e.until.Sub(now), false
	}
	if e == nil {
		if !g.makeRoom(now) {
			return 0, true
		}
		e = &loginTry{}
		g.tries[k] = e
	}
	e.tries++
	e.last = now
	e.until = now.Add(loginWait(e.tries))
	return 0, false
}

// clear forgets the tries of an account: the password was correct, or an
// admin set a new one.
func (g *loginGuard) clear(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.tries, loginKey(email))
}

// makeRoom keeps the guard below its largest size: it drops the entries that
// are old enough to forget, then one entry that still has free tries, the one
// with the fewest tries (the oldest of them). ok is false when no entry can
// go.
//
// An entry that used its free tries never goes before it is old enough to
// forget: it holds a wait, or the length of the next wait. (Code review,
// 2026-12-09: the guard dropped the entry with the oldest try, also a locked
// one. So 5 wrong passwords for a member, then a try for each of 10,000 other
// emails, gave 5 new tries with no wait.) The entry with the fewest tries
// goes first, so that a flood of emails with one try each drops its own
// entries, not the entry of an account with 4 wrong passwords.
func (g *loginGuard) makeRoom(now time.Time) (ok bool) {
	if len(g.tries) < loginMaxEntries {
		return true
	}
	drop := ""
	for k, e := range g.tries {
		if now.Sub(e.last) >= loginForget {
			delete(g.tries, k)
			continue
		}
		if e.tries >= loginFreeTries {
			continue
		}
		if d := g.tries[drop]; drop == "" || e.tries < d.tries || e.tries == d.tries && e.last.Before(d.last) {
			drop = k
		}
	}
	if len(g.tries) < loginMaxEntries {
		return true
	}
	if drop == "" {
		return false
	}
	delete(g.tries, drop)
	return true
}

// hashSlot waits for a turn to check a password. ok is false when no turn
// came in hashWait: the server is busy with other sign-ins. Call release
// after the check.
func (g *loginGuard) hashSlot(ctx context.Context) (release func(), ok bool) {
	t := time.NewTimer(hashWait)
	defer t.Stop()
	select {
	case g.hashing <- struct{}{}:
		return func() { <-g.hashing }, true
	case <-t.C:
	case <-ctx.Done():
	}
	return nil, false
}

// busyGuard answers a try that the guard cannot count: each of its entries
// is an account that used its free tries in the last hour. To count nothing
// would give this account tries with no limit, so the try is refused.
func busyGuard(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	writeError(w, http.StatusServiceUnavailable, "The server is busy with other sign-ins. Try again in a moment.")
}

// tooManyTries answers a try for a locked account.
func tooManyTries(w http.ResponseWriter, wait time.Duration) {
	minutes := int(math.Ceil(wait.Minutes()))
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	writeError(w, http.StatusTooManyRequests,
		"Too many wrong passwords. Try again in "+strconv.Itoa(minutes)+" "+plural(minutes, "minute", "minutes")+".")
}
