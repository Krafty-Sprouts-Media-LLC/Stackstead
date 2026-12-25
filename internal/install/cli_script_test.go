// The stackstead command's installer (#116): served with the control
// server's address, it downloads the build for this computer from that
// server and installs it where asked, runnable, and says the next step.
package install_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
)

func TestCLIScriptInstallsTheBuildForThisComputer(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the script runs on macOS and Linux")
	}
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, "downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	build := "#!/bin/sh\necho stackstead 1.10.0\n"
	if err := os.WriteFile(filepath.Join(data, "downloads", "cli-"+runtime.GOOS+"-"+runtime.GOARCH), []byte(build), 0o644); err != nil {
		t.Fatal(err)
	}
	var url string
	srv := httptest.NewServer(install.LiveHandler(func() string { return url }, data, fakeCA("pem")))
	defer srv.Close()
	url = srv.URL

	code, script, hdr := get(t, install.LiveHandler(func() string { return url }, data, fakeCA("pem")), "/install-cli.sh")
	if code != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/x-shellscript") {
		t.Fatalf("status %d, type %q", code, hdr.Get("Content-Type"))
	}
	for _, bad := range []string{"{{", "sudo ", "curl -k", "--insecure"} {
		if strings.Contains(script, bad) {
			t.Errorf("script contains %q", bad)
		}
	}
	if !strings.Contains(script, "STACKSTEAD_URL='"+url+"'") {
		t.Fatal("the script does not carry the control server's address")
	}

	bin := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "STACKSTEAD_BIN_DIR="+bin, "HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got, err := exec.Command(filepath.Join(bin, "stackstead")).Output()
	if err != nil || strings.TrimSpace(string(got)) != "stackstead 1.10.0" {
		t.Fatalf("installed command = %q %v", got, err)
	}
	for _, want := range []string{"Installed " + filepath.Join(bin, "stackstead"), "is not on your PATH", "Next: stackstead login --url " + url} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	// A build the control server does not have: it says so and installs nothing.
	empty := t.TempDir()
	if err := os.RemoveAll(filepath.Join(data, "downloads")); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "STACKSTEAD_BIN_DIR="+empty, "HOME="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "Could not download it") {
		t.Fatalf("a missing build = %v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(empty, "stackstead")); !os.IsNotExist(err) {
		t.Fatalf("something was installed: %v", err)
	}
}

// #1494 item 9: a download cut off before the script's last line (curl | sh
// that lost its connection) installs nothing, because the work is all in
// main and main is called last.
func TestCLIScriptCutOffInstallsNothing(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the script runs on macOS and Linux")
	}
	_, script, _ := get(t, install.LiveHandler(func() string { return "http://127.0.0.1:1" }, t.TempDir(), fakeCA("pem")), "/install-cli.sh")
	cut := script[:strings.LastIndex(script, "\nmain")]
	bin := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(cut)
	cmd.Env = append(os.Environ(), "STACKSTEAD_BIN_DIR="+bin, "HOME="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(bin); err == nil {
		t.Fatal("a cut-off script made the install directory")
	}
}

// #1494 item 8: the script carries the SHA-256 of each build and refuses a
// download that does not match, installing nothing; and it refuses a plain
// http address that is not this computer unless asked by name.
func TestCLIScriptChecksTheDownloadAndRefusesPlainHTTP(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the script runs on macOS and Linux")
	}
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, "downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	build := filepath.Join(data, "downloads", "cli-"+runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.WriteFile(build, []byte("#!/bin/sh\necho stackstead 1.11.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var url string
	srv := httptest.NewServer(install.LiveHandler(func() string { return url }, data, fakeCA("pem")))
	defer srv.Close()
	url = srv.URL
	_, script, _ := get(t, install.LiveHandler(func() string { return url }, data, fakeCA("pem")), "/install-cli.sh")
	if !strings.Contains(script, runtime.GOOS+"-"+runtime.GOARCH+"=") {
		t.Fatalf("the script carries no sum for this computer:\n%s", script)
	}
	run := func(script string, env ...string) (string, string, error) {
		bin := filepath.Join(t.TempDir(), "bin")
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(script)
		cmd.Env = append(append(os.Environ(), "STACKSTEAD_BIN_DIR="+bin, "HOME="+t.TempDir()), env...)
		out, err := cmd.CombinedOutput()
		return bin, string(out), err
	}

	// The build changes after the script was served: refused, nothing installed.
	if err := os.WriteFile(build, []byte("#!/bin/sh\necho something else\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, out, err := run(script)
	if err == nil || !strings.Contains(out, "does not match") {
		t.Fatalf("a changed download = %v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(bin, "stackstead")); !os.IsNotExist(err) {
		t.Fatalf("something was installed: %v", err)
	}

	// Plain http to another computer: refused before anything is downloaded.
	_, far, _ := get(t, install.LiveHandler(func() string { return "http://203.0.113.9" }, data, fakeCA("pem")), "/install-cli.sh")
	if _, out, err := run(far); err == nil || !strings.Contains(out, "is not https") || strings.Contains(out, "Downloading") {
		t.Fatalf("plain http = %v: %s", err, out)
	}
	// Asked for by name, it goes on (and fails only at the unreachable download).
	// The proxy is a port nobody listens on, so the download fails at once:
	// without it, connecting to an address that never answers took two minutes.
	if _, out, _ := run(far, "STACKSTEAD_ALLOW_HTTP=1", "http_proxy=http://127.0.0.1:1", "no_proxy="); strings.Contains(out, "is not https") || !strings.Contains(out, "Downloading") {
		t.Fatalf("plain http allowed by name: %s", out)
	}
}
