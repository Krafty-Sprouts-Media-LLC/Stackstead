// Putting Build on GitHub into a repository (#1800), as the GitHub App: the
// app's deploy token goes into the repository's Actions secrets, sealed with
// the repository's public key (libsodium's sealed box, which only GitHub can
// open), and the workflow goes in on a branch of its own and is opened as a
// pull request. The branch is never merged and the base branch never
// written; the person merges. Doing it again changes only what differs.
package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/crypto/nacl/box"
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
	// SecretName and Secret are the repository secret the workflow reads.
	// Secret is sealed before it is sent and is in no other request.
	SecretName string
	Secret     string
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
	// SecretSet: the repository's secret was changed. It is true even when a
	// later step failed, so the caller knows the secret no longer holds
	// what it held before.
	SecretSet bool
}

// SealSecret seals value with a repository's public key (base64, as GitHub's
// Actions secrets API gives it) the way GitHub asks: a sealed box, so that
// each seal is different and only the repository can open it.
func SealSecret(publicKey, value string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(raw) != 32 {
		return "", errors.New("the repository's public key is not one GitHub's secrets use")
	}
	var pub [32]byte
	copy(pub[:], raw)
	sealed, err := box.SealAnonymous(nil, []byte(value), &pub, rand.Reader)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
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
	if in.Secret != "" {
		if err := step("set the repository's secret "+in.SecretName, c.setSecret(ctx, tok, repo, in.SecretName, in.Secret)); err != nil {
			return WorkflowPullResult{}, err
		}
		res.SecretSet = true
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
	pr.SecretSet = res.SecretSet
	return pr, step("open the pull request", err)
}

// setSecret seals value with the repository's key and stores it.
func (c *Client) setSecret(ctx context.Context, tok, repo, name, value string) error {
	var key struct {
		ID  string `json:"key_id"`
		Key string `json:"key"`
	}
	if err := c.do(ctx, http.MethodGet, repoPath(repo)+"/actions/secrets/public-key", token(tok), nil, &key); err != nil {
		return err
	}
	sealed, err := SealSecret(key.Key, value)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, repoPath(repo)+"/actions/secrets/"+url.PathEscape(name), token(tok),
		map[string]string{"encrypted_value": sealed, "key_id": key.ID}, nil)
}

// ensureBranch makes branch at sha unless it exists. One that exists is kept
// as it is: the person may have added to it, and nothing is forced.
func (c *Client) ensureBranch(ctx context.Context, tok, repo, branch, sha string) error {
	err := c.do(ctx, http.MethodGet, repoPath(repo)+"/git/ref/heads/"+escapeSegments(branch), token(tok), nil, nil)
	if err == nil {
		return nil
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
