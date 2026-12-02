// Package filesvc is the control server's side of the Files tab (issue #815):
// it finds a part's volumes, checks who may do what, sends the file job to the
// server the part runs on, and records every change in Activity. The rules
// (path cleaning, secret names, rights) are in internal/files; the
// operations run on the helper (internal/agent/files.go).
package filesvc

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Jobs sends a job to a server's helper and waits for its answer.
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Timeout bounds one file job. A listing or a read of 1 MiB finishes far
// sooner; the limit only stops a stuck volume from holding a request.
const Timeout = 2 * time.Minute

// ErrOffline is a server that is not connected, so its files cannot be reached now.
var ErrOffline = actions.Invalid("The server this app runs on is not connected, so its files cannot be reached right now. Try again when it is back.")

// ForbiddenError refuses a secret-looking file to a person below admin. It is
// a 403 that says which file and what would open it.
type ForbiddenError struct{ Message string }

func (e *ForbiddenError) Error() string { return e.Message }

// Is makes a ForbiddenError count as actions.ErrForbidden.
func (e *ForbiddenError) Is(target error) bool { return target == actions.ErrForbidden }

// ForbiddenMessage is the sentence the API shows.
func (e *ForbiddenError) ForbiddenMessage() string { return e.Message }

// RefusedError is a step the helper would not take, with a code the tab acts
// on (#1234): proto.FilesExists (ask Replace), FilesChanged (offer Reload),
// FilesNoRoom. The API answers it as a 409 or 507 with code files_<Code>.
type RefusedError struct{ Code, Message string }

func (e *RefusedError) Error() string { return e.Message }

// ErrOldHelper refuses a Files change on a helper that does not keep the
// guards (#1234): it would replace a file without asking or overwrite a newer one.
var ErrOldHelper = actions.Invalid("Update this server's helper to change files here. Its helper is from before Files asked before replacing a file, so nothing was changed. Listing and opening still work.")

// Helloer tells what a connected helper said about itself (the Hub).
type Helloer interface {
	Hello(server uuid.UUID) (proto.Hello, bool)
}

// Guarded refuses a change on a server whose helper does not keep the Files
// guards. A server that is not connected is left to the job, which says so.
func Guarded(h Helloer, server uuid.UUID) error {
	if h == nil {
		return ErrOldHelper
	}
	hello, ok := h.Hello(server)
	if ok && !hello.GuardsFiles() {
		return ErrOldHelper
	}
	return nil
}

// Target is a part's volume, resolved for one call.
type Target struct {
	Server   uuid.UUID
	Service  services.Service
	Name     string // the volume's name in the app's settings, as the person sees it
	Volume   string // the Docker volume's name
	Path     string // the mount path inside the app
	User     string // the user the part runs as, for the file job
	ReadOnly bool
}

// Volumes lists a part's volumes: the live settings when it runs, else what
// the next deploy uses.
func Volumes(s services.Service) []services.Volume {
	st := s.Settings
	if s.LiveSettings != nil {
		st = *s.LiveSettings
	}
	return st.Volumes
}

// Resolve finds the named volume of service s and the server it runs on.
func Resolve(ctx context.Context, q db.Querier, s services.Service, name string) (Target, error) {
	var server uuid.UUID
	if err := q.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&server); err != nil {
		return Target{}, err
	}
	st := s.Settings
	if s.LiveSettings != nil {
		st = *s.LiveSettings
	}
	for _, v := range st.Volumes {
		if v.Name == name {
			// User is the part's own user; empty means the image's.
			return Target{Server: server, Service: s, Name: v.Name, Volume: deploys.VolumeName(s.EnvironmentID, v.Name),
				Path: v.Path, User: st.User, ReadOnly: v.ReadOnly}, nil
		}
	}
	return Target{}, actions.Invalid(fmt.Sprintf("%s has no volume named %s. Choose one of its volumes.", s.Name, name))
}

// Check says whether role may do op to path in this volume, and refuses a
// change to a read-only volume. The secret refusal names the file.
func (t Target) Check(role tenancy.Role, op files.Op, path string) error {
	if !files.Allowed(role, op, path) {
		if files.IsSecret(path) {
			return &ForbiddenError{Message: fmt.Sprintf("%s looks like a secret file, so only an admin or owner can open or change it.", path)}
		}
		return actions.ErrForbidden
	}
	if t.ReadOnly && files.Writable(op) {
		return actions.Invalid(fmt.Sprintf("The volume %s is read-only, so nothing can be changed in it. Its files stay as they are.", t.Name))
	}
	return nil
}

// Run sends one file job to the target's server and gives its answer. A
// refusal from the helper comes back as an invalid input with its words.
func Run(ctx context.Context, jobs Jobs, t Target, f proto.FilesJob) (proto.FilesResult, error) {
	f.Volume, f.User, f.ReadOnly = t.Volume, t.User, t.ReadOnly
	jctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	res, err := jobs.RunJob(jctx, t.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobFiles, Timeout: Timeout, Files: &f}, nil)
	if err != nil {
		return proto.FilesResult{}, ErrOffline
	}
	if !res.OK {
		msg := res.Message
		if msg == "" {
			msg = "The file tool could not finish. Nothing is known to have changed."
		}
		return proto.FilesResult{}, refusal(res, msg)
	}
	if res.Files == nil {
		return proto.FilesResult{}, nil
	}
	return *res.Files, nil
}

// refusal turns a helper's refusal into the error the API answers: a coded
// one keeps its code (a secret is a 403), any other is invalid input.
func refusal(res proto.JobResult, msg string) error {
	if res.Files == nil || res.Files.Code == "" {
		return actions.Invalid(msg)
	}
	switch res.Files.Code {
	case proto.FilesSecret:
		return &ForbiddenError{Message: msg}
	case proto.FilesExists, proto.FilesChanged, proto.FilesNoRoom:
		return &RefusedError{Code: res.Files.Code, Message: msg}
	}
	return actions.Invalid(msg) // a code this server does not know is only words
}

// ErrNoVersion refuses a save that does not say which version it changes (#1234).
var ErrNoVersion = actions.Invalid("Open the file first: a save names the version it changes, so it never overwrites a newer one. Nothing was changed.")

// List lists a folder of a volume. Every person who sees the app may list it.
func List(ctx context.Context, jobs Jobs, t Target, role tenancy.Role, path string) (proto.FilesResult, string, error) {
	p, err := files.Clean(path)
	if err != nil {
		return proto.FilesResult{}, "", actions.Invalid(err.Error())
	}
	if err := t.Check(role, files.OpList, p); err != nil {
		return proto.FilesResult{}, "", err
	}
	r, err := Run(ctx, jobs, t, proto.FilesJob{Op: proto.FilesList, Path: p})
	return r, p, err
}

// Read gives a text file's contents to a person who may open it.
func Read(ctx context.Context, jobs Jobs, t Target, role tenancy.Role, path string) ([]byte, error) {
	p, err := files.Clean(path)
	if err != nil {
		return nil, actions.Invalid(err.Error())
	}
	if err := t.Check(role, files.OpRead, p); err != nil {
		return nil, err
	}
	r, err := Run(ctx, jobs, t, proto.FilesJob{Op: proto.FilesRead, Path: p})
	return r.Content, err
}

// ErrText is a text change over the 1 MiB limit.
var ErrText = actions.Invalid("This text is over 1 MiB, so it cannot be saved as text.")

// change is one file action's input.
type change struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Volume    string    `json:"volume"`
	Path      string    `json:"path"`
	To        string    `json:"to,omitempty"`
	Content   string    `json:"content,omitempty"`
	// Version is the version of the text the save was opened at (#1234).
	Version string `json:"version,omitempty"`
}

// RegisterActions adds the four changes the Files tab makes. Each is one
// Activity entry that names the volume and the path, never the contents.
// hellos says whether a server's helper keeps the Files guards; one that
// does not gets no change (#1234).
func RegisterActions(reg *actions.Registry, jobs Jobs, hellos Helloer) {
	define := func(name string, risk actions.Risk, op files.Op, jop string) {
		reg.Register(actions.Definition{
			Name: name, Risk: risk, MinRole: tenancy.RoleDeveloper,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in change
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
				if err != nil {
					return actions.Result{}, err
				}
				t, err := Resolve(ctx, tx, s, in.Volume)
				if err != nil {
					return actions.Result{}, err
				}
				p, err := files.Clean(in.Path)
				if err != nil {
					return actions.Result{}, actions.Invalid(err.Error())
				}
				f := proto.FilesJob{Op: jop, Path: p}
				detail := map[string]any{"volume": t.Name, "path": p}
				if op == files.OpRename {
					if f.To, err = files.Clean(in.To); err != nil {
						return actions.Result{}, actions.Invalid(err.Error())
					}
					detail["to"] = f.To
				}
				if err := t.Check(c.Actor.Role, op, p); err != nil {
					return actions.Result{}, err
				}
				if op == files.OpRename {
					// The new name needs the same right: a secret-looking one is
					// for admins and owners.
					if err := t.Check(c.Actor.Role, op, f.To); err != nil {
						return actions.Result{}, err
					}
				}
				if err := Guarded(hellos, t.Server); err != nil {
					return actions.Result{}, err
				}
				// A folder holding a secret-looking file is deleted or moved only
				// by those who may open that file (#1234).
				f.NoSecret = !c.Actor.Role.AtLeast(tenancy.RoleAdmin)
				if op == files.OpWrite {
					if len(in.Content) > proto.FilesMaxText {
						return actions.Result{}, ErrText
					}
					f.Content = []byte(in.Content)
					if !files.GoodVersion(in.Version) {
						return actions.Result{}, ErrNoVersion
					}
					f.Base = in.Version
				}
				if _, err := Run(ctx, jobs, t, f); err != nil {
					return actions.Result{}, err
				}
				out := map[string]any{"volume": t.Name, "path": p}
				if op == files.OpDelete {
					// The owner's words, for the confirmation: what is not lost.
					out["note"] = "The file stays in last night's backup."
				}
				return actions.Result{Output: out, Activity: activity.Entry{
					Summary:    summary(op, p, detail, t.Name, s.Name),
					TargetKind: "service", TargetID: s.ID.String(), Detail: detail,
				}}, nil
			},
		})
	}
	define("files.write", actions.RiskMedium, files.OpWrite, proto.FilesWrite)
	define("files.mkdir", actions.RiskLow, files.OpMkdir, proto.FilesMkdir)
	define("files.rename", actions.RiskMedium, files.OpRename, proto.FilesRename)
	define("files.delete", actions.RiskHigh, files.OpDelete, proto.FilesDelete)
	// files.upload records an upload that already went through (Transport.Upload):
	// it changes nothing itself, so it runs after the bytes arrived, and an
	// upload that failed leaves no Activity line.
	reg.Register(actions.Definition{
		Name: "files.upload", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in change
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			t, err := Resolve(ctx, tx, s, in.Volume)
			if err != nil {
				return actions.Result{}, err
			}
			p, err := files.Clean(in.Path)
			if err != nil {
				return actions.Result{}, actions.Invalid(err.Error())
			}
			if err := t.Check(c.Actor.Role, files.OpUpload, p); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"volume": t.Name, "path": p},
				Activity: activity.Entry{
					Summary:    summary(files.OpUpload, p, nil, t.Name, s.Name),
					TargetKind: "service", TargetID: s.ID.String(),
					Detail: map[string]any{"volume": t.Name, "path": p},
				},
			}, nil
		},
	})
}

// summary is the Activity line: what changed, where. It never holds contents.
func summary(op files.Op, p string, detail map[string]any, volume, app string) string {
	where := fmt.Sprintf("%s in volume %s of %s", p, volume, app)
	switch op {
	case files.OpWrite:
		return "Changed text file " + where
	case files.OpUpload:
		return "Uploaded " + where
	case files.OpMkdir:
		return "Made folder " + where
	case files.OpRename:
		return fmt.Sprintf("Renamed %s to %v in volume %s of %s", p, detail["to"], volume, app)
	case files.OpDelete:
		return "Deleted " + where
	}
	return where
}
