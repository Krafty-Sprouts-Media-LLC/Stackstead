//go:build !linux

package agent

// OpenKmsg has no kernel log to read off Linux.
func OpenKmsg(func(string, ...any)) func() ([]string, bool) { return nil }
