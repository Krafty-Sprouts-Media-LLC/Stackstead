package agent

import "testing"

func TestLevelGuess(t *testing.T) {
	for text, want := range map[string]string{
		"2026-11-18 ERROR could not connect":             "error",
		"[ERR] disk full":                                "error",
		`time=10:00 level=error msg="boom"`:              "error",
		`{"level":"error","msg":"boom"}`:                 "error",
		"java.lang.NullPointerException at Foo.bar":      "error",
		"panic: runtime error: index out of range":       "error",
		"Traceback (most recent call last):":             "error",
		"FATAL: the database system is shutting down":    "error",
		"WARNING: memory is low":                         "warn",
		`level=warn msg="slow query"`:                    "warn",
		"GET /health 200 3ms":                            "",
		"processed 0 errors and 0 warnings in the batch": "",
	} {
		if got := Level(text); got != want {
			t.Errorf("Level(%q) = %q, want %q", text, got, want)
		}
	}
}
