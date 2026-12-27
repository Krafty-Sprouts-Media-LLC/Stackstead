---
title: Install the control server
description: Set up the Stackstead control server on a fresh Ubuntu or Debian server, then create your account.
---

**What you will do:** run one installer on a fresh server. It sets up PostgreSQL 18, the control server and its service, gives the dashboard an HTTPS address, and prints a one-time link to create your account. It takes a few minutes.

## Before you start

- **A server of its own.** Stackstead works best on a small machine separate from the ones your apps run on: a busy app can't slow the dashboard, a failed app server doesn't take Stackstead with it, and your apps stay away from Stackstead's keys and settings. To run apps on the same machine anyway, see [Apps on the control server's own machine](#apps-on-the-control-servers-own-machine).
- A fresh server running **Ubuntu 26.04 or 24.04, or Debian 13 or 12**, on a 64-bit Intel or AMD (x86_64) or 64-bit ARM (aarch64) processor. About 2 vCPU and 4 GB of memory is plenty.
- You can run commands on it as root (with `sudo`).
- These ports are open to the internet:
  - **80 and 443**, for the dashboard and its free HTTPS certificate;
  - **7443**, where the helpers on your servers connect.

  Some providers turn on a firewall that allows only SSH. If `sudo ufw status` says **active**, open them with `sudo ufw allow 80,443,7443/tcp`. A firewall in your provider's own panel needs the same ports.
- No domain is needed. The dashboard gets a free address made from the server's IP, for example `https://49-12-188-31.sslip.io`. You can [move it to your own domain](#use-your-own-domain) later.

## Steps

1. **Run the installer** on the server, as root:

   ```sh
   curl -fsSL https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases/latest/download/install-control.sh | sudo sh
   ```

   It downloads the latest release and checks every file against the release's `SHA256SUMS` before using it.
2. **Open the link it prints** and create your account.

To use an option from the list below, add it after `-s --`, for example your own domain:

```sh
curl -fsSL https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases/latest/download/install-control.sh | sudo sh -s -- --domain panel.example.com
```

### From your own computer, over SSH

You can also install from a copy of the repository. You need Go 1.27, Node 24, the GitHub CLI (`gh`, signed in), and SSH access to the server as root with a key.

```sh
make deploy HOST=203.0.113.7 VERSION=<version tag> SSH_KEY=~/.ssh/your-key
```

`VERSION` is a tag from [the releases](https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases), or `local` for the code you have checked out. On Windows, use `go run ./tools/task deploy` with the same settings as environment variables. Installer options for the first install go in `ARGS`, for example `ARGS="--domain panel.example.com"`.

`deploy` checks every file against its `SHA256SUMS`, copies to the server only what it needs, runs the installer, and deletes the copied files on both ends.

### Options

Add any of these to the installer command:

| Option | What it does |
|---|---|
| `--domain NAME` | Use your own domain straight away. Its A record must already point to this server. |
| `--ip ADDRESS` | This server's public IP, if the installer cannot find it by itself. |
| `--email ADDRESS` | Where Let's Encrypt sends notices about certificates that are about to expire (optional). |
| `--version TAG` | Install this release instead of the latest. |
| `--from DIR` | Install from files in `DIR` instead of downloading a release. `deploy` uses this. |
| `--upgrade` | Update an existing install; see [Update a control server](#update-a-control-server). |
| `--staging` | Use Let's Encrypt's test service. Browsers do not trust these certificates; use it only for trying things out. |
| `--restore-from KIT` | Rebuild a lost control server on this new one from Stackstead's own backup; see [Rebuild the control server](rebuild-control-server.md). |
| `--rehearse-from KIT` | Rehearse that rebuild on a spare server, changing nothing outside it, and keep a report; see [Rehearse it](rebuild-control-server.md#rehearse-it). |
| `--remove-rehearsal` | Remove a rehearsal that was stopped part way. |

## What you should see

The installer first brings the system up to date and turns on nightly security updates (security fixes only, never a restart; skip with `--no-auto-updates`). It prints its progress, then:

```text
Your control server is ready.
Open this link to create your account (it works once):
  https://49-12-188-31.sslip.io/setup?token=...
```

Open the link in your browser. On the **Set up Stackstead** page, enter a workspace name (your team or company), your email and a password of at least 12 characters, then choose **Create workspace**. You become the instance admin and the owner of the first workspace.

If port 80 is not reachable yet, the installer also says:

```text
Could not get a free HTTPS certificate yet (port 80 seems blocked). Using a private
certificate for now: your browser will warn until the free one arrives.
Open ports 80 and 443 to the internet; Stackstead keeps trying on its own.
```

The dashboard works in the meantime; your browser shows a warning once. As soon as port 80 is open, the free certificate arrives by itself.

## How the control server itself is doing

Stackstead measures the machine it runs on. Instance admins open the control server (at the bottom of the menu) and see its vCPU and memory under **System details**, and **Resource usage**: its **CPU**, **Memory**, **Disk** and **Network** now. Press one for its chart over a range you choose, the same as any server's. It measures every 15 seconds with the code a server's helper uses, keeps a reading for each minute, and shows no number rather than a zero while it has no fresh reading. Only instance admins can read these. Its logs are in [Stackstead's own logs](own-logs.md).

## Update a control server

A control server updates itself from the dashboard: **Settings**, **Control server**, **Updates**. That needs a release storage of your own, set up once as below. Without one, or when the dashboard cannot be reached, run the installer again on the control server:

```sh
curl -fsSL https://github.com/Krafty-Sprouts-Media-LLC/Stackstead/releases/latest/download/install-control.sh | sudo sh -s -- --upgrade
```

### Set up where updates come from (once)

Releases are published, signed, to a private storage bucket that only your control servers read. Set it up once:

1. **Make the signing key**, on your own computer, in the repository folder:

   ```sh
   go run ./tools/task signing-key
   ```

   It prints a private half and a public half. Paste the private half into GitHub as the repository secret `STACKSTEAD_SIGNING_KEY`, and keep it nowhere else. The public half is a line for `internal/update/keys.go`; it goes into the next release, so control servers can check what the key signed.
2. **Make the bucket**, in Cloudflare R2 (any S3-compatible storage works): a bucket for releases, a key that can write to it, and a key that can only read it.
3. **Give GitHub the write key**, as repository secrets: `RELEASE_BUCKET` (the bucket's name), `RELEASE_ENDPOINT` (its S3 address), `RELEASE_KEY_ID` and `RELEASE_KEY_SECRET`. Every version tag then signs the release and uploads it, after the tests pass.
4. **Give Stackstead the read-only key.** First make it in Cloudflare: **R2**, **Manage API tokens**, **Create API token**, permission **Object Read only**, applied to the releases bucket only. Copy the **Access Key ID**, the **Secret Access Key** (Cloudflare shows it once) and the **S3 API** address (the bucket's endpoint). Then open the control server's **Settings**, **Updates**, choose **Set where updates come from**, and fill in the same four things: **S3 API**, **Bucket name**, **Access Key ID** and **Secret Access Key**. The secret is written once and never shown again. No update is offered until this is saved, and the page says so.

**What you should see:** within an hour, the page says what is running and whether a newer version is waiting.

### Update

When a newer version is waiting, **Updates** shows it, and **Release notes** says what changed. Choose **Update to** that version. In order:

1. Every file is downloaded and checked against the release's signature. Anything that does not match stops here.
2. Stackstead is backed up (its own backup, under **This installation**). If the backup fails, the update stops. Without a backup set up, Stackstead asks first.
3. The update runs on the server itself, outside the control server: the database is brought up to date while the old version keeps serving, then it switches and waits up to a minute for the dashboard to answer. If it does not, the old version comes back by itself.
4. The dashboard is gone for about a minute; the page comes back by itself. **Activity** says who updated from which version to which.

Your apps keep running throughout. Afterwards the control server updates the helpers on your servers, a few at a time (**Servers**, **Helper updates**).

A version that did not start is not tried again by itself; the panel says what happened and offers **Update again**.

A release that cannot be reached straight from older versions says so in its changelog section, with a line such as `Update from v0.4.0 or newer.` A server further behind is offered that version first, and the panel says so.

### Update by itself

On the control server's page, under **Settings**, **Updates**, choose **Edit** beside **Update settings**. Set **New versions** to **Install by themselves at night**, and **Which versions** to **Releases only** or **Releases and pre-releases**. A waiting version is installed in that window, as if you had pressed Update. It needs Stackstead's own backup.

### With the command

The same command as the install upgrades it:

```sh
make deploy HOST=203.0.113.7 VERSION=v0.3.0 SSH_KEY=~/.ssh/your-key
```

Without `SSH_KEY`, SSH asks for the server's password. It does the same steps as above, except the backup. Only one update runs at a time, whichever way it was started.

## Releases

A release is made by pushing a version tag:

```sh
git tag v0.3.0-rc.1
git push origin v0.3.0-rc.1
```

GitHub Actions tests the code, builds the control server and helper for x86_64 and ARM, and attaches them with `install-control.sh` and `SHA256SUMS` to a release on GitHub. A tag with a hyphen (`v0.3.0-rc.1`) is marked as a pre-release.

The usual path: deploy the pre-release to the test server, check it, then tag the same commit as `v0.3.0` and deploy that to production.

## Use your own domain

1. At your DNS provider, add an **A record** for the domain you want (for example `panel.example.com`) pointing to this server's IP.
2. In the dashboard, open **Settings, Control server**.
3. Under **Use your own domain**, enter the domain and choose **Check DNS and switch**.

Stackstead checks that the domain points to this server, gets its certificate, and only then switches. The old address keeps working and redirects to the new one. If the record is missing or points elsewhere, you see exactly which record to add.

The helpers on your servers move with it. The helper address is the same domain on port **7443**, with a new certificate made by Stackstead's own authority for it; the old address stays valid during the move. Every connected helper is told the new address, saves it, and keeps the old one as a fallback until it has connected on the new one. **Settings, Control server** shows both the dashboard address and the helper address, and Add server uses the current one. A server that cannot reach the new address keeps working through the old one and says so on its page, and tries the new one again every few minutes. Each helper also keeps the address it joined through, and the older addresses, for good. If the domain later stops reaching the control server on port 7443 (for example Cloudflare's proxy is turned on for it, its record changes, or it lapses), the helpers reconnect through an older address, and each server's page says which address stopped working. Keep Cloudflare's proxy off (DNS only) for the control server's domain. **Go back** moves everything back the same way. Make sure port **7443** is open to your servers on the new domain, which is the same machine as before.

If you set `STACKSTEAD_HELPER_PUBLIC_URL` yourself, that address is kept as you set it and does not move with the dashboard.

## Apps on the control server's own machine

When the machine that runs the control server is also added as a server, an app deployed there is built and run beside the control server and everything it keeps: every workspace's settings and secrets. So deploys to that server are refused until an instance admin allows them: open **Servers**, the server, **Settings**, **Security**, and turn on **Apps on this machine**. A workspace's owner cannot turn it on. Turning it off stops every deploy there, including the ones that change an app already on the machine: a restart with fresh variables, a database's limits and a roll back are refused too. Apps already there keep running as they are. A server that already had apps when you updated keeps taking deploys.

If other people's workspaces share this Stackstead, keep it off and run apps on other servers.

## A registry on a private network

The control server reads image registries to check images and watch tags. It refuses registries on private, loopback, link-local or cloud metadata addresses, even when a login is saved, so a typed image name cannot make it call into your network. If your own registry lives on a private network, set `STACKSTEAD_REGISTRY_ALLOW_PRIVATE=1` in the control server's environment and restart it. Only whoever runs the control server can set this; it is off by default.

## Behind your own proxy

If you put Stackstead behind a reverse proxy of your own that handles HTTPS (nginx, a load balancer, Cloudflare Tunnel), set these in `/etc/stackstead/brain.env` and restart the control server:

- `STACKSTEAD_TLS=off`, so the control server serves plain HTTP to the proxy.
- `STACKSTEAD_PUBLIC_URL=https://panel.example.com`, the address people open.
- `STACKSTEAD_TRUSTED_PROXIES`, the proxy's address or range, for example `10.0.0.5` or `10.0.0.0/8,192.0.2.1`.

Without `STACKSTEAD_TRUSTED_PROXIES`, every visitor seems to come from the proxy's address, so the sign-in limits count everyone together: a few wrong passwords from anyone slow down sign-in for that account for everybody. With it, the control server reads the visitor's address from the `X-Forwarded-For` header, but only on requests that come from those addresses. Name only your proxies: a request from anywhere else can put anything in that header.

## Uploads in Files

An upload in an app's Files tab can be up to 5 GB. To change that, set `STACKSTEAD_FILES_UPLOAD_MAX` on the control server, in bytes or with MB or GB, for example `500MB` or `20GB`. An upload must also leave 1 GiB free on the disk of the server that holds the volume, so the app and its database never run out of room because of one.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `This needs to run as root. Put sudo in front of sh, as in the install command.` | Nothing was installed. | Run the command again with `sudo`. |
| `This server runs … Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12.` | Stackstead is not tested on this system. | Use a fresh server with a supported system. |
| `Could not find this server's public IP address. Run the command again with --ip followed by the address.` | The installer cannot build the dashboard address. | Add `--ip` and the server's public IP. |
| `Stackstead is already installed on this server (/etc/stackstead/brain.env exists).` | The installer does not run twice. | If you lost the setup link, see [Lost the setup link](troubleshooting.md#lost-the-setup-link). To start over, remove that file and the `stackstead` database first. |
| `The control server did not start. See what happened with: journalctl -u stackstead-brain -n 50` | The dashboard is not running. | Run that command and look at the last lines; they say what went wrong. |

More in [Troubleshooting](troubleshooting.md).
