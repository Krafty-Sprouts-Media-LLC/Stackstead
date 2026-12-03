// Joining: check the control server's CA against the fingerprint in the join
// command, send the single-use code with a certificate request, save the identity.
package agent

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// JoinOptions are the values from the join command.
type JoinOptions struct {
	ControlURL string // https://host:7443
	Code       string
	CASHA256   string // fingerprint printed in the join command
	CAFile     string // the CA certificate the install script downloaded
	StateDir   string
	Collector  Collector
}

func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

var errCAMismatch = errors.New("The control server's certificate does not match the join command. Copy the command again from Servers, Add server.") //nolint:staticcheck // user-facing sentence

// pinnedCA accepts exactly one CERTIFICATE block whose sha256 is the fingerprint
// from the join command. Anything else in the file is refused, so a second
// certificate cannot ride along into the trust pool.
func pinnedCA(raw []byte, want string) (*x509.Certificate, error) {
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errCAMismatch
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !strings.EqualFold(fingerprint(cert.Raw), strings.TrimSpace(want)) {
		return nil, errCAMismatch
	}
	return cert, nil
}

// Join registers this server with the control server.
func Join(ctx context.Context, o JoinOptions) error {
	caBytes, err := os.ReadFile(o.CAFile)
	if err != nil {
		return fmt.Errorf("read the control server certificate: %w", err)
	}
	ca, err := pinnedCA(caBytes, o.CASHA256)
	if err != nil {
		return err
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw})
	u, err := url.Parse(o.ControlURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("the control address %q is not valid", o.ControlURL)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: roots, ServerName: u.Hostname(), MinVersion: tls.VersionTLS13,
	}}}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return err
	}
	hello, err := o.Collector.Hello()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(proto.JoinRequest{
		Code: o.Code, Hello: hello,
		CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})),
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.ControlURL, "/")+"/join", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the control server at %s: %w", o.ControlURL, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			return errors.New(e.Error.Message)
		}
		return fmt.Errorf("join failed with status %d", res.StatusCode)
	}
	var jr proto.JoinResponse
	if err := json.Unmarshal(raw, &jr); err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := writeFile(o.StateDir, keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	if _, err := LoadOrCreateBackupKey(o.StateDir); err != nil {
		return err
	}
	if err := writeFile(o.StateDir, certFile, []byte(jr.CertPEM), 0o644); err != nil {
		return err
	}
	if err := writeFile(o.StateDir, caFile, caPEM, 0o644); err != nil {
		return err
	}
	// The log kept before belongs to whoever had the server then: a server
	// joined again keeps none of it (#1259).
	if err := os.RemoveAll(OwnLogDir(o.StateDir)); err != nil {
		return fmt.Errorf("remove the log kept before joining: %w", err)
	}
	return saveState(o.StateDir, State{ControlURL: o.ControlURL, ConnectURL: jr.ConnectURL, ServerID: jr.ServerID, LastResortConnectURLs: []string{jr.ConnectURL}})
}
