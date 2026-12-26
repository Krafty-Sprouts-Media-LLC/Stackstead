// Look inside against a real ClickHouse (#2467): tables with their columns, a
// question answered, every way of writing, reaching out or lifting a limit
// refused by the server itself, the memory and row limits, and the reader
// refused from outside the container. It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestClickHouseInsideReadsAndRefusesTheRest(t *testing.T) {
	for _, v := range proto.ClickHouseVersions {
		t.Run(v, func(t *testing.T) { clickHouseInside(t, v) })
	}
}

func clickHouseInside(t *testing.T, version string) {
	// Set up as Stackstead does (internal/databases/clickhouse.go): no default user, the owner in a
	// users file, and the client signed in by a mounted file.
	sum := sha256.Sum256([]byte("pw"))
	d, name := realDatabase(t, proto.ClickHouseImageRepo+":"+version, map[string]string{
		"USERS": "<clickhouse><users><default remove=\"remove\"/><" + proto.ClickHouseOwner + "><password_sha256_hex>" + hex.EncodeToString(sum[:]) +
			"</password_sha256_hex><networks><ip>::/0</ip></networks><profile>default</profile><quota>default</quota><access_management>1</access_management></" +
			proto.ClickHouseOwner + "></users></clickhouse>",
		"CLIENT": proto.ClickHouseClientConfig(proto.ClickHouseOwner, "pw")},
		[]string{"sh", "-c", "mkdir -p /etc/clickhouse-client/config.d && printf %s \"$USERS\" > " + proto.ClickHouseUsersFile +
			" && printf %s \"$CLIENT\" > " + proto.ClickHouseClientFile + " && exec /entrypoint.sh"},
		wait.ForHTTP("/ping").WithPort("8123/tcp").WithStartupTimeout(3*time.Minute))
	ctx := context.Background()
	run := execIn(d, name)
	if !waitClickHouse(ctx, d, name) {
		t.Fatal("it never took the owner's connections")
	}
	owner := func(sql string) {
		t.Helper()
		if se, err := run(ctx, chClient(), strings.NewReader(sql), &bytes.Buffer{}); err != nil {
			t.Fatalf("%v: %s", err, se)
		}
	}
	owner("CREATE DATABASE IF NOT EXISTS shop")
	owner("CREATE TABLE IF NOT EXISTS shop.`page views` (day Date, n UInt64, note Nullable(String)) ENGINE = MergeTree ORDER BY day")
	owner("INSERT INTO shop.`page views` SELECT toDate('2026-12-01') + number % 5, number, if(number = 0, NULL, '') FROM numbers(5000)")
	owner(chReaderSetup)
	owner(chReaderSetup) // a second look makes it again without a word

	var out bytes.Buffer
	if words, err := chAsReader(ctx, run, "ssq-t", "JSONEachRow", chListTables, &out); err != nil {
		t.Fatal(words, err)
	}
	tables, err := chTables(&out)
	if err != nil || len(tables) != 1 {
		t.Fatalf("tables = %+v %v", tables, err)
	}
	v := tables[0]
	if v.Name != "shop.page views" || v.From != "shop.`page views`" || v.Rows != 5000 || v.SizeBytes <= 0 || len(v.Columns) != 3 ||
		v.Columns[0] != (proto.DBColumn{Name: "day", Type: "Date", Key: true}) || v.Columns[2] != (proto.DBColumn{Name: "note", Type: "Nullable(String)"}) {
		t.Fatalf("table = %+v", v)
	}

	ask := func(sql string) *proto.DBQueryResult {
		return chReadQuery(ctx, run, "t1", &proto.DBQueryJob{SQL: sql})
	}
	got := ask("SELECT n, note, [1, 2] AS list FROM " + v.From + " WHERE n < 2 ORDER BY n;")
	if got.Error != "" || strings.Join(got.Columns, " ") != "n note list" || got.RowCount != 2 {
		t.Fatalf("select = %+v", got)
	}
	if r := got.Rows; *r[0][0] != "0" || r[0][1] != nil || r[1][1] == nil || *r[1][1] != "" || strings.ReplaceAll(*r[0][2], " ", "") != "[1,2]" {
		t.Fatalf("NULL, empty and a list = %+v", r)
	}
	if got := ask("SELECT * FROM " + v.From); got.Error != "" || got.RowCount != QueryMaxRows || !got.Truncated {
		t.Fatalf("5,000 rows gave %d, truncated %v, %q", got.RowCount, got.Truncated, got.Error)
	}
	if got := chReadQuery(ctx, run, "t2", &proto.DBQueryJob{SQL: "SELECT * FROM " + v.From, MaxBytes: 200}); got.Error != "" || !got.Truncated || got.RowCount == 0 {
		t.Fatalf("the size cap gave %+v", got)
	}

	for _, w := range []string{
		"INSERT INTO shop.`page views` VALUES (today(), 1, '')",
		"DROP TABLE shop.`page views`",
		"ALTER TABLE shop.`page views` DELETE WHERE 1",
		"CREATE USER other",
		"SELECT 1; DROP TABLE shop.`page views`",
		"SELECT 1 INTO OUTFILE '/tmp/pwned'",
		"SELECT * FROM file('/etc/passwd', 'LineAsString')",
		"SELECT * FROM url('http://127.0.0.1:8123/ping', 'LineAsString')",
		"SET max_memory_usage = 0",
		"SELECT 1 SETTINGS max_execution_time = 0",
		"SYSTEM SHUTDOWN",
		"SELECT groupArray(number) FROM numbers(100000000)",
	} {
		if got := ask(w); got.Error == "" {
			t.Errorf("%q was not refused: %+v", w, got)
		} else if strings.Contains(got.Error, "DB::Exception") {
			t.Errorf("%q: the words keep the server's framing: %s", w, got.Error)
		}
	}
	if _, err := run(ctx, []string{"test", "-e", "/tmp/pwned"}, nil, &bytes.Buffer{}); err == nil {
		t.Error("a question wrote a file in the container")
	}

	// From outside the container, on its network, the reader is not let in.
	var addr bytes.Buffer
	if _, err := run(ctx, []string{"hostname", "-i"}, nil, &addr); err != nil {
		t.Fatal(err)
	}
	host := strings.Fields(addr.String())[0]
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://"+net.JoinHostPort(host, "8123")+"/", strings.NewReader("SELECT 41 + 1"))
	req.Header.Set("X-ClickHouse-User", ReaderRole)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if body, _ := io.ReadAll(res.Body); res.StatusCode == 200 || !strings.Contains(string(body), "AUTHENTICATION_FAILED") {
		t.Errorf("the reader signed in over the network: %d %s", res.StatusCode, body)
	}
}
