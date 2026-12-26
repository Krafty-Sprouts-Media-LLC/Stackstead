// Tests for an AI's request for a change, end to end (#2452): an MCP client
// asks, a person decides in the dashboard, and it runs as that person.
package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/airequests"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type keyed struct{ token string }

func (k keyed) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+k.token)
	return http.DefaultTransport.RoundTrip(r)
}

// aiClient connects an AI client with a key or access token.
func (e *env) aiClient(t *testing.T, token string) *sdk.ClientSession {
	t.Helper()
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "Claude Code", Version: "1"}, nil).Connect(context.Background(),
		&sdk.StreamableClientTransport{Endpoint: e.srv.URL + "/mcp", HTTPClient: &http.Client{Transport: keyed{token}}, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// aiCall calls a tool; ok is false when it was refused.
func aiCall(t *testing.T, cs *sdk.ClientSession, tool string, args map[string]any) (out map[string]any, text string, ok bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	text = res.Content[0].(*sdk.TextContent).Text
	_ = json.Unmarshal([]byte(text), &out)
	return out, text, !res.IsError
}

// aiKey turns MCP on and makes a key.
func (e *env) aiKey(t *testing.T, c *http.Client, ws string, mayAsk bool) string {
	t.Helper()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/mcp", map[string]any{"enabled": true})
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "laptop", "scope": "mcp", "allProjects": true, "mayAsk": mayAsk})
	if code != 200 {
		t.Fatalf("make a key = %d %v", code, out)
	}
	return out["token"].(string)
}

func ask(change string, input map[string]any) map[string]any {
	return map[string]any{"why": "It ran out of memory three times today.", "changes": []any{map[string]any{"change": change, "input": input}}}
}

// aiRequests lists what the person sees.
func (e *env) aiRequests(t *testing.T, c *http.Client, ws string) []map[string]any {
	t.Helper()
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/ai/requests?history=1", nil)
	if code != 200 {
		t.Fatalf("requests = %d %v", code, out)
	}
	var list []map[string]any
	for _, x := range out["requests"].([]any) {
		list = append(list, x.(map[string]any))
	}
	return list
}

// aiEnds waits until the request has ended.
func (e *env) aiEnds(t *testing.T, c *http.Client, ws, id string) map[string]any {
	t.Helper()
	for range 200 {
		for _, r := range e.aiRequests(t, c, ws) {
			if r["id"] == id && r["state"] != "waiting" && r["state"] != "running" {
				return r
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the request did not end")
	return nil
}

func TestAI_AsksAPersonApprovesAndItRunsAsThem(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	_, envID, web, _ := e.project(t, c, ws)
	cs := e.aiClient(t, e.aiKey(t, c, ws, true))
	base := "/api/v1/workspaces/" + ws

	// A change asked for changes nothing.
	out, text, ok := aiCall(t, cs, "request_changes", ask("set_resources", map[string]any{"app": "Booking", "part": "web", "memoryMb": 1024}))
	if !ok || out["state"] != "waiting" {
		t.Fatalf("ask = %s", text)
	}
	id := out["id"].(string)
	memory := func() (b int64) {
		_ = e.deps.Pool.QueryRow(context.Background(), `select coalesce((settings ->> 'memoryBytes')::bigint, 0) from services where id = $1`, web).Scan(&b)
		return b
	}
	if memory() != 0 {
		t.Fatal("asking changed the part")
	}
	r := e.aiRequests(t, c, ws)[0]
	if r["title"] != "Give Booking’s web 1 GB of memory" || r["client"] != "Claude Code" || r["mayDecide"] != true || r["canUndo"] != true {
		t.Fatalf("request = %v", r)
	}
	row := r["rows"].([]any)[0].(map[string]any)
	if row["from"] != "No limit" || row["to"] != "1 GB" {
		t.Fatalf("row = %v", row)
	}
	// The AI cannot decide: its key reaches no route but /mcp.
	key := e.aiKey(t, c, ws, true)
	if code := e.bearer(key, "POST", base+"/ai/requests/"+id+"/approve", "{}"); code < 400 {
		t.Fatalf("an AI's key approved: %d", code)
	}
	if code, out := e.do(c, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{}); code != 200 {
		t.Fatalf("approve = %d %v", code, out)
	}
	if r := e.aiEnds(t, c, ws, id); r["state"] != "done" || r["decidedBy"] != "k@example.com" {
		t.Fatalf("ended = %v: %v", r["state"], r["reason"])
	}
	if memory() != 1<<30 {
		t.Fatalf("memory = %d after approving", memory())
	}
	if st, text, _ := aiCall(t, cs, "get_request", map[string]any{"id": id}); st["state"] != "done" {
		t.Fatalf("the AI reads %s", text)
	}
	// Approved once.
	if code, _ := e.do(c, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{}); code < 400 {
		t.Fatal("approved twice")
	}
	// Undo puts it back, once.
	if code, out := e.do(c, "POST", base+"/ai/requests/"+id+"/undo", map[string]any{}); code != 200 {
		t.Fatalf("undo = %d %v", code, out)
	}
	if memory() != 0 {
		t.Fatalf("memory = %d after undo", memory())
	}
	if code, _ := e.do(c, "POST", base+"/ai/requests/"+id+"/undo", map[string]any{}); code < 400 {
		t.Fatal("undone twice")
	}
	_ = envID
}

func TestAI_ASecretIsTypedByThePersonAndNeverReadByTheAI(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	_, envID, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	e.do(c, "POST", base+"/environments/"+envID+"/variables", map[string]any{"name": "GREETING", "value": "hello-old-value"})
	cs := e.aiClient(t, e.aiKey(t, c, ws, true))
	out, text, ok := aiCall(t, cs, "request_changes", map[string]any{"why": "Mail needs a password.", "changes": []any{
		map[string]any{"change": "set_variable", "input": map[string]any{"app": "Booking", "name": "SMTP_PASSWORD"}},
		map[string]any{"change": "set_variable", "input": map[string]any{"app": "Booking", "name": "GREETING", "value": "hi"}},
	}})
	if !ok || strings.Contains(text, "hello-old-value") {
		t.Fatalf("the AI was told %s", text)
	}
	id := out["id"].(string)
	if r := e.aiRequests(t, c, ws)[0]; !strings.Contains(string(jsonOf(r["rows"])), "hello-old-value") {
		t.Fatalf("the person does not see the old value: %v", r["rows"])
	}
	if code, _ := e.do(c, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{}); code != 422 {
		t.Fatalf("approved without the secret: %d", code)
	}
	if code, out := e.do(c, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{"secrets": map[string]any{"SMTP_PASSWORD": "typed-by-hand"}}); code != 200 {
		t.Fatalf("approve = %d %v", code, out)
	}
	if r := e.aiEnds(t, c, ws, id); r["state"] != "done" {
		t.Fatalf("ended = %v: %v", r["state"], r["reason"])
	}
	if _, text, _ := aiCall(t, cs, "get_request", map[string]any{"id": id}); strings.Contains(text, "typed-by-hand") || strings.Contains(text, "hello-old-value") {
		t.Fatalf("the AI reads a value: %s", text)
	}
	_, list := e.do(c, "GET", base+"/environments/"+envID+"/variables", nil)
	if s := string(jsonOf(list)); !strings.Contains(s, "SMTP_PASSWORD") || !strings.Contains(s, `"secret":true`) || strings.Contains(s, "typed-by-hand") {
		t.Fatalf("variables = %s", s)
	}
	var sealed []byte
	_ = e.deps.Pool.QueryRow(context.Background(), `select sealed from ai_requests where id = $1`, id).Scan(&sealed)
	if b, err := e.deps.Box.Open(sealed, "ai_requests:"+id); err != nil || strings.Contains(string(b), "typed-by-hand") {
		t.Fatalf("the typed secret was kept (%v)", err)
	}
}

func jsonOf(v any) []byte { b, _ := json.Marshal(v); return b }

func TestAI_WhoMayAskAndDecide(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	domain := ask("add_domain", map[string]any{"app": "Booking", "part": "web", "host": "shop.example.com"})

	// A key that only looks is offered none of it, and is refused.
	looks := e.aiClient(t, e.aiKey(t, c, ws, false))
	tools, err := looks.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range tools.Tools {
		if x.Name == "request_changes" {
			t.Fatal("a key that only looks is offered request_changes")
		}
	}
	// A viewer's key never asks, whatever it says.
	for _, x := range func() []*sdk.Tool {
		l, _ := e.aiClient(t, e.aiKey2(t, viewer, ws)).ListTools(context.Background(), nil)
		return l.Tools
	}() {
		if x.Name == "request_changes" {
			t.Fatal("a viewer's key is offered request_changes")
		}
	}
	// A developer's AI never asks for what a developer may not do.
	if _, text, ok := aiCall(t, e.aiClient(t, e.aiKey2(t, dev, ws)), "request_changes", domain); ok || !strings.Contains(text, "admin") {
		t.Fatalf("a developer's AI asked for a domain: %s", text)
	}
	// An admin's AI does, and a developer cannot approve it.
	out, text, ok := aiCall(t, e.aiClient(t, e.aiKey(t, c, ws, true)), "request_changes", domain)
	if !ok {
		t.Fatalf("ask = %s", text)
	}
	id := out["id"].(string)
	if r := e.aiRequests(t, dev, ws)[0]; r["mayDecide"] != false {
		t.Fatal("a developer may decide a domain")
	}
	if code, _ := e.do(dev, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{}); code != 403 {
		t.Fatalf("a developer approved: %d", code)
	}
	if len(e.aiRequests(t, viewer, ws)) != 0 {
		t.Fatal("a viewer reads the requests")
	}
	if code, out := e.do(c, "POST", base+"/ai/requests/"+id+"/decline", map[string]any{"reason": "Wait until Monday"}); code != 200 {
		t.Fatalf("decline = %d %v", code, out)
	}
	if r := e.aiEnds(t, c, ws, id); r["state"] != "declined" || r["reason"] != "Wait until Monday" {
		t.Fatalf("declined = %v", r)
	}
	// Turned off, it cannot be asked for; only an admin turns it off.
	if code, _ := e.do(dev, "PUT", base+"/ai/changes", map[string]any{"change": "add_domain", "allowed": false}); code != 403 {
		t.Fatalf("a developer changed what an AI may do: %d", code)
	}
	if code, out := e.do(c, "PUT", base+"/ai/changes", map[string]any{"change": "add_domain", "allowed": false}); code != 200 {
		t.Fatalf("turn off = %d %v", code, out)
	}
	if _, text, ok := aiCall(t, e.aiClient(t, e.aiKey(t, c, ws, true)), "request_changes", domain); ok || !strings.Contains(text, "turned off") {
		t.Fatalf("asked for a change that is off: %s", text)
	}
}

// aiKey2 makes a key as someone else; MCP is on already.
func (e *env) aiKey2(t *testing.T, c *http.Client, ws string) string {
	t.Helper()
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "theirs", "scope": "mcp", "allProjects": true, "mayAsk": true})
	if code != 200 {
		t.Fatalf("make a key = %d %v", code, out)
	}
	return out["token"].(string)
}

// What was shown is what runs: a change made in between is shown again first.
func TestAI_SomethingChangedSinceItWasAsked(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	_, _, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	cs := e.aiClient(t, e.aiKey(t, c, ws, true))
	out, text, ok := aiCall(t, cs, "request_changes", ask("set_resources", map[string]any{"app": "Booking", "part": "web", "memoryMb": 1024}))
	if !ok {
		t.Fatalf("ask = %s", text)
	}
	id := out["id"].(string)
	e.do(c, "PATCH", base+"/services/"+web+"/settings", map[string]any{"settings": map[string]any{"memoryBytes": 512 << 20}})
	code, res := e.do(c, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{})
	if code != 409 || res["error"].(map[string]any)["code"] != "request_changed" {
		t.Fatalf("approve = %d %v, want it shown again", code, res)
	}
	row := e.aiRequests(t, c, ws)[0]["rows"].([]any)[0].(map[string]any)
	if row["from"] != "512 MB" {
		t.Fatalf("shown again = %v", row)
	}
	if code, res := e.do(c, "POST", base+"/ai/requests/"+id+"/approve", map[string]any{}); code != 200 {
		t.Fatalf("the second look = %d %v", code, res)
	}
	if r := e.aiEnds(t, c, ws, id); r["state"] != "done" {
		t.Fatalf("ended = %v: %v", r["state"], r["reason"])
	}
	// Someone changes it again: Undo would lose that, so it refuses.
	e.do(c, "PATCH", base+"/services/"+web+"/settings", map[string]any{"settings": map[string]any{"memoryBytes": 2 << 30}})
	if code, _ := e.do(c, "POST", base+"/ai/requests/"+id+"/undo", map[string]any{}); code != 422 {
		t.Fatalf("undo over a later change = %d", code)
	}
}

func TestAI_SignsInWithTheBrowser(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	e.project(t, c, ws)
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/mcp", map[string]any{"enabled": true})
	get := func(path string) map[string]any {
		t.Helper()
		res, err := http.Get(e.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return out
	}
	// A client without a key is told where to sign in.
	req, _ := http.NewRequest("POST", e.srv.URL+"/mcp", strings.NewReader(`{}`))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 401 || !strings.Contains(res.Header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource/mcp") {
		t.Fatalf("no key = %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
	if m := get("/.well-known/oauth-authorization-server"); !strings.HasSuffix(m["token_endpoint"].(string), "/oauth/token") || !strings.HasSuffix(m["authorization_endpoint"].(string), "/oauth/authorize") {
		t.Fatalf("metadata = %v", m)
	}
	// The browser goes on to the page, the request untouched.
	still := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sent, err := still.Get(e.srv.URL + "/oauth/authorize?state=12345678901234567890&client_id=x")
	if err != nil {
		t.Fatal(err)
	}
	_ = sent.Body.Close()
	word := strings.TrimPrefix(sent.Header.Get("Location"), "/connect-ai?ask=q")
	if raw, err := base64.RawURLEncoding.DecodeString(word); err != nil || string(raw) != "state=12345678901234567890&client_id=x" {
		t.Fatalf("goes on to %q", sent.Header.Get("Location"))
	}
	post := func(path, kind, body string) (int, map[string]any) {
		t.Helper()
		res, err := http.Post(e.srv.URL+path, kind, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	for _, bad := range []string{"javascript:alert(1)", "http://evil.example.com/cb", "https://x.example.com/cb#f"} {
		if code, _ := post("/oauth/register", "application/json", `{"client_name":"x","redirect_uris":["`+bad+`"]}`); code != 400 {
			t.Fatalf("registered the redirect %s: %d", bad, code)
		}
	}
	code, cl := post("/oauth/register", "application/json", `{"client_name":"Claude","redirect_uris":["https://claude.example.com/callback"]}`)
	if code != 201 {
		t.Fatalf("register = %d %v", code, cl)
	}
	client := cl["client_id"].(string)
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	asked := map[string]any{"clientId": client, "redirectUri": "https://claude.example.com/callback", "responseType": "code", "challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "method": "S256", "state": "abc"}
	q := url.Values{"client_id": {client}, "redirect_uri": {"https://claude.example.com/callback"}, "response_type": {"code"}, "code_challenge": {asked["challenge"].(string)}, "code_challenge_method": {"S256"}}
	if code, out := e.do(c, "GET", "/api/v1/connect-ai?"+q.Encode(), nil); code != 200 || out["client"] != "Claude" || out["returnsTo"] != "claude.example.com" {
		t.Fatalf("who asks = %d %v", code, out)
	}
	q.Set("redirect_uri", "https://evil.example.com/callback")
	if code, _ := e.do(c, "GET", "/api/v1/connect-ai?"+q.Encode(), nil); code != 422 {
		t.Fatalf("another redirect = %d", code)
	}
	allow := func() string {
		t.Helper()
		code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/connect-ai", map[string]any{"ask": asked, "allProjects": true, "mayAsk": true})
		if code != 200 {
			t.Fatalf("allow = %d %v", code, out)
		}
		to, _ := url.Parse(out["to"].(string))
		if to.Host != "claude.example.com" || to.Query().Get("state") != "abc" {
			t.Fatalf("goes back to %s", to)
		}
		return to.Query().Get("code")
	}
	trade := func(v url.Values) (int, map[string]any) {
		v.Set("client_id", client)
		return post("/oauth/token", "application/x-www-form-urlencoded", v.Encode())
	}
	grant := func(code, verifier string) url.Values {
		return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"https://claude.example.com/callback"}, "code_verifier": {verifier}}
	}
	// A code with the wrong verifier is refused, and used up.
	stolen := allow()
	if code, _ := trade(grant(stolen, "wrong")); code != 400 {
		t.Fatalf("a wrong verifier = %d", code)
	}
	if code, _ := trade(grant(stolen, verifier)); code != 400 {
		t.Fatalf("a used code = %d", code)
	}
	code, tok := trade(grant(allow(), verifier))
	if code != 200 {
		t.Fatalf("token = %d %v", code, tok)
	}
	if _, text, ok := aiCall(t, e.aiClient(t, tok["access_token"].(string)), "list_changes", nil); !ok || !strings.Contains(text, "set_variable") {
		t.Fatalf("signed in, list_changes = %s", text)
	}
	// The refresh token is no access token, and gives the next pair once.
	if code := e.bearer(tok["refresh_token"].(string), "GET", "/api/v1/workspaces/"+ws+"/projects", ""); code == 200 {
		t.Fatal("a refresh token reached the API")
	}
	refresh := func(raw string) (int, map[string]any) {
		return trade(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {raw}})
	}
	code, next := refresh(tok["refresh_token"].(string))
	if code != 200 {
		t.Fatalf("refresh = %d %v", code, next)
	}
	e.aiClient(t, next["access_token"].(string))
	// The one before, used later than a minute after: it was copied, so all ends.
	if _, err := e.deps.Pool.Exec(context.Background(), `update api_tokens set refreshed_at = now() - interval '1 hour' where client = $1`, client); err != nil {
		t.Fatal(err)
	}
	if code, _ := refresh(tok["refresh_token"].(string)); code != 400 {
		t.Fatalf("an old refresh token = %d", code)
	}
	if code, _ := refresh(next["refresh_token"].(string)); code != 400 {
		t.Fatalf("after a copied token the connection still lives: %d", code)
	}
}

// noJobs is a server that does no jobs: asking for a change needs none.
type noJobs struct{}

func (noJobs) RunJob(context.Context, uuid.UUID, proto.Job, func(proto.JobLog)) (proto.JobResult, error) {
	return proto.JobResult{}, errors.New("not here")
}

// Every change in the catalogue says what it does, and what it plans reaches
// only actions an AI may ask for. One plan of each is made against a real app.
func TestAI_EveryChangeCanBeAsked(t *testing.T) {
	e := newServerEnvChange(t, &healthyServer{}, func(d *api.Deps) {
		d.Backups = &backups.Deps{Pool: d.Pool, Box: d.Box, Online: func(uuid.UUID) bool { return true }, Logf: t.Logf}
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Logf: t.Logf}
		d.Alerts = &alerts.Engine{Pool: d.Pool, Notify: d.Notify, Logf: t.Logf}
		d.Terminals = terminals.New(d.Pool, nil)
		d.Terminals.Register(d.Actions)
		d.Files, d.LogJobs = &filesvc.Transport{}, noJobs{}
		d.Imports = &importer.Runner{Pool: d.Pool, Box: d.Box}
	})
	c, ws := e.admin()
	project, envID, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.deps.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	do := func(method, path string, body map[string]any) map[string]any {
		t.Helper()
		code, out := e.do(c, method, base+path, body)
		if code >= 300 {
			t.Fatalf("%s %s = %d %v", method, path, code, out)
		}
		return out
	}
	for _, ch := range []string{"query_database", "run_command"} {
		do("PUT", "/ai/changes", map[string]any{"change": ch, "allowed": true})
	}
	do("PATCH", "/services/"+web+"/settings", map[string]any{"settings": map[string]any{"port": 3000, "volumes": []any{map[string]any{"name": "data", "path": "/data"}}}})
	do("POST", "/environments/"+envID+"/variables", map[string]any{"name": "OLD", "value": "1"})
	exec(`update services set live_settings = settings, live_image = image, live_tag = 'v1', status = 'running' where id = $1`, web)
	db := do("POST", "/environments/"+envID+"/databases", map[string]any{"name": "db", "engine": "postgres", "version": "17"})["id"].(string)
	exec(`update services set live_settings = settings, live_image = image, live_tag = tag, status = 'running' where id = $1`, db)
	exec(`insert into database_versions (service_id, running, newest, newest_ref, checked_at) values ($1, '17.1', '17.2', 'x', now())`, db)
	do("POST", "/services/"+web+"/domains", map[string]any{"host": "shop.example.com"})
	exec(`insert into uptime_checks (id, workspace_id, service_id, address) values (gen_random_uuid(), $1, $2, 'shop.example.com')`, ws, web)
	var alert string
	if err := e.deps.Pool.QueryRow(ctx, `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, title, what, matters, todo, link, opened_at)
		values (gen_random_uuid(), $1, 'crashing', 'service', $2, 'web', 'action', 'web keeps restarting', '', '', '', '', now()) returning id::text`, ws, web).Scan(&alert); err != nil {
		t.Fatal(err)
	}
	var storage, policy string
	if err := e.deps.Pool.QueryRow(ctx, `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values (gen_random_uuid(), $1, 'S3', 'x', 'x', 'x', 'x') returning id::text`, ws).Scan(&storage); err != nil {
		t.Fatal(err)
	}
	if err := e.deps.Pool.QueryRow(ctx, `insert into backup_policies (id, workspace_id, name, every, at, keep_daily) values (gen_random_uuid(), $1, 'Nightly', 'day', '02:00', 7) returning id::text`, ws).Scan(&policy); err != nil {
		t.Fatal(err)
	}
	exec(`insert into service_backup (service_id, policy_id, parts) values ($1, $2, '{database}')`, db, policy)
	exec(`insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, finished_at) values (gen_random_uuid(), $1, $2, $3, 'database', 'succeeded', 'abc', now() - interval '1 hour')`, ws, db, storage)
	exec(`insert into import_moves (id, workspace_id, dokploy_url, ssh_public, project_name, state) values ('00000000-0000-0000-0000-000000000001', $1, 'x', 'x', 'Legacy', 'planned')`, ws)
	exec(`insert into import_items (id, move_id, key, kind, name, grade) values (gen_random_uuid(), '00000000-0000-0000-0000-000000000001', 'k', 'app', 'legacy-web', 'comes')`)
	exec(`insert into previews (id, workspace_id, project_id, installation_id, repo_id, number, repo, title, author, head_sha, outside, state) values (gen_random_uuid(), $1, $2, 1, 1, 7, 'a/b', 'Fix', 'someone', $3, true, 'waiting-approval')`, ws, project, strings.Repeat("a", 40))

	app := func(kv ...any) map[string]any {
		m := map[string]any{"app": "Booking"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	asks := map[string]map[string]any{
		"create_app":             {"server": "main-01", "compose": "services:\n  site:\n    image: nginx:1.27\n    ports: ['80']\n"},
		"deploy":                 app(),
		"restart":                app("part", "web"),
		"stop_or_start":          app("do", "stop"),
		"set_resources":          app("part", "web", "memoryMb", 512, "copies", 2),
		"set_part_settings":      app("part", "web", "port", 8080, "tag", "v2"),
		"rename_app":             app("name", "Bookings", "todo", "Write tests"),
		"set_variable":           app("part", "web", "name", "NEW", "value", "x"),
		"remove_variable":        app("name", "OLD"),
		"add_domain":             app("part", "web", "host", "new.example.com", "main", true, "www", true),
		"set_domain":             {"host": "shop.example.com", "uploadMb": 200, "www": true},
		"remove_domain":          {"host": "shop.example.com"},
		"create_database":        app("name", "cache", "engine", "redis", "linkTo", []any{"web"}),
		"set_database_size":      app("part", "db", "memoryMb", 1024),
		"update_database":        app("part", "db"),
		"upgrade_database":       app("part", "db", "version", "18", "do", "run"),
		"stop_or_start_database": app("part", "db", "do", "stop"),
		"query_database":         app("part", "db", "sql", "select 1"),
		"back_up_now":            app("part", "db"),
		"set_backup_plan":        app("part", "web", "plan", "Nightly"),
		"test_restore":           app("part", "db"),
		"restore":                app("part", "db"),
		"copy_environment":       app("name", "staging"),
		"set_branch":             app("branch", "release"),
		"decide_preview":         app("pullRequest", 7, "allow", true),
		"set_server":             {"server": "main-01", "name": "main-02"},
		"set_uptime_check":       {"address": "shop.example.com", "path": "/health"},
		"snooze_alert":           {"alert": alert, "until": "1d"},
		"import_compose":         app("compose", "services:\n  extra:\n    image: nginx:1.27\n"),
		"move_from_dokploy":      {"app": "Legacy", "do": "copy"},
		"write_file":             app("part", "web", "volume", "data", "path", "robots.txt", "content", "x"),
		"run_command":            app("part", "web", "command", "php artisan migrate"),
	}
	// These two need earlier deploys: TestAI_GoesBackAndMovesAVersion.
	elsewhere := map[string]bool{"roll_back": true, "promote": true}
	cs := e.aiClient(t, e.aiKey(t, c, ws, true))
	for i, ch := range airequests.Changes() {
		if i%20 == 19 {
			cs = e.aiClient(t, e.aiKey(t, c, ws, true)) // a key makes 60 calls a minute
		}
		if ch.About == "" || ch.Label == "" || !strings.Contains(string(ch.Schema()), `"properties"`) {
			t.Errorf("%s does not say what it is", ch.Name)
		}
		if elsewhere[ch.Name] {
			continue
		}
		in, ok := asks[ch.Name]
		if !ok {
			t.Errorf("%s is not tried here", ch.Name)
			continue
		}
		out, text, ok := aiCall(t, cs, "request_changes", ask(ch.Name, in))
		if !ok || out["state"] != "waiting" || len(out["changes"].([]any)) == 0 {
			t.Errorf("%s: %s", ch.Name, text)
			continue
		}
		if ch.Name == "restore" {
			// While it waits it is an alert, and ends with it.
			if _, l := e.do(c, "GET", base+"/alerts", nil); !strings.Contains(string(jsonOf(l)), "Claude Code asks for a change") {
				t.Errorf("the bell does not say it: %s", jsonOf(l))
			}
		}
		// Room for the next: 20 may wait.
		if _, text, ok := aiCall(t, cs, "withdraw_request", map[string]any{"id": out["id"]}); !ok {
			t.Errorf("withdraw %s: %s", ch.Name, text)
		}
	}
	if _, l := e.do(c, "GET", base+"/alerts", nil); strings.Contains(string(jsonOf(l)), "asks for a change") {
		t.Errorf("an alert stays after its request ended: %s", jsonOf(l))
	}
	// A command nothing undoes is not even asked for.
	if _, text, ok := aiCall(t, cs, "request_changes", ask("run_command", app("part", "web", "command", "rm -rf /data"))); ok || !strings.Contains(text, "nothing undoes") {
		t.Fatalf("asked to delete data: %s", text)
	}
	// A misspelled field is refused, not dropped.
	if _, text, ok := aiCall(t, cs, "request_changes", ask("set_resources", app("part", "web", "memory", 512))); ok {
		t.Fatalf("a misspelled field went through: %s", text)
	}
}

func TestAI_GoesBackAndMovesAVersion(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	_, envID, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	cs := e.aiClient(t, e.aiKey(t, c, ws, true))
	yes := func(change string, in map[string]any) map[string]any {
		t.Helper()
		out, text, ok := aiCall(t, cs, "request_changes", ask(change, in))
		if !ok {
			t.Fatalf("%s: %s", change, text)
		}
		if code, res := e.do(c, "POST", base+"/ai/requests/"+out["id"].(string)+"/approve", map[string]any{"careful": true}); code != 200 {
			t.Fatalf("approve %s = %d %v", change, code, res)
		}
		r := e.aiEnds(t, c, ws, out["id"].(string))
		if r["state"] != "done" {
			t.Fatalf("%s = %v: %v", change, r["state"], r["reason"])
		}
		return r
	}
	live := func(id string) (tag string) {
		_ = e.deps.Pool.QueryRow(context.Background(), `select coalesce(live_tag, '') from services where id = $1`, id).Scan(&tag)
		return tag
	}
	yes("deploy", map[string]any{"app": "Booking", "tag": "v1"})
	yes("deploy", map[string]any{"app": "Booking", "tag": "v2"})
	if live(web) != "v2" {
		t.Fatalf("live = %q", live(web))
	}
	yes("copy_environment", map[string]any{"app": "Booking", "name": "staging"})
	yes("deploy", map[string]any{"app": "Booking", "environment": "staging", "tag": "v3"})
	yes("promote", map[string]any{"app": "Booking", "part": "web", "from": "staging", "to": "production"})
	if live(web) != "v3" {
		t.Fatalf("after moving it, live = %q", live(web))
	}
	yes("roll_back", map[string]any{"app": "Booking"})
	if live(web) != "v2" {
		t.Fatalf("after going back, live = %q", live(web))
	}
	// A new app from a Compose file, made and deployed by one request.
	r := yes("create_app", map[string]any{"server": "main-01", "name": "Site", "compose": "services:\n  site:\n    image: nginx:1.27\n    ports: ['80']\n"})
	if len(r["steps"].([]any)) != 2 {
		t.Fatalf("steps = %v", r["steps"])
	}
	var status string
	if err := e.deps.Pool.QueryRow(context.Background(), `select s.status from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id where p.name = 'Site'`).Scan(&status); err != nil || status == "new" {
		t.Fatalf("the new app = %q %v", status, err)
	}
	// A database, linked and deployed; then a domain added and taken away by Undo.
	yes("create_database", map[string]any{"app": "Booking", "name": "cache", "engine": "redis", "linkTo": []any{"web"}})
	var links int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from database_links where service_id = $1`, web).Scan(&links)
	if links != 1 {
		t.Fatalf("links = %d", links)
	}
	d := yes("set_variable", map[string]any{"app": "Booking", "name": "NEW", "value": "1"})
	if code, res := e.do(c, "POST", base+"/ai/requests/"+d["id"].(string)+"/undo", map[string]any{}); code != 200 {
		t.Fatalf("undo a new variable = %d %v", code, res)
	}
	_, vars := e.do(c, "GET", base+"/environments/"+envID+"/variables", nil)
	if s := string(jsonOf(vars)); strings.Contains(s, `"NEW"`) && !strings.Contains(s, `"pending":"deleted"`) {
		t.Fatalf("NEW is still there: %s", s)
	}
}

// A deploy that fails puts back what the request had changed before it.
func TestAI_WhatFailsIsPutBack(t *testing.T) {
	fail := false
	h := &healthyServer{refuse: func(j proto.Job) bool { return fail && j.Kind == proto.JobHealth }}
	e := newServerEnvWith(t, h)
	c, ws := e.admin()
	_, _, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	cs := e.aiClient(t, e.aiKey(t, c, ws, true))
	run := func(change string, in map[string]any) map[string]any {
		t.Helper()
		out, text, ok := aiCall(t, cs, "request_changes", ask(change, in))
		if !ok {
			t.Fatalf("%s: %s", change, text)
		}
		e.do(c, "POST", base+"/ai/requests/"+out["id"].(string)+"/approve", map[string]any{})
		return e.aiEnds(t, c, ws, out["id"].(string))
	}
	if r := run("deploy", map[string]any{"app": "Booking", "tag": "v1"}); r["state"] != "done" {
		t.Fatalf("the first deploy = %v", r["reason"])
	}
	fail = true
	r := run("set_resources", map[string]any{"app": "Booking", "part": "web", "memoryMb": 1024})
	if r["state"] != "failed" || !strings.Contains(r["reason"].(string), "was put back") {
		t.Fatalf("ended = %v: %v", r["state"], r["reason"])
	}
	var b int64
	_ = e.deps.Pool.QueryRow(context.Background(), `select coalesce((settings ->> 'memoryBytes')::bigint, 0) from services where id = $1`, web).Scan(&b)
	if b != 0 {
		t.Fatalf("memory = %d after it failed", b)
	}
}

// A connection that sees only some apps asks about those alone.
func TestAI_AKeyForSomeAppsAsksAboutThoseOnly(t *testing.T) {
	e := newHealthyEnv(t)
	c, ws := e.admin()
	project, _, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	if code, out := e.do(c, "POST", base+"/projects", map[string]any{"name": "Hidden"}); code != 201 {
		t.Fatalf("another app = %d %v", code, out)
	}
	e.do(c, "PUT", base+"/mcp", map[string]any{"enabled": true})
	code, out := e.do(c, "POST", base+"/tokens", map[string]any{"name": "some", "scope": "mcp", "projectIds": []any{project}, "mayAsk": true})
	if code != 200 {
		t.Fatalf("key = %d %v", code, out)
	}
	cs := e.aiClient(t, out["token"].(string))
	if _, text, ok := aiCall(t, cs, "request_changes", ask("restart", map[string]any{"app": "Hidden"})); ok {
		t.Fatalf("asked about an app it does not see: %s", text)
	}
	if _, text, ok := aiCall(t, cs, "request_changes", ask("set_server", map[string]any{"server": "nope", "name": "x"})); ok || strings.Contains(text, "main-01") {
		t.Fatalf("asked about a server, or read its name: %s", text)
	}
	if _, text, ok := aiCall(t, cs, "request_changes", ask("set_branch", map[string]any{"app": "Booking", "branch": "next"})); !ok {
		t.Fatalf("its own app: %s", text)
	}
	// Narrowed to looking, its next call is refused.
	id := out["id"].(string)
	if code, out := e.do(c, "PUT", base+"/tokens/"+id+"/access", map[string]any{"projectIds": []any{project}, "mayAsk": false}); code != 200 {
		t.Fatalf("change access = %d %v", code, out)
	}
	if _, text, ok := aiCall(t, cs, "request_changes", ask("set_branch", map[string]any{"app": "Booking", "branch": "later"})); ok || !strings.Contains(text, "only looks") {
		t.Fatalf("after narrowing it: %s", text)
	}
}
