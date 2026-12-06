// A user job waits for PostgreSQL to take connections before it tries
// anything, so a new database's first start (the image's temporary setup
// server answers on its socket only) or a restart is never reported as the
// user failing; and a real failure says why in plain words (#909).
package agent

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// userFake is a Driver with one running database container to exec into.
type userFake struct {
	Driver
	mu       sync.Mutex
	notReady int      // pg_isready fails this many times first
	probeOut string   // what the sign-in copy prints
	probeRC  int      // and exits with
	cmds     []string // every command run in the container
}

func (f *userFake) List(context.Context, string) ([]proto.ContainerState, error) {
	return []proto.ContainerState{{Name: "ss-db-1", ServiceID: "db1", State: "running"}}, nil
}

func (f *userFake) ExecIn(_ context.Context, _ string, cmd []string, _ io.Reader, _ io.Writer) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmds = append(f.cmds, strings.Join(cmd, " "))
	if cmd[0] == "pg_isready" && f.notReady > 0 {
		f.notReady--
		return "", errors.New("no response")
	}
	return "", nil
}

func (f *userFake) Exec(context.Context, string, proto.DesiredService, []string, time.Duration) (string, int, error) {
	return f.probeOut, f.probeRC, nil
}

func userWorld(t *testing.T, f *userFake) *Reconciler {
	t.Helper()
	old1, old2 := dbReadyFor, dbReadyEvery
	dbReadyFor, dbReadyEvery = 200*time.Millisecond, time.Millisecond
	t.Cleanup(func() { dbReadyFor, dbReadyEvery = old1, old2 })
	r := &Reconciler{Driver: f}
	r.desired = proto.Desired{Services: []proto.DesiredService{
		{ID: "app1", Name: "telema", Network: "ss-net"},
		{ID: "db1", Name: "telema-db", Image: "postgres:18"},
	}}
	return r
}

const goodPassword = "Ab3dEf6hJk9mNp2qRs5tUv8wXy4zAb7c"

func userJob(op string) proto.Job {
	return proto.Job{ID: "j", Kind: proto.JobDBUser, DBUser: &proto.DBUserJob{
		Database: proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "app", Name: "app"},
		Op:       op, User: "telema_web", Password: goodPassword, AppID: "app1", Host: "telema-db"}}
}

func TestUserJobWaitsForPostgresToTakeConnections(t *testing.T) {
	f := &userFake{notReady: 3}
	res := userWorld(t, f).dbUser(context.Background(), userJob(proto.DBUserMake))
	if !res.OK {
		t.Fatalf("make failed: %s", res.Message)
	}
	var ready, psql int
	for _, c := range f.cmds {
		switch {
		case strings.HasPrefix(c, "pg_isready") && strings.Contains(c, "-h 127.0.0.1"):
			ready++
		case strings.HasPrefix(c, "psql"):
			psql++
			if ready != 4 {
				t.Fatalf("psql ran after %d readiness checks, want 4 (3 failed, 1 passed)", ready)
			}
		}
	}
	if psql != 1 {
		t.Fatalf("psql ran %d times: %v", psql, f.cmds)
	}
}

func TestUserJobThatFindsPostgresStartingTriesNothing(t *testing.T) {
	f := &userFake{notReady: 1 << 20}
	r := userWorld(t, f)
	for _, op := range []string{proto.DBUserMake, proto.DBUserEnsure, proto.DBUserProve} {
		res := r.dbUser(context.Background(), userJob(op))
		if res.OK || !res.DBUser.Starting || res.Message != StartingUpWords {
			t.Fatalf("%s: %+v", op, res)
		}
	}
	for _, c := range f.cmds {
		if strings.HasPrefix(c, "psql") {
			t.Fatalf("psql ran while PostgreSQL was starting: %s", c)
		}
	}
}

func TestSignInFailureSaysWhy(t *testing.T) {
	for _, tc := range []struct{ out, want string }{
		{`psql: error: connection to server at "telema-db" failed: FATAL:  password authentication failed for user "telema_web"`, "did not accept the user's password"},
		{`psql: error: connection to server failed: FATAL:  role "telema_web" does not exist`, "no such user"},
		{`psql: error: could not translate host name "telema-db" to address: Name or service not known`, "name was not found on the app's private network"},
		{`psql: error: connection to server at "telema-db" (172.20.0.2), port 5432 failed: Connection refused`, "did not answer on the app's private network"},
		{`psql: error: FATAL:  no pg_hba.conf entry for host "172.20.0.3", user "telema_web"`, "does not let this user in"},
		{`something odd`, "psql could not sign in"},
	} {
		f := &userFake{probeOut: tc.out + "\n", probeRC: 2}
		res := userWorld(t, f).dbUser(context.Background(), userJob(proto.DBUserProve))
		if res.OK || res.DBUser.Starting || !strings.Contains(res.Message, tc.want) || !strings.Contains(res.Message, strings.TrimSpace(tc.out)) {
			t.Errorf("%q: %+v", tc.out, res)
		}
	}
}

// #546: the copy proof needs only the database's copy, on its own network:
// no app runs there yet.
func TestCopyProofNeedsNoApp(t *testing.T) {
	f := &userFake{probeOut: "telema_web\n"}
	r := userWorld(t, f)
	r.desired.Services = []proto.DesiredService{{ID: "db1", Name: "telema-db-restore-abcdef", Image: "postgres:18", Network: "ss-restore-1"}}
	if res := r.dbUser(context.Background(), userJob(proto.DBUserProveCopy)); !res.OK {
		t.Fatalf("proof = %+v", res)
	}
	f.probeOut = "telema\n"
	if res := r.dbUser(context.Background(), userJob(proto.DBUserProveCopy)); res.OK || !strings.Contains(res.Message, "signed in, but as telema") {
		t.Fatalf("proof as another = %+v", res)
	}
	r.desired.Services = nil
	if res := r.dbUser(context.Background(), userJob(proto.DBUserProveCopy)); res.OK || !strings.Contains(res.Message, "copy is not on this server") {
		t.Fatalf("proof with no copy = %+v", res)
	}
}
