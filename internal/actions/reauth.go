package actions

import "context"

// reauthKey marks a call whose person gave their password (and code) again,
// in the handler, just before it (#251, as #36). Actions that need it check
// Reauthed and refuse a call that did not pass there.
type reauthKey struct{}

// WithReauth marks ctx as carrying a call whose person signed in again.
func WithReauth(ctx context.Context) context.Context {
	return context.WithValue(ctx, reauthKey{}, true)
}

// Reauthed reports whether ctx carries a call whose person signed in again.
func Reauthed(ctx context.Context) bool { ok, _ := ctx.Value(reauthKey{}).(bool); return ok }
