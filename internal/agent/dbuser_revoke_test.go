// The owner revoke in a part user's script is guarded (#1804): a bare
// revoke makes PostgreSQL 16+ warn when the membership never existed.
package agent

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestUserSQLRevokeIsGuardedByTheMembership(t *testing.T) {
	for _, op := range []string{proto.DBUserMake, proto.DBUserEnsure} {
		sql := userSQL(op, "shop_web", "shop", "orders", "v")
		for _, line := range strings.Split(sql, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "/* stackstead */ revoke ") || strings.HasPrefix(strings.TrimSpace(line), "revoke ") {
				t.Errorf("%s has an unguarded revoke: %q", op, line)
			}
		}
		if !strings.Contains(sql, "pg_auth_members") || !strings.Contains(sql, "revoke ") {
			t.Errorf("%s no longer checks for the membership before revoking it", op)
		}
	}
}
