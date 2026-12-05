# 0019: A preview copy for each pull request

Date: 2026-12-03. Issue: #1306. Drawing: `redesign/v7/views/envs7.js` and `environments.js` (Copies & previews).

Status: approved by the owner on 2026-12-04 (revision 3 plus two additions: the preview builder's network, and IPv4-only preview networks). Revision 3. The owner's review of revision 1 (twelve points) is folded in below; each change is marked with its point number, such as **[R1]**. The secrets rule (**[R6]**) was decided by the owner on 2026-12-04 ("as proposed"). It is built in steps, each its own pull request; steps 1 to 3 went into release/1.7.0, and step 4 on goes into release/1.8.0. The page waits for the owner's review. This record was written as 0014 in #1311 and renumbered 0019 when it was brought into release/1.8.0 (0014 there is the rebuild-rehearsal decision).

## Context

The owner wants each pull request to get its own running copy of the app, at its own address, kept up to date as the pull request changes. The pull request is told the address. The copy goes away when the pull request closes.

The V7 drawings already show this in the app's "Copies & previews" settings group, with these rules:
- a switch;
- "Copied from";
- "Which parts";
- "Sleep when nobody visits";
- "Delete it";
- "Password on every preview";
- "At most at once";
- "From a fork";
- "Production's secret values never reach a preview".

Today an app can be copied by hand (`environment.copy`). A copy gets:
- the app's parts and settings;
- new, empty databases with their own passwords;
- the plain variables, but **no secret values**: those are listed as "secrets to set".

A copy can't be deleted yet. Pushes deploy through the GitHub App's `push` webhook.

## Production is a stored fact [R1] (built: #1348)

Today "production" is a name: several rules pick the copy named `production`, or else the first made. Previews lean on "not production" in several places, so production becomes a stored fact first.

**As built in #1348:**
- **The marker** is `projects.production_env_id`. It existed already for Notify settings, and holds exactly one copy per app.
- **Migration 00106:**
  - it fills the marker for every app (the copy named `production`, else the first made), so nothing changed for anyone;
  - it marks an app's first copy;
  - when the production copy is deleted, it moves the marker to the oldest copy left.
- **Changing it:** only an owner can move it, through the existing "Production is" line in the app's Notify settings (read-only below owner). The move is recorded in Activity. A preview will never be marked (refused when previews are built).
- **Every rule reads the marker, not the name:** alerts and limits, notifications, terminals, the app map, search, Deployments, stopped copies and log search.
- **Kept on moves:** a deleted app that is restored keeps its marked copy, and a Dokploy move marks Dokploy's default environment.
- **The test** `TestProduction_NoRuleReadsTheName` fails on any new rule that compares a copy's name with `production`.
- **The one exception left is addresses.** They still follow the copy's name. See "Addresses follow the production mark" below (#1351, proposed, not built).

## What a preview is

A preview is an ordinary copy (environment) of the app, named `pr-<number>`, made by the same code as `environment.copy`. It is marked as a preview (`environments.pull_request`) and tied to its pull request. It is never production.

Because it is an ordinary copy, these work for it as for any copy:
- deploys and logs;
- the address scheme;
- DNS records under the workspace's app domain;
- certificates;
- the copy switcher beside the app's name.

What a preview does **not** keep from its source is listed under "The copy".

## The rules (per app, in Copies & previews)

| Rule | Values | Default | Built now |
|---|---|---|---|
| A preview for each pull request | on / off | off | yes |
| Copied from | one of the app's copies, not a preview | the first copy that is not production, else production | yes |
| Which parts | Every part | Every part | "Every part" only (question 4) |
| Delete it | when the pull request closes / 3 days after | when it closes | yes |
| Password on every preview | on / off | on | yes |
| At most at once | 1 to 6 | 3 | yes |
| From a fork | ask an owner or admin first / never | ask | yes |
| Sleep when nobody visits | | | **not built, so not shown** (question 5) |

Only admins and owners change these, the same people who can copy an app today.

## Who is trusted [R5]

A pull request is **outside** (treated exactly like a fork everywhere below) when any of these is true:
- its head repository is not the base repository (by GitHub's repository id), or is null (the fork was deleted);
- its author is a bot: `user.type` is `Bot`. That covers Dependabot, Renovate and any GitHub App;
- its `author_association` is anything but `OWNER` or `MEMBER`. So `COLLABORATOR` (outside collaborators, and collaborators on a personal repository), `CONTRIBUTOR`, `FIRST_TIME_CONTRIBUTOR`, `FIRST_TIMER`, `MANNEQUIN` and `NONE` are all outside.

The rule is read from the pull request as GitHub returns it now (see "What starts one"), so a later change of association counts on the next delivery. The page and the comment say "from outside" rather than "from a fork" when the reason is the author.

## What starts one [R7]

GitHub sends a `pull_request` delivery to the existing webhook address. It is signed with the app's webhook secret and checked exactly as `push` is. Each delivery is recorded by its id, and a redelivery is never handled twice.

**A delivery is only a nudge.** Stackstead never acts on the delivery's action or its order. For each delivery it reads the pull request from GitHub (`GET /repos/{owner}/{repo}/pulls/{n}`) and acts on what that returns now:
- open or closed;
- the base repository and base branch;
- the head SHA;
- the author and association.

Two deliveries that arrive out of order both lead to the same read, so the newest state wins. The preview row keeps the head SHA it acted on; an update applies only when the SHA and state it read from are still the ones stored.

What the current state leads to:

| Pull request now | Base branch is the "Copied from" copy's branch | What happens |
|---|---|---|
| Open | yes | A preview exists for the current head SHA: made, queued (see Limits), or waiting for approval (outside) |
| Open | no | No preview. One that exists is deleted: this is a retarget away from the branch |
| Closed (merged or not) | either | The preview is deleted now, or 3 days later, per the rule |

So a retarget onto the branch makes a preview, and a retarget away deletes it. A new head SHA deploys the new commit (an outside one waits for approval again). The title shown follows the pull request.

The app must also match: the base repository is the app's repository by GitHub's repository id.

Draft pull requests get a preview like any other. Labels are not used.

### GitHub permissions

The GitHub App asks today for:
- contents: read;
- metadata: read;
- statuses: read;
- checks: write;
- deployments: write;
- the events `push`, `check_suite` and `check_run`.

Previews also need:
- **`pull_requests: write`**, to read pull requests and to write the one comment on each, through GitHub's issue comments API, which accepts this permission for pull requests;
- the **`pull_request`** event.

- **New installations:** the app manifest gains both.
- **Apps made before this change:** GitHub doesn't add permissions to an existing app by itself. The owner must:
  1. add both on the GitHub App's settings page;
  2. accept them on each installation.

  Stackstead reads what the installation has been granted (`GET /app/installations/{id}` returns `permissions` and `events`).
- **While either is missing:** the switch refuses to turn on. The group says which one is missing, with a link to the app's permissions page on GitHub.
- **If access is lost later:** see "When each step fails" [R12].

## The copy

When a pull request opens, Stackstead makes copy `pr-<n>` of the "Copied from" copy, on the same server, in one transaction. Nothing is left half-made on failure. It uses the same code as `environment.copy`.

**Parts and settings:** every part, with its settings, changed as follows.

**What a preview drops or caps [R3, R4]:**
- **One replica** per part, whatever the source runs.
- **No published host ports:** a preview's parts are reached only through the proxy at their preview address.
- **No schedules:** a part that is a scheduled job is not run in a preview (it is listed in the preview as "Not run in previews: scheduled job").
- **Default limits on every part**, whatever the source has: memory 512 MB, CPU 0.5 of a core, at most 256 processes. Where the source's own limit is lower, the lower one stays. The process limit is new: `DesiredService` gains `PidsLimit`, which the helper passes to Docker; a helper too old to understand it refuses to run the preview rather than run it without the limit.
- **No own domains:** a preview answers only at its Stackstead address.

**Databases:** each starts **new and empty**, with its own password. Data is never copied.

**Variables [R6, decided by the owner on 2026-12-04, "as proposed"]:**

| Kind | Inside pull request | Outside pull request (fork, bot, outside author) |
|---|---|---|
| Plain variables | copied from the "Copied from" copy | **none** |
| Secrets | **none, unless** the secret is marked **"In previews"** | **none, ever** |
| Stackstead's own values (the preview's empty databases' addresses and passwords, its own address) | yes | yes |

- **"In previews"** is a new switch per secret, **off by default** (opt-in). Turning it on lets that secret's value be copied into inside previews made from that copy. Turning it on widens who can read the value, so it needs the role that can reveal the secret (admin or owner) and is recorded in Activity. Turning it off is open to developers.
- **Production's secrets** can't be marked: the switch is only offered on copies that are not production (by the marker, [R1]), so production's secret values never reach a preview.
- **Plain variables reach inside (same-repository) pull requests only.** A fork, a bot or an outside author gets no variables at all, only Stackstead's own values, and its preview waits for an owner's or admin's approval bound to that commit (see "Outside pull requests").
- A part that needs a value the preview doesn't have doesn't start. The preview shows "Needs a value for X", and admins can set it on the preview's Variables like any copy's.

This replaces revision 1's "copied unless marked Not in previews". The existing "Production's secret values never reach a preview" line in the drawing stays true.

**Deploy:** the copy deploys the pull request's **head commit** at once. It builds from the base repository with the installation's token, fetching that commit by its SHA, which GitHub serves for pull requests (`refs/pull/<n>/head`), forks included. No branch is followed. Each new head deploys through the same queue as pushes: a newer commit replaces a queued older one.

## Builds [R2, R3]

Every preview build runs in a **separate preview builder** on the server: its own BuildKit container (`stackstead-buildkit-previews`) with its own cache volume. It never shares BuildKit cache with the app builder, in either direction:
- a preview build can't read production's cached layers;
- a preview build can't leave layers that a production build would reuse.

Within the preview builder:
- **Outside pull requests build with no cache at all:** no cache is read and none is kept, so one outside pull request can't poison the cache that another preview reads.
- Inside pull requests share the preview builder's cache with each other.

**Order:** production deploys go before preview builds. The preview builder takes one build at a time, and the deploy queue hands a server's next slot to a waiting deploy of a copy that is not a preview before any preview build. The preview builder has its own memory limit (1 GB), so a preview build can't starve the app builder.

**The preview builder is closed off like a preview (addition 1, owner's approval of revision 3).** A build of an outside pull request runs that pull request's code (its Dockerfile's `RUN` steps), so the builder gets the same walls as a running preview:
- The `stackstead-buildkit-previews` container is attached only to its own preview-labelled bridge network, `stackstead-previews-build`. It is never started with Docker's `--network host`, and never joins an app's network.
- BuildKit runs every build step in the builder container's own network namespace (its OCI worker, with no `network.host` entitlement granted), so the steps are behind the same rules.
- The helper adds the same `DOCKER-USER` and `INPUT` rules to that network's bridge as to a preview's (see "Previews can't reach the server"): no `169.254.0.0/16`, no host, no published ports, no other networks. Outbound internet stays open for fetching packages.
- The builder starts only once the rules are in place. If they can't be set, no preview builds on that server, as for a running preview.
- A test asserts the builder's container settings (its network, no host network mode, no `network.host` entitlement) and that its network gets the rules.

**Cleanup:** the preview builder's cache follows the same clean-up rules as the app builder's (size cap, nightly prune), with its own cap of 5 GB.

## Addresses follow the production mark [#1351] (approved by the owner 2026-12-04, "Approve as proposed")

### Today
A part's Stackstead address follows its copy's *name*:
- the copy named `production` gets the bare `<part>.<app domain>` (or `<part>.<ip>.sslip.io`);
- every other copy gets `<part>-<copy>.<…>`.

Three places do this: `domains.appHost`, `domains.TemporaryHost` and `apps.TakenNames`, plus the name check in `temporaryLabel`. Since #1348 the marked copy and the copy named `production` can differ. The bare address could then go to a copy that isn't production, and the production copy would answer only at `<part>-<copy>`.

### Proposal (the owner's recommendation)
**The bare address follows the mark.**
- The marked copy's parts get `<part>.<…>`.
- Every other copy keeps `<part>-<copy>.<…>`, including a copy that is named `production` but isn't marked.
- Previews are never marked, so they always get `<part>-pr-<n>`.
- `appHost`, `TemporaryHost`, `TakenNames` and the clash check in `temporaryLabel` all read `projects.production_env_id`. The name test above then allows only the default name of a new app's first copy.

**Moving the mark shows what moves, and waits for the owner.** The owner picks another copy in "Production is". Before anything changes, a sheet lists what will move, worked out from the live state:
1. **Addresses.** One line per part with a port, such as:
   - `web.shop.app` → now answers for *live* (was *production*);
   - *production*'s web is now at `web-production.shop.app`.

   Parts with no port, and scheduled parts, have no address and are not listed.
2. **DNS records (with an app domain).** The records Stackstead will make and remove in Cloudflare.
   - Under an app domain every host is one label, so the wildcard certificate covers it.
   - When both copies are on the same server, the records already point there. The sheet says "No DNS change: both copies are on the same server".
3. **Certificates (sslip.io only).** Each new `sslip.io` host needs its own Let's Encrypt certificate. The sheet says "Certificate pending for up to a few minutes, longer if sslip.io's shared limit is used up", because sslip.io is not on the Public Suffix List (see Certificates below).
4. **Own domains.** These stay on the part they belong to. Some point to the Stackstead address with a CNAME (`domains.RecordToAdd` advises a CNAME for names that aren't apex). If the two copies are on different servers, such a domain would land on a server that doesn't serve it.
   - The sheet runs the existing DNS check (`domains.Check`) on each own domain of the old production copy.
   - Each one that resolves through a moving address is named: "shop.example.com points to web.shop.app, which moves to live's server: it will stop reaching production's web. Point it to web-production.shop.app first."
   - Moving is still allowed. The sheet only warns.

The owner confirms with "Move production". The confirm carries a hash of the list.
- If anything changed in between (a deploy, a new part, a domain), the server works the list out again. When it differs, the confirm is refused with "What would move has changed. Check the list again."
- One transaction moves the mark and records the full list in Activity.
- The routes are sent to the servers, and the DNS records are made and removed after the commit, as for any address change today. A record Cloudflare refuses shows on the address as today (#562): the app answers at its `sslip.io` address until the record is there.

**At the upgrade, nothing stops answering.** Some apps' marked copy isn't named `production`: migration 00106 marked the oldest copy where no copy has that name.
- For those apps, the upgrade keeps the marked copy's current `<part>-<copy>` address as a **kept address** answering beside the new bare one.
- Activity says so once per app: "web now also answers at web.shop.app (production). web-live.shop.app keeps working."
- The owner can remove a kept address from the part's Addresses page. A kept address is never given to another copy while it is kept.
- So the upgrade changes no address that was answering.

**What fails:**
- Cloudflare refuses a record: the old address is removed only if Stackstead's record is still there and still points where Stackstead set it (#559). The new address shows its record problem as today.
- A server is offline: its routes arrive when its helper reconnects, as today.
- The list can't be worked out (the database errors): nothing moves, and the sheet says "Couldn't work out what would move. Nothing changed."

**Tests (when built):**
- the bare address goes to the marked copy, whatever the copy is named;
- a copy named `production` that isn't marked gets `<part>-production`;
- moving lists each address, record and affected own domain;
- a stale confirm is refused;
- after the upgrade, the old address keeps answering;
- `TakenNames` and the clash check read the mark.

### The other way (not recommended)
Keep addresses by name, as today. Moving the mark then never moves an address. But the bare address can belong to a copy that isn't production, and the dashboard calls the bare address "production's".

## The address [R10]

A preview is a copy named `pr-<n>`, so its parts get the existing copy addresses:
- with a workspace app domain: `<part>-pr-<n>.<app domain>`, such as `web-pr-12.kraftysprouts.app`. Stackstead makes its DNS record in Cloudflare, as for any copy;
- without one, previews are not offered (see Certificates).

**Label length:** a DNS label is at most 63 characters. When `<part>-pr-<n>` would be longer, the part name is cut and 6 characters of a hash of the full name are added, so the label stays under 63 and stays unique.

**Certificates:**
- **Under an app domain:** the workspace's wildcard certificate `*.<app domain>` already covers every `<part>-pr-<n>.<app domain>` (one label). No new certificate is made per preview, so Let's Encrypt's limits don't come into it.
- **Without an app domain (sslip.io):** each preview address would need its own certificate. `sslip.io` is **not** on the Public Suffix List (checked 2026-12-03), so Let's Encrypt counts every `*.sslip.io` certificate against one registered domain, `sslip.io`: 50 new certificates a week **shared with everyone in the world using sslip.io**. Others can use it up at any time, and previews would then sit in "Certificate pending" for days. So **previews need a workspace app domain**: without one, the switch refuses to turn on with "Previews need an app domain (Settings, Domains), so each preview is covered by its wildcard certificate" (question 10). If the app domain is removed later, no new previews are made and the group says why; existing ones keep their addresses until deleted.
- **Other Let's Encrypt limits** (300 new orders per account per 3 hours, 5 failed validations per host name per hour) don't apply to previews, as they make no orders.

**No HTTP while a certificate is pending:** a preview address is served only over HTTPS. Until its certificate is there:
- the address answers nothing on HTTP (no plain HTTP route for preview hosts);
- the preview shows "Certificate pending";
- the comment says "Certificate pending" and gives no address yet.

**Password on every preview (default on):**
- The first time the rules are saved, Stackstead makes one password for the app's previews.
- Admins can see or change it in the group.
- Every preview address asks for it.
- It is never written in the pull request comment.
- An outside pull request's preview always has the password, whatever the rule says.

**Search engines:** every preview address answers with `X-Robots-Tag: noindex`.

The drawing shows `pr-58-telema.<domain>`. I kept the existing copy scheme, `<part>-<copy>`, so one wildcard still covers everything (question 2).

## Previews can't reach the server [R8]

A preview runs code that nobody at the workspace has necessarily read. Its network is closed off from the server it runs on.

**How:**
- Each copy already has its own Docker bridge network. A preview's network is created with a label marking it a preview.
- The helper (root, under systemd) adds firewall rules for each preview network's bridge interface. It removes them when the network goes.
- **In `DOCKER-USER`** (forwarded traffic, checked before Docker's own rules), traffic coming in on the preview's bridge is dropped when it is going to:
  - `169.254.169.254` and the rest of `169.254.0.0/16` (cloud metadata and link-local);
  - any port the server publishes, matched by connection tracking's DNAT state (`-m conntrack --ctstate DNAT`). That covers other apps' published ports and the dashboard reached through the server's public address;
  - the server's private networks (RFC 1918 ranges that are not the preview's own network).
- **In `INPUT`** (traffic to the server itself), new connections coming in on the preview's bridge are dropped. That covers the bridge's gateway address, the server's other addresses, and the helper's own ports. Replies to connections the proxy opened are allowed, so the proxy can still reach the preview.
- Outbound internet stays open, so builds and apps can fetch what they need.
- **DNS (owner's post-merge review, point 4): previews use pinned public resolvers.** Cloud servers' own resolvers often sit inside the ranges dropped above (`169.254.169.253`, `169.254.169.254`, or a `10.x` address), and opening a hole for them would also open the metadata service's neighbourhood. So every preview container, and the preview builder, is started with its DNS set to `1.1.1.1` and `8.8.8.8` (Docker's `--dns`), and the drop rules get **no** exception for the host's resolvers. Docker's own resolver inside the network still answers the preview's part names (`web`, `db`) and forwards everything else to the pinned resolvers, over UDP and TCP 53 to the internet, which the rules leave open like any outbound traffic. What this costs: a preview can't resolve names that only the server's private resolver knows (split-horizon or internal names), which is wanted. If a server's provider blocks outbound DNS to public resolvers, previews there can't resolve and their build or start fails with the resolver's error, said as "Failed: the preview can't look up names (DNS to 1.1.1.1 and 8.8.8.8 is blocked here)". Tests: `TestPreviewContainers_PinnedResolvers` (every preview part's and the preview builder's container settings carry the two resolvers; app parts that aren't previews keep the server's) and `TestPreviewFirewall_NoResolverHole` (the rules written for a preview network have no accept for `169.254.0.0/16`, the RFC 1918 ranges or the host's resolvers from `/etc/resolv.conf`).
- The rules are written with `iptables` (or `iptables-nft`, whichever Docker uses), named by the network's id, and checked again on every helper start.
- **IPv4 only (addition 2, owner's approval of revision 3).** The rules above are `iptables` rules, so preview networks (and the preview builder's network) are made **IPv4-only**: created with IPv6 off, whatever the Docker daemon's defaults say. After creating one, the helper inspects it; if it has an IPv6 subnet or gateway anyway, it is removed and the preview fails as below, rather than running with an IPv6 path the rules don't cover. A container on an IPv4-only network has no IPv6 address or route, so it can't reach the server, its metadata service or other networks over IPv6. (`ip6tables` rules were the other choice; IPv4-only needs no second set of rules to keep in step.) A test asserts a preview network is made with IPv6 off and that one reporting IPv6 is refused.

**If the rules can't be set** (the server has no iptables, or Docker manages its firewall in a way the helper doesn't recognise), the preview **doesn't start**: it shows "Failed: the server's firewall can't close previews off, so none run here". Nothing runs unprotected.

## What the pull request is told [R11]

There is **one comment** per pull request. Stackstead writes it once and edits it as things change, so a busy pull request isn't flooded.

**On a private repository** it says:
- the address of the app's main part (with a password note when there is one);
- the state:
  - waiting for room (with why);
  - waiting for an owner or admin (outside);
  - certificate pending;
  - building;
  - ready;
  - failed (with the reason in a sentence);
  - deleted;
- a link to the deployment log in the dashboard.

**On a public repository** (the repository's `private` is false) it is generic:
- the address of the app's main part, and whether it asks for a password;
- the state, in fixed words only: "Waiting", "Waiting for approval", "Certificate pending", "Building", "Ready", "Failed", "Deleted";
- no server name, no control-server address or dashboard link, no failure reason and no build output. "Failed" adds only "An admin can see why in Stackstead."

Neither ever shows a password, a secret or a variable's value. 

## Cleanup when the pull request closes

When the pull request closes (merged or not) or is retargeted away, now or 3 days later per the rule, the preview copy is deleted:
- its parts stop and are removed, with their containers and volumes;
- its databases are removed with their data. Previews take no backups, so nothing is kept;
- its network and its firewall rules are removed;
- its DNS records under the app domain are removed;
- its comment then says "Deleted".

Nothing of the "Copied from" copy or of production is touched: deletion is by the preview copy's own id only, and refuses any copy that is not a preview.

**The daily check:** once a day, Stackstead asks GitHub which pull requests are still open, one call per repository (`GET /repos/{o}/{r}/pulls?state=open`, paged), not one per preview. A preview whose pull request is no longer open, or whose base branch changed, is handled as above. Rate limits: see the failure table [R12].

An admin can also delete a preview by hand. It comes back only on the next push or reopen.

Deleting a copy doesn't exist yet. This builds it for previews only. A hand-made copy keeps having no delete until its own issue.

## Limits [R3]

**At most N previews of an app at once** (1 to 6, default 3). A pull request over the limit **waits**, as the drawing says, rather than removing an older one. Its comment says "Waiting: 3 previews are running, the most this app allows. It starts when one closes." The oldest waiting one starts first (question 3).

**At most M previews on a server, across all apps** (default 4). It is counted before the app's own limit and waits the same way: "Waiting: this server already runs 4 previews."

**What counts:** a preview with a copy that is not being deleted. A preview stuck in "Deleting" (for example while the helper is offline) counts against neither limit [R12].

**Room on the server**, checked before a copy is made:
- memory: the server's memory, less what its running parts are limited to, must cover the preview's parts at their preview limits (512 MB each, or less);
- disk: at least 2 GB free.

Short of room, the preview waits and its comment says so. It is checked again every 15 seconds while something waits.

## Outside pull requests [R5, R9]

Outside code can read its preview's variables, and its build runs commands on the server. So, for an outside pull request:
- **"Ask an owner or admin first" (default):** the preview waits. The group shows "#61 from a fork waits for you" (or "from outside"), with **Allow this commit** and **Decline**, and the commit's SHA and message.
- **The approval is for the SHA the admin saw [R9]:** the Allow action carries that SHA. If the head moved meanwhile, it is refused with "#61 has a newer commit; look at it first".
- **An approval expires [R9]:** if the build hasn't started within 24 hours of the approval (for example, waiting for room), the approval lapses and it asks again.
- **A request expires [R12]:** an approval nobody answers in 7 days lapses: the preview shows "Not approved in 7 days", the comment says so, and nothing waits any more. The next push asks again.
- A new push asks again.
- **"Never":** nothing is made. The comment says previews are not made for outside pull requests here.
- Either way: no variables or secrets (only Stackstead's own values), the password always on, no build cache, and the server closed off as above.

## When each step fails [R12]

| Step | What fails | What happens |
|---|---|---|
| Delivery | Bad signature | Refused (401), as for `push`. Nothing is made |
| Delivery | Stackstead down or busy | GitHub retries or the owner redelivers. The daily check catches what was missed |
| Reading the pull request | GitHub refuses or is down | Nothing is changed. It is read again on the next delivery and by the daily check |
| Permissions | `pull_requests` or the event missing | The switch can't turn on, or the group says previews stopped, with the link to fix it on GitHub |
| Access lost mid-way | The installation is suspended or removed, the repository is taken out of it, or a permission is withdrawn | No new previews and no new deploys. The group says "GitHub access lost" with the link. Existing previews keep running for 3 days, because without access Stackstead can't tell whether their pull requests closed; after that they are deleted. Access back within 3 days: everything carries on and the daily check catches up |
| Copy | A name clash, a missing server or a database that can't be made | The transaction rolls back. The preview shows "Failed" with the reason, and the comment says so. It is tried again on the next push |
| Room or limits | Not enough memory or disk, or a limit reached | It waits, as in Limits |
| Firewall | The rules can't be set | The preview doesn't start (see "Previews can't reach the server") |
| Build or deploy | Build error, health check, release step | The preview shows "Failed" with the deployment's own reason and log link (private repository) or "Failed" alone (public). The copy is kept for the next push |
| Certificate | The wildcard certificate is not there yet or is being renewed and failing | "Certificate pending", retried with the wildcard's own retries. No HTTP meanwhile |
| Approval | Nobody answers | Lapses after 7 days, as in "Outside pull requests" |
| Comment | GitHub refuses or is down | The preview carries on. The group shows "Comment not posted: <reason>", and it is retried at the next state change |
| Cleanup | The helper is offline | The preview shows "Deleting" and counts against no limit. It is retried until the helper confirms; the DNS records go once its routes are gone |
| Cleanup | Cloudflare refuses a record delete | Noted on the DNS problems line as today. The record is retried by the existing sweep |
| Daily check | GitHub rate limit (403 or 429 with `X-RateLimit-Remaining: 0` or `Retry-After`) | The check stops and resumes after the reset time GitHub gives. A rate-limited answer is never read as "closed", so nothing is deleted because of it. Conditional requests (`If-None-Match`) keep repeated pages from counting |

## Outside assumptions

| Assumption | True? | If it isn't |
|---|---|---|
| GitHub sends `pull_request` deliveries signed with the app's webhook secret (`X-Hub-Signature-256`) | Yes, the same as `push` | Unsigned or wrongly signed deliveries are refused |
| `GET /repos/{o}/{r}/pulls/{n}` works with `pull_requests: read` or write and returns `state`, `base`, `head.sha`, `head.repo`, `user.type`, `author_association` | Yes | The pull request isn't acted on; the failure table's "Reading the pull request" row |
| The issue comments API works with `pull_requests: write` for pull requests | Yes, GitHub documents pull requests as accepting either `issues` or `pull_requests` write for comments | The comment step fails as in the table. The preview still works |
| A fork's head commit can be fetched from the base repository by SHA | Yes, GitHub keeps `refs/pull/<n>/head` in the base repository | The build fails with git's reason |
| `author_association` is `OWNER` or `MEMBER` only for the repository's owner and its organisation's members | Yes, per GitHub's documentation | A wrong value could only make a pull request outside, never inside: anything not those two is outside |
| The helper runs as root and Docker's iptables chains (`DOCKER-USER`) exist | Yes for servers installed by `install.sh` with Docker's default firewall | Previews don't start on that server, as in the Firewall row |
| `sslip.io` is on the Public Suffix List | **No** (checked 2026-12-03): the 50 certificates a week for `sslip.io` are shared worldwide | Hence previews need an app domain |
| The workspace's wildcard certificate `*.<app domain>` covers one label, `<part>-pr-<n>` | Yes, a wildcard covers exactly one label | n/a |
| Docker passes a process limit (`PidsLimit`) to the container | Yes, on every supported Docker | The helper refuses to run the preview |

## Not built now

- **"Sleep when nobody visits"** (waking on the next visit needs the proxy to hold the request while the parts start).
- **"Only its code"** (a preview using the copied-from databases).
- **"Copy the data".**
- **Deleting hand-made copies.**
- **A setting for the per-server limit** (fixed at 4 for now, question 6).

None of these is shown on the page until it is built.

## Questions for review (each with the default that will be built)

1. **[R6] Secrets: decided** (owner, 2026-12-04, "as proposed"): secrets opt in per secret ("In previews", off by default, not offered on production); plain variables reach same-repository previews only; fork and bot pull requests get no variables and wait for an approval bound to that commit.
2. **Address:** `<part>-pr-<n>.<app domain>` (the existing copy scheme), not `pr-<n>-<app>.<domain>` as drawn. *Default: the existing scheme.*
3. **Over the limit:** a new pull request waits until one closes (the drawing), instead of the oldest being removed (the issue). *Default: it waits.*
4. **Which parts:** only "Every part" for now (new, empty databases). *Default: "Every part"; the "Only its code" line is not shown.*
5. **Sleep:** not built, so not shown. *Default: previews run until deleted.*
6. **[R3] Per-server limit:** 4 previews per server across all apps, fixed, with no setting shown (it isn't drawn). *Default: fixed at 4.*
7. **[R1] Changing which copy is production:** built in #1348 as the existing "Production is" line in Notify settings, owner only. *As built.*
8. **[R3] Preview limits:** 512 MB, 0.5 CPU and 256 processes per part, or the source's lower limit. *Default: those figures.*
9. **[R5] `COLLABORATOR`:** counted as outside, which also makes collaborators on a personal repository outside. *Default: outside.*
10. **[R10] Previews need a workspace app domain** (sslip.io's shared Let's Encrypt limit, above). *Default: the switch refuses without one.*
11. **[#1351] Addresses and the production mark: approved** (owner, 2026-12-04, "Approve as proposed"). The bare address follows the mark. Moving the mark lists the addresses, DNS records, sslip.io certificates and own domains that move, and waits for "Move production" with the list's hash. At the upgrade, a marked copy's old `<part>-<copy>` address is kept answering beside the new bare one. Built in its own PR into release/1.7.0, before previews' routing.

## Additions from the owner's review of step 4b (#1401)

Built in step 4c-1, each with a test:

1. The walls also block 0.0.0.0/8, 198.18.0.0/15, multicast (224.0.0.0/4) and 240.0.0.0/4, and every Docker address pool or Docker network subnet outside the private ranges, read from Docker each time the walls are made.
2. If a heal can't make a preview's walls, its running services are stopped rather than left running unwalled. The helper reads the firewall every second while it keeps preview walls and, when a kept preview's rules or jumps are gone (for example after a firewalld reload), heals at once instead of waiting for the next round.
3. A server whose Docker is older than 26 gets no previews (older Docker leaves IPv6 link-local addresses inside containers); the helper says why and does not offer the previews capability.
