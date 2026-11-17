// Package proto defines the messages between the control server (brain) and
// the helper on each server. Every message is a versioned JSON envelope;
// receivers ignore message types they do not know, so newer helpers and older
// control servers (and the reverse) keep working together.
package proto

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Version is the envelope version this build speaks.
const Version = 1

// StatusRemoved is the HTTP status (410 Gone) /connect answers when the server
// was removed or its certificate replaced. It is final: the helper stops for
// good. Every other refusal (403 for a missing certificate, 503 when the
// control server cannot check) is retried.
const StatusRemoved = 410

// Message types.
const (
	TypeHello   = "hello"   // helper -> brain, first message after connecting
	TypeWelcome = "welcome" // brain -> helper, reply to hello
	TypeMetrics = "metrics" // helper -> brain, every interval
	TypePing    = "ping"
	TypePong    = "pong"
	TypeBye     = "bye"    // brain -> helper, the server was removed
	TypeJoin    = "join"   // helper -> brain over HTTPS at /join
	TypeJoined  = "joined" // brain -> helper, reply to join
)

// ErrUnsupportedVersion means the other side speaks a different envelope version.
var ErrUnsupportedVersion = errors.New("proto: unsupported message version")

// Envelope wraps every message.
type Envelope struct {
	V    int             `json:"v"`
	Type string          `json:"type"`
	Body json.RawMessage `json:"body"`
}

// Hello describes the server the helper runs on.
type Hello struct {
	AgentVersion   string `json:"agentVersion"`
	Hostname       string `json:"hostname"`
	OS             string `json:"os"`
	OSVersion      string `json:"osVersion"`
	Arch           string `json:"arch"`
	CPUCount       int    `json:"cpuCount"`
	MemTotalBytes  uint64 `json:"memTotalBytes"`
	DiskTotalBytes uint64 `json:"diskTotalBytes"`
	// ProtocolLevel is the feature level the helper speaks (see ProtocolLevel);
	// Phase 1 helpers do not send it, so it reads as 0.
	ProtocolLevel int `json:"protocolLevel,omitempty"`
	// DockerVersion is the Docker Engine version, empty when Docker is missing.
	DockerVersion string `json:"dockerVersion,omitempty"`
	// BackupKey is the public half of the helper's backup key pair (65 bytes,
	// uncompressed P-256). Backup keys are wrapped to it (internal/keywrap).
	BackupKey []byte `json:"backupKey,omitempty"`
}

// Welcome confirms the connection and sets the metrics interval.
// MetricsIntervalMs, when above zero, takes precedence (used by tests).
type Welcome struct {
	ServerID           string `json:"serverId"`
	MetricsIntervalSec int    `json:"metricsIntervalSec"`
	MetricsIntervalMs  int    `json:"metricsIntervalMs,omitempty"`
}

// Interval returns the metrics interval, defaulting to 15 seconds.
func (w Welcome) Interval() time.Duration {
	switch {
	case w.MetricsIntervalMs > 0:
		return time.Duration(w.MetricsIntervalMs) * time.Millisecond
	case w.MetricsIntervalSec > 0:
		return time.Duration(w.MetricsIntervalSec) * time.Second
	}
	return 15 * time.Second
}

// Metrics is one sample of the server's resource use.
type Metrics struct {
	At            time.Time `json:"at"`
	CPUPct        float64   `json:"cpuPct"`
	MemUsedBytes  uint64    `json:"memUsedBytes"`
	DiskUsedBytes uint64    `json:"diskUsedBytes"`
	Load1         float64   `json:"load1"`
	Load5         float64   `json:"load5"`
	Load15        float64   `json:"load15"`
	NetRxBps      uint64    `json:"netRxBps"`
	NetTxBps      uint64    `json:"netTxBps"`
}

// Bye tells the helper to stop and not reconnect.
type Bye struct {
	Reason string `json:"reason"`
}

// JoinRequest is sent once, with the single-use join code and a certificate request.
type JoinRequest struct {
	Code   string `json:"code"`
	CSRPEM string `json:"csrPem"`
	Hello  Hello  `json:"hello"`
}

// JoinResponse carries the helper's new identity and where to connect.
type JoinResponse struct {
	ServerID   string `json:"serverId"`
	CertPEM    string `json:"certPem"`
	CAPEM      string `json:"caPem"`
	ConnectURL string `json:"connectUrl"`
}

// Encode wraps body in an envelope of the given type.
func Encode(typ string, body any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Envelope{V: Version, Type: typ, Body: raw})
}

// Decode reads an envelope. Unknown types are returned, not rejected.
func Decode(b []byte) (Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return Envelope{}, fmt.Errorf("proto: bad message: %w", err)
	}
	if e.V != Version {
		return Envelope{}, fmt.Errorf("%w: got %d, speak %d", ErrUnsupportedVersion, e.V, Version)
	}
	return e, nil
}
