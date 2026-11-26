//go:build !linux

package agent

// isTmpfs is false off Linux: databases run on Linux servers only.
func isTmpfs(string) (bool, error) { return false, nil }
