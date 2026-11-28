// Compose stack volumes (#748): a stack's named volumes are copied from the
// Docker volume its Compose labels name on the Dokploy server, into the volume
// its services mount here. Bind folders and anonymous volumes are not copied
// by this path.
package importer

import (
	"sort"
	"strings"

	"github.com/google/uuid"
	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// composeVolumes lists the named volumes a Compose file's services mount, once
// each by the key the file gives them. FromName is the key; Name is the volume
// name the import makes (the key in lower case, as the Compose import names it).
func composeVolumes(file string) []VolumePlan {
	var doc struct {
		Services map[string]struct {
			Volumes []any `yaml:"volumes"`
		} `yaml:"services"`
	}
	if yaml.Unmarshal([]byte(file), &doc) != nil {
		return nil
	}
	svcs := make([]string, 0, len(doc.Services))
	for n := range doc.Services {
		svcs = append(svcs, n)
	}
	sort.Strings(svcs)
	seen := map[string]bool{}
	var out []VolumePlan
	for _, n := range svcs {
		for _, v := range doc.Services[n].Volumes {
			key, target := "", ""
			switch v := v.(type) {
			case string:
				parts := strings.Split(v, ":")
				if len(parts) < 2 || strings.HasPrefix(parts[0], ".") || strings.HasPrefix(parts[0], "/") || strings.HasPrefix(parts[0], "~") {
					continue // a folder, or an anonymous volume (no key)
				}
				key, target = parts[0], parts[1]
			case map[string]any:
				if t, _ := v["type"].(string); t != "volume" {
					continue
				}
				key, _ = v["source"].(string)
				target, _ = v["target"].(string)
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, VolumePlan{Name: strings.ToLower(key), MountPath: target, FromName: key})
		}
	}
	return out
}

// composeVolumeParts makes one copy per Compose volume: read from the Docker
// volume the labels of project and the key name, written into the volume the
// services mount in env.
func composeVolumeParts(itemID, project string, vols []VolumePlan, env uuid.UUID) []proto.ImportItem {
	var out []proto.ImportItem
	for _, v := range vols {
		out = append(out, proto.ImportItem{ID: itemID, Kind: "compose-volume", Name: v.FromName, Project: project, Into: deploys.VolumeName(env, v.Name)})
	}
	return out
}
