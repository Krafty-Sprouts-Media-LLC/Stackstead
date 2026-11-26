package databases_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

func TestUserNameRules(t *testing.T) {
	long := strings.Repeat("a", 40)
	for _, c := range []struct{ app, part, want string }{
		{"My Shop", "web", "my_shop_web"},
		{"café-api", "web", "caf__api_web"},
		{"pg_cron", "web", "u_pg_cron_web"},
		{"9lives", "web", "u_9lives_web"},
		{"user", "", "user_app"},
		{"Select", "", "select_app"},
		{"public", "", "public_app"},
		{"app", "", "app_app"},
		{"stackstead", "reader", "stackstead_reader_app"},
		{"Telema", "web", "telema_web"},
		{"", "", "app_user"},
	} {
		if got := databases.UserName(c.app, c.part, nil); got != c.want {
			t.Errorf("UserName(%q, %q) = %q, want %q", c.app, c.part, got, c.want)
		}
	}
	a, b := databases.UserName(long, long+"x", nil), databases.UserName(long, long+"y", nil)
	if len(a) > 63 || len(b) > 63 || a == b || !strings.HasPrefix(a, "aaaa") {
		t.Fatalf("long names: %q %q", a, b)
	}
	taken := map[string]bool{"telema_web": true, "telema_web_2": true}
	if got := databases.UserName("Telema", "web", func(n string) bool { return taken[n] }); got != "telema_web_3" {
		t.Fatalf("taken: %q", got)
	}
	full := map[string]bool{}
	n := databases.UserName(long, long, nil)
	full[n] = true
	if got := databases.UserName(long, long, func(s string) bool { return full[s] }); len(got) > 63 || !strings.HasSuffix(got, "_2") {
		t.Fatalf("long and taken: %q", got)
	}
}
