# 0023: Trust an unproved database user inside a deploy

Date: 2026-12-12. Issues: #1825, #1867, #1868, #1870, #1869, #1882, #1883, #1884. Built across 1.14.2 to 1.14.4.

Status: built; the owner has not reviewed it.

## What it deviates from

Design section 5.4 says an app's address carries its own PostgreSQL user "once made and proved", and until then the shared user. For a deploy that cannot work: the proof signs in from the app's private network, which exists only once the app is in its server's desired list, and that happens at the deploy's switch, after the release step and the start. A first deploy of an app that refuses the owner (a superuser; TemeCMS is one) would then fail at its release step every time.

## The choice

Inside a deploy, and only there (`databases.TrustForDeploy`), the app's address carries its own user when it is made but not proved, so the release step and the start sign in as it. The minute's loop proves it after the switch.

What a deploy takes:
- A user never tried, or whose only proof error says the proof tested nothing (`proto.DBUserProofUntested`: the app or database not on the server yet, no private network for the app, the helper's own command failing). It is not broken.
- For a part that has never been deployed, any unproved user, as no proof could have passed.
- Never a user whose proof failed for a real reason, such as a wrong password. The owner would have worked where it fails (#1868).

Outside a deploy nothing changes: a user not proved is not in the address (`ownUser` without the trust).

Two things keep the exception honest:
- **What a proof or an Ensure says is read in one place** (`proto/dbuser.go`). `DBUserProofUntested` says a proof tested nothing. `DBUserEnsureCouldNotRun` says an Ensure could not run at all (the database stopped or moving, no way into containers): when the proof tested nothing as well, the Ensure's error is not stored as the user's failure, and a stored failure is never replaced by words that tested nothing. A proof that really ran and failed is stored even when Ensure could not run (#1883). A proof that found the app absent never raises the sign-in outage alert (#1884); the other untested answers still alert on a second try.
- **A failing step says it** (#1869). When a release step or a health check fails while the address carries a user not proved yet, its message ends with "It uses its new own database user shop_web, which has not been checked yet." The name only, never the password.

## What it costs

- A deploy can start an app with a user that has never signed in from the app's network. If the user is broken (a password that did not take, a missing grant) the release step or start fails, as it would with any bad address, and the line above points at the user. The deploy fails before its switch, so the version that runs is not touched.
- Every later deploy takes the same user again while it has never been proved and no proof has failed for a real reason. That can last while the part never runs, as no proof can run; there is no alert for it, because nothing has failed.

## Why not the alternatives

- Proving inside the deploy (a short-lived container on the app's network, as a move does): more machinery, a second way to sign in, and the app's network still does not exist for the deploy.
- Using the owner for the first deploy: an app that refuses a superuser could never deploy.
