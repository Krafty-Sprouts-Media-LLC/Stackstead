// Tests for the install routes: the rendered script, the CA certificate and
// the helper downloads.
package install_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
)

type fakeCA []byte

func (f fakeCA) CertPEM() []byte { return f }

func get(t *testing.T, h http.Handler, path string) (int, string, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body), rec.Header()
}

func TestInstallScript_RefusesUnsupportedOSMessage(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	code, body, _ := get(t, h, "/install.sh")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	for _, want := range []string{
		"#!/bin/sh",
		"set -eu",
		"Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12.",
		"STACKSTEAD_URL='https://control.example.com'",
		"--ca-file",
		"systemctl enable --now stackstead-agent",
		"Connected. This server now appears in your dashboard.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("script is missing %q", want)
		}
	}
	for _, bad := range []string{"--no-verify", "curl -k", "{{"} {
		if strings.Contains(body, bad) {
			t.Errorf("script contains %q", bad)
		}
	}
}

// A control server on its private certificate fails the normal check, so the
// helper installer fetches ca.pem first, trusts it only when its fingerprint
// matches the join command, and downloads everything else against it (#48).
// The one download made without the check is that file, and nothing else.
func TestInstallScript_FetchesTheCertificateFirstAndPinsIt(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	_, body, _ := get(t, h, "/install.sh")
	if n := strings.Count(body, "--insecure"); n != 1 {
		t.Fatalf("script has %d uses of --insecure, want exactly 1 (the certificate itself)", n)
	}
	if !strings.Contains(body, `curl -fsSL --insecure "$STACKSTEAD_URL/ca.pem"`) {
		t.Error("the one unchecked download is not ca.pem")
	}
	order := []string{
		`"$STACKSTEAD_URL/ca.pem"`,
		"if ca_matches; then",
		`curl -fsSL --cacert "$CA_FILE"`,
		`fetch "$STACKSTEAD_URL/downloads/agent/linux/$ARCH"`,
		`"$BIN" join`,
	}
	last := -1
	for _, want := range order {
		i := strings.Index(body, want)
		if i < 0 {
			t.Fatalf("script is missing %q", want)
		}
		if i < last {
			t.Errorf("%q comes before the step it depends on", want)
		}
		last = i
	}
	if strings.Contains(body, `curl -fsSL "$STACKSTEAD_URL/downloads/agent/linux/$ARCH"`) {
		t.Error("the helper is still downloaded with a plain curl")
	}
	if !strings.Contains(body, "sha256sum") || !strings.Contains(body, "--ca-sha256") {
		t.Error("the certificate is not checked against --ca-sha256 in the script")
	}
}

// Docker runs the apps, so the helper installer adds Docker Engine from
// Docker's own signed repository when it is missing.
func TestInstallScript_InstallsDockerFromDockerRepo(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	_, body, _ := get(t, h, "/install.sh")
	for _, want := range []string{
		"command -v docker",
		"https://download.docker.com/linux/$ID/gpg",
		"/etc/apt/keyrings/docker.asc",
		"signed-by=/etc/apt/keyrings/docker.asc",
		"docker-ce docker-ce-cli containerd.io",
		"systemctl enable --now docker",
		"Installing Docker (it runs your apps)...",
		"After=network-online.target docker.service",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("script is missing %q", want)
		}
	}
	if strings.Contains(body, "later version, not by this script") {
		t.Error("script still says Docker comes later")
	}
}

// Small servers without swap stop apps when memory runs out, so both
// installers offer a swap file (issue #51), and --no-swap skips it.
func TestInstallScript_OffersSwapOnSmallServers(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	_, helper, _ := get(t, h, "/install.sh")
	for name, body := range map[string]string{"install.sh": helper, "install-control.sh": install.ControlScript} {
		for _, want := range []string{
			"--no-swap",
			"swapon --show",
			"8388608", // 8 GiB in KiB: servers this size or larger are left alone
			"4096",    // the swap file is capped at 4 GiB
			"+ 5120",  // and needs 5 GiB of free disk beyond its own size
			"/swapfile none swap sw 0 0",
			"vm.swappiness=10",
			"swap file: small servers without swap stop apps when memory runs out.",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s is missing %q", name, want)
			}
		}
	}
	// The two installers carry the same function; they must not drift apart.
	fn := func(s string) string {
		i := strings.Index(s, "add_swap() {")
		j := strings.Index(s[i:], "\n}\n")
		return s[i : i+j]
	}
	if fn(helper) != fn(install.ControlScript) {
		t.Error("add_swap differs between install.sh and install-control.sh")
	}
	// --no-swap is the installer's own option: it must not reach the helper's join command.
	if !strings.Contains(helper, `--no-swap) NO_SWAP=1 ;;`) {
		t.Error("install.sh does not take --no-swap out of the join arguments")
	}
}

// Both installers bring the system up to date and turn on nightly security
// updates (issue #418); --no-auto-updates leaves the updates as they were.
func TestInstallScripts_UpdateTheSystem(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	_, helper, _ := get(t, h, "/install.sh")
	for name, body := range map[string]string{"install.sh": helper, "install-control.sh": install.ControlScript} {
		for _, want := range []string{
			"Bringing the system up to date (security fixes included). This can take several minutes...",
			"--force-confold",
			"upgrade",
			"unattended-upgrades",
			`APT::Periodic::Unattended-Upgrade "1";`,
			"Security updates now install by themselves every night; the server is never restarted for them.",
			"/var/run/reboot-required",
			"--no-auto-updates",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s is missing %q", name, want)
			}
		}
		if strings.Count(body, "update_system") < 2 {
			t.Errorf("%s never runs update_system", name)
		}
	}
	fn := func(s string) string {
		i := strings.Index(s, "update_system() {")
		if i < 0 {
			return ""
		}
		j := strings.Index(s[i:], "\n}\n")
		return s[i : i+j]
	}
	if fn(helper) == "" || fn(helper) != fn(install.ControlScript) {
		t.Error("update_system differs between install.sh and install-control.sh")
	}
	if !strings.Contains(helper, `--no-auto-updates) NO_AUTO_UPDATES=1 ;;`) {
		t.Error("install.sh does not take --no-auto-updates out of the join arguments")
	}
}

// The public address goes into a single-quoted shell string; a quote in it
// must not end the string and run as a command.
func TestInstallScript_QuotesPublicURL(t *testing.T) {
	h := install.Handler("https://x.example/'; rm -rf / #", t.TempDir(), fakeCA("pem"))
	_, body, _ := get(t, h, "/install.sh")
	if !strings.Contains(body, `STACKSTEAD_URL='https://x.example/'\''; rm -rf / #'`) {
		t.Fatalf("public address not quoted safely:\n%s", body)
	}
}

func TestCAPEM_Served(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("-----BEGIN CERTIFICATE-----"))
	code, body, hdr := get(t, h, "/ca.pem")
	if code != http.StatusOK || body != "-----BEGIN CERTIFICATE-----" || !strings.Contains(hdr.Get("Content-Type"), "pem") {
		t.Fatalf("ca.pem = %d %q %q", code, body, hdr.Get("Content-Type"))
	}
}

func TestDownloads_UnknownArch404(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("pem"))
	for _, arch := range []string{"386", "amd64%2F..%2Fmaster.key"} {
		code, body, _ := get(t, h, "/downloads/agent/linux/"+arch)
		if code != http.StatusNotFound || !strings.Contains(body, "amd64 and arm64") {
			t.Errorf("%s: %d %q", arch, code, body)
		}
	}
}

func TestDownloads_MissingBuild404(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("pem"))
	code, body, _ := get(t, h, "/downloads/agent/linux/arm64")
	if code != http.StatusNotFound || !strings.Contains(body, "has not been built") {
		t.Fatalf("missing build = %d %q", code, body)
	}
}

func TestDownloads_ServesBuiltHelper(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "downloads", "agent-linux-amd64"), []byte("ELF"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := install.Handler("https://c.example", dir, fakeCA("pem"))
	code, body, hdr := get(t, h, "/downloads/agent/linux/amd64")
	if code != http.StatusOK || body != "ELF" || hdr.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("download = %d %q %q", code, body, hdr.Get("Content-Type"))
	}
}

// The command-line tool is served for Linux, macOS and Windows, so people
// can install it from their own control server (stackstead db connect).
func TestDownloads_ServesCLI(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"cli-darwin-arm64": "MACHO", "cli-windows-amd64.exe": "MZ"} {
		if err := os.WriteFile(filepath.Join(dir, "downloads", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := install.Handler("https://c.example", dir, fakeCA("pem"))
	if code, body, hdr := get(t, h, "/downloads/cli/darwin/arm64"); code != http.StatusOK || body != "MACHO" || !strings.Contains(hdr.Get("Content-Disposition"), `filename="stackstead"`) {
		t.Fatalf("macOS download = %d %q %q", code, body, hdr.Get("Content-Disposition"))
	}
	if code, body, hdr := get(t, h, "/downloads/cli/windows/amd64"); code != http.StatusOK || body != "MZ" || !strings.Contains(hdr.Get("Content-Disposition"), `filename="stackstead.exe"`) {
		t.Fatalf("Windows download = %d %q %q", code, body, hdr.Get("Content-Disposition"))
	}
	if code, body, _ := get(t, h, "/downloads/cli/linux/amd64"); code != http.StatusNotFound || !strings.Contains(body, "has not been built") {
		t.Fatalf("missing build = %d %q", code, body)
	}
	if code, _, _ := get(t, h, "/downloads/cli/plan9/amd64"); code != http.StatusNotFound {
		t.Fatalf("unknown system = %d", code)
	}
}

// Redis saves in the background by forking, which needs vm.overcommit_memory
// = 1: the helper installer writes it to its own sysctl file and applies it
// (#888). The control installer does the same when apps are enabled there.
func TestInstallScripts_AllowOvercommitForRedis(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	_, helper, _ := get(t, h, "/install.sh")
	for name, body := range map[string]string{"install.sh": helper, "install-control.sh": install.ControlScript} {
		for _, want := range []string{
			"/etc/sysctl.d/60-stackstead.conf",
			"vm.overcommit_memory = 1",
			"sysctl -q -w vm.overcommit_memory=1",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s is missing %q", name, want)
			}
		}
	}
	if !strings.Contains(helper, "add_swap\nallow_overcommit\nupdate_system") {
		t.Error("install.sh does not set vm.overcommit_memory during setup")
	}
}

// update_system runs for real here, in bash, against a fake apt-get and a
// temporary configuration folder: running the setup twice changes nothing the
// second time and never fails, a server that turned automatic updates off
// keeps them off, and --no-auto-updates writes nothing (issue #418).
func TestInstallScripts_UpdateSystemIsSafeToRerun(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	_, helper, _ := get(t, h, "/install.sh")
	i := strings.Index(helper, "update_system() {")
	j := strings.Index(helper[i:], "\n}\n")
	if i < 0 || j < 0 {
		t.Fatal("update_system not found in install.sh")
	}
	_, rest, ok := strings.Cut(helper, "\nslow() {")
	slow, _, end := strings.Cut(rest, "\n}\n")
	if !ok || !end {
		t.Fatal("slow not found in install.sh")
	}
	fn := "slow() {" + slow + "\n}\n" + helper[i:i+j+3]
	run := func(t *testing.T, conf, extra string) (string, error) {
		t.Helper()
		bin := t.TempDir()
		stub := "#!/bin/sh\necho \"$0 $*\" >> " + filepath.Join(bin, "calls") + "\n"
		for _, c := range []string{"apt-get", "docker"} {
			if err := os.WriteFile(filepath.Join(bin, c), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		script := "set -e\nNO_AUTO_UPDATES=" + extra + "\n" +
			strings.ReplaceAll(fn, "/etc/apt/apt.conf.d", conf) + "\nupdate_system\nupdate_system\n"
		cmd := exec.Command("bash", "-c", script)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	conf := t.TempDir()
	if out, err := run(t, conf, ""); err != nil {
		t.Fatalf("two runs: %v\n%s", err, out)
	}
	want := "APT::Periodic::Update-Package-Lists \"1\";\nAPT::Periodic::Unattended-Upgrade \"1\";\n"
	if b, _ := os.ReadFile(filepath.Join(conf, "52stackstead-auto-upgrades")); string(b) != want {
		t.Fatalf("auto-upgrades file = %q", b)
	}
	off := t.TempDir()
	_ = os.WriteFile(filepath.Join(off, "20auto-upgrades"), []byte("APT::Periodic::Unattended-Upgrade \"0\";\n"), 0o644)
	if out, err := run(t, off, ""); err != nil || !strings.Contains(out, "stay that way") {
		t.Fatalf("turned off: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(off, "52stackstead-auto-upgrades")); err == nil {
		t.Fatal("Stackstead turned automatic updates back on")
	}
	skip := t.TempDir()
	if out, err := run(t, skip, "1"); err != nil {
		t.Fatalf("--no-auto-updates: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(skip, "52stackstead-auto-upgrades")); err == nil {
		t.Fatal("--no-auto-updates still wrote the file")
	}
}
