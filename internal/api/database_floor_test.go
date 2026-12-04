// #1034 re-review: the dashboard's memory picker reads the least memory
// limit from the server, so it never offers one the server refuses.
package api_test

import "testing"

func TestDatabaseServiceSaysItsMemoryFloor(t *testing.T) {
	e := newServerEnvChange(t, nil, nil)
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	for engine, want := range map[string]float64{"postgres": 256 << 20, "redis": 64 << 20} {
		_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": engine + "-db", "engine": engine, "version": map[string]string{"postgres": "18", "redis": "8"}[engine]})
		id, _ := d["id"].(string)
		if code, out := e.do(c, "GET", base+"/services/"+id, nil); code != 200 || out["minMemoryBytes"] != want {
			t.Fatalf("%s: %d minMemoryBytes = %v, want %v", engine, code, out["minMemoryBytes"], want)
		}
	}
}
