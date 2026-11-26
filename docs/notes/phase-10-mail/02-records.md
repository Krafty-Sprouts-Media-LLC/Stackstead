# Phase 10 mail, task 2: the sending domain's records, checked

Issue: #667 (part of #664). Plan: Task 2. Design: section 3.

## What it does

- **Only looked up.** `CheckRecords` makes TXT lookups and nothing else; Stackstead never adds, changes or removes a record.
  - **SPF** (a `v=spf1` record) on the return-path domain when one is named, else on the From domain.
  - **DKIM** only at `<selector>._domainkey.<From domain>`, and only when a selector is named; without one it is "not checked" (the web says "Not checked: name its selector"). It counts only with a key (`p=` followed by one); an empty `p=` is a revoked key and counts as missing.
  - **DMARC** (a `v=DMARC1` record) at `_dmarc.<From domain>`.
  - Prefixes are matched without regard to case.
- **Missing or not checked.** A name that does not exist, or has no matching record, is missing. A lookup that fails (a timeout, a broken server) is not checked, never missing (Review Focus 4).
- **Kept** in `mail_records` (migration 00062): where to look, the three states, and when. Checked hourly (beside the other hourly jobs in `cmd/brain/serve.go`), when the mail service is saved (a new From domain), and when where to look is saved.
- **`notify.mail.records.set`** (owners and admins, workspace and installation) names the return-path domain and the DKIM selector; both are checked as DNS names. Activity: "Set where the mail records are looked up (return path bounce.example.com, DKIM selector zmail). Stackstead only looks them up."
- The notifications answer's `mail.records` carries them for task 3.

## Who may do it, what is never recorded, how a failure leaves things

- Owners and admins name where to look.
- Nothing secret is involved; only the names and the states are kept.
- A lookup that fails leaves "not checked" with its time; the hourly check tries again. A check that cannot be stored is logged and tried again the next hour.

## Where main differs from the plan

- No DKIM selectors are guessed when none is named (design section 9 leaves it to the builder): a guessed selector that finds nothing would read as missing, which is the "not found is not always missing" trap the design warns about.

## Tests

`internal/notify/records_test.go`: SPF on the return path or the From domain, DKIM only with a selector, a revoked key, records that are not SPF or DMARC, failed lookups are not checked; kept on saving and naming, the hourly check, a failed lookup later.
