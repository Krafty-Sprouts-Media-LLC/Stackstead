// The sidebar's navigation. Groups follow the approved design (Overview, Ship,
// Data, Infrastructure, Observe, Assistant); only screens that exist are
// listed, so groups appear as their first screen lands.
import type { LinkProps } from '@tanstack/react-router'

/** One navigation entry: a route path, its label and its icon (demo v4 names). */
export type NavItem = { to: NonNullable<LinkProps['to']>; label: string; icon: string }

/** Navigation groups, in sidebar order. */
export const NAV: { group: string; items: NavItem[] }[] = [
	{ group: 'Overview', items: [{ to: '/', label: 'Home', icon: 'ph-house' }] },
]

/** The label for a path, for the breadcrumb. */
export function pageLabel(path: string): string {
	for (const g of NAV) for (const it of g.items) if (it.to === path) return it.label
	return 'Page not found'
}
