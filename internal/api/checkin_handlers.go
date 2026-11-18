// The public side of check-ins: a job calls https://<control>/c/<token> when
// it finishes, or .../fail when it fails. No session: the token is the
// secret. Each token is heard at most once a second.
package api

import (
	"net/http"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
)

// checkinLimiter allows one call a second per token.
type checkinLimiter struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (l *checkinLimiter) allow(token string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = map[string]time.Time{}
	}
	if len(l.last) > 10000 {
		for t, at := range l.last {
			if now.Sub(at) > time.Minute {
				delete(l.last, t)
			}
		}
	}
	if at, ok := l.last[token]; ok && now.Sub(at) < time.Second {
		return false
	}
	l.last[token] = now
	return true
}

func (s *server) mountCheckins(mux *http.ServeMux) {
	lim := &checkinLimiter{}
	call := func(ok bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token, now := r.PathValue("token"), s.Now()
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			if len(token) < 20 || len(token) > 100 {
				http.Error(w, "No such check-in.", http.StatusNotFound)
				return
			}
			if !lim.allow(token, now) {
				http.Error(w, "Too many calls: one a second is enough.", http.StatusTooManyRequests)
				return
			}
			found, err := uptime.Call(r.Context(), s.Pool, s.Alerts, token, ok, now)
			if err != nil {
				s.Logf("check-in call: %v", err)
				http.Error(w, "Something went wrong on the control server.", http.StatusInternalServerError)
				return
			}
			if !found {
				http.Error(w, "No such check-in.", http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte("OK\n"))
		}
	}
	for _, m := range []string{"GET", "POST", "HEAD"} {
		mux.HandleFunc(m+" /c/{token}", call(true))
		mux.HandleFunc(m+" /c/{token}/fail", call(false))
	}
}
