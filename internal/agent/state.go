// Package agent is the helper that runs on every server. It joins the control
// server once with a single-use code, then keeps an outbound, mutually
// authenticated connection open, reports facts and metrics, and keeps working
// (buffering samples) while the control server is unreachable.
package agent

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// File names inside the state directory.
const (
	keyFile   = "agent.key"
	certFile  = "agent.crt"
	caFile    = "ca.crt"
	stateFile = "state.json"
)

// DefaultStateDir is where the helper keeps its identity on a server.
const DefaultStateDir = "/var/lib/stackstead-agent"

// State is what the helper remembers between restarts.
type State struct {
	ControlURL string `json:"controlUrl"`
	ConnectURL string `json:"connectUrl"`
	ServerID   string `json:"serverId"`
	// FallbackConnectURL is the address the helper used before the control
	// server moved. It is tried when the new one cannot be reached, and is
	// forgotten once a connection through the new one has worked (issue 882).
	FallbackConnectURL string `json:"fallbackConnectUrl,omitempty"`
	// LastResortConnectURLs are older addresses the helper keeps for good:
	// the one it joined through, each one it moved away from, and the older
	// addresses the control server lists. They are tried, in order, only
	// after the current address (and the fallback) failed, so a domain that
	// later stops reaching the control server never cuts the server off
	// (issue 955). A state file from before this field still loads.
	LastResortConnectURLs []string `json:"lastResortConnectUrls,omitempty"`
}

func writeFile(dir, name string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), data, mode)
}

func saveState(dir string, st State) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(dir, stateFile, b, 0o600)
}

// LoadState reads the saved state, or explains that the helper has not joined yet.
func LoadState(dir string) (State, error) {
	b, err := os.ReadFile(filepath.Join(dir, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return State{}, fmt.Errorf("this server has not joined yet: run the join command from Servers, Add server")
	}
	if err != nil {
		return State{}, err
	}
	var st State
	return st, json.Unmarshal(b, &st)
}

// clientTLS builds the TLS config for /connect: our certificate, and only the
// control server's CA as trusted root (standard verification, never skipped).
func clientTLS(dir, serverName string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, certFile), filepath.Join(dir, keyFile))
	if err != nil {
		return nil, fmt.Errorf("load helper certificate: %w", err)
	}
	caPEM, err := os.ReadFile(filepath.Join(dir, caFile))
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("the saved control server certificate is damaged")
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, RootCAs: roots, ServerName: serverName, MinVersion: tls.VersionTLS13}, nil
}
