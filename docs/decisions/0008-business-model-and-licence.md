# 0008: Business model and licence

**Replaced in part by [0026](0026-open-source.md) (2026-12-27): Stackstead is open source, under Apache 2.0.**

**Context.** The spec (section 10) proposed a free self-hosted edition, with revenue from a hosted control server and add-ons, but the owner had not confirmed it. Three routes were weighed on 2026-11-06:
- **Managed hosting** (the Cloudways model): reselling servers with Stackstead on top. The most revenue per customer, but the most liability, support, fraud and cash-flow risk.
- **A hosted control panel** (the Laravel Forge, Ploi or Coolify Cloud model): customers bring their own servers, and Stackstead charges per connected server.
- **Internal only:** Stackstead runs the owner's own products, and business effort goes elsewhere.

**Decision.** The owner chose the following:
1. **Order:**
   - first, Stackstead runs the owner's own systems (Milestone A);
   - then it is sold as a **hosted control panel**, priced per connected server;
   - managed hosting may follow for one niche, only if the hosted panel shows demand.
2. **No free self-hosted edition for now.** Self-hosting stays possible technically, and the owner's own servers use it, but it is not offered to the public.
3. **The source stays private**, under a proprietary licence: `LICENSE`, "All rights reserved". Customers of the hosted panel never receive the code; their servers download only the helper, from the panel itself (`/install.sh`).

**Why.**
- **Liability:** the hosted panel carries the least of it. Helpers connect out, so the operator never holds anyone's SSH keys, and backup keys stay on customers' servers (spec section 5.8), so the operator cannot read their data.
- **Fit:** Stackstead is already built for this route, with multi-tenant workspaces and an instance admin as the operator.
- **No public code needed:** without a free edition, publishing the source gains little. Closed products such as Forge and Ploi sell well this way.

**Revisit when:**
- a free self-hosted edition is wanted. Then publish under the **FSL** (Functional Source License), which allows free use and self-hosting but no competing hosted service, and turns each version into Apache 2.0 after two years. This is the owner's preferred licence for that case. Before publishing:
  - scan the full git history for secrets;
  - confirm no third-party reference code is in the repository;
  - switch `LICENSE`.
- the hosted panel is ready to sell. Then billing, signup, an operator console, terms of service, a data processing agreement (GDPR) and limits of liability are needed (spec section 10).

**Consequences.**
- **Releases (#41):** public downloads are no longer needed. The helper comes from each control server, and the owner installs control servers from private builds (`--from`) or from private GitHub releases fetched with a token.
- **Unchanged from the spec:** monitoring, backups, alerts and restore are never paywalled. They are part of every plan.
- **Not legal advice:** the licence text is a standard proprietary notice. Have a lawyer review it, and the customer terms, before selling.
