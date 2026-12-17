// What the servers list, a server's page and Home share about a server: its
// connection state in a word, its live usage, its size and versions in words.
import type { ServerStatus as Conn, Server } from '@/api/types'
import type { DotTone } from '@/components/dot'
import { gb, pct } from '@/lib/format'

/** Tone and word for each connection state. */
export const CONN: Record<Conn, [DotTone, string]> = {
	online: ['ok', 'Online'],
	reconnecting: ['warn', 'Reconnecting…'],
	offline: ['err', 'Offline'],
	waiting: ['run', 'Waiting for helper'],
}

/** Live usage from the latest sample, or null when there is none. */
export function usage(s: Server): { cpu: number; mem: number; disk: number } | null {
	if (s.status !== 'online' || !s.latest) return null
	return {
		cpu: Math.round(s.latest.cpuPct),
		mem: pct(s.latest.memUsedBytes, s.memTotalBytes),
		disk: pct(s.latest.diskUsedBytes, s.diskTotalBytes),
	}
}

/** "4 vCPU, 7.8 GB, 160 GB", or null before the helper has reported its size. */
export function size(s: Server): string | null {
	if (!s.cpuCount) return null
	return `${s.cpuCount} vCPU, ${gb(s.memTotalBytes)}, ${gb(s.diskTotalBytes)}`
}

/** The helper version for display: "v0.4.1", or a build name such as "dev" as is. */
export function version(v: string): string {
	return /^\d/.test(v) ? `v${v}` : v
}

/** The software versions a server's helper reports (internal/api server_handlers.go). */
export type Software = {
	dockerVersion?: string
	caddyVersion?: string
	/** The current Docker Engine release, and whether this server's is older (#92). */
	dockerCurrent?: string
	dockerBehind?: boolean
	dockerUpgrade?: string
	/** The server's own firewall, as its helper found it when it started (#456). */
	firewall?: Firewall
	/** Whether it installs security updates by itself, and when next, as its helper last said; absent when it cannot tell (#863). */
	securityUpdates?: { on: boolean; nextAt?: string }
	/** Whether visitors reach it on ports 80 and 443, from outside (#455). */
	reach?: Reach
	/** Set while the helper reaches the control server through an old address because the new one failed (#882). */
	helperLink?: HelperLink
}

/** A helper that fell back to the control server's old address. */
export type HelperLink = {
	/** The address it is connected through. */
	using: string
	/** The newer address it could not reach. */
	wanted: string
	/** The technical reason. */
	why?: string
	/**
	 * The address it wanted worked before and has stopped working, and it is
	 * on one of the older addresses it keeps for good (#955).
	 */
	lastResort?: boolean
}

/** The server's own firewall: which one is on, the web rules its helper added, whether 80 and 443 look closed. */
export type Firewall = {
	kind?: 'ufw' | 'firewalld' | 'nftables'
	opened?: string[]
	closed?: boolean
	detail?: string
	checkedAt: string
}

/** One port as seen from outside: it answered, the server said nothing listens, or nothing came back. */
export type PortState = 'open' | 'refused' | 'blocked'

/** The control server's last look at a server's ports 80 and 443 (internal/reach). */
export type Reach = {
	checkedAt: string
	http: PortState
	https: PortState
	/** Visitors get through. */
	reached: boolean
	/** It runs an app with an address, so visitors are affected. */
	serves: boolean
	cause?: 'proxy' | 'server-firewall' | 'provider-firewall'
}

/** True when the server serves apps that visitors cannot reach now. */
export function unreachable(s: Software): boolean {
	return !!s.reach && !s.reach.reached && s.reach.serves
}

/** The ports visitors cannot reach: "ports 80 and 443", "port 443". */
export function closedPorts(r: Reach): string {
	if (r.http !== 'open' && r.https === 'open') return 'port 80'
	if (r.http === 'open' && r.https !== 'open') return 'port 443'
	return 'ports 80 and 443'
}

/** A load average with two decimals. */
export function load(v: number): string {
	return v.toFixed(2)
}

/** When the disk will be full, as the figure's note ends: ", full in about 21 days", ", not filling", or nothing before the numbers come. */
export function fullIn(days: number | null | undefined): string {
	if (days === undefined) return ''
	if (days === null) return ', not filling'
	if (days < 1) return ', full in less than a day'
	const n = Math.round(days)
	return `, full in about ${n} ${n === 1 ? 'day' : 'days'}`
}

/** The CPU line's word: Steady, Rising or Falling, from the last quarter of the period against the rest. */
export function steady(vals: (number | null)[] | undefined): string {
	const known = (vals ?? []).filter((v): v is number => v != null)
	if (known.length < 8) return 'Steady'
	const cut = Math.floor(known.length * 0.75)
	const mean = (xs: number[]) => xs.reduce((a, b) => a + b, 0) / xs.length
	const d = mean(known.slice(cut)) - mean(known.slice(0, cut))
	return d > 10 ? 'Rising' : d < -10 ? 'Falling' : 'Steady'
}
