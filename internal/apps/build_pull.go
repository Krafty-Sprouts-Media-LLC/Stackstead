// Setting Build on GitHub up in the repository (#1800): the workflow goes in
// as a pull request through the GitHub App, and the app's deploy token goes
// into the repository's secrets.
package apps

import "context"

// BuildPublisher puts the workflow into a repository and its secret beside
// it, as the app's GitHub installation.
type BuildPublisher interface {
	// PublishWorkflow does it all, or says why not. It is safe to repeat.
	PublishWorkflow(ctx context.Context, installationID int64, repo string, in PublishInput) (PublishResult, error)
}

// PublishInput is what goes to the repository.
type PublishInput struct {
	Branch   string // the branch the pull request is opened against
	Workflow string // the text of the workflow file
	Secret   string // the deploy token, set as the repository secret SecretName
}

// PublishResult says what the repository now has.
type PublishResult struct {
	PullRequestURL string
	PullRequest    int
	// Unchanged is true when the repository's branch already holds this
	// exact workflow: nothing was opened.
	Unchanged bool
}
