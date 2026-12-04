package deploys

import "testing"

// #925 review: BuildKit's step headers, with a stage, a platform, or
// neither; its own work and a step's other lines are not steps.
func TestBuildStepHeaders(t *testing.T) {
	for line, want := range map[string]string{
		"#5 [build 2/4] RUN npm ci":                     "build 2/4, RUN npm ci",
		"#7 [2/3] COPY . .":                             "2/3, COPY . .",
		"#9 [linux/amd64 build 3/4] RUN go build ./...": "linux/amd64 build 3/4, RUN go build ./...",
		"#1 [internal] load build definition":           "",
		"#5 CACHED":                                     "",
		"#5 0.512 added 120 packages":                   "",
	} {
		_, got, ok := buildStep(line)
		if !ok {
			got = ""
		}
		if got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}
