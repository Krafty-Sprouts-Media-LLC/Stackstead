# Phase 10 mail, task 6: invitations by email

Issue: #673 (part of #664). Plan: Task 6. Design: "Invitations", "Invitations by email". Review Focus 3.

## What it does

- **Emailed when there is a mail service.** `member.invite` makes the invite as before, then sends its link through `notify.Deps.SendInvite`: the workspace's own mail service first, else the installation's. With neither, nothing is sent and the dialog is as before ("Send this link").
- **The email.** Subject "You are invited to Harbour & Pine on Stackstead". Body: "ada@example.com invited you to join Harbour & Pine on Stackstead as Developer.", "What to do: Open the link to accept. It works once and expires in 7 days. If you did not expect this, ignore this email.", then the link.
- **The dialog.** "Invitation sent" (or "Invitations sent"), a "Sent to bea@example.com" line per person, and the link still there to copy. A send that fails says "Could not send the email: <reason>. Pass on the link." under the address, and the link is shown as before.
- **The answer** gains `emailed` (true or false) and, on a failed send, `emailError`.
- **Activity**: "Invited bea@example.com as Developer, by email"; with no mail service "Invited bea@example.com as Developer" as before; on a failed send "Invited bea@example.com as Developer. The email could not be sent; the link is to pass on" (the mail server's words are not recorded).
- The guide's line "Stackstead does not send email yet" in People and roles is replaced. The rest of the guide comes with task 8.

## Who may do it, what is never recorded, how a failure leaves things

- Who: unchanged, owners and admins of the workspace (only owners invite owners). Not the assistant or MCP (`RiskNeverAI`).
- Never recorded: the link and the mail service's password are not in Activity or logs; the mail server's reply is only in the answer to the person inviting.
- A failed send never undoes the invite: the invite is made, the link is shown, and the reason is given. The send is bounded at 20 seconds.
- A workspace's mail service cannot dial the control server's own network (the existing SMTP guard, keyed on the channel's workspace); the installation's may use a local relay, as for alerts.

## Where main differs from the plan

- The plan names the dialog in `People.tsx`; the dialog lives in `MembersSettings.tsx` (`InviteDialog`), which `People.tsx` uses. Changed there.
- `SendInvite` takes a `notify.Invite` (to, link, inviter, workspace name, role) instead of separate strings, so the email can name the workspace and role.
- The email is sent after the invite is committed, outside its transaction (local review on #674): a slow mail server never holds the transaction, a commit that fails sends nothing, and a mail-service read that fails cannot undo the invite. The answer still says whether it went, and the outcome is a second Activity record ("Emailed the invitation to …" or "Could not email the invitation to …; the link is to pass on").
- An invitation goes to exactly one bare address (`net/mail.ParseAddress`, no list, no display name); the bare address is stored and sent. The same check applies to a new workspace's owner.
- The workspace's and inviter's names are kept to one line in the email (control characters and line breaks become spaces) and capped (60 and 80 letters).
- Through the installation's own mail, a workspace sends at most 20 invitations an hour (`notify.InstallationInvitesPerHour`); past that the invite is still made and its link shown with the reason. A workspace's own mail service has no such limit.
- Creating a workspace (`workspace.create`, instance admins) still gives the owner's link only. See question 1.

## Tests

`internal/api/invite_mail_test.go`: no mail service gives the link only; the installation's mail service is used when the workspace has none; the workspace's own wins (Review Focus 3, with its password and its workspace guard); a refused send still makes the invite, says "Could not send the email: … Pass on the link." and keeps the reason out of Activity.

`web/src/routes/settings/invite-mail.test.tsx`: "Sent to bea@example.com" with the link still to copy; the link only without a mail service; the reason and the link after a failed send. `people.test.tsx` is unchanged and passes.
