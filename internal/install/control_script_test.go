// Tests for the control-server installer script: the steps it must take and
// the plain messages it must print. shellcheck runs on it in CI.
package install_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

func TestControlScript_PrintsSetupLinkAndSupportedOSCheck(t *testing.T) {
	s := install.ControlScript
	for _, want := range []string{
		"#!/bin/sh",
		"set -eu",
		"Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12.",
		// PostgreSQL 18 from the official repository, own role and database.
		"apt.postgresql.org",
		"postgresql-18",
		"create role stackstead",
		"create database stackstead",
		// Address from the public IP when no domain is given.
		"https://api.ipify.org",
		".sslip.io",
		"/etc/stackstead/brain.env",
		"chmod 600",
		"STACKSTEAD_PUBLIC_IP=",
		"BIN=/usr/local/bin/stackstead-brain",
		`run_brain "$BIN" migrate`,
		"stackstead-brain.service",
		"CAP_NET_BIND_SERVICE",
		`LINK=$(run_brain "$BIN" setup-link)`,
		"Your control server is ready.",
		"Open this link to create your account (it works once):",
		"Later you can switch to your own domain in Settings, Control server.",
		"port 80 seems blocked",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("install-control.sh is missing %q", want)
		}
	}
	for _, bad := range []string{"curl -k", "--insecure", "--no-verify", "InsecureSkipVerify"} {
		if strings.Contains(s, bad) {
			t.Errorf("install-control.sh contains %q", bad)
		}
	}
}

func TestControlScript_Served(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("pem"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/install-control.sh", nil))
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != 200 || string(body) != install.ControlScript {
		t.Fatalf("install-control.sh = %d (%d bytes)", rec.Code, len(body))
	}
}

// Upgrades replace the binaries of an existing install, check every file
// against SHA256SUMS, update the database before switching, and go back to
// the previous version if the new one does not answer.
func TestControlScript_Upgrade(t *testing.T) {
	s := install.ControlScript
	for _, want := range []string{
		"--upgrade) UPGRADE=1",
		"Run the installer without --upgrade.",
		"To update it, run the installer with --upgrade.",
		"SHA256SUMS",
		"does not match the release's SHA256SUMS",
		`run_brain "$BIN.new" migrate`,
		`cp -p "$BIN" "$BIN.previous"`,
		"systemctl restart stackstead-brain",
		`mv "$BIN.previous" "$BIN"`,
		"was undone and $OLD is running again",
		"Upgraded the control server from $OLD to $NEW. Your data and settings are unchanged.",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("install-control.sh is missing %q", want)
		}
	}
	// Root never writes or chowns inside the service-owned downloads folder
	// through a path that could be a planted link.
	for _, bad := range []string{`chown stackstead:stackstead "$DATA_DIR"/downloads/agent-linux-*`, "chown -R stackstead:stackstead \"$DATA_DIR/downloads\"", `"$DATA_DIR/downloads/agent-linux-$a.new"`} {
		if strings.Contains(s, bad) {
			t.Errorf("install-control.sh still contains %q", bad)
		}
	}
	if !strings.Contains(s, `put_download "$STAGE/agent-linux-$a.new" "agent-linux-$a"`) ||
		!strings.Contains(s, "runuser -u stackstead -- sh -c") || !strings.Contains(s, "runuser -u stackstead -- cat") {
		t.Error("helper files must be written and read by the service account, from a root-only staging folder")
	}
	if strings.Contains(s, `install -o stackstead -g stackstead -m 0755 "$STAGE`) {
		t.Error("root must not write into the service-owned downloads folder")
	}
	// The database is updated before the switch, and the old binary is kept
	// until the new one answers.
	if strings.Index(s, `run_brain "$BIN.new" migrate`) > strings.Index(s, `mv "$BIN.new" "$BIN"`) {
		t.Error("the upgrade must update the database before switching binaries")
	}
	// The log names the version being replaced and the one it becomes; the
	// new version is only known after the download, so the line comes after it.
	if !strings.Contains(s, `echo "Upgrading the control server from $OLD to $NEW..."`) {
		t.Error("the upgrade log must say from which version to which")
	}
	if strings.Contains(s, "now $OLD") {
		t.Error(`the upgrade log must not say "now" for the version being replaced`)
	}
	// A new binary that will not run is said so and removed, not left behind
	// by a silent exit (#957).
	if !strings.Contains(s, `NEW=$("$BIN.new" version) || {`) || !strings.Contains(s, "did not run, so it cannot be installed") {
		t.Error("a new binary that fails its version check must be reported")
	}
	if i := strings.Index(s, `NEW=$("$BIN.new" version) || {`); i < 0 || !strings.Contains(s[i:i+120], `rm -f "$BIN.new"`) {
		t.Error("a new binary that fails its version check must be removed")
	}
	if strings.Index(s, `NEW=$("$BIN.new" version)`) > strings.Index(s, `echo "Upgrading the control server from`) {
		t.Error("the upgrade log line must come after the new version is read")
	}
}

func TestControlScript_EnableAppsRequiresJoinedHelper(t *testing.T) {
	s := install.ControlScript
	for _, want := range []string{
		"--enable-apps",
		"/var/lib/stackstead-agent/state.json",
		"Add this server in Servers, Add server first, then run this again",
		"systemctl is-active --quiet stackstead-agent",
		"STACKSTEAD_LOCAL_SERVER_ID=",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("script is missing %q", want)
		}
	}
}

// The switch to the shared proxy undoes itself if the dashboard does not
// answer over HTTPS through the proxy in time.
func TestControlScript_EnableAppsRollsBack(t *testing.T) {
	s := install.ControlScript
	order := []string{
		`cp -p "$ENV_FILE" "$ENV_FILE.before-apps"`,
		"STACKSTEAD_TLS=proxy",
		"systemctl restart stackstead-brain",
		"wait_https",
		`mv "$ENV_FILE.before-apps" "$ENV_FILE"`,
		"docker stop stackstead-proxy",
		"Could not switch the dashboard behind the shared proxy. The dashboard is back as it was. See: journalctl -u stackstead-brain -n 50",
	}
	at := 0
	for _, want := range order {
		i := strings.Index(s[at:], want)
		if i < 0 {
			t.Fatalf("%q missing or out of order", want)
		}
		at += i
	}
}

func TestControlScript_CaddyImageMatchesHelper(t *testing.T) {
	if !strings.Contains(install.ControlScript, "CADDY_IMAGE="+agent.CaddyImage+"\n") {
		t.Fatalf("install-control.sh pulls another Caddy than the helper runs (%s)", agent.CaddyImage)
	}
}

// The control server hands out the command-line tool, so the installer puts
// every CLI build in place, on install and on upgrade, as the service account.
func TestControlScript_InstallsCLIBuilds(t *testing.T) {
	s := install.ControlScript
	for _, f := range []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64", "windows-amd64.exe", "windows-arm64.exe"} {
		if !strings.Contains(s, f) {
			t.Errorf("install-control.sh does not install the CLI for %s", f)
		}
	}
	if !strings.Contains(s, `put_download "$stage/cli-$f" "cli-$f"`) {
		t.Error("CLI files must be put in place by the service account")
	}
	if strings.Count(s, "\n\tput_cli\n")+strings.Count(s, "\nput_cli\n") < 2 {
		t.Error("put_cli must run on install and on upgrade")
	}
}

// The control server updates itself (design 2026-11-20): the installer sets
// up the request folders and the root one-shot on a new install and on
// every upgrade, the path unit watches the file Start writes, and an
// upgrade takes the lock first, so only one update runs at a time.
func TestControlScriptSetsUpUpdates(t *testing.T) {
	s := install.ControlScript
	for _, want := range []string{
		"PathExists=" + filepath.ToSlash(filepath.Join(update.DefaultRequestDir, "request.json")),
		"ExecStart=/usr/local/bin/stackstead-brain update-apply",
		"install -d -o root -g root -m 0700 " + update.DefaultRootDir,
		`flock -n 9 || fail "An update is already running."`,
		`exec 9>>/run/stackstead-update.lock`,
		"install -d -o root -g root -m 0755 " + filepath.ToSlash(filepath.Dir(update.DefaultResultPath)),
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the installer lacks %q", want)
		}
	}
	if n := strings.Count(s, "\n\tupdate_units\n") + strings.Count(s, "\nupdate_units\n"); n != 2 {
		t.Errorf("update_units is called %d times, want 2 (install and upgrade)", n)
	}
	upgrade := s[strings.Index(s, `if [ -n "$UPGRADE" ]; then`):]
	if strings.Index(upgrade, "flock -n 9") > strings.Index(upgrade, "load_sums") {
		t.Error("the upgrade does work before taking the lock")
	}
}

// Root never changes the owner of a path the service account controls: the
// update folders are made as the account itself, so a link it planted
// cannot be followed by root (final review Critical 2).
func TestControlScriptMakesUpdateFoldersAsTheAccount(t *testing.T) {
	s := install.ControlScript
	if strings.Contains(s, `install -d -o stackstead -g stackstead -m 0750 "$DATA_DIR/updates"`) {
		t.Error("root still makes (and chowns) the update folders")
	}
	if !strings.Contains(s, `runuser -u stackstead -- mkdir -p -m 0750 "$DATA_DIR/updates" "$DATA_DIR/update-requests"`) {
		t.Error("the update folders are not made as the service account")
	}
}

// #782: a rebuild from Stackstead's own backup checks the kit and the keys
// before anything is installed, restores after the database and the
// settings file exist and before migrate (the restored data may be older),
// hands the data folder to the service account, and prints no setup link.
// The secret key is never shown or passed on a command line.
func TestControlScript_RestoreFromKit(t *testing.T) {
	s := install.ControlScript
	at := func(want string) int {
		t.Helper()
		i := strings.Index(s, want)
		if i < 0 {
			t.Fatalf("install-control.sh is missing %q", want)
		}
		return i
	}
	check := at(`grep -q "Stackstead platform recovery kit" "$KIT"`)
	pg := at("apt-get install -y -qq postgresql-18")
	env := at(`chmod 600 "$ENV_FILE"`)
	restore := at(`run_brain "$BIN" restore-platform --kit "$RESTORE_FROM"`)
	chown := at(`chown -R stackstead:stackstead "$DATA_DIR"`)
	migrate := strings.Index(s[restore:], `run_brain "$BIN" migrate`)
	link := at(`LINK=$(run_brain "$BIN" setup-link)`)
	rebuilt := at("Your control server is rebuilt")
	if check >= pg || pg >= env || env >= restore || restore >= chown || migrate <= 0 || rebuilt >= link {
		t.Fatalf("order: check %d, postgres %d, env %d, restore %d, chown %d, migrate +%d, rebuilt %d, link %d", check, pg, env, restore, chown, migrate, rebuilt, link)
	}
	for _, want := range []string{
		"--restore-from) RESTORE_FROM=",
		"they can't be used with --upgrade or --enable-apps",
		"stty -echo",
		"export STACKSTEAD_RESTORE_ACCESS_KEY_ID STACKSTEAD_RESTORE_SECRET_KEY",
		"join each again (Servers, Add a server)",
		"trap 'stty echo </dev/tty 2>/dev/null || true' EXIT INT TERM",
		"sudo -u postgres dropuser stackstead",
		"Its region, if the storage needs one",
	} {
		at(want)
	}
	if strings.Contains(s, "--secret") || strings.Contains(s, `restore-platform --kit "$RESTORE_FROM" --`) {
		t.Fatal("the storage's secret is passed on a command line")
	}
}

// run runs the control installer script with args and returns its output and
// whether it failed. Bad options stop it before it touches the machine.
func runControlScript(t *testing.T, args ...string) (string, bool) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "install-control.sh")
	if err := os.WriteFile(path, []byte(install.ControlScript), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", append([]string{path}, args...)...).CombinedOutput()
	return string(out), err != nil
}

// --domain and --email are checked before anything is installed: a value with
// a space or a quote would break the settings file (#49).
func TestControlScript_RefusesBadDomainAndEmail(t *testing.T) {
	for _, c := range []struct {
		args []string
		say  string
	}{
		{[]string{"--domain", "my panel.example.com"}, "--domain"},
		{[]string{"--domain", "a'b.example.com"}, "--domain"},
		{[]string{"--domain", "-x.example.com"}, "--domain"},
		{[]string{"--email", "you example.com"}, "--email"},
		{[]string{"--email", "you@@example.com"}, "--email"},
		{[]string{"--email", "you@example.com\nSTACKSTEAD_TLS=off"}, "--email"},
		{[]string{"--email", "noatsign"}, "--email"},
	} {
		out, failed := runControlScript(t, c.args...)
		if !failed || !strings.Contains(out, c.say) || !strings.Contains(out, "is not") {
			t.Errorf("%q: failed=%v output=%q, want a refusal naming %s", c.args, failed, out, c.say)
		}
	}
	// Good values get past the check, and stop later at the root check. As root
	// they would go on and install Stackstead on this machine (#2301).
	if os.Geteuid() == 0 {
		t.Skip("run as root, the script would install for real")
	}
	for _, args := range [][]string{{"--domain", "panel.example.com", "--email", "you+ops@example.com"}} {
		if out, _ := runControlScript(t, args...); strings.Contains(out, "is not a domain") || strings.Contains(out, "is not an email") {
			t.Errorf("%q refused: %s", args, out)
		}
	}
}

// A re-run after a part-done install makes the role and database only if they
// are missing, and does not stop at "create role" (#49).
func TestControlScript_DatabaseSetupCanRunAgain(t *testing.T) {
	s := install.ControlScript
	for _, want := range []string{
		"where not exists (select from pg_roles where rolname = 'stackstead')",
		"alter role stackstead login password",
		"where not exists (select from pg_database where datname = 'stackstead')",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("install-control.sh is missing %q", want)
		}
	}
	if strings.Contains(s, "create role stackstead login password") {
		t.Error("the role is still created without a check that it exists")
	}
}

// A rehearsal of a rebuild (#1307) marks the machine before anything else,
// installs the backup's version, never makes a service or starts the control
// server, keeps its report outside the data folder and removes the copy.
func TestControlScript_RehearseFromKit(t *testing.T) {
	s := install.ControlScript
	start := strings.Index(s, "\nrehearse() {")
	if start < 0 {
		t.Fatal("install-control.sh has no rehearse function")
	}
	end := strings.Index(s[start+1:], "\n}\n")
	body := s[start : start+1+end]
	at := func(want string) int {
		t.Helper()
		i := strings.Index(body, want)
		if i < 0 {
			t.Fatalf("rehearse() is missing %q", want)
		}
		return i
	}
	refuse := at(`if [ -f "$UNIT" ] || [ -f "$ENV_FILE" ]; then`)
	marker := at(`>"$MARKER"`)
	pg := at("install_postgres")
	version := at(`rehearse version --kit "$REHEARSE_FROM"`)
	fetchAgain := at(`VERSION=$WANT`)
	run := at(`rehearse start --kit "$REHEARSE_FROM" --report "$REPORT"`)
	remove := strings.LastIndex(body, "end_rehearsal")
	if refuse >= marker || marker >= pg || pg >= version || version >= fetchAgain || fetchAgain >= run || run >= remove {
		t.Fatalf("order: refuse %d, marker %d, postgres %d, version %d, fetch %d, run %d, remove %d", refuse, marker, pg, version, fetchAgain, run, remove)
	}
	for _, never := range []string{"systemctl", `"$UNIT"` + " <<", `"$BIN" serve`, "update_units", "put_download", "setup-link", "migrate"} {
		if strings.Contains(body, never) {
			t.Errorf("rehearse() runs %q", never)
		}
	}
	at("STACKSTEAD_PUBLIC_URL=https://rehearsal.invalid")
	if !strings.Contains(s, "REHEARSAL_DIR=/var/lib/stackstead-rehearsal") {
		t.Fatal("the report is not kept outside the data folder")
	}
	// Removing a rehearsal never removes a control server.
	rs := strings.Index(s, "remove_rehearsal() {")
	re := strings.Index(s[rs:], "\n}\n")
	removal := s[rs : rs+re]
	guard := strings.Index(removal, `[ -f "$MARKER" ] || fail`)
	unit := strings.Index(removal, `[ ! -f "$UNIT" ] || fail`)
	rm := strings.Index(removal, `rm -rf "$DATA_DIR"`)
	if guard < 0 || unit < 0 || rm < 0 || guard >= rm || unit >= rm {
		t.Fatalf("remove_rehearsal checks the marker %d and the unit %d before removing %d", guard, unit, rm)
	}
}

// The rehearsal's options are checked before anything else happens.
func TestControlScript_RehearsalOptionsRefused(t *testing.T) {
	kit := filepath.Join(t.TempDir(), "kit.txt")
	if err := os.WriteFile(kit, []byte("Stackstead platform recovery kit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		say  string
	}{
		{[]string{"--rehearse-from", kit, "--restore-from", kit}, "not both"},
		{[]string{"--rehearse-from", kit, "--upgrade"}, "can't be used with --upgrade"},
		{[]string{"--remove-rehearsal", "--upgrade"}, "run it on its own"},
		{[]string{"--rehearse-from", filepath.Join(t.TempDir(), "missing.txt")}, "Could not read the recovery kit"},
	} {
		out, failed := runControlScript(t, c.args...)
		if !failed || !strings.Contains(out, c.say) {
			t.Errorf("%q: failed=%v output=%q, want %q", c.args, failed, out, c.say)
		}
	}
}

// funcBody is a shell function's text in the installer, from its name to its
// closing brace.
func funcBody(t *testing.T, name string) string {
	t.Helper()
	s := install.ControlScript
	i := strings.Index(s, "\n"+name+"() {")
	if i < 0 {
		t.Fatalf("install-control.sh has no %s function", name)
	}
	j := strings.Index(s[i+1:], "\n}\n")
	return s[i+1 : i+1+j+2]
}

// However a rehearsal ends (done, failed, Ctrl-C, the terminal closed), it
// removes what it set up and shreds the kit (#1316). This runs the
// installer's own functions with a rehearsal stopped by a signal.
func TestControlScript_InterruptedRehearsalRemovesItself(t *testing.T) {
	if _, err := exec.LookPath("shred"); err != nil {
		t.Skip("no shred here")
	}
	for _, c := range []struct {
		name, before string
		signal       string
	}{
		{"Ctrl-C", "", "INT"},
		{"stopped", "", "TERM"},
		// A dropped connection: every write to the terminal fails, and the
		// removal must still happen.
		{"connection dropped", "exec >/dev/full 2>&1\n", "HUP"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			data, env, bin, kit := filepath.Join(dir, "data"), filepath.Join(dir, "etc", "brain.env"), filepath.Join(dir, "brain"), filepath.Join(dir, "kit.txt")
			for _, f := range []string{filepath.Join(data, "rehearsal.json"), filepath.Join(data, "master.key"), env, bin, kit} {
				if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			out, err := exec.Command("sh", "-c", rehearsalScript(t, dir, data, env, bin, kit)+c.before+"kill -"+c.signal+" $$\nsleep 5\necho not-stopped\n").CombinedOutput()
			if err == nil || strings.Contains(string(out), "not-stopped") {
				t.Fatalf("the rehearsal went on after the signal: %v\n%s", err, out)
			}
			for _, f := range []string{data, env, bin, kit} {
				if _, err := os.Stat(f); !os.IsNotExist(err) {
					t.Errorf("%s is still there after an interrupted rehearsal:\n%s", f, out)
				}
			}
			if c.before == "" && !strings.Contains(string(out), "Delete this spare machine") {
				t.Errorf("no word to delete the spare machine:\n%s", out)
			}
		})
	}
}

// A kit reached through a link, or on another machine's disk, is the
// operator's own copy: it is never shredded, only named.
func TestControlScript_RehearsalNeverShredsALinkedKit(t *testing.T) {
	if _, err := exec.LookPath("shred"); err != nil {
		t.Skip("no shred here")
	}
	dir := t.TempDir()
	data, env, bin := filepath.Join(dir, "data"), filepath.Join(dir, "etc", "brain.env"), filepath.Join(dir, "brain")
	own := filepath.Join(dir, "safe", "kit.txt")
	for _, f := range []string{filepath.Join(data, "rehearsal.json"), own} {
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("kit"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link, hard := filepath.Join(dir, "kit-link.txt"), filepath.Join(dir, "kit-hard.txt")
	if err := os.Symlink(own, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(own, hard); err != nil {
		t.Fatal(err)
	}
	for _, kit := range []string{link, hard} {
		out, _ := exec.Command("sh", "-c", rehearsalScript(t, dir, data, env, bin, kit)+"end_rehearsal\n").CombinedOutput()
		if b, err := os.ReadFile(own); err != nil || string(b) != "kit" {
			t.Fatalf("the operator's kit was destroyed through %s: %v\n%s", kit, err, out)
		}
		if !strings.Contains(string(out), "was not shredded") {
			t.Fatalf("no word that the kit was left:\n%s", out)
		}
		if err := os.MkdirAll(data, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, "rehearsal.json"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// rehearsalScript is the installer's removal functions and the traps
// rehearse() sets, with a rehearsal's paths under dir and no PostgreSQL.
func rehearsalScript(t *testing.T, dir, data, env, bin, kit string) string {
	t.Helper()
	return "set -eu\n" +
		"fail() { printf '%s\\n' \"$*\" >&2; exit 1; }\n" +
		"DATA_DIR=" + data + "\nMARKER=$DATA_DIR/rehearsal.json\nENV_FILE=" + env + "\nENV_DIR=" + filepath.Dir(env) +
		"\nBIN=" + bin + "\nUNIT=" + filepath.Join(dir, "no.service") + "\nREHEARSE_FROM=" + kit + "\nPATH=/usr/bin:/bin\n" +
		"runuser() { :; }\n" + // never this machine's own PostgreSQL
		funcBody(t, "remove_rehearsal") + "\n" + funcBody(t, "say") + "\n" + funcBody(t, "shred_kit") + "\n" +
		funcBody(t, "end_rehearsal") + "\n" + rehearsalTraps(t) + "\n"
}

// rehearsalTraps is the trap lines rehearse() sets.
func rehearsalTraps(t *testing.T) string {
	t.Helper()
	var lines []string
	for line := range strings.SplitSeq(funcBody(t, "rehearse"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "trap ") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	if len(lines) == 0 {
		t.Fatal("rehearse() sets no trap")
	}
	return strings.Join(lines, "\n")
}

// The traps are set as soon as the marker is written, before anything is
// installed; the marker refusal comes before --upgrade and --enable-apps.
func TestControlScript_RehearsalGuardsComeFirst(t *testing.T) {
	body := funcBody(t, "rehearse")
	marker, trap, pg := strings.Index(body, `>"$MARKER"`), strings.Index(body, "trap end_rehearsal EXIT"), strings.Index(body, "install_postgres")
	if marker < 0 || trap < marker || pg < trap {
		t.Fatalf("marker %d, trap %d, postgres %d", marker, trap, pg)
	}
	s := install.ControlScript
	refuse := strings.Index(s, `fail "This machine holds a rehearsal of a rebuild ($MARKER)`)
	apps := strings.Index(s, `if [ -n "$ENABLE_APPS" ] && [ -z "$UPGRADE" ]; then`)
	upgrade := strings.Index(s, `if [ -n "$UPGRADE" ]; then`)
	if refuse < 0 || refuse > apps || refuse > upgrade {
		t.Fatalf("marker refusal %d, --enable-apps %d, --upgrade %d", refuse, apps, upgrade)
	}
	end := funcBody(t, "end_rehearsal")
	if !strings.Contains(end, "shred_kit") || !strings.Contains(end, "trap - EXIT INT TERM HUP") || !strings.Contains(funcBody(t, "shred_kit"), `shred -u -- "$k"`) {
		t.Fatalf("end_rehearsal = %s", end)
	}
}

// Ubuntu 26.04's os-release sets VERSION="26.04 (Resolute Raccoon)": the
// installer reads it to check the system, and must keep the release asked
// for with --version, or it downloads from that text (seen installing a new
// control server, 2026-12-09). Run the real lines with such a file.
func TestControlScript_KeepsVersionAcrossOSRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script runs on Linux")
	}
	script := install.ControlScript
	start := strings.Index(script, "WANT_VERSION=$VERSION")
	end := strings.Index(script, "VERSION=$WANT_VERSION")
	if start < 0 || end < start || !strings.Contains(script[start:end], ". /etc/os-release") {
		t.Fatal("the installer does not keep --version across reading /etc/os-release")
	}
	osRelease := filepath.Join(t.TempDir(), "os-release")
	if err := os.WriteFile(osRelease, []byte("ID=ubuntu\nVERSION_ID=\"26.04\"\nVERSION=\"26.04 (Resolute Raccoon)\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	part := strings.ReplaceAll(script[start:end+len("VERSION=$WANT_VERSION")], "/etc/os-release", osRelease)
	out, err := exec.Command("sh", "-c", "VERSION=v1.11.4\n"+part+"\nprintf %s \"$VERSION\"").CombinedOutput()
	if err != nil || string(out) != "v1.11.4" {
		t.Fatalf("VERSION after reading os-release = %q (%v), want v1.11.4", out, err)
	}
}

// #1655: a long quiet step says it is still going, keeps the command's own
// result, and leaves nothing running behind it; a quick one says nothing.
// The seconds it says are read off the clock, so on a busy machine the first
// words may say 2 or more (#2477).
func TestSlowStepSaysItIsStillGoing(t *testing.T) {
	going := regexp.MustCompile(`(?m)Updates: still working, 0 min [1-9][0-9]* s`)
	for _, file := range []string{"install-control.sh", "install.sh"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, rest, ok := strings.Cut(string(b), "\nslow() {")
		body, _, end := strings.Cut(rest, "\n}\n")
		if !ok || !end {
			t.Fatalf("%s has no slow()", file)
		}
		run := func(cmd string) (string, error) {
			out, err := exec.Command("sh", "-c", "set -eu\nSLOW_EVERY=1\nslow() {"+body+"\n}\n"+cmd).CombinedOutput()
			return string(out), err
		}
		if out, err := run(`slow "Updates" sh -c 'echo hidden; sleep 2.5'; echo after`); err != nil ||
			!going.MatchString(out) || strings.Contains(out, "hidden") || !strings.HasSuffix(out, "after\n") {
			t.Errorf("%s: a long step: %v\n%s", file, err, out)
		}
		if out, err := run(`slow "Updates" true; echo after`); err != nil || out != "after\n" {
			t.Errorf("%s: a quick step: %v %q", file, err, out)
		}
		if out, err := run(`if ! slow "Updates" sh -c 'exit 7'; then echo said; fi; slow "Updates" sh -c 'exit 7'; echo not-here`); err == nil || out != "said\n" {
			t.Errorf("%s: a failing step: %v %q", file, err, out)
		}
	}
}
