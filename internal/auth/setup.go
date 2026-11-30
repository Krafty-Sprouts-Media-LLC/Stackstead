// First-time setup: a one-use link (token printed in the log and saved in the
// data directory) that creates the first instance admin and workspace.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Setup errors.
var (
	ErrSetupDone    = errors.New("This control server is already set up. Sign in instead.")                         //nolint:staticcheck // user-facing sentence
	ErrSetupToken   = errors.New("This setup link is not valid. Copy the full link from the control server's log.") //nolint:staticcheck // user-facing sentence
	ErrInvalidEmail = errors.New("Enter a valid email address.")                                                    //nolint:staticcheck // user-facing sentence
)

// Setup runs first-time setup.
type Setup struct {
	pool      *pgxpool.Pool
	store     *tenancy.Store
	tokenPath string
	publicURL string
	logf      func(string, ...any)
	// live, if set, gives the current dashboard address (it can change at run time).
	live func() string

	mu sync.Mutex
	// logged is the token whose link this process has written to the log, so
	// the setup page asking for status on every load does not repeat it.
	logged string
}

// UseAddress makes setup links follow the live dashboard address.
func (s *Setup) UseAddress(publicURL func() string) { s.live = publicURL }

// NewSetup returns a Setup that keeps its token in dataDir/setup-token.
func NewSetup(pool *pgxpool.Pool, store *tenancy.Store, dataDir, publicURL string, logf func(string, ...any)) *Setup {
	return &Setup{pool: pool, store: store, tokenPath: filepath.Join(dataDir, "setup-token"), publicURL: strings.TrimRight(publicURL, "/"), logf: logf}
}

// Link returns the setup URL for token.
func (s *Setup) Link(token string) string {
	base := s.publicURL
	if s.live != nil {
		base = strings.TrimRight(s.live(), "/")
	}
	return base + "/setup?token=" + token
}

func (s *Setup) done(ctx context.Context) (bool, error) {
	var completed bool
	err := s.pool.QueryRow(ctx,
		`select setup_completed_at is not null or exists (select 1 from users) from instance where id = 1`).Scan(&completed)
	return completed, err
}

// Pending returns the setup link while setup is still needed, without creating
// anything: link is empty if the control server has not made its token yet.
func (s *Setup) Pending(ctx context.Context) (link string, needed bool, err error) {
	done, err := s.done(ctx)
	if err != nil || done {
		return "", false, err
	}
	raw, err := os.ReadFile(s.tokenPath)
	if errors.Is(err, os.ErrNotExist) || err == nil && len(raw) == 0 {
		return "", true, nil
	}
	if err != nil {
		return "", true, err
	}
	return s.Link(string(raw)), true, nil
}

// EnsureToken returns the setup token while setup is still needed, creating
// and logging it on first call and reusing it after restarts.
func (s *Setup) EnsureToken(ctx context.Context) (token string, needed bool, err error) {
	done, err := s.done(ctx)
	if err != nil || done {
		return "", false, err
	}
	if raw, err := os.ReadFile(s.tokenPath); err == nil && len(raw) > 0 {
		token = string(raw)
	} else {
		token = tenancy.NewToken()
		if err := os.MkdirAll(filepath.Dir(s.tokenPath), 0o700); err != nil {
			return "", false, err
		}
		if err := os.WriteFile(s.tokenPath, []byte(token), 0o600); err != nil {
			return "", false, err
		}
	}
	s.mu.Lock()
	if s.logged != token {
		s.logged = token
		s.logf("First-time setup: open %s", s.Link(token))
	}
	s.mu.Unlock()
	return token, true, nil
}

// Complete creates the instance admin, their workspace (as owner) and the
// Activity record, then deletes the token. It only works once.
func (s *Setup) Complete(ctx context.Context, token, email, password, workspaceName string) (tenancy.User, tenancy.Workspace, error) {
	if done, err := s.done(ctx); err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	} else if done {
		return tenancy.User{}, tenancy.Workspace{}, ErrSetupDone
	}
	want, err := os.ReadFile(s.tokenPath)
	if err != nil || len(want) == 0 || subtle.ConstantTimeCompare(want, []byte(token)) != 1 {
		return tenancy.User{}, tenancy.Workspace{}, ErrSetupToken
	}
	if err := ValidatePassword(password); err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	if strings.TrimSpace(email) == "" || !strings.Contains(email, "@") {
		return tenancy.User{}, tenancy.Workspace{}, ErrInvalidEmail
	}
	if strings.TrimSpace(workspaceName) == "" {
		workspaceName = "My workspace"
	}
	hash, err := HashPassword(password)
	if err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Claim setup first: of two requests racing past the check above, the
	// second waits on this row and then finds it taken (issue 46).
	tag, err := tx.Exec(ctx, `update instance set setup_completed_at = now() where id = 1 and setup_completed_at is null`)
	if err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	if tag.RowsAffected() != 1 {
		return tenancy.User{}, tenancy.Workspace{}, ErrSetupDone
	}
	u, err := s.store.CreateUser(ctx, tx, email, hash, true)
	if err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	w, err := s.store.CreateWorkspace(ctx, tx, workspaceName)
	if err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	if err := s.store.AddMember(ctx, tx, w.ID, u.ID, tenancy.RoleOwner); err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	if err := activity.Insert(ctx, tx, activity.Entry{
		ActorKind: "person", ActorID: &u.ID, ActorLabel: u.Email, Action: "instance.setup",
		Summary: "Instance set up", Detail: map[string]any{"workspace": w.Name},
	}); err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return tenancy.User{}, tenancy.Workspace{}, err
	}
	_ = os.Remove(s.tokenPath)
	return u, w, nil
}
