package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// localRun runs a command on this machine, as a part's exec would.
func localRun(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
	c := exec.CommandContext(ctx, cmd[0], cmd[1:]...)
	var se bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = stdin, stdout, &se
	err := c.Run()
	return se.String(), err
}

// #715: a backup's counts, read from its index. Names are read as ClickHouse
// escapes them; a part deduplicated to another's file is counted from that
// file; a table with no data (empty, a view) holds 0 rows; a table with data
// but no counts (Memory) is not counted.
func TestCHBackupCounts(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("data/app/visits/all_1_1_0/count.txt", "70\n")
	write("data/app/visits/all_2_2_0/count.txt", "30")
	write("data/app/%2Einner_id%2Eab%2Dcd/all_1_1_0/count.txt", "5")
	var files strings.Builder
	file := func(name, data string) {
		fmt.Fprintf(&files, "<file><name>%s</name><size>2</size>", name)
		if data != "" {
			fmt.Fprintf(&files, "<data_file>%s</data_file>", data)
		}
		files.WriteString("</file>")
	}
	file("metadata/app.sql", "")
	for _, t := range []string{"visits", "%2Einner_id%2Eab%2Dcd", "by_day", "empty", "mem", "copy"} {
		file("metadata/app/"+t+".sql", "")
	}
	file("data/app/visits/all_1_1_0/count.txt", "")
	file("data/app/visits/all_2_2_0/count.txt", "")
	file("data/app/%2Einner_id%2Eab%2Dcd/all_1_1_0/count.txt", "")
	file("data/app/mem/data.bin", "")
	// Deduplicated: the same bytes as a part of visits.
	file("data/app/copy/all_1_1_0/count.txt", "data/app/visits/all_1_1_0/count.txt")
	write(".backup", "<config><version>1</version><contents>"+files.String()+"</contents></config>")

	saved, dbs, err := chBackupCounts(context.Background(), localRun, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range saved.Rows {
		got = append(got, fmt.Sprintf("%s.%s=%d/%v", r.Database, r.Table, r.Rows, r.Counted))
	}
	want := "app..inner_id.ab-cd=5/true app.by_day=0/true app.copy=70/true app.empty=0/true app.mem=0/false app.visits=100/true"
	if strings.Join(got, " ") != want || saved.Tables != 6 || fmt.Sprint(dbs) != "[app]" {
		t.Fatalf("counts %s (%d tables, %v)\nwant   %s", strings.Join(got, " "), saved.Tables, dbs, want)
	}
}
