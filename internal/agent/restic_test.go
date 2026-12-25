// Tests for restic on the helper: secrets only in files, the pinned image and
// its limits, and every backup job kind against a fake Docker.
package agent_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// call is one restic container the fake was asked to run.
type call struct {
	o     docker.OneShot
	stdin []byte
}

// fakeRestic plays restic: answer gives stdout and an error per command.
type fakeRestic struct {
	mu      sync.Mutex
	calls   []call
	pulled  []string
	have    bool
	answer  func(args []string, stdin []byte) (string, error)
	started chan string // each command's first word, as it starts
	gate    chan struct{}
	stderr  string // what each command says on stderr
}

func (f *fakeRestic) RunOnce(ctx context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error) {
	if f.started != nil {
		f.started <- o.Cmd[0]
	}
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	var in []byte
	var readErr error
	if stdin != nil {
		in, readErr = io.ReadAll(stdin)
	}
	// Secret files are cleared once the container is done: keep a copy.
	files := map[string][]byte{}
	for k, v := range o.Files {
		files[k] = bytes.Clone(v)
	}
	o.Files = files
	f.mu.Lock()
	f.calls = append(f.calls, call{o, in})
	f.mu.Unlock()
	if readErr != nil {
		return "", readErr
	}
	out, err := "", error(nil)
	if f.answer != nil {
		out, err = f.answer(o.Cmd, in)
	}
	_, _ = io.WriteString(stdout, out)
	return f.stderr, err
}

func (f *fakeRestic) HasImage(context.Context, string) bool { return f.have }

func (f *fakeRestic) Pull(_ context.Context, image string, _ *proto.RegistryAuth) error {
	f.pulled = append(f.pulled, image)
	f.have = true
	return nil
}

func (f *fakeRestic) find(word string) []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []call
	for _, c := range f.calls {
		if c.o.Cmd[0] == word {
			out = append(out, c)
		}
	}
	return out
}

var repo = proto.Repo{URL: "s3:https://s3.example.com/b/stackstead/ws1", Region: "eu", AccessKeyID: "AKIA1", SecretKey: "s3cr3t-key"}

func TestResticSecretsOnlyInFiles(t *testing.T) {
	f := &fakeRestic{have: true}
	r := &agent.Restic{Driver: f}
	if _, err := r.Run(context.Background(), repo, []byte("pw-backup-key"), []string{"snapshots"}, nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	c := f.calls[0]
	for _, s := range append(slices.Clone(c.o.Env), c.o.Cmd...) {
		if strings.Contains(s, "s3cr3t-key") || strings.Contains(s, "pw-backup-key") {
			t.Fatalf("a secret is in the environment or command: %q", s)
		}
	}
	env := strings.Join(c.o.Env, "\n")
	for _, want := range []string{"RESTIC_REPOSITORY=" + repo.URL, "RESTIC_PASSWORD_FILE=/run/stackstead/password",
		"AWS_SHARED_CREDENTIALS_FILE=/run/stackstead/credentials", "AWS_DEFAULT_REGION=eu"} {
		if !strings.Contains(env, want) {
			t.Fatalf("env %q lacks %q", env, want)
		}
	}
	if string(c.o.Files["/run/stackstead/password"]) != "pw-backup-key" {
		t.Fatalf("password file = %q", c.o.Files["/run/stackstead/password"])
	}
	if !strings.Contains(string(c.o.Files["/run/stackstead/credentials"]), "aws_secret_access_key = s3cr3t-key") {
		t.Fatalf("credentials file = %q", c.o.Files["/run/stackstead/credentials"])
	}
}

func TestResticLimitsAndImage(t *testing.T) {
	f := &fakeRestic{}
	r := &agent.Restic{Driver: f}
	if _, err := r.Run(context.Background(), repo, []byte("pw"), []string{"snapshots"}, nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	o := f.calls[0].o
	if o.Image != agent.ResticImage || !strings.HasPrefix(agent.ResticImage, "restic/restic:") || !strings.Contains(agent.ResticImage, "@sha256:") {
		t.Fatalf("image = %q", o.Image)
	}
	if len(f.pulled) != 1 || f.pulled[0] != agent.ResticImage {
		t.Fatalf("pulled = %v", f.pulled)
	}
	if o.NanoCPUs != 1e9 || o.Memory != 512<<20 || o.BlkioWeight != 100 {
		t.Fatalf("limits = %d %d %d", o.NanoCPUs, o.Memory, o.BlkioWeight)
	}
}

// helperWorld is a reconciler with a backup key pair, a workspace key
// wrapped to it, and a fake restic.
type helperWorld struct {
	r       *agent.Reconciler
	d       *dbDocker
	f       *fakeRestic
	key     []byte
	wrapped []byte
	dir     string
}

// dbDocker is the fake Docker with a database container to exec into.
type dbDocker struct {
	*fakeDocker
	dump    string
	dumpErr error
	execs   [][]string
	stdins  [][]byte
	execOut func(cmd []string) (string, bool) // answers a command instead of the dump
	execErr func(cmd []string) error          // fails a command (nil: none fail)
	// readsPart says a command stops reading its input early, as pg_restore
	// does when it fails in the schema.
	readsPart func(cmd []string) bool
}

// findExec returns the first recorded exec whose joined args contain word.
func (d *dbDocker) findExec(word string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.execs {
		if strings.Contains(strings.Join(c, " "), word) {
			return c
		}
	}
	return nil
}

func (d *dbDocker) ExecIn(_ context.Context, name string, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
	var in []byte
	if stdin != nil && (d.readsPart == nil || !d.readsPart(cmd)) {
		in, _ = io.ReadAll(stdin)
	}
	d.mu.Lock()
	d.execs = append(d.execs, cmd)
	d.stdins = append(d.stdins, in)
	d.mu.Unlock()
	if d.execErr != nil {
		if err := d.execErr(cmd); err != nil {
			return err.Error(), err
		}
	}
	if d.execOut != nil {
		if out, ok := d.execOut(cmd); ok {
			_, _ = io.WriteString(stdout, out)
			return "", nil
		}
	}
	// Counts before a dump: default zero so dump-only tests still run.
	if cmd[0] == "psql" {
		_, _ = io.WriteString(stdout, "0\n")
		return "", nil
	}
	if len(cmd) >= 3 && cmd[0] == "sh" && strings.Contains(cmd[2], "INFO keyspace") {
		_, _ = io.WriteString(stdout, "# Keyspace\r\n")
		return "", nil
	}
	if d.dumpErr != nil {
		_, _ = io.WriteString(stdout, d.dump[:len(d.dump)/2])
		return "pg_dump: error: connection failed", d.dumpErr
	}
	_, err := io.WriteString(stdout, d.dump)
	return "", err
}

func newHelperWorld(t *testing.T) *helperWorld {
	t.Helper()
	dir := t.TempDir()
	d := &dbDocker{fakeDocker: newFakeDocker(), dump: "PGDMP-the-whole-dump"}
	d.containers["ss-db-1"] = &proto.ContainerState{Name: "ss-db-1", ServiceID: "db1", State: "running"}
	r, err := agent.NewReconciler(d, dir)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRestic{have: true, answer: func(args []string, _ []byte) (string, error) {
		if args[0] == "backup" {
			return `{"message_type":"status","percent_done":0.5}` + "\n" +
				`{"message_type":"summary","snapshot_id":"snap-` + strings.TrimPrefix(args[len(args)-1], "/") + `","data_added":2048}` + "\n", nil
		}
		return "", nil
	}}
	r.Restic = &agent.Restic{Driver: f}
	priv, err := agent.LoadOrCreateBackupKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{0x42}, 32)
	w, _ := keywrap.Wrap(priv.PublicKey(), key)
	return &helperWorld{r: r, d: d, f: f, key: key, wrapped: w, dir: dir}
}

func (h *helperWorld) job(kind proto.JobKind, b proto.BackupJob) proto.JobResult {
	b.Repo = repo
	if b.Wrapped == nil {
		b.Wrapped = h.wrapped
	}
	return h.r.RunJobWith(context.Background(), proto.Job{ID: "j1", Kind: kind, Backup: &b, Timeout: time.Minute},
		func(proto.JobLog) error { return nil })
}

func TestBackupVolumesMountsOnlyThatService(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data", "ss-vol-a-up"},
		Tags: []string{"service:svc1", "run:r1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	c := h.f.find("backup")[0]
	var data []docker.Mount
	for _, m := range c.o.Mounts {
		if strings.HasPrefix(m.Target, "/data") {
			data = append(data, m)
		}
	}
	if len(data) != 2 || data[0].Volume != "ss-vol-a-data" || data[0].Target != "/data/ss-vol-a-data" || !data[0].ReadOnly ||
		data[1].Volume != "ss-vol-a-up" || !data[1].ReadOnly {
		t.Fatalf("data mounts = %+v", data)
	}
	args := strings.Join(c.o.Cmd, " ")
	for _, want := range []string{"--tag service:svc1", "--tag run:r1", "--tag part:volumes", "--host svc1", "--json"} {
		if !strings.Contains(args, want) {
			t.Fatalf("args %q lack %q", args, want)
		}
	}
	if res.Backup.SnapshotIDs["volumes"] != "snap-data" || res.Backup.Bytes != 2048 {
		t.Fatalf("result = %+v", res.Backup)
	}
}

func TestBackupDatabaseStreamsDump(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	c := h.f.find("backup")[0]
	if string(c.stdin) != "PGDMP-the-whole-dump" {
		t.Fatalf("restic read %q", c.stdin)
	}
	if !strings.Contains(strings.Join(c.o.Cmd, " "), "--stdin --stdin-filename database.dump") {
		t.Fatalf("args = %v", c.o.Cmd)
	}
	if got := strings.Join(h.d.findExec("pg_dump"), " "); !strings.Contains(got, "pg_dump") || !strings.Contains(got, "--format=custom") {
		t.Fatalf("dump command = %q", got)
	}
	entries, _ := os.ReadDir(h.dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), "dump") {
			t.Fatalf("a dump file was written: %s", e.Name())
		}
	}
}

func TestBackupRedisDumpKeepsPasswordInside(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &proto.DBRef{ServiceID: "db1", Engine: "redis"},
		Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	got := strings.Join(h.d.findExec("--rdb"), " ")
	if !strings.Contains(got, "redis-cli") || !strings.Contains(got, "--rdb -") || !strings.Contains(got, "REDISCLI_AUTH") {
		t.Fatalf("redis dump command = %q", got)
	}
	if !strings.Contains(strings.Join(h.f.find("backup")[0].o.Cmd, " "), "--stdin-filename database.rdb") {
		t.Fatal("redis dump is not named database.rdb")
	}
}

func TestBackupDatabaseDumpFailureFails(t *testing.T) {
	h := newHelperWorld(t)
	h.d.dumpErr = errors.New("pg_dump ended with exit code 1")
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"},
		Tags: []string{"service:db1"}})
	if res.OK {
		t.Fatal("a failed dump counted as a backup")
	}
	if !strings.Contains(res.Message, "connection failed") && !strings.Contains(res.Message, "exit code 1") {
		t.Fatalf("message = %q", res.Message)
	}
}

func TestBackupSettingsFromJob(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte(`{"env":{"A":"1"}}`), Tags: []string{"service:svc1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	c := h.f.find("backup")[0]
	if string(c.stdin) != `{"env":{"A":"1"}}` || !strings.Contains(strings.Join(c.o.Cmd, " "), "--stdin-filename settings.json") {
		t.Fatalf("settings backup = %q %v", c.stdin, c.o.Cmd)
	}
}

func TestBackupRetentionKeepsTags(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Tags: []string{"service:svc1"},
		Keep: &proto.Retention{Daily: 7, Weekly: 4, Monthly: 6}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	f := h.f.find("forget")
	if len(f) != 1 {
		t.Fatalf("forget calls = %d", len(f))
	}
	args := strings.Join(f[0].o.Cmd, " ")
	for _, want := range []string{"--tag service:svc1", "--keep-daily 7", "--keep-weekly 4", "--keep-monthly 6", "--keep-tag keep", "--keep-tag undo"} {
		if !strings.Contains(args, want) {
			t.Fatalf("forget args %q lack %q", args, want)
		}
	}
	if strings.Contains(args, "--keep-hourly") || strings.Contains(args, "--prune") {
		t.Fatalf("forget args %q", args)
	}
}

func TestBackupSQLiteDetected(t *testing.T) {
	h := newHelperWorld(t)
	base := h.f.answer
	h.f.answer = func(args []string, in []byte) (string, error) {
		if args[0] == "ls" {
			return `{"struct_type":"snapshot","id":"x"}` + "\n" + `{"struct_type":"node","name":"app.db","type":"file","path":"/data/v/app.db"}` + "\n", nil
		}
		return base(args, in)
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"v"}, Tags: []string{"service:s"}})
	if !res.OK || !res.Backup.SQLite {
		t.Fatalf("sqlite = %v, %s", res.Backup, res.Message)
	}
}

// #599: a volume holding a MySQL, MongoDB or PostgreSQL data folder is named,
// and a server engine wins over a SQLite file beside it.
func TestBackupLiveDatabaseNamed(t *testing.T) {
	for file, want := range map[string]string{"ibdata1": "MySQL", "WiredTiger": "MongoDB", "PG_VERSION": "PostgreSQL", "notes.sqlite": "SQLite", "readme.txt": ""} {
		h := newHelperWorld(t)
		base := h.f.answer
		h.f.answer = func(args []string, in []byte) (string, error) {
			if args[0] == "ls" {
				return `{"struct_type":"node","name":"app.db","type":"file"}` + "\n" + `{"struct_type":"node","name":"` + file + `","type":"file"}` + "\n", nil
			}
			return base(args, in)
		}
		res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"v"}, Tags: []string{"service:s"}})
		if want == "" {
			want = "SQLite" // app.db is there too
		}
		if !res.OK || res.Backup.LiveDB != want || !res.Backup.SQLite {
			t.Fatalf("%s: liveDb = %q, want %q (%s)", file, res.Backup.LiveDB, want, res.Message)
		}
	}
}

// #601: the weekly prune reads back a share of the data; damage is
// reported as words, a check that could not run is a failure, not damage.
func TestPruneVerifiesAShare(t *testing.T) {
	cases := []struct {
		err        error
		ok         bool
		wantDamage string
	}{
		{nil, true, ""},
		{&docker.ExitError{Code: 1, Stderr: "Fatal: repository contains errors\npack 1a2b not found"}, true, "The stored data is damaged"},
		// No lock: the prune still worked, and it is no damage.
		{&docker.ExitError{Code: 11, Stderr: "unable to create lock in backend: repository is already locked"}, true, ""},
	}
	for _, c := range cases {
		h := newHelperWorld(t)
		base := h.f.answer
		var checked []string
		h.f.answer = func(args []string, in []byte) (string, error) {
			if args[0] == "check" {
				checked = args
				return "", c.err
			}
			return base(args, in)
		}
		res := h.job(proto.JobBackupForget, proto.BackupJob{Prune: true, Verify: "3/52"})
		if !slices.Contains(checked, "--read-data-subset") || !slices.Contains(checked, "3/52") {
			t.Fatalf("check args = %v", checked)
		}
		if res.OK != c.ok {
			t.Fatalf("%v: ok = %v (%s)", c.err, res.OK, res.Message)
		}
		damage := ""
		if res.Backup != nil {
			damage = res.Backup.Damage
		}
		if (c.wantDamage == "") != (damage == "") || !strings.HasPrefix(damage, c.wantDamage) {
			t.Fatalf("%v: damage = %q", c.err, damage)
		}
	}
	h := newHelperWorld(t)
	if res := h.job(proto.JobBackupForget, proto.BackupJob{Prune: true, Verify: "all; rm -rf /"}); res.OK {
		t.Fatal("a share that is not n/m was checked")
	}
}

func TestBackupWithBadWrapFails(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Wrapped: []byte("not a wrap at all")})
	if res.OK || !strings.Contains(res.Message, "backup key") {
		t.Fatalf("res = %+v", res)
	}
	if len(h.f.calls) != 0 {
		t.Fatal("restic ran without the key")
	}
}

func TestKeyMakeReturnsWrapsOnly(t *testing.T) {
	h := newHelperWorld(t)
	a, _ := keywrap.NewPair()
	b, _ := keywrap.NewPair()
	res := h.job(proto.JobKeyMake, proto.BackupJob{Wrapped: []byte{}, WrapTo: [][]byte{a.PublicKey().Bytes(), b.PublicKey().Bytes()}})
	if !res.OK || len(res.Backup.Wraps) != 2 {
		t.Fatalf("res = %+v", res)
	}
	ka, err := keywrap.Unwrap(a, res.Backup.Wraps[0])
	if err != nil {
		t.Fatal(err)
	}
	kb, err := keywrap.Unwrap(b, res.Backup.Wraps[1])
	if err != nil || !bytes.Equal(ka, kb) || len(ka) != 32 {
		t.Fatalf("keys differ or wrong length: %v", err)
	}
	raw, _ := json.Marshal(res)
	if bytes.Contains(raw, ka) {
		t.Fatal("the result carries the key in plain form")
	}
	_ = filepath.WalkDir(h.dir, func(p string, e os.DirEntry, _ error) error {
		if e != nil && !e.IsDir() {
			if b, _ := os.ReadFile(p); bytes.Contains(b, ka) {
				t.Fatalf("%s holds the key", p)
			}
		}
		return nil
	})
}

func TestKeyWrapRewraps(t *testing.T) {
	h := newHelperWorld(t)
	other, _ := keywrap.NewPair()
	res := h.job(proto.JobKeyWrap, proto.BackupJob{WrapTo: [][]byte{other.PublicKey().Bytes()}})
	if !res.OK || len(res.Backup.Wraps) != 1 {
		t.Fatalf("res = %+v", res)
	}
	got, err := keywrap.Unwrap(other, res.Backup.Wraps[0])
	if err != nil || !bytes.Equal(got, h.key) {
		t.Fatalf("rewrapped key = %x, %v", got, err)
	}
}

func TestStorageCheckInitsWhenMissing(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		switch args[0] {
		case "cat":
			return "", &docker.ExitError{Code: 10, Stderr: "Fatal: repository does not exist"}
		case "stats":
			return `{"total_size":1234,"total_file_count":3}`, nil
		}
		return "", nil
	}
	res := h.job(proto.JobStorageCheck, proto.BackupJob{})
	if !res.OK || res.Backup.RepoBytes != 1234 {
		t.Fatalf("res = %+v", res)
	}
	if len(h.f.find("init")) != 1 {
		t.Fatal("the repository was not started")
	}
}

// #1629: open only, as a key from the recovery kit is proved, never starts a
// store: an empty bucket would otherwise "open" with any key.
func TestStorageCheckOpenOnlyNeverInits(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "cat" {
			return "", &docker.ExitError{Code: 10, Stderr: "Fatal: repository does not exist"}
		}
		return "", nil
	}
	res := h.job(proto.JobStorageCheck, proto.BackupJob{OpenOnly: true})
	if res.OK || !strings.Contains(res.Message, "no backups in this storage") {
		t.Fatalf("res = %+v", res)
	}
	if len(h.f.find("init")) != 0 {
		t.Fatal("open only started a repository")
	}
}

// The storage test also reads the bucket's expiry rules and hands the answer
// back (#777): here a bucket whose rule expires everything in stackstead/.
func TestStorageCheckReportsABucketRuleThatExpiresBackups(t *testing.T) {
	h := newHelperWorld(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprint(w, `<LifecycleConfiguration><Rule><ID>tidy</ID><Status>Enabled</Status><Filter><Prefix>stackstead/</Prefix></Filter><Expiration><Days>30</Days></Expiration></Rule></LifecycleConfiguration>`)
	}))
	defer srv.Close()
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "stats" {
			return `{"total_size":1}`, nil
		}
		return "", nil
	}
	old := repo // the harness gives every job this repository
	repo = proto.Repo{URL: "s3:" + srv.URL + "/bkt/stackstead/ws1", AccessKeyID: "k", SecretKey: "s"}
	defer func() { repo = old }()
	res := h.job(proto.JobStorageCheck, proto.BackupJob{})
	if !res.OK || res.Backup.Expiry == nil || res.Backup.Expiry.State != proto.ExpiryRules || len(res.Backup.Expiry.Rules) != 1 || res.Backup.Expiry.Rules[0] != "tidy" {
		t.Fatalf("res = %+v, expiry = %+v", res, res.Backup.Expiry)
	}
}

func TestStorageCheckWrongKeyExplains(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		return "", &docker.ExitError{Code: 1, Stderr: "Fatal: unable to open config file: Stat: The Access Key Id you provided does not exist in our records."}
	}
	res := h.job(proto.JobStorageCheck, proto.BackupJob{})
	if res.OK || !strings.Contains(res.Message, "Access Key Id") {
		t.Fatalf("res = %+v", res)
	}
	if len(h.f.find("init")) != 0 {
		t.Fatal("init ran on a refused storage")
	}
}

func TestOneBackupAtATime(t *testing.T) {
	h := newHelperWorld(t)
	h.f.started = make(chan string, 10)
	h.f.gate = make(chan struct{})
	done := make(chan proto.JobResult, 2)
	for range 2 {
		go func() {
			done <- h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Tags: []string{"service:s"}})
		}()
	}
	<-h.f.started
	select {
	case w := <-h.f.started:
		t.Fatalf("a second restic (%s) started while the first ran", w)
	case <-time.After(300 * time.Millisecond):
	}
	close(h.f.gate)
	<-done
	<-done
}

func TestForgetByIDs(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackupForget, proto.BackupJob{ForgetIDs: []string{"aaa11111", "bbb22222"}})
	if !res.OK {
		t.Fatalf("forget failed: %s", res.Message)
	}
	got := strings.Join(h.f.find("forget")[0].o.Cmd, " ")
	if got != "forget --retry-lock 1m -- aaa11111 bbb22222" {
		t.Fatalf("forget args = %q", got)
	}
}

func TestPruneOnlyRunsPrune(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackupForget, proto.BackupJob{Prune: true})
	if !res.OK {
		t.Fatalf("prune failed: %s", res.Message)
	}
	if len(h.f.find("forget")) != 0 || len(h.f.find("prune")) != 1 {
		t.Fatalf("calls = %+v", h.f.calls)
	}
}

func TestForgetWithoutRulesRefuses(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackupForget, proto.BackupJob{})
	if res.OK || len(h.f.calls) != 0 {
		t.Fatalf("a forget with no rules ran: %+v", res)
	}
}

func TestTagKeepAddsAndRemoves(t *testing.T) {
	h := newHelperWorld(t)
	if res := h.job(proto.JobBackupTag, proto.BackupJob{SnapshotID: "abcd1234", TagAdd: []string{"keep"}}); !res.OK {
		t.Fatalf("tag: %s", res.Message)
	}
	if res := h.job(proto.JobBackupTag, proto.BackupJob{SnapshotID: "abcd1234", TagRemove: []string{"keep"}}); !res.OK {
		t.Fatalf("untag: %s", res.Message)
	}
	tags := h.f.find("tag")
	if len(tags) != 2 || strings.Join(tags[0].o.Cmd, " ") != "tag --retry-lock 30m --add keep -- abcd1234" || strings.Join(tags[1].o.Cmd, " ") != "tag --retry-lock 30m --remove keep -- abcd1234" {
		t.Fatalf("tag calls = %+v", tags)
	}
}

// Snapshot names reach restic as arguments, so only restic's own hex names
// pass: a name that looks like an option never runs.
func TestSnapshotIDsMustBeHex(t *testing.T) {
	h := newHelperWorld(t)
	for _, j := range []struct {
		kind proto.JobKind
		b    proto.BackupJob
	}{
		{proto.JobBackupForget, proto.BackupJob{ForgetIDs: []string{"--keep-last=0"}}},
		{proto.JobBackupForget, proto.BackupJob{ForgetIDs: []string{"abcd1234", "-x"}}},
		{proto.JobBackupTag, proto.BackupJob{SnapshotID: "--remove-everything", TagAdd: []string{"keep"}}},
		{proto.JobBackupTag, proto.BackupJob{SnapshotID: "abcd1234", TagAdd: []string{"--x"}}},
	} {
		if res := h.job(j.kind, j.b); res.OK {
			t.Fatalf("%s with %+v ran", j.kind, j.b)
		}
	}
	if len(h.f.calls) != 0 {
		t.Fatalf("restic ran: %+v", h.f.calls)
	}
}

func restoreWorld(t *testing.T, free int64, size int64) *helperWorld {
	t.Helper()
	h := newHelperWorld(t)
	h.r.DiskFree = func() (int64, error) { return free, nil }
	h.f.answer = func(args []string, _ []byte) (string, error) {
		switch args[0] {
		case "stats":
			return fmt.Sprintf(`{"total_size":%d}`, size), nil
		case "dump":
			if args[len(args)-1] == "settings.json" {
				return `{"service":{"name":"shop-web"}}`, nil
			}
			return "PGDMP-restored", nil
		}
		return "", nil
	}
	return h
}

// #597: a PostgreSQL dump loads into a database several times its size.
func TestRestorePostgresCountsTheLoadedSize(t *testing.T) {
	h := restoreWorld(t, 4<<30, 1<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"}}})
	if res.OK || !strings.Contains(res.Message, "needs 5.0 GB free") {
		t.Fatalf("a 1 GB dump with 4 GB free = %+v", res)
	}
}

func TestRestoreRefusesWithoutRoom(t *testing.T) {
	h := restoreWorld(t, 5<<30, 10<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234", Into: &proto.RestoreTarget{Volumes: map[string]string{"v": "v-r1"}}})
	if res.OK || !strings.Contains(res.Message, "needs 13.0 GB free") || !strings.Contains(res.Message, "has 5.0 GB") {
		t.Fatalf("res = %+v", res)
	}
	if len(h.f.find("restore")) != 0 {
		t.Fatal("restored without room")
	}
}

func TestRestoreVolumesIntoNewVolumes(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Volumes: map[string]string{"ss-vol-a-data": "ss-vol-a-data-rqwert"}}})
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	c := h.f.find("restore")[0]
	var data []docker.Mount
	for _, m := range c.o.Mounts {
		if strings.HasPrefix(m.Target, "/data") {
			data = append(data, m)
		}
	}
	if len(data) != 1 || data[0].Volume != "ss-vol-a-data-rqwert" || data[0].Target != "/data/ss-vol-a-data" || data[0].ReadOnly {
		t.Fatalf("mounts = %+v (the live volume must never be mounted)", data)
	}
	if got := strings.Join(c.o.Cmd, " "); got != "restore --retry-lock 30m abcd1234 --target / --include /data/ss-vol-a-data" {
		t.Fatalf("args = %q", got)
	}
	if !slices.Contains(h.d.calls, "volume ss-vol-a-data-rqwert") {
		t.Fatalf("the new volume was not made: %v", h.d.calls)
	}
}

// #546: a move's last copy restores each volume over the copy it already
// holds, with the volume as restic's target, so --delete removes only what
// the point lacks in that volume.
func TestRestoreOverACopyDeletesWithinEachVolume(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234", Into: &proto.RestoreTarget{Over: true,
		Volumes: map[string]string{"ss-vol-a-data": "ss-vol-a-data-rqwert", "ss-vol-a-up": "ss-vol-a-up-rqwert"}}})
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	rs := h.f.find("restore")
	if len(rs) != 2 {
		t.Fatalf("restores = %d, want one per volume", len(rs))
	}
	for i, want := range []struct{ stored, to string }{{"ss-vol-a-data", "ss-vol-a-data-rqwert"}, {"ss-vol-a-up", "ss-vol-a-up-rqwert"}} {
		c := rs[i]
		if got := strings.Join(c.o.Cmd, " "); got != "restore --retry-lock 30m abcd1234:/data/"+want.stored+" --target /data/"+want.stored+" --delete" {
			t.Fatalf("args = %q", got)
		}
		var data []docker.Mount
		for _, m := range c.o.Mounts {
			if strings.HasPrefix(m.Target, "/data") {
				data = append(data, m)
			}
		}
		if len(data) != 1 || data[0].Volume != want.to || data[0].Target != "/data/"+want.stored || data[0].ReadOnly {
			t.Fatalf("mounts = %+v", data)
		}
	}
}

func TestRestorePostgresPipesDump(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.d.execOut = func(cmd []string) (string, bool) {
		if cmd[0] == "psql" {
			return "orders|3\ncustomers|12\n", true
		}
		return "", false
	}
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"}}})
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	if got := strings.Join(h.f.find("dump")[0].o.Cmd, " "); got != "dump --retry-lock 30m abcd1234 database.dump" {
		t.Fatalf("dump args = %q", got)
	}
	if !strings.Contains(strings.Join(h.d.execs[0], " "), "pg_restore") || string(h.d.stdins[0]) != "PGDMP-restored" {
		t.Fatalf("restore exec = %v, stdin %q", h.d.execs[0], h.d.stdins[0])
	}
	if len(res.Backup.Tables) != 2 || res.Backup.Tables[0] != (proto.Count{Name: "orders", N: 3}) {
		t.Fatalf("tables = %+v", res.Backup.Tables)
	}
}

func TestRestoreRedisWritesRDBBeforeStart(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "redis"}, Volumes: map[string]string{"data": "ss-vol-e-data-rqwert"}}})
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	c := h.f.calls[len(h.f.calls)-1]
	if len(c.o.Entrypoint) == 0 || !strings.Contains(strings.Join(c.o.Cmd, " "), "dump --retry-lock 30m abcd1234 database.rdb > /out/dump.rdb") {
		t.Fatalf("redis restore = %+v %v", c.o.Entrypoint, c.o.Cmd)
	}
	if len(h.d.execs) != 0 {
		t.Fatal("the redis copy was reached into before it started")
	}
	// #596: an append-only Redis ignores dump.rdb, so the data is also its AOF base.
	cmd := strings.Join(c.o.Cmd, " ")
	for _, want := range []string{"cp /out/dump.rdb /out/appendonlydir/appendonly.aof.1.base.rdb",
		"appendonly.aof.manifest", "file appendonly.aof.1.base.rdb seq 1 type b"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("redis restore does not write the AOF base (%q): %s", want, cmd)
		}
	}
}

func TestRestoreSettingsReadsBack(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234", Parts: []string{"settings"}})
	if !res.OK || string(res.Backup.Settings) != `{"service":{"name":"shop-web"}}` {
		t.Fatalf("res = %+v", res)
	}
}

// restic's tag command rewrites a snapshot under a new ID, so a tag job finds
// the point by its run tag and reports the new ID.
func TestTagByRunReturnsNewID(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "snapshots" {
			return `[{"id":"ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000","tags":["run:r1","keep"]}]`, nil
		}
		return "", nil
	}
	res := h.job(proto.JobBackupTag, proto.BackupJob{Tags: []string{"run:r1"}, TagAdd: []string{"keep"}})
	if !res.OK || res.Backup.SnapshotIDs["tagged"] != "ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000" {
		t.Fatalf("res = %+v", res)
	}
	tag := strings.Join(h.f.find("tag")[0].o.Cmd, " ")
	if !strings.Contains(tag, "--add keep") || !strings.Contains(tag, "--tag run:r1") {
		t.Fatalf("tag args = %q", tag)
	}
}

func TestPostgresBackupCountsTables(t *testing.T) {
	h := newHelperWorld(t)
	h.d.execOut = func(cmd []string) (string, bool) {
		if cmd[0] == "psql" {
			joined := strings.Join(cmd, " ")
			if !strings.Contains(joined, "information_schema.tables") ||
				!strings.Contains(joined, "pg_catalog") ||
				!strings.Contains(joined, "information_schema") {
				t.Fatalf("count query must skip system schemas: %q", joined)
			}
			return "4\n", true
		}
		return "", false
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"},
		Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres"}, Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if res.Backup.Saved == nil || res.Backup.Saved.Tables != 4 {
		t.Fatalf("Saved = %+v; want Tables 4", res.Backup.Saved)
	}
	if got := strings.Join(h.d.execs[0], " "); !strings.Contains(got, "psql") {
		t.Fatalf("first exec was not the table count: %q", got)
	}
	if got := strings.Join(h.d.execs[1], " "); !strings.Contains(got, "pg_dump") {
		t.Fatalf("dump command = %q", got)
	}
}

func TestVolumeBackupCountsFiles(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "backup" {
			return `{"message_type":"summary","snapshot_id":"snap-data","data_added":2048,"total_files_processed":12,"total_bytes_processed":5368709120}` + "\n", nil
		}
		if args[0] == "ls" {
			return "", nil
		}
		return "", nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if res.Backup.Saved == nil || res.Backup.Saved.Files != 12 {
		t.Fatalf("Saved = %+v; want Files 12", res.Backup.Saved)
	}
	// What it read, not what it added, is the data's size (#1395 item 3).
	if res.Backup.SourceBytes != 5368709120 || res.Backup.Bytes != 2048 {
		t.Fatalf("read %d, added %d", res.Backup.SourceBytes, res.Backup.Bytes)
	}
}

func TestRedisBackupCountsKeys(t *testing.T) {
	h := newHelperWorld(t)
	h.d.execOut = func(cmd []string) (string, bool) {
		joined := strings.Join(cmd, " ")
		if strings.Contains(joined, "INFO keyspace") {
			// Keys in db0 and db3 both count (#1100).
			return "# Keyspace\r\ndb0:keys=4,expires=0,avg_ttl=0\r\ndb3:keys=3,expires=1,avg_ttl=900\r\n", true
		}
		return "", false
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"},
		Database: &proto.DBRef{ServiceID: "db1", Engine: "redis"}, Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if res.Backup.Saved == nil || res.Backup.Saved.Keys != 7 {
		t.Fatalf("Saved = %+v; want Keys 7", res.Backup.Saved)
	}
}

// Servers of one workspace share a repository: a command that takes a lock
// waits for another server's (retention, prune) instead of failing.
func TestResticWaitsForLocks(t *testing.T) {
	f := &fakeRestic{have: true}
	r := &agent.Restic{Driver: f}
	for _, args := range [][]string{{"backup", "/data"}, {"forget", "--tag", "x"}, {"prune"}, {"restore", "abcd1234"}, {"cat", "config"}, {"init"}} {
		if _, err := r.Run(context.Background(), repo, []byte("pw"), args, nil, nil, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]bool{"backup": true, "forget": true, "prune": true, "restore": true, "cat": false, "init": false}
	for _, c := range f.calls {
		has := len(c.o.Cmd) > 2 && c.o.Cmd[1] == "--retry-lock" && c.o.Cmd[2] == "30m"
		if has != want[c.o.Cmd[0]] {
			t.Fatalf("%v: retry-lock %v, want %v", c.o.Cmd, has, want[c.o.Cmd[0]])
		}
	}
}

// #866: a restore into a copy can be stopped by a JobCancel naming it, as
// when someone stops a restore while it prepares.
func TestRestoreIntoCopyCanBeCancelled(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.f.started = make(chan string, 16)
	h.f.gate = make(chan struct{})
	done := make(chan proto.JobResult, 1)
	go func() {
		done <- h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234", Into: &proto.RestoreTarget{Volumes: map[string]string{"v": "v-r1"}}})
	}()
	select {
	case <-h.f.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the restore never started")
	}
	if res := h.r.RunJob(context.Background(), proto.Job{ID: "c1", Kind: proto.JobCancel, Target: "j1", Timeout: time.Minute}); !res.OK {
		t.Fatalf("cancel: %+v", res)
	}
	select {
	case res := <-done:
		if res.OK {
			t.Fatalf("the restore finished OK after it was cancelled: %+v", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the restore went on after it was cancelled")
	}
}

// #1097: after a backup succeeds the helper writes the bucket's map it was
// given; a map that cannot be written never fails the backup, and a failed
// backup writes none.
func TestBackupWritesTheBucketMap(t *testing.T) {
	h := newHelperWorld(t)
	var wrote []proto.BucketFile
	h.r.PutMap = func(_ context.Context, _ proto.Repo, files []proto.BucketFile) error {
		wrote = append(wrote, files...)
		return nil
	}
	m := []proto.BucketFile{{Key: "stackstead/README.txt", Body: []byte("hello")}}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte(`{}`), Tags: []string{"service:svc1"}, Map: m})
	if !res.OK || len(wrote) != 1 || wrote[0].Key != "stackstead/README.txt" || res.Backup.MapError != "" {
		t.Fatalf("ok %v, wrote %v, map error %q", res.OK, wrote, res.Backup.MapError)
	}

	h.r.PutMap = func(context.Context, proto.Repo, []proto.BucketFile) error { return errors.New("AccessDenied") }
	res = h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte(`{}`), Tags: []string{"service:svc1"}, Map: m})
	if !res.OK || res.Backup.MapError != "AccessDenied" {
		t.Fatalf("a map that could not be written: ok %v, map error %q", res.OK, res.Backup.MapError)
	}

	wrote = nil
	h.r.PutMap = func(_ context.Context, _ proto.Repo, files []proto.BucketFile) error {
		wrote = append(wrote, files...)
		return nil
	}
	res = h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"nonsense"}, Tags: []string{"service:svc1"}, Map: m})
	if res.OK || len(wrote) != 0 {
		t.Fatalf("a failed backup wrote the map: ok %v, wrote %v", res.OK, wrote)
	}
}

// #1169: the retention forget after a backup says which restore points it
// removed, read from restic's --json answer, so the control server stops
// offering them for restore.
func TestBackupRetentionReportsWhatItRemoved(t *testing.T) {
	h := newHelperWorld(t)
	gone1, gone2 := strings.Repeat("a", 64), strings.Repeat("b", 64)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		switch args[0] {
		case "backup":
			return `{"message_type":"summary","snapshot_id":"` + strings.Repeat("c", 64) + `","data_added":1}` + "\n", nil
		case "forget":
			return `[{"host":"svc1","keep":[{"id":"` + strings.Repeat("c", 64) + `","short_id":"cccccccc"}],` +
				`"remove":[{"id":"` + gone1 + `","short_id":"aaaaaaaa"}]},` +
				`{"host":"svc1","keep":[],"remove":[{"id":"` + gone2 + `","short_id":"bbbbbbbb"},{"id":"not-a-name"}]}]` + "\n", nil
		}
		return "", nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Tags: []string{"service:svc1"},
		Keep: &proto.Retention{Daily: 7}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if got := strings.Join(res.Backup.Forgotten, ","); got != gone1+","+gone2 {
		t.Fatalf("forgotten = %q, want the two removed names", got)
	}
	if args := strings.Join(h.f.find("forget")[0].o.Cmd, " "); !strings.Contains(args, "--json") {
		t.Fatalf("forget args %q lack --json", args)
	}
}

// #1169: a retention forget that removed nothing reports nothing, and one
// whose answer is not JSON still keeps the backup.
func TestBackupRetentionWithoutRemovalsReportsNone(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Tags: []string{"service:svc1"},
		Keep: &proto.Retention{Daily: 7}})
	if !res.OK || len(res.Backup.Forgotten) != 0 {
		t.Fatalf("result = %+v", res)
	}
}

// With --json, restic says a fatal error as a JSON line: the person reads
// its message in words, not the JSON (#1206 review).
func TestRetentionFailureSaysResticsMessage(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		switch args[0] {
		case "backup":
			return `{"message_type":"summary","snapshot_id":"` + strings.Repeat("c", 64) + `","data_added":1}` + "\n", nil
		case "forget":
			return "", &docker.ExitError{Code: 1, Stderr: `{"message_type":"exit_error","code":1,"message":"Fatal: unable to create lock in backend: repository is already locked"}`}
		}
		return "", nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Tags: []string{"service:svc1"},
		Keep: &proto.Retention{Daily: 7}})
	if !res.OK || res.Detail != "Retention did not run: another backup or clean-up is using the storage; it is tried again" {
		t.Fatalf("result = %+v", res)
	}
}

// #1170: a forget of everything with a part's tags (a deleted app's
// removal) takes the points kept for good and the undo points too, by the
// names restic gives now, so an out-of-date name recorded by the control
// server cannot leave one behind.
func TestForgetAllTakesPinnedPointsByTheirCurrentNames(t *testing.T) {
	h := newHelperWorld(t)
	kept, undo := strings.Repeat("a", 64), strings.Repeat("b", 64)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "snapshots" {
			return `[{"id":"` + kept + `","tags":["service:svc1","keep"]},{"id":"` + undo + `","tags":["service:svc2","undo"]},{"id":"--bad"}]`, nil
		}
		return "", nil
	}
	res := h.job(proto.JobBackupForget, proto.BackupJob{Tags: []string{"service:svc1", "service:svc2"}, Keep: &proto.Retention{}, All: true})
	if !res.OK {
		t.Fatalf("forget failed: %s", res.Message)
	}
	list := strings.Join(h.f.find("snapshots")[0].o.Cmd, " ")
	if !strings.Contains(list, "--tag service:svc1") || !strings.Contains(list, "--tag service:svc2") {
		t.Fatalf("snapshots args = %q", list)
	}
	f := h.f.find("forget")
	if len(f) != 1 {
		t.Fatalf("forget calls = %d", len(f))
	}
	if got := strings.Join(f[0].o.Cmd, " "); !strings.HasSuffix(got, "-- "+kept+" "+undo) {
		t.Fatalf("forget args = %q, want the two listed names", got)
	}
}

// #1170: a forget of everything never runs without a part's tag: with no
// tag it would remove every restore point in the storage.
func TestForgetAllRefusesWithoutAPartTag(t *testing.T) {
	h := newHelperWorld(t)
	for _, tags := range [][]string{nil, {"platform"}, {"run:r1"}} {
		res := h.job(proto.JobBackupForget, proto.BackupJob{Tags: tags, Keep: &proto.Retention{}, All: true})
		if res.OK || len(h.f.find("snapshots"))+len(h.f.find("forget")) != 0 {
			t.Fatalf("tags %v: a forget of everything ran: %+v", tags, res)
		}
	}
}

// #1217: a listing of every restore point in the storage, for the control
// server's reconcile. Only a complete listing is reported: anything restic
// says on stderr (a snapshot it could not load) fails the job, so a partial
// listing never marks a restore point gone.
func TestListAnswersOnlyForThePointsAsked(t *testing.T) {
	h := newHelperWorld(t)
	a, b, n := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "snapshots" {
			return `[{"id":"` + a + `","short_id":"aaaaaaaa","tags":["service:x","run:r1"]},{"id":"` + n + `","tags":["run:r3","keep"]},{"id":"--bad","tags":["run:r2"]}]` + "\n", nil
		}
		return "", nil
	}
	res := h.job(proto.JobBackupList, proto.BackupJob{Check: []proto.PointCheck{
		{Name: a, Run: "r1"}, {Name: b, Run: "r2"}, {Name: strings.Repeat("d", 64), Run: "r3"}, {Name: "cccccccc", Run: "r4"},
	}})
	if !res.OK || res.Backup == nil || !res.Backup.Listed {
		t.Fatalf("result = %+v", res)
	}
	if !res.Backup.Checked {
		t.Fatal("the answer does not say it answered for the points asked")
	}
	if res.Backup.Total != 2 {
		t.Fatalf("total = %d, want the 2 points listed", res.Backup.Total)
	}
	if got := strings.Join(res.Backup.Missing, ","); got != b {
		t.Fatalf("missing = %q, want only %s (--bad is not a name)", got, b)
	}
	if len(res.Backup.Renamed) != 1 || res.Backup.Renamed[strings.Repeat("d", 64)] != n {
		t.Fatalf("renamed = %v, want the r3 point found by its run", res.Backup.Renamed)
	}
	if got := strings.Join(h.f.find("snapshots")[0].o.Cmd, " "); !strings.Contains(got, "--json") || strings.Contains(got, "--tag") || strings.Contains(got, "--host") {
		t.Fatalf("snapshots args = %q, want every point, unfiltered", got)
	}
}

// #1223: a repository with more points than one message to the control
// server can hold is still listed; the answer names only what was asked
// about, so it stays far under the control server's read limit, which would
// otherwise end the helper's whole connection.
func TestListOfAHugeRepositoryFitsOneMessage(t *testing.T) {
	h := newHelperWorld(t)
	const points = 40000
	var listing strings.Builder
	listing.WriteString("[")
	check := make([]proto.PointCheck, 0, 10000)
	for i := range points {
		name := fmt.Sprintf("%064x", i+1)
		if i > 0 {
			listing.WriteString(",")
		}
		fmt.Fprintf(&listing, `{"id":%q,"tags":["service:01a232ef-c8fc-732c-9d7a-99dba139600b","run:01a232ef-c913-7e22-a7c0-%012x"]}`, name, i)
		if len(check) < cap(check) {
			check = append(check, proto.PointCheck{Name: fmt.Sprintf("%064x", points+i+1), Run: fmt.Sprintf("x-%d", i)}) // all missing
		}
	}
	listing.WriteString("]")
	if listing.Len() <= proto.HubReadLimit {
		t.Fatalf("the listing is %d bytes, want over the %d limit", listing.Len(), proto.HubReadLimit)
	}
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "snapshots" {
			return listing.String(), nil
		}
		return "", nil
	}
	res := h.job(proto.JobBackupList, proto.BackupJob{Check: check})
	if !res.OK || res.Backup == nil || len(res.Backup.Missing) != len(check) {
		t.Fatalf("result: ok %v, %d missing", res.OK, len(res.Backup.Missing))
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > proto.HubReadLimit/2 {
		t.Fatalf("the answer is %d bytes for %d points asked, over half the %d limit", len(raw), len(check), proto.HubReadLimit)
	}
}

// #1223: restic 0.19.1 with --json says nothing while it waits for a lock
// (checked against a real prune holding an exclusive lock: the listing
// waited, then exited 0 with an empty stderr). Should a version print its
// waiting line, the listing is still good; any other word still fails it.
func TestListWaitingForALockIsNoWarning(t *testing.T) {
	h := newHelperWorld(t)
	a := strings.Repeat("a", 64)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "snapshots" {
			return `[{"id":"` + a + `"}]`, nil
		}
		return "", nil
	}
	h.f.stderr = "repo already locked, waiting up to 30m0s for the lock\n"
	res := h.job(proto.JobBackupList, proto.BackupJob{Check: []proto.PointCheck{{Name: a}}})
	if !res.OK || res.Backup == nil || !res.Backup.Listed || len(res.Backup.Missing) != 0 {
		t.Fatalf("a listing that waited for a lock = %+v", res)
	}
	h.f.stderr = "repo already locked, waiting up to 30m0s for the lock\nLoad(<snapshot/bbbbbbbbbb>, 0, 0) failed: connection reset by peer\n"
	if res := h.job(proto.JobBackupList, proto.BackupJob{Check: []proto.PointCheck{{Name: a}}}); res.OK {
		t.Fatalf("a warning after the wait was ignored: %+v", res)
	}
}

func TestListFailsOnAnyWarning(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "snapshots" {
			return `[{"id":"` + strings.Repeat("a", 64) + `"}]`, nil
		}
		return "", nil
	}
	h.f.stderr = "Load(<snapshot/bbbbbbbbbb>, 0, 0) failed: connection reset by peer"
	res := h.job(proto.JobBackupList, proto.BackupJob{})
	if res.OK || (res.Backup != nil && res.Backup.Listed) {
		t.Fatalf("a listing with a warning was reported: %+v", res)
	}
	h.f.stderr = ""
	h.f.answer = func(args []string, _ []byte) (string, error) { return "not json", nil }
	if res := h.job(proto.JobBackupList, proto.BackupJob{}); res.OK {
		t.Fatalf("an unreadable listing was reported: %+v", res)
	}
}

// #1217: restic's real words, from restic 0.19.1, for names it no longer
// has. A forget by such a name exits 0 and says it on stderr; the helper
// treats it as done.
func TestForgetOfAMissingNameIsDone(t *testing.T) {
	h := newHelperWorld(t)
	h.f.stderr = `Ignoring "deadbeef": no matching ID found for prefix "deadbeef"`
	res := h.job(proto.JobBackupForget, proto.BackupJob{ForgetIDs: []string{"deadbeef"}})
	if !res.OK {
		t.Fatalf("forget of a missing name = %+v", res)
	}
}

// pgTar is a databases.tar holding each name's dump (#733).
func pgTar(t *testing.T, dumps ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	_ = tw.WriteHeader(&tar.Header{Name: "README.txt", Mode: 0o600, Size: 2})
	_, _ = tw.Write([]byte("hi"))
	for i := 0; i+1 < len(dumps); i += 2 {
		_ = tw.WriteHeader(&tar.Header{Name: dumps[i] + "/000000.part", Mode: 0o600, Size: int64(len(dumps[i+1]))})
		_, _ = tw.Write([]byte(dumps[i+1]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// #733: a part with a second database is backed up as one file holding
// both dumps, and counted across both.
func TestBackupOfAPartWithTwoDatabases(t *testing.T) {
	h := newHelperWorld(t)
	h.d.execOut = func(cmd []string) (string, bool) {
		if cmd[0] == "psql" {
			return "2\n", true
		}
		return "", false
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"},
		Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", Also: []string{"shop"}}, Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	c := h.f.find("backup")[0]
	if !strings.Contains(strings.Join(c.o.Cmd, " "), "--stdin --stdin-filename databases.tar") {
		t.Fatalf("args = %v", c.o.Cmd)
	}
	got := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(c.stdin))
	for {
		hd, err := tr.Next()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(tr)
		got[hd.Name] = string(b)
	}
	if got["app/000000.part"] != "PGDMP-the-whole-dump" || got["shop/000000.part"] != "PGDMP-the-whole-dump" || got["README.txt"] == "" {
		t.Fatalf("file = %v", got)
	}
	if h.d.findExec("-d shop --format=custom") == nil {
		t.Fatalf("shop was not dumped: %v", h.d.execs)
	}
	if res.Backup.Saved == nil || res.Backup.Saved.Tables != 4 {
		t.Fatalf("Saved = %+v; want the tables of both databases", res.Backup.Saved)
	}
	if strings.Join(res.Backup.Databases, ",") != "app,shop" {
		t.Fatalf("databases = %v", res.Backup.Databases)
	}
}

// #733: restoring a part with two databases loads each into its own, and
// makes the one added since the backup; an older backup of one dump still
// restores, with the other databases made empty.
func TestRestoreOfAPartWithTwoDatabases(t *testing.T) {
	for _, bundle := range []bool{true, false} {
		h := restoreWorld(t, 100<<30, 1<<30)
		file := pgTar(t, "app", "PGDMP-app", "shop", "PGDMP-shop")
		h.f.answer = func(args []string, _ []byte) (string, error) {
			switch args[0] {
			case "stats":
				return `{"total_size":1024}`, nil
			case "ls":
				if bundle {
					return `{"struct_type":"node","name":"databases.tar","type":"file","path":"/databases.tar"}` + "\n", nil
				}
				return `{"struct_type":"node","name":"database.dump","type":"file","path":"/database.dump"}` + "\n", nil
			case "dump":
				if args[len(args)-1] == "databases.tar" {
					return string(file), nil
				}
				return "PGDMP-restored", nil
			}
			return "", nil
		}
		h.d.execOut = func(cmd []string) (string, bool) {
			if cmd[0] == "psql" && strings.Contains(strings.Join(cmd, " "), "query_to_xml") {
				return "items|2\n", true
			}
			return "", cmd[0] == "psql"
		}
		res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
			Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", Also: []string{"shop", "later"}}}})
		if !res.OK {
			t.Fatalf("bundle %v: restore failed: %s", bundle, res.Message)
		}
		for _, want := range []string{`create database "later"`, `create database "shop"`} {
			if h.d.findExec(want) == nil {
				t.Fatalf("bundle %v: %s did not run: %v", bundle, want, h.d.execs)
			}
		}
		load := h.d.findExec("-d shop --clean")
		if bundle != (load != nil) {
			t.Fatalf("bundle %v: shop loaded = %v", bundle, load)
		}
		if bundle {
			if dump := strings.Join(h.f.find("dump")[0].o.Cmd, " "); !strings.HasSuffix(dump, "abcd1234 databases.tar") {
				t.Fatalf("dump = %q", dump)
			}
			names := map[string]bool{}
			for _, c := range res.Backup.Tables {
				names[c.Name] = true
			}
			// With no live part (a restore test), later is made empty and
			// not counted: the backup's own tables are what is checked.
			if !names["items"] || !names["shop/items"] || names["later/items"] || len(res.Backup.Kept) != 0 {
				t.Fatalf("tables = %+v, kept = %v", res.Backup.Tables, res.Backup.Kept)
			}
		} else if h.d.findExec("-d app --clean") == nil {
			t.Fatalf("the one dump was not loaded: %v", h.d.execs)
		}
	}
}

// #733 review: a restore point from before a database was added (one
// database.dump) gives that database its live data from the live part,
// and says so; with the live part stopped it restores nothing and says to
// start it first.
func TestRestoreOfAnOldDumpKeepsTheLiveDatabase(t *testing.T) {
	for _, running := range []bool{true, false} {
		h := restoreWorld(t, 100<<30, 1<<30)
		state := "running"
		if !running {
			state = "exited"
		}
		h.d.containers["ss-live-1"] = &proto.ContainerState{Name: "ss-live-1", ServiceID: "live1", State: state}
		h.f.answer = func(args []string, _ []byte) (string, error) {
			switch args[0] {
			case "stats":
				return `{"total_size":1024}`, nil
			case "ls":
				return `{"struct_type":"node","name":"database.dump","type":"file","path":"/database.dump"}` + "\n", nil
			case "dump":
				return "PGDMP-restored", nil
			}
			return "", nil
		}
		h.d.execOut = func(cmd []string) (string, bool) {
			if cmd[0] == "psql" && strings.Contains(strings.Join(cmd, " "), "query_to_xml") {
				return "items|2\n", true
			}
			return "", cmd[0] == "psql"
		}
		res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
			Database: &proto.DBRef{ServiceID: "live1", Engine: "postgres", Also: []string{"shop"}},
			Into:     &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", Also: []string{"shop"}}}})
		if !running {
			if res.OK || !strings.Contains(res.Message, "start it first") || res.Backup == nil || !slices.Equal(res.Backup.Stopped, []string{"shop"}) {
				t.Fatalf("with the live part stopped = %+v", res)
			}
			if h.d.findExec("-d app --clean") != nil && h.d.findExec("-d shop") != nil {
				t.Fatalf("shop was touched though its live data could not be read: %v", h.d.execs)
			}
			continue
		}
		if !res.OK {
			t.Fatalf("restore failed: %s", res.Message)
		}
		if h.d.findExec("pg_dump -U app -d shop --format=custom") == nil || h.d.findExec("-d shop --clean --if-exists --exit-on-error --single-transaction") == nil {
			t.Fatalf("shop's live data was not carried: %v", h.d.execs)
		}
		if len(res.Backup.Kept) != 1 || res.Backup.Kept[0] != "shop" {
			t.Fatalf("kept = %v", res.Backup.Kept)
		}
		names := map[string]bool{}
		for _, c := range res.Backup.Tables {
			names[c.Name] = true
		}
		if !names["items"] || !names["shop/items"] {
			t.Fatalf("tables = %+v", res.Backup.Tables)
		}
	}
}

// #2228: a lock left by a killed backup. Retention does not wait half an hour
// behind it with the server's one slot: it waits a minute, clears what is dead
// and tries once more. One a live restic holds stays, and is said.
func TestRetentionClearsALockLeftBehind(t *testing.T) {
	for _, live := range []bool{false, true} {
		h := newHelperWorld(t)
		locked := true
		h.f.answer = func(args []string, _ []byte) (string, error) {
			switch args[0] {
			case "backup":
				return `{"message_type":"summary","snapshot_id":"` + strings.Repeat("c", 64) + `","data_added":1}` + "\n", nil
			case "unlock":
				locked = live
			case "forget":
				if locked {
					return "half an answer", &docker.ExitError{Code: 11, Stderr: "unable to create lock in backend: repository is already locked by PID 1 on x"}
				}
				return "[]", nil
			}
			return "", nil
		}
		res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"settings"}, Settings: []byte("{}"), Tags: []string{"service:svc1"}, Keep: &proto.Retention{Daily: 7}})
		var did []string
		for _, w := range []string{"forget", "unlock"} {
			for _, c := range h.f.find(w) {
				did = append(did, strings.Join(c.o.Cmd[:min(3, len(c.o.Cmd))], " "))
			}
		}
		if got := strings.Join(did, "; "); got != "forget --retry-lock 1m; forget --retry-lock 1m; unlock" {
			t.Errorf("live %v: ran %s", live, got)
		}
		if !res.OK || strings.Contains(res.Detail, "Retention did not run") != live {
			t.Errorf("live %v: %+v", live, res)
		}
	}
}

// The weekly prune clears what is dead too, then waits its turn.
func TestPruneWaitsItsTurnOnlyBehindALiveLock(t *testing.T) {
	h := newHelperWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if args[0] == "prune" && args[2] == "1m" {
			return "", &docker.ExitError{Code: 11, Stderr: "repository is already locked"}
		}
		return "", nil
	}
	if res := h.job(proto.JobBackupForget, proto.BackupJob{Prune: true}); !res.OK {
		t.Fatalf("prune: %+v", res)
	}
	if p := h.f.find("prune"); len(p) != 2 || p[1].o.Cmd[2] != "30m" || len(h.f.find("unlock")) != 1 {
		t.Fatalf("prunes %d, unlocks %d", len(p), len(h.f.find("unlock")))
	}
}
