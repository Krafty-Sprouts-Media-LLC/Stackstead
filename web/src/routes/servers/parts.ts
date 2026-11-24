// What the servers list, a server's page and Home share about a server: its
// connection state in a word, its live usage, its size and versions in words.
import type { ServerStatus as Conn, Server } from '@/api/types'
import type { DotTone } from '@/components/dot'
import { gb, pct } from '@/lib/format'

/** Tone and word for each connection state. */
export const CONN: Record<Conn, [DotTone, string]> = {
	online: ['ok', 'Online'],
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
}

/** A load average with two decimals. */
export function load(v: number): string {
	return v.toFixed(2)
}
