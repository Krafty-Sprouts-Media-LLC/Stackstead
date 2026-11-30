// Tests for people, workspaces, memberships and invites.
package tenancy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
)

func TestRole_AtLeast(t *testing.T) {
	order := []tenancy.Role{tenancy.RoleViewer, tenancy.RoleDeveloper, tenancy.RoleAdmin, tenancy.RoleOwner}
	for i, have := range order {
		for j, min := range order {
			if got, want := have.AtLeast(min), i >= j; got != want {
				t.Errorf("%s.AtLeast(%s) = %v, want %v", have, min, got, want)
			}
		}
	}
	if tenancy.Role("bogus").AtLeast(tenancy.RoleViewer) {
		t.Error("unknown role must not satisfy any minimum")
	}
}

func TestCreateUser_EmailCaseInsensitiveUnique(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	if _, err := s.CreateUser(ctx, pool, "A@x.com", "h", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, pool, "a@x.com", "h", false); !errors.Is(err, tenancy.ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
	u, hash, err := s.UserByEmail(ctx, "a@X.COM")
	if err != nil || u.Email != "A@x.com" || hash != "h" {
		t.Fatalf("UserByEmail = %+v, %q, %v", u, hash, err)
	}
	if _, _, err := s.UserByEmail(ctx, "nobody@x.com"); !errors.Is(err, tenancy.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func setupTwoWorkspaces(t *testing.T) (*tenancy.Store, tenancy.User, tenancy.Workspace, tenancy.Workspace) {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	u, err := s.CreateUser(ctx, pool, "kingsley@example.com", "h", false)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.CreateWorkspace(ctx, pool, "Harbour & Pine Studio")
	b, _ := s.CreateWorkspace(ctx, pool, "Okafor Bakeries")
	if err := s.AddMember(ctx, pool, a.ID, u.ID, tenancy.RoleOwner); err != nil {
		t.Fatal(err)
	}
	return s, u, a, b
}

func TestMembership_OtherWorkspace(t *testing.T) {
	ctx := context.Background()
	s, u, a, b := setupTwoWorkspaces(t)
	m, err := s.Membership(ctx, a.ID, u.ID)
	if err != nil || m.Role != tenancy.RoleOwner || m.Workspace.Name != "Harbour & Pine Studio" {
		t.Fatalf("Membership(a) = %+v, %v", m, err)
	}
	if _, err := s.Membership(ctx, b.ID, u.ID); !errors.Is(err, tenancy.ErrNotMember) {
		t.Fatalf("Membership(b) err = %v, want ErrNotMember", err)
	}
	ms, err := s.Memberships(ctx, u.ID)
	if err != nil || len(ms) != 1 || ms[0].Workspace.ID != a.ID {
		t.Fatalf("Memberships = %+v, %v", ms, err)
	}
}

func TestListWorkspaces_OwnersAndServerCounts(t *testing.T) {
	ctx := context.Background()
	s, _, a, b := setupTwoWorkspaces(t)
	list, err := s.ListWorkspaces(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListWorkspaces = %+v, %v", list, err)
	}
	for _, w := range list {
		switch w.ID {
		case a.ID:
			if len(w.Owners) != 1 || w.Owners[0] != "kingsley@example.com" || w.Servers != 0 {
				t.Errorf("a = %+v", w)
			}
		case b.ID:
			if len(w.Owners) != 0 {
				t.Errorf("b owners = %v, want none", w.Owners)
			}
		}
	}
}

func TestInvite_SingleUseAndExpiry(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	ws, _ := s.CreateWorkspace(ctx, pool, "Okafor Bakeries")

	token, err := s.CreateInvite(ctx, pool, ws.ID, "chidi@okafor.example", tenancy.RoleViewer, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	u, w, created, err := s.AcceptInvite(ctx, pool, token, "hashed")
	if err != nil || !created || w.ID != ws.ID || u.Email != "chidi@okafor.example" {
		t.Fatalf("first accept = %+v, %+v, %v", u, w, err)
	}
	if m, err := s.Membership(ctx, ws.ID, u.ID); err != nil || m.Role != tenancy.RoleViewer {
		t.Fatalf("membership after accept = %+v, %v", m, err)
	}
	if _, _, _, err := s.AcceptInvite(ctx, pool, token, "hashed"); !errors.Is(err, tenancy.ErrInviteInvalid) {
		t.Fatalf("second accept err = %v, want ErrInviteInvalid", err)
	}

	expired, _ := s.CreateInvite(ctx, pool, ws.ID, "late@okafor.example", tenancy.RoleViewer, uuid.Nil)
	if _, err := pool.Exec(ctx, "update invites set expires_at = now() - interval '1 minute' where email = 'late@okafor.example'"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.AcceptInvite(ctx, pool, expired, "hashed"); !errors.Is(err, tenancy.ErrInviteInvalid) {
		t.Fatalf("expired accept err = %v, want ErrInviteInvalid", err)
	}
	if _, _, _, err := s.AcceptInvite(ctx, pool, "not-a-token", "hashed"); !errors.Is(err, tenancy.ErrInviteInvalid) {
		t.Fatalf("unknown token err = %v, want ErrInviteInvalid", err)
	}
}

func TestInvite_TokenStoredHashed(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	ws, _ := s.CreateWorkspace(ctx, pool, "W")
	token, _ := s.CreateInvite(ctx, pool, ws.ID, "x@y.z", tenancy.RoleViewer, uuid.Nil)
	var n int
	_ = pool.QueryRow(ctx, "select count(*) from invites where encode(token_hash, 'escape') like '%' || $1 || '%'", token).Scan(&n)
	if n != 0 {
		t.Fatal("invite token is stored in plain text")
	}
}

func TestInviteInfo_ValidOnlyAndAccountKnown(t *testing.T) {
	ctx := context.Background()
	s, _, _, b := setupTwoWorkspaces(t)
	tok, _ := s.CreateInvite(ctx, nil, b.ID, "kingsley@EXAMPLE.com", tenancy.RoleDeveloper, uuid.Nil)
	info, err := s.InviteInfo(ctx, tok)
	if err != nil || info.Workspace.ID != b.ID || info.Role != tenancy.RoleDeveloper || !info.HasAccount || info.Email != "kingsley@EXAMPLE.com" {
		t.Fatalf("InviteInfo = %+v, %v", info, err)
	}
	newTok, _ := s.CreateInvite(ctx, nil, b.ID, "new@example.com", tenancy.RoleViewer, uuid.Nil)
	if info, _ := s.InviteInfo(ctx, newTok); info.HasAccount {
		t.Fatal("HasAccount true for a new email")
	}
	_, _, _, _ = s.AcceptInvite(ctx, nil, tok, "")
	if _, err := s.InviteInfo(ctx, tok); !errors.Is(err, tenancy.ErrInviteInvalid) {
		t.Fatalf("used invite err = %v, want ErrInviteInvalid", err)
	}
}

func TestAcceptInvite_ExistingEmailJoinsWorkspace(t *testing.T) {
	ctx := context.Background()
	s, u, _, b := setupTwoWorkspaces(t)
	token, err := s.CreateInvite(ctx, nil, b.ID, "KINGSLEY@example.com", tenancy.RoleAdmin, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	got, w, created, err := s.AcceptInvite(ctx, nil, token, "ignored-new-hash")
	if err != nil || created || got.ID != u.ID || w.ID != b.ID {
		t.Fatalf("accept = %+v, %+v, %v", got, w, err)
	}
	_, hash, _ := s.UserByEmail(ctx, "kingsley@example.com")
	if hash != "h" {
		t.Fatalf("existing password hash changed to %q", hash)
	}
	if m, err := s.Membership(ctx, b.ID, u.ID); err != nil || m.Role != tenancy.RoleAdmin {
		t.Fatalf("membership = %+v, %v", m, err)
	}
}

func TestAcceptInvite_NeverChangesExistingMembership(t *testing.T) {
	ctx := context.Background()
	s, u, a, _ := setupTwoWorkspaces(t)
	tok, err := s.CreateInvite(ctx, nil, a.ID, "kingsley@example.com", tenancy.RoleViewer, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.AcceptInvite(ctx, nil, tok, ""); !errors.Is(err, tenancy.ErrAlreadyMember) {
		t.Fatalf("err = %v, want ErrAlreadyMember", err)
	}
	if m, _ := s.Membership(ctx, a.ID, u.ID); m.Role != tenancy.RoleOwner {
		t.Fatalf("role changed to %s by an invite", m.Role)
	}
}

func TestAcceptInvite_NewAccountNeedsPasswordHash(t *testing.T) {
	ctx := context.Background()
	s, _, a, _ := setupTwoWorkspaces(t)
	tok, _ := s.CreateInvite(ctx, nil, a.ID, "new@example.com", tenancy.RoleViewer, uuid.Nil)
	if _, _, _, err := s.AcceptInvite(ctx, nil, tok, ""); !errors.Is(err, tenancy.ErrPasswordRequired) {
		t.Fatalf("err = %v, want ErrPasswordRequired", err)
	}
	if _, err := s.InviteInfo(ctx, tok); err != nil {
		t.Fatalf("invite was consumed by a failed accept: %v", err)
	}
}

func TestIsMemberEmail(t *testing.T) {
	ctx := context.Background()
	s, _, a, b := setupTwoWorkspaces(t)
	if ok, err := s.IsMemberEmail(ctx, nil, a.ID, "KINGSLEY@example.com"); err != nil || !ok {
		t.Fatalf("member of a = %v, %v", ok, err)
	}
	if ok, _ := s.IsMemberEmail(ctx, nil, b.ID, "kingsley@example.com"); ok {
		t.Fatal("reported member of b")
	}
}

// A new password link from an instance admin cancels the person's other open
// links, so only the newest one works (issue 46).
func TestCreatePasswordLink_CancelsOtherOpenLinks(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	s := tenancy.NewStore(pool)
	u, _ := s.CreateUser(ctx, pool, "k@example.com", "h", false)
	self, _, _, err := s.NewSelfLink(ctx, pool, "k@example.com")
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := s.CreatePasswordLink(ctx, pool, u.ID, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.CreatePasswordLink(ctx, pool, u.ID, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, tok := range map[string]string{"self": self, "first": first} {
		if _, err := s.UsePasswordLink(ctx, pool, tok, "h2"); !errors.Is(err, tenancy.ErrResetLinkInvalid) {
			t.Errorf("%s link still works after a newer admin link: %v", name, err)
		}
	}
	if _, err := s.UsePasswordLink(ctx, pool, second, "h2"); err != nil {
		t.Fatalf("newest link: %v", err)
	}
}
