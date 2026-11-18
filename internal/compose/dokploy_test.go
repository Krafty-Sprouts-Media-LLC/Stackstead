// Tests for planning a Compose stack that comes from Dokploy: services that
// build from source run on the image Dokploy last built, folders on the
// server become volumes whose files are copied, and Dokploy's own network
// and proxy labels are removed.
package compose_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

const dokployStack = `
services:
  web:
    build: .
    ports: ["3000"]
    volumes:
      - ../files/uploads:/app/uploads
      - type: bind
        source: /srv/shared
        target: /shared
      - cache:/cache
    networks: [dokploy-network]
    labels:
      - traefik.enable=true
      - traefik.http.routers.web.rule=Host(` + "`shop.example`" + `)
      - com.example.team=shop
  worker:
    image: ghcr.io/org/worker:2
    networks:
      dokploy-network: {}
volumes:
  cache: {}
networks:
  dokploy-network:
    external: true
`

func planDokploy(t *testing.T, opt compose.Options) compose.ImportPlan {
	t.Helper()
	p, err := compose.PlanWith(context.Background(), []byte(dokployStack), nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func service(t *testing.T, p compose.ImportPlan, name string) compose.PlannedService {
	t.Helper()
	for _, s := range p.Services {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no service %s in %+v", name, p.Services)
	return compose.PlannedService{}
}

func reportHas(p compose.ImportPlan, level, text string) bool {
	for _, l := range p.Report {
		if l.Level == level && strings.Contains(l.Text, text) {
			return true
		}
	}
	return false
}

func TestBuildWithBuiltImage(t *testing.T) {
	p := planDokploy(t, compose.Options{BuiltImages: map[string]string{"web": "shop-web-x1:latest"}})
	web := service(t, p, "web")
	if web.Image != "shop-web-x1" || web.Tag != "latest" {
		t.Fatalf("web runs %s:%s", web.Image, web.Tag)
	}
	if !reportHas(p, compose.Warn, "last built") {
		t.Fatalf("report = %+v", p.Report)
	}
	if without := planDokploy(t, compose.Options{}); reportHas(without, compose.Warn, "last built") || !reportHas(without, compose.Unsupported, "builds its image from source") {
		t.Fatalf("without a built image: %+v", without.Report)
	}
}

func TestBindMountBecomesVolume(t *testing.T) {
	p := planDokploy(t, compose.Options{BuiltImages: map[string]string{"web": "w:1"}, BindToVolume: true})
	web := service(t, p, "web")
	got := map[string]string{}
	for _, v := range web.Settings.Volumes {
		got[v.Name] = v.Path
	}
	if got["web-1"] != "/app/uploads" || got["web-2"] != "/shared" || got["cache"] != "/cache" {
		t.Fatalf("volumes = %v", got)
	}
	if p.BindSources["web-1"] != "../files/uploads" || p.BindSources["web-2"] != "/srv/shared" || len(p.BindSources) != 2 {
		t.Fatalf("bind sources = %v", p.BindSources)
	}
	if reportHas(p, compose.Unsupported, "from the server's disk") {
		t.Fatalf("a folder was still refused: %+v", p.Report)
	}
}

func TestStripDokployNetworkAndLabels(t *testing.T) {
	p := planDokploy(t, compose.Options{BuiltImages: map[string]string{"web": "w:1"}, StripDokploy: true})
	raw, _ := json.Marshal(p.Report)
	if strings.Contains(string(raw), "dokploy-network") || strings.Contains(string(raw), "traefik") {
		t.Fatalf("report still mentions Dokploy's network or labels: %s", raw)
	}
	if !reportHas(p, compose.Info, "web: labels were dropped") {
		t.Fatalf("the other label is not reported: %+v", p.Report)
	}
	if len(p.Services) != 2 {
		t.Fatalf("services = %+v", p.Services)
	}
}

func TestPlanUnchangedWithoutOptions(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"wordpress.yaml"} {
		file := load(t, name)
		a, errA := compose.Plan(ctx, file, nil)
		b, errB := compose.PlanWith(ctx, file, nil, compose.Options{})
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if errA != nil || errB != nil || string(ja) != string(jb) {
			t.Fatalf("%s: Plan and PlanWith differ:\n%s\n%s", name, ja, jb)
		}
	}
	if p := planDokploy(t, compose.Options{BuiltImages: map[string]string{"web": "w:1"}}); p.BindSources != nil || !reportHas(p, compose.Unsupported, "from the server's disk") {
		t.Fatalf("without options a folder must stay refused: %+v %v", p.Report, p.BindSources)
	}
}
