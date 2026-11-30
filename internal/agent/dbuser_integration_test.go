// An app's own user against a real PostgreSQL: made with a SCRAM verifier
// (the password never reaches the database), a name already used is said
// as taken, signing in works and acts as the data role, never a superuser
// (#740; tables are the data role's), ensure puts a removed user back and sets a new password, and
// drop gives what it owns to the owner and removes it.
package agent

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestAppUsers(t *testing.T) {
	d, name, _ := insideDB(t)
	ctx := context.Background()
	r := &Reconciler{Driver: d}
	// The test container has no service label for runningContainer to find,
	// so the SQL each job runs is run here directly, as the owner.
	run := func(op, user, pw string) (string, error) {
		v := ""
		if pw != "" {
			var err error
			if v, err = scramVerifier(pw); err != nil {
				t.Fatal(err)
			}
		}
		return d.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", "shop", "-d", "orders", "-v", "ON_ERROR_STOP=1", "-f", "-"},
			strings.NewReader(userSQL(op, user, "shop", "orders", v)), &bytes.Buffer{})
	}
	signIn := func(user, pw, sql string) (string, error) {
		var out bytes.Buffer
		// Over the network, as an app does: the image trusts only local
		// and 127.0.0.1 connections without a password.
		se, err := d.ExecIn(ctx, name, []string{"sh", "-c", `PGPASSWORD="$1" psql -X -tA -h "$(hostname -i | cut -d' ' -f1)" -U "$2" -d orders -c "$3"`,
			"sh", pw, user, sql}, nil, &out)
		return strings.TrimSpace(out.String()) + se, err
	}

	pw := "Ab3dEf6hJk9mNp2qRs5tUv8wXy4zAb7c"
	if se, err := run(proto.DBUserMake, "telema_web", pw); err != nil {
		t.Fatalf("make: %v %s", err, se)
	}
	if _, err := signIn("telema_web", pw, "create table made_by_app (id int)"); err != nil {
		t.Fatal(err)
	}
	if out, err := signIn("telema_web", pw, "select current_user"); err != nil || out != "shop_data" {
		t.Fatalf("sign in = %q %v", out, err)
	}
	// #1093: the proof's own question, as the helper asks it, must be
	// accepted for a user made by userSQL (current_user is the data role).
	if out, err := signIn("telema_web", pw, proofSQL); err != nil || !proofAnswerOK(strings.ReplaceAll(out, "|", " "), "telema_web", "shop") {
		t.Fatalf("the sign-in proof does not accept a made user: %q %v", out, err)
	}
	// #740: the app's sessions are never a superuser.
	if out, _ := signIn("telema_web", pw, "select current_setting('is_superuser')"); out != "off" {
		t.Fatalf("the app's session is a superuser: is_superuser = %q", out)
	}
	if out, _ := signIn("telema_web", pw, "select tableowner from pg_tables where tablename = 'made_by_app'"); out != "shop_data" {
		t.Fatalf("the app's table is owned by %q, want the data role", out)
	}
	if out, _ := signIn("telema_web", "wrong-password-xyz", "select 1"); !strings.Contains(out, "password authentication failed") {
		t.Fatalf("a wrong password = %q", out)
	}
	var log bytes.Buffer
	_, _ = d.ExecIn(ctx, name, []string{"sh", "-c", "grep -r " + pw + " /var/lib/postgresql 2>/dev/null | head -1"}, nil, &log)
	if log.Len() > 0 {
		t.Fatal("the password is in the database's files")
	}
	se, err := run(proto.DBUserMake, "telema_web", pw)
	if err == nil || !strings.Contains(pgError(se, err), "already exists") {
		t.Fatalf("make again = %v %s", err, se)
	}

	// Ensure: a new password, and a removed user made again.
	pw2 := "Zx9cVb8nMq7wEr6tYu5iOp4aSd3fGh2j"
	if se, err := run(proto.DBUserEnsure, "telema_web", pw2); err != nil {
		t.Fatalf("ensure: %v %s", err, se)
	}
	if out, err := signIn("telema_web", pw2, "select 1"); err != nil || out != "1" {
		t.Fatalf("new password = %q %v", out, err)
	}
	if se, err := run(proto.DBUserDrop, "telema_web", ""); err != nil {
		t.Fatalf("drop: %v %s", err, se)
	}
	if out, _ := signIn("telema_web", pw2, "select 1"); !strings.Contains(out, "telema_web") {
		t.Fatalf("signed in after drop: %q", out)
	}
	if se, err := run(proto.DBUserDrop, "telema_web", ""); err != nil {
		t.Fatalf("drop again: %v %s", err, se)
	}
	if se, err := run(proto.DBUserEnsure, "telema_web", pw2); err != nil {
		t.Fatalf("ensure after drop: %v %s", err, se)
	}
	if out, err := signIn("telema_web", pw2, "select count(*) from made_by_app"); err != nil || out != "0" {
		t.Fatalf("made again = %q %v", out, err)
	}

	// The job refuses names and passwords it would not write as they are.
	for _, j := range []proto.DBUserJob{
		{Op: proto.DBUserMake, User: "x'; drop table tasks; --", Password: pw},
		{Op: proto.DBUserMake, User: "shop", Password: pw},
		{Op: proto.DBUserMake, User: "ok_name", Password: "short'pw"},
		{Op: "rename", User: "ok_name", Password: pw},
	} {
		j.Database = proto.DBRef{ServiceID: uuid.NewString(), Engine: "postgres", User: "shop", Name: "orders"}
		res := r.dbUser(ctx, proto.Job{ID: "j", Kind: proto.JobDBUser, DBUser: &j})
		if res.OK {
			t.Errorf("%+v was accepted", j)
		}
	}
}
