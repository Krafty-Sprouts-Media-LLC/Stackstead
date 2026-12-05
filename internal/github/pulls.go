// Pull requests, for previews (#1306, decision 0019). A delivery only says
// that something changed: the pull request is read from GitHub by its
// repository's id, never its name, so a renamed or transferred repository
// is still the same one, and what is read now wins over the delivery's
// order.
package github

import (
	"context"
	"strconv"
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
