# 0026: Stackstead is open source, under Apache 2.0

**Context.** Decision 0008 (2026-11-06) kept the source private and offered no self-hosted edition. Since then the repository has become public and people outside the company have sent changes, while `LICENSE` still forbade anyone to run Stackstead.

**Decision (the owner, 2026-12-27).** This replaces points 2 and 3 of 0008, and the FSL it named.
1. **Open to everyone:** anyone may read, run, change and share Stackstead, under the **Apache License 2.0**.
2. **Contributors keep their copyright.** What they send is under the same licence.
3. **Selling:** the panel itself is not what will be sold. Hosting under the Stackstead name may come later; nothing is planned now.

**Why Apache and not the FSL.** The FSL protects a hosted panel from being resold, and that is no longer the plan. Apache is simple, widely trusted, and needs no separate agreement from contributors.

**What it costs.** Another company may run its own service on this code, and versions already released stay under this licence.

**Checked first (2026-12-27).** The whole history was scanned for secrets, and our code compared with the reference projects: the only shared code found is shadcn/ui (MIT), named in `NOTICE`. The libraries we use have licences that allow this.
