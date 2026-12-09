// Package install serves what a new server needs to join: the install script,
// the control server's internal CA certificate and the helper binaries.
// All three are public: the script holds no secret, the CA certificate is
// checked by fingerprint on the server, and the join code travels separately.
package install

import (
	"bytes"
	_ "embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"
)

//go:embed install.sh
var scriptTemplate string

var script = template.Must(template.New("install.sh").Parse(scriptTemplate))

// The stackstead command's installer, for the computers people work on
// (#116): the Connect from your computer steps run it.
//
//go:embed install-cli.sh
var cliTemplate string

var cliScript = template.Must(template.New("install-cli.sh").Parse(cliTemplate))

// ControlScript installs a control server on a fresh machine. It is not a
// template: it finds its own address when it runs.
//
//go:embed install-control.sh
var ControlScript string

// Arches are the helper builds the control server offers.
var Arches = []string{"amd64", "arm64"}

// CertSource provides the internal CA certificate (*pki.CA satisfies it).
type CertSource interface{ CertPEM() []byte }

// shellQuoted makes s safe inside a single-quoted shell string.
func shellQuoted(s string) string { return strings.ReplaceAll(s, "'", `'\''`) }

// Handler serves GET /install.sh, GET /install-cli.sh, GET /ca.pem, GET /downloads/agent/linux/{arch}
// and GET /downloads/cli/{os}/{arch}.
// Helpers are read from <dataDir>/downloads/agent-linux-<arch>.
func Handler(publicURL, dataDir string, ca CertSource) http.Handler {
	return LiveHandler(func() string { return publicURL }, dataDir, ca)
}

// render fills the helper script template with the dashboard address.
func render(publicURL string) []byte { return renderWith(script, publicURL) }

// renderWith fills a script template with the dashboard address.
func renderWith(t *template.Template, publicURL string) []byte {
	var buf bytes.Buffer
	if err := t.Execute(&buf, struct{ PublicURL string }{shellQuoted(strings.TrimRight(publicURL, "/"))}); err != nil {
		panic(err) // the template is embedded and tested; this cannot fail at run time
	}
	return buf.Bytes()
}

// renderCLI fills the stackstead command's installer with the dashboard
// address and the sums of the builds it may download.
func renderCLI(publicURL, sumLine string) []byte {
	var buf bytes.Buffer
	if err := cliScript.Execute(&buf, struct{ PublicURL, Sums string }{shellQuoted(strings.TrimRight(publicURL, "/")), shellQuoted(sumLine)}); err != nil {
		panic(err) // the template is embedded and tested; this cannot fail at run time
	}
	return buf.Bytes()
}

// LiveHandler is Handler for an address that can change while running: the
// script is rendered on each request with the current address.
func LiveHandler(publicURL func() string, dataDir string, ca CertSource) http.Handler {
	started := time.Now()
	cliSums := &sums{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /install.sh", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "install.sh", started, bytes.NewReader(render(publicURL())))
	})
	mux.HandleFunc("GET /install-cli.sh", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "install-cli.sh", started, bytes.NewReader(renderCLI(publicURL(), cliSums.line(dataDir))))
	})
	mux.HandleFunc("GET /install-control.sh", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "install-control.sh", started, strings.NewReader(ControlScript))
	})
	mux.HandleFunc("GET /ca.pem", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-pem-file")
		_, _ = w.Write(ca.CertPEM())
	})
	mux.HandleFunc("GET /downloads/agent/linux/{arch}", func(w http.ResponseWriter, r *http.Request) {
		arch := r.PathValue("arch")
		if !known(arch) {
			http.Error(w, "Stackstead has helpers for amd64 and arm64 Linux servers only.", http.StatusNotFound)
			return
		}
		f, err := os.Open(filepath.Join(dataDir, "downloads", "agent-linux-"+arch))
		if err != nil {
			http.Error(w, "The helper for linux/"+arch+" has not been built on this control server yet. Whoever runs the control server can build it with: make release-agents", http.StatusNotFound)
			return
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			http.Error(w, "Could not read the helper file.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "stackstead-agent", info.ModTime(), f)
	})
	// The command-line tool (stackstead login, deploy, db connect), for the
	// computers people work on. Read from <dataDir>/downloads/cli-<os>-<arch>.
	mux.HandleFunc("GET /downloads/cli/{os}/{arch}", func(w http.ResponseWriter, r *http.Request) {
		goos, arch := r.PathValue("os"), r.PathValue("arch")
		if !known(arch) || goos != "linux" && goos != "darwin" && goos != "windows" {
			http.Error(w, "The stackstead command is built for Linux, macOS and Windows, on amd64 and arm64.", http.StatusNotFound)
			return
		}
		name, file := "stackstead", "cli-"+goos+"-"+arch
		if goos == "windows" {
			name, file = name+".exe", file+".exe"
		}
		f, err := os.Open(filepath.Join(dataDir, "downloads", file))
		if err != nil {
			http.Error(w, "The stackstead command for "+goos+"/"+arch+" has not been built on this control server yet. Whoever runs the control server gets it with the next upgrade.", http.StatusNotFound)
			return
		}
		defer func() { _ = f.Close() }()
		info, err := f.Stat()
		if err != nil {
			http.Error(w, "Could not read the file.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		http.ServeContent(w, r, name, info.ModTime(), f)
	})
	return mux
}

func known(arch string) bool {
	for _, a := range Arches {
		if arch == a {
			return true
		}
	}
	return false
}
