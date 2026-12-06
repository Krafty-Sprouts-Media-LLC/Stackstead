package assistant

// Proposals (#907): the assistant may suggest a change, never make one. The
// propose_change tool writes nothing: it checks that the person may see the
// part and may do the change, then hands the dashboard a proposal, which is
// drawn under the answer as a card. Only the person's Apply runs the action,
// as them, through the same call the settings pages make, so its
// confirmation, role check and Activity record are the action's own. Two
// kinds can be applied from the card, both medium risk at most; nothing the
// actions mark RiskNeverAI can be proposed. A roll back is high risk, so its
// card has no Apply: it names the deploy to go back to and opens the
// Deployments tab's own Roll back question on it, where the person decides.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// ProposeTool is the name of the tool that suggests a change.
const ProposeTool = "propose_change"

// Proposal kinds.
const (
	ProposeMemory  = "memory"  // give a part a memory limit, then deploy it (service.update_settings, deploy.start)
	ProposeRestart = "restart" // restart a part (service.restart)
	// ProposeRollback points at the app's last deploy that can be rolled back
	// to. The card only opens the Roll back question; it applies nothing.
	ProposeRollback = "rollback"
)

// proposeMemoryMB are the limits a part may be proposed. They are a copy of
// the list an alert's memory fix offers (memorySizes in internal/alerts/fix.go):
// keep the two the same.
var proposeMemoryMB = []int{384, 512, 768, 1024, 2048, 3072}

// What a stored proposal came to. Empty is still open: the person has not chosen.
const (
	ProposalApplied  = "applied"
	ProposalDeclined = "declined"
)

// Proposal is a change the assistant suggests, for the person to apply or not.
// Everything but Why is worked out by Stackstead, not taken from the model:
// the card says what Apply changes in the app's own words.
type Proposal struct {
	// CallID is the tool call it came from; it names the proposal when its state is recorded.
	CallID      string    `json:"callId"`
	Kind        string    `json:"kind"`
	ServiceID   uuid.UUID `json:"serviceId"`
	Service     string    `json:"service"`
	Project     string    `json:"project"`
	Environment string    `json:"environment"`
	// CurrentMB is the part's memory limit now (0: none); MemoryMB the one proposed.
	CurrentMB int `json:"currentMb,omitempty"`
	MemoryMB  int `json:"memoryMb,omitempty"`
	// For a roll back: the app, the deploy to go back to (as the Deployments
	// tab names it), its tag or commit, and when it was made.
	ProjectID *uuid.UUID `json:"projectId,omitempty"`
	DeployID  *uuid.UUID `json:"deployId,omitempty"`
	DeployTag string     `json:"deployTag,omitempty"`
	DeployAt  *time.Time `json:"deployAt,omitempty"`
	// Outside is true when the page the person asked from is another app than the part's.
	Outside bool `json:"outside,omitempty"`
	// State is "", applied or declined, kept with the stored receipt so an old card cannot be applied again.
	State string `json:"state,omitempty"`
	// Why is the model's own reason, shown labelled as the assistant's.
	Why string `json:"why,omitempty"`
}

type proposeInput struct {
	Kind      string    `json:"kind"`
	ServiceID uuid.UUID `json:"serviceId"`
	MemoryMB  int       `json:"memoryMb"`
	Why       string    `json:"why"`
}

// ProposeSpec is the tool as the model sees it. It is offered only to a role
// that may make the change itself.
func ProposeSpec() ToolSpec {
	return ToolSpec{
		Name: ProposeTool,
		Description: "Suggest one change to a part for the person to approve. Nothing changes until they press Apply. " +
			"kind is \"memory\" (give the part memoryMb of memory, one of 384, 512, 768, 1024, 2048, 3072, then deploy it), \"restart\", or \"rollback\" (when the last deploy broke the app: Stackstead finds the deploy before it that can be gone back to, and the card opens the Roll back question for the person; you choose no deploy yourself). " +
			"why is one short sentence of reasons. Use it only after you looked and found the cause; suggest at most one change per answer.",
		Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["kind","serviceId","why"],"properties":{` +
			`"kind":{"type":"string","enum":["memory","restart","rollback"]},` +
			`"serviceId":{"type":"string","format":"uuid"},` +
			`"memoryMb":{"type":"integer"},` +
			`"why":{"type":"string","maxLength":300}}}`),
	}
}

// CanPropose says whether actor is offered the tool: a developer or more, as
// the actions need.
func CanPropose(actor actions.Actor) bool { return actor.Role.AtLeast(tenancy.RoleDeveloper) }

// propose checks a proposal and returns what the model is told and the
// receipt that carries the proposal to the dashboard. It changes nothing.
func (d ToolDeps) propose(ctx context.Context, actor actions.Actor, ws uuid.UUID, call ToolCall) (ToolResult, Receipt) {
	rc := Receipt{Tool: call.Name, TargetKind: "service"}
	fail := func(why string) (ToolResult, Receipt) {
		rc.Result, rc.Reason = mcp.Refused, why
		return ToolResult{CallID: call.ID, Content: why, IsError: true}, rc
	}
	if !CanPropose(actor) {
		return fail("This person may not make changes, so nothing was proposed.")
	}
	var in proposeInput
	dec := json.NewDecoder(strings.NewReader(string(call.Input)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.ServiceID == uuid.Nil {
		return fail("The proposal was not valid. Give kind, serviceId and why.")
	}
	p := Proposal{CallID: call.ID, Kind: in.Kind, ServiceID: in.ServiceID, Why: strings.TrimSpace(in.Why)}
	if len([]rune(p.Why)) > 300 {
		p.Why = string([]rune(p.Why)[:300])
	}
	// The part must be one the person may see: asked the way a page context is.
	if _, err := resolveContext(ctx, d.Pool, actor, ws, PageContext{Kind: "dock", ServiceID: &in.ServiceID}); err != nil {
		if errors.Is(err, projects.ErrNotFound) {
			return fail("Not found among what this person may see.")
		}
		return fail("The proposal could not be checked.")
	}
	var partKind string
	var project, env uuid.UUID
	var live *int64
	if err := d.Pool.QueryRow(ctx, `select s.name, s.kind, p.id, p.name, e.name, (s.live_settings ->> 'memoryBytes')::bigint, e.id
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.id = $1 and s.workspace_id = $2`, in.ServiceID, ws).Scan(&p.Service, &partKind, &project, &p.Project, &p.Environment, &live, &env); err != nil {
		return fail("Not found among what this person may see.")
	}
	rc.Target = in.ServiceID.String()
	switch in.Kind {
	case ProposeMemory:
		if partKind == "database" {
			return fail("A database's memory is not proposed here; it is set on the database's own Memory line.")
		}
		if !slices.Contains(proposeMemoryMB, in.MemoryMB) {
			return fail("memoryMb must be one of 384, 512, 768, 1024, 2048, 3072.")
		}
		p.MemoryMB = in.MemoryMB
		if live != nil {
			p.CurrentMB = int(*live >> 20)
		}
	case ProposeRestart:
	case ProposeRollback:
		to, err := rollbackTo(ctx, d.Pool, ws, env, in.ServiceID)
		if err != nil {
			return fail("The deploys could not be read, so no roll back was suggested.")
		}
		if to == nil {
			return fail("There is no earlier deploy of this part to go back to. One built from Git is not rolled back: an earlier commit is deployed again instead.")
		}
		at := to.CreatedAt
		p.ProjectID, p.DeployID, p.DeployAt = &project, &to.ID, &at
		p.DeployTag = to.Tag
	default:
		return fail("kind must be memory, restart or rollback.")
	}
	p.Outside = d.outsidePage(ctx, project)
	rc.Result, rc.Proposal = "proposed", &p
	if in.Kind == ProposeRollback {
		return ToolResult{CallID: call.ID, Content: "Shown to the person as a card that opens the Roll back question for the deploy of " + p.DeployAt.UTC().Format("2 Jan 15:04 UTC") + ". Nothing has changed; they decide there."}, rc
	}
	return ToolResult{CallID: call.ID, Content: "Shown to the person with an Apply button. Nothing has changed and nothing will until they press it."}, rc
}

// rollbackTo is the newest deploy of the part's environment that covered the
// part and can be rolled back to, by the Deployments tab's own rule
// (canRollBack in web/src/routes/apps/deploy-entries.ts: keep the two the
// same): some of it went live, it is not what runs now, and it was not built
// from Git. nil when there is none.
func rollbackTo(ctx context.Context, q db.Querier, ws, env, part uuid.UUID) (*deploys.Entry, error) {
	list, err := deploys.Entries(ctx, q, ws, env, deploys.EntryFilter{Part: &part, Limit: 30})
	if err != nil {
		return nil, err
	}
	for i, e := range list.Deploys {
		wentLive := e.State == "succeeded" || e.State == "partial"
		if e.State == "cancelled" {
			for _, pr := range e.Parts {
				wentLive = wentLive || pr.State == "live"
			}
		}
		if wentLive && !e.Live && !e.VersionLive && e.Source != "git" {
			return &list.Deploys[i], nil
		}
	}
	return nil, nil
}

// outsidePage is true when the person's page is an app (or a part of one)
// other than project: the card then says the part is not the one on screen.
func (d ToolDeps) outsidePage(ctx context.Context, project uuid.UUID) bool {
	var page uuid.UUID
	switch {
	case d.Page.ProjectID != nil:
		page = *d.Page.ProjectID
	case d.Page.ServiceID != nil:
		if err := d.Pool.QueryRow(ctx, `select e.project_id from services s join environments e on e.id = s.environment_id where s.id = $1`,
			*d.Page.ServiceID).Scan(&page); err != nil {
			return false
		}
	default:
		return false
	}
	return page != project
}

// ErrProposalChanged is a proposal that is not in the state the caller expected.
var ErrProposalChanged error = sentence("This suggestion was already applied or turned down.")

// SetProposalState records what became of a proposal in the stored receipt, if
// it is still in state from. Only "" to applied or declined exists: a card that
// is applied or turned down is never open again. Done under a lock.
func SetProposalState(ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, conv uuid.UUID, callID, from, to string) error {
	if from != "" || (to != ProposalApplied && to != ProposalDeclined) {
		return ErrBadContext
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `select id, content from assistant_messages where conversation_id = $1 and role = 'tool' order by at, id for update`, conv)
	if err != nil {
		return err
	}
	type row struct {
		id  uuid.UUID
		raw []byte
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.raw)
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		var m Message
		if json.Unmarshal(x.raw, &m) != nil {
			continue
		}
		for i := range m.ToolResults {
			rc := m.ToolResults[i].Receipt
			if m.ToolResults[i].CallID != callID || rc == nil || rc.Proposal == nil {
				continue
			}
			if rc.Proposal.State != from {
				return ErrProposalChanged
			}
			rc.Proposal.State = to
			raw, err := json.Marshal(m)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update assistant_messages set content = $2 where id = $1`, x.id, raw); err != nil {
				return err
			}
			return tx.Commit(ctx)
		}
	}
	return ErrNoConversation
}
