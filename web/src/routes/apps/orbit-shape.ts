// The shape of an app's Orbit (redesign/v10 orbit-topology.js, IMPLEMENTATION.md section 4): which
// part sits in the middle, which links are drawn, and whether the parts fit a circle around it or
// two rows. Only declared links are drawn: Visitors to each part the internet reaches, and each
// part to every part it reaches (its variables name it). Two parts on one server are not linked
// for that alone. A shape Orbit cannot draw legibly (more than ten parts, more than three that run
// code beside more than four that keep data) has no Orbit: the page shows Map or List.
import type { MapPart } from '@/api/app-map'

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
	 * Otherwise the parts that run code are a row above the parts that keep data.
	 */
	radial: boolean
	/** The upper row: the middle part, the public ones and the ones that run code. */
	compute: MapPart[]
	/** The lower row: what keeps data, and what is outside the server. */
	services: MapPart[]
}

const RUNS_CODE: readonly MapPart['role'][] = ['web', 'proxy', 'worker', 'job']

/** The part in the middle of Orbit. */
export function hubOf(parts: MapPart[]): MapPart | undefined {
	return (
		parts.find((p) => p.public && p.kind !== 'database') ??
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

/** Orbit's layout for these parts, or null when it cannot draw them legibly. */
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
	// With three in the upper row, the middle part sits in the middle.
	if (compute.length === 3 && compute[0] === hub) compute.unshift(...compute.splice(1, 1))
	if (!radial && (compute.length > 3 || services.length > 4)) return null
	return { hub, others, edges: orbitEdges(parts), radial, compute, services }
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
