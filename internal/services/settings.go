// Service settings: how an app runs (command, port, health check, copies,
// limits, graceful stop, volumes, published ports, schedule), with the
// defaults and limits the design pins, checked before anything is saved so
// nothing unsafe reaches a server.
package services

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Limits and defaults (design section 9).
const (
	DefaultStopGrace     = 30 * time.Second
	MaxStopGrace         = 60 * time.Minute
	DefaultHealthTimeout = 5 * time.Minute
	MaxHealthTimeout     = 60 * time.Minute
	MaxReplicas          = 20
	MaxShmBytes          = 16 << 30 // the most /dev/shm a part may have (#761)
	MaxMemoryBytes       = 4 << 40  // the most memory a part may be limited to (#1238)
)

// Duration is a time.Duration written as "30s" or "5m" in JSON. A plain
// number is read as seconds.
type Duration struct{ time.Duration }

// MarshalJSON writes the duration as text.
func (d Duration) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads "30s" or a number of seconds.
func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		v, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("%q is not a duration (use 30s, 5m or 1h)", s)
		}
		d.Duration = v
		return nil
	}
	var secs float64
	if err := json.Unmarshal(b, &secs); err != nil {
		return err
	}
	d.Duration = time.Duration(secs * float64(time.Second))
	return nil
}

// Health says how a new copy shows it is ready.
type Health struct {
	Kind    string   `json:"kind"` // http, tcp, exec, image or stays-up
	Path    string   `json:"path,omitempty"`
	Port    int      `json:"port,omitempty"`
	Command []string `json:"command,omitempty"`
	Timeout Duration `json:"timeout"`
}

// Volume keeps data at a path across deploys.
type Volume struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// ReadOnly mounts it read-only in this part: parts sharing a volume can
	// let one write and the rest only read (#730).
	ReadOnly bool `json:"readOnly,omitempty"`
	// Image says a deploy made or found it for a folder the image keeps
	// (ImageFolders, #227). Adopted says Name is an existing anonymous
	// volume the part took over as its own: Docker's name, used as it is.
	Image   bool `json:"image,omitempty"`
	Adopted bool `json:"adopted,omitempty"`
}

// ImageFolder is a folder the part's image keeps (a VOLUME line), as the
// last deploy found it (#227).
type ImageFolder struct {
	Path string `json:"path"`
	// Inside: a part volume is mounted inside it, so its anonymous volume
	// holds only that mount point, and goes with each old copy.
	Inside bool `json:"inside,omitempty"`
	// Keep gives the folder a volume of its own, reused by every deploy
	// (in Volumes, with Image set); false starts it empty in each copy.
	Keep bool `json:"keep"`
	// Ask is the deploy's question when the part ran here before and data
	// for the folder may be in one of these volumes; Use is the answer: a
	// volume's name, or "empty".
	Ask []AskVolume `json:"ask,omitempty"`
	Use string      `json:"use,omitempty"`
	// Was is the volume adopted for it before Don't keep: no longer
	// mounted, and never removed with an old copy.
	Was string `json:"was,omitempty"`
}

// AskVolume is one volume a deploy's question offers.
type AskVolume struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Guess   string    `json:"guess"`
	Changed time.Time `json:"changed,omitempty"`
	// Own: held back before as maybe this part's own data.
	Own bool `json:"own,omitempty"`
}

// clearSent empties each list that raw, settings sent in part, sets: read
// into the stored one, an entry would take what the one in its place had and
// it does not say (a volume the read-only of another, #2306).
func (s *Settings) clearSent(raw json.RawMessage) {
	var sent map[string]json.RawMessage
	if json.Unmarshal(raw, &sent) != nil {
		return // said by the read that follows
	}
	v := reflect.ValueOf(s).Elem()
	for i := range v.NumField() {
		if v.Field(i).Kind() != reflect.Slice {
			continue
		}
		name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		for key := range sent {
			if strings.EqualFold(key, name) {
				v.Field(i).SetZero()
			}
		}
	}
}

// KeepDeployFacts undoes what a person's settings say that only a deploy
// may say (#227): which volumes were made or adopted for a folder the image
// keeps (Image, Adopted), and which folders the image keeps and what a
// deploy asked about them (Path, Inside, Ask). A volume has the marks
// the same volume at the same path had before, whatever is sent, and no
// others; a folder keeps only the person's choices, Keep and Use. So nobody can mount
// a volume of their choosing by calling it adopted.
func (s *Settings) KeepDeployFacts(before Settings) {
	// Nobody chooses the key of the part's own deploy token: it stays while
	// the switch is on, and Check makes one when it is switched on.
	if s.SelfUpdate != nil {
		u := SelfUpdate{Variable: s.SelfUpdate.Variable}
		if before.SelfUpdate != nil {
			u.Key = before.SelfUpdate.Key
		}
		s.SelfUpdate = &u
	}
	for i := range s.Volumes {
		v := &s.Volumes[i]
		// Read before it is written: both may be one list.
		var was Volume
		if j := slices.IndexFunc(before.Volumes, func(b Volume) bool { return b.Name == v.Name && b.Path == v.Path }); j >= 0 {
			was = before.Volumes[j]
		}
		v.Image, v.Adopted = was.Image, was.Adopted
	}
	var folders []ImageFolder
	for _, b := range before.ImageFolders {
		f := b
		if i := slices.IndexFunc(s.ImageFolders, func(x ImageFolder) bool { return x.Path == b.Path }); i >= 0 {
			f.Keep, f.Use = s.ImageFolders[i].Keep, s.ImageFolders[i].Use
		}
		folders = append(folders, f)
	}
	s.ImageFolders = folders
}

// KeptImageFolders are the image's folders that keep their data: each has
// a volume of its own.
func (s Settings) KeptImageFolders() []string {
	var out []string
	for _, f := range s.ImageFolders {
		if f.Keep && !f.Inside {
			out = append(out, f.Path)
		}
	}
	return out
}

// KeepVolumes are the volumes adopted for folders now set to Don't keep.
func (s Settings) KeepVolumes() []string {
	var out []string
	for _, f := range s.ImageFolders {
		if f.Was != "" {
			out = append(out, f.Was)
		}
	}
	return out
}

// DropFolders are the image's folders whose anonymous volume goes with an
// old copy: Don't keep, and those a part volume is mounted inside.
func (s Settings) DropFolders() []string {
	var out []string
	for _, f := range s.ImageFolders {
		if f.Inside || !f.Keep {
			out = append(out, f.Path)
		}
	}
	return out
}

// Port is a raw port published on the server.
type Port struct {
	Host      int    `json:"host"`
	Container int    `json:"container"`
	Proto     string `json:"proto,omitempty"`
}

// Settings is how one app runs.
type Settings struct {
	// Entrypoint replaces the image's ENTRYPOINT when set; NoEntrypoint
	// clears it (Compose's entrypoint: ""), so Command runs on its own (#589).
	Entrypoint   []string `json:"entrypoint,omitempty"`
	NoEntrypoint bool     `json:"noEntrypoint,omitempty"`
	Command      []string `json:"command,omitempty"`
	Port         int      `json:"port,omitempty"`
	Health       Health   `json:"health"`
	Replicas     int      `json:"replicas"`
	CPU          float64  `json:"cpu,omitempty"`
	MemoryBytes  int64    `json:"memoryBytes,omitempty"`
	// ShmBytes is the size of /dev/shm, 0 for Docker's 64 MB: headless
	// Chrome needs more (#761).
	ShmBytes int64 `json:"shmBytes,omitempty"`
	// User runs the part as this user (a name or uid, with :group), not the
	// image's USER (#731).
	User           string   `json:"user,omitempty"`
	StopGrace      Duration `json:"stopGrace"`
	OneCopyAtATime bool     `json:"oneCopyAtATime,omitempty"`
	Volumes        []Volume `json:"volumes,omitempty"`
	// ImageFolders are the folders the image keeps that no part volume
	// covers, and what to do with each (#227).
	ImageFolders []ImageFolder `json:"imageFolders,omitempty"`
	Ports        []Port        `json:"ports,omitempty"`
	Schedule     string        `json:"schedule,omitempty"` // 5-field cron
	RequiredVars []string      `json:"requiredVars,omitempty"`
	// Aliases are extra names the service answers to on its environment's
	// network, besides its own: an imported service keeps its Dokploy name.
	Aliases []string `json:"aliases,omitempty"`
	// Paused holds a service stopped: it is left out of what its server
	// runs, so its containers are removed, until it is deployed unpaused.
	Paused bool `json:"paused,omitempty"`
	// Held marks a pause Stackstead made (an import, a conversion's kept
	// part, a Dokploy switch), not a person's Stop: the dashboard says
	// "held by Stackstead", not "stopped" (#1716). A Stop clears it.
	Held bool `json:"held,omitempty"`
	// Database holds a database's own settings (Phase 2 Task 16).
	Database json.RawMessage `json:"database,omitempty"`
	// FromVars are the settings an imported Compose file wrote with a
	// variable, each as written (FromMemory: "${VIDEO_WORKER_MEMORY:-3g}").
	// They are read from the part's variables at each deploy (Filled), so
	// the variable can be changed; the settings above hold their value with
	// none set (#1236).
	FromVars map[string]string `json:"fromVars,omitempty"`
	// FillCommand and FillEntrypoint say the command and the entrypoint are
	// an imported Compose file's, written with variables or $$: they are
	// kept as written and filled in from the part's variables at each
	// deploy, as Compose does, $$ becoming $ (#1427). A command changed by
	// hand is run as written.
	FillCommand    bool `json:"fillCommand,omitempty"`
	FillEntrypoint bool `json:"fillEntrypoint,omitempty"`
	// CommandLine and EntrypointLine are the command and entrypoint as the
	// file wrote them, when on one line: Compose fills the line in and then
	// splits it into words, so a reference holding spaces stays whole.
	CommandLine    string `json:"commandLine,omitempty"`
	EntrypointLine string `json:"entrypointLine,omitempty"`
	// WaitFor names the parts whose new copies must be healthy before this
	// part's start, when they deploy together (depends_on with condition:
	// service_healthy, #881).
	WaitFor []string `json:"waitFor,omitempty"`
	// SelfUpdate says this part updates its app: at each deploy it gets a
	// deploy token for the app and nothing else (#2473).
	SelfUpdate *SelfUpdate `json:"selfUpdate,omitempty"`
}

// SelfUpdateVariable is the variable a part that updates its app reads its
// deploy token from, when it names no other.
const SelfUpdateVariable = "STACKSTEAD_DEPLOY_TOKEN"

// ValidVariable says whether n can name an environment variable.
func ValidVariable(n string) bool { return varName.MatchString(n) }

// SelfUpdate is a part that updates its own app.
type SelfUpdate struct {
	// Variable is what the part reads the token from.
	Variable string `json:"variable"`
	// Key makes the token this part's own (internal/selfupdate): random, set
	// by Stackstead, new each time it is switched on. It is no secret by
	// itself: the token needs the control server's master key too.
	Key string `json:"key"`
}

// Defaults are the settings of a new app before anything is chosen.
func Defaults() Settings {
	return Settings{Replicas: 1, StopGrace: Duration{DefaultStopGrace}, Health: Health{Kind: "stays-up", Timeout: Duration{DefaultHealthTimeout}}}
}

// ParseSettings reads settings JSON over the defaults and checks them.
func ParseSettings(raw json.RawMessage) (Settings, error) {
	s := Defaults()
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &s); err != nil {
			return Settings{}, actions.Invalid("Some settings are not in the expected format: " + err.Error())
		}
	}
	s.KeepDeployFacts(Settings{}) // a new part has no deploy yet
	return s, s.Check()
}

var (
	varName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	volumeName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)
	maxWaitFor = 20
	aliasName  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// networkAlias is what an extra network name may be: a part's name, and
	// also underscores, which a Compose service may have and which Docker's
	// DNS answers to, so a renamed service's old name keeps working (#1919).
	networkAlias = regexp.MustCompile(`^[a-z0-9]([a-z0-9_-]{0,61}[a-z0-9])?$`)
	userName     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,31}(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,31})?$`)
)

// maxAliases is how many extra network names a service may have.
const maxAliases = 5

// ValidAlias says whether a may be one of a service's extra network names.
// It cannot start with ss-: those are Stackstead's own, for proxy routes.
func ValidAlias(a string) bool {
	return networkAlias.MatchString(a) && !strings.HasPrefix(a, "ss-")
}

// MaxAliases is how many extra network names a service may have.
const MaxAliases = maxAliases

func validPort(p int) bool { return p >= 1 && p <= 65535 }

// Check refuses settings that cannot run, or that are unsafe to send to a
// server, with a message saying what to change. It also fills in values that
// follow from others (the health check port from the app's port).
func (s *Settings) Check() error {
	if err := s.checkFromVars(); err != nil {
		return err
	}
	if u := s.SelfUpdate; u != nil {
		if u.Variable = strings.TrimSpace(u.Variable); u.Variable == "" {
			u.Variable = SelfUpdateVariable
		}
		if !varName.MatchString(u.Variable) || len(u.Variable) > 100 {
			return actions.Invalid("Name the variable it reads its token from with letters, digits and underscores, such as " + SelfUpdateVariable + ".")
		}
		if u.Key == "" {
			u.Key = rand.Text()
		}
	}
	if len(s.Aliases) > maxAliases {
		return actions.Invalid("A service can have at most 5 extra network names.")
	}
	for _, a := range s.Aliases {
		if !ValidAlias(a) {
			return actions.Invalid("An extra network name uses lowercase letters, digits, dashes and underscores, at most 63 characters, and cannot start with ss-.")
		}
	}
	if len(s.WaitFor) > maxWaitFor {
		return actions.Invalid(fmt.Sprintf("A part can wait for at most %d other parts.", maxWaitFor))
	}
	for i, n := range s.WaitFor {
		if !aliasName.MatchString(n) || slices.Contains(s.WaitFor[:i], n) {
			return actions.Invalid("Name each part it waits for once, as it is called (lowercase letters, digits and dashes).")
		}
	}
	if kept := s.KeptImageFolders(); len(kept) > 0 && s.Replicas >= 2 {
		return actions.Invalid(fmt.Sprintf("It runs %d copies, and the image keeps %s: every copy would write the same folder. Run 1 copy, or choose Don't keep for it.",
			s.Replicas, strings.Join(kept, ", ")))
	}
	for _, f := range s.ImageFolders {
		if f.Use != "" && f.Use != "empty" && !slices.ContainsFunc(f.Ask, func(a AskVolume) bool { return a.Name == f.Use }) {
			return actions.Invalid("Choose one of the volumes offered for " + f.Path + ", or start empty.")
		}
	}
	if s.Port != 0 && !validPort(s.Port) {
		return actions.Invalid("The port must be between 1 and 65535.")
	}
	h := &s.Health
	if h.Kind == "" {
		h.Kind = "stays-up"
	}
	switch h.Kind {
	case "http", "tcp":
		if h.Port == 0 {
			h.Port = s.Port
		}
		if h.Port == 0 {
			return actions.Invalid("Set the port the health check uses (the port your app listens on).")
		}
		if !validPort(h.Port) {
			return actions.Invalid("The health check port must be between 1 and 65535.")
		}
		if h.Kind == "http" {
			if h.Path == "" {
				h.Path = "/"
			}
			if !strings.HasPrefix(h.Path, "/") || strings.ContainsFunc(h.Path, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
				return actions.Invalid("The health check path must start with / (for example /health) and contain no spaces.")
			}
		}
	case "exec":
		if len(h.Command) == 0 {
			return actions.Invalid("Give the command the health check runs inside the app, for example pg_isready.")
		}
	case "image", "stays-up":
	default:
		return actions.Invalid("The health check must be http, tcp, exec, image or stays-up.")
	}
	if h.Timeout.Duration == 0 {
		h.Timeout.Duration = DefaultHealthTimeout
	}
	if h.Timeout.Duration < 0 || h.Timeout.Duration > MaxHealthTimeout {
		return actions.Invalid("The health check can wait at most 60 minutes.")
	}
	if s.Replicas < 0 || s.Replicas > MaxReplicas {
		return actions.Invalid(fmt.Sprintf("Copies must be between 0 and %d.", MaxReplicas))
	}
	if s.StopGrace.Duration == 0 {
		s.StopGrace.Duration = DefaultStopGrace
	}
	if s.StopGrace.Duration < 0 || s.StopGrace.Duration > MaxStopGrace {
		return actions.Invalid("The graceful stop can be at most 60 minutes.")
	}
	if s.CPU < 0 || s.CPU > 256 {
		return actions.Invalid("The CPU limit must be between 0 (no limit) and 256 cores.")
	}
	if s.MemoryBytes != 0 && (s.MemoryBytes < 6<<20 || s.MemoryBytes > MaxMemoryBytes) {
		return actions.Invalid("The memory limit must be at least 6 MB and at most 4 TB, or 0 for no limit.")
	}
	if s.ShmBytes < 0 || s.ShmBytes > MaxShmBytes {
		return actions.Invalid("Shared memory must be between 0 (Docker's 64 MB) and 16 GB.")
	}
	if s.ShmBytes > 0 && s.MemoryBytes > 0 && s.ShmBytes >= s.MemoryBytes {
		// Both sizes, and the variable that set the shared memory, so the way out is plain (#1719).
		lower := "lower its shared memory"
		if v := VarNameOf(s.FromVars[FromShm]); v != "" {
			lower = "lower " + v
		}
		return actions.Invalid("Its " + SizeWords(s.ShmBytes) + " of shared memory counts inside its " + SizeWords(s.MemoryBytes) +
			" memory limit, so the limit must be more than " + SizeWords(s.ShmBytes) + ": choose more memory, or " + lower + ".")
	}
	if s.User != "" && !userName.MatchString(s.User) {
		return actions.Invalid("Run as a user name or number, with an optional :group, for example 9990 or app:app.")
	}
	for i := range s.Volumes {
		v := &s.Volumes[i]
		switch {
		case v.Adopted && !v.Image:
			return actions.Invalid("Only a folder the image keeps can use a volume that was already there.")
		case v.Adopted && !proto.IsAnonVolume(v.Name):
			return actions.Invalid("A volume that was already there is one Docker named itself (64 letters and digits).")
		case !v.Adopted && !volumeName.MatchString(v.Name):
			return actions.Invalid("Volume names use lowercase letters, digits, dots, dashes and underscores.")
		}
		if !strings.HasPrefix(v.Path, "/") {
			return actions.Invalid("A volume's path inside the app must start with /, for example /var/www/uploads.")
		}
	}
	for i := range s.Ports {
		p := &s.Ports[i]
		if !validPort(p.Host) || !validPort(p.Container) {
			return actions.Invalid("Published ports must be between 1 and 65535.")
		}
		if p.Proto == "" {
			p.Proto = "tcp"
		}
		if p.Proto != "tcp" && p.Proto != "udp" {
			return actions.Invalid("A published port is tcp or udp.")
		}
	}
	if s.Schedule != "" {
		c, err := ParseSchedule(s.Schedule)
		if err != nil {
			return err
		}
		s.Schedule = c
	}
	for _, n := range s.RequiredVars {
		if !varName.MatchString(n) {
			return actions.Invalid(n + " is not a variable name. Use letters, digits and underscores, starting with a letter or underscore.")
		}
	}
	return nil
}

var (
	everyN    = regexp.MustCompile(`^every (\d+) (minute|minutes|hour|hours)$`)
	everyDay  = regexp.MustCompile(`^every day at (\d{1,2}):(\d{2})$`)
	everyWeek = regexp.MustCompile(`^every (monday|tuesday|wednesday|thursday|friday|saturday|sunday) at (\d{1,2}):(\d{2})$`)
	weekdays  = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
)

func errSchedule() error {
	return actions.Invalid("Use cron (for example 0 3 * * *) or a form like 'every day at 03:00', 'every 15 minutes', 'every hour' or 'every monday at 09:00'.")
}

// ParseSchedule accepts standard 5-field cron, or plain forms such as "every
// 15 minutes", "every hour", "every day at 03:00" and "every monday at
// 09:15" (in the server's time zone), and returns cron.
func ParseSchedule(in string) (string, error) {
	s := strings.Join(strings.Fields(strings.ToLower(in)), " ")
	if len(strings.Fields(s)) == 5 {
		if sched, err := cron.ParseStandard(s); err == nil {
			// A date that never comes (30 February) parses, and its next
			// time is no time at all: a helper would take it as always due.
			if sched.Next(time.Now()).IsZero() {
				return "", actions.Invalid("That schedule never runs: no such date comes (" + s + "). Check the day and the month.")
			}
			return s, nil
		}
	}
	clock := func(hh, mm string) (int, int, bool) {
		h, _ := strconv.Atoi(hh)
		m, _ := strconv.Atoi(mm)
		return h, m, h < 24 && m < 60
	}
	switch {
	case s == "every minute":
		return "* * * * *", nil
	case s == "every hour":
		return "0 * * * *", nil
	case everyN.MatchString(s):
		g := everyN.FindStringSubmatch(s)
		n, _ := strconv.Atoi(g[1])
		if strings.HasPrefix(g[2], "minute") && n >= 1 && n <= 59 {
			return fmt.Sprintf("*/%d * * * *", n), nil
		}
		if strings.HasPrefix(g[2], "hour") && n >= 1 && n <= 23 {
			return fmt.Sprintf("0 */%d * * *", n), nil
		}
	case everyDay.MatchString(s):
		g := everyDay.FindStringSubmatch(s)
		if h, m, ok := clock(g[1], g[2]); ok {
			return fmt.Sprintf("%d %d * * *", m, h), nil
		}
	case everyWeek.MatchString(s):
		g := everyWeek.FindStringSubmatch(s)
		if h, m, ok := clock(g[2], g[3]); ok {
			return fmt.Sprintf("%d %d * * %d", m, h, slices.Index(weekdays, g[1])), nil
		}
	}
	return "", errSchedule()
}

// VarsFromEnvExample reads the variable names from a .env.example file. The
// values in it are ignored.
func VarsFromEnvExample(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		name, _, _ := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if varName.MatchString(name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ValidUser reports whether u is a user a part can run as: a name or
// number, with an optional :group (#731).
func ValidUser(u string) bool { return userName.MatchString(u) }

// HeldJSON is what a hold by Stackstead adds to a part's settings and, where
// it runs, its live settings: paused, and marked as Stackstead's (#1716).
const HeldJSON = `{"paused": true, "held": true}`
