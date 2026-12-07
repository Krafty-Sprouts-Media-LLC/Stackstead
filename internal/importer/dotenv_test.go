// #575: Dokploy's env text is read as dotenv reads it.
package importer

import "testing"

func TestParseEnvAsDotenv(t *testing.T) {
	text := "export A=1\n" +
		"KEY=\"-----BEGIN KEY-----\nabc=\ndef==\n-----END KEY-----\"\n" +
		"ESC=\"line1\\nline2 \\\"q\\\"\"\n" +
		"LIT='a\\nb'\n" +
		"B64=YWJjZA==\n" +
		"WITH=value # a comment\n" +
		"# skipped\n" +
		"LAST=x"
	names, v, _ := parseEnv(text)
	want := map[string]string{
		"A":    "1",
		"KEY":  "-----BEGIN KEY-----\nabc=\ndef==\n-----END KEY-----",
		"ESC":  "line1\nline2 \"q\"",
		"LIT":  "a\\nb",
		"B64":  "YWJjZA==",
		"WITH": "value",
		"LAST": "x",
	}
	if len(names) != len(want) {
		t.Fatalf("names = %v", names)
	}
	for k, w := range want {
		if v[k] != w {
			t.Fatalf("%s = %q, want %q", k, v[k], w)
		}
	}
}

func TestUnknownReferenceStays(t *testing.T) {
	vars, stays := ResolveVariables("A=1", "", "X=${{project.MISSING}}\nY=${{project.A}}")
	if len(stays) != 1 || stays[0] != "X" || len(vars) != 1 || vars[0].Value != "1" {
		t.Fatalf("vars %v stays %v", vars, stays)
	}
}
