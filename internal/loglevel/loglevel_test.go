package loglevel

import "testing"

func TestClassify(t *testing.T) {
	for text, want := range map[string]string{
		"2026-11-18 ERROR could not connect":             Error,
		"[ERR] disk full":                                Error,
		`time=10:00 level=error msg="boom"`:              Error,
		`{"level":"error","msg":"boom"}`:                 Error,
		`{"level":50,"msg":"pino error without word"}`:   Error,
		`{"level":60,"msg":"x"}`:                         Error,
		`{"level":40,"msg":"slow"}`:                      Warn,
		`{"level":30,"msg":"started"}`:                   Info,
		`{"level":20,"msg":"started"}`:                   Debug,
		`{"severity":"WARNING","msg":"x"}`:               Warn,
		`level=warn msg="slow query"`:                    Warn,
		`lvl=dbg msg="cache hit"`:                        Debug,
		`level="debug" msg="cache hit"`:                  Debug,
		"2026-11-18T10:00:00Z [DEBUG] cache hit":         Debug,
		"2026-11-18 10:00:00 INFO listening on :8080":    Info,
		"WARN: memory is low":                            Warn,
		"WARNING: memory is low":                         Warn,
		"java.lang.NullPointerException at Foo.bar":      Error,
		"panic: runtime error: index out of range":       Error,
		"Traceback (most recent call last):":             Error,
		"GET /health 200 3ms":                            Info,
		"":                                               Info,
		"processed 0 errors and 0 warnings in the batch": Info,
		// Never quieter than the words: a debug line that mentions an error
		// stays an error, and an info line that says error is an error.
		`level=debug msg="retry after error"`: Error,
		`{"level":"info","msg":"fatal: x"}`:   Error,
		// Not a level: "log" in a path, "dbg" inside a word.
		"writing to /var/log/app.txt": Info,
	} {
		if got := Classify(text); got != want {
			t.Errorf("Classify(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestAtLeast(t *testing.T) {
	if !AtLeast(Error, Warn) || !AtLeast(Warn, Warn) || AtLeast(Info, Warn) || AtLeast(Debug, Info) {
		t.Error("AtLeast ranks wrongly")
	}
	if !AtLeast(Debug, "") {
		t.Error("an empty minimum keeps every line")
	}
}

func TestClassifyPlainWordsAreNotLevels(t *testing.T) {
	for _, text := range []string{"fine, the cache is warm", "log rotated", "verbose output enabled", "notice me"} {
		if got := Classify(text); got != Info {
			t.Errorf("Classify(%q) = %q, want info", text, got)
		}
	}
}
