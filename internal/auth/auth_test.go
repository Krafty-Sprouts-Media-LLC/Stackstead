// Tests for passwords, sessions, TOTP, the login limiter and first-time setup.
package auth_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/pquerna/otp/totp"
)

func TestHashVerify_RoundTripAndWrongPassword(t *testing.T) {
	h, err := auth.HashPassword("correct horse battery")
	if err != nil || !strings.HasPrefix(h, "$argon2id$") {
		t.Fatalf("hash = %q, %v", h, err)
	}
	if ok, err := auth.VerifyPassword(h, "correct horse battery"); !ok || err != nil {
		t.Fatalf("verify right = %v, %v", ok, err)
	}
	if ok, _ := auth.VerifyPassword(h, "wrong horse battery"); ok {
		t.Fatal("wrong password verified")
	}
	h2, _ := auth.HashPassword("correct horse battery")
	if h == h2 {
		t.Fatal("same password produced the same hash: salt missing")
	}
	if _, err := auth.VerifyPassword("not-a-hash", "x"); err == nil {
		t.Fatal("malformed hash must be an error")
	}
}

func TestValidatePassword_Min12(t *testing.T) {
	err := auth.ValidatePassword("short pass")
	if err == nil || err.Error() != "Use at least 12 characters. A short sentence works well." {
		t.Fatalf("err = %v", err)
	}
	if err := auth.ValidatePassword("twelve chars"); err != nil {
		t.Fatalf("12 chars rejected: %v", err)
	}
}

func TestSessions_CreateLookupDelete(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	ss := auth.NewSessions(pool)
	tok, err := ss.Create(ctx, u.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ss.Lookup(ctx, tok)
	if err != nil || s.UserID != u.ID || s.MFAPassed || time.Until(s.ExpiresAt) < 13*24*time.Hour {
		t.Fatalf("lookup = %+v, %v", s, err)
	}
	passed, err := ss.PassMFA(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ss.Lookup(ctx, tok); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("the token from before two-step sign-in still works: %v", err)
	}
	if s, _ := ss.Lookup(ctx, passed); !s.MFAPassed {
		t.Fatal("PassMFA did not stick")
	}
	if _, err := ss.PassMFA(ctx, tok); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("PassMFA on an ended session = %v", err)
	}
	tok = passed
	_ = ss.Delete(ctx, tok)
	if _, err := ss.Lookup(ctx, tok); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("after delete err = %v", err)
	}
}

func TestSessions_LookupExpired(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	ss := auth.NewSessions(pool)
	tok, _ := ss.Create(ctx, u.ID, true)
	_, _ = pool.Exec(ctx, "update sessions set expires_at = now() - interval '1 second'")
	if _, err := ss.Lookup(ctx, tok); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("err = %v, want ErrNoSession", err)
	}
}

func TestSessions_StoredHashed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	tok, _ := auth.NewSessions(pool).Create(ctx, u.ID, true)
	var stored []byte
	_ = pool.QueryRow(ctx, "select token_hash from sessions").Scan(&stored)
	if bytes.Contains(stored, []byte(tok)) || len(stored) != 32 {
		t.Fatalf("token not stored as a 32-byte hash (len %d)", len(stored))
	}
}

func TestTOTP_BeginConfirmVerify(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	tt := auth.NewTOTP(box, pool)
	url, err := tt.Begin(ctx, u.ID, u.Email)
	if err != nil || !strings.HasPrefix(url, "otpauth://totp/") {
		t.Fatalf("Begin = %q, %v", url, err)
	}
	secret := secretFromURL(t, url)
	if err := tt.Confirm(ctx, u.ID, "000000"); !errors.Is(err, auth.ErrBadCode) {
		t.Fatalf("wrong code confirm err = %v", err)
	}
	code, _ := totp.GenerateCode(secret, time.Now())
	if err := tt.Confirm(ctx, u.ID, code); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	var enabled bool
	_ = pool.QueryRow(ctx, "select totp_enabled from users where id = $1", u.ID).Scan(&enabled)
	if !enabled {
		t.Fatal("totp_enabled not set")
	}
	if ok, _ := tt.Verify(ctx, u.ID, "123456"); ok && code != "123456" {
		t.Fatal("wrong code verified")
	}
}

func TestTOTP_SecretSealedAtRest(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	url, _ := auth.NewTOTP(box, pool).Begin(ctx, u.ID, u.Email)
	var stored []byte
	_ = pool.QueryRow(ctx, "select totp_secret_sealed from users where id = $1", u.ID).Scan(&stored)
	if len(stored) == 0 || bytes.Contains(stored, []byte(secretFromURL(t, url))) {
		t.Fatal("TOTP secret is not sealed at rest")
	}
}

func secretFromURL(t *testing.T, u string) string {
	t.Helper()
	i := strings.Index(u, "secret=")
	if i < 0 {
		t.Fatalf("no secret in %q", u)
	}
	s := u[i+len("secret="):]
	if j := strings.IndexByte(s, '&'); j >= 0 {
		s = s[:j]
	}
	return s
}

func TestLimiter_FiveAttemptsBlocksThenWindowResets(t *testing.T) {
	var mu sync.Mutex
	now := time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	l := auth.NewLimiter(5, 15*time.Minute, clock)
	key := "k@example.com|1.2.3.4"
	for i := 0; i < 5; i++ {
		if !l.Attempt(key) {
			t.Fatalf("blocked after %d attempts", i)
		}
	}
	if l.Attempt(key) {
		t.Fatal("6th attempt allowed")
	}
	if !l.Attempt("other@example.com|1.2.3.4") {
		t.Fatal("another email was blocked")
	}
	mu.Lock()
	now = now.Add(15*time.Minute + time.Second)
	mu.Unlock()
	if !l.Attempt(key) {
		t.Fatal("still blocked after the window")
	}
}

func TestLimiter_AttemptReservesAtomically(t *testing.T) {
	l := auth.NewLimiter(5, 15*time.Minute, time.Now)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Attempt("2fa|u") {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 5 {
		t.Fatalf("%d concurrent attempts allowed, want exactly 5", allowed)
	}
}

func TestLimiter_ResetClearsAfterSuccess(t *testing.T) {
	l := auth.NewLimiter(2, time.Minute, time.Now)
	l.Attempt("k")
	l.Attempt("k")
	l.Reset("k")
	if !l.Attempt("k") {
		t.Fatal("still blocked after Reset")
	}
}

func TestTOTP_CodeCannotBeReused(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	u, _ := tenancy.NewStore(pool).CreateUser(ctx, pool, "k@example.com", "h", false)
	tt := auth.NewTOTP(box, pool)
	url, _ := tt.Begin(ctx, u.ID, u.Email)
	code, _ := totp.GenerateCode(secretFromURL(t, url), time.Now())
	if err := tt.Confirm(ctx, u.ID, code); err != nil {
		t.Fatal(err)
	}
	if ok, _ := tt.Verify(ctx, u.ID, code); ok {
		t.Fatal("the code used to confirm was accepted again")
	}
}

func newSetup(t *testing.T) (*auth.Setup, string) {
	t.Helper()
	pool := dbtest.New(t)
	dir := t.TempDir()
	return auth.NewSetup(pool, tenancy.NewStore(pool), dir, "https://control.example.com", func(string, ...any) {}), dir
}

func TestSetup_TokenFileWrittenAndReused(t *testing.T) {
	s, dir := newSetup(t)
	tok, needed, err := s.EnsureToken(context.Background())
	if err != nil || !needed || tok == "" {
		t.Fatalf("EnsureToken = %q, %v, %v", tok, needed, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "setup-token")); string(raw) != tok {
		t.Fatalf("token file = %q", raw)
	}
	again, _, _ := s.EnsureToken(context.Background())
	if again != tok {
		t.Fatal("token changed on restart")
	}
	if got := s.Link(tok); got != "https://control.example.com/setup?token="+tok {
		t.Fatalf("Link = %q", got)
	}
}

func TestSetup_WrongTokenRejected(t *testing.T) {
	s, _ := newSetup(t)
	_, _, _ = s.EnsureToken(context.Background())
	if _, _, err := s.Complete(context.Background(), "wrong", "k@example.com", "a long password", "Studio"); !errors.Is(err, auth.ErrSetupToken) {
		t.Fatalf("err = %v, want ErrSetupToken", err)
	}
}

func TestSetup_CreatesAdminWorkspaceOwnerAndActivity(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	dir := t.TempDir()
	s := auth.NewSetup(pool, store, dir, "https://c.example", func(string, ...any) {})
	tok, _, _ := s.EnsureToken(ctx)
	u, w, err := s.Complete(ctx, tok, "k@example.com", "a long password", "Harbour & Pine Studio")
	if err != nil {
		t.Fatal(err)
	}
	if !u.InstanceAdmin {
		t.Fatal("first user is not an instance admin")
	}
	if m, err := store.Membership(ctx, w.ID, u.ID); err != nil || m.Role != tenancy.RoleOwner {
		t.Fatalf("membership = %+v, %v", m, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "setup-token")); !os.IsNotExist(err) {
		t.Fatal("setup token file not deleted")
	}
	rows, _ := activity.ListInstance(ctx, pool, activity.Filter{})
	if len(rows) != 1 || rows[0].Summary != "Instance set up" {
		t.Fatalf("instance activity = %+v", rows)
	}
	if _, _, err := s.Complete(ctx, tok, "x@example.com", "a long password", "W"); !errors.Is(err, auth.ErrSetupDone) {
		t.Fatalf("second Complete err = %v, want ErrSetupDone", err)
	}
	if _, needed, _ := s.EnsureToken(ctx); needed {
		t.Fatal("setup still needed after completion")
	}
}

func TestSetup_ShortPasswordRejected(t *testing.T) {
	s, _ := newSetup(t)
	tok, _, _ := s.EnsureToken(context.Background())
	if _, _, err := s.Complete(context.Background(), tok, "k@example.com", "short", "W"); err == nil || !strings.Contains(err.Error(), "12 characters") {
		t.Fatalf("err = %v", err)
	}
}

func TestKnownAddresses_ExpireAndStayBounded(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	k := auth.NewKnownAddresses(time.Hour, 2, func() time.Time { return now })
	k.Remember("k@example.com", "198.51.100.1")
	if !k.Known("k@example.com", "198.51.100.1") || k.Known("other@example.com", "198.51.100.1") {
		t.Fatal("address not remembered for its own account only")
	}
	now = now.Add(time.Minute)
	k.Remember("k@example.com", "198.51.100.2")
	now = now.Add(time.Minute)
	k.Remember("k@example.com", "198.51.100.3") // over the limit of 2: the oldest goes
	if k.Known("k@example.com", "198.51.100.1") || !k.Known("k@example.com", "198.51.100.3") {
		t.Fatal("oldest address not dropped at the limit")
	}
	now = now.Add(2 * time.Hour)
	if k.Known("k@example.com", "198.51.100.3") {
		t.Fatal("address still known after it expired")
	}
}

// Pending only reads: the installer runs it as root, and a token file it
// created would be unreadable to the service's own user.
func TestSetup_PendingReadsWithoutCreating(t *testing.T) {
	s, dir := newSetup(t)
	ctx := context.Background()
	if link, needed, err := s.Pending(ctx); err != nil || !needed || link != "" {
		t.Fatalf("before the token exists = %q %v %v", link, needed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "setup-token")); !os.IsNotExist(err) {
		t.Fatal("Pending created the token file")
	}
	tok, _, _ := s.EnsureToken(ctx)
	s.UseAddress(func() string { return "https://panel.example.com/" })
	if link, needed, err := s.Pending(ctx); err != nil || !needed || link != "https://panel.example.com/setup?token="+tok {
		t.Fatalf("after = %q %v %v", link, needed, err)
	}
}
