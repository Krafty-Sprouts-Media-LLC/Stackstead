// The helper's own log (#880): the lines the helper itself writes (it cannot
// reach Docker, a certificate would not issue, an update stopped), kept on
// its server and searched by the control server for the server's Logs tab.
package agent

import (
	"context"
	"path/filepath"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// OwnLogDir is where the helper keeps its own log: in its own state folder
// (/var/lib/stackstead-agent), never in the control server's data folder
// (/var/lib/stackstead), which a control server that also runs apps shares
// with it (#1259).
func OwnLogDir(state string) string { return filepath.Join(state, "own-log") }

// SharedOwnLogDir is where 1.6.1's first builds kept the helper's own log,
// beside the control server's; the helper removes what it left there at
// start (logkeep.RemoveShared).
const SharedOwnLogDir = "/var/lib/stackstead/own-log"

// OwnLogJob answers a search of the helper's own log (JobOwnLogSearch or
// JobOwnLogAround) from own.
func OwnLogJob(ctx context.Context, own *logkeep.Own, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind)}
	if own == nil || j.Logs == nil {
		res.Message = "This helper keeps no log of its own."
		return res
	}
	var page proto.LogPage
	var err error
	if j.Kind == proto.JobOwnLogSearch {
		page, err = own.Search(ctx, *j.Logs)
	} else {
		page, err = own.Around(ctx, j.Logs.Around)
	}
	if err != nil {
		res.Message = err.Error()
		return res
	}
	res.OK, res.Logs = true, &page
	return res
}
