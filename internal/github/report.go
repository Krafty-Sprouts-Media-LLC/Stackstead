package github

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

// What goes back to GitHub (design 5.4): a check on the deployed commit
// for each service, and a deployment for each environment with the live
// address. Nothing here returns an error. GitHub being slow, down or gone
// is written to the log and the deploy carries on.

// maxCheckSummary is the most GitHub takes in a check's summary.
const maxCheckSummary = 65535

// TokenSource makes installation tokens. *App is one.
type TokenSource interface {
	Token(ctx context.Context, installationID int64) (string, error)
}

// ServiceCheck is one service's check on one commit.
type ServiceCheck struct {
	InstallationID int64
	Repo           string // owner/name
	SHA            string // the deployed commit in full, never a branch
	Service        string
	DetailsURL     string // the deployment's page in Stackstead
	ID             int64  // GitHub's id once Start told it; 0 before
}

// Reporter tells GitHub how a deploy is going. A nil Reporter says nothing.
type Reporter struct {
	Client *Client
	Tokens TokenSource
	Logf   func(string, ...any)
}

// Start adds the check as queued and gives GitHub's id for it, or 0 when
// GitHub could not be told.
func (r *Reporter) Start(ctx context.Context, c ServiceCheck) int64 {
	tok, ok := r.ready(ctx, c.InstallationID, c.Repo, c.SHA, "the check for "+c.Service)
	if !ok {
		return 0
	}
	id, err := r.Client.CreateCheckRun(ctx, tok, c.Repo, CheckRunInput{
		Name: checkName(c.Service), HeadSHA: c.SHA, Status: "queued", DetailsURL: c.DetailsURL,
	})
	if err != nil {
		r.logf("github: the check for %s on %s was not added: %v", c.Service, c.Repo, err)
		return 0
	}
	return id
}

// Step shows the pipeline's current step on the check. It does nothing
// when Start never reached GitHub.
func (r *Reporter) Step(ctx context.Context, c ServiceCheck, title string) {
	if r == nil || c.ID == 0 {
		return
	}
	tok, ok := r.ready(ctx, c.InstallationID, c.Repo, c.SHA, "the check for "+c.Service)
	if !ok {
		return
	}
	err := r.Client.UpdateCheckRun(ctx, tok, c.Repo, c.ID, CheckRunInput{
		Status: "in_progress",
		Output: &CheckOutput{Title: title, Summary: withLink("Stackstead is deploying this commit.", c.DetailsURL)},
	})
	if err != nil {
		r.logf("github: the check for %s on %s was not updated: %v", c.Service, c.Repo, err)
	}
}

// Finish ends the check as a success or a failure, with the reason and a
// link to the deployment. When Start never reached GitHub it adds the
// check already finished, so the commit still shows how it went. It gives
// the check's id, or 0 when there is none.
func (r *Reporter) Finish(ctx context.Context, c ServiceCheck, ok bool, summary string) int64 {
	tok, ready := r.ready(ctx, c.InstallationID, c.Repo, c.SHA, "the check for "+c.Service)
	if !ready {
		return 0
	}
	in := CheckRunInput{Status: "completed", Conclusion: "failure", DetailsURL: c.DetailsURL,
		Output: &CheckOutput{Title: "The deploy failed", Summary: withLink(summary, c.DetailsURL)}}
	if ok {
		in.Conclusion, in.Output.Title = "success", "Deployed"
	}
	if c.ID != 0 {
		if err := r.Client.UpdateCheckRun(ctx, tok, c.Repo, c.ID, in); err != nil {
			r.logf("github: the check for %s on %s was not finished: %v", c.Service, c.Repo, err)
		}
		return c.ID
	}
	in.Name, in.HeadSHA = checkName(c.Service), c.SHA
	id, err := r.Client.CreateCheckRun(ctx, tok, c.Repo, in)
	if err != nil {
		r.logf("github: the check for %s on %s was not added: %v", c.Service, c.Repo, err)
		return 0
	}
	return id
}

// Cancel ends the check as cancelled: the deploy stopped before going live
// because a newer push replaced it or someone cancelled it. It does
// nothing when Start never reached GitHub.
func (r *Reporter) Cancel(ctx context.Context, c ServiceCheck, summary string) {
	if r == nil || c.ID == 0 {
		return
	}
	tok, ok := r.ready(ctx, c.InstallationID, c.Repo, c.SHA, "the check for "+c.Service)
	if !ok {
		return
	}
	err := r.Client.UpdateCheckRun(ctx, tok, c.Repo, c.ID, CheckRunInput{Status: "completed", Conclusion: "cancelled", DetailsURL: c.DetailsURL,
		Output: &CheckOutput{Title: "Not deployed", Summary: withLink(summary, c.DetailsURL)}})
	if err != nil {
		r.logf("github: the check for %s on %s was not cancelled: %v", c.Service, c.Repo, err)
	}
}

// DeploymentEnvironment is the GitHub environment Stackstead records a
// workspace environment's deployments under.
func DeploymentEnvironment(env string) string { return "stackstead/" + env }

// Deployed records a deployment of the commit to the environment, with
// its live address when it has one. GitHub marks the environment's older
// deployments inactive.
func (r *Reporter) Deployed(ctx context.Context, installationID int64, repo, sha, environment, liveURL string) {
	tok, ok := r.ready(ctx, installationID, repo, sha, "the deployment to "+environment)
	if !ok {
		return
	}
	// production_environment stays false: GitHub only retires older
	// deployments by itself in environments it does not call production,
	// and the name here is the workspace's own.
	// The environment is named stackstead/<name>, so recording it never
	// creates or retires the repository's own environments, or other tools'
	// deployments under the same name (#594).
	id, err := r.Client.CreateDeployment(ctx, tok, repo, DeploymentInput{
		Ref: sha, Environment: DeploymentEnvironment(environment), RequiredContexts: []string{},
	})
	if err != nil {
		r.logf("github: the deployment to %s on %s was not recorded: %v", environment, repo, err)
		return
	}
	err = r.Client.CreateDeploymentStatus(ctx, tok, repo, id, DeploymentStatusInput{
		State: "success", EnvironmentURL: liveURL, AutoInactive: true,
	})
	if err != nil {
		r.logf("github: the deployment to %s on %s was not marked live: %v", environment, repo, err)
	}
}

// ready gives a token for the installation, or false (with a line in the
// log) when there is nothing to report on or nobody to report as.
func (r *Reporter) ready(ctx context.Context, installationID int64, repo, sha, what string) (string, bool) {
	if r == nil || r.Client == nil || r.Tokens == nil {
		return "", false
	}
	if !fullCommit(sha) {
		r.logf("github: %s on %s was not reported: %q is not a full commit id", what, repo, sha)
		return "", false
	}
	tok, err := r.Tokens.Token(ctx, installationID)
	if err != nil {
		r.logf("github: %s on %s was not reported: %v", what, repo, err)
		return "", false
	}
	return tok, true
}

func (r *Reporter) logf(format string, a ...any) {
	if r.Logf != nil {
		r.Logf(format, a...)
	}
}

func checkName(service string) string { return "Stackstead: " + service }

// fullCommit tells a whole commit id (SHA-1 or SHA-256) from a branch, a
// tag or a short id, which GitHub would resolve to whatever they point at
// by then.
func fullCommit(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// withLink puts a link to the deployment under the text, cutting the text
// (never the link) to what GitHub takes.
func withLink(text, detailsURL string) string {
	link := ""
	if detailsURL != "" {
		link = fmt.Sprintf("\n\n[Open this deployment in Stackstead](%s)", detailsURL)
	}
	room := maxCheckSummary - len(link)
	if len(text) > room {
		const cut = "\n\n(cut short)"
		text = text[:room-len(cut)]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
		text += cut
	}
	if out := strings.TrimSpace(text + link); out != "" {
		return out
	}
	return "No details."
}
