# Phase 8, alert routing, task 2: channels take their levels, and report their own failure

Issue #428 (part of #426). Spec sections 7 and 15. Plan Task 2.

## What it does

- Each channel takes levels (`levels`, Wake me and Tell me today to start). A message is queued only to channels that are on, not paused, and take its level. Email never carries Just keep it.
- New action `notify.channel.levels` (and `notify.instance.channel.levels`), admin: refuses an empty list ("A channel needs at least one level. To stop it, turn it off.") and Just keep it on email.
- Senders tell setup failures (`notify.SetupError`) from passing ones:
  - Telegram: 401 and 404 (token refused), 403 (bot removed or blocked), 400 "chat not found".
  - Email: login refused (530, 534, 535), from address refused (550, 553, 555), a password without encryption, a bad from address, a private address.
  - Anything else (no answer, a timeout, 5xx, 429) is passing and retried.
- Three setup failures in a row pause the channel (`paused_at`; status `paused`) and report it once through `Deps.Trouble`. Its waiting messages are not tried while paused.
- Retries: 1, 1, 2, 3, 3 minutes, then 30 minutes, then 2 hours (8 tries in all).
- A Wake me message still undelivered 15 minutes after it was queued reports its channel once (`troubled_at`), until it delivers, is edited or tested.
- The brain wires `Trouble` and `Fine` to the alerts engine (`cmd/brain/serve.go`): `Trouble` opens "Not delivering: <name>" (kind `channel-failing`, an outage, so Wake me), sent through every other channel and never the failing one (`Route.Skip`). A success, a passing test, or removing the channel clears it.
- Editing a paused channel clears the pause and its count, and it stays off until a test arrives (today's rule). A passing test turns a paused channel back on.

## Storage (migration 00040)

`notification_channels.levels`, `paused_at`, `setup_fails`, `troubled_at`; `notification_outbox.queued_at` (when it was queued by the brain's clock; `created_at` stays the wall clock for ordering). Down removes them.

## Where main differs from the plan

- Migration 00040, not 00037 (see task 1's report).
- The hook is wired in `cmd/brain/serve.go`.
- The alert links to Settings, Where alerts go (`/w/<id>/settings/alerts`, v6), and its What to do says so, rather than "Settings, Notifications". The installation's own channels link to the dashboard.
- `queued_at` is new: the outbox's `created_at` is the database's wall clock, so the 15 minutes are counted from a time set by the brain's clock instead.
- The dashboard only learns the new `paused` state word here ("Paused", in the error tone, with the reason); the level switches come with task 7.

## Tests

`internal/notify/levels_test.go`: `TestNewChannelTakesWakeAndToday`, `TestEnqueueByLevel`, `TestLevelsChecked`, `TestSetupFailuresPause`, `TestPassingFailuresRetryQuickly`, `TestWakeUndeliveredFor15Minutes`, `TestEditingResetsAndAsksForATest`. `internal/notify/senders_test.go`: `TestTelegramSetupErrors`, `TestSMTPSetupErrors`. `internal/alerts/channels_test.go`: `TestTroubleSkipsTheFailingChannel` (Review Focus 4).
