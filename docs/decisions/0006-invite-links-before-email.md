# 0006: Invite links before email delivery

**Context.** In Phase 1 the control server sends no email. Inviting someone gives the inviter a link to pass on by hand. Whoever opens the link first, if no account exists for that email yet, chooses the password and gets the account. Nothing proves they own the email address. An automated security review flagged this as account pre-hijacking.

**What can go wrong.**
- **Account squatting.** An inviter, or anyone the link leaks to, creates the account for someone else's address and controls it. The real person cannot sign up with that address later.
- **Who did what.** Activity names the account by its email, so actions taken by the squatter appear under the real person's address.
- **Limits.** It does not reach other workspaces. A later invite to the same address still needs its own link, and with an existing account it also needs that account's signed-in session.

**Decision.** Keep copy-link invites for Phase 1 and treat the link as a secret for the invitee only:
- the link is shown once, it expires after 7 days, and it works once;
- the dashboard tells the inviter to send it straight to the person;
- an invite is never accepted for an address that is already a member.

**Required when email delivery arrives** (the ZeptoMail connector):
- **Delivery.** Invite links go by email to the invited address. The inviter no longer sees the token; they can only resend.
- **Verification.** Accounts created from an older copy-link invite are marked unverified. Their next sign-in sends a confirmation to the address.
- **Reclaiming.** An instance admin can reset an account so its rightful owner can reclaim the address.

**Rejected for Phase 1.** Email verification without email delivery is not possible. Blocking invites until mail exists would leave a team unable to add anyone.

**Tracking.** Issue #11 (`status: deferred`) holds the three items above as a checklist.

**Consequences.** Until email delivery exists, trust in an invited account rests on the inviter handing the link to the right person.

**Update, 2026-12-06 (#11).** Built: an invitation that is emailed is not shown to the inviter, who can only send it again (a new link each time) or revoke it; one that cannot be emailed is shown as before. An account made from a shown link is marked "email not confirmed"; one made from a link the installation's own mail sent, and any account that uses a password link it asked for by email, is confirmed (a workspace's own mail service is its admins' to choose and read, so what it sends proves nothing). Accounts from before this are counted as confirmed: nothing says how their link travelled. An instance admin could already hand a person a password link (Settings, People). A person confirms their own address in Settings, Your account: a 6-digit code sent by the installation's mail, good for 15 minutes and five tries.
