package api

import "testing"

func TestPartRole(t *testing.T) {
	cases := []struct {
		kind, schedule, want string
		port                 int
	}{
		{"database", "", "database", 5432},
		{"app", "0 3 * * *", "job", 0},
		{"app", "", "web", 3000},
		{"app", "", "worker", 0},
	}
	for _, c := range cases {
		if got := partRole(c.kind, c.port, c.schedule); got != c.want {
			t.Errorf("partRole(%q, %d, %q) = %q, want %q", c.kind, c.port, c.schedule, got, c.want)
		}
	}
}
