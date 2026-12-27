---
title: People and roles
description: Invite people to a workspace, choose what each can do, and help someone who is locked out.
---

**What you will do:** invite people to a workspace with a role that decides what they can see and do, change roles later, and, as an instance admin, help someone who lost their password or phone.

## Workspaces, members and instance admins

- A **workspace** has its own servers, members and settings. Nobody sees across workspaces.
- A **member** belongs to a workspace with one **role**. The same person can be in several workspaces with different roles.
- An **instance admin** manages the installation itself: every account, the workspaces, and the control server. Being an instance admin gives no access to a workspace's apps; that still needs a role in the workspace. The person who installs Stackstead is the first instance admin.

## Roles

| Role | Can |
|---|---|
| Owner | Everything, including removing servers and deleting the workspace. |
| Admin | Everything except removing owners, removing servers and deleting the workspace. |
| Developer | Deploy and change apps, read logs, use app terminals. No access to people, servers or integrations. |
| Viewer | See status, charts, uptime and backups. Cannot change anything, and cannot read logs or secret values. |

Only owners can grant or remove the owner role, and a workspace always keeps at least one owner.

## Invite people

You need to be an owner or admin.

1. Open **Settings**, then **People**. Under **Invite a teammate**, type an email address, choose a role and choose **Invite**.
2. Add more email addresses if you like, separated by commas.
3. Check the role. Each role shows what it can do. Admins are not offered the owner role.
4. Choose **Create invite link** (it reads **Create invite links** for more than one address).

**What you should see:** when Stackstead has a mail service (the workspace's own, else the installation's), each person gets their link by email and the dialog says **Sent to** their address. You are not shown that link: it goes to the address only. Sent by the installation's own mail service, that proves the account made from it is that person's. An account made any other way (a link you passed on, or one the workspace's own mail service sent, which the workspace's admins choose) shows **email not confirmed** under the person's name, until they confirm it: in **Settings, Your account**, **Send code** emails them a 6-digit code to type there (it works for 15 minutes). Using **Forgot your password?** confirms it too. Both need the installation's mail service. Without a mail service, or if the email could not be sent, you get one link per person to send yourself. A link works once, for 7 days, and is not shown again: links are stored scrambled. The invite waits in the list until it is used. **Send again** makes a new link (the earlier one stops working) and emails it, or shows it when there is no mail; **Revoke** stops it working.

When someone opens their link:

- **New to Stackstead:** they choose a password and are in.
- **Already has an account:** they sign in, and come straight back to join with one click.
- **Signed in as someone else:** they are asked to sign out first.

## Change a role, remove someone, or leave

In **Settings**, **People**, find a person by email or role. **Compare roles** says what each role can do.

- **Role:** pick a new one in the person's row. It applies straight away.
- **Remove:** in the person's row. They lose access to this workspace; their account stays, and what they changed stays in Activity.
- **Leave:** at the bottom of the page, type the workspace name to confirm. An owner can invite you again.

The last owner cannot be removed, demoted or leave. Stackstead says: *A workspace needs at least one owner. Make someone else owner first.*

## Two-step sign-in

Two-step sign-in asks for a 6-digit code from an app on your phone after your password. It is for your account, in every workspace.

1. Open **Settings, Two-step sign-in** and choose **Set up**.
2. Scan the QR code with an app like 1Password, Google Authenticator or Aegis. If you cannot scan it, type the key shown under it.
3. Type the 6-digit code the app shows. It turns on as soon as the code is right.

## Help someone who is locked out (instance admins)

Open **Settings, People**. It lists every account on the installation with how many workspaces each is in (never which ones), whether two-step sign-in is on, and when they last signed in. In a person's menu:

- **Reset two-step sign-in:** for a lost phone. Their authenticator stops working and they are signed out everywhere; they sign in with their password and can set it up again. Check that it is really them first.
- **Password link:** for a forgotten password. You get a link to send them; it works once, for one hour, and is shown only once. Setting a password with it signs them out everywhere.

When the installation has a mail service (**Settings, This installation**), people do not need you for a forgotten password: **Forgot your password?** on Sign in emails them a link that works once, for 30 minutes. Stackstead gives the same answer whether or not the address has an account, and a workspace's own mail service is never used for it. Two-step sign-in is still asked afterwards.
- **Make instance admin** or **Remove instance admin.** The installation always keeps at least one instance admin.

### If no instance admin can sign in

An instance admin who lost their phone needs another instance admin to reset their two-step sign-in. If there is no other one, or none can sign in, do it on the control server itself. Sign in to that machine over SSH and run:

```
sudo sh -c 'set -a; . /etc/stackstead/brain.env; stackstead-brain reset-two-step you@example.com'
```

**What you should see:** `Two-step sign-in is off for you@example.com, and they are signed out everywhere.` Sign in with your password, then set two-step sign-in up again in **Settings, Two-step sign-in**.

- It works for any account, and needs a shell on the control server as root: whoever has that already controls the installation.
- It does not show or change a password. For a forgotten password, use **Forgot your password?** or a password link.
- It is written in the installation's Activity, with the system user that ran it.

New workspaces are made in **Settings, Workspaces** with **New workspace**: give it a name and its first owner's email. With a mail service they get their invite link by email; without one, you get the link to send them.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| *This invite link was already used or has expired. Ask whoever invited you for a new one.* | Invite links work once, for 7 days. | An owner or admin revokes it and invites them again. |
| *This password link was already used or has expired. Ask an instance admin for a new one.* | Password links work once, for one hour. | Create a new one in **Settings, People**. |
| *Only owners and admins manage members* | Developers and viewers cannot see or change members. | Ask an owner. |

More in [Troubleshooting](troubleshooting.md).
