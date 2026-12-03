// stackstead db connect: a local port that reaches a managed database
// through the control server and the server's helper. Nothing opens on the
// server; the tunnel ends when this command stops.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type dbInfo struct {
	ID, Name, EnvID, EnvName string
	Engine, Version          string
	User, DB                 string // a Postgres database's own; empty means app
	Port                     int
}

// findDatabase looks a database up by name, or environment/name when the
// name is used in several environments.
func (a *app) findDatabase(ctx context.Context, c config, which string) (dbInfo, error) {
	var list struct {
		Projects []struct {
			Environments []struct {
				ID, Name string
				Services []struct{ ID, Name, Kind string }
			}
		}
	}
	if err := a.call(ctx, c, http.MethodGet, "/api/v1/workspaces/"+c.WorkspaceID+"/projects", nil, &list); err != nil {
		return dbInfo{}, err
	}
	envName, name, scoped := strings.Cut(which, "/")
	if !scoped {
		name = which
	}
	var found []dbInfo
	var names []string
	for _, p := range list.Projects {
		for _, e := range p.Environments {
			for _, s := range e.Services {
				if s.Kind != "database" {
					continue
				}
				names = append(names, e.Name+"/"+s.Name)
				if (s.Name == name || s.ID == name) && (!scoped || e.Name == envName) {
					found = append(found, dbInfo{ID: s.ID, Name: s.Name, EnvID: e.ID, EnvName: e.Name})
				}
			}
		}
	}
	switch len(found) {
	case 0:
		return dbInfo{}, fmt.Errorf("no database called %s. Databases you can see: %s", which, strings.Join(names, ", "))
	case 1:
	default:
		return dbInfo{}, fmt.Errorf("%s is in several environments; say which, for example %s/%s", name, found[0].EnvName, name)
	}
	d := found[0]
	var svc struct {
		Settings struct {
			Port     int
			Database struct{ Engine, Version, User, DBName string }
		}
	}
	if err := a.call(ctx, c, http.MethodGet, "/api/v1/workspaces/"+c.WorkspaceID+"/services/"+d.ID, nil, &svc); err != nil {
		return dbInfo{}, err
	}
	sd := svc.Settings.Database
	d.Engine, d.Version, d.User, d.DB, d.Port = sd.Engine, sd.Version, sd.User, sd.DBName, svc.Settings.Port
	return d, nil
}

// password reveals the database's password if this person may see it.
func (a *app) password(ctx context.Context, c config, d dbInfo) string {
	var vars struct {
		Variables []struct {
			ID, Name  string
			ServiceID string `json:"serviceId"`
		}
	}
	if a.call(ctx, c, http.MethodGet, "/api/v1/workspaces/"+c.WorkspaceID+"/environments/"+d.EnvID+"/variables", nil, &vars) != nil {
		return ""
	}
	want := "POSTGRES_PASSWORD"
	if redisLike(d.Engine) {
		want = "REDIS_CONFIG"
	}
	for _, v := range vars.Variables {
		if v.Name != want || v.ServiceID != d.ID {
			continue
		}
		var out struct{ Value string }
		if a.call(ctx, c, http.MethodPost, "/api/v1/workspaces/"+c.WorkspaceID+"/variables/"+v.ID+"/reveal", map[string]any{}, &out) != nil {
			return ""
		}
		if redisLike(d.Engine) {
			for _, line := range strings.Split(out.Value, "\n") {
				if p, ok := strings.CutPrefix(line, "requirepass "); ok {
					return strings.TrimSpace(p)
				}
			}
			return ""
		}
		return out.Value
	}
	return ""
}

func (a *app) dbConnect(ctx context.Context, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprintln(a.stderr, "Usage: stackstead db connect <database> [--port 5432]")
		return 2
	}
	which := args[0]
	fs := flag.NewFlagSet("db connect", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	port := fs.Int("port", -1, "the local port (default: the database's usual port, or the next free one)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	c, err := a.settings()
	if err != nil {
		_, _ = fmt.Fprintln(a.stderr, err)
		return 2
	}
	if c.WorkspaceID == "" {
		_, _ = fmt.Fprintln(a.stderr, "Run stackstead login with a personal token first: db connect needs to know your workspace.")
		return 2
	}
	d, err := a.findDatabase(ctx, c, which)
	if err != nil {
		_, _ = fmt.Fprintln(a.stderr, "Could not connect:", err)
		return 1
	}
	ln, err := listen(*port, d.Port)
	if err != nil {
		_, _ = fmt.Fprintln(a.stderr, "Could not open a local port:", err)
		return 1
	}
	defer func() { _ = ln.Close() }()
	local := ln.Addr().(*net.TCPAddr).Port
	pw := a.password(ctx, c, d)
	if pw == "" {
		pw = "<ask an admin for the password>"
	}
	what, url := "PostgreSQL "+d.Version, connectURL(d, pw, local)
	if d.Engine == "valkey" {
		what = "Valkey " + d.Version
	} else if redisLike(d.Engine) {
		what = "Redis " + d.Version
	}
	_, _ = fmt.Fprintf(a.stdout, "Connected to %s (%s). Use: %s\nPress Ctrl+C to close.\n", d.Name, what, url)

	tunnel := strings.Replace(c.URL, "http", "ws", 1) + "/api/v1/workspaces/" + c.WorkspaceID + "/databases/" + d.ID + "/tunnel"
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				_, _ = fmt.Fprintln(a.stdout, "Closed.")
				return 0
			}
			_, _ = fmt.Fprintln(a.stderr, "The local port stopped:", err)
			return 1
		}
		go a.relay(ctx, conn, tunnel, c.Token)
	}
}

// listen opens 127.0.0.1:want, or the database's usual port, or the next free one.
func listen(want, usual int) (net.Listener, error) {
	if want >= 0 {
		return net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(want))
	}
	for p := usual; p < usual+20 && p > 0; p++ {
		if ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p)); err == nil {
			return ln, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

// relay copies one local connection through its own tunnel.
func (a *app) relay(ctx context.Context, conn net.Conn, tunnel, token string) {
	defer func() { _ = conn.Close() }()
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	ws, res, err := websocket.Dial(dctx, tunnel, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + token}}})
	cancel()
	if err != nil {
		msg := err.Error()
		if res != nil {
			msg = apiError(res)
		}
		_, _ = fmt.Fprintln(a.stderr, "The tunnel did not open:", msg)
		return
	}
	defer func() { _ = ws.CloseNow() }()
	ws.SetReadLimit(1 << 20)
	errc := make(chan error, 2)
	go func() { // local -> database
		buf := make([]byte, 32<<10)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				if werr := ws.Write(ctx, websocket.MessageBinary, buf[:n]); werr != nil {
					errc <- werr
					return
				}
			}
			if err != nil {
				errc <- err
				return
			}
		}
	}()
	go func() { // database -> local
		for {
			_, p, err := ws.Read(ctx)
			if err != nil {
				errc <- err
				return
			}
			if _, err := conn.Write(p); err != nil {
				errc <- err
				return
			}
		}
	}()
	err = <-errc
	var ce websocket.CloseError
	if errors.As(err, &ce) && ce.Reason != "" && ce.Code != websocket.StatusNormalClosure {
		_, _ = fmt.Fprintln(a.stderr, "The tunnel closed:", ce.Reason)
	}
}

// connectURL is the address a local client uses through the tunnel: the
// database's own user and name, the password escaped. The placeholder for
// asking an admin is shown as it is.
func connectURL(d dbInfo, pw string, port int) string {
	user, db := cmp.Or(d.User, "app"), cmp.Or(d.DB, "app")
	if !strings.HasPrefix(pw, "<") {
		pw = neturl.UserPassword("", pw).String()[1:] // escaped as a URL password
		user, db = neturl.User(user).String(), neturl.PathEscape(db)
	}
	if redisLike(d.Engine) {
		return fmt.Sprintf("redis://:%s@localhost:%d/0", pw, port)
	}
	return fmt.Sprintf("postgresql://%s:%s@localhost:%d/%s", user, pw, port, db)
}

// redisLike says whether a database speaks Redis's protocol: Redis, or
// Valkey (#864).
func redisLike(engine string) bool { return engine == "redis" || engine == "valkey" }
