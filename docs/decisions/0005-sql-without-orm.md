# 0005: Plain SQL with pgx, no ORM

**Context.** The owner asked why there is no ORM (for example Prisma, which the owner uses in TypeScript projects). The backend is Go and the database is PostgreSQL 18.

**Decision.**
- Database code is hand-written SQL run through `pgx` v5.
- Schema changes are numbered SQL migration files run by `goose`.
- Each package owns its queries in a small store type (`servers.Store`, `tenancy.Store`, and so on).

**Why.**
- **Safety is visible.** Every query on a workspace's data must filter by `workspace_id`. In plain SQL that filter is on the page, where a reviewer or a test can see it. An ORM can hide or forget it.
- **PostgreSQL features matter here**: `date_bin` for metrics, `on conflict`, arrays, `jsonb`, transactions spanning an action and its Activity row. ORMs tend to fight these.
- **Go norm.** SQL-first is the common Go practice, and it keeps dependencies small.
- **Reviewable migrations.** Migrations are SQL that can be read and tested like code.

**Rejected.**
- **GORM and ent** hide queries and add runtime magic.
- **Prisma** is TypeScript-only, and the server is Go.

**Revisit.** If query boilerplate grows, adopt **sqlc**. It generates typed Go functions from the same SQL files, which gives Prisma-like type safety while staying SQL-first. Adopting it would not change the schema or the migrations.

**Consequences.** Slightly more code per query, in exchange for full control and visible tenant scoping.
