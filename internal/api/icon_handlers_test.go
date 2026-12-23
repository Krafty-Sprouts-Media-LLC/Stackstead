package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"
)

func pngOf(t *testing.T, w, h int) string {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	m.Set(w/2, h/2, color.NRGBA{200, 30, 30, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// iconsOf reads the workspace's icons by their kind.
func iconsOf(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()
	by := map[string]map[string]any{}
	list, _ := out["icons"].([]any)
	for _, x := range list {
		m := x.(map[string]any)
		by[m["kind"].(string)] = m
	}
	return by
}

func TestIcons(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	var server string
	_ = e.deps.Pool.QueryRow(context.Background(), `select id::text from servers where workspace_id = $1`, ws).Scan(&server)

	if _, out := e.do(c, "GET", base+"/icons", nil); len(iconsOf(t, out)) != 0 {
		t.Fatalf("icons before = %v", out)
	}
	put := func(body map[string]any) {
		t.Helper()
		if code, out := e.do(c, "PUT", base+"/icons", body); code != 200 {
			t.Fatalf("set %v = %d %v", body["mode"], code, out)
		}
	}
	put(map[string]any{"projectId": project, "mode": "upload", "png": pngOf(t, 40, 20)})
	put(map[string]any{"serverId": server, "mode": "library", "glyph": "cloud"})
	put(map[string]any{"mode": "initials", "letters": " ks ", "color": 3})
	_, out := e.do(c, "GET", base+"/icons", nil)
	by := iconsOf(t, out)
	if by["app"]["id"] != project || by["app"]["mode"] != "upload" || by["server"]["glyph"] != "cloud" || by["server"]["id"] != server ||
		by["workspace"]["letters"] != "KS" || by["workspace"]["color"] != 3.0 {
		t.Fatalf("icons = %v", out)
	}
	// The image is the server's own square copy.
	name := by["app"]["image"].(string)
	res, err := c.Get(e.srv.URL + base + "/icons/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || err != nil || cfg.Width != 40 || cfg.Height != 40 {
		t.Fatalf("image = %d %v, %v, %v; want a square PNG", res.StatusCode, res.Header, cfg, err)
	}
	// Changed again, then back to automatic: one row at most, and the old image is gone.
	put(map[string]any{"projectId": project, "mode": "initials", "letters": "B", "color": 0})
	if code, _ := e.do(c, "GET", base+"/icons/"+name, nil); code != 404 {
		t.Fatalf("the replaced image = %d, want 404", code)
	}
	put(map[string]any{"projectId": project, "mode": "auto"})
	if _, out := e.do(c, "GET", base+"/icons", nil); iconsOf(t, out)["app"] != nil {
		t.Fatalf("icons after automatic = %v", out)
	}
	var n int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary in ('Changed the workspace''s logo', 'Put web''s icon back to automatic') or summary like 'Put % back to automatic'`, ws).Scan(&n)
	if n != 2 {
		t.Fatalf("%d lines in Activity, want 2", n)
	}
}

func TestIconsRefused(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	for _, body := range []map[string]any{
		{"projectId": project, "mode": "upload", "png": base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>"))},
		{"projectId": project, "mode": "upload", "png": pngOf(t, 257, 10)},
		{"projectId": project, "mode": "upload"},
		{"projectId": project, "mode": "library", "glyph": "../x"},
		{"projectId": project, "mode": "initials", "letters": "<b"},
		{"projectId": project, "mode": "initials", "letters": "ABC"},
		{"projectId": project, "mode": "initials", "letters": "A", "color": 8},
		{"projectId": project, "mode": "favicon"},
	} {
		if code, _ := e.do(c, "PUT", base+"/icons", body); code != 422 {
			t.Errorf("%v = %d, want 422", body, code)
		}
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", base+"/icons", map[string]any{"projectId": project, "mode": "auto"}); code != 403 {
		t.Errorf("a developer = %d, want 403", code)
	}
	if code, _ := e.do(dev, "GET", base+"/icons", nil); code != 200 {
		t.Errorf("a developer reads them: %d", code)
	}
	if code, _ := e.do(e.client(), "GET", base+"/icons", nil); code != 401 {
		t.Errorf("signed out = %d, want 401", code)
	}
}

// Someone limited to other apps sees neither this app's icon nor its image.
func TestIconsOfHiddenApps(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, project, _, _ := mapSetup(t, e, c, ws)
	if code, out := e.do(c, "PUT", base+"/icons", map[string]any{"projectId": project, "mode": "upload", "png": pngOf(t, 16, 16)}); code != 200 {
		t.Fatalf("set = %d %v", code, out)
	}
	_, out := e.do(c, "GET", base+"/icons", nil)
	name := iconsOf(t, out)["app"]["image"].(string)
	dev, id := e.join(c, ws, "dev@example.com", "developer")
	mustExec(t, e, `update memberships set projects_limited = true where user_id = $1`, id)
	if _, out := e.do(dev, "GET", base+"/icons", nil); len(iconsOf(t, out)) != 0 {
		t.Fatalf("icons = %v, want none", out)
	}
	if code, _ := e.do(dev, "GET", base+"/icons/"+name, nil); code != 404 {
		t.Fatalf("image = %d, want 404", code)
	}
}
