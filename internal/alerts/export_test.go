// Gives the external tests a look at what is unexported.
package alerts

import (
	"context"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// RouteOf is route, for tests.
func (e *Engine) RouteOf(ctx context.Context, q db.Querier, a Alert) notify.Route {
	return e.route(ctx, q, a)
}

// GrowthCheck runs only Memory keeps growing, for tests.
func (r *Rules) GrowthCheck(ctx context.Context) error {
	svcs, err := r.watchedServices(ctx)
	if err != nil {
		return err
	}
	return r.growthRule(ctx, svcs, r.now())
}

// DiskCacheLine is diskCacheLine, for tests.
func DiskCacheLine(bytes int64) string { return diskCacheLine(bytes) }

// Stored is a with the id of its stored alert, as it is when being resolved.
func (a Alert) Stored(id uuid.UUID) Alert { a.id = id; return a }
