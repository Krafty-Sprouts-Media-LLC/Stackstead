// Opening every secret of one kind at once, for masking the control server's
// own log (#1259): what it holds must not show in the lines it shows admins.
package secrets

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Querier runs a query; a pool or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// OpenRows opens every secret query finds, in the forms a log may show it
// (Forms). The query returns (id uuid, sealed bytea, flag bool); aad names
// each row's purpose from its id and flag. A row that will not open is
// skipped: it shows nothing a log could hold.
func OpenRows(ctx context.Context, q Querier, box *Box, query string, aad func(id uuid.UUID, flag bool) string) ([]string, error) {
	return openRows[bool](ctx, q, box, query, aad)
}

// OpenRowsKeyed is OpenRows for secrets sealed with a text part beside the
// id: the query returns (id uuid, sealed bytea, part text).
func OpenRowsKeyed(ctx context.Context, q Querier, box *Box, query string, aad func(id uuid.UUID, part string) string) ([]string, error) {
	return openRows[string](ctx, q, box, query, aad)
}

func openRows[T any](ctx context.Context, q Querier, box *Box, query string, aad func(uuid.UUID, T) string) ([]string, error) {
	rows, err := q.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var sealed []byte
		var part T
		if err := rows.Scan(&id, &sealed, &part); err != nil {
			return nil, err
		}
		if len(sealed) == 0 {
			continue
		}
		b, err := box.Open(sealed, aad(id, part))
		note(ctx, query, id, err == nil)
		if err == nil {
			out = append(out, Forms(b)...)
		}
	}
	return out, rows.Err()
}
