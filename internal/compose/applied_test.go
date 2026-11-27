// #589, #590: Compose settings Stackstead doesn't apply are said, an
// entrypoint stays an entrypoint, and a Dokploy-style file keeps its port.
package compose_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

func TestPlan_NotAppliedIsSaid(t *testing.T) {
	p := plan(t, []byte(`services:
  vpn:
    image: example/vpn:1
    user: "1000:1000"
    cap_add: [NET_ADMIN]
    shm_size: 1gb
    extra_hosts: ["host.docker.internal:host-gateway"]
`), nil)
	for _, want := range []string{"cap_add: NET_ADMIN is not applied", "extra_hosts is not applied"} {
		if !reportHas(p, compose.Warn, want) {
			t.Fatalf("not said: %q in %+v", want, p.Report)
		}
	}
	// user and shm_size apply now (#731, #761).
	for _, gone := range []string{"user: 1000:1000 is not applied", "shm_size is not applied"} {
		if reportHas(p, compose.Warn, gone) {
			t.Fatalf("said, though applied: %q", gone)
		}
	}
	if st := p.Services[0].Settings; st.User != "1000:1000" || st.ShmBytes != 1<<30 {
		t.Fatalf("user %q shm %d", st.User, st.ShmBytes)
	}
}

// #730: a volume mounted read-only stays read-only.
func TestPlan_ReadOnlyVolume(t *testing.T) {
	p := plan(t, []byte(`services:
  app:
    image: example/app:1
    volumes: ["exts:/app/extensions:ro"]
volumes:
  exts: {}
`), nil)
	if v := p.Services[0].Settings.Volumes; len(v) != 1 || !v[0].ReadOnly {
		t.Fatalf("volumes = %+v", v)
	}
}

func TestPlan_EntrypointStaysAnEntrypoint(t *testing.T) {
	p := plan(t, []byte(`services:
  app:
    image: example/app:1
    entrypoint: ["/bin/sh", "-c"]
    command: ["echo hi"]
  plain:
    image: example/app:1
    entrypoint: ""
    command: ["/run.sh"]
`), nil)
	app, plain := p.Services[0], p.Services[1]
	if app.Name != "app" {
		app, plain = plain, app
	}
	if !slices.Equal(app.Settings.Entrypoint, []string{"/bin/sh", "-c"}) || !slices.Equal(app.Settings.Command, []string{"echo hi"}) {
		t.Fatalf("app: entrypoint %v command %v", app.Settings.Entrypoint, app.Settings.Command)
	}
	if !plain.Settings.NoEntrypoint || !slices.Equal(plain.Settings.Command, []string{"/run.sh"}) {
		t.Fatalf("plain: %+v", plain.Settings)
	}
}

func TestPlan_PortFromExposeAndTraefik(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: example/web:1
    expose: ["3000"]
`), nil)
	if p.Services[0].Settings.Port != 3000 {
		t.Fatalf("port from expose = %d", p.Services[0].Settings.Port)
	}
	file := []byte(`services:
  web:
    image: example/web:1
    labels:
      - traefik.enable=true
      - traefik.http.services.web.loadbalancer.server.port=8080
`)
	d, err := compose.PlanWith(context.Background(), file, nil, compose.Options{StripDokploy: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Services[0].Settings.Port != 8080 {
		t.Fatalf("port from the Traefik label = %d", d.Services[0].Settings.Port)
	}
	u := plan(t, []byte(`services:
  dns:
    image: example/dns:1
    ports: ["53:53/udp", "8080:80"]
`), nil)
	if u.Services[0].Settings.Port != 80 || !strings.Contains(strings.Join(func() []string {
		var s []string
		for _, x := range u.Services[0].Settings.Ports {
			s = append(s, x.Proto)
		}
		return s
	}(), ","), "udp") {
		t.Fatalf("a UDP first port became the web port: %+v", u.Services[0].Settings)
	}
}
