package dbtest

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// ErrCut is what rows read through Cut end with.
var ErrCut = errors.New("the connection ended while reading")

// Cut is q, except that the rows of a query that contains Query end before
// the first one with ErrCut, as when the connection ends midway.
type Cut struct {
	db.Querier
	Of  string
	Hit bool // it was asked
}

// Query is q's, cut short when it is the one to cut.
func (c *Cut) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	rows, err := c.Querier.Query(ctx, sql, args...)
	if err != nil || !strings.Contains(sql, c.Of) {
		return rows, err
	}
	c.Hit = true
	rows.Close()
	return cutRows{rows}, nil
}

type cutRows struct{ pgx.Rows }

func (cutRows) Next() bool { return false }
func (cutRows) Err() error { return ErrCut }
