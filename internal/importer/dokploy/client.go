// Package dokploy reads a Dokploy installation through its API: every tRPC
// procedure is also served as REST at /api/<router>.<procedure>, with the
// API key in the x-api-key header. Queries are GET with their input in the
// query string; changes (stop, start, deploy) are POST with a JSON body.
// The key never appears in an error.
package dokploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrKey means Dokploy refused the API key.
var ErrKey = errors.New("Dokploy refused the API key. Make a new one in Dokploy, Settings, Profile, API.") //nolint:staticcheck // a sentence for people

// BlockedError is a refusal that did not come from Dokploy: a firewall,
// Cloudflare or another proxy in front of it answered instead (#755).
type BlockedError struct {
	Status int
	Server string // the answer's Server header, e.g. cloudflare
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("something in front of Dokploy refused the request (%d)", e.Status)
}

// Engines are the database kinds Dokploy has, by their router names.
var Engines = []string{"postgres", "mysql", "mariadb", "mongo", "redis", "libsql"}

// Client talks to one Dokploy installation.
type Client struct {
	BaseURL string // https://panel.example.com/
	APIKey  string
	HTTP    *http.Client // nil: a client with a 30-second limit
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// call runs one procedure. in (nil for none) is the query for a GET, or the
// JSON body for a POST; the answer is decoded into out (nil to ignore it).
func (c *Client) call(ctx context.Context, method, route string, in map[string]string, out any) error {
	u := strings.TrimRight(c.BaseURL, "/") + "/api/" + route
	var body io.Reader
	if method == http.MethodGet && len(in) > 0 {
		q := url.Values{}
		for k, v := range in {
			q.Set(k, v)
		}
		u += "?" + q.Encode()
	} else if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return fmt.Errorf("Dokploy's address is not valid: %w", err) //nolint:staticcheck // Dokploy is a name
	}
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http().Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the URL is ours; keep only the reason
		}
		return fmt.Errorf("Dokploy did not answer %s: %w", route, err) //nolint:staticcheck // Dokploy is a name
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		// Only Dokploy's own answer, in JSON, is about the key; a page from a
		// firewall or Cloudflare in front of it is not (#755).
		if res.StatusCode == http.StatusUnauthorized || strings.Contains(res.Header.Get("Content-Type"), "json") {
			return ErrKey
		}
		return &BlockedError{Status: res.StatusCode, Server: res.Header.Get("Server")}
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("Dokploy answered %s with %d", route, res.StatusCode) //nolint:staticcheck // Dokploy is a name
	case out == nil:
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("Dokploy's answer to %s was not what Stackstead expected: %w", route, err) //nolint:staticcheck // Dokploy is a name
	}
	return nil
}

// Version is the Dokploy release.
func (c *Client) Version(ctx context.Context) (string, error) {
	var v string
	err := c.call(ctx, http.MethodGet, "settings.getDokployVersion", nil, &v)
	return v, err
}

// Projects lists every project with its environments and services.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var ps []Project
	err := c.call(ctx, http.MethodGet, "project.all", nil, &ps)
	return ps, err
}

// Application reads one application with its domains and mounts.
func (c *Client) Application(ctx context.Context, id string) (Application, error) {
	var a Application
	err := c.call(ctx, http.MethodGet, "application.one", map[string]string{"applicationId": id}, &a)
	return a, err
}

// Compose reads one compose stack with its domains and mounts.
func (c *Client) Compose(ctx context.Context, id string) (Compose, error) {
	var cp Compose
	err := c.call(ctx, http.MethodGet, "compose.one", map[string]string{"composeId": id}, &cp)
	return cp, err
}

// ComposeFile is the compose file Dokploy deploys for a stack.
func (c *Client) ComposeFile(ctx context.Context, id string) (string, error) {
	var f string
	err := c.call(ctx, http.MethodGet, "compose.getConvertedCompose", map[string]string{"composeId": id}, &f)
	return f, err
}

func knownEngine(engine string) error {
	for _, e := range Engines {
		if e == engine {
			return nil
		}
	}
	return fmt.Errorf("%q is not a Dokploy database engine", engine)
}

// Database reads one database of engine (one of Engines).
func (c *Client) Database(ctx context.Context, engine, id string) (Database, error) {
	var d Database
	if err := knownEngine(engine); err != nil {
		return d, err
	}
	err := c.call(ctx, http.MethodGet, engine+".one", map[string]string{engine + "Id": id}, &d)
	return d, err
}

// Registries lists the registry logins Dokploy keeps.
func (c *Client) Registries(ctx context.Context) ([]Registry, error) {
	var rs []Registry
	err := c.call(ctx, http.MethodGet, "registry.all", nil, &rs)
	return rs, err
}

// Schedules lists the schedules of a service; kind is application or compose.
func (c *Client) Schedules(ctx context.Context, serviceID, kind string) ([]Schedule, error) {
	var ss []Schedule
	err := c.call(ctx, http.MethodGet, "schedule.list", map[string]string{"id": serviceID, "scheduleType": kind}, &ss)
	return ss, err
}

// idParam is the input name of a kind's id: application, compose, or an engine.
func idParam(kind string) (string, error) {
	switch kind {
	case "application", "compose":
		return kind + "Id", nil
	}
	if err := knownEngine(kind); err != nil {
		return "", err
	}
	return kind + "Id", nil
}

// Stop stops a service on Dokploy (kind: application, compose or an engine).
func (c *Client) Stop(ctx context.Context, kind, id string) error {
	p, err := idParam(kind)
	if err != nil {
		return err
	}
	return c.call(ctx, http.MethodPost, kind+".stop", map[string]string{p: id}, nil)
}

// Start starts a service on Dokploy again. A compose stack of the "stack"
// kind is deployed instead: for those, compose.stop removes the stack and
// compose.start does nothing.
func (c *Client) Start(ctx context.Context, kind, id string, stack bool) error {
	p, err := idParam(kind)
	if err != nil {
		return err
	}
	proc := ".start"
	if kind == "compose" && stack {
		proc = ".deploy"
	}
	return c.call(ctx, http.MethodPost, kind+proc, map[string]string{p: id}, nil)
}

// Servers lists Dokploy's remote servers (server.all); its main server is
// not among them.
func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	var ss []Server
	err := c.call(ctx, http.MethodGet, "server.all", nil, &ss)
	return ss, err
}

// PublicIP is the public address of Dokploy's main server (server.publicIp);
// empty on Dokploy Cloud.
func (c *Client) PublicIP(ctx context.Context) (string, error) {
	var ip string
	err := c.call(ctx, http.MethodGet, "server.publicIp", nil, &ip)
	return ip, err
}
