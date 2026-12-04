package backups

import (
	"encoding/json"
	"testing"
)

// The restore page shows the backup's settings against today's (#1098).
func TestSettingsChanges(t *testing.T) {
	today := json.RawMessage(`{"replicas":1,"memoryBytes":536870912,"port":8080,"database":{"engine":"postgres","version":"17","timeline":"b"}}`)
	backup := json.RawMessage(`{"replicas":1,"memoryBytes":402653184,"database":{"engine":"postgres","version":"16","timeline":"a"}}`)
	got := settingsChanges(today, backup)
	want := map[string][3]string{
		"memoryBytes":      {"changed", "536870912", "402653184"},
		"port":             {"deleted", "8080", ""},
		"database.version": {"changed", "17", "16"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d changes, want %d: %+v", len(got), len(want), got)
	}
	for _, c := range got {
		w, ok := want[c.Target]
		if !ok || c.Change != w[0] || c.Before != w[1] || c.After != w[2] {
			t.Errorf("%s: got %s %q -> %q, want %v", c.Target, c.Change, c.Before, c.After, w)
		}
	}
	if same := settingsChanges(today, today); same == nil || len(same) != 0 {
		t.Errorf("same settings: got %+v, want an empty list", same)
	}
	if bad := settingsChanges(today, json.RawMessage(`nope`)); bad != nil {
		t.Errorf("unreadable backup: got %+v, want nil", bad)
	}
}
