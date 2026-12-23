// The shape of an app's Orbit (redesign/v10 orbit-topology.js, IMPLEMENTATION.md section 4): which
// part sits in the middle, which links are drawn, and whether the parts fit a circle around it or
// rows. Only declared links are drawn: Visitors to each part the internet reaches, and each
// part to every part it reaches (its variables name it). Two parts on one server are not linked
// for that alone. Any app up to ten parts is drawn, in as many rows as it needs (#2148); above that the
// page shows List or Map and says why.

import type { MapPart } from '@/api/app-map'
import { frontPart } from '@/routes/apps/app-state'

/** Above this many parts the Overview opens on List, and Orbit is not offered (HANDOFF.md). */
export const ORBIT_MAX_PARTS = 10

/** A link Orbit draws: from Visitors (`visitors`) or a part's id, to a part's id. */
export type OrbitEdge = [from: string, to: string]

/** How Orbit lays an app out. */
export interface OrbitShape {
	/** The part in the middle: the one the internet reaches, else the web part, else the first. */
	hub: MapPart
	/** Every other part. */
	others: MapPart[]
	/** The declared links, each once. */
	edges: OrbitEdge[]
	/**
	 * One middle part with up to four parts it reaches and nothing else: they sit around it.
	 * Otherwise the parts that run code are in rows above the parts that keep data.
	 */
	radial: boolean
	/** Not around the middle: the rows from the top, first what runs code, then what keeps data or is outside. */
	rows: MapPart[][]
}

const RUNS_CODE: readonly MapPart['role'][] = ['web', 'proxy', 'worker', 'job']

/** The part in the middle of Orbit. */
export function hubOf(parts: MapPart[]): MapPart | undefined {
	return (
		frontPart(parts.filter((p) => p.kind !== 'database')) ??
		parts.find((p) => p.role === 'web' && p.kind === 'app') ??
		parts.find((p) => p.kind === 'app') ??
		parts[0]
	)
}

/** The links Orbit draws: declared ones only, without repeats, links to itself or to a part not in the app. */
export function orbitEdges(parts: MapPart[]): OrbitEdge[] {
	const ids = new Set(parts.map((p) => p.id))
	const out: OrbitEdge[] = []
	for (const p of parts) {
		if (p.public) out.push(['visitors', p.id])
		for (const to of new Set(p.reaches ?? [])) if (to !== p.id && ids.has(to)) out.push([p.id, to])
	}
	return out
}

/** Orbit's layout for these parts, or null for none, or more than it can draw legibly. */
export function orbitShape(parts: MapPart[]): OrbitShape | null {
	if (parts.length === 0 || parts.length > ORBIT_MAX_PARTS) return null
	const hub = hubOf(parts)
	if (!hub) return null
	const others = parts.filter((p) => p !== hub)
	const reached = new Set(hub.reaches ?? [])
	const radial =
		others.length <= 4 && others.every((p) => !p.public && !(p.reaches ?? []).length && reached.has(p.id))
	const compute = parts.filter((p) => p === hub || p.public || RUNS_CODE.includes(p.role))
	const services = parts.filter((p) => !compute.includes(p))
	// The middle part's own row holds up to three, itself in the middle of them.
	const beside = compute.filter((p) => p !== hub)
	const first = [hub, ...beside.slice(0, 2)]
	if (first.length === 3) first.unshift(...first.splice(1, 1))
	const rows = [first, ...inRows(beside.slice(2)), ...inRows(services)]
	return { hub, others, edges: orbitEdges(parts), radial, rows }
}

/** The most parts side by side that stay readable on a phone. */
const ROW_MAX = 4

/** Parts in as few rows as they need, as even as they go: five are three and two. */
function inRows(parts: MapPart[]): MapPart[][] {
	const n = Math.ceil(parts.length / ROW_MAX)
	const out: MapPart[][] = []
	let at = 0
	for (let i = 0; i < n; i++) {
		const size = Math.ceil((parts.length - at) / (n - i))
		out.push(parts.slice(at, at + size))
		at += size
	}
	return out
}

/** The views an app's Architecture offers, and the one it opens on. */
export type ArchView = 'orbit' | 'map' | 'list'

/**
 * The view to show: the person's own choice when it is still offered, else Orbit when it can draw
 * the app, else List above ten parts, else Map.
 */
export function openingView(parts: MapPart[], shape: OrbitShape | null, kept: ArchView | null): ArchView {
	if (kept === 'list' || kept === 'map') return kept
	if (kept === 'orbit' && shape) return 'orbit'
	if (parts.length > ORBIT_MAX_PARTS) return 'list'
	return shape ? 'orbit' : 'map'
}
