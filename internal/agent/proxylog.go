package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// proxyErrorsPerMinute caps how many of the proxy's errors go to the own
// log in a minute, so a flood (a client that keeps resetting, say) cannot
// fill it; what is left out is counted in one line.
const proxyErrorsPerMinute = 30

// ProxyErrorLine is the own log's line for one line of the proxy's output,
// and whether it is one: an error or warning of its web server (a request
// it could not hand to the app, or cut off), naming the request, what was
// said and, when there was one, the answer (#1748). Its access lines and
// start-up chatter are left out.
func ProxyErrorLine(text string) (string, bool) {
	var l struct {
		Level   string `json:"level"`
		Logger  string `json:"logger"`
		Msg     string `json:"msg"`
		Error   string `json:"error"`
		Status  int    `json:"status"`
		Request *struct {
			Method string `json:"method"`
			Host   string `json:"host"`
			URI    string `json:"uri"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(text), &l) != nil {
		return "", false
	}
	if (l.Level != "error" && l.Level != "warn") || !strings.HasPrefix(l.Logger, "http") || l.Logger == "http.log.access" || strings.HasPrefix(l.Logger, "http.log.access.") {
		return "", false
	}
	var b strings.Builder
	b.WriteString("Proxy: ")
	if l.Request != nil {
		if l.Request.Method != "" {
			b.WriteString(l.Request.Method + " ")
		}
		b.WriteString(l.Request.Host + l.Request.URI)
	} else {
		b.WriteString(l.Logger)
	}
	if l.Status != 0 {
		fmt.Fprintf(&b, " answered %d", l.Status)
	}
	b.WriteString(": " + l.Msg)
	if l.Error != "" && l.Error != l.Msg {
		b.WriteString(": " + l.Error)
	}
	return b.String(), true
}

// FollowProxyErrors follows the running proxy's output from now on and
// writes its errors (ProxyErrorLine) to the own log, looking for a new
// proxy copy every scan, until ctx ends.
func (r *Reconciler) FollowProxyErrors(ctx context.Context, scan time.Duration) {
	t := time.NewTicker(scan)
	defer t.Stop()
	for {
		r.followProxyOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// followProxyOnce follows the running proxy copy until its output ends.
func (r *Reconciler) followProxyOnce(ctx context.Context) {
	list, err := r.Driver.List(ctx, "")
	if err != nil {
		return
	}
	name := ""
	for _, c := range list {
		if c.State == "running" && isProxy(c.ServiceID) {
			name = c.Name
			break
		}
	}
	if name == "" {
		return
	}
	ch, err := r.Driver.Logs(ctx, name, time.Now().Add(-time.Second), true)
	if err != nil {
		return
	}
	r.readCertLines(ctx, name)
	certs, _ := r.Proxy.(certListener)
	var minute time.Time
	written, left := 0, 0
	for l := range ch {
		line, ok := ProxyErrorLine(l.Text)
		if said, about := hearCert(certs, l.Text); about {
			line, ok = said, said != ""
		}
		if !ok || r.Logf == nil {
			continue
		}
		now := r.now()
		if now.Sub(minute) >= time.Minute {
			if left > 0 {
				r.Logf("Proxy: %d more errors in the last minute were not written.", left)
			}
			minute, written, left = now, 0, 0
		}
		if written >= proxyErrorsPerMinute {
			left++
			continue
		}
		written++
		r.Logf("%s", line)
	}
	if left > 0 && r.Logf != nil {
		r.Logf("Proxy: %d more errors in the last minute were not written.", left)
	}
}
