// Package api is the control server's JSON HTTP API, used by the dashboard
// (and later the CLI and MCP). Routes use Go's method-aware ServeMux patterns.
package api

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/diskuse"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/icons"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpaccess"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Deps are the API's collaborators.
type Deps struct {
	Pool     *pgxpool.Pool
	Store    *tenancy.Store
	Sessions *auth.Sessions
	TOTP     *auth.TOTP
	Limiter  *auth.Limiter
	// ForgotLimiter caps "Forgot your password?" requests per address and
	// per IP; nil means ForgotLimit an hour.
	ForgotLimiter *auth.Limiter
	// AccountLimiter caps sign-in attempts per account across all addresses;
	// nil means AccountLoginLimit per 15 minutes.
	AccountLimiter *auth.Limiter
	// AddressLimiter caps password checks and resets per IP before anyone is
	// signed in, whatever email they use; nil means AddressLimit per 15
	// minutes (#45).
	AddressLimiter *auth.Limiter
	// KnownAddresses are where each account signed in before; the account cap
	// does not apply there. nil means 30 days, up to 20 addresses per account.
	KnownAddresses *auth.KnownAddresses
	Setup          *auth.Setup
	// DevSignIn offers signing in as the first instance admin without a
	// password, from this machine (config.Config.DevSignIn, local dev only).
	DevSignIn bool
	Actions   *actions.Registry
	// Box seals secrets; it enables the variables API (nil in tests that do not need it).
	Box *secrets.Box
	// ImagePorts reads the TCP ports an image says it listens on, from its
	// registry with the workspace's login (issue 454); nil: none known.
	ImagePorts func(ctx context.Context, ws uuid.UUID, image, platform string) ([]int, error)
	// ImageConfig reads an image's whole config from its registry with the
	// workspace's login: ports, VOLUME folders, platforms and version. Add an
	// app from an image reads it (#192), for the platform of the server it runs
	// on, or any when platform is empty (#1924); nil: nothing is known, and the port
	// is asked for, never guessed.
	ImageConfig func(ctx context.Context, ws uuid.UUID, image, platform string) (registry.ImageConfig, error)
	// Engine runs deploys; it enables the deploy API (nil in tests that do not need it).
	Engine *deploys.Engine
	// Backups runs backups (Phase 4); nil turns the backups API off.
	Backups *backups.Deps
	// Notify sends email and Telegram messages; nil turns the channels API off.
	Notify *notify.Deps
	// Alerts keeps open problems (Phase 5); nil turns the alerts API off.
	Alerts *alerts.Engine
	// Imports copies and switches moves from Dokploy; nil turns the
	// importer off.
	Imports *importer.Runner
	// Gate says when the rules that judge from the control server wait
	// (it is cut off); nil means they never do.
	Gate *alerts.Gate
	// ControlMachine is the control server's own machine and its samples
	// (#827); nil turns its figures off.
	ControlMachine *ControlMachine
	// Platform backs up the control server itself; nil turns its API off.
	Platform *backups.Platform
	// Tunnels relays database tunnels; it enables the tunnel endpoint.
	Tunnels *fleet.Tunnels
	// Terminals runs terminal sessions (Phase 9); it enables the terminal
	// endpoint. Its action terminal.open is registered with it.
	Terminals *terminals.Manager
	// Logs relays live service output; it enables the output streams.
	Logs *fleet.Logs
	// Automatic gives a part's automatic variables (the values Stackstead
	// fills in), so the variables list shows what a deploy would set. Nil
	// lists none (tests).
	Automatic func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error)
	// DBUsers changes apps' database passwords (Phase 9 database tools);
	// nil turns changing them off.
	DBUsers DBUsers
	// DBUpgrades tries a database's new major version on a copy (Phase 9
	// database tools); nil turns trying off.
	DBUpgrades DBUpgrades
	// LogJobs runs log search jobs on helpers (the deploy engine); it
	// enables searching kept output.
	LogJobs LogJobs
	// Disk keeps what fills each server's disk; one is made from LogJobs when
	// it is not given.
	Disk *diskuse.Keeper
	// Moves checks a move of an app to another server (#546); nil turns
	// the check off.
	Moves *movecheck.Checker
	// OwnLog is the control server's own log (#880); nil answers that none
	// is kept. OwnSecrets are the secrets the control server is started
	// with (its database password, its master key), hidden in it as well as
	// every service's and every secret it keeps in its database (#1259).
	OwnLog     *logkeep.Own
	OwnSecrets []string
	// Files moves files in and out of volumes as streams (issue #815); nil
	// leaves the Files tab's listing and edits only, when LogJobs is set.
	Files *filesvc.Transport
	// FilesUploadMax is the largest file one Files upload may bring
	// (config.FilesUploadMax); zero means config.DefaultFilesUploadMax.
	FilesUploadMax int64
	// Assistant answers questions in the dashboard (Phase 7, second part);
	// nil leaves only its settings. NewRouter fills in its pool, box,
	// registry and the cap alert when they are not set.
	Assistant *assistant.Runner
	// HelperUpdates is the helper rollout; it enables the helper-update endpoints.
	HelperUpdates *fleet.Rollout
	// Updates checks the release bucket and Updater starts an update; with
	// them the control server updates itself from Settings (design 2026-11-20).
	Updates *update.Checker
	Updater *update.Starter
	// UpdateBackupSet reports whether Stackstead's own backup is set.
	UpdateBackupSet func(context.Context) (bool, error)
	// Certs obtains certificates through DNS with the Cloudflare connector (optional).
	Certs *domains.Certs
	// GitHubURL is GitHub's web address (GitHub Enterprise); empty means https://github.com.
	GitHubURL string
	// BuildPublisher puts the Build on GitHub workflow into a repository; nil
	// uses the connected GitHub App (tests pass a fake).
	BuildPublisher apps.BuildPublisher
	// OIDC verifies the sign-in a GitHub Actions run gives a deploy call
	// (#1800); nil reads GitHub.com's keys. Tests pass a fake key set.
	OIDC *github.OIDC
	// GitHubClient talks to GitHub's API; nil means one for GitHubURL (tests pass a fake).
	GitHubClient *github.Client
	// GitHubHandler is the pipeline's side of GitHub's webhook; nil records
	// pushes without deploying them.
	GitHubHandler github.Handler
	// Servers enables the servers API (nil in tests that do not need it).
	Servers   *servers.Store
	PublicURL string
	// PublicURLFunc, if set, gives the live dashboard address and wins over PublicURL.
	PublicURLFunc func() string
	// Control enables the dashboard-address routes (nil in tests that do not need them).
	Control *control.Address
	// HelperLink says whether a connected server's helper reaches the control
	// server through an older address (nil when it does not, or in tests).
	HelperLink func(uuid.UUID) *proto.LinkNote
	// HelperAnswersIn is how long a connected server's helper took to answer
	// the last ping (nil in tests).
	HelperAnswersIn func(uuid.UUID) (time.Duration, bool)
	// HelperMoveDamaged is why a connected helper holds a damaged move record,
	// or "" (#1527 item 3).
	HelperMoveDamaged func(uuid.UUID) string
	// ControlMachineServer says whether a server is the machine the control
	// server itself runs on (#1448). Nil: none is.
	ControlMachineServer func(uuid.UUID) bool
	// HelperRefused gives the last time the helper port turned away a
	// connection from a server's address (#1138); nil in tests.
	HelperRefused func(context.Context, uuid.UUID) *fleet.Refusal
	// TLSMode is how the dashboard is served (auto, internal or off), shown to admins.
	TLSMode string
	// Secure marks session cookies Secure (true whenever the dashboard is served over HTTPS).
	Secure bool
	// SecureFunc, if set, decides Secure per request and wins over Secure.
	// The brain passes one that also follows the live dashboard address, so a
	// control server behind someone's HTTPS proxy (TLS off, https:// address)
	// still sets Secure cookies after the address changes (issue 24).
	SecureFunc func() bool
	Now        func() time.Time
	Logf       func(string, ...any)
}

// LogJobs sends a job to a server's helper and waits for its result.
type LogJobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// AccountLoginLimit is how many sign-in attempts one account gets per 15 minutes
// from all addresses together. It is far above what a person needs and far below
// what guessing a 12-character password needs. Reaching it refuses sign-in to
// the account for 15 minutes, except from addresses it signed in from before.
const AccountLoginLimit = 30

// ForgotLimit is how many "Forgot your password?" requests an hour one
// address, and one IP, may make; past it the answer is the same and nothing
// is sent.
const ForgotLimit = 5

// AddressLimit is how many sign-ins and password resets one IP may try per 15
// minutes, whatever email they use (#45): far above an office of people
// signing in, far below a flood of made-up emails.
const AddressLimit = 60

type server struct {
	Deps
	githubFailures *failures   // why a GitHub setup failed, for its person, briefly
	reader         apps.Reader // reads repositories as the GitHub App; nil without it
}

// NewRouter registers the core routes and actions and returns the mux. Later
// packages add their routes to the same mux.
func NewRouter(d Deps) *http.ServeMux {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.OIDC == nil {
		d.OIDC = &github.OIDC{} // one, so GitHub's keys are kept between calls
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if d.AccountLimiter == nil {
		d.AccountLimiter = auth.NewLimiter(AccountLoginLimit, 15*time.Minute, d.Now)
	}
	if d.AddressLimiter == nil {
		d.AddressLimiter = auth.NewLimiter(AddressLimit, 15*time.Minute, d.Now)
	}
	if d.ForgotLimiter == nil {
		d.ForgotLimiter = auth.NewLimiter(ForgotLimit, time.Hour, d.Now)
	}
	if d.KnownAddresses == nil {
		d.KnownAddresses = auth.NewKnownAddresses(30*24*time.Hour, 20, d.Now)
	}
	s := &server{Deps: d, githubFailures: &failures{kept: map[string]failure{}}}
	publicURL := d.PublicURLFunc
	if publicURL == nil {
		fixed := d.PublicURL
		publicURL = func() string { return fixed }
	}
	var sendInvite inviteSender
	if d.Notify != nil {
		sendInvite = d.Notify.SendInvite
	}
	var invitePool db.Querier
	if d.Pool != nil {
		invitePool = d.Pool
	}
	registerTenancyActions(d.Actions, d.Store, invitePool, publicURL, sendInvite)
	registerWorkspaceSettingsActions(d.Actions)
	icons.RegisterActions(d.Actions)
	var pushServer func(context.Context, uuid.UUID)
	if d.Engine != nil {
		pushServer = func(ctx context.Context, server uuid.UUID) {
			if err := d.Engine.PushDesired(ctx, server, nil); err != nil {
				d.Logf("could not send server %s what it runs: %v", server, err)
			}
		}
	}
	registerMemberActions(d.Actions, d.Store, pushServer)
	registerPeopleActions(d.Actions, d.Store, publicURL, d.Notify, d.Now)
	registerTwoStepOffAction(d.Actions, d.Store, d.Notify, d.Now)
	projects.RegisterActions(d.Actions)
	services.RegisterActions(d.Actions)
	if pushServer != nil {
		// A deleted app or part stops on its server at once (#2504).
		projects.OnServersChanged(d.Actions, pushServer)
	}
	if d.LogJobs != nil {
		// Changes go only to helpers that keep the Files guards (#1234);
		// without the hub to ask, none do.
		var hellos filesvc.Helloer
		if d.Files != nil {
			hellos, _ = d.Files.Hub.(filesvc.Helloer)
		}
		filesvc.RegisterActions(d.Actions, d.LogJobs, hellos)
		// SFTP to one volume (#815): only on a helper that runs it.
		if d.Box != nil {
			sd := sftpaccess.Deps{Box: d.Box, Now: d.Now, Supports: func(server uuid.UUID) bool {
				if hellos == nil {
					return false
				}
				h, ok := hellos.Hello(server)
				return ok && h.SupportsSFTP()
			}}
			if d.Engine != nil {
				sd.Push = func(ctx context.Context, server uuid.UUID) {
					if err := d.Engine.PushDesired(ctx, server, nil); err != nil {
						d.Logf("sftp: could not send server %s what it runs: %v", server, err)
					}
				}
			}
			sftpaccess.RegisterActions(d.Actions, sd)
		}
	}
	tokens.RegisterActions(d.Actions)
	if d.Box != nil {
		tokens.RegisterWebhookActions(d.Actions, d.Box)
		var auto variables.AutomaticFunc
		if d.Automatic != nil {
			auto = func(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID) (map[string]variables.Automatic, error) {
				s, err := services.Get(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, ws, id)
				if err != nil {
					return nil, err
				}
				return d.Automatic(ctx, tx, s)
			}
		}
		variables.RegisterActions(d.Actions, d.Box, variables.Options{Automatic: auto})
		deploys.RegisterActions(d.Actions, d.Box)
		integrations.RegisterActions(d.Actions, d.Box, integrations.Options{})
		databases.RegisterActions(d.Actions, d.Box)
		compose.RegisterActions(d.Actions, d.Box)
	}
	if d.Backups != nil {
		backups.RegisterActions(d.Actions, d.Backups)
	}
	if d.Notify != nil {
		notify.RegisterActions(d.Actions, d.Notify)
		if d.Alerts != nil {
			alerts.RegisterActions(d.Actions, d.Alerts)
			uptime.RegisterActions(d.Actions, d.Now, publicURL)
		}
	}
	if d.Platform != nil {
		backups.RegisterPlatformActions(d.Actions, d.Platform)
	}

	mux := http.NewServeMux()
	h := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.localOnly(s.jsonOnly(fn))) }
	// raw is h without the JSON check, for a route whose body is the file's own
	// bytes (an upload, #815). It keeps the same local-only guard.
	raw := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.localOnly(fn)) }

	h("GET /api/v1/setup/status", s.setupStatus)
	h("POST /api/v1/setup", s.setupComplete)
	h("POST /api/v1/auth/login", s.login)
	h("POST /api/v1/auth/forgot", s.forgot)
	h("POST /api/v1/auth/dev-signin", s.devSignIn)
	h("POST /api/v1/auth/2fa", s.requireSession(true, s.verify2FA))
	h("POST /api/v1/auth/logout", s.requireSession(true, s.logout))
	h("GET /api/v1/me", s.requireSession(false, s.me))
	h("POST /api/v1/me/2fa/begin", s.requireSession(false, s.begin2FA))
	h("POST /api/v1/me/2fa/confirm", s.requireSession(false, s.confirm2FA))
	h("POST /api/v1/me/2fa/disable", s.requireSession(false, s.disable2FA))
	h("POST /api/v1/me/email/code", s.requireSession(false, s.sendEmailCode))
	h("POST /api/v1/me/email/confirm", s.requireSession(false, s.confirmEmail))
	h("GET /api/v1/invites/{token}", s.inviteInfo)
	h("POST /api/v1/invites/accept", s.acceptInvite)
	h("GET /api/v1/admin/workspaces", s.requireSession(false, s.requireInstanceAdmin(s.listWorkspaces)))
	h("POST /api/v1/admin/workspaces", s.requireSession(false, s.requireInstanceAdmin(s.createWorkspace)))
	h("POST /api/v1/workspaces/{ws}/invites", s.requireSession(false, s.requireWorkspace(s.invite)))
	h("GET /api/v1/workspaces/{ws}/activity", s.requireSession(false, s.requireWorkspace(s.listActivity)))
	h("GET /api/v1/admin/activity", s.requireSession(false, s.requireInstanceAdmin(s.listInstanceActivity)))
	s.mountMembers(h)
	s.mountPeople(h)
	s.mountProjects(h)
	s.mountTokens(h)
	if d.Backups != nil {
		s.mountBackups(h)
	}
	if d.Notify != nil {
		s.mountNotify(h)
	}
	if d.Platform != nil {
		s.mountPlatformBackup(h)
	}
	if d.Updates != nil && d.Updater != nil {
		update.RegisterActions(d.Actions, d.Box)
		s.mountUpdates(h)
	}
	s.mountControlInfo(h)
	if d.Box != nil {
		s.mountVariables(h)
		s.mountStaged(h)
		s.mountSearch(h)
		s.mountIntegrations(h)
		s.mountWorkspaceSettings(h)
		s.mountCompose(h)
		github.RegisterActions(d.Actions, d.Box, github.Options{BaseURL: d.GitHubURL, Client: d.GitHubClient, PublicURL: s.publicURL, AccessLost: services.SourceAccessLost})
		// A service's Git source asks GitHub as the installation, through
		// one Access so installation tokens are reused between questions.
		ghAccess := &github.Access{Pool: d.Pool, Box: d.Box, Client: d.GitHubClient}
		services.RegisterSourceActions(d.Actions, ghAccess)
		s.reader = ghAccess
		apps.RegisterActions(d.Actions, d.Box, ghAccess, apps.ImageReader(d.ImageConfig))
		var publisher apps.BuildPublisher = ghAccess
		if d.BuildPublisher != nil {
			publisher = d.BuildPublisher
		}
		apps.RegisterBuildActions(d.Actions, apps.BuildDeps{ControlURL: s.publicURL, GitHub: publisher})
		var pushPreviews previews.Push
		if d.Engine != nil {
			pushPreviews = func(ctx context.Context, server uuid.UUID) {
				if err := d.Engine.PushDesired(ctx, server, nil); err != nil {
					d.Logf("could not update server %s: %v", server, err)
				}
			}
		}
		previews.RegisterActions(d.Actions, d.Box, ghAccess.PreviewsMissing, pushPreviews)
		s.mountPreviews(h)
		s.mountApps(h, ghAccess)
		s.mountGitHub(h)
		s.mountSources(h)
		// GitHub's deliveries carry no session and are let in by their
		// signature alone, so this address is not behind jsonOnly.
		hook := &github.Webhook{Pool: d.Pool, Box: d.Box, Client: d.GitHubClient, Handler: d.GitHubHandler,
			AccessLost: services.SourceAccessLost, AccessRestored: services.SourceAccessRestored, Logf: d.Logf,
			// A pull request delivery only marks it to be read (#1306).
			PullRequest: previews.Nudge}
		// A push whose commit asks not to deploy goes in the trigger log.
		if sk, ok := d.GitHubHandler.(interface {
			OnSkipped(context.Context, db.Querier, github.Push) error
		}); ok {
			hook.Skipped = sk.OnSkipped
		}
		mux.Handle("POST /hooks/github", hook)
	}
	if d.Alerts != nil {
		// Jobs call check-ins with curl: no session, and not behind jsonOnly.
		s.mountCheckins(mux)
	}
	// MCP (Phase 7): AI clients sign in with an MCP key, not a session, and
	// only look. The switches are actions; the tools are queries.
	mcp.RegisterActions(d.Actions)
	requests := s.aiRequests()
	{
		inv := investigate.Deps{Pool: d.Pool, Box: d.Box, Now: d.Now}
		if d.Updates != nil {
			inv.Update = d.Updates.State
		}
		if d.LogJobs != nil {
			inv.Jobs = d.LogJobs
		}
		if d.Engine != nil {
			inv.Actual = d.Engine.Actual
		}
		investigate.Register(d.Actions, inv)
		mux.Handle("/mcp", mcp.Handler(&mcp.Deps{Pool: d.Pool, Registry: d.Actions, Store: d.Store, Now: d.Now, Logf: d.Logf,
			Requests: requests, Metadata: s.oauthMetadataURL}))
		s.mountOAuth(mux, h)
		if requests != nil {
			s.mountAI(h, requests)
		}
	}
	s.mountMCP(h)
	if d.Box != nil {
		assistant.RegisterActions(d.Actions, d.Box)
		if a := d.Assistant; a != nil {
			if a.Pool == nil {
				a.Pool = d.Pool
			}
			if a.Box == nil {
				a.Box = d.Box
			}
			if a.Registry == nil {
				a.Registry = d.Actions
			}
			if a.Requests == nil {
				a.Requests = requests
			}
			if a.Notifier == nil && d.Alerts != nil {
				a.Notifier = &alerts.Assistant{E: d.Alerts}
			}
			if a.Logf == nil {
				a.Logf = d.Logf
			}
		}
		s.mountAssistant(h)
	}
	if d.Engine != nil {
		domains.RegisterActions(d.Actions, &domains.Deps{Box: d.Box, Certs: d.Certs, Push: func(ctx context.Context, server uuid.UUID) {
			if err := d.Engine.PushDesired(ctx, server, nil); err != nil {
				d.Logf("could not update server %s: %v", server, err)
			}
		}})
		s.mountDeploys(h)
		s.mountBuilds(h)
		s.mountPipeline(h)
		s.mountDomains(h)
		// The deploy webhook: GitHub may send a signed delivery
		// form-encoded, and no session is ever accepted there, so it is not
		// behind jsonOnly (request forgery needs a cookie to ride on).
		s.mountCI(h, func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, s.localOnly(fn)) })
	}
	if d.Tunnels != nil {
		s.mountTunnels(h)
	}
	if d.Logs != nil {
		s.mountLogs(h)
	}
	if d.LogJobs != nil {
		s.mountFiles(h, raw)
	}
	if d.Terminals != nil {
		s.mountTerminals(h)
	}
	if d.LogJobs != nil {
		s.mountDatabaseInside(h)
	}
	s.mountServiceMetrics(h)
	s.mountDatabaseTools(h)
	s.mountDatabaseMore(h)
	s.mountMoves(h)
	s.mountPITR(h)
	s.mountDatabaseUsers(h)
	s.mountDatabaseUpgrades(h)
	s.mountDatabaseConvert(h)
	s.mountOverview(h)
	s.mountAppMap(h)
	s.mountIcons(h)
	if d.Alerts != nil {
		s.mountAlerts(h)
	}
	if d.Imports != nil {
		importer.RegisterActions(d.Actions, importer.Deps{Box: d.Box, HTTP: d.Imports.HTTP, Runner: d.Imports, Automatic: d.Automatic, MayDeployServer: mayDeployServer(d.Engine)})
		s.mountImports(h)
	}
	if d.Servers != nil {
		s.mountServers(h)
		s.mountDisk(h)
	}
	s.mountOwnLogs(h)
	if d.Control != nil {
		s.mountControl(h)
	}
	if d.ControlMachine != nil {
		s.mountControlMachine(h)
	}
	if d.HelperUpdates != nil {
		s.mountHelperUpdates(h)
	}
	return mux
}

// jsonOnly rejects state-changing requests that are not marked as JSON, even
// ones with no body. A page on another site, or on another subdomain of the
// same site (where SameSite=Lax still sends the cookie), cannot set that
// header without a CORS preflight, so this blocks request forgery: including
// bodyless POSTs such as leaving a workspace or resetting two-step sign-in.
func (s *server) jsonOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead &&
			!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			WriteError(w, errContentType, s.Logf)
			return
		}
		next(w, r)
	}
}

// decode reads a JSON body of at most 1 MiB into v.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil && err != io.EOF {
		return invalid("The request body is not valid JSON.")
	}
	return nil
}

// secure reports whether session cookies are marked Secure right now.
func (s *server) secure() bool {
	if s.SecureFunc != nil {
		return s.SecureFunc()
	}
	return s.Secure
}

func (s *server) setCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.CookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.secure(),
		SameSite: http.SameSiteLaxMode, Expires: s.Now().Add(auth.SessionTTL),
	})
}

func (s *server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: auth.CookieName, Value: "", Path: "/", HttpOnly: true, Secure: s.secure(),
		SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

// mayDeployServer is the engine's check for a server apps would be put on,
// or none when there is no engine (tests).
func mayDeployServer(e *deploys.Engine) func(ctx context.Context, q db.Querier, server uuid.UUID) error {
	if e == nil {
		return nil
	}
	return e.MayDeployServer
}
