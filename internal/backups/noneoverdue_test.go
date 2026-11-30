// Tests for when the 35-day "no restore test passed" alert applies (#1052).
package backups

import (
	"testing"
	"time"
)

func TestNoneOverdue(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	ago := func(days int) *time.Time { d := now.AddDate(0, 0, -days); return &d }
	db := attached{kind: "database", parts: []string{PartDatabase, PartSettings}}
	plainApp := attached{kind: "app", parts: []string{PartVolumes, PartSettings}}
	dataApp := attached{kind: "app", volumes: 1, parts: []string{PartVolumes, PartSettings}}
	cases := []struct {
		name        string
		a           attached
		made        time.Time
		first, pass *time.Time
		want        bool
	}{
		{"made minutes ago", db, now.Add(-5 * time.Minute), nil, nil, false},
		{"first backup minutes ago, made long ago", db, *ago(90), ago(0), nil, false},
		{"35 days since first backup, never passed", db, *ago(90), ago(40), nil, true},
		{"passed recently", db, *ago(90), ago(80), ago(3), false},
		{"passed long ago", db, *ago(90), ago(80), ago(50), true},
		{"app with no volumes keeps no data", plainApp, *ago(90), ago(80), nil, false},
		{"app with a volume", dataApp, *ago(90), ago(80), nil, true},
	}
	for _, c := range cases {
		if got := noneOverdue(now, c.a, c.made, c.first, c.pass); got != c.want {
			t.Errorf("%s: noneOverdue = %v, want %v", c.name, got, c.want)
		}
	}
}
