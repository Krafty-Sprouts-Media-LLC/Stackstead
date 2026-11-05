# Stack versions (checked 2026-11-05)

Checked against official sources on 2026-11-05: go.dev, GitHub releases API, postgresql.org versions.json, the npm registry. Re-check before pinning anything in the real repo.

| Part | Role | Latest | Source |
|---|---|---|---|
| Go | Brain, helper, CLI | 1.27.3 (1.26.10 also supported) | go.dev/dl |
| Docker Engine | Runs apps | 29.9.3 (published 2026-11-03) | github.com/moby/moby releases |
| Caddy | Proxy + automatic HTTPS (embeddable Go module) | v2.11.9 (published 2026-11-05) | github.com/caddyserver/caddy releases |
| Railpack | Build from source, no config | v0.43.0 (2026-10-19), still 0.x | github.com/railwayapp/railpack releases |
| restic | Encrypted, deduplicated backups | v0.19.1 (2026-07-05) | github.com/restic/restic releases |
| PostgreSQL | Brain's database | 18 (18.6), supported until 2030-11-14 | postgresql.org/versions.json |
| MCP Go SDK | Built-in MCP server | v1.8.0 (2026-09-14) | github.com/modelcontextprotocol/go-sdk |
| React | Dashboard | 19.3.1 | npm |
| Vite | Dashboard build | 8.3.6 | npm |
| Tailwind CSS | Dashboard styling | 4.3.4 | npm |
| TypeScript | Dashboard language | 7.0.2 | npm |
| TanStack Router | Dashboard routing | 1.170.46 | npm |
| xterm.js (@xterm/xterm) | Web terminal | 6.0.0 | npm |

## Notes
- Railpack is still pre-1.0. Pin an exact version, and keep Dockerfile/Nixpacks-style fallbacks.
- Caddy 2.11.9 came out the same day as this check. Wait a few days or pin the previous patch for production.
- TypeScript 7 is the Go-native compiler. Check that the dashboard toolchain (Vite plugins, ESLint/Biome) supports it before adopting it.
