package backups

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #733, #2270: settings from before keep what belongs to the data of now.
func TestRestoredSettingsKeepTheData(t *testing.T) {
	then := []byte(`{"port":5432,"volumes":[{"name":"pgdata-r1"}],"database":{"engine":"postgres","version":"16","databases":["blog"],"timeline":"a","allowDeveloperTunnel":true}}`)
	now := []byte(`{"port":1,"volumes":[{"name":"pgdata"}],"database":{"engine":"postgres","version":"18","databases":["shop","blog"],"user":"notes"}}`)
	out, err := keepData(then, now)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Port     int
		Volumes  []struct{ Name string }
		Database databases.Settings
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	d := got.Database
	if got.Port != 5432 || !d.AllowDeveloperTunnel || len(got.Volumes) != 1 || got.Volumes[0].Name != "pgdata" || d.Version != "18" || d.User != "notes" || d.Timeline != "" ||
		!slices.Equal(d.Databases, []string{"blog", "shop"}) {
		t.Fatalf("got %+v", got)
	}
	if _, err := keepData([]byte(`no`), now); err == nil {
		t.Fatal("settings that cannot be read were put back")
	}
}

// #733: a helper that backed up only the main database fails the run.
func TestOlderHelperBackupMissesDatabases(t *testing.T) {
	job := &proto.BackupJob{Database: &proto.DBRef{Engine: "postgres", Also: []string{"shop"}}}
	if got := missedDatabases(job, &proto.BackupResult{}); !slices.Equal(got, []string{"shop"}) {
		t.Fatalf("older helper = %v", got)
	}
	if got := missedDatabases(job, &proto.BackupResult{Databases: []string{"app", "shop"}}); len(got) != 0 {
		t.Fatalf("new helper = %v", got)
	}
	if got := missedDatabases(&proto.BackupJob{Database: &proto.DBRef{Engine: "postgres"}}, &proto.BackupResult{}); len(got) != 0 {
		t.Fatalf("one database = %v", got)
	}
}
