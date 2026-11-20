// Release and deploy targets.
//
// release builds everything a control server needs into dist/release: the
// control server and helper binaries for linux/amd64 and linux/arm64,
// install-control.sh, and SHA256SUMS. CI attaches the same files to a GitHub
// Release when a version tag is pushed (.github/workflows/release.yml).
//
// deploy installs or upgrades a control server over SSH from this machine,
// using either a published release (VERSION=v0.2.0, downloaded with gh) or a
// build of the working tree (VERSION=local). The server never needs a GitHub
// token, and the files are deleted on both ends afterwards.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const releaseDir = "dist/release"

// releaseNames are the files of a release, in SHA256SUMS order.
var releaseNames = []string{
	"install-control.sh",
	"stackstead-agent-linux-amd64",
	"stackstead-agent-linux-arm64",
	"stackstead-brain-linux-amd64",
	"stackstead-brain-linux-arm64",
	"stackstead-cli-darwin-amd64",
	"stackstead-cli-darwin-arm64",
	"stackstead-cli-linux-amd64",
	"stackstead-cli-linux-arm64",
	"stackstead-cli-windows-amd64.exe",
	"stackstead-cli-windows-arm64.exe",
}

// releaseBuild compiles the dashboard, then the control server and helper
// for both architectures, and the command-line tool, into dir.
func releaseBuild(dir string) []step {
	ldflags := "-s -w -X main.Version=" + envOr("STACKSTEAD_VERSION", "dev")
	steps := []step{cmd("npm", "--prefix", "web", "ci"), cmd("npm", "--prefix", "web", "run", "build")}
	for _, arch := range []string{"amd64", "arm64"} {
		for _, bin := range []string{"brain", "agent"} {
			steps = append(steps, step{
				env: []string{"GOOS=linux", "GOARCH=" + arch, "CGO_ENABLED=0"},
				args: []string{"go", "build", "-trimpath", "-ldflags", ldflags,
					"-o", filepath.Join(dir, "stackstead-"+bin+"-linux-"+arch), "./cmd/" + bin},
			})
		}
	}
	// The command-line tool runs on people's own computers.
	for _, osName := range []string{"darwin", "linux", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "stackstead-cli-" + osName + "-" + arch
			if osName == "windows" {
				name += ".exe"
			}
			steps = append(steps, step{
				env:  []string{"GOOS=" + osName, "GOARCH=" + arch, "CGO_ENABLED=0"},
				args: []string{"go", "build", "-trimpath", "-ldflags", ldflags, "-o", filepath.Join(dir, name), "./cmd/stackstead"},
			})
		}
	}
	return steps
}

// release builds a complete release into dist/release.
func release() error {
	return buildRelease(releaseDir)
}

func buildRelease(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for _, s := range releaseBuild(dir) {
		if err := command(s).Run(); err != nil {
			return err
		}
	}
	if err := copyFile(filepath.Join("internal", "install", "install-control.sh"), filepath.Join(dir, "install-control.sh")); err != nil {
		return err
	}
	return writeSums(dir)
}

// writeSums writes SHA256SUMS in the format sha256sum -c reads.
func writeSums(dir string) error {
	var b strings.Builder
	for _, name := range releaseNames {
		sum, err := fileSum(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s  %s\n", sum, name)
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(b.String()), 0o644)
}

// checkSums verifies every file listed in dir/SHA256SUMS.
func checkSums(dir string) error {
	f, err := os.Open(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return fmt.Errorf("the release has no SHA256SUMS: %w", err)
	}
	defer func() { _ = f.Close() }()
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		want, name, ok := strings.Cut(sc.Text(), "  ")
		if !ok {
			continue
		}
		got, err := fileSum(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%s does not match SHA256SUMS: the download is damaged or was changed", name)
		}
		seen[name] = true
	}
	for _, name := range releaseNames {
		if !seen[name] {
			return fmt.Errorf("SHA256SUMS does not list %s", name)
		}
	}
	return sc.Err()
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	// The installer runs on Linux: never ship Windows line endings.
	return os.WriteFile(to, []byte(strings.ReplaceAll(string(b), "\r\n", "\n")), 0o755)
}

// deploy installs or upgrades the control server on HOST over SSH.
//
//	HOST     server address (required)
//	VERSION  a release tag such as v0.2.0, or "local" to build the working tree (required)
//	SSH_USER defaults to root; SSH_KEY is an optional private key file.
//	         Without a key, SSH asks for the server's password in the terminal
//	         (three times: check, copy, install); the tool never sees it.
//	ARGS     extra installer options, e.g. "--domain panel.example.com" or "--enable-apps"
func deploy() error {
	host, version := os.Getenv("HOST"), os.Getenv("VERSION")
	if host == "" || version == "" {
		return fmt.Errorf("set HOST and VERSION, for example: make deploy HOST=203.0.113.7 VERSION=v0.2.0 (or VERSION=local to build this checkout)")
	}
	user := envOr("SSH_USER", "root")
	target := user + "@" + host
	sshArgs := sshOptions(os.Getenv("SSH_KEY"))
	remoteDir := "/root/stackstead-" + strings.NewReplacer("/", "-", " ", "-").Replace(version)
	if user != "root" {
		remoteDir = "/tmp/stackstead-" + strings.NewReplacer("/", "-", " ", "-").Replace(version)
	}
	if os.Getenv("SSH_KEY") == "" {
		fmt.Printf("SSH will ask for the password of %s three times: to check the server, to copy the files and to install.\n", target)
	}
	probe := exec.Command("ssh", append(append([]string{}, sshArgs...), target, probeCommand(remoteDir))...)
	probe.Stdin, probe.Stderr = os.Stdin, os.Stderr
	out, err := probe.Output()
	if err != nil {
		return fmt.Errorf("could not reach %s over SSH (%v)", target, err)
	}
	arch, installedNow, err := parseProbe(string(out))
	if err != nil {
		return fmt.Errorf("%s: %w", host, err)
	}
	installed := map[bool]string{true: "yes", false: "no"}[installedNow]

	dir, err := os.MkdirTemp("", "stackstead-release-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if version == "local" {
		if err := buildRelease(dir); err != nil {
			return err
		}
	} else {
		get := cmd("gh", "release", "download", version, "--dir", dir)
		if err := command(get).Run(); err != nil {
			return fmt.Errorf("could not download release %s with gh (is gh signed in, and does the tag exist?): %w", version, err)
		}
	}
	if err := checkSums(dir); err != nil {
		return err
	}

	// Only what this server needs: its own control server binary, both
	// helpers and the command-line tool (it serves them for download), the
	// installer and the sums.
	send := []string{"install-control.sh", "SHA256SUMS", "stackstead-brain-linux-" + arch,
		"stackstead-agent-linux-amd64", "stackstead-agent-linux-arm64"}
	for _, f := range releaseNames {
		if strings.HasPrefix(f, "stackstead-cli-") {
			send = append(send, f)
		}
	}
	sort.Strings(send)
	// Run scp from inside dir with bare file names: on Windows a full path
	// such as C:\... would be read as a host called "C".
	scp := append(append([]string{}, sshArgs...), "-q")
	scp = append(scp, send...)
	scp = append(scp, target+":"+remoteDir+"/")
	fmt.Printf("Copying release %s to %s...\n", version, host)
	copyCmd := command(cmd(append([]string{"scp"}, scp...)...))
	copyCmd.Dir = dir
	if err := copyCmd.Run(); err != nil {
		return fmt.Errorf("copying to %s failed: %w", host, err)
	}

	install := installCommand(remoteDir, installed == "yes", os.Getenv("ARGS"))
	if installed == "yes" {
		fmt.Printf("Upgrading the control server on %s to %s...\n", host, version)
	} else {
		fmt.Printf("Installing the control server on %s (%s)...\n", host, version)
	}
	if user != "root" {
		install = "sudo " + install
	}
	run := install + "; rc=$?; rm -rf " + remoteDir + "; exit $rc"
	return command(cmd(append(append([]string{"ssh"}, sshArgs...), target, run)...)).Run()
}

// installCommand runs the copied installer: an upgrade if Stackstead is
// installed already, a first install otherwise, with any extra options.
func installCommand(remoteDir string, installed bool, args string) string {
	cmd := "sh " + remoteDir + "/install-control.sh --from " + remoteDir
	if installed {
		cmd += " --upgrade"
	}
	if a := strings.TrimSpace(args); a != "" {
		cmd += " " + a
	}
	return cmd
}

// sshOptions are the options for every ssh and scp call. With a key, SSH
// never asks for anything (BatchMode); without one, it may ask for the
// server's password in the terminal.
func sshOptions(key string) []string {
	o := []string{"-o", "ConnectTimeout=15"}
	if key != "" {
		o = append(o, "-o", "BatchMode=yes", "-i", key, "-o", "IdentitiesOnly=yes")
	}
	return o
}

// probeCommand learns the processor and whether Stackstead is installed,
// and prepares the folder for the files, in one connection.
func probeCommand(remoteDir string) string {
	return "uname -m && (test -f /etc/stackstead/brain.env && echo yes || echo no) && rm -rf " + remoteDir + " && mkdir -m 700 " + remoteDir
}

// parseProbe reads probeCommand's answer: the processor as Go names it, and
// whether Stackstead is installed.
func parseProbe(out string) (arch string, installed bool, err error) {
	lines := strings.Fields(out)
	if len(lines) < 2 {
		return "", false, fmt.Errorf("the server did not answer as expected: %q", strings.TrimSpace(out))
	}
	arch = map[string]string{"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}[lines[0]]
	if arch == "" {
		return "", false, fmt.Errorf("it runs on %s, which is not supported (x86_64 or aarch64)", lines[0])
	}
	return arch, lines[1] == "yes", nil
}
