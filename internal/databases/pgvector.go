package databases

// pgvector on a database that runs without it (#1453). Its image is
// pgvector's, built on the official PostgreSQL image, on the same Debian
// release the database runs on now, so its text keeps sorting as before
// (the C library's collation) and its indexes stay right. The data stays as
// it is: the same major version reads the same files. Turning it off is not
// offered: the vector columns would go with the extension.

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// pgdg is the Debian release PostgreSQL's own packages were built for, as
// version() names it: "(Debian 18.1-1.pgdg13+2)".
var pgdg = regexp.MustCompile(`\.pgdg(\d+)\+`)

// debianNames are the Debian releases pgvector publishes images on, by number.
var debianNames = map[string]string{"12": "bookworm", "13": "trixie"}

// BaseOf is the Debian release a database runs on, from its version(), or
// an error people read when pgvector publishes no image on it.
func BaseOf(version string) (string, error) {
	m := pgdg.FindStringSubmatch(version)
	if m == nil {
		return "", actions.Invalid("Could not tell which Debian release this database runs on, so pgvector was not turned on.")
	}
	base, ok := debianNames[m[1]]
	if !ok {
		return "", actions.Invalid("This database runs on Debian " + m[1] + ", which pgvector publishes no image for yet, so it was not turned on.")
	}
	return base, nil
}

// ReleaseOf is the Debian release a PostgreSQL database runs on, from its
// version(), and whether it could be told: "bookworm" or "trixie", the two
// the official images are published on (#1656).
func ReleaseOf(version string) (string, bool) {
	m := pgdg.FindStringSubmatch(version)
	if m == nil {
		return "", false
	}
	base, ok := debianNames[m[1]]
	return base, ok
}

// WithRelease is d pinned to a Debian release, and the image and tag it runs
// (18-bookworm): a minor update of it stays on that release (#1656).
func WithRelease(d Settings, base string) (Settings, string, string) {
	d.Base = base
	image, tag, _ := postgresImage(d)
	return d, image, tag
}

// PGVectorCheck reads a database that may get pgvector, and refuses one
// that may not: not PostgreSQL, has it already, runs an image of its own,
// or is moving.
func PGVectorCheck(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (services.Service, Settings, error) {
	s, d, err := getDatabase(ctx, tx, c, id)
	if err != nil {
		return s, d, err
	}
	if d.Engine != Postgres {
		return s, d, actions.Invalid(s.Name + " is not PostgreSQL; pgvector is a PostgreSQL extension.")
	}
	if slices.Contains(d.Extensions, "pgvector") {
		return s, d, actions.Invalid(s.Name + " has pgvector already.")
	}
	if s.Image != "postgres" || s.LiveImage != "" && s.LiveImage != "postgres" {
		return s, d, actions.Invalid(s.Name + " runs an image of its own, not Stackstead's PostgreSQL, so pgvector can't be added to it here.")
	}
	if err := moves.Refuse(ctx, tx, HeldWords, s.ID); err != nil {
		return s, d, err
	}
	return s, d, nil
}

// WithPGVector is d with pgvector on base, and the image and tag it runs.
func WithPGVector(d Settings, base string) (Settings, string, string) {
	d.Extensions = append(slices.Clone(d.Extensions), "pgvector")
	d.Base = base
	image, tag, _ := postgresImage(d)
	return d, image, tag
}

// PGVectorBeforeStart turns pgvector on for a database that has not started
// yet: its first start runs pgvector's image, on the release new databases
// get.
func PGVectorBeforeStart(ctx context.Context, tx pgx.Tx, c actions.Call, s services.Service, d Settings) error {
	d, image, tag := WithPGVector(d, PGVectorBase)
	raw, _ := json.Marshal(d)
	_, err := tx.Exec(ctx, `update services set image = $3, tag = $4, settings = jsonb_set(settings, '{database}', $5::jsonb)
		where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, image, tag, raw)
	return err
}
