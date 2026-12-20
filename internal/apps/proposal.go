// Package apps adds an app from its repository in one go (design
// 2026-11-21-add-an-app): it reads the repository through the GitHub App,
// proposes the app's parts, server, address and variables, and makes it.
// Nothing from the repository is run while reading it.
package apps

import (
	"cmp"
	"context"
	"errors"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// Kinds of part.
const (
	KindBuild    = "build"    // built from the repository
	KindImage    = "image"    // an image as it comes
	KindDatabase = "database" // a database Stackstead runs
	KindLeftOut  = "left-out" // in the repository, not made (a proxy Stackstead replaces)
)

// States of a variable: who fills it.
const (
	VarNeed    = "need"    // the person gives a value
	VarSet     = "set"     // Stackstead fills it
	VarDefault = "default" // the repository's example value is kept
	VarEmpty   = "empty"   // left empty: the app runs without it
	VarOut     = "out"     // not carried over
)

// Reading limits (plan, Global Constraints).
const (
	maxPaths = 2000
	maxDepth = 4
	maxFile  = 64 << 10
)

// ErrNoFile is a path that is not a file in the repository.
var ErrNoFile = errors.New("no such file")

// Reader reads a repository as the GitHub App's installation.
// *github.Access satisfies it.
type Reader interface {
	Tree(ctx context.Context, installationID int64, repo, ref string) ([]string, bool, error)
	File(ctx context.Context, installationID int64, repo, ref, path string) ([]byte, error)
}

// Repo is a repository GitHub shares with Stackstead.
type Repo struct {
	InstallationID int64  `json:"installationId"`
	ID             int64  `json:"repoId"`
	FullName       string `json:"fullName"`
	DefaultBranch  string `json:"defaultBranch"`
	// ComposeFile is the Compose file a person chose to read instead of the
	// one picked for them; empty leaves the choice to Stackstead (#1094).
	ComposeFile string `json:"composeFile,omitempty"`
}

// Part is one thing the app is made of.
type Part struct {
	Name       string           `json:"name"`
	Kind       string           `json:"kind"`
	What       string           `json:"what"`
	Builder    string           `json:"builder,omitempty"` // "" with the Dockerfile, or "railpack"
	Dockerfile string           `json:"dockerfile,omitempty"`
	Context    string           `json:"context,omitempty"`
	Target     string           `json:"target,omitempty"` // the Dockerfile stage it builds; "" the last (#1296)
	Image      string           `json:"image,omitempty"`
	Tag        string           `json:"tag,omitempty"`
	Engine     string           `json:"engine,omitempty"`
	Version    string           `json:"version,omitempty"`
	Command    []string         `json:"command,omitempty"`
	Port       int              `json:"port,omitempty"`
	Health     *services.Health `json:"health,omitempty"`
	MemoryMB   int              `json:"memoryMb"`
	// ShmMB is its shared memory (/dev/shm), which counts inside MemoryMB,
	// and ShmVar the variable that sets it, if one does (#1719).
	ShmMB     int      `json:"shmMb,omitempty"`
	ShmVar    string   `json:"shmVar,omitempty"`
	Public    bool     `json:"public"`
	DependsOn []string `json:"dependsOn,omitempty"`
	// Did is what a left-out proxy did, and where each thing goes now.
	Did []string `json:"did,omitempty"`
	// Profiles are the Compose profiles a service left out only for them is
	// in; KeepAs and KeepWhat are what it is made as when kept (#1278).
	Profiles []string `json:"profiles,omitempty"`
	KeepAs   string   `json:"keepAs,omitempty"`
	KeepWhat string   `json:"keepWhat,omitempty"`
	// Needs are the services a profiled part needs to run: kept with it.
	Needs []string `json:"needs,omitempty"`
	// Planned is the Compose planner's service, kept for making the app.
	Planned *compose.PlannedService `json:"-"`
	// MySQL is the planner's MariaDB or MySQL database, kept for its import
	// (decision 0020 section 7).
	MySQL *compose.PlannedDatabase `json:"-"`
	// EstimateMB is what Stackstead measured for this kind of part, 0 when
	// none; Copies is how many copies of it book their server's memory once
	// it is made, 1 for a scheduled part, which needs its memory whenever
	// it runs (#1724). FillBooking
	// sets both, so the page works out what a part books as its memory
	// changes, by the same rule as booking.Book.
	EstimateMB int `json:"estimateMb,omitempty"`
	Copies     int `json:"copies"`
	// For a part that can be a Stackstead database or a plain part (it has
	// an engine), what it would book each way, so the page follows the
	// switch (#1733): the server counts a plain part by its image alone.
	EstimateDatabaseMB int `json:"estimateDatabaseMb,omitempty"`
	EstimatePlainMB    int `json:"estimatePlainMb,omitempty"`
	// EstimateYours says the estimate is what the owner's own parts of this
	// kind (same image, same name) book (#2034), not a figure measured elsewhere.
	EstimateYours bool `json:"estimateYours,omitempty"`
	// learnedDatabase and learnedPlain are what the owner's own parts of
	// this kind book, as a database Stackstead runs and as a plain part; 0
	// when none (booking.Learned, set by Learn).
	learnedDatabase, learnedPlain int64
}

// estimate is booking.Estimate for x as it is made: a plain part's engine
// does not count, as the server reads none from its settings (#1733).
func (x Part) estimate() int64 {
	if x.madeAs() == KindDatabase {
		if x.learnedDatabase > 0 {
			return x.learnedDatabase
		}
		return booking.Estimate(x.Image, x.Engine)
	}
	if x.learnedPlain > 0 {
		return x.learnedPlain
	}
	return booking.Estimate(x.plainImage(), "")
}

// Learn gives each part what the owner's own parts of its kind book
// (booking.Learned: image repository and name), then fills the booking
// figures again (#2034).
func (p *Proposal) Learn(learned map[string]int64) {
	for i := range p.Parts {
		x := &p.Parts[i]
		x.learnedDatabase = learned[booking.Key(x.Image, x.Name)]
		x.learnedPlain = learned[booking.Key(x.plainImage(), x.Name)]
	}
	p.FillBooking()
}

// plainImage is the image x runs as a plain part: a database part keeps its
// Compose image in Planned, as create makes it when switched to plain.
func (x Part) plainImage() string {
	if x.Image == "" && x.Planned != nil {
		return x.Planned.Image
	}
	return x.Image
}

// copies is how many copies of x book memory once made: one for a
// scheduled part, else its replicas. A part left out is made of none; one
// only in a profile still says how many it would be, for when it is kept.
func (x Part) copies() int {
	if x.Planned != nil {
		// One run at a time, and it needs its memory whenever it runs (#1724).
		if x.Planned.Settings.Schedule != "" {
			return 1
		}
		return max(x.Planned.Settings.Replicas, 1)
	}
	return 1
}

// BookMB is what one copy of x books while it is new: booking.Book with no
// history.
func (x Part) BookMB() int {
	b, _ := booking.Book(int64(x.MemoryMB)<<20, nil, x.estimate())
	return int(b >> 20)
}

// madeAs is what a part is made as: a profiled part counts as kept.
func (x Part) madeAs() string {
	if x.Kind == KindLeftOut && x.KeepAs != "" {
		return x.KeepAs
	}
	return x.Kind
}

// Var is one variable the app reads, and who fills it.
type Var struct {
	Name  string `json:"name"`
	Part  string `json:"part,omitempty"`
	State string `json:"state"`
	Note  string `json:"note"`
	// Required is set when the Compose file calls the variable required
	// (${NAME:?message} or a bare ${NAME}) and a person must give it. It can
	// not be left empty; Reason is the file's own message when it has one (#895).
	Required bool   `json:"required"`
	Reason   string `json:"reason,omitempty"`
	// RequiredFor are the parts in a profile that call it required: it is
	// required once one of them is kept (#1278).
	RequiredFor []string `json:"requiredFor,omitempty"`
	// emptyUnlessKept is a value that was left empty, asked for only because
	// a profiled part requires it: empty again while none is kept.
	emptyUnlessKept bool
	// Value is the repository's example value, kept for VarDefault; never
	// a secret's.
	Value string `json:"-"`
	// made says Stackstead makes its value at random when nothing is given:
	// the app's own secret (#1973), or the master key of a service the stack
	// runs itself (#1991).
	made bool
}

// Proposal is what Stackstead would make from a repository.
type Proposal struct {
	// project is the stack's name an earlier docker compose up gave its
	// volumes: the file's name:, or the repository's folder.
	project string
	// unread is why an image's registry could not be read, when it could
	// not: app.create refuses then, for what the image keeps cannot be known.
	unread error
	// platforms are what an image is built for ("linux/arm64"), when read:
	// a server of another processor does not fit it (#1955).
	platforms []string
	// cannotKeep are the image's data folders Stackstead cannot keep; the
	// app is not made without them.
	cannotKeep []string
	// CanMake is false when app.create would refuse this proposal whatever
	// the person fills in; CantMakeWhy then says why in plain words (#1925).
	// Both come from cantMake, the one place app.create reads too.
	CanMake     bool                 `json:"canMake"`
	CantMakeWhy string               `json:"cantMakeWhy,omitempty"`
	Repo        Repo                 `json:"repo"`
	Name        string               `json:"name"`
	Found       []string             `json:"found"`
	Parts       []Part               `json:"parts"`
	Vars        []Var                `json:"variables"`
	Notes       []compose.ReportLine `json:"notes"`
	// ComposeFile is the Compose file that was read ("" when none could be);
	// ComposeFiles lists every one found, so another can be chosen (#1094).
	ComposeFile  string   `json:"composeFile"`
	ComposeFiles []string `json:"composeFiles"`
	// Warnings are things that went wrong while reading, shown amber with
	// their whole text, one entry per problem (#894).
	Warnings []string `json:"warnings"`
	// Todo is what only the app can change to run the Stackstead way
	// (the app standard), kept on the app once it is made.
	Todo []string `json:"todo"`
	// ReleaseStep is the command proposed to run once per deploy, after the
	// databases start and before the app's parts (#1195), and ReleaseWhy
	// says where it came from. Empty proposes none.
	ReleaseStep []string `json:"releaseStep"`
	ReleaseWhy  string   `json:"releaseWhy,omitempty"`
	// ReleaseIn is the part whose image the release step runs in: the one
	// whose folder proposed it (#1267). Saved on the app's deploy group.
	ReleaseIn string `json:"releaseIn,omitempty"`
	// Shared are the variables every app part sets the same, offered as
	// one value for the app (#1088).
	Shared []SharedVar `json:"shared"`
	// Source is what an app from an image or a pasted Compose file was read
	// from, as normalised (#192); nil for a repository. The page sends it
	// back to make the app, and the control server reads it again.
	Source *Source `json:"source,omitempty"`
	// NeedFiles are the files a pasted Compose file mounts from beside it
	// that are not pasted yet: the app cannot be made until each is.
	NeedFiles []compose.NeedFile `json:"needFiles,omitempty"`
	// NeedPort is set when an image's port could not be read, or it says
	// none: the person says it, and no port is ever guessed (#192).
	NeedPort bool `json:"needPort,omitempty"`
	// Watch is registry watching, on by default for an image named with a
	// version: its tag's line (:1 follows 1.*). Nil when it is off (#192).
	Watch *Watch `json:"watch,omitempty"`
	// declared is a step the repository names itself (x-stackstead), as
	// opposed to one Stackstead suggests from what it found.
	declared bool
	// groups are the Compose file's deploy groups, with their steps.
	groups []compose.PlannedGroup
	// releasePart is the Compose service left out because its command is
	// the proposed release step.
	releasePart string
	// migrationsAt is where fromFiles found the migrations.
	migrationsAt string
}

// cantMake is why nothing can be made from an image's proposal, or "" when
// something can: the registry could not be read, or a folder it keeps data in
// cannot be kept. app.create refuses with exactly this text and the proposal
// carries it as cantMakeWhy, so the two never disagree. image is the name as
// the person gave it.
func (p *Proposal) cantMake(image string) string {
	if p.unread != nil {
		if !transient(p.unread) {
			return whyUnread(image, p.unread) + " Nothing was made."
		}
		if errors.Is(p.unread, registry.ErrRateLimited) {
			// Keep the advice the page gave: a saved login lifts the limit (#1927).
			return whyUnread(image, p.unread) + " Nothing was made."
		}
		return "Stackstead could not read " + serverName(registry.ServerOf(image)) + " just now, so nothing was made. Try again in a few minutes."
	}
	if len(p.cannotKeep) > 0 {
		return "Stackstead cannot keep the folder " + quoteAll(cutAll(p.cannotKeep)) + " the image keeps data in, so nothing was made. Use another image or tag."
	}
	return ""
}

// setCanMake fills CanMake and CantMakeWhy from cantMake.
func (p *Proposal) setCanMake(image string) {
	p.CantMakeWhy = p.cantMake(image)
	p.CanMake = p.CantMakeWhy == ""
}

// FillBooking sets each part's EstimateMB and Copies, for the page.
func (p *Proposal) FillBooking() {
	for i := range p.Parts {
		x := &p.Parts[i]
		x.EstimateMB = int(x.estimate() >> 20)
		x.EstimateYours = (x.madeAs() == KindDatabase && x.learnedDatabase > 0) || (x.madeAs() != KindDatabase && x.learnedPlain > 0)
		x.Copies = x.copies()
		x.EstimateDatabaseMB, x.EstimatePlainMB = 0, 0
		if x.Engine != "" {
			x.EstimateDatabaseMB = int(cmp.Or(x.learnedDatabase, booking.Estimate(x.Image, x.Engine)) >> 20)
			x.EstimatePlainMB = int(cmp.Or(x.learnedPlain, booking.Estimate(x.plainImage(), "")) >> 20)
		}
	}
}

// BookMB is what the kept parts book together while new (#1619): each
// copy's booking.
func (p Proposal) BookMB() int {
	n := 0
	for _, x := range p.Parts {
		if x.Kind != KindLeftOut {
			n += x.copies() * x.BookMB()
		}
	}
	return n
}

// CeilingMB is the kept parts' memory ceilings together, for each copy;
// a scheduled part's once.
func (p Proposal) CeilingMB() int {
	n := 0
	for _, x := range p.Parts {
		if x.Kind != KindLeftOut {
			n += max(x.copies(), 1) * x.MemoryMB
		}
	}
	return n
}

// LargestCeiling is the kept part with the largest memory ceiling: it must
// fit in a server's memory less its margin, or it could never reach it.
func (p Proposal) LargestCeiling() (name string, mb int) {
	for _, x := range p.Parts {
		if x.Kind != KindLeftOut && x.MemoryMB > mb {
			name, mb = x.Name, x.MemoryMB
		}
	}
	return name, mb
}
