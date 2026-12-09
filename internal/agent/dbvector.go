package agent

// pgvector in a database Stackstead runs with it (#1453). Its extension is
// not trusted, so an app's own user (#740) may not make it: the helper makes
// it as the database's main user, which is the container's superuser, in
// the app's database only (POSTGRES_DB), the first time it reads a running
// database on pgvector's image without it. A database restored, copied or
// moved onto that image gets it the same way, and a dump already carries
// it (CREATE EXTENSION IF NOT EXISTS vector).

import (
	"bytes"
	"context"
	"errors"
	"strings"
)

// makeVectorSQL makes the extension; one already made is left as it is.
// In public, whatever the user's search_path says, so every app finds it
// where pgvector's own guide puts it (#1494 item 2).
const makeVectorSQL = `/* stackstead */ create extension if not exists vector schema public`

// makeVector makes pgvector's extension in db, as user.
func makeVector(ctx context.Context, ex ContainerExec, name, user, db string) error {
	if se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", user, "-d", db, "-v", "ON_ERROR_STOP=1", "-c", makeVectorSQL}, nil, &bytes.Buffer{}); err != nil {
		return errors.New(pgError(se, err))
	}
	return nil
}

// aboutServer reads the server's version(), as the owner: its words name
// the Debian release PostgreSQL was built for ("...(Debian 18.1-1.pgdg13+2)").
func aboutServer(ctx context.Context, ex ContainerExec, name, owner, db string) (string, error) {
	var out bytes.Buffer
	if se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-tA", "-U", owner, "-d", db, "-c", "/* stackstead */ select version()"}, nil, &out); err != nil {
		return "", errors.New(pgError(se, err))
	}
	return strings.TrimSpace(out.String()), nil
}
