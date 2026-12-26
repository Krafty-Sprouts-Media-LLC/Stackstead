// Signing in an AI client with the browser (#334): the addresses OAuth 2.1
// and the Model Context Protocol ask for. What a person sees and chooses is
// the dashboard's page /connect-ai; internal/tokens keeps the clients, codes
// and connections.
package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

const oauthScope = "stackstead"

func (s *server) issuer() string { return strings.TrimRight(s.publicURL(), "/") }

func (s *server) oauthMetadataURL() string {
	return s.issuer() + "/.well-known/oauth-protected-resource/mcp"
}

func (s *server) mountOAuth(mux *http.ServeMux, h func(string, http.HandlerFunc)) {
	// Read by programs without a session, some of them in a browser.
	open := func(pattern string, fn http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			fn(w, r)
		})
	}
	resource := func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"resource": s.mcpAddress(), "resource_name": "Stackstead", "authorization_servers": []string{s.issuer()},
			"scopes_supported": []string{oauthScope}, "bearer_methods_supported": []string{"header"}})
	}
	open("GET /.well-known/oauth-protected-resource", resource)
	open("GET /.well-known/oauth-protected-resource/mcp", resource)
	server := func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"issuer": s.issuer(), "authorization_endpoint": s.issuer() + "/oauth/authorize", "token_endpoint": s.issuer() + "/oauth/token",
			"registration_endpoint": s.issuer() + "/oauth/register", "response_types_supported": []string{"code"}, "response_modes_supported": []string{"query"},
			"grant_types_supported": []string{"authorization_code", "refresh_token"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"}, "scopes_supported": []string{oauthScope},
			"authorization_response_iss_parameter_supported": true})
	}
	open("GET /.well-known/oauth-authorization-server", server)
	open("GET /.well-known/oauth-authorization-server/mcp", server)
	// The person's browser comes here with the client's request, and goes on
	// to the dashboard's page. The request travels as one opaque word: the
	// page's router would read a state of digits as a number and change it,
	// and it must come through signing in unchanged.
	mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if len(r.URL.RawQuery) > 4000 {
			http.Error(w, "This request is too long.", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "/connect-ai?ask=q"+base64.RawURLEncoding.EncodeToString([]byte(r.URL.RawQuery)), http.StatusSeeOther)
	})
	open("POST /oauth/register", s.oauthRegister)
	open("POST /oauth/token", s.oauthToken)

	h("GET /api/v1/connect-ai", s.requireSession(false, s.connectAI))
	h("POST /api/v1/workspaces/{ws}/connect-ai", s.requireSession(false, s.requireWorkspace(s.connectAIAllow)))
}

func writeGrantError(w http.ResponseWriter, err error, logf func(string, ...any)) {
	var g *tokens.GrantError
	if !errors.As(err, &g) {
		if logf != nil {
			logf("oauth: %v", err)
		}
		writeJSON(w, 500, map[string]string{"error": "server_error", "error_description": "Something went wrong on the control server."})
		return
	}
	writeJSON(w, 400, map[string]string{"error": g.Code, "error_description": g.Description})
}

// oauthRegister lets an AI client register itself. It gets nothing by it: a
// person still signs in and lets it in.
func (s *server) oauthRegister(w http.ResponseWriter, r *http.Request) {
	if on, err := mcp.InstallationOn(r.Context(), s.Pool); err != nil || !on {
		writeGrantError(w, &tokens.GrantError{Code: "access_denied", Description: "AI clients are off for this Stackstead installation."}, s.Logf)
		return
	}
	if s.Limiter != nil && !s.Limiter.Attempt("oauth-register:"+clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "temporarily_unavailable", "error_description": "Too many tries. Wait a few minutes."})
		return
	}
	var in struct {
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in); err != nil {
		writeGrantError(w, &tokens.GrantError{Code: "invalid_client_metadata", Description: "Send the client's details as JSON."}, s.Logf)
		return
	}
	c, err := tokens.RegisterClient(r.Context(), s.Pool, in.Name, in.RedirectURIs)
	if err != nil {
		writeGrantError(w, err, s.Logf)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"client_id": c.ID, "client_name": c.Name, "redirect_uris": c.RedirectURIs, "token_endpoint_auth_method": "none",
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "scope": oauthScope})
}

func (s *server) oauthToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		writeGrantError(w, &tokens.GrantError{Code: "invalid_request", Description: "Send the request as a form."}, s.Logf)
		return
	}
	f := r.PostForm
	if res := f.Get("resource"); res != "" && strings.TrimRight(res, "/") != s.mcpAddress() && strings.TrimRight(res, "/") != s.issuer() {
		writeGrantError(w, &tokens.GrantError{Code: "invalid_target", Description: "This server gives access to " + s.mcpAddress() + " only."}, s.Logf)
		return
	}
	var g tokens.Granted
	var err error
	switch f.Get("grant_type") {
	case "authorization_code":
		g, err = tokens.ForCode(r.Context(), s.Pool, f.Get("client_id"), f.Get("redirect_uri"), f.Get("code"), f.Get("code_verifier"))
	case "refresh_token":
		g, err = tokens.ForRefresh(r.Context(), s.Pool, f.Get("client_id"), f.Get("refresh_token"))
	default:
		err = &tokens.GrantError{Code: "unsupported_grant_type", Description: "Use authorization_code or refresh_token."}
	}
	if err != nil {
		writeGrantError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"access_token": g.Access, "token_type": "Bearer", "expires_in": int(tokens.AccessFor.Seconds()), "refresh_token": g.Refresh, "scope": oauthScope})
}

// connectAsk is what a client asks for, as it sent the person here.
type connectAsk struct {
	ClientID     string `json:"clientId"`
	RedirectURI  string `json:"redirectUri"`
	ResponseType string `json:"responseType"`
	Challenge    string `json:"challenge"`
	Method       string `json:"method"`
	State        string `json:"state"`
	Resource     string `json:"resource"`
}

// client checks what the client asks, before a person is asked anything.
func (s *server) askingClient(r *http.Request, a connectAsk) (tokens.SignInClient, error) {
	c, err := tokens.ClientFor(r.Context(), s.Pool, a.ClientID, a.RedirectURI)
	if errors.Is(err, projects.ErrNotFound) {
		return c, invalid("Stackstead does not know this AI client. Remove the connection in the client, add it again, and sign in from there.")
	}
	if err != nil {
		return c, err
	}
	res := strings.TrimRight(a.Resource, "/")
	if a.ResponseType != "code" || a.Method != "S256" || !tokens.GoodChallenge(a.Challenge) || (res != "" && res != s.mcpAddress() && res != s.issuer()) {
		return c, invalid("The client did not ask in a way Stackstead accepts. Start again from the client.")
	}
	return c, nil
}

// connectAI tells the page who asks, and in which of the person's
// workspaces AI clients are on.
func (s *server) connectAI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a := connectAsk{ClientID: q.Get("client_id"), RedirectURI: q.Get("redirect_uri"), ResponseType: q.Get("response_type"), Challenge: q.Get("code_challenge"),
		Method: q.Get("code_challenge_method"), State: q.Get("state"), Resource: q.Get("resource")}
	c, err := s.askingClient(r, a)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	to, _ := url.Parse(a.RedirectURI)
	where := to.Hostname()
	if to.Scheme != "https" && to.Scheme != "http" {
		where = "the app on this computer"
	} else if where == "localhost" || strings.HasPrefix(where, "127.") || where == "::1" {
		where = "this computer"
	}
	rows, err := s.Pool.Query(r.Context(), `select w.id, w.mcp_enabled and i.mcp_enabled from workspaces w join memberships m on m.workspace_id = w.id cross join instance i
		where m.user_id = $1 and i.id = 1`, userFrom(r).ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	on := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		var yes bool
		if err := rows.Scan(&id, &yes); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		on[id] = yes
	}
	if err := rows.Err(); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"client": c.Name, "returnsTo": where, "on": on})
}

// connectAIAllow is the person's yes: it makes the code and says where the
// browser goes back to.
func (s *server) connectAIAllow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ask         connectAsk  `json:"ask"`
		AllProjects bool        `json:"allProjects"`
		ProjectIDs  []uuid.UUID `json:"projectIds"`
		Logs        bool        `json:"logs"`
		MayAsk      bool        `json:"mayAsk"`
	}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if _, err := s.askingClient(r, in.Ask); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if in.MayAsk && !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, invalid("You may not make changes here, so it can only look."), s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "token.sign_in", callFor(r, mustJSON(map[string]any{"clientId": in.Ask.ClientID, "redirectUri": in.Ask.RedirectURI,
		"challenge": in.Ask.Challenge, "allProjects": in.AllProjects, "projectIds": in.ProjectIDs, "logs": in.Logs, "mayAsk": in.MayAsk})))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	code, _ := out.(map[string]any)["code"].(string)
	writeJSON(w, 200, map[string]string{"to": s.backToClient(in.Ask, "code", code)})
}

// backToClient is the client's own address with the answer added.
func (s *server) backToClient(a connectAsk, key, value string) string {
	u, err := url.Parse(a.RedirectURI)
	if err != nil {
		return s.issuer()
	}
	q := u.Query()
	q.Set(key, value)
	q.Set("iss", s.issuer())
	if a.State != "" {
		q.Set("state", a.State)
	}
	u.RawQuery = q.Encode()
	return u.String()
}
