// Pull requests, for previews (#1306, decision 0019). A delivery only says
// that something changed: the pull request is read from GitHub by its
// repository's id, never its name, so a renamed or transferred repository
// is still the same one, and what is read now wins over the delivery's
// order.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// PullRequest is the part of a pull request previews read.
type PullRequest struct {
	Number int    `json:"number"`
	State  string `json:"state"` // open or closed
	Title  string `json:"title"`
	Base   struct {
		Ref  string `json:"ref"`
		Repo struct {
			ID       int64  `json:"id"`
			FullName string `json:"full_name"`
			Private  bool   `json:"private"`
		} `json:"repo"`
	} `json:"base"`
	Head struct {
		SHA  string `json:"sha"`
		Repo *struct {
			ID int64 `json:"id"`
		} `json:"repo"` // null when the fork was deleted
	} `json:"head"`
	User struct {
		Login string `json:"login"`
		Type  string `json:"type"` // User, Bot, Organization
	} `json:"user"`
	AuthorAssociation string `json:"author_association"`
}

// Outside says whether a pull request is treated as a fork's (decision
// 0019, "Who is trusted"), and why: its head repository is not the base
// repository or is gone, its author is a bot, or its author is not the
// repository's owner or a member of its organisation.
func (p PullRequest) Outside() (bool, string) {
	switch {
	case p.Head.Repo == nil:
		return true, "its fork was deleted"
	case p.Head.Repo.ID != p.Base.Repo.ID:
		return true, "from a fork"
	case p.User.Type == "Bot":
		return true, "from a bot"
	case p.AuthorAssociation != "OWNER" && p.AuthorAssociation != "MEMBER":
		return true, "from outside"
	}
	return false, ""
}

// Pull reads pull request number of the repository with id repoID.
func (c *Client) Pull(ctx context.Context, tok string, repoID int64, number int) (PullRequest, error) {
	var p PullRequest
	err := c.do(ctx, "GET", "/repositories/"+strconv.FormatInt(repoID, 10)+"/pulls/"+strconv.Itoa(number), token(tok), nil, &p)
	return p, err
}

// Pull reads a pull request as the installation.
func (a *Access) Pull(ctx context.Context, installationID, repoID int64, number int) (PullRequest, error) {
	app, tok, err := a.as(ctx, installationID)
	if err != nil {
		return PullRequest{}, err
	}
	p, err := app.Client.Pull(ctx, tok, repoID, number)
	return p, a.refused(app, installationID, err)
}

// OpenPull is one open pull request, as the daily check reads it.
type OpenPull struct {
	Number int `json:"number"`
	Head   struct {
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

// maxOpenPages bounds the daily check's paging: 50 pages of 100.
const maxOpenPages = 50

// OpenPulls lists the open pull requests of the repository with id
// repoID, every page (decision 0019, "The daily check"). etag is the one
// a previous read returned: when GitHub answers 304 to it, unchanged is
// true and nothing else is returned, and the read counts against no rate
// limit. An etag is only returned when the list fits on one page.
func (c *Client) OpenPulls(ctx context.Context, tok string, repoID int64, etag string) (list []OpenPull, newETag string, unchanged bool, err error) {
	base := strings.TrimRight(c.API, "/") + "/repositories/" + strconv.FormatInt(repoID, 10) + "/pulls?state=open&per_page=100&page="
	for page := 1; page <= maxOpenPages; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+strconv.Itoa(page), nil)
		if err != nil {
			return nil, "", false, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		req.Header.Set("User-Agent", "Stackstead")
		req.Header.Set("Authorization", token(tok))
		if page == 1 && etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		hc := c.HTTP
		if hc == nil {
			hc = http.DefaultClient
		}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, "", false, fmt.Errorf("could not reach GitHub: %w", err)
		}
		if page == 1 && resp.StatusCode == http.StatusNotModified {
			_ = resp.Body.Close()
			return nil, etag, true, nil
		}
		if resp.StatusCode >= 300 {
			e := errorOf(resp, time.Now())
			_ = resp.Body.Close()
			return nil, "", false, e
		}
		var got []OpenPull
		err = json.NewDecoder(resp.Body).Decode(&got)
		_ = resp.Body.Close()
		if err != nil {
			return nil, "", false, fmt.Errorf("GitHub's list of pull requests could not be read: %w", err)
		}
		list = append(list, got...)
		if !strings.Contains(resp.Header.Get("Link"), `rel="next"`) {
			if page == 1 {
				newETag = resp.Header.Get("ETag")
			}
			return list, newETag, false, nil
		}
	}
	return nil, "", false, fmt.Errorf("the repository has more than %d open pull requests", maxOpenPages*100)
}

// OpenPulls lists a repository's open pull requests as the installation.
func (a *Access) OpenPulls(ctx context.Context, installationID, repoID int64, etag string) ([]OpenPull, string, bool, error) {
	app, tok, err := a.as(ctx, installationID)
	if err != nil {
		return nil, "", false, err
	}
	list, newETag, unchanged, err := app.Client.OpenPulls(ctx, tok, repoID, etag)
	return list, newETag, unchanged, a.refused(app, installationID, err)
}

// PreviewComment writes a pull request's one preview comment (decision
// 0019, "What the pull request is told"): a new one when id is 0, else it
// edits comment id; one deleted on GitHub meanwhile is written anew. It
// returns the comment's id. Pull requests take issue comments, which the
// app's pull_requests write permission allows.
func (c *Client) PreviewComment(ctx context.Context, tok string, repoID int64, number int, id int64, body string) (int64, error) {
	repo := "/repositories/" + strconv.FormatInt(repoID, 10)
	in := map[string]string{"body": body}
	var out struct {
		ID int64 `json:"id"`
	}
	if id != 0 {
		err := c.do(ctx, http.MethodPatch, repo+"/issues/comments/"+strconv.FormatInt(id, 10), token(tok), in, &out)
		if !IsNotFound(err) {
			if err == nil && out.ID == 0 {
				out.ID = id
			}
			return out.ID, err
		}
	}
	err := c.do(ctx, http.MethodPost, repo+"/issues/"+strconv.Itoa(number)+"/comments", token(tok), in, &out)
	return out.ID, err
}

// PreviewComment writes a preview comment as the installation.
func (a *Access) PreviewComment(ctx context.Context, installationID, repoID int64, number int, id int64, body string) (int64, error) {
	app, tok, err := a.as(ctx, installationID)
	if err != nil {
		return 0, err
	}
	got, err := app.Client.PreviewComment(ctx, tok, repoID, number, id, body)
	return got, a.refused(app, installationID, err)
}
