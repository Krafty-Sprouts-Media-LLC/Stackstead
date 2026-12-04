package backups

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #733: settings from before a database was added keep it in the list.
func TestRestoredSettingsKeepTheDatabases(t *testing.T) {
	in := []byte(`{"port":5432,"database":{"engine":"postgres","version":"18","databases":["blog"]}}`)
	var got struct {
		Port     int `json:"port"`
		Database struct {
			Engine    string   `json:"engine"`
			Databases []string `json:"databases"`
		} `json:"database"`
	}
	if err := json.Unmarshal(keepDatabases(in, []string{"shop", "blog"}), &got); err != nil {
		t.Fatal(err)
	}
	if got.Port != 5432 || got.Database.Engine != "postgres" || !slices.Equal(got.Database.Databases, []string{"blog", "shop"}) {
		t.Fatalf("got %+v", got)
	}
	if string(keepDatabases([]byte(`{"port":80}`), []string{"shop"})) != `{"port":80}` {
		t.Fatal("an app's settings changed")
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
