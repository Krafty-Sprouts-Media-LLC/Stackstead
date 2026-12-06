package agent

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Owner's review of #1414: a part of an environment the desired state names
// as a preview is refused unless it comes marked as a preview, so nothing
// of a pull request's starts outside the walls; other parts are untouched.
func TestPreviewGuard(t *testing.T) {
	r := &Reconciler{}
	r.desired.PreviewEnvironments = []string{"env-pr-7"}
	part := func(env string, preview bool) proto.DesiredService {
		return proto.DesiredService{Name: "web", Preview: preview, Labels: map[string]string{proto.LabelEnvironment: env}}
	}
	if err := r.previewGuard(part("env-pr-7", false)); err == nil {
		t.Fatal("a preview's part not marked as one was let through")
	}
	if err := r.previewGuard(part("env-pr-7", true)); err != nil {
		t.Fatalf("a preview's part marked as one: %v", err)
	}
	if err := r.previewGuard(part("env-prod", false)); err != nil {
		t.Fatalf("an ordinary part: %v", err)
	}
	if err := r.previewGuard(proto.DesiredService{Name: "web"}); err != nil {
		t.Fatalf("a part with no environment label: %v", err)
	}
}
