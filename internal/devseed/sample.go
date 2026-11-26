// The sample installation: the data the dev seed loads, in the shape of
// redesign/v6/data.js (the drawing's sample data). Names, parts and variable
// names are the owner's real projects (redesign/real-inventory.md); servers,
// addresses, numbers and times are sample values.
package devseed

import "time"

// Workspace is the sample workspace and its owner.
const (
	workspaceName = "Krafty Sprouts Media"
	ownerEmail    = "kingsley@kraftysprouts.example"
)

// sampleServer is one server, as its helper would introduce itself.
type sampleServer struct {
	name, hostname, arch string
	cpus                 int
	ramMB, diskGB        int
	diskUsedGB           float64
	cpuPct               float64
	netMBps              float64
}

var sampleServers = []sampleServer{
	{name: "apps-01", hostname: "apps-01", arch: "amd64", cpus: 8, ramMB: 16384, diskGB: 160, diskUsedGB: 129.6, cpuPct: 23, netMBps: 6.1},
	{name: "apps-02", hostname: "apps-02", arch: "amd64", cpus: 4, ramMB: 8192, diskGB: 160, diskUsedGB: 71.2, cpuPct: 31, netMBps: 3.4},
	{name: "test-01", hostname: "test-01", arch: "amd64", cpus: 1, ramMB: 1024, diskGB: 25, diskUsedGB: 3.1, cpuPct: 2, netMBps: 0.1},
}

// Part kinds. A "managed" part is a database Stackstead runs (database.create);
// the others are apps from an image (service.create).
const (
	kindApp     = "app"
	kindManaged = "managed"
)

// samplePart is one part of an app.
type samplePart struct {
	name  string // the service name: lowercase, unique in the app
	kind  string // kindApp or kindManaged
	image string // for kindApp
	tag   string
	// engine and version are for kindManaged: postgres or redis.
	engine, version string
	port            int
	public          bool
	copies          int
	memMB           int
	reaches         []string // names of managed parts to link to
}

// sampleVar is one variable the person set.
type sampleVar struct {
	name, value string
	secret      bool
}

// sampleApp is one app: a project with a production environment.
type sampleApp struct {
	name    string
	what    string // the app's "what" line, as in the drawing
	server  string
	address string
	parts   []samplePart
	vars    []sampleVar
}

// managed says whether the named part is a database Stackstead runs.
func (a sampleApp) managed(part string) bool {
	for _, p := range a.parts {
		if p.name == part {
			return p.kind == kindManaged
		}
	}
	return false
}

func web(name, image string, port, mem int, reaches ...string) samplePart {
	return samplePart{name: name, kind: kindApp, image: image, tag: "latest", port: port, public: true, copies: 1, memMB: mem, reaches: reaches}
}

func worker(name, image string, mem int, reaches ...string) samplePart {
	return samplePart{name: name, kind: kindApp, image: image, tag: "latest", copies: 1, memMB: mem, reaches: reaches}
}

func pg(name, version string, mem int) samplePart {
	return samplePart{name: name, kind: kindManaged, engine: "postgres", version: version, memMB: mem}
}

func redis(name string, mem int) samplePart {
	return samplePart{name: name, kind: kindManaged, engine: "redis", version: "8", memMB: mem}
}

const ghcr = "ghcr.io/krafty-sprouts-media-llc/"

var sampleApps = []sampleApp{
	{
		name: "Telema", what: "Project workspace: tasks and keywords", server: "apps-01", address: "telema.kraftysprouts.app",
		parts: []samplePart{
			func() samplePart { p := web("web", ghcr+"telema", 3000, 512, "pg", "redis"); p.copies = 2; return p }(),
			worker("worker", ghcr+"telema", 512, "pg", "redis"),
			pg("pg", "18", 512), redis("redis", 128),
		},
		vars: []sampleVar{
			{"GOOGLE_CLIENT_ID", "58213-telema.apps.googleusercontent.com", false},
			{"GOOGLE_CLIENT_SECRET", "dev-sample-not-a-real-secret", true},
			{"S3_ENDPOINT", "https://account.r2.cloudflarestorage.com", false},
			{"S3_BUCKET", "telema-files", false},
			{"S3_ACCESS_KEY_ID", "dev-sample-key-id", true},
			{"S3_SECRET_ACCESS_KEY", "dev-sample-not-a-real-secret", true},
			{"LOG_LEVEL", "info", false},
			{"QUEUE_CONCURRENCY", "4", false},
			{"ZEPTOMAIL_TOKEN", "", true},
		},
	},
	{
		name: "Bingegy", what: "TV and movie tracker", server: "apps-01", address: "bingegy.com",
		parts: []samplePart{
			web("web", ghcr+"bingegy", 3000, 768, "pg", "redis", "search"),
			pg("pg", "18", 1024), redis("redis", 128),
			{name: "search", kind: kindApp, image: "getmeili/meilisearch", tag: "v1.12", port: 7700, copies: 1, memMB: 512},
		},
	},
	{
		name: "Beleteye", what: "Web app with background jobs", server: "apps-01", address: "beleteye.com",
		parts: []samplePart{
			web("web", ghcr+"beleteye", 3000, 512, "pg", "redis"),
			worker("worker", ghcr+"beleteye", 384, "pg", "redis"),
			pg("pg", "18", 512), redis("redis", 128),
		},
	},
	{
		name: "Teme", what: "Laravel CMS with a React admin", server: "apps-01", address: "temecms.com",
		parts: []samplePart{
			web("web", ghcr+"temecms", 8080, 512, "pg", "analytics", "cache"),
			{name: "ofelia", kind: kindApp, image: "mcuadros/ofelia", tag: "latest", copies: 1, memMB: 64},
			pg("pg", "18", 512), pg("analytics", "18", 256), redis("cache", 128),
		},
	},
	{
		name: "almanica", what: `US seasonal "near me" reference`, server: "apps-01", address: "almanica.com",
		parts: []samplePart{web("web", ghcr+"almanica", 3000, 384)},
	},
	{
		name: "Biribo", what: "Internal finance and BI", server: "apps-01", address: "biribo.kraftysprouts.app",
		parts: []samplePart{web("web", ghcr+"biribo", 3000, 512, "pg"), pg("pg", "17", 512)},
	},
	{
		name: "Searchtura", what: "Search tool", server: "apps-01", address: "searchtura.com",
		parts: []samplePart{
			{name: "nginx", kind: kindApp, image: "nginx", tag: "1.27-alpine", port: 80, public: true, copies: 1, memMB: 64},
			{name: "app", kind: kindApp, image: "ghcr.io/iamkingsleyf/searchtura", tag: "latest", port: 3000, copies: 1, memMB: 256},
		},
	},
	{
		name: "Pinney", what: "App with a worker", server: "apps-01", address: "pinney.app",
		parts: []samplePart{web("web", ghcr+"pinney", 3000, 384, "pg"), worker("worker", ghcr+"pinney", 256, "pg"), pg("pg", "17", 512)},
	},
	{
		name: "Countlytics", what: "Analytics for publishers, no cookies", server: "apps-02", address: "countlytics.com",
		parts: []samplePart{
			web("web", ghcr+"countlytics", 3000, 768, "pg", "ch"),
			{name: "ch", kind: kindApp, image: "clickhouse/clickhouse-server", tag: "25.3", port: 8123, copies: 1, memMB: 2048},
			pg("pg", "18", 1024),
		},
	},
	{
		name: "biobele", what: "One article in; graphics, posts, videos out", server: "apps-02", address: "biobele.com",
		parts: []samplePart{
			web("web", ghcr+"biobele", 3000, 512, "pg"),
			worker("light", ghcr+"biobele", 512, "pg"),
			worker("media", ghcr+"biobele", 1536, "pg"),
			pg("pg", "18", 512),
		},
	},
	{
		// An app from a ready-made image, not a repository (gap 3, 2026-11-24).
		name: "Uptime Kuma", what: "Status checks for the team, from a ready-made image", server: "apps-02", address: "status.kraftysprouts.app",
		parts: []samplePart{web("web", "louislam/uptime-kuma", 3001, 256)},
	},
}

// sampleDeploy is one release in the history.
type sampleDeploy struct {
	app, status, commit, msg, by string
	ago, took                    time.Duration
	failedStep                   string
}

const (
	minute = time.Minute
	hour   = time.Hour
	day    = 24 * time.Hour
)

var sampleDeploys = []sampleDeploy{
	{app: "biobele", status: "running", commit: "f3a90c1", msg: "Podcast intros in two voices", by: "push", ago: 52 * time.Second},
	{app: "Beleteye", status: "failed", commit: "4c1e7b2", msg: "Weekly digest emails", by: "push", ago: 26 * minute, took: 74 * time.Second, failedStep: "build"},
	{app: "Telema", status: "succeeded", commit: "a41c9e2", msg: "Add keyword clusters", by: "you", ago: 132 * minute, took: 161 * time.Second},
	{app: "Countlytics", status: "succeeded", commit: "0c7d4aa", msg: "Group referrers by domain", by: "push", ago: 186 * minute, took: 96 * time.Second},
	{app: "Beleteye", status: "succeeded", commit: "9be03f1", msg: "Faster dashboard load", by: "push", ago: 9 * hour, took: 88 * time.Second},
	{app: "Bingegy", status: "succeeded", commit: "e19f03b", msg: "Watchlist sync with Trakt", by: "push", ago: 22 * hour, took: 132 * time.Second},
	{app: "Telema", status: "succeeded", commit: "9be03f2", msg: "Faster keyword search", by: "you", ago: 26 * hour, took: 158 * time.Second},
	{app: "Teme", status: "succeeded", commit: "91ab77e", msg: "Theme support in the editor", by: "push", ago: 34 * hour, took: 143 * time.Second},
	{app: "almanica", status: "succeeded", commit: "b8e6f12", msg: "Winter pages for 2026", by: "push", ago: 2 * day, took: 61 * time.Second},
	{app: "Telema", status: "succeeded", commit: "77d1a0c", msg: "Move uploads to Files", by: "push", ago: 3 * day, took: 185 * time.Second},
	{app: "Searchtura", status: "succeeded", commit: "c02de55", msg: "Better snippets", by: "push", ago: 4 * day, took: 52 * time.Second},
	{app: "Biribo", status: "succeeded", commit: "33f0c1d", msg: "Monthly P&L view", by: "you", ago: 5 * day, took: 77 * time.Second},
	{app: "Pinney", status: "succeeded", commit: "18ce4b0", msg: "Retry Anthropic calls", by: "push", ago: 6 * day, took: 69 * time.Second},
	{app: "Telema", status: "failed", commit: "c3e2b98", msg: "Bump Next.js to 16.3", by: "push", ago: 7 * day, took: 72 * time.Second, failedStep: "build"},
	{app: "biobele", status: "succeeded", commit: "2d7e911", msg: "Square video crops", by: "push", ago: 180 * hour, took: 204 * time.Second},
}
