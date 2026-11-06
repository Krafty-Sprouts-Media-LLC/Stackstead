---
title: Install the control server
description: Set up the Stackstead control server on a fresh Ubuntu or Debian server, then create your account.
---

**What you will do:** run one installer on a fresh server. It sets up PostgreSQL 18, the control server and its service, gives the dashboard an HTTPS address, and prints a one-time link to create your account. It takes a few minutes.

## Before you start

- A fresh server running **Ubuntu 26.04 or 24.04, or Debian 13 or 12**, on a 64-bit Intel or AMD (x86_64) or 64-bit ARM (aarch64) processor. About 2 vCPU and 4 GB of memory is plenty.
- You can run commands on it as root (with `sudo`).
- These ports are open to the internet:
  - **80 and 443**, for the dashboard and its free HTTPS certificate;
  - **7443**, where the helpers on your servers connect.
- No domain is needed. The dashboard gets a free address made from the server's IP, for example `https://49-12-188-31.sslip.io`. You can [move it to your own domain](#use-your-own-domain) later.

## Steps

:::note[Who installs control servers]
Stackstead is not offered for self-hosting yet (decision 0008): these steps are for the Stackstead team, who install and update control servers from their own computer. Customers of the hosted panel never do this.
:::

You need, on your own computer: Go 1.27, Node 24, the GitHub CLI (`gh`, signed in to the Stackstead repository), and SSH access to the server as root with a key.

1. **Pick a release.** Each version tag (`v0.2.0`) builds a private release on GitHub with the files and their checksums; see [Releases](#releases). To try the code you have checked out instead, use `VERSION=local`.
2. **Install it**, from the repository folder on your computer:

   ```sh
   make deploy HOST=203.0.113.7 VERSION=v0.2.0 SSH_KEY=~/.ssh/your-key
   ```

   On Windows, use `go run ./tools/task deploy` with the same settings as environment variables. Installer options for the first install go in `ARGS`, for example `ARGS="--domain panel.example.com"`.

   `deploy` downloads the release with `gh`, checks every file against its `SHA256SUMS`, copies to the server only what it needs, runs the installer, and deletes the copied files on both ends. The server never needs a GitHub token.

Without `deploy`, the same by hand: `make release` (files in `dist/release`), copy them to the server, then run `sudo sh install-control.sh --from <that folder>` there.

### Options

Add any of these to the installer command:

| Option | What it does |
|---|---|
| `--domain NAME` | Use your own domain straight away. Its A record must already point to this server. |
| `--ip ADDRESS` | This server's public IP, if the installer cannot find it by itself. |
| `--email ADDRESS` | Where Let's Encrypt sends notices about certificates that are about to expire (optional). |
| `--from DIR` | Install from files in `DIR` instead of downloading a release. `deploy` uses this. |
| `--upgrade` | Update an existing install; see [Update a control server](#update-a-control-server). |
| `--staging` | Use Let's Encrypt's test service. Browsers do not trust these certificates; use it only for trying things out. |

## What you should see

The installer prints its progress, then:

```text
Your control server is ready.
Open this link to create your account (it works once):
  https://49-12-188-31.sslip.io/setup?token=...
```

Open the link in your browser. On the **Set up Stackstead** page, enter a workspace name (your team or company), your email and a password of at least 12 characters, then choose **Create account and open the dashboard**. You become the instance admin and the owner of the first workspace.

If port 80 is not reachable yet, the installer also says:

```text
Could not get a free HTTPS certificate yet (port 80 seems blocked). Using a private
certificate for now: your browser will warn until the free one arrives.
Open ports 80 and 443 to the internet; Stackstead keeps trying on its own.
```

The dashboard works in the meantime; your browser shows a warning once. As soon as port 80 is open, the free certificate arrives by itself.

## Update a control server

Run the same command with the new version:

```sh
make deploy HOST=203.0.113.7 VERSION=v0.3.0 SSH_KEY=~/.ssh/your-key
```

`deploy` sees that Stackstead is already installed and upgrades it (`install-control.sh --upgrade`):

1. It checks every file against the release's `SHA256SUMS`.
2. It updates the database with the new version while the old one keeps serving.
3. It switches to the new control server and restarts it, keeping the old one beside it.
4. It waits up to a minute for the dashboard to answer. If it does not, it puts the old version back and restarts it.

You should see:

```text
Upgraded the control server from v0.2.0 to v0.3.0. Your data and settings are unchanged.
Servers added from now on get helper v0.3.0; existing helpers keep their version until they update.
```

Helpers already running on your servers keep their version for now; updating them from the control server is planned (#52).

## Releases

A release is made by pushing a version tag:

```sh
git tag v0.3.0-rc.1
git push origin v0.3.0-rc.1
```

GitHub Actions tests the code, builds the control server and helper for x86_64 and ARM, and attaches them with `install-control.sh` and `SHA256SUMS` to a release in the private repository. A tag with a hyphen (`v0.3.0-rc.1`) is marked as a pre-release.

The usual path: deploy the pre-release to the test server, check it, then tag the same commit as `v0.3.0` and deploy that to production.

## Use your own domain

1. At your DNS provider, add an **A record** for the domain you want (for example `panel.example.com`) pointing to this server's IP.
2. In the dashboard, open **Settings, Control server**.
3. Under **Use your own domain**, enter the domain and choose **Check DNS and switch**.

Stackstead checks that the domain points to this server, gets its certificate, and only then switches. The old address keeps working and redirects to the new one. If the record is missing or points elsewhere, you see exactly which record to add.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `This needs to run as root. Put sudo in front of sh, as in the install command.` | Nothing was installed. | Run the command again with `sudo`. |
| `This server runs … Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12.` | Stackstead is not tested on this system. | Use a fresh server with a supported system. |
| `Could not find this server's public IP address. Run the command again with --ip followed by the address.` | The installer cannot build the dashboard address. | Add `--ip` and the server's public IP. |
| `Stackstead is already installed on this server (/etc/stackstead/brain.env exists).` | The installer does not run twice. | If you lost the setup link, see [Lost the setup link](/troubleshooting/#lost-the-setup-link). To start over, remove that file and the `stackstead` database first. |
| `The control server did not start. See what happened with: journalctl -u stackstead-brain -n 50` | The dashboard is not running. | Run that command and look at the last lines; they say what went wrong. |

More in [Troubleshooting](/troubleshooting/).
