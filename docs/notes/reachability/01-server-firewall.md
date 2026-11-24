# Reachability, piece A: the server's own firewall

Issue #456. Seen on the owner's server ss1 (Vultr, Ubuntu): ufw was on with only 22/tcp allowed, so the web proxy listened on 80 and 443 but no visitor reached it.

## Scope (owner's OK, 2026-11-24)

Only add 80/tcp, 443/tcp and 443/udp to an active ufw. Never turn ufw off, never remove or change another rule, never touch SSH's rule. Any other firewall is reported, never changed.

## What it does

- `agent.CheckFirewall` (`internal/agent/firewall.go`) runs once each time the helper starts (`cmd/agent/main.go`, `firewall`). A new server's helper starts at the end of the installer, so it covers new servers; a server that joined earlier gets it when its helper next starts, which an update does.
- **ufw on:** reads `ufw status`, and for each of the three rules adds `ufw allow <rule> comment "Stackstead web proxy"` only when no rule from Anywhere already covers it (single ports, comma lists, ranges and rules without a protocol count; a rule for one address, one interface or an app profile does not). ufw itself also skips an identical rule.
- A deny or reject rule that comes first for a web port is left alone and reported (ufw uses the first match, so the port stays closed).
- **ufw off:** left alone. The helper then looks for firewalld (`systemctl is-active firewalld`, then `firewall-cmd --list-all` for http/https) and for nftables input chains that drop by default without accepting tcp 80 and 443. Neither is changed; the report says `closed` with a sentence for the dashboard.
- A helper not running as root (development) cannot read ufw or nftables: it reports nothing found.
- The result goes in every hello (`proto.Hello.Firewall`). The control server stores it (`servers.firewall`, migration 00044) only when it is a new check (a new `checkedAt`), and writes Activity `server.firewall.open` on the server when rules were added, once per check: "Opened the web ports in ss1's firewall (ufw: 80/tcp, 443/tcp, 443/udp) so visitors reach its apps. Every other rule, SSH included, is unchanged."
- The server's JSON carries `firewall` for piece B (#455), which says it in words on the server's page.

## Tests

- `internal/agent/firewall_test.go`: ufw with only 22 gets the three rules (`TestFirewallUFWWithOnlySSHGetsTheThreeRules`); ufw inactive is left alone (`TestFirewallUFWInactiveIsLeftAlone`); an existing rule is not duplicated (`TestFirewallExistingRulesAreNotDuplicated`, `TestFirewallOnlyMissingRulesAreAdded`); a rule for one address does not count; a deny rule is left and reported; a failed rule is reported; SSH, disable, delete and reset are never run (`TestFirewallNeverTouchesSSH`); firewalld and nftables are reported, not changed.
- `internal/fleet/hub_test.go`: `TestHelloSavesFirewallAndRecordsOpenedRulesOnce` (two connects, one Activity entry), `TestHelloSavesOtherFirewallWithoutActivity`.
