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

// keepImages lists the images a server keeps when it cleans up: each
// service's last 5 images built from Git that went live, whatever their
// age; images from a registry that went live in the past day (5 per
// service, Phase 2's rule); and images a deploy from Git built in the past
// day without taking them live, for a retry.
func keepImages(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select d.snapshot, d.status, d.finished_at > now() - $2::interval from deployments d join environments e on e.id = d.environment_id
		where e.server_id = $1 and d.snapshot is not null
		and (d.status = 'succeeded' or (d.image_digests is not null and d.status in ('failed', 'cancelled') and d.finished_at > now() - $2::interval))
		order by d.created_at desc`, serverID, fmt.Sprintf("%d seconds", int(KeepFor.Seconds())))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	built := map[uuid.UUID][]string{} // distinct images that went live, newest first
	pulled := map[uuid.UUID]int{}
	var out []string
	for rows.Next() {
		var raw []byte
		var status Status
		var recent bool
		if err := rows.Scan(&raw, &status, &recent); err != nil {
			return nil, err
		}
		var snaps map[uuid.UUID]ServiceSnapshot
		if json.Unmarshal(raw, &snaps) != nil {
			continue
		}
		for id, s := range snaps {
			image := s.Image + ":" + s.Tag
			switch {
			case status != StatusSucceeded:
				out = append(out, image) // built for a deploy that did not go live: kept for a retry
			case strings.HasPrefix(s.Image, builtPrefix):
				if len(built[id]) < KeepDeployments && !slices.Contains(built[id], image) {
					built[id] = append(built[id], image)
				}
			case recent && pulled[id] < KeepDeployments:
				pulled[id]++
				out = append(out, image)
			}
		}
	}
	for _, images := range built {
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

// serversWith names the workspace's other servers that ran one of the
// image IDs, so still hold it unless it has been cleaned up there.
func serversWith(ctx context.Context, q db.Querier, wsID, except uuid.UUID, digests []string) ([]string, error) {
	rows, err := q.Query(ctx, `select distinct s.name from deployments d join environments e on e.id = d.environment_id join servers s on s.id = e.server_id
		where d.workspace_id = $1 and e.server_id <> $2 and d.status = 'succeeded' and d.image_digests is not null
		and exists (select 1 from jsonb_each(d.image_digests) x where x.value->>'digest' = any($3))
		order by s.name`, wsID, except, digests)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
