package compose_test

import "testing"

// A one-line command taken from another service of the file is filled in as
// a line too, or a value holding spaces reaches the program cut up (#1451).
func TestPlan_ExtendedServiceKeepsItsCommandLine(t *testing.T) {
	p := plan(t, []byte(`services:
  base:
    image: busybox:1
    command: serve --name ${TITLE:-two words}
  short:
    extends: base
  long:
    extends: {service: base}
  twice:
    extends: {service: long}
  own:
    extends: {service: base}
    command: ["serve", "${OTHER:-x}"]
`), nil)
	const line = "serve --name ${TITLE:-two words}"
	for name, want := range map[string]string{"base": line, "short": line, "long": line, "twice": line, "own": ""} {
		s := svc(p, name)
		if s == nil {
			t.Fatalf("%s: not planned", name)
		}
		if s.Settings.CommandLine != want {
			t.Errorf("%s: command line %q, want %q", name, s.Settings.CommandLine, want)
		}
		if !s.Settings.FillCommand {
			t.Errorf("%s: its command is not filled in", name)
		}
	}
}
