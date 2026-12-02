package compose

import "testing"

// #1229: the typed fields come from compose-go's own types, so a byte size,
// duration, number or switch anywhere in a service is settled, and text
// (environment, command, build) is kept as written.
func TestServiceFields_FromComposeGo(t *testing.T) {
	at := func(path ...string) *typedField {
		f := serviceFields
		for _, k := range path {
			switch {
			case f == nil:
				return nil
			case f.fields != nil:
				f = f.fields[k]
			default:
				f = f.elem
			}
		}
		return f
	}
	for _, p := range [][]string{
		{"mem_limit"}, {"mem_reservation"}, {"memswap_limit"}, {"shm_size"}, {"cpus"}, {"cpu_shares"}, {"cpu_count"},
		{"oom_score_adj"}, {"read_only"}, {"stop_grace_period"}, {"pids_limit"}, {"scale"},
		{"healthcheck", "interval"}, {"healthcheck", "timeout"}, {"healthcheck", "start_period"}, {"healthcheck", "retries"},
		{"ulimits", "nofile"}, {"ulimits", "nofile", "soft"},
		{"deploy", "replicas"}, {"deploy", "resources", "limits", "memory"}, {"deploy", "resources", "limits", "cpus"},
	} {
		if f := at(p...); f == nil || !f.typed {
			t.Errorf("%v is not typed", p)
		}
	}
	for _, p := range [][]string{{"image"}, {"cpuset"}, {"environment", "X"}, {"command"}, {"build"}, {"labels", "X"}, {"healthcheck", "test"}} {
		if f := at(p...); f != nil && f.typed {
			t.Errorf("%v is typed, want it kept as written", p)
		}
	}
}
