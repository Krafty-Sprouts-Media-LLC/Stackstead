// Putting Build on GitHub into a repository (#1800), as the GitHub App: the
// workflow goes in on a branch of its own and is opened as a pull request.
// The branch is started afresh from the base branch each time, so the pull
// request holds exactly the file Stackstead wrote; it is never merged and the
// base branch never written; the person merges. Nothing is kept in the
// repository's secrets: the workflow signs in with GitHub's token for the run.
package github

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var notAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// BuildBranchFor is the branch an app's workflow is committed to. Each app
// has its own, so two apps in one repository do not share a pull request.
func BuildBranchFor(app string) string {
	return "stackstead/build-on-github-" + strings.Trim(notAlnum.ReplaceAllString(strings.ToLower(app), "-"), "-")
}

// WorkflowPull is what goes to a repository.
type WorkflowPull struct {
	// Base is the branch the pull request is opened against.
	Base string
	// Head is the branch the workflow is committed to (BuildBranchFor).
	Head string
	// Path and Content are the workflow file.
	Path    string
	Content string
	// Title and Body are the pull request's; Message is the commit's.
	Title, Body, Message string
}

// WorkflowPullResult is what the repository holds after it.
type WorkflowPullResult struct {
	URL    string
	Number int
	// Unchanged: the base branch already holds this exact workflow, so no
	// branch or pull request was made (the secret was still set).
	Unchanged bool
}

// Refused reports whether GitHub refused the app's token for what was asked:
// usually a permission the installation has not accepted yet.
func Refused(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden)
}

// step names what failed in front of GitHub's own answer, so the person
// knows which of the calls was refused.
func step(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("could not %s: %w", what, err)
}

// PublishWorkflow sets the repository secret, then adds the workflow on its
// branch and opens (or finds) the pull request. The secret comes first, so a
// workflow that is merged finds it.
func (c *Client) PublishWorkflow(ctx context.Context, tok, repo string, in WorkflowPull) (res WorkflowPullResult, err error) {
	defer func() {
		if err != nil {
			res.URL, res.Number, res.Unchanged = "", 0, false
		}
	}()
	head := in.Head
	if head == "" {
		return WorkflowPullResult{}, errors.New("there is no branch to put the workflow on")
	}
	// The base branch already has this workflow: nothing to propose.
	if _, content, found, err := c.fileAt(ctx, tok, repo, in.Base, in.Path); err != nil {
		return res, step("read the workflow on "+in.Base, err)
	} else if found && content == in.Content {
		res.Unchanged = true
		return res, nil
	}
	baseHead, err := c.BranchHead(ctx, tok, repo, in.Base)
	if err != nil {
		return res, step("read the branch "+in.Base, err)
	}
	if err := c.ensureBranch(ctx, tok, repo, head, baseHead); err != nil {
		return res, step("make the branch "+head, err)
	}
	sha, content, found, err := c.fileAt(ctx, tok, repo, head, in.Path)
	if err != nil {
		return res, step("read the workflow on "+head, err)
	}
	if !found || content != in.Content {
		msg := in.Message
		if msg == "" {
			msg = "Build on GitHub: the workflow Stackstead writes"
		}
		put := map[string]any{"message": msg, "content": base64.StdEncoding.EncodeToString([]byte(in.Content)), "branch": head}
		if found {
			put["sha"] = sha
		}
		if err := c.do(ctx, http.MethodPut, repoPath(repo)+"/contents/"+escapeSegments(in.Path), token(tok), put, nil); err != nil {
			return res, step("commit the workflow", err)
		}
	}
	pr, err := c.openPull(ctx, tok, repo, head, in)
	return pr, step("open the pull request", err)
}

// ensureBranch puts branch at sha: made if it is not there, and set back to
// sha (forced) if it is, so what the pull request shows is only what
// Stackstead commits next, whatever was added to the branch since.
func (c *Client) ensureBranch(ctx context.Context, tok, repo, branch, sha string) error {
	err := c.do(ctx, http.MethodGet, repoPath(repo)+"/git/ref/heads/"+escapeSegments(branch), token(tok), nil, nil)
	if err == nil {
		return c.do(ctx, http.MethodPatch, repoPath(repo)+"/git/refs/heads/"+escapeSegments(branch), token(tok), map[string]any{"sha": sha, "force": true}, nil)
	}
	if !IsNotFound(err) {
		return err
	}
	return c.do(ctx, http.MethodPost, repoPath(repo)+"/git/refs", token(tok), map[string]string{"ref": "refs/heads/" + branch, "sha": sha}, nil)
}

// fileAt reads a file's blob id and text at ref; found is false for none.
func (c *Client) fileAt(ctx context.Context, tok, repo, ref, path string) (sha, content string, found bool, err error) {
	var out struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		SHA      string `json:"sha"`
		Content  string `json:"content"`
	}
	err = c.do(ctx, http.MethodGet, repoPath(repo)+"/contents/"+escapeSegments(path)+"?ref="+url.QueryEscape(ref), token(tok), nil, &out)
	if IsNotFound(err) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	if out.Type != "file" || out.Encoding != "base64" {
		return "", "", false, fmt.Errorf("%s is not a file GitHub can show", path)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(out.Content, "\n", ""))
	return out.SHA, string(raw), true, err
}

// openPull finds the open pull request from head, or opens it. head is
// asked about with the repository's owner, as GitHub's filter needs.
func (c *Client) openPull(ctx context.Context, tok, repo, head string, in WorkflowPull) (WorkflowPullResult, error) {
	owner, _, _ := strings.Cut(repo, "/")
	var open []struct {
		Number int    `json:"number"`
		URL    string `json:"html_url"`
	}
	q := "?state=open&head=" + url.QueryEscape(owner+":"+head) + "&base=" + url.QueryEscape(in.Base)
	if err := c.do(ctx, http.MethodGet, repoPath(repo)+"/pulls"+q, token(tok), nil, &open); err != nil {
		return WorkflowPullResult{}, err
	}
	if len(open) > 0 {
		return WorkflowPullResult{URL: open[0].URL, Number: open[0].Number}, nil
	}
	var made struct {
		Number int    `json:"number"`
		URL    string `json:"html_url"`
	}
	body := map[string]string{"title": in.Title, "head": head, "base": in.Base, "body": in.Body}
	if err := c.do(ctx, http.MethodPost, repoPath(repo)+"/pulls", token(tok), body, &made); err != nil {
		return WorkflowPullResult{}, err
	}
	return WorkflowPullResult{URL: made.URL, Number: made.Number}, nil
}

// PublishWorkflow does it as the installation. ErrAccessRemoved when GitHub
// no longer lets the app in.
func (a *Access) PublishWorkflow(ctx context.Context, installationID int64, repo string, in WorkflowPull) (WorkflowPullResult, error) {
	app, err := a.App(ctx)
	if err != nil {
		return WorkflowPullResult{}, err
	}
	// The write permissions are held by this token alone, for this repository.
	tok, err := a.ScopedToken(ctx, installationID, PublishScope(repo))
	if err != nil {
		return WorkflowPullResult{}, err
	}
	out, err := app.Client.PublishWorkflow(ctx, tok, repo, in)
	return out, a.refused(app, installationID, err)
}
