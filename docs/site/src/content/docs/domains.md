---
title: Domains and HTTPS
description: Every app gets a temporary address at once; add your own domains, with HTTPS certificates that renew by themselves, and let Cloudflare handle DNS if you use it.
---

**What you will do:** add your own domain to an app, point its DNS record at the server, and let Stackstead get its HTTPS certificate. If your domain is on Cloudflare, connect Cloudflare once and Stackstead makes the DNS records and certificates for you.

## Before you start

- You are an **owner or admin**. Developers and viewers see an app's domains but cannot add or remove them.
- The web part has a port set (**Settings**, the part, **Listens on**). Without one it has no web address.
- The app's server has ports **80 and 443** open to the internet.
- You can change DNS for the domain, at your DNS provider or in Cloudflare.

## The temporary address

Every app with a port gets a temporary address from its server's IP, through sslip.io, as soon as it is deployed: `booking-api.203-0-113-7.sslip.io` in production, and `booking-api-staging.203-0-113-7.sslip.io` in an environment called `staging`. It has HTTPS and needs no DNS. The dashboard lists it as *Temporary, for testing*; use your own domain for real visitors.

The bare name (`booking-api`, with no copy after it) belongs to the copy marked production, whatever that copy is called, and only if no other app's part already has it. Names go to the oldest app first: a newer app whose part has the same name gets its short id in the name, for example `booking-api-4d728f.203-0-113-7.sslip.io`. A part keeps the name it was given; it changes only when production moves to another copy. A part with no port (a worker or a scheduled task) gets no address and takes no name.

## Steps

1. Open the app, then its **Addresses** tab. Under **From the internet** is the table of the web part's addresses, with the row **Add a domain** on top.
2. Enter the domain in **Add a domain: app.example.com**, for example `shop.example.com`. When the app has several parts on the web, choose which part it is **For**. To give a part only a path, type it too, such as `shop.example.com/api` (see [Other options](#other-options)).
3. Tick **Make it the main address** if visitors should be sent to it from the other addresses. Choose **Add**.
4. The tab shows the record to add where the domain's DNS is kept, with **Copy**, and says *Checking every few seconds. It usually takes a minute or two; it can take an hour.* A bare domain (`example.com`, `example.co.uk`) takes an **A record** with the server's IP, for example `203.0.113.7`, or an **AAAA record** on an IPv6 server; a name under a domain takes a **CNAME** to the app's Stackstead address. Until the server has connected, its address is not known, and the tab says so. With the domain in a Cloudflare zone Stackstead manages, it says *Stackstead makes this record in Cloudflare.* If the domain points somewhere else, checking stops and the tab says where it points, with the record to change.
5. When the record is found, the tab says *Found it. Issuing the certificate…*, and the address gets HTTPS.

Address changes apply at once; they are not staged and need no deploy.

## The main address

Each app has one **main address**, the one it is known by. Every other address it answers on either sends visitors there or serves the app too:

- **Main**: the app's own address. When an app has its own domain, its first one is main; until then its temporary address is.
- **Redirect**: sends visitors to the main address with a permanent redirect (301), keeping the page and query they asked for, so `https://web.203-0-113-7.sslip.io/cart?id=7` becomes `https://shop.example.com/cart?id=7`. Plain HTTP goes to HTTPS on the same name first. A domain you add after the first one redirects.
- **Serves**: serves the app too, as its own address.

The temporary address redirects once your domain is main, so links, cookies and sign-in callbacks all use one name. It is never removed: while the main domain has no working HTTPS certificate (DNS not pointed yet, or broken later), the other addresses serve the app instead of sending visitors to a broken address, and they redirect again as soon as it works.

Any address can be made main with **Make main** in its row, the temporary address too; the one that was main then redirects to it. In an address's menu, **Send visitors to the main address** and **Serve the app here too** switch it between redirecting and serving. A change applies at once; the app's `PUBLIC_URL` follows with its next deploy.

### www and the bare name

People type both `www.example.com` and `example.com`. When you add a site's own name, its other name sends visitors to it too: `www.example.com` answers with a redirect to `example.com`, or the other way round when you add the www name. Choose **Leave it out** if you don't want that.

- **For an address you already have**, open its **…** menu and turn on **Send www.example.com here too**. It works at once, with no deploy.
- **The other name needs its own DNS record**, the same as the first one's. Until it points to the server, the address says so.
- **When it points here and leads nowhere**, the address says that too, with **Send it here** beside it.
- A name such as `app.example.com` gets no www name by itself. A www name you added as an address of its own does what that address says.

## What every address gets

Stackstead's proxy answers every address with HTTPS, compresses what it sends (zstd or gzip), and adds the standard security headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Referrer-Policy: strict-origin-when-cross-origin`, `Strict-Transport-Security`). An app that sends one of these headers itself keeps its own. Uploads are limited to 100 MB. So an app needs no nginx of its own in front of it.

### What your app sees of the proxy

- **Where requests come from.** The proxy runs on the server itself and reaches your app over the app's Docker network, so each request comes from that network's gateway: a private address, from Docker's own ranges (`172.16.0.0/12` or `192.168.0.0/16`). It is never a visitor's address.
- **The forwarded headers.** Each request carries `X-Forwarded-For` (the visitor's address), `X-Forwarded-Proto` (`https`) and `X-Forwarded-Host` (the address asked for). The proxy sets them itself and ignores any a visitor sends.
- **Trust the proxy, or HTTPS links break.** Frameworks believe these headers only from proxies they are told about. Trust private addresses: for example Laravel's trusted proxies `172.16.0.0/12,192.168.0.0/16`, Django's `SECURE_PROXY_SSL_HEADER = ('HTTP_X_FORWARDED_PROTO', 'https')`, Express's `app.set('trust proxy', 'uniquelocal')`. Without it, an app behind HTTPS makes `http://` links.
- **Behind Cloudflare's proxy** (orange cloud), `X-Forwarded-For` holds a Cloudflare address; the visitor's own is in `CF-Connecting-IP`, which reaches your app unchanged.

## What you should see

The **Addresses** page opens on **Public addresses**: each address with its **HTTPS** and **DNS** state. **Private network** shows each part's private address on the server and who reaches it.

**DNS** says what the domain points to now:

| State | Meaning, and the line under the address |
|---|---|
| **Points here** | The record points to this server. |
| **Proxied through Cloudflare** | The record points to Cloudflare's proxy. *Proxied through Cloudflare. If HTTPS fails, set Cloudflare's SSL/TLS mode to Full (strict), and make sure the record behind the proxy points to 203.0.113.7.* |
| **Points elsewhere** | *shop.example.com points to 198.51.100.20, not this server. Change its A record to 203.0.113.7.* |
| **No record yet** | *Add an A record for shop.example.com pointing to 203.0.113.7.* |

**HTTPS** says where the certificate is:

- **Waiting for DNS**: the record does not point here yet.
- **Being issued**: DNS is right and the certificate is on its way.
- **Valid, 87 days left**: it works. It shows as a warning in its last 14 days. Certificates renew by themselves.
- **Not issued**: getting it failed. The reason is shown under the address, after `HTTPS:`.
- **Expired**.

The app's `PUBLIC_URL` variable becomes `https://shop.example.com` (its main address) with its next deploy.

## How certificates are made

Certificates are free, public ones, issued and renewed by themselves:

- **By the web proxy on the server**, for most domains. The proxy proves the domain over port 80, so the record must point to the server and port 80 must be open.
- **Through DNS, with Cloudflare**, for domains in a Cloudflare zone you connected. The control server gets the certificate from Let's Encrypt by adding a DNS record, renews it 30 days before it expires, and sends it to the server. This also works when the domain is proxied through Cloudflare.

While a domain's DNS is wrong, a deploy shows a **Warning**: *shop.example.com does not point to this server yet*. It does not stop the deploy, because DNS is often pointed after the app is up.

## Certificates on Overview

When Stackstead holds a certificate for one of your apps' addresses, **Overview** says so in its last line, after *Certificates:*

- **All valid**, with "Next renews in 12 days, by itself" (or "today"): every certificate is good. A certificate is renewed 30 days before it ends, without you doing anything.
- **2 of 9 not valid**, with a link to **Addresses**: a certificate has ended, or the web proxy reported an error getting it. Open **Addresses** to see which address and why.

It counts the addresses of the apps you can see. When Stackstead cannot read the certificates, or none exists yet, the line is left out rather than say they are fine. See [How certificates are made](#how-certificates-are-made).

## Other options

- **Password**: when the app has a password, an address answers only to visitors who give it, and a password on the app protects its temporary address too, or the site would be open there. In an address's menu, **No password on this address** opens that one address on purpose; it then says *No password, on purpose*, and is recorded in Activity.
- **Largest upload**: each address takes requests of up to 100 MB. Under the table, choose a larger limit (up to 1 GB) for an app that takes big uploads or imports. It applies to every address at once.
- **Only this path** (under **More options** when adding an address): with `/api`, only addresses under `/api` reach this part. One address can be shared by parts of the same app this way: `count.example.com` on `web`, and `count.example.com` with only `/ingest` on `jobs`. The longest path wins, and the rest of the address goes to the part with no path. They share one certificate and one DNS record. An address can't be shared with another app.
- **Change the address** in the main domain's menu: add the new one, which becomes main, then remove the old one once the new one works.
- **Remove** in an address's menu stops it reaching the app at once. Its DNS record is left as it is: remove it where the domain's DNS is kept. Its certificate is no longer renewed. Removing the main domain makes the app's next one main, or its Stackstead address.

## Connect Cloudflare

With Cloudflare connected, Stackstead creates or fixes the DNS record when you add a domain, and gets certificates through DNS.

1. In Cloudflare, open **My Profile, API Tokens** and create a token with **Zone, Zone, Read** and **Zone, DNS, Edit**, for the zones you want Stackstead to use.
2. In Stackstead, open **Settings, General**, and beside Cloudflare choose **Connect** (owners and admins).
3. Paste the token and choose **Test and connect**. Stackstead tests it with Cloudflare before saving it, by adding and removing a test record.

You see *Cloudflare is connected. It covers 2 domains.* and the list of domains, each with **Can edit**. The token is stored encrypted on the control server and never shown again.

Records Stackstead makes carry the comment `managed by Stackstead`. It never touches records it did not make: if `shop.example.com` already has one, adding the domain says *shop.example.com already has a DNS record Stackstead did not make, so it was left alone: point it to 203.0.113.7 yourself.* To have the record proxied, tick **Through Cloudflare’s proxy** (under **More options**) when you add the domain.

If you change a record Stackstead made, it leaves it alone and says so on the address. If you delete one at Cloudflare, Stackstead does not make it again: the address says *You removed this record at Cloudflare, so Stackstead stopped managing it.*, and Activity says so too. An admin can choose **Add it back** on the address to have Stackstead make it again and keep it from then on; a domain's record comes back proxied or not, as it was. Stackstead still makes an app address's record under your app domain that Cloudflare refused, on its next check.

**Disconnect** deletes the saved token. Records it already made stay in Cloudflare and keep working; certificates renew only while DNS still points here.

## Give all apps addresses under your domain

Instead of sslip.io, apps can get addresses under one domain of yours, for example `booking-api.apps.example.com`, with one wildcard certificate. This needs Cloudflare connected, because the wildcard certificate is checked through its DNS.

1. In **Settings, General**, under **Address for new apps**, enter a domain in a zone Cloudflare covers, for example `apps.example.com`.
2. Save it.

It says *Apps now get addresses under apps.example.com, for example web.apps.example.com. The wildcard certificate is on its way.* Existing apps move to it with their next deploy; an app in `staging` becomes `booking-api-staging.apps.example.com`. Empty the field to go back to sslip.io. Your own domains on single apps are not changed either way.

## If it doesn't work

| What you see | Does it matter | What to do |
|---|---|---|
| `Set the port booking-api listens on first, in its settings.` | An app without a port has no web address. | Set **Listens on** in the part's **Settings**, deploy, then add the domain. |
| `shop example.com is not a domain name. Use one like shop.example.com.` | Nothing was added. | Check the spelling. |
| `That is a temporary address; every app gets one by itself. Add a domain you own.` | sslip.io and nip.io addresses are made by Stackstead. | Add a domain you own. |
| `shop.example.com is already on one of your other apps …` | Nothing was added. | Remove it from the other app first. Parts of the same app can share it, each with its own path. |
| `shop.example.com is already on web. To share it, give this part its own path …` | Nothing was added. | Under **More options**, set **Only this path** (such as `/api`) for this part. |
| **Points elsewhere** or **No record yet** | Visitors do not reach this app, and its certificate cannot be issued. | Change or add the A record as the line under the address says. DNS changes can take a while to spread. |
| **Not issued** with an `HTTPS:` reason | The domain is served without a valid certificate. | Check that port 80 is open on the server and the record points to it. Behind Cloudflare's proxy, set SSL/TLS to **Full (strict)**. |
| `Cloudflare does not accept this token. Check that it was copied whole and has not expired.` | Nothing was saved. | Copy the token again, or create a new one. |
| `This token cannot see any domains. Create one with Zone, Zone, Read and Zone, DNS, Edit.` | The token has no zones. | Create a token with those permissions for your zones. |
| `This token cannot edit DNS for example.com. Create one with Zone, DNS, Edit.` | Stackstead could not make records. | Add **Zone, DNS, Edit** to the token. |
| `An app domain needs the Cloudflare connector (Settings, General), for its wildcard certificate.` | The app domain was not set. | Connect Cloudflare first. |
| `apps.example.com is not in a domain connected to Cloudflare. Connect its zone in Settings, General first.` | The token does not cover that zone. | Use a token that covers it, then try again. |

A site behind Cloudflare's proxy that answers **525** or **526** has no valid certificate on the server. Connect its Cloudflare zone (see [Connect Cloudflare](#connect-cloudflare)), or set its record to DNS only until the certificate is made.

More in [Troubleshooting](troubleshooting.md).
