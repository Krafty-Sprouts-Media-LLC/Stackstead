// Tests that build messages survive the trip between control server and helper.
package proto_test

import (
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestBuildMessages_RoundTrip(t *testing.T) {
	at := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	roundTrip(t, proto.TypeJob, proto.Job{ID: "j1", Kind: proto.JobBuild, Timeout: time.Hour, Build: &proto.BuildJob{
		RepoURL: "https://github.com/acme/booking.git", Commit: "0123456789abcdef0123456789abcdef01234567", Token: "t",
		Dockerfile: "api/Dockerfile", Context: "api", Tag: "stackstead/0190aaaa:0190bbbb-0123456-d0190cccc",
		Args: map[string]string{"NODE_ENV": "production"}, Secrets: map[string]string{"NPM_TOKEN": "s"},
		Platform: "linux/amd64", StepKey: "build:svc1",
	}})
	roundTrip(t, proto.TypeJobLog, proto.JobLog{JobID: "j1", StepKey: "build:svc1", Started: true, Lines: []string{"#1 [internal] load build definition from Dockerfile"}, At: at})
	roundTrip(t, proto.TypeJobResult, proto.JobResult{ID: "j1", OK: true, Step: "build", Digest: "sha256:abc"})
}
