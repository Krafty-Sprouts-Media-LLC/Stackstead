// Package github connects Stackstead to GitHub through a GitHub App that the
// installation creates for itself (design section 5). This file is a thin
// REST client with only the calls Stackstead makes; every call says which
// credential it uses (none, the app's JWT, or an installation token), and
// tokens travel only in the Authorization header.
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Client calls GitHub's REST API at API (https://api.github.com, or
// <enterprise>/api/v3). Web is GitHub's web address, where a person's code
// is exchanged; empty means https://github.com.
type Client struct {
	API  string
	Web  string
	HTTP *http.Client
}

// WebBase is GitHub's web address for base (empty: https://github.com).
func WebBase(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		return "https://github.com"
	}
	return b
}

// APIBase is the REST address for a GitHub web address: github.com (or
// empty) maps to api.github.com, GitHub Enterprise to <base>/api/v3.
func APIBase(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" || b == "https://github.com" || b == "http://github.com" {
		return "https://api.github.com"
	}
	return b + "/api/v3"
}

// NewClient is a client for the GitHub at base (see APIBase).
func NewClient(base string) *Client {
	return &Client{API: APIBase(base), Web: WebBase(base), HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Error is a refusal from GitHub.
type Error struct {
	Status  int
	Message string
	// Until is when GitHub lets the caller ask again, set when the refusal
	// is a rate limit (403 or 429 with X-RateLimit-Remaining 0 or
	// Retry-After).
	Until time.Time
}

// RateLimited reports whether err is GitHub's rate limit, and when it lifts.
func RateLimited(err error) (time.Time, bool) {
	var e *Error
	if errors.As(err, &e) && !e.Until.IsZero() {
		return e.Until, true
	}
	return time.Time{}, false
}

// errorOf is the refusal in resp (status 300 or more).
func errorOf(resp *http.Response, now time.Time) *Error {
	var e struct {
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&e)
	out := &Error{Status: resp.StatusCode, Message: e.Message}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 {
			out.Until = now.Add(time.Duration(s) * time.Second)
		} else if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			out.Until = now.Add(time.Minute)
			if r, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && time.Unix(r, 0).After(now) {
				out.Until = time.Unix(r, 0)
			}
		} else if resp.StatusCode == http.StatusTooManyRequests {
			out.Until = now.Add(time.Minute)
		}
	}
	return out
}

func (e *Error) Error() string { return fmt.Sprintf("GitHub answered %d: %s", e.Status, e.Message) }

// IsNotFound reports whether err is GitHub's 404.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// do sends one request to the REST API. auth is a full Authorization value or empty.
func (c *Client) do(ctx context.Context, method, path, auth string, in, out any) error {
	return c.send(ctx, method, strings.TrimRight(c.API, "/")+path, auth, in, out)
}

// send sends one request to a full address.
func (c *Client) send(ctx context.Context, method, address, auth string, in, out any) error {
	return c.sendAs(ctx, method, address, auth, "application/vnd.github+json", in, out)
}

// sendAs sends one request asking for the answer as accept.
func (c *Client) sendAs(ctx context.Context, method, address, auth, accept string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Stackstead")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach GitHub: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return errorOf(resp, time.Now())
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func bearer(jwt string) string    { return "Bearer " + jwt }
func token(tok string) string     { return "token " + tok }
func repoPath(repo string) string { return "/repos/" + repo }
func commitPath(repo, sha string) string {
	return repoPath(repo) + "/commits/" + url.PathEscape(sha)
}

// Conversion is what GitHub returns for a manifest code: the new app and its keys.
type Conversion struct {
	ID            int64  `json:"id"`
	Slug          string `json:"slug"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	WebhookSecret string `json:"webhook_secret"`
	PEM           string `json:"pem"`
	HTMLURL       string `json:"html_url"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
}

// ConvertManifest turns the code from GitHub's manifest redirect into the app (no credential).
func (c *Client) ConvertManifest(ctx context.Context, code string) (Conversion, error) {
	var out Conversion
	err := c.do(ctx, http.MethodPost, "/app-manifests/"+url.PathEscape(code)+"/conversions", "", nil, &out)
	return out, err
}

// Installation is one account or organisation the app is installed on.
type Installation struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"account"`
	SuspendedAt *time.Time `json:"suspended_at"`
	// What the installation has granted (#1306: previews need
	// pull_requests write and the pull_request event).
	Permissions map[string]string `json:"permissions"`
	Events      []string          `json:"events"`
}

// Installation reads one installation (app JWT).
func (c *Client) Installation(ctx context.Context, appJWT string, id int64) (Installation, error) {
	var out Installation
	err := c.do(ctx, http.MethodGet, "/app/installations/"+strconv.FormatInt(id, 10), bearer(appJWT), nil, &out)
	return out, err
}

// AccessToken makes an installation token (app JWT). With a scope the token
// can do only that: GitHub gives an unscoped one every permission the
// installation has, on every repository it covers.
func (c *Client) AccessToken(ctx context.Context, appJWT string, id int64, scope Scope) (string, time.Time, error) {
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	var body any
	if len(scope.Permissions) > 0 || len(scope.Repositories) > 0 {
		in := map[string]any{}
		if len(scope.Permissions) > 0 {
			in["permissions"] = scope.Permissions
		}
		if len(scope.Repositories) > 0 {
			in["repositories"] = scope.Repositories
		}
		body = in
	}
	err := c.do(ctx, http.MethodPost, "/app/installations/"+strconv.FormatInt(id, 10)+"/access_tokens", bearer(appJWT), body, &out)
	return out.Token, out.ExpiresAt, err
}

// ExchangeCode trades the one-time code GitHub puts on a person's return
// address for a token that stands for that person (the app's client id and
// secret, in the body). GitHub answers 200 even when it refuses the code.
func (c *Client) ExchangeCode(ctx context.Context, clientID, clientSecret, code string) (string, error) {
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	in := map[string]string{"client_id": clientID, "client_secret": clientSecret, "code": code}
	// GitHub answers this one form-encoded unless asked for JSON.
	if err := c.sendAs(ctx, http.MethodPost, WebBase(c.Web)+"/login/oauth/access_token", "", "application/json", in, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		msg := out.Description
		if msg == "" {
			msg = out.Error
		}
		return "", &Error{Status: http.StatusUnauthorized, Message: msg}
	}
	return out.AccessToken, nil
}

// UserInstallations lists the ids of the app's installations that the
// person behind userToken can reach (the person's token).
func (c *Client) UserInstallations(ctx context.Context, userToken string) ([]int64, error) {
	var ids []int64
	for page := 1; ; page++ {
		var out struct {
			Installations []struct {
				ID int64 `json:"id"`
			} `json:"installations"`
		}
		if err := c.do(ctx, http.MethodGet, "/user/installations?per_page=100&page="+strconv.Itoa(page), bearer(userToken), nil, &out); err != nil {
			return nil, err
		}
		for _, i := range out.Installations {
			ids = append(ids, i.ID)
		}
		if len(out.Installations) < 100 {
			return ids, nil
		}
	}
}

// UserAdminRepos reports which of an installation's repositories the person
// behind userToken administers (the person's token). GitHub lists only the
// repositories the person can reach, with their access to each.
func (c *Client) UserAdminRepos(ctx context.Context, userToken string, installationID int64) (map[int64]bool, error) {
	admin := map[int64]bool{}
	path := "/user/installations/" + strconv.FormatInt(installationID, 10) + "/repositories?per_page=100&page="
	for page := 1; ; page++ {
		var out struct {
			Repositories []struct {
				ID          int64 `json:"id"`
				Permissions struct {
					Admin bool `json:"admin"`
				} `json:"permissions"`
			} `json:"repositories"`
		}
		if err := c.do(ctx, http.MethodGet, path+strconv.Itoa(page), bearer(userToken), nil, &out); err != nil {
			return nil, err
		}
		for _, r := range out.Repositories {
			if r.Permissions.Admin {
				admin[r.ID] = true
			}
		}
		if len(out.Repositories) < 100 {
			return admin, nil
		}
	}
}

// Repo is a repository the installation can read.
type Repo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
}

// InstallationRepos lists every repository the installation can read (installation token).
func (c *Client) InstallationRepos(ctx context.Context, tok string) ([]Repo, error) {
	var all []Repo
	for page := 1; ; page++ {
		var out struct {
			Repositories []Repo `json:"repositories"`
		}
		if err := c.do(ctx, http.MethodGet, "/installation/repositories?per_page=100&page="+strconv.Itoa(page), token(tok), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Repositories...)
		if len(out.Repositories) < 100 {
			return all, nil
		}
	}
}

// Repository reads one repository by its id (installation token): its
// name, default branch and whether it is private, as GitHub has them now.
func (c *Client) Repository(ctx context.Context, tok string, id int64) (Repo, error) {
	var out Repo
	err := c.do(ctx, http.MethodGet, "/repositories/"+strconv.FormatInt(id, 10), token(tok), nil, &out)
	return out, err
}

// Comparison is what changed between two commits. GitHub lists at most 300 files.
type Comparison struct {
	Status       string `json:"status"` // ahead, behind, identical, diverged
	TotalCommits int    `json:"total_commits"`
	Files        []struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
	} `json:"files"`
}

// Compare lists the files changed from base to head (installation token).
func (c *Client) Compare(ctx context.Context, tok, repo, base, head string) (Comparison, error) {
	var out Comparison
	err := c.do(ctx, http.MethodGet, repoPath(repo)+"/compare/"+url.PathEscape(base)+"..."+url.PathEscape(head), token(tok), nil, &out)
	return out, err
}

// escapeSegments escapes each part of a path or branch name and keeps its slashes.
func escapeSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// Contents reports whether path is a file at ref (installation token). A
// folder or a submodule is not a file; an empty ref is the default branch.
// A path that would leave the repository is not asked about.
func (c *Client) Contents(ctx context.Context, tok, repo, ref, path string) (bool, error) {
	path = strings.Trim(path, "/")
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false, nil
		}
	}
	q := ""
	if ref != "" {
		q = "?ref=" + url.QueryEscape(ref)
	}
	var raw json.RawMessage
	err := c.do(ctx, http.MethodGet, repoPath(repo)+"/contents/"+escapeSegments(path)+q, token(tok), nil, &raw)
	if IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var entry struct {
		Type string `json:"type"`
	}
	// A folder answers with a list, which does not decode into an entry.
	return json.Unmarshal(raw, &entry) == nil && entry.Type == "file", nil
}

// Tree lists the files on a branch (installation token), as paths, and
// whether GitHub cut the list short. When it did, the files at the top are
// asked for by themselves, so none of those is missed (#2011).
func (c *Client) Tree(ctx context.Context, tok, repo, ref string) ([]string, bool, error) {
	list := func(query string) ([]string, bool, error) {
		var out struct {
			Truncated bool `json:"truncated"`
			Tree      []struct {
				Path string `json:"path"`
				Type string `json:"type"`
			} `json:"tree"`
		}
		if err := c.do(ctx, http.MethodGet, repoPath(repo)+"/git/trees/"+url.PathEscape(ref)+query, token(tok), nil, &out); err != nil {
			return nil, false, err
		}
		var paths []string
		for _, e := range out.Tree {
			if e.Type == "blob" {
				paths = append(paths, e.Path)
			}
		}
		return paths, out.Truncated, nil
	}
	paths, truncated, err := list("?recursive=1")
	if err != nil || !truncated {
		return paths, false, err
	}
	top, _, err := list("")
	if err != nil {
		return nil, false, err
	}
	for _, p := range top {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	return paths, true, nil
}

// File reads one file at ref (installation token), refusing one bigger than
// max bytes or a path that would leave the repository.
func (c *Client) File(ctx context.Context, tok, repo, ref, path string, max int) ([]byte, error) {
	path = strings.Trim(path, "/")
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf("%s is not a path inside the repository", path)
		}
	}
	var out struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Size     int    `json:"size"`
		Content  string `json:"content"`
	}
	if err := c.do(ctx, http.MethodGet, repoPath(repo)+"/contents/"+escapeSegments(path)+"?ref="+url.QueryEscape(ref), token(tok), nil, &out); err != nil {
		return nil, err
	}
	switch {
	case out.Type != "file":
		return nil, fmt.Errorf("%s is not a file", path)
	case out.Size > max:
		return nil, fmt.Errorf("%s is too big to read (%d bytes)", path, out.Size)
	case out.Encoding != "base64":
		return nil, fmt.Errorf("%s came in an unknown encoding", path)
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
}

// Branch reports whether repo has the branch (installation token).
func (c *Client) Branch(ctx context.Context, tok, repo, branch string) (bool, error) {
	err := c.do(ctx, http.MethodGet, repoPath(repo)+"/branches/"+escapeSegments(branch), token(tok), nil, nil)
	if IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// BranchHead is the commit branch points at now (installation token). A
// branch that does not exist is a not-found Error.
func (c *Client) BranchHead(ctx context.Context, tok, repo, branch string) (string, error) {
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := c.do(ctx, http.MethodGet, repoPath(repo)+"/branches/"+escapeSegments(branch), token(tok), nil, &out); err != nil {
		return "", err
	}
	return out.Commit.SHA, nil
}

// Readable reports whether the token can read repo at all (installation token).
func (c *Client) Readable(ctx context.Context, tok, repo string) (bool, error) {
	err := c.do(ctx, http.MethodGet, repoPath(repo), token(tok), nil, nil)
	if IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// CheckRun is one check on a commit.
type CheckRun struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`     // queued, in_progress, completed
	Conclusion  string     `json:"conclusion"` // success, failure, neutral, cancelled, skipped, timed_out, action_required
	HTMLURL     string     `json:"html_url"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	App         struct {
		Slug string `json:"slug"`
	} `json:"app"`
}

// CheckRuns lists every check run of a commit, the latest of each name
// (installation token).
func (c *Client) CheckRuns(ctx context.Context, tok, repo, sha string) ([]CheckRun, error) {
	var all []CheckRun
	for page := 1; ; page++ {
		var out struct {
			CheckRuns []CheckRun `json:"check_runs"`
		}
		if err := c.do(ctx, http.MethodGet, commitPath(repo, sha)+"/check-runs?per_page=100&page="+strconv.Itoa(page), token(tok), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.CheckRuns...)
		if len(out.CheckRuns) < 100 {
			return all, nil
		}
	}
}

// CheckSuite is one app's set of checks on a commit. A GitHub Actions
// workflow is one suite, running until its last job ends.
type CheckSuite struct {
	ID                   int64  `json:"id"`
	Status               string `json:"status"` // queued, in_progress, completed
	Conclusion           string `json:"conclusion"`
	LatestCheckRunsCount int    `json:"latest_check_runs_count"`
	App                  struct {
		Slug string `json:"slug"`
	} `json:"app"`
}

// CheckSuites lists every check suite of a commit (installation token).
func (c *Client) CheckSuites(ctx context.Context, tok, repo, sha string) ([]CheckSuite, error) {
	var all []CheckSuite
	for page := 1; ; page++ {
		var out struct {
			CheckSuites []CheckSuite `json:"check_suites"`
		}
		if err := c.do(ctx, http.MethodGet, commitPath(repo, sha)+"/check-suites?per_page=100&page="+strconv.Itoa(page), token(tok), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.CheckSuites...)
		if len(out.CheckSuites) < 100 {
			return all, nil
		}
	}
}

// Status is one commit status (the older API some tools still use).
type Status struct {
	Context   string `json:"context"`
	State     string `json:"state"` // pending, success, failure, error
	TargetURL string `json:"target_url"`
}

// CombinedStatus is a commit's statuses.
type CombinedStatus struct {
	State    string   `json:"state"`
	Statuses []Status `json:"statuses"`
}

// CombinedStatus reads all of a commit's statuses, the latest of each
// context (installation token).
func (c *Client) CombinedStatus(ctx context.Context, tok, repo, sha string) (CombinedStatus, error) {
	var all CombinedStatus
	for page := 1; ; page++ {
		var out CombinedStatus
		if err := c.do(ctx, http.MethodGet, commitPath(repo, sha)+"/status?per_page=100&page="+strconv.Itoa(page), token(tok), nil, &out); err != nil {
			return CombinedStatus{}, err
		}
		all.State = out.State
		all.Statuses = append(all.Statuses, out.Statuses...)
		if len(out.Statuses) < 100 {
			return all, nil
		}
	}
}

// CheckOutput is a check run's title and summary.
type CheckOutput struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// CheckRunInput creates or changes a check run.
type CheckRunInput struct {
	Name       string       `json:"name,omitempty"`
	HeadSHA    string       `json:"head_sha,omitempty"`
	Status     string       `json:"status,omitempty"`
	Conclusion string       `json:"conclusion,omitempty"`
	DetailsURL string       `json:"details_url,omitempty"`
	ExternalID string       `json:"external_id,omitempty"`
	Output     *CheckOutput `json:"output,omitempty"`
}

// CreateCheckRun adds a check run (installation token).
func (c *Client) CreateCheckRun(ctx context.Context, tok, repo string, in CheckRunInput) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, repoPath(repo)+"/check-runs", token(tok), in, &out)
	return out.ID, err
}

// UpdateCheckRun changes a check run (installation token).
func (c *Client) UpdateCheckRun(ctx context.Context, tok, repo string, id int64, in CheckRunInput) error {
	return c.do(ctx, http.MethodPatch, repoPath(repo)+"/check-runs/"+strconv.FormatInt(id, 10), token(tok), in, nil)
}

// DeploymentInput creates a GitHub Deployment.
type DeploymentInput struct {
	Ref                   string   `json:"ref"`
	Environment           string   `json:"environment"`
	Description           string   `json:"description,omitempty"`
	AutoMerge             bool     `json:"auto_merge"`
	RequiredContexts      []string `json:"required_contexts"`
	TransientEnvironment  bool     `json:"transient_environment"`
	ProductionEnvironment bool     `json:"production_environment"`
}

// CreateDeployment adds a GitHub Deployment (installation token).
func (c *Client) CreateDeployment(ctx context.Context, tok, repo string, in DeploymentInput) (int64, error) {
	var out struct {
		ID int64 `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, repoPath(repo)+"/deployments", token(tok), in, &out)
	return out.ID, err
}

// DeploymentStatusInput is a deployment's state.
type DeploymentStatusInput struct {
	State          string `json:"state"` // in_progress, success, failure, inactive
	EnvironmentURL string `json:"environment_url,omitempty"`
	LogURL         string `json:"log_url,omitempty"`
	Description    string `json:"description,omitempty"`
	AutoInactive   bool   `json:"auto_inactive"`
}

// CreateDeploymentStatus sets a deployment's state (installation token).
func (c *Client) CreateDeploymentStatus(ctx context.Context, tok, repo string, id int64, in DeploymentStatusInput) error {
	return c.do(ctx, http.MethodPost, repoPath(repo)+"/deployments/"+strconv.FormatInt(id, 10)+"/statuses", token(tok), in, nil)
}
