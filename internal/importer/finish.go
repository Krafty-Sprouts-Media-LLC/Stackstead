package importer

// Finishing a move (design section 7): once every item is switched or left
// behind, the helper removes the move's line from each Dokploy server, the
// sealed keys are deleted, and the move is kept as a record in Activity
// with no secrets. If a line could not be removed, finish still completes
// and the screen keeps that server's removal line.

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func finish(ctx context.Context, tx pgx.Tx, d Deps, m Move) (actions.Result, error) {
	if m.State == StateFinished || m.State == StateCancelled {
		return actions.Result{}, actions.Invalid("This move is already over.")
	}
	var open, switched, stays int
	if err := tx.QueryRow(ctx, `select count(*) filter (where state not in ('switched', 'stays')), count(*) filter (where state = 'switched'),
		count(*) filter (where state = 'stays') from import_items where move_id = $1 and service_id is not null`, m.ID).Scan(&open, &switched, &stays); err != nil {
		return actions.Result{}, err
	}
	if open > 0 {
		return actions.Result{}, actions.Invalid(fmt.Sprintf("%d items are not switched yet. Switch each service, or start it on Dokploy again and leave it behind, before finishing.", open))
	}
	hosts, err := Hosts(ctx, tx, m.ID)
	if err != nil {
		return actions.Result{}, err
	}
	var left []HostLines
	var key []byte
	if m.SSHPrivateSealed != nil {
		key, _ = d.Box.Open(m.SSHPrivateSealed, keyAAD(m.ID))
	}
	for _, h := range hosts {
		forgot := false
		if d.Runner != nil && d.Runner.Jobs != nil && key != nil && h.Fingerprint != nil && m.TargetServerID != nil {
			port := h.Port
			if port == 0 {
				port = 22
			}
			res, err := d.Runner.Jobs.RunJob(ctx, *m.TargetServerID, proto.Job{ID: uuid.NewString(), Kind: proto.JobImportForget, Import: &proto.ImportJob{
				Address: net.JoinHostPort(h.Address, strconv.Itoa(port)), PrivateKey: key, Fingerprint: *h.Fingerprint, MoveID: m.ID.String()}}, nil)
			forgot = err == nil && res.OK
		}
		if !forgot {
			left = append(left, HostLines{DokployServerID: h.DokployServerID, Name: h.Name, Address: h.Address, RemoveLine: RemoveLine(m.ID)})
		}
	}
	if _, err := tx.Exec(ctx, `update import_moves set api_key_sealed = null, ssh_private_sealed = null, state = 'finished', finished_at = now() where id = $1`, m.ID); err != nil {
		return actions.Result{}, err
	}
	if _, err := tx.Exec(ctx, `update import_items set secrets_sealed = null where move_id = $1`, m.ID); err != nil {
		return actions.Result{}, err
	}
	e := entry(m.ID, fmt.Sprintf("Finished the move from Dokploy: %d switched, %d left behind; its keys are deleted", switched, stays))
	e.Detail = map[string]any{"switched": switched, "stays": stays, "linesLeft": len(left)}
	return actions.Result{Output: map[string]any{"finished": true, "hosts": left}, Activity: e}, nil
}
