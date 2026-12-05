// A pull request's preview copy (#1306, decision 0014 "The copy"): made by
// the same code as environment.copy, with what a preview drops or caps.
package deploys

import (
	"context"
	"maps"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A preview part's limits, or its source's when lower (question 8).
const (
	PreviewMemoryBytes = proto.PreviewMemoryBytes
	PreviewCPU         = proto.PreviewCPU
)

// AsPreview is ds as a preview runs it, whatever its settings say (an
// admin can change a preview copy's): one replica, no published port,
// the preview limits or lower ones, on its preview network. The helper
// holds the same limits, and runs it only behind its walls.
func AsPreview(ds proto.DesiredService) proto.DesiredService {
	ds.Preview = true
	ds.Replicas = 1
	ds.Ports = nil
	ds.MemoryBytes, ds.CPU = previewMemory(ds.MemoryBytes), previewCPU(ds.CPU)
	// Never another part's adopted volume (#227), whatever its settings say.
	ds.Volumes = slices.DeleteFunc(slices.Clone(ds.Volumes), func(m proto.Mount) bool { return m.Adopted })
	labels := make(map[string]string, len(ds.Labels)+1)
	for k, v := range ds.Labels {
		labels[k] = v
	}
	labels[proto.LabelPreview] = "true"
	ds.Labels = labels
	return ds
}

// PreviewSettings are a part's settings as a preview runs it: one replica,
// no published host ports, and the preview limits or the source's lower
// ones. Settings a Compose file wrote with a variable for these are
// dropped, so a variable can't lift them.
func PreviewSettings(s services.Settings) services.Settings {
	s.Replicas = 1
	s.Ports = nil
	s.MemoryBytes, s.CPU = previewMemory(s.MemoryBytes), previewCPU(s.CPU)
	if s.FromVars != nil {
		s.FromVars = maps.Clone(s.FromVars)
		delete(s.FromVars, services.FromMemory)
		delete(s.FromVars, services.FromCPU)
		delete(s.FromVars, services.FromReplicas)
	}
	return OwnVolumes(s)
}

// OwnVolumes is a copy's settings with volumes of its own (#227, #1399):
// a volume the source adopted is that part's own Docker volume, by its
// name, so a copy (preview or not) gets a new, empty one of its own
// instead, named as a revived part's is (data-<first 12 characters>).
// Its image folders' answers name the source's volumes: none of them.
func OwnVolumes(s services.Settings) services.Settings {
	if len(s.Volumes) > 0 {
		s.Volumes = slices.Clone(s.Volumes)
		for i := range s.Volumes {
			if v := &s.Volumes[i]; v.Adopted {
				if proto.IsAnonVolume(v.Name) {
					v.Name = "data-" + v.Name[:12]
				}
				v.Adopted = false
			}
		}
	}
	if len(s.ImageFolders) > 0 {
		s.ImageFolders = slices.Clone(s.ImageFolders)
		for i := range s.ImageFolders {
			f := &s.ImageFolders[i]
			f.Ask, f.Use, f.Was = nil, "", ""
		}
	}
	return s
}

func previewMemory(b int64) int64 {
	if b <= 0 || b > PreviewMemoryBytes {
		return PreviewMemoryBytes
	}
	return b
}

func previewCPU(c float64) float64 {
	if c <= 0 || c > PreviewCPU {
		return PreviewCPU
	}
	return c
}

// PreviewCopy is a made preview copy.
type PreviewCopy struct {
	EnvironmentID uuid.UUID
	NotRun        []string // parts left out: scheduled jobs
	Summary       string   // for Activity
}

// CopyForPreview makes pull request number's preview copy, pr-<number>, of
// from on its server, in tx. An outside pull request's copy gets none of
// the app's variables; an inside one's gets them, with only the secrets
// let into previews, and none at all when from is production.
func CopyForPreview(ctx context.Context, tx pgx.Tx, box *secrets.Box, ws uuid.UUID, from projects.Environment, number int, outside bool) (PreviewCopy, error) {
	var production bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from projects where id = $1 and production_env_id = $2)`, from.ProjectID, from.ID).Scan(&production); err != nil {
		return PreviewCopy{}, err
	}
	c := actions.Call{Actor: actions.Actor{Kind: actions.ActorSystem}, WorkspaceID: ws}
	// Production's secret values never reach a preview: from production,
	// an inside pull request gets the plain variables only.
	res, notRun, err := copyEnv(ctx, tx, box, c, from, "pr-"+strconv.Itoa(number), from.ServerID,
		copyOptions{pullRequest: number, outside: outside, noSecrets: production})
	if err != nil {
		return PreviewCopy{}, err
	}
	return PreviewCopy{EnvironmentID: res.Output.(map[string]any)["id"].(uuid.UUID), NotRun: notRun, Summary: res.Activity.Summary}, nil
}
