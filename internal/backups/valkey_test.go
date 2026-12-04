// Valkey backups restore like Redis's (#864): the restore test counts keys,
// says keys, and asks the helper for a Valkey copy.
package backups_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestValkeyRestoreTestCountsKeys(t *testing.T) {
	tw := redisTestWorld(t, n64(9), 9)
	if _, err := tw.pool.Exec(context.Background(), `update services set image = 'valkey/valkey', tag = '9',
		settings = '{"database":{"engine":"valkey","version":"9"}}' where id = $1`, tw.db); err != nil {
		t.Fatal(err)
	}
	answer := tw.f.answer
	var engines []string
	tw.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup != nil && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			engines = append(engines, j.Backup.Into.Database.Engine)
		}
		return answer(s, j)
	}
	res := tw.runDB(t)
	if res.State != backups.TestPassed || res.Found.Keys != 9 {
		t.Fatalf("result = %+v", res)
	}
	if len(engines) == 0 || engines[len(engines)-1] != "valkey" {
		t.Fatalf("restore asked for %v, want a valkey copy", engines)
	}
}

func TestEngineWordSaysValkey(t *testing.T) {
	if w := backups.EngineWord("valkey"); w != "Valkey" {
		t.Fatalf("engine word = %q", w)
	}
}
