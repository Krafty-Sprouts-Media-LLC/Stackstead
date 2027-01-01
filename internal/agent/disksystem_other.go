//go:build !unix

package agent

import "context"

// systemSize is measured on a server only.
func systemSize(context.Context, string, []string) (int64, bool) { return 0, false }
