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
	TypeBye     = "bye"     // brain -> helper, the server was removed
	TypeRenew   = "renew"   // helper -> brain: a new client certificate, please (#43)
	TypeRenewed = "renewed" // brain -> helper: the new certificate, or why not
	TypeJoin    = "join"    // helper -> brain over HTTPS at /join
	TypeJoined  = "joined"  // brain -> helper, reply to join
	// TypeAddress tells a connected helper the control server's current
	// helper address, after the control server moved (issue 882).
	TypeAddress = "address"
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
	// Firewall is what the helper found in the server's own firewall when it
	// started, and the rules it added for the web proxy (issue 456). Nil from
	// helpers older than that, or that could not look.
	Firewall *Firewall `json:"firewall,omitempty"`
	// Caps lists what the helper can do beyond its protocol level
	// (terminals); nil from helpers older than Phase 9.
	Caps *HelperCaps `json:"caps,omitempty"`
	// ControlMachine says the helper runs on the machine that also runs the
	// control server (it finds the control server's own settings there):
	// a shell on it reaches the whole installation, so its server terminal
	// is for instance admins only (#1445). False from older helpers; the
	// control server also knows its own server by its settings.
	ControlMachine bool `json:"controlMachine,omitempty"`
	// SecurityUpdates says whether the server installs security updates by
	// itself and when it next does (#863). Nil from helpers older than that,
	// and from a server where the helper cannot tell (not apt based).
	SecurityUpdates *SecurityUpdates `json:"securityUpdates,omitempty"`
	// Link is set only while the helper reaches the control server through
	// an older address because the new one failed (issue 882).
	Link *LinkNote `json:"link,omitempty"`
	// MoveLease is the move quiet time the helper holds, kept on its disk
	// (#546): a helper that starts with one says so here, so the control
	// server tells it whether the move committed or was put back.
	MoveLease *MoveLeaseState `json:"moveLease,omitempty"`
}

// SecurityUpdates is the state of a server's automatic security updates
// (unattended-upgrades) when its helper looked.
type SecurityUpdates struct {
	// On is whether they are switched on.
	On bool `json:"on"`
	// NextAt is when the next run is due, when On and the host could say.
	NextAt *time.Time `json:"nextAt,omitempty"`
}

// LinkNote says a helper fell back to an older control address.
type LinkNote struct {
	// Using is the address this connection is made through.
	Using string `json:"using"`
	// Wanted is the newer address the helper could not reach.
	Wanted string `json:"wanted"`
	// Why is the technical reason, for the detail line.
	Why string `json:"why,omitempty"`
	// LastResort means Wanted is an address that worked before and has
	// stopped working, and Using is one of the older addresses the helper
	// keeps for good (issue 955), not a move still in progress.
	LastResort bool `json:"lastResort,omitempty"`
}

// Address is the control server's current helper address. It is sent in
// Welcome and, when the control server moves, as a TypeAddress message.
// Helpers from before issue 882 ignore it.
type Address struct {
	// ControlURL is https://host:port, as in the join command.
	ControlURL string `json:"controlUrl"`
	// ConnectURL is wss://host:port/connect, what the helper dials.
	ConnectURL string `json:"connectUrl"`
	// Older are the control server's older helper addresses
	// (wss://host:port/connect) that still reach it. The helper keeps them
	// as a last resort for when ConnectURL stops working (issue 955).
	Older []string `json:"older,omitempty"`
}

// Firewall kinds a helper can find.
const (
	FirewallUFW       = "ufw"
	FirewallFirewalld = "firewalld"
	FirewallNftables  = "nftables"
)

// Firewall is the server's own firewall as the helper found it when it
// started. The helper changes only ufw, and only to allow 80/tcp, 443/tcp
// and 443/udp; any other firewall is reported, never touched.
type Firewall struct {
	// Kind is the firewall found active (FirewallUFW, ...); empty when none is.
	Kind string `json:"kind,omitempty"`
	// Opened lists the rules the helper added at this start ("80/tcp", ...).
	Opened []string `json:"opened,omitempty"`
	// Closed means visitors' ports 80 or 443 still look closed by this
	// firewall: one Stackstead does not change, a deny rule it leaves alone,
	// or a rule it could not add.
	Closed bool `json:"closed,omitempty"`
	// Detail says why, in words, when Closed (or when the check failed).
	Detail string `json:"detail,omitempty"`
	// CheckedAt is when the helper looked; a new value means a new check.
	CheckedAt time.Time `json:"checkedAt"`
}

// Welcome confirms the connection and sets the metrics interval.
// MetricsIntervalMs, when above zero, takes precedence (used by tests).
type Welcome struct {
	ServerID           string `json:"serverId"`
	MetricsIntervalSec int    `json:"metricsIntervalSec"`
	MetricsIntervalMs  int    `json:"metricsIntervalMs,omitempty"`
	// Address is where helpers should connect now (empty from older control servers).
	Address *Address `json:"address,omitempty"`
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
	// Containers is each service's use, its copies on this server summed.
	Containers []ContainerSample `json:"containers,omitempty"`
	// Sites is each address's requests since the last sample, from the proxy.
	Sites []SiteSample `json:"sites,omitempty"`
	// Deaths lists the copies that stopped or were restarted since the last sample.
	Deaths []Death `json:"deaths,omitempty"`
	// PeakFinals are the last peaks of runs that ended since the last sample (#1795),
	// each under its own run: a copy that restarts in place keeps its name and gets
	// a new start. They are sent whether or not the part still runs a copy. An older
	// helper sends none.
	PeakFinals []PeakFinal `json:"peakFinals,omitempty"`
	// LogCounts is each service's errors and warnings per minute.
	LogCounts []LogCount `json:"logCounts,omitempty"`
	// StoppedCopies are the last lines of copies that stopped or were
	// replaced since the last sample (#960). An older helper sends none.
	StoppedCopies []StoppedCopy `json:"stoppedCopies,omitempty"`
	// Databases is each database's own numbers, read from the engine about
	// once a minute: most samples carry none.
	Databases []DatabaseSample `json:"databases,omitempty"`
	// Own is what Stackstead itself uses on the server (#781): the helper,
	// its web proxy and builder, and Docker. An older helper sends none.
	Own []OwnPart `json:"own,omitempty"`
	// OOMKills are the out-of-memory kills of the sample before this one
	// (#306): the helper settles each sample's kills one sample late, when
	// their kernel lines have arrived. An older helper sends none.
	OOMKills []OOMKill `json:"oomKills,omitempty"`
}

// OOMKill is processes killed for memory in one part, one of Stackstead's
// own jobs, or outside both (ServiceID and Job empty), with one process
// name (empty when the kernel log did not give it).
type OOMKill struct {
	ServiceID string `json:"serviceId,omitempty"`
	// Job is "backup", "base-backup", "restore", "files", "builder" or
	// "proxy" for Stackstead's own; empty for a part or outside.
	Job     string `json:"job,omitempty"`
	Process string `json:"process,omitempty"`
	Kills   int64  `json:"kills"`
	// AtLimit is set when they were killed at a cap (the part's, the job's,
	// or another program's own); unset when the whole server ran out.
	AtLimit bool `json:"atLimit,omitempty"`
}

// OwnPart is one of Stackstead's own pieces on a server: "helper", "proxy",
// "builder" (only while it runs) or "docker" (dockerd, containerd and their
// helpers), with the memory it uses.
type OwnPart struct {
	Name     string `json:"name"`
	MemBytes uint64 `json:"memBytes"`
}

// DatabaseSample is one database's numbers, read from PostgreSQL's or
// Redis's own views. A name missing from Values was not read; it is never
// sent as zero. PostgreSQL: connections, max_connections, queries_per_s,
// size_bytes, cache_hit_pct. Redis: keys, mem_used, mem_max, hit_pct and
// evicted (keys pushed out since the previous sample).
type DatabaseSample struct {
	ServiceID string             `json:"serviceId"`
	Values    map[string]float64 `json:"values"`
	// Version is the engine's exact version ("18.1", "8.2.3"), "" when an
	// older helper did not read it (#710).
	Version string `json:"version,omitempty"`
	// Statements is PostgreSQL's statement totals, read about once an hour
	// (nil when not read this time).
	Statements *StatementSet `json:"statements,omitempty"`
}

// StatementSet is a PostgreSQL database's 50 statements with the most total
// time since its counters began, from pg_stat_statements. On is false when
// the library is not loaded (it needs one restart to turn on).
type StatementSet struct {
	On   bool           `json:"on"`
	Rows []StatementRow `json:"rows,omitempty"`
}

// StatementRow is one statement's running totals. Query is PostgreSQL's
// normalised text, constants replaced by $1, $2 and so on, cut at 2,000
// characters. WholeTable marks a statement whose plan reads every row of a
// table over 10,000 rows.
type StatementRow struct {
	QueryID    int64   `json:"queryId"`
	Query      string  `json:"query"`
	Calls      int64   `json:"calls"`
	TotalMs    float64 `json:"totalMs"`
	Rows       int64   `json:"rows"`
	WholeTable bool    `json:"wholeTable,omitempty"`
}

// PeakFinal is the highest working set of one run of a copy (its name and
// start name the run), the last the helper measured before it ended (#1795).
type PeakFinal struct {
	ServiceID string    `json:"serviceId"`
	Name      string    `json:"name"`
	StartedAt time.Time `json:"startedAt"`
	PeakBytes int64     `json:"peakBytes"`
}

// ContainerSample is one service's resource use on one server: its copies
// summed. CPU is a share of the whole server (100 is every core busy).
type ContainerSample struct {
	ServiceID     string  `json:"serviceId"`
	CPUPct        float64 `json:"cpuPct"`
	MemBytes      int64   `json:"memBytes"`
	MemLimitBytes int64   `json:"memLimitBytes"`
	NetRxBps      uint64  `json:"netRxBps"`
	NetTxBps      uint64  `json:"netTxBps"`
	DiskReadBps   uint64  `json:"diskReadBps"`
	DiskWriteBps  uint64  `json:"diskWriteBps"`
	// Copies is each copy's own memory (#308): a sum cannot show one copy
	// growing. An older helper sends none.
	Copies []CopyMem `json:"copies,omitempty"`
}

// CopyMem is one copy's memory at a sample, with when its process started
// (Docker's State.StartedAt): a new start is a new line.
type CopyMem struct {
	Name          string    `json:"name"`
	StartedAt     time.Time `json:"startedAt"`
	MemBytes      int64     `json:"memBytes"`
	MemLimitBytes int64     `json:"memLimitBytes"`
	// PeakBytes is the copy's highest working set since the last sample (#1795),
	// counted as MemBytes is (memory.current minus inactive_file) and read about
	// every 2 s, so a climb and a crash inside one sample's 15 seconds still
	// show. 0 is not known (cgroup v1, a file missing, or no copy followed yet):
	// the control server then takes MemBytes as the peak. An older helper
	// sends none.
	PeakBytes int64 `json:"peakBytes,omitempty"`
}

// SiteSample is one address's requests since the previous sample, read from
// the proxy's own counters.
type SiteSample struct {
	Host      string  `json:"host"`
	ServiceID string  `json:"serviceId"`
	Requests  int64   `json:"requests"`
	R2xx      int64   `json:"r2xx"`
	R3xx      int64   `json:"r3xx"`
	R4xx      int64   `json:"r4xx"`
	R5xx      int64   `json:"r5xx"`
	P50Ms     float64 `json:"p50Ms"`
	P95Ms     float64 `json:"p95Ms"`
}

// Death is a copy of a service that stopped on its own: the helper replaced
// it, or Docker restarted it.
type Death struct {
	ServiceID string    `json:"serviceId"`
	Container string    `json:"container"`
	At        time.Time `json:"at"`
	ExitCode  int       `json:"exitCode"`
	// OOMKilled is Docker's out-of-memory flag, from its events. An older
	// helper does not send it.
	OOMKilled bool `json:"oomKilled,omitempty"`
	// ExitUnknown is set when Docker restarted the copy before its exit
	// was seen: ExitCode is then not how it ended. An older helper does not
	// send it.
	ExitUnknown bool `json:"exitUnknown,omitempty"`
}

// Limits on what is kept of a copy that stopped (#960). The helper cuts to
// them before sending and the control server cuts again when it stores, so a
// crash loop cannot fill either disk.
const (
	StoppedCopyMaxLines  = 200      // lines kept of one stopped copy
	StoppedCopyMaxBytes  = 64 << 10 // bytes of text kept of one stopped copy
	StoppedCopyMaxLine   = 4 << 10  // bytes kept of one line
	StoppedCopiesPerPart = 20       // stopped copies kept for one part: 20 with lines and 20 without
)

// StoppedCopy is a copy that stopped on its own or was replaced, with the
// last lines it wrote, so a crash can be read after the copy is gone.
type StoppedCopy struct {
	ServiceID string    `json:"serviceId"`
	Container string    `json:"container"`
	At        time.Time `json:"at"`
	// ExitCode is how it ended; nil when Docker did not say (a copy that
	// was stopped to be replaced).
	ExitCode *int `json:"exitCode,omitempty"`
	// Replaced is set when Stackstead stopped it (a new version, a removed
	// part), not when it stopped by itself.
	Replaced bool      `json:"replaced,omitempty"`
	Lines    []LogLine `json:"lines"`
}

// LogCount is how many error and warning lines a service wrote in one minute.
type LogCount struct {
	ServiceID string    `json:"serviceId"`
	Minute    time.Time `json:"minute"`
	Errors    int       `json:"errors"`
	Warns     int       `json:"warns"`
}

// Bye tells the helper to stop and not reconnect.
type Bye struct {
	Reason string `json:"reason"`
}

// RenewBefore is how long before its client certificate expires a helper
// asks for a new one: a third of its 90 days, so a helper offline for weeks
// still renews in time (#43).
const RenewBefore = 30 * 24 * time.Hour

// Renew asks for a new client certificate for a new key, before the one
// the helper connects with expires (#43). The certificate is issued for the
// server the connection belongs to, whatever the request says.
type Renew struct {
	CSRPEM string `json:"csrPem"`
}

// Renewed is the new certificate, or the reason there is none (the helper
// keeps its current one and asks again on a later connection).
type Renewed struct {
	CertPEM string `json:"certPem,omitempty"`
	Error   string `json:"error,omitempty"`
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
