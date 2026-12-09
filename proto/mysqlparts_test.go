package proto

import "testing"

// #1463 item 34: a 1.9 helper ran MySQL parts' jobs before it said so.
func TestRunsMySQLPartsFor19Helpers(t *testing.T) {
	for v, want := range map[string]bool{
		"1.9.0": true, "v1.9.1": true, "1.10.0": true, "2.0.0": true, "1.9.0-rc.1": true,
		"1.8.5": false, "0.9.0": false, "dev": false, "": false,
	} {
		if got := (Hello{AgentVersion: v}).RunsMySQLParts(); got != want {
			t.Errorf("a %q helper runs MySQL parts = %v, want %v", v, got, want)
		}
	}
	if !(Hello{AgentVersion: "dev", Caps: &HelperCaps{MySQLParts: true}}).RunsMySQLParts() {
		t.Error("a helper that says it can was refused")
	}
}
