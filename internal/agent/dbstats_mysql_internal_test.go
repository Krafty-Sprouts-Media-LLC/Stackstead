package agent

import (
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// MariaDB's and MySQL's numbers (decision 0020 section 7): the status and
// variables lines, the reading connection left out, queries a second from
// the second read.
func TestParseMySQL(t *testing.T) {
	out := "Innodb_buffer_pool_read_requests\t1000\nInnodb_buffer_pool_reads\t50\nQuestions\t120\nThreads_connected\t4\n" +
		"max_connections\t151\nversion\t11.8.3-MariaDB-ubu2404\nsize_bytes\t4194304\n"
	t0 := time.Unix(1000, 0)
	vals, m, err := parseMySQL(out, t0, dbMark{})
	if err != nil {
		t.Fatal(err)
	}
	if vals["connections"] != 3 || vals["max_connections"] != 151 || vals["size_bytes"] != 4194304 || vals["cache_hit_pct"] != 95 || m.version != "11.8.3" {
		t.Fatalf("%v %+v", vals, m)
	}
	if _, ok := vals["queries_per_s"]; ok {
		t.Fatal("queries a second from one read")
	}
	out2 := "Questions\t720\nThreads_connected\t1\nmax_connections\t151\nversion\t8.4.3\nsize_bytes\t0\n"
	vals, m, err = parseMySQL(out2, t0.Add(time.Minute), m)
	if err != nil {
		t.Fatal(err)
	}
	if vals["queries_per_s"] != 10 || vals["connections"] != 0 || m.version != "8.4.3" {
		t.Fatalf("%v %+v", vals, m)
	}
	// Warming up, more read from disk than asked: no share, never below 0.
	vals, _, _ = parseMySQL("Innodb_buffer_pool_read_requests\t100\nInnodb_buffer_pool_reads\t800\nQuestions\t1\nThreads_connected\t1\nmax_connections\t100\nsize_bytes\t0\n", t0, dbMark{})
	if _, ok := vals["cache_hit_pct"]; ok {
		t.Fatalf("a share while warming up: %v", vals)
	}
	if _, _, err := parseMySQL("ERROR 2002", t0, dbMark{}); err == nil {
		t.Fatal("no numbers read as numbers")
	}
}

func TestDatabaseOfMySQL(t *testing.T) {
	for image, want := range map[string]string{"mariadb:12.3": proto.EngineMariaDB, "mysql:8.4": proto.EngineMySQL} {
		s := proto.DesiredService{Image: image, Files: []proto.File{{Path: proto.MySQLClientFile}}}
		if e, _, _ := databaseOf(s); e != want {
			t.Errorf("%s: %q", image, e)
		}
	}
	// An app part on a MariaDB image is not one Stackstead runs.
	if e, _, _ := databaseOf(proto.DesiredService{Image: "mariadb:11.4"}); e != "" {
		t.Errorf("an app part: %q", e)
	}
}
