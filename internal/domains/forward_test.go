package domains_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

// #546: after a move's switch the server the app left forwards every
// address the environment answers to, to the new server, until the move's
// forward time; the new server answers the forwarded leg under its own
// name.
func TestMoveForwards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com", "wwwRedirect": true})
	b := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'apps-02', '203.0.113.9')`, b, f.ws); err != nil {
		t.Fatal(err)
	}
	var env uuid.UUID
	_ = f.pool.QueryRow(ctx, `select environment_id from services where id = $1`, f.web).Scan(&env)
	now := time.Now()
	none, err := domains.MoveForwards(ctx, f.pool, f.srv, now)
	if err != nil || len(none) != 0 {
		t.Fatalf("forwards with no move = %v %v", none, err)
	}
	// The switch: the environment is B's, and A forwards for 14 days.
	if _, err := f.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, env, b); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state, detail)
		values ($1, $2, $3, $4, $5, 'done', jsonb_build_object('forwardUntil', $6::timestamptz))`,
		uuid.Must(uuid.NewV7()), f.ws, env, f.srv, b, now.Add(14*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := domains.MoveForwards(ctx, f.pool, f.srv, now)
	if err != nil || len(got) != 1 {
		t.Fatalf("forwards = %+v %v", got, err)
	}
	r := got[0]
	if !slices.Equal(r.Hosts, []string{"shop.example.com", "web.203-0-113-9.sslip.io", "www.shop.example.com"}) {
		t.Fatalf("hosts = %v", r.Hosts)
	}
	if r.Forward == nil || r.Forward.HTTPS != "203.0.113.9:443" || r.Forward.HTTP != "203.0.113.9:80" || r.Forward.ServerName != domains.MoveServerName(b) ||
		len(r.Upstreams) != 0 || r.BasicAuth != nil {
		t.Fatalf("route = %+v %+v", r, r.Forward)
	}
	if here, _ := domains.MovedTo(ctx, f.pool, b, now); !here {
		t.Fatal("B does not answer as its move name")
	}
	if here, _ := domains.MovedTo(ctx, f.pool, f.srv, now); here {
		t.Fatal("A answers as a move name")
	}
	if fw, _ := domains.MoveForwards(ctx, f.pool, b, now); len(fw) != 0 {
		t.Fatalf("B forwards %v", fw)
	}
	// Past its time, nothing is forwarded.
	later := now.Add(15 * 24 * time.Hour)
	if fw, _ := domains.MoveForwards(ctx, f.pool, f.srv, later); len(fw) != 0 {
		t.Fatalf("forwards after their time = %v", fw)
	}
	if here, _ := domains.MovedTo(ctx, f.pool, b, later); here {
		t.Fatal("B answers as its move name after the forward ended")
	}
	// #1434 item 3: moved on to C, A still forwards to B (B forwards on).
	c := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'apps-03', '203.0.113.10')`, c, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, env, c); err != nil {
		t.Fatal(err)
	}
	if fw, _ := domains.MoveForwards(ctx, f.pool, f.srv, now); len(fw) != 1 || fw[0].Forward.ServerName != domains.MoveServerName(b) {
		t.Fatalf("A's forwards after a move on to C = %+v", fw)
	}
	// Moved back to A within the forward time: A serves it itself, and
	// forwards nothing for it.
	if _, err := f.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, env, f.srv); err != nil {
		t.Fatal(err)
	}
	if fw, _ := domains.MoveForwards(ctx, f.pool, f.srv, now); len(fw) != 0 {
		t.Fatalf("A forwards an environment that is back on A: %+v", fw)
	}
	if here, _ := domains.MovedTo(ctx, f.pool, b, now); here {
		t.Fatal("B answers as its move name for an environment back on A")
	}
	// And to B again: two moves from A within their time, one forward.
	if _, err := f.pool.Exec(ctx, `update environments set server_id = $2 where id = $1`, env, b); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state, detail)
		values ($1, $2, $3, $4, $5, 'done', jsonb_build_object('forwardUntil', $6::timestamptz))`,
		uuid.Must(uuid.NewV7()), f.ws, env, f.srv, b, now.Add(14*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if fw, _ := domains.MoveForwards(ctx, f.pool, f.srv, now); len(fw) != 1 {
		t.Fatalf("A's forwards after moving to B twice = %+v", fw)
	}
}
