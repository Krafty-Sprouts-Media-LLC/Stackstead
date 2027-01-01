package agent

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mysqlUserFake answers a MariaDB container: CREATE USER works, and what
// follows it fails as se says.
type mysqlUserFake struct {
	userFake
	se  string
	sql []string
}

func (f *mysqlUserFake) ExecIn(ctx context.Context, name string, cmd []string, in io.Reader, out io.Writer) (string, error) {
	if in != nil {
		b, _ := io.ReadAll(in)
		f.sql = append(f.sql, string(b))
		if strings.HasPrefix(string(b), "CREATE USER") {
			return f.se, errors.New("exit status 1")
		}
	}
	return f.userFake.ExecIn(ctx, name, cmd, nil, out)
}

// #1463 item 12: a user whose database could not be made goes again, so the
// next try does not find its name taken. One that was there stays.
func TestAHalfMadeMySQLUserIsRemoved(t *testing.T) {
	for se, dropped := range map[string]bool{
		"ERROR 1007 (HY000) at line 2: Can't create database 'telema'; database exists":           true,
		"ERROR 1396 (HY000) at line 1: Operation CREATE USER failed for 'telema_web'@'%'":         false,
		"ERROR 3 (HY000) at line 2: Error writing file '/var/lib/mysql/telema' (No space left)\n": true,
	} {
		f := &mysqlUserFake{se: se}
		r := userWorld(t, &f.userFake)
		r.Driver = f
		j := userJob(proto.DBUserMake)
		j.DBUser.Database.Engine, j.DBUser.Databases = "mariadb", []string{"telema"}
		if res := r.dbUser(context.Background(), j); res.OK {
			t.Fatalf("%s: made", se)
		}
		if got := strings.Contains(strings.Join(f.sql, ""), "DROP USER IF EXISTS 'telema_web'@'%'"); got != dropped {
			t.Errorf("%s: removed %v, want %v", se, got, dropped)
		}
	}
}
