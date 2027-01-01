// Phase 2 messages: what a server should run (desired state), what it runs
// (actual state), deploy step jobs, scheduled job runs, log streaming, the
// database tunnel and helper self-updates. The brain sends these only to
// helpers whose Hello reports ProtocolLevel 2 or higher.
package proto

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// ProtocolLevel is the feature level this build speaks. It is separate from
// the envelope Version: new message types raise the level, and older peers
// keep working because unknown types are ignored. Level 2 runs apps.
const ProtocolLevel = 2

// SupportsApps reports whether the helper understands desired state, jobs,
// logs, tunnels and updates.
func (h Hello) SupportsApps() bool { return h.ProtocolLevel >= 2 }

// Phase 2 message types.
const (
	TypeDesired         = "desired"         // brain -> helper: everything this server should run
	TypeActual          = "actual"          // helper -> brain: what it runs, on connect and every 30 s
	TypeDockerDown      = "docker-down"     // helper -> brain: Docker answers that it is not running (#1961), in place of actual
	TypeJob             = "job"             // brain -> helper: one deploy step
	TypeJobResult       = "jobResult"       // helper -> brain: the step's outcome
	TypeJobRun          = "jobRun"          // helper -> brain: a scheduled job finished
	TypeLogsSubscribe   = "logsSubscribe"   // brain -> helper: start sending a service's output
	TypeLogsUnsubscribe = "logsUnsubscribe" // brain -> helper: stop sending it
	TypeLogLines        = "logLines"        // helper -> brain: new output lines
	TypeTunnelOpen      = "tunnelOpen"      // brain -> helper: connect a tunnel stream to a database
	TypeTunnelClose     = "tunnelClose"     // either side: the stream ended
	TypeTunnelAck       = "tunnelAck"       // either side: bytes of a stream were consumed (flow control, #100)
	TypeUpdate          = "update"          // brain -> helper: install this helper version
	TypeUpdateResult    = "updateResult"    // helper -> brain: how the update went
)

// Desired is the whole state a server should run. Brain -> helper. The helper
// saves it to disk before acting, and keeps healing towards it while the brain
// is unreachable. A higher Revision replaces a lower one.
type Desired struct {
	Revision   int64            `json:"revision"`
	Networks   []Network        `json:"networks"`
	Volumes    []Volume         `json:"volumes"`
	Services   []DesiredService `json:"services"`
	Proxy      ProxyConfig      `json:"proxy"`
	KeepImages []string         `json:"keepImages,omitempty"` // images kept for rollback
	Builds     *BuildLimits     `json:"builds,omitempty"`     // what image builds may use; nil when this server does not build
	ServerName string           `json:"serverName,omitempty"` // the server's name, for the helper's messages
	// BuildsOff says someone turned builds off on this server (#780): no
	// builder runs and a build is refused with a sentence saying so. Builds
	// nil without it means the server's size is not known yet.
	BuildsOff bool `json:"buildsOff,omitempty"`
	// Archives are where databases that send their changes send them (walg.go).
	Archives []Archive `json:"archives,omitempty"`
	// Previews says this state lists every pull request preview this server
	// runs (#1306): a preview network or volume the helper has and this
	// does not list belongs to a preview that was deleted, so it goes, with
	// the network's firewall rules. Without it the helper removes none.
	Previews bool `json:"previews,omitempty"`
	// PreviewEnvironments are the ids of every preview environment on this
	// server, whatever runs in it: nothing labelled with one of them is
	// removed, even when this state doesn't list it (a stopped part's volume).
	PreviewEnvironments []string `json:"previewEnvironments,omitempty"`
	// SFTP lists every volume this server answers SFTP for (#815). An SFTP
	// container the helper runs and this does not list is removed, which
	// ends its sessions.
	SFTP []SFTPAccess `json:"sftp,omitempty"`
}

// LabelEnvironment names the environment a network or volume is for.
const LabelEnvironment = "stackstead.environment"

// LabelApp and LabelPart are an app's short name and a part's name on what
// runs of it, as they were at its last deploy (#2493):
// docker ps --filter label=stackstead.app=blog.
const (
	LabelApp  = "stackstead.app"
	LabelPart = "stackstead.part"
)

// Network is a private Docker network, one per environment.
type Network struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
}

// LabelPreview set to "true" on a network makes it a preview's (#1306): IPv4
// only and closed off from the server by the helper's firewall rules.
// Every container on it runs as a preview.
const LabelPreview = "stackstead.preview"

// PreviewBridge is the bridge interface name of preview network name: at
// most 15 characters, as Linux allows.
func PreviewBridge(network string) string {
	sum := sha256.Sum256([]byte(network))
	return "ss-pv-" + hex.EncodeToString(sum[:4])
}

// A preview's limits on the server (#1306, decision 0019): the most
// processes one container runs, the most memory and CPU, and the public
// resolvers it uses (the server's own often sit in ranges previews can't
// reach).
const (
	PreviewPids = 256
	// The preview builder's limits (decision 0019, "Builds"): 1 GB, one
	// build at a time, a 5 GB cache.
	PreviewBuilderMemoryBytes = 1 << 30
	PreviewBuilderCacheBytes  = 5 << 30
	PreviewBuilderPids        = 4096
	PreviewMemoryBytes        = 512 << 20
	PreviewCPU                = 0.5
)

// PreviewResolvers are the resolvers a preview's containers use.
var PreviewResolvers = []string{"1.1.1.1", "8.8.8.8"}

// Volume is a named Docker volume that keeps a service's data.
type Volume struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
	// Adopted is an anonymous volume a part took over as its own (#227):
	// it has no Stackstead label, and Docker cannot add one.
	Adopted bool `json:"adopted,omitempty"`
}

// DesiredService is one service as it should run. Brain -> helper.
type DesiredService struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	Command      []string          `json:"command,omitempty"`
	Entrypoint   []string          `json:"entrypoint,omitempty"`   // replaces the image's (#589)
	NoEntrypoint bool              `json:"noEntrypoint,omitempty"` // clears the image's
	Env          map[string]string `json:"env,omitempty"`
	Files        []File            `json:"files,omitempty"`
	Volumes      []Mount           `json:"volumes,omitempty"`
	// DropFolders are the image's kept folders whose anonymous volume goes
	// with an old copy: those set to Don't keep, and those covered by a
	// part volume inside them (#227). An old copy whose every anonymous
	// volume is at one of these, and adopted by no part, is removed with
	// them.
	DropFolders []string `json:"dropFolders,omitempty"`
	// KeepVolumes are anonymous volumes this part adopted before and no
	// longer mounts (Don't keep, #227): a copy holding one is never removed
	// with its anonymous volumes.
	KeepVolumes []string          `json:"keepVolumes,omitempty"`
	Ports       []PublishedPort   `json:"ports,omitempty"`
	Network     string            `json:"network"`
	Aliases     []string          `json:"aliases,omitempty"`
	Replicas    int               `json:"replicas"`
	CPU         float64           `json:"cpu,omitempty"`         // cores; 0 is no limit
	MemoryBytes int64             `json:"memoryBytes,omitempty"` // 0 is no limit
	ShmBytes    int64             `json:"shmBytes,omitempty"`    // /dev/shm; 0 is Docker's 64 MB (#761)
	User        string            `json:"user,omitempty"`        // runs as this user, not the image's (#731)
	Health      HealthCheck       `json:"health"`
	StopGrace   time.Duration     `json:"stopGrace"`
	Labels      map[string]string `json:"labels,omitempty"`
	// ManagedDatabase says the service is a database part Stackstead itself
	// manages, so the helper may make things in it as a superuser (pgvector's
	// extension, #1494). It is left out of SpecHash, so it changes no version.
	ManagedDatabase bool   `json:"managedDatabase,omitempty"`
	OneCopyAtATime  bool   `json:"oneCopyAtATime,omitempty"`
	Schedule        string `json:"schedule,omitempty"` // 5-field cron; set means a scheduled job
	// Preview: a pull request's preview (#1306). It runs only on its
	// preview network behind the helper's walls, with PreviewPids
	// processes, PreviewResolvers and no published port; the helper
	// refuses to run it otherwise.
	Preview bool `json:"preview,omitempty"`
	// PreviewBuilder is the helper's own preview builder (#1306): on a
	// walled preview network, with the pinned resolvers, privileged as the
	// app builder is. Never sent: only the helper sets it.
	PreviewBuilder bool `json:"-"`
	// Auth lets the helper download the image again while healing, with the
	// brain unreachable. It is not part of the spec hash.
	Auth *RegistryAuth `json:"auth,omitempty"`
}

// SpecHash names one version of a service: 8 hex characters of a SHA-256
// over everything that changes how a copy runs. The number of copies and the
// registry login are left out, so scaling or a new token keeps the version.
func SpecHash(s DesiredService) string {
	s.Replicas = 0
	s.Auth = nil
	s.ManagedDatabase = false
	b, _ := json.Marshal(s) // map keys are sorted, so the hash is stable
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:4])
}

// ShortID is the last n hex characters of an id, without dashes. The end of
// a UUIDv7 is random; its start is a timestamp that changes only about once a
// minute, so ids made close together would share it.
func ShortID(id string, n int) string {
	id = strings.ReplaceAll(id, "-", "")
	if len(id) > n {
		id = id[len(id)-n:]
	}
	return id
}

func shortID(id string) string { return ShortID(id, 8) }

// UpstreamAlias is the network name every copy of this version of s answers
// to. Proxy routes point at it, so copies the helper starts while healing are
// reached without a new route.
func UpstreamAlias(s DesiredService) string {
	return "ss-" + shortID(s.ID) + "-" + SpecHash(s)
}

// ContainerName names copy n of this version of s: ss-<service>-<version>-<n>.
func ContainerName(s DesiredService, n int) string {
	return UpstreamAlias(s) + "-" + strconv.Itoa(n)
}

// ParseContainerName reads the version hash and copy number from a name
// made by ContainerName.
func ParseContainerName(name string) (hash string, n int, ok bool) {
	parts := strings.Split(name, "-")
	if len(parts) != 4 || parts[0] != "ss" || len(parts[2]) != 8 {
		return "", 0, false
	}
	n, err := strconv.Atoi(parts[3])
	if err != nil || n < 1 {
		return "", 0, false
	}
	return parts[2], n, true
}

// File is a variable mounted as a file inside the container.
type File struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
	Mode    uint32 `json:"mode"`
}

// Mount puts a volume at a path inside the container.
type Mount struct {
	Volume   string `json:"volume"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly,omitempty"` // #730
	Adopted  bool   `json:"adopted,omitempty"`  // #227: see Volume.Adopted
}

// PublishedPort opens a raw port on the server (for example SFTP on 2222).
type PublishedPort struct {
	Host      int    `json:"host"`
	Container int    `json:"container"`
	Proto     string `json:"proto"` // tcp or udp
}

// HealthCheck says how to tell a new copy is ready.
type HealthCheck struct {
	Kind    string        `json:"kind"` // http, tcp, exec, image or stays-up
	Path    string        `json:"path,omitempty"`
	Port    int           `json:"port,omitempty"`
	Command []string      `json:"command,omitempty"`
	Timeout time.Duration `json:"timeout,omitempty"`
}

// ProxyConfig is the web proxy's whole configuration on one server.
type ProxyConfig struct {
	Routes            []Route      `json:"routes"`
	Certs             []CertBundle `json:"certs,omitempty"`
	DashboardUpstream string       `json:"dashboardUpstream,omitempty"` // set on the control server's own machine
	DashboardHosts    []string     `json:"dashboardHosts,omitempty"`    // the dashboard's addresses there
}

// Route sends requests for some hosts to some upstreams.
type Route struct {
	ServiceID   string     `json:"serviceId,omitempty"` // whose site this is, for its figures
	Hosts       []string   `json:"hosts"`
	Upstreams   []string   `json:"upstreams"` // container:port on the environment network
	ForceHTTPS  bool       `json:"forceHttps,omitempty"`
	WWWRedirect bool       `json:"wwwRedirect,omitempty"`
	BasicAuth   *BasicAuth `json:"basicAuth,omitempty"`
	PathPrefix  string     `json:"pathPrefix,omitempty"`
	// MaxBodyBytes limits a request's body (uploads); 0 is the standard
	// 100 MB. An older brain sends none.
	MaxBodyBytes int64 `json:"maxBodyBytes,omitempty"`
	// RedirectTo, when set, is the app's main address (a host name, nothing
	// else): the route answers every request with a permanent redirect to
	// https://RedirectTo plus the path and query asked for, instead of the
	// app (#1089, #1161). The control server takes it only from the app's own
	// addresses. Upstreams are still sent, so an older helper, which does not
	// know this field, serves the app there instead; BasicAuth is sent with
	// them, so that helper asks for the app's password first (#1174). A
	// helper that knows this field answers the redirect without it.
	RedirectTo string `json:"redirectTo,omitempty"`
	// NoIndex asks search engines not to index anything the route answers
	// (X-Robots-Tag: noindex): a pull request's preview (#1306). An older
	// helper does not know it; the preview's password still holds there.
	NoIndex bool `json:"noIndex,omitempty"`
	// Forward, when set, sends the route's requests to another server
	// instead of Upstreams: the server an app moved from forwards its
	// addresses to the one it moved to (#546). An older helper does not
	// know it; a move refuses to start unless the helper it leaves says
	// it does (HelperCaps.MoveForward).
	Forward *RouteForward `json:"forward,omitempty"`
}

// RouteForward is where a forwarded route goes. Requests on HTTPS go to
// HTTPS, over TLS checked against CAPEM (Stackstead's own certificate
// authority) for ServerName, not the visitor's host, so the leg does not
// wait for the other server's public certificate; the visitor's Host is
// kept. Requests on plain HTTP go to HTTP as they are, so the other server
// answers certificate challenges for the host while DNS still points here.
type RouteForward struct {
	HTTPS      string `json:"https"` // address:port
	HTTP       string `json:"http"`  // address:port
	ServerName string `json:"serverName"`
	CAPEM      string `json:"caPem"`
}

// BasicAuth asks for a username and password before the route.
type BasicAuth struct {
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash"` // bcrypt
}

// CertBundle is a certificate the brain obtained (DNS-01) for the proxy to use.
type CertBundle struct {
	Hosts   []string `json:"hosts"`
	CertPEM []byte   `json:"certPem"`
	KeyPEM  []byte   `json:"keyPem"`
}

// RegistryAuth signs in to a private image registry for a pull.
type RegistryAuth struct {
	Server   string `json:"server"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// Actual is what the server really runs. Helper -> brain.
type Actual struct {
	Revision     int64           `json:"revision"` // the desired revision the helper last applied
	Services     []ActualService `json:"services"`
	ProxyOK      bool            `json:"proxyOk"`
	CaddyVersion string          `json:"caddyVersion,omitempty"`
	Certs        []CertState     `json:"certs,omitempty"`
	// CacheUsedBytes is the disk the build cache fills now.
	CacheUsedBytes int64 `json:"cacheUsedBytes,omitempty"`
	// WAL is how each database that keeps every change sends it.
	WAL []WALState `json:"wal,omitempty"`
	// SFTP is how each volume's SFTP the desired state lists is doing (#815).
	SFTP []SFTPState `json:"sftp,omitempty"`
	// MoveDamaged is why the helper holds a damaged move record now, or ""
	// (#1527 item 3): sent with every report, so the server's page clears it
	// once someone runs "move end", not only when the helper reconnects.
	MoveDamaged string `json:"moveDamaged,omitempty"`
}

// ActualService lists one service's containers.
type ActualService struct {
	ID         string           `json:"id"`
	Containers []ContainerState `json:"containers"`
}

// ContainerState is one running (or stopped) copy.
type ContainerState struct {
	Name      string `json:"name"`
	ServiceID string `json:"serviceId,omitempty"`
	Image     string `json:"image"`
	State     string `json:"state"`            // running, exited, restarting...
	Health    string `json:"health,omitempty"` // healthy, unhealthy, starting
	// HealthOutput is the last failing health check's first line, at most
	// 200 characters (HealthLine), sent only while unhealthy (#1340).
	HealthOutput string    `json:"healthOutput,omitempty"`
	StartedAt    time.Time `json:"startedAt"`
	// CreatedAt is when Docker made the copy; a restart keeps it. The helper's
	// own, not sent.
	CreatedAt   time.Time `json:"-"`
	Restarts    int       `json:"restarts"`
	ExitCode    int       `json:"exitCode,omitempty"` // the last exit's code
	CPUPercent  float64   `json:"cpuPercent"`
	MemoryBytes int64     `json:"memoryBytes"`
	// UsageUnknown says the numbers above were not read in time: they are not zeros (#1953).
	UsageUnknown bool  `json:"usageUnknown,omitempty"`
	ListensOn    []int `json:"listensOn,omitempty"` // TCP ports the process opened
	// AnonVolumes are the copy's anonymous volumes and where each is
	// mounted, so its data keeps its owner after the copy is removed (#227).
	AnonVolumes []AnonMount `json:"anonVolumes,omitempty"`
}

// AnonMount is an anonymous volume (Docker's random 64-character name) and
// the folder a container mounts it at (#227).
type AnonMount struct {
	Folder string `json:"folder"`
	Volume string `json:"volume"`
}

// IsAnonVolume reports whether a volume name is one Docker made up for a
// folder nobody named: 64 lowercase hexadecimal characters.
func IsAnonVolume(name string) bool {
	if len(name) != 64 {
		return false
	}
	for _, c := range name {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ContainerStats is one reading of a copy's use: CPU as a share of the whole
// server, memory and its limit, and byte totals since the copy started.
type ContainerStats struct {
	CPUPct         float64
	MemBytes       int64
	MemLimitBytes  int64
	NetRxBytes     uint64
	NetTxBytes     uint64
	DiskReadBytes  uint64
	DiskWriteBytes uint64
}

// CertState is a certificate's state in the proxy.
type CertState struct {
	Host      string    `json:"host"`
	Issuer    string    `json:"issuer,omitempty"`
	NotAfter  time.Time `json:"notAfter,omitzero"`   // none: no certificate
	LastError string    `json:"lastError,omitempty"` // why there is none; empty while it is being issued
}

// JobKind names a deploy step.
type JobKind string

// Deploy steps, in the order a deploy runs them. The switch itself happens
// through a Desired push; its job confirms the proxy took the new upstreams.
const (
	JobPull    JobKind = "pull"
	JobRelease JobKind = "release"
	JobStart   JobKind = "start"
	JobHealth  JobKind = "health"
	JobSwitch  JobKind = "switch"
	JobStop    JobKind = "stop"
)

// JobRestart restarts the running copies of a service, one at a time, as the
// helper's saved desired state has them: same version, same settings, same
// container (its files are kept). Only Service.ID is read. Older helpers
// answer that they do not know the step.
const JobRestart JobKind = "restart"

// Searching a service's kept output on the server that ran it.
const (
	JobLogSearch JobKind = "logSearch"
	JobLogAround JobKind = "logAround"
)

// Searching the helper's own log (#880), kept on its server beside the apps'
// output; Logs.ServiceID is not read. The helper answers these even when
// Docker is not available, which is when its log matters most. Older
// helpers answer that they do not know the step.
const (
	JobOwnLogSearch JobKind = "ownLogSearch"
	JobOwnLogAround JobKind = "ownLogAround"
)

// Job is one deploy step for one service. Brain -> helper.
type Job struct {
	ID      string         `json:"id"`
	Kind    JobKind        `json:"kind"`
	Service DesiredService `json:"service"`
	Auth    *RegistryAuth  `json:"auth,omitempty"`
	Old     []string       `json:"old,omitempty"` // containers being replaced
	Timeout time.Duration  `json:"timeout"`
	// AfterRevision makes a stop wait until the helper has applied this
	// desired revision (the switch that moves the routes), so old copies never
	// stop while the web proxy still sends them requests. Older helpers
	// ignore it.
	AfterRevision int64 `json:"afterRevision,omitempty"`
	// Build is the image a JobBuild builds.
	Build *BuildJob `json:"build,omitempty"`
	// Copy is the image a JobImageExport sends or a JobImageImport takes,
	// as binary frames on Stream.
	Copy   *ImageCopy `json:"copy,omitempty"`
	Stream uint32     `json:"stream,omitempty"`
	// Snapshot and Restore are a database snapshot to take or restore.
	Snapshot *SnapshotJob `json:"snapshot,omitempty"`
	Restore  *RestoreJob  `json:"restore,omitempty"`
	// Target is the job a JobCancel stops.
	Target string `json:"target,omitempty"`
	// Backup is what a backup job (proto/backup.go) needs.
	Backup *BackupJob `json:"backup,omitempty"`
	// Logs is what a log search or around job looks for.
	Logs *LogQuery `json:"logs,omitempty"`
	// Import is what a job of a move from Dokploy needs (proto/import.go).
	Import *ImportJob `json:"import,omitempty"`
	// RedisPersist readies a Redis for new persistence (proto/redis.go).
	RedisPersist *RedisPersistJob `json:"redisPersist,omitempty"`
	// ClickHouseLogs is about a ClickHouse's own logs (proto/clickhouselogs.go).
	ClickHouseLogs *ClickHouseLogsJob `json:"clickHouseLogs,omitempty"`
	// DBQuery is a look inside a database (proto/dbquery.go).
	DBQuery *DBQueryJob `json:"dbQuery,omitempty"`
	// DBMove is a database moved to a new major version (proto/dbmove.go).
	DBMove *DBMoveJob `json:"dbMove,omitempty"`
	// MySQLImport looks at or moves an existing MariaDB/MySQL's data
	// into a managed part (proto/mysqlimport.go).
	MySQLImport *MySQLImportJob `json:"mysqlImport,omitempty"`
	// DBUser makes, removes or proves an app's database user (proto/dbuser.go).
	DBUser *DBUserJob `json:"dbUser,omitempty"`
	// DBMake is another database made in a PostgreSQL part (proto/dbuser.go).
	DBMake *DBMakeJob `json:"dbMake,omitempty"`
	// MoveCheck is the look inside before a move (proto/move.go).
	MoveCheck *MoveCheckJob `json:"moveCheck,omitempty"`
	// MoveQuiet is a move's quiet time on the server it leaves (proto/move.go).
	MoveQuiet *MoveQuietJob `json:"moveQuiet,omitempty"`
	// Files is one operation on a volume (proto/files.go).
	Files *FilesJob `json:"files,omitempty"`
	// DiskClear is the images a JobDiskClear removes (proto/disk.go).
	DiskClear *DiskClear `json:"diskClear,omitempty"`
	// VolumeImages are images whose kept folders a JobVolumeList reads;
	// VolumeRemove is what a JobVolumeRemoveUnused removes (proto/volumes.go).
	VolumeImages []string     `json:"volumeImages,omitempty"`
	VolumeRemove []VolumeSeen `json:"volumeRemove,omitempty"`
}

// JobResult is a step's outcome. Helper -> brain.
type JobResult struct {
	ID         string   `json:"id"`
	OK         bool     `json:"ok"`
	Step       string   `json:"step"`
	Message    string   `json:"message,omitempty"`
	Detail     string   `json:"detail,omitempty"`
	Output     string   `json:"output,omitempty"`
	Containers []string `json:"containers,omitempty"` // containers the step started
	FreedBytes int64    `json:"freedBytes,omitempty"` // disk a clean-up gave back
	Digest     string   `json:"digest,omitempty"`     // the image a build made, by its ID
	// Files is what a JobFiles found or did (proto/files.go).
	Files *FilesResult `json:"files,omitempty"`
	// Layers are the chain IDs of the layers the server has, when a JobImage
	// found the image missing: what a copy to it can leave out.
	Layers []string `json:"layers,omitempty"`
	Sent   int64    `json:"sent,omitempty"` // bytes a JobImageExport sent
	// Snapshot is the snapshot a JobSnapshot took; TooBig and SizeBytes say
	// the database was over the size a snapshot is taken for.
	Snapshot  *Snapshot `json:"snapshot,omitempty"`
	TooBig    bool      `json:"tooBig,omitempty"`
	SizeBytes int64     `json:"sizeBytes,omitempty"`
	// Backup is what a backup job reports.
	Backup *BackupResult `json:"backup,omitempty"`
	// Logs is what a log search or around job found.
	Logs *LogPage `json:"logs,omitempty"`
	// Import is what a job of a move from Dokploy reports.
	Import *ImportResult `json:"import,omitempty"`
	// DBQuery is what a look inside a database found.
	DBQuery *DBQueryResult `json:"dbQuery,omitempty"`
	// ClickHouseLogs is a JobClickHouseLogs's answer.
	ClickHouseLogs *ClickHouseLogsResult `json:"clickHouseLogs,omitempty"`
	// DBUser is a JobDBUser's answer.
	DBUser *DBUserResult `json:"dbUser,omitempty"`
	// MySQLImport is what a JobMySQLImport found or did.
	MySQLImport *MySQLImportResult `json:"mysqlImport,omitempty"`
	// MoveCheck is what a JobMoveCheck found (proto/move.go).
	MoveCheck *MoveCheckResult `json:"moveCheck,omitempty"`
	// MoveQuiet is a JobMoveQuiet's answer (proto/move.go).
	MoveQuiet *MoveQuietResult `json:"moveQuiet,omitempty"`
	// Disk is what a JobDiskReport found; Cleared is what a JobDiskClear did.
	Disk    *DiskReport  `json:"disk,omitempty"`
	Cleared *DiskCleared `json:"cleared,omitempty"`
	// ImageFolders, VolumeList and VolumesRemoved answer the volume jobs
	// (proto/volumes.go).
	ImageFolders   *ImageFolders   `json:"imageFolders,omitempty"`
	VolumeList     *VolumeList     `json:"volumeList,omitempty"`
	VolumesRemoved []VolumeRemoved `json:"volumesRemoved,omitempty"`
}

// JobRun is one finished run of a scheduled job. Helper -> brain.
type JobRun struct {
	ServiceID  string    `json:"serviceId"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	ExitCode   int       `json:"exitCode"`
	Outcome    string    `json:"outcome"` // succeeded, failed, skipped or timed out
	Output     string    `json:"output"`  // at most JobRunOutputMax bytes
}

// Scheduled run outcomes.
const (
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunSkipped   = "skipped"
	RunTimedOut  = "timed out"
)

// JobRunOutputMax caps a scheduled run's output (64 KiB).
const JobRunOutputMax = 64 << 10

// LogsSubscribe asks the helper to stream a service's output from Since. Brain -> helper.
type LogsSubscribe struct {
	ServiceID string    `json:"serviceId"`
	Since     time.Time `json:"since"`
}

// LogsUnsubscribe stops a service's output stream. Brain -> helper.
type LogsUnsubscribe struct {
	ServiceID string `json:"serviceId"`
}

// LogLines carries new output lines. Helper -> brain.
type LogLines struct {
	ServiceID string    `json:"serviceId"`
	Lines     []LogLine `json:"lines"`
}

// LogLine is one line a container wrote.
type LogLine struct {
	At        time.Time `json:"at"`
	Stream    string    `json:"stream"` // stdout or stderr
	Text      string    `json:"text"`
	Container string    `json:"container"`
	// Level is a guess from what the line says and its words: debug, info,
	// warn or error. Empty from a helper that predates levels (the control
	// server fills it in).
	Level string `json:"level,omitempty"`
	// Cursor finds a kept line again (search results only).
	Cursor string `json:"cursor,omitempty"`
	// ServiceID is set on multi-part search results so the line names its part.
	ServiceID string `json:"serviceId,omitempty"`
}

// LogBucket is matches (and errors among them) in one slice of a search range.
type LogBucket struct {
	At      time.Time `json:"at"`
	Matches int       `json:"matches"`
	Errors  int       `json:"errors"`
}

// LogCountByPart is how many matching lines a part contributed to a search.
type LogCountByPart struct {
	ServiceID string    `json:"serviceId"`
	Errors    int       `json:"errors"`
	Warnings  int       `json:"warnings"`
	Matches   int       `json:"matches"`
	NewestAt  time.Time `json:"newestAt,omitempty"`
}

// LogQuery asks a helper for a service's kept output. Brain -> helper.
type LogQuery struct {
	ServiceID string    `json:"serviceId"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Text      string    `json:"text,omitempty"`     // matched as plain text, whatever its case
	Level     string    `json:"level,omitempty"`    // only this level: debug, info, warn or error
	MinLevel  string    `json:"minLevel,omitempty"` // this level and above (warn means warn and error)
	Cursor    string    `json:"cursor,omitempty"`   // continue below this line
	Limit     int       `json:"limit,omitempty"`    // at most 500
	Around    string    `json:"around,omitempty"`   // a line's cursor, for JobLogAround
	// Buckets is how many time slices to count over [From, To); 0 means none.
	Buckets int `json:"buckets,omitempty"`
	// CountParts asks for Counts (and NewestAt) without buckets. Find anything
	// uses this with Buckets 0.
	CountParts bool `json:"countParts,omitempty"`
}

// LogPage is one page of kept output, newest first (oldest first around a
// line). Helper -> brain.
type LogPage struct {
	Lines []LogLine `json:"lines"`
	Next  string    `json:"next,omitempty"` // the cursor for the next, older page
	// Partial says the search stopped at its time limit; everything after
	// ReadUntil was searched.
	Partial   bool      `json:"partial,omitempty"`
	ReadUntil time.Time `json:"readUntil,omitempty"`
	// Buckets is filled when Buckets > 0; Counts when Buckets > 0 or CountParts.
	Buckets []LogBucket      `json:"buckets,omitempty"`
	Counts  []LogCountByPart `json:"counts,omitempty"`
	// Writer names whose own log a page is from ("helper", "control"); a
	// page of app output leaves it empty, and so does a helper of 1.6.1's
	// first builds, which kept its own log where the control server's was
	// (#1259).
	Writer string `json:"writer,omitempty"`
}

// TunnelOpen asks the helper to connect a stream to a database's port. Brain -> helper.
type TunnelOpen struct {
	StreamID  uint32 `json:"streamId"`
	ServiceID string `json:"serviceId"`
	Port      int    `json:"port"`
	// Window turns on flow control (#100): the helper sends at most this many
	// unacknowledged bytes and acknowledges what it writes to the database.
	// Zero (an older control server) means none.
	Window int `json:"window,omitempty"`
}

// TunnelAck says Bytes of a stream were consumed (each frame counted by
// FrameCost), giving the sender that
// much credit back. A helper sends one with no bytes right after it reaches
// the database, to say it keeps to the window. Either side. Files downloads
// use it too, on their stream ids (#1078, FilesWindow).
type TunnelAck struct {
	StreamID uint32 `json:"streamId"`
	Bytes    int    `json:"bytes,omitempty"`
}

// TunnelClose ends a stream. Either side.
type TunnelClose struct {
	StreamID uint32 `json:"streamId"`
	Reason   string `json:"reason,omitempty"`
}

// Update asks the helper to install another version of itself. Brain -> helper.
type Update struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

// UpdateResult reports how an update went. Helper -> brain.
type UpdateResult struct {
	Version string `json:"version"`
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	// Held: the helper keeps its version for now (a move holds the server,
	// #1408 item 6); the update is tried again later, not counted as failed.
	Held bool `json:"held,omitempty"`
}

// ErrShortFrame means a binary frame is too short to hold a stream id.
var ErrShortFrame = errors.New("proto: binary frame shorter than its stream id")

// EncodeFrame builds a binary WebSocket frame for tunnel bytes: the stream id
// as 4 big-endian bytes, then the payload.
func EncodeFrame(id uint32, p []byte) []byte {
	b := make([]byte, 4+len(p))
	binary.BigEndian.PutUint32(b, id)
	copy(b[4:], p)
	return b
}

// DecodeFrame splits a binary frame into its stream id and payload. The
// payload shares b's memory.
func DecodeFrame(b []byte) (uint32, []byte, error) {
	if len(b) < 4 {
		return 0, nil, ErrShortFrame
	}
	return binary.BigEndian.Uint32(b), b[4:], nil
}

// HealthLine is what a health check's output may say about it (#1340): its
// first line that is not blank, trimmed, at most 200 characters. Never the
// rest, which can be log lines. A line cut short ends with LineCutMark, so
// a secret cut in two still has its start hidden (variables.MaskValues,
// #1126); a line that already ends so is not cut again.
func HealthLine(out string) string {
	for line := range strings.Lines(out) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if body, ok := strings.CutSuffix(line, strings.TrimSpace(LineCutMark)); ok && len([]rune(strings.TrimSpace(body))) <= 200 {
			return strings.TrimSpace(body) + LineCutMark
		}
		if r := []rune(line); len(r) > 200 {
			line = string(r[:200]) + LineCutMark
		}
		return line
	}
	return ""
}

// DockerDown is what the helper sends in place of its report when Docker
// answered a listing with an error, at once, as a stopped dockerd does: the
// helper is fine, Docker is not (#1961). Error is Docker's own words.
type DockerDown struct {
	Error string `json:"error"`
}
