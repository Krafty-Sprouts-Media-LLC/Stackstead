// #596: a restored Redis copy with no keys from a backup that had some is
// never accepted.
package backups_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRedisCountOK(t *testing.T) {
	if ok, d := backups.RedisCountOK([]proto.Count{{Name: "keys", N: 0}}, 1200); ok || !strings.Contains(d, "backup had 1200") {
		t.Fatalf("an empty copy of a 1200-key backup = %v %q", ok, d)
	}
	if ok, _ := backups.RedisCountOK([]proto.Count{{Name: "keys", N: 1190}}, 1200); !ok {
		t.Fatal("a copy with keys failed")
	}
	if ok, _ := backups.RedisCountOK([]proto.Count{{Name: "keys", N: 0}}, 0); !ok {
		t.Fatal("an empty copy of an empty backup failed")
	}
	if ok, _ := backups.RedisCountOK([]proto.Count{{Name: "keys", N: 0}}, -1); !ok {
		t.Fatal("an empty copy of an older backup with no count failed")
	}
}
