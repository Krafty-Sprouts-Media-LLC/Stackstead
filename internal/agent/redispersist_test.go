// #116: a Redis is readied for new persistence in the running database
// before it restarts with it.
package agent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRedisReadiedForNewPersistence(t *testing.T) {
	r, d, _ := dbWorld(t)
	var ran []string
	infos := 0
	d.execOut = func(cmd []string) (string, bool) {
		j := strings.Join(cmd, " ")
		ran = append(ran, j)
		switch {
		case strings.Contains(j, "CONFIG SET appendonly yes"), strings.Contains(j, "redis-cli)\" SAVE"):
			return "OK\n", true
		case strings.Contains(j, "INFO persistence"):
			infos++
			if infos == 1 {
				return "aof_enabled:1\r\naof_rewrite_in_progress:1\r\naof_rewrite_scheduled:0\r\naof_last_bgrewrite_status:ok\r\n", true
			}
			return "aof_enabled:1\r\naof_rewrite_in_progress:0\r\naof_rewrite_scheduled:0\r\naof_last_bgrewrite_status:ok\r\n", true
		}
		return "", false
	}
	job := func(p string) proto.JobResult {
		return r.RunJob(context.Background(), proto.Job{ID: "j", Kind: proto.JobRedisPersist, Service: proto.DesiredService{ID: "rd1"},
			RedisPersist: &proto.RedisPersistJob{Persistence: p}})
	}
	if res := job("aof"); !res.OK || infos < 2 {
		t.Fatalf("aof: %+v after %d reads", res, infos)
	}
	if res := job("rdb"); !res.OK || !strings.Contains(strings.Join(ran, "|"), "redis-cli)\" SAVE") {
		t.Fatalf("rdb: %+v ran %v", res, ran)
	}
	if res := job("none"); res.OK {
		t.Fatal("none was readied: it needs nothing, and the control server never asks")
	}
}
