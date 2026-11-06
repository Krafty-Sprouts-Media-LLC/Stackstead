# 0009: How servers run apps (Phase 2 runtime)

**Context.** Phase 2 runs the owner's apps on the servers Stackstead watches (design `docs/superpowers/specs/2026-11-06-phase-2-run-services-design.md`). The design left four choices to the builder:
- how containers run;
- whether Caddy is embedded in the helper or runs beside it;
- who obtains DNS-01 certificates;
- how Stackstead's Docker objects are told apart from everything else on a server.

**Decision.**
1. **Docker Engine from Docker's own apt repository.** The helper installer adds it when it is missing (`docker-ce`, `docker-ce-cli`, `containerd.io`, key in `/etc/apt/keyrings/docker.asc`). The version is not pinned: servers get the current stable Engine (29.9.3 on 2026-11-06). The helper talks to it through the Docker Engine Go client, never by running the `docker` command.
2. **Caddy runs as a container, not inside the helper.** It is `stackstead-proxy`:
   - host network, `restart=unless-stopped`;
   - data volume `stackstead-proxy-data`;
   - its admin API on `127.0.0.1:2019` only;
   - the helper writes the whole configuration with `POST /load`.

   The image is pinned to **`caddy:2.11.7`** (released 2026-10-03). Each pin is the newest 2.11.x patch at least 7 days old when it is chosen, so a broken patch has time to be noticed and withdrawn. The pin changes with a Stackstead release, never by itself.
3. **HTTP-01 certificates come from Caddy on each server. DNS-01 and wildcard certificates come from the control server.** The control server holds the Cloudflare token, so it obtains these (certmagic with libdns/cloudflare), stores them sealed, and pushes them to helpers in the desired state. The Cloudflare token never leaves the control server.
4. **Names and labels.**
   - Every container, network and volume Stackstead creates carries `stackstead.managed=true`, `stackstead.workspace`, `stackstead.environment` and `stackstead.service`.
   - Containers are named `ss-<serviceShortID>-<deploymentShortID>-<n>`, and environment networks `ss-env-<envShortID>`.
   - The helper never changes or removes a Docker object without `stackstead.managed=true`, so other containers on the server are safe.
5. **Swap on small servers (#51).** Both installers add `/swapfile` on servers under 8 GiB of memory that have no swap. The file is as large as memory, at most 4 GiB, and is added only with 5 GiB of disk to spare beyond it. They also set `vm.swappiness=10`. `--no-swap` skips it.

**Why.**
- **A separate Caddy container:**
  - it updates on its own schedule;
  - a proxy crash cannot take the helper down;
  - the helper stays small.

  The admin API gives the same control as embedding, without building Caddy modules into the helper.
- **DNS-01 on the control server:** helpers never hold DNS provider tokens, so a compromised app server cannot change the owner's DNS.
- **Labels:** many servers already run other containers (Dokploy's, or the owner's own). The `stackstead.managed=true` rule makes "never touch what we did not create" a check in code, not a convention.

**Revisit when:**
- **A Caddy feature needs a plugin.** Then build a custom image (`xcaddy`) and pin its digest.
- **Docker Engine stops supporting a system Stackstead supports.**
- **Servers need another container runtime** (Podman).
