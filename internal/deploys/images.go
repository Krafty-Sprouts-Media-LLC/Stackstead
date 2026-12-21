// The images a server keeps and a rollback runs. An image built from Git
// is named by a tag no other build uses and recorded with its image ID, so
// a rollback runs exactly the image that ran, whatever the service builds
// from now. When that image is gone from the server, the rollback offers a
// copy from another server that has it or a rebuild from its commit, which
// is labelled as not the original image. It never rebuilds on its own.
package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// builtPrefix starts the name of every image built here from Git.
const builtPrefix = "stackstead/"

// imageCheckTimeout is how long a server is given to say whether it has an image.
const imageCheckTimeout = 20 * time.Second

// ImageMissingError is a rollback whose image is no longer on the server.
// The API answers 409 with the choices.
type ImageMissingError struct {
	Service  string   // the services whose image is missing
	Commit   string   // their commits, short
	Server   string   // the server that no longer has them
	Choices  []string // copy, rebuild
	CopyFrom []string // servers that still have them
}

func (e *ImageMissingError) Error() string {
	msg := "The image of " + e.Service + " built from " + e.Commit + " is no longer on " + e.Server + "."
	if len(e.CopyFrom) > 0 {
		return msg + " Copy it from " + strings.Join(e.CopyFrom, ", ") + ", which still has it, or rebuild it from its commit (a rebuild is not the exact same image)."
	}
	return msg + " Rebuild it from its commit (a rebuild is not the exact same image), or copy it from another server once one has it."
}

// keepImages lists the images a server keeps when it cleans up (#2056): for
// each service, the image that went live last, whatever its age; for an image
// built from Git (on the server or on GitHub), the one before it too, so a
// rollback to it needs no copy or rebuild; and an image a deploy in the past
// day made without taking it live, for a retry, unless a later deploy of that
// service went live. An older image from a registry is not kept: a rollback
// to it downloads it again. Coolify keeps 2, Dokku 1; this kept 5 per part.
func keepImages(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select d.snapshot, d.image_digests, d.status, d.finished_at > now() - $2::interval from deployments d join environments e on e.id = d.environment_id
		where e.server_id = $1 and d.snapshot is not null
		and (d.status = 'succeeded' or (d.image_digests is not null and d.status in ('failed', 'cancelled') and d.finished_at > now() - $2::interval))
		order by d.created_at desc`, serverID, fmt.Sprintf("%d seconds", int(KeepFor.Seconds())))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	live := map[uuid.UUID][]string{} // distinct images that went live, newest first
	var out []string
	for rows.Next() {
		var raw, rawDigests []byte
		var status Status
		var recent bool
		if err := rows.Scan(&raw, &rawDigests, &status, &recent); err != nil {
			return nil, err
		}
		var snaps map[uuid.UUID]ServiceSnapshot
		if json.Unmarshal(raw, &snaps) != nil {
			continue
		}
		var digests map[uuid.UUID]BuiltImage
		if len(rawDigests) > 0 {
			_ = json.Unmarshal(rawDigests, &digests)
		}
		for id, s := range snaps {
			image := s.Image + ":" + s.Tag
			fromGit := strings.HasPrefix(s.Image, builtPrefix) || digests[id].Digest != ""
			switch {
			case status != StatusSucceeded:
				// Made for a deploy that did not go live: kept for a retry, unless a
				// later deploy of the service went live (rows come newest first).
				if len(live[id]) == 0 {
					out = append(out, image)
				}
			case slices.Contains(live[id], image):
			case len(live[id]) == 0, fromGit && len(live[id]) < KeepBuilt:
				live[id] = append(live[id], image)
			}
		}
	}
	for _, images := range live {
		out = append(out, images...)
	}
	slices.Sort(out)
	return slices.Compact(out), rows.Err()
}

// missingImages asks the server which of the built images it no longer
// has (or has under another image ID). An error means it could not be asked.
func (e *Engine) missingImages(ctx context.Context, server uuid.UUID, images map[uuid.UUID]BuiltImage) (map[uuid.UUID]bool, error) {
	missing := map[uuid.UUID]bool{}
	for id, b := range images {
		res, err := e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobImage, Service: proto.DesiredService{Image: b.Image}, Timeout: imageCheckTimeout})
		if err != nil {
			return nil, err
		}
		if !res.OK || res.Digest != b.Digest {
			missing[id] = true
		}
	}
	return missing, nil
}

// heldBy is a server that ran an image.
type heldBy struct {
	id   uuid.UUID
	name string
}

// serversWith lists the workspace's other servers that ran one of the
// image IDs, so still hold it unless it has been cleaned up there.
func serversWith(ctx context.Context, q db.Querier, wsID, except uuid.UUID, digests []string) ([]heldBy, error) {
	rows, err := q.Query(ctx, `select distinct s.id, s.name from deployments d join environments e on e.id = d.environment_id join servers s on s.id = e.server_id
		where d.workspace_id = $1 and e.server_id <> $2 and d.status = 'succeeded' and d.image_digests is not null
		and exists (select 1 from jsonb_each(d.image_digests) x where x.value->>'digest' = any($3))
		order by s.name`, wsID, except, digests)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []heldBy
	for rows.Next() {
		var h heldBy
		if err := rows.Scan(&h.id, &h.name); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Relayer forwards the frames of an image copy from one helper to another
// (fleet.Hub).
type Relayer interface {
	Relay(from uuid.UUID, fromStream uint32, to uuid.UUID, toStream uint32) (window int, stop func())
}

// copyTimeout is how long one image may take to copy between servers.
const copyTimeout = time.Hour

// CopyImage copies the image digest from server from to server to, where
// it is named tag: only the layers to lacks travel, and to checks the image
// is digest before it names it. A copy already there is not copied again.
func (e *Engine) CopyImage(ctx context.Context, digest, tag string, from, to uuid.UUID) error {
	relay, ok := e.d.Hub.(Relayer)
	if !ok {
		return errors.New("copying images between servers is not available on this control server")
	}
	res, err := e.job(ctx, to, proto.Job{ID: uuid.NewString(), Kind: proto.JobImage, Service: proto.DesiredService{Image: tag}, Timeout: imageCheckTimeout})
	if err != nil {
		return errors.New("the server to copy to is not connected")
	}
	if res.OK && res.Digest == digest {
		return nil
	}
	have := res.Layers
	for {
		err := e.copyOnce(ctx, relay, digest, tag, from, to, have)
		if err == nil || len(have) == 0 || ctx.Err() != nil {
			return err
		}
		// The receiver could not use the layers it has: send them all.
		have = nil
	}
}

func (e *Engine) copyOnce(ctx context.Context, relay Relayer, digest, tag string, from, to uuid.UUID, have []string) error {
	out, in := e.nextStream(), e.nextStream()
	// With a window both helpers keep to it (#1110), so a slow receiver
	// slows only this copy, never either helper's connection.
	window, stop := relay.Relay(from, out, to, in)
	defer stop()
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The receiver hears of the copy first, so it is ready for its first bytes.
	wait, err := e.startJob(cctx, to, proto.Job{ID: uuid.NewString(), Kind: proto.JobImageImport, Copy: &proto.ImageCopy{Digest: digest, Tag: tag, Window: window}, Stream: in, Timeout: copyTimeout})
	if err != nil {
		return errors.New("the server to copy to is not connected")
	}
	type answer struct {
		res proto.JobResult
		err error
	}
	expc, impc := make(chan answer, 1), make(chan answer, 1)
	go func() {
		res, err := e.job(cctx, from, proto.Job{ID: uuid.NewString(), Kind: proto.JobImageExport, Copy: &proto.ImageCopy{Digest: digest, Have: have, Window: window}, Stream: out, Timeout: copyTimeout})
		expc <- answer{res, err}
	}()
	go func() {
		res, err := wait()
		impc <- answer{res, err}
	}()
	// The receiver's answer says best what went wrong: when it fails first
	// (its disk, its Docker), the sender is stopped and that is the reason;
	// when the sender fails first, the receiver is given a moment to say
	// whether it failed too (#1110).
	var exp, imp answer
	select {
	case imp = <-impc:
		switch {
		case imp.err != nil:
			return errors.New("the server to copy to is not connected")
		case !imp.res.OK:
			return errors.New(imp.res.Message)
		}
		exp = <-expc
	case exp = <-expc:
		if exp.err != nil || !exp.res.OK {
			select {
			case imp = <-impc:
				if imp.err == nil && !imp.res.OK {
					return errors.New(imp.res.Message)
				}
			case <-time.After(30 * time.Second):
			}
			cancel()
			if exp.err != nil {
				return errors.New("the server that has the image is not connected")
			}
			return errors.New(exp.res.Message)
		}
		imp = <-impc
	}
	switch {
	case exp.err != nil:
		return errors.New("the server that has the image is not connected")
	case !exp.res.OK:
		return errors.New(exp.res.Message)
	case imp.err != nil:
		return errors.New("the server to copy to is not connected")
	case !imp.res.OK:
		return errors.New(imp.res.Message)
	case imp.res.Digest != digest:
		return copyMismatch(digest)
	}
	return nil
}

// copyMismatch is a copy that arrived as another image.
type copyMismatch string

func (d copyMismatch) Error() string {
	return "The copied image did not match (expected " + string(d) + ")."
}

// nextStream is a stream id for an image copy, never one a tunnel uses.
func (e *Engine) nextStream() uint32 {
	return proto.CopyStreamBase + e.streams.Add(1)%(1<<30)
}

// builtImageOf finds the record of the image built from Git a service runs.
func builtImageOf(ctx context.Context, q db.Querier, ws, svc uuid.UUID, image string) (BuiltImage, bool) {
	var raw []byte
	err := q.QueryRow(ctx, `select image_digests->$2::text from deployments where workspace_id = $1 and status = 'succeeded'
		and image_digests->$2::text->>'image' = $3 order by created_at desc limit 1`, ws, svc.String(), image).Scan(&raw)
	var b BuiltImage
	if err != nil || json.Unmarshal(raw, &b) != nil || b.Digest == "" {
		return BuiltImage{}, false
	}
	return b, true
}

// CopyRunning copies the image a server runs as tag to another server
// (#546, a move's step 2): the server that has it names its digest, and
// only the layers the other lacks travel.
func (e *Engine) CopyRunning(ctx context.Context, tag string, from, to uuid.UUID) error {
	res, err := e.job(ctx, from, proto.Job{ID: uuid.NewString(), Kind: proto.JobImage, Service: proto.DesiredService{Image: tag}, Timeout: imageCheckTimeout})
	if err != nil {
		return errors.New("the server it runs on is not connected")
	}
	if !res.OK || res.Digest == "" {
		return fmt.Errorf("the server it runs on no longer has %s", tag)
	}
	return e.CopyImage(ctx, res.Digest, tag, from, to)
}
