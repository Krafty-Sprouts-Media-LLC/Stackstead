// A Redis made ready for a new persistence before it restarts with it (#116;
// proto/redis.go). Restarting a Redis that holds data with appendonly yes
// and no append-only file starts it empty, so the switch to aof turns
// appendonly on in the running Redis and waits until it has written the file
// from its data; the switch to rdb saves a snapshot. Nothing else changes:
// the restart with the new settings is the deploy that follows.
package agent

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// redisPersistWait is how long the append-only file may take to write.
const redisPersistWait = 10 * time.Minute

func (r *Reconciler) redisPersist(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	if j.RedisPersist == nil {
		return fail("The job says nothing about how Redis should keep its data.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, j.Service.ID)
	if err != nil {
		return fail("Redis is not running, so it can't be readied: %v", err)
	}
	cli := func(args string) (string, error) {
		var out bytes.Buffer
		_, err := ex.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " " + args}, nil, &out)
		return strings.TrimSpace(out.String()), err
	}
	switch j.RedisPersist.Persistence {
	case "aof":
		if out, err := cli("CONFIG SET appendonly yes"); err != nil || out != "OK" {
			return fail("Redis did not turn on its append-only file: %s %v", out, err)
		}
		deadline := r.Now().Add(redisPersistWait)
		for {
			info, err := cli("INFO persistence")
			if err != nil {
				return fail("Could not read Redis's progress: %v", err)
			}
			if aofWritten(info) {
				return res
			}
			if r.Now().After(deadline) {
				return fail("Redis did not finish writing its append-only file within %s, so nothing was restarted.", redisPersistWait)
			}
			select {
			case <-ctx.Done():
				return fail("Stopped before Redis finished writing its append-only file.")
			case <-time.After(time.Second):
			}
		}
	case "rdb":
		if out, err := cli("SAVE"); err != nil || out != "OK" {
			return fail("Redis did not save a snapshot: %s %v", out, err)
		}
		return res
	}
	return fail("Redis keeps its data as aof or rdb, not %q.", j.RedisPersist.Persistence)
}

// aofWritten reads INFO persistence: the append-only file is on and its
// first write has finished well.
func aofWritten(info string) bool {
	kv := map[string]string{}
	for _, l := range strings.Split(info, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), ":"); ok {
			kv[k] = v
		}
	}
	return kv["aof_enabled"] == "1" && kv["aof_rewrite_in_progress"] == "0" && kv["aof_rewrite_scheduled"] == "0" &&
		kv["aof_last_bgrewrite_status"] == "ok"
}
