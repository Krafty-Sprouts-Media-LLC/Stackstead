package agent

import (
	"context"
	"io"
	"strings"
	"testing"
)

// #733 review 4: the last copy before Apply makes a second full copy of the
// database while it is closed. Too little free disk says so before
// anything is closed.
func TestFrozenCarryLooksForRoomFirst(t *testing.T) {
	for _, tc := range []struct {
		name    string
		freeKB  string
		refused bool
	}{
		{"room", "20971520", false},  // 20 GB free for 10 GB
		{"no room", "5242880", true}, // 5 GB free for 10 GB
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			from := func(_ context.Context, cmd []string, _ io.Reader, out io.Writer) (string, error) {
				line := strings.Join(cmd, " ")
				ran = append(ran, line)
				switch {
				case strings.Contains(line, "pg_database_size('shop')"):
					_, _ = io.WriteString(out, "10737418240\n")
				case cmd[0] == "sh":
					_, _ = io.WriteString(out, "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda 41943040 0 "+tc.freeKB+" 50% /var/lib/postgresql/data\n")
				}
				return "", nil
			}
			err := carryRoom(context.Background(), from, "app", "shop")
			if tc.refused {
				if err == nil || !strings.Contains(err.Error(), "needs about 11 GB free") || !strings.Contains(err.Error(), "5 GB is free") {
					t.Fatalf("with 5 GB free = %v", err)
				}
			} else if err != nil {
				t.Fatalf("with 20 GB free = %v", err)
			}
			for _, l := range ran {
				if strings.Contains(l, "allow_connections") {
					t.Fatalf("closed while only looking: %v", ran)
				}
			}
		})
	}
	// Sizes it cannot read let the copy try.
	silent := func(context.Context, []string, io.Reader, io.Writer) (string, error) { return "", nil }
	if err := carryRoom(context.Background(), silent, "app", "shop"); err != nil {
		t.Fatalf("with nothing read = %v", err)
	}
}

// The full path: no room, nothing closed.
func TestFrozenCarryWithNoRoomClosesNothing(t *testing.T) {
	var ran []string
	from := func(_ context.Context, cmd []string, _ io.Reader, out io.Writer) (string, error) {
		line := strings.Join(cmd, " ")
		ran = append(ran, line)
		switch {
		case strings.Contains(line, "pg_database_size"):
			_, _ = io.WriteString(out, "10737418240\n")
		case cmd[0] == "sh":
			_, _ = io.WriteString(out, "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda 41943040 0 1048576 50% /\n")
		}
		return "", nil
	}
	into := func(context.Context, []string, io.Reader, io.Writer) (string, error) { return "", nil }
	err := pgCarryFrozen(context.Background(), from, "app", into, "app", "app", "shop")
	if err == nil || !strings.Contains(err.Error(), "free some space") {
		t.Fatalf("no room = %v", err)
	}
	for _, l := range ran {
		if strings.Contains(l, "allow_connections false") || strings.Contains(l, "template") {
			t.Fatalf("closed or copied with no room: %v", ran)
		}
	}
}
