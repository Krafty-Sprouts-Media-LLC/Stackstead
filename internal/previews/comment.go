// #1306 step 4e: each pull request with a preview is told how it goes in
// one comment, written once and edited as the preview changes (decision
// 0019, "What the pull request is told"). On a private repository it gives
// the reason and a link to the deployment in the dashboard; on a public one
// it says only fixed words. Neither ever shows a password, a secret, a
// variable's value or the server.
package previews

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// told is what a comment says about one preview.
type told struct {
	app       string
	private   bool
	state     string
	reason    string
	hasCopy   bool
	address   string // https address of the copy's main part, once it answers
	password  bool   // the address asks for the preview password
	certReady bool   // the app domain's wildcard certificate is there
	details   string // the deployment's page in the dashboard
	commented bool   // a comment was written before
}

// word is the state's fixed words (public repositories say only these),
// or "" when the pull request is not told anything.
func (t told) word() string {
	switch t.state {
	case StateWaiting:
		return "Waiting"
	case StateWaitingApproval:
		return "Waiting for approval"
	case StateNotApproved:
		return "Not approved in 7 days"
	case StateDeclined:
		return "Declined"
	case StateNever:
		return "Not made"
	case StateReady, StateMaking, StateBuilding:
		return "Building"
	case StateRunning:
		if !t.certReady {
			return "Certificate pending"
		}
		return "Ready"
	case StateFailed:
		return "Failed"
	case StateClosed:
		if !t.hasCopy {
			return "Deleted"
		}
		return "Closed"
	}
	return ""
}

// body is the comment for t, or "" when nothing is said: a pull request
// is not told about a preview that never was one (previews off, not read
// yet), and a closed one it was never told about is left alone.
func (t told) body() string {
	w := t.word()
	if w == "" || !t.commented && (t.state == StateClosed) {
		return ""
	}
	var b strings.Builder
	if t.private {
		fmt.Fprintf(&b, "**Stackstead preview of %s: %s**\n\n", mdText(t.app), w)
	} else {
		// A public repository is not told the app's name either.
		fmt.Fprintf(&b, "**Stackstead preview: %s**\n\n", w)
	}
	switch {
	case t.state == StateNever:
		b.WriteString("Previews are not made for pull requests from outside here.\n\n")
	case t.private && t.reason != "":
		b.WriteString(mdText(t.reason) + "\n\n")
	case !t.private && t.state == StateFailed:
		b.WriteString("An admin can see why in Stackstead.\n\n")
	}
	if t.state == StateRunning && t.certReady && t.address != "" {
		fmt.Fprintf(&b, "Address: %s", t.address)
		if t.password {
			b.WriteString(" (it asks for the preview password, which an admin can give you)")
		}
		b.WriteString("\n\n")
	}
	if t.private && t.details != "" && t.state != StateClosed {
		fmt.Fprintf(&b, "[The deployment in Stackstead](%s)\n\n", t.details)
	}
	b.WriteString("<sub>Stackstead edits this comment as the preview changes.</sub>")
	return b.String()
}

// mdText keeps text from GitHub or a person from making links, mentions or
// markup in the comment.
func mdText(s string) string {
	r := strings.NewReplacer("&", "&amp;", "\\", "\\\\", "*", "\\*", "_", "\\_", "`", "\\`", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;",
		"@", "@\u200b", "#", "\\#", "|", "\\|", "\n", " ", "\r", " ")
	return r.Replace(s)
}

// Comments writes the comment of each preview that changed since it was
// last looked at. A running one whose comment gives no address yet (its
// certificate or its address record is not there) is looked at again
// once a minute, apart, so those never hold up the changed ones; so is one
// GitHub could not take just then (#1432).
func (e *Engine) Comments(ctx context.Context) {
	if e.Comment == nil {
		return
	}
	for _, q := range []string{
		`select id from previews where state not in ('new', 'off') and (comment_at is null or updated_at > comment_at)
			order by updated_at, id limit 50`,
		`select id from previews where comment_at <= now() - interval '1 minute' and (state = 'running' and comment_said not like '%Address: %'
				or state not in ('new', 'off') and comment_said = '' and comment_problem <> '')
			order by comment_at, id limit 20`,
	} {
		rows, err := e.Pool.Query(ctx, q)
		if err != nil {
			e.logf("previews: %v", err)
			return
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			e.logf("previews: %v", err)
			return
		}
		for _, id := range ids {
			if err := e.comment(ctx, id); err != nil {
				e.logf("preview %s: %v", id, err)
			}
		}
	}
}

// passing says whether err is GitHub being unable to answer now (down, or a
// rate limit), not a refusal. No answer at all counts only for an edit: a
// new comment may have been written, and trying again would write a second.
func passing(err error, edit bool) bool {
	var gh *github.Error
	if errors.As(err, &gh) {
		return gh.Status >= 500 || gh.Status == http.StatusTooManyRequests || !gh.Until.IsZero()
	}
	var ne net.Error
	return edit && errors.As(err, &ne)
}

// comment writes one preview's comment if what it says changed. A refusal
// from GitHub is noted on the preview and not tried again until what the
// comment says changes (decision 0019's failure table): the preview
// carries on either way.
func (e *Engine) comment(ctx context.Context, id uuid.UUID) error {
	var t told
	var looked time.Time
	var ws uuid.UUID
	var env *uuid.UUID
	var inst, repo, commentID int64
	var number int
	var said string
	var dep *uuid.UUID
	var appDomain string
	err := e.Pool.QueryRow(ctx, `select now(), coalesce((select app_domain from workspaces where id = p.workspace_id), ''), p.workspace_id, pr.name, p.private, p.state, p.reason, p.environment_id, p.installation_id, p.repo_id, p.number,
			coalesce(p.comment_id, 0), p.comment_said, p.deployment_id,
			coalesce(r.password, true) or p.outside or p.copy_outside,
			exists (select 1 from certificates c join workspaces w on w.id = c.workspace_id
				where c.workspace_id = p.workspace_id and c.hosts = array['*.' || w.app_domain] and c.cert_sealed is not null and c.not_after > now())
		from previews p join projects pr on pr.id = p.project_id left join preview_rules r on r.project_id = p.project_id
		where p.id = $1`, id).Scan(&looked, &appDomain, &ws, &t.app, &t.private, &t.state, &t.reason, &env, &inst, &repo, &number,
		&commentID, &said, &dep, &t.password, &t.certReady)
	if err != nil {
		return err
	}
	t.hasCopy = env != nil
	t.commented = commentID != 0
	if t.private && dep != nil && e.DetailsURL != nil {
		t.details = e.DetailsURL(ws, *dep)
	}
	if env != nil && t.state == StateRunning {
		parts, err := services.InEnvironment(ctx, e.Pool, ws, *env)
		if err != nil {
			return err
		}
		for _, x := range parts {
			// Only an address under the app domain, which its wildcard
			// certificate covers: the stand-in address used while the
			// app-domain record is not Stackstead's names the server's IP.
			h := domains.Temporary(ctx, e.Pool, x)
			if appDomain != "" && strings.HasSuffix(h, "."+appDomain) && (t.address == "" || x.Name == "web") {
				t.address = "https://" + h
			}
		}
	}
	body := t.body()
	if body == "" || body == said {
		_, err := e.Pool.Exec(ctx, `update previews set comment_at = $2 where id = $1`, id, looked)
		return err
	}
	got, werr := e.Comment(ctx, inst, repo, number, commentID, body)
	problem := ""
	if werr != nil {
		e.logf("preview %s: comment not posted: %v", id, werr)
		problem = clipText(werr.Error(), 300)
		got = commentID
		if passing(werr, commentID != 0) {
			body = "" // not said: tried again in a minute
		}
	}
	var keep *int64
	if got != 0 {
		keep = &got
	}
	_, err = e.Pool.Exec(context.WithoutCancel(ctx), `update previews set comment_id = $2, comment_said = $3, comment_problem = $4, comment_at = $5 where id = $1`,
		id, keep, body, problem, looked)
	return err
}
