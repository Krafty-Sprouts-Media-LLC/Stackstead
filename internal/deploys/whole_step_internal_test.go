// Tests which failed steps are the whole deployment's, so one alert says
// them, and which are a part's own (#1862).
package deploys

import "testing"

// Every step value a deployment can fail at. A new step must be added here
// and told apart on purpose: unknown ones are a part's own.
func TestWholeDeployStep_EveryStepValue(t *testing.T) {
	whole := []string{"checks", "pull", "folders", "before", "after", "release", "deploy",
		"snapshot:0190aaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "backup:0190aaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "moment:0190aaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
	own := []string{"start", "health", "switch", "stop", "build", "build:0190aaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"start:0190aaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "health:0190aaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"imageFolders", "restart", "somethingNew", ""}
	for _, s := range whole {
		if !wholeDeployStep(s) {
			t.Errorf("%q is told as a part's own failure, want the whole deployment's", s)
		}
	}
	for _, s := range own {
		if wholeDeployStep(s) {
			t.Errorf("%q is told as the whole deployment's failure, want a part's own", s)
		}
	}
}

// The hooks read as their own steps in a sentence (#1863).
func TestStepName_Hooks(t *testing.T) {
	for key, want := range map[string]string{"before": "before-release", "after": "after-deploy", "release": "release", "build:x": "build"} {
		if got := stepName(key); got != want {
			t.Errorf("stepName(%q) = %q, want %q", key, got, want)
		}
	}
}
