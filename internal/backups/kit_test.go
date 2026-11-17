// Tests for the recovery kit: only owners see the key, it is logged, the
// control server relays only a wrap for the browser's one-time key, and the
// kit holds commands but no secret.
package backups_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestShowKeyOwnerOnly(t *testing.T) {
	x := newSched(t)
	browser, _ := keywrap.NewPair()
	in := map[string]any{"publicKey": base64.StdEncoding.EncodeToString(browser.PublicKey().Bytes())}
	if _, err := x.exec(t, admin, "backup.key.show", in); err == nil {
		t.Fatal("an admin saw the recovery key")
	}
}

func TestShowKeyRelaysOnlyWrapped(t *testing.T) {
	x := newSched(t)
	browser, _ := keywrap.NewPair()
	out, err := x.exec(t, owner, "backup.key.show", map[string]any{"publicKey": base64.StdEncoding.EncodeToString(browser.PublicKey().Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	wrapped, _ := out["wrapped"].([]byte)
	key, err := keywrap.Unwrap(browser, wrapped)
	if err != nil || !bytes.Equal(key, x.f.plain[0]) {
		t.Fatalf("the browser opens %x, %v", key, err)
	}
	last := x.f.sent[len(x.f.sent)-1]
	if last.Kind != proto.JobKeyWrap || len(last.Backup.WrapTo) != 1 || !bytes.Equal(last.Backup.WrapTo[0], browser.PublicKey().Bytes()) {
		t.Fatalf("job = %+v", last)
	}
	raw, _ := json.Marshal(out)
	if x.f.leaked(raw) {
		t.Fatal("the answer carries the key in plain form")
	}
	var n int
	_ = x.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary like 'Showed the backup recovery key%'`, x.ws).Scan(&n)
	if n != 1 {
		t.Fatalf("activity entries = %d", n)
	}
}

func TestShowKeyRefusesBadKey(t *testing.T) {
	x := newSched(t)
	if _, err := x.exec(t, owner, "backup.key.show", map[string]any{"publicKey": "bm90IGEga2V5"}); err == nil {
		t.Fatal("wrapped to something that is not a key")
	}
}

func TestKitTextHasCommandsNotSecrets(t *testing.T) {
	x := newSched(t)
	st, _ := backups.Storages(context.Background(), x.pool, x.ws)
	kit := backups.KitText(st, x.ws)
	for _, want := range []string{"restic -r s3:https://", "/stackstead/" + x.ws.String(), " dump SNAPSHOT settings.json", "restore SNAPSHOT", "database.dump",
		"part:database", "<YOUR KEY>", "0031a"} {
		if !strings.Contains(kit, want) {
			t.Fatalf("kit lacks %q:\n%s", want, kit)
		}
	}
	if strings.Contains(kit, "K003-very-secret") || strings.Contains(kit, "—") {
		t.Fatalf("kit holds a secret or an em dash:\n%s", kit)
	}
}
