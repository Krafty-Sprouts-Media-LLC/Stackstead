// Tests for the bucket map's allowed names (#1097).
package proto

import "testing"

// #1097: a map may only add README.txt and contents.json files, never touch
// what restic or WAL-G keep, and never another workspace's folder.
func TestValidMapKey(t *testing.T) {
	ws := "0192a3b4-c5d6-7e8f-9a0b-1c2d3e4f5a6b"
	ok := []string{
		"stackstead/README.txt",
		"stackstead/wal/README.txt",
		"stackstead/" + ws + "/README.txt",
		"stackstead/" + ws + "/contents.json",
		"stackstead/wal/01a22b4b-d7ce-7000-8000-000000000001/README.txt",
	}
	for _, k := range ok {
		if !ValidMapKey(k, ws) {
			t.Errorf("%s refused", k)
		}
	}
	bad := []string{
		"stackstead/" + ws + "/config",
		"stackstead/" + ws + "/keys/README.txt",
		"stackstead/" + ws + "/data/0e/README.txt",
		"stackstead/other-ws/README.txt",
		"stackstead/wal/01a2/0001/README.txt",
		"stackstead/wal/../x/README.txt",
		"stackstead/wal/ABC/README.txt",
		"stackstead/platform/README.txt",
		"other/README.txt",
		"README.txt",
		"stackstead/wal/README.txt/x",
	}
	for _, k := range bad {
		if ValidMapKey(k, ws) {
			t.Errorf("%s allowed", k)
		}
	}
	if !ValidMapKey("stackstead/platform/README.txt", "platform") || ValidMapKey("stackstead/platform/contents.json", "platform") {
		t.Error("platform folder: only its README")
	}
	if ValidMapKey("stackstead/wal/01a2/README.txt", "platform") {
		t.Error("the platform job wrote a database's WAL README")
	}
}
