// v6's app header (the v6 drawing VIEWS.app): the app's tile, name and state, its
// address, server and last deploy, and its tabs, every one at the app's own
// address. Every page of an app draws them through apps/AppTop.

import { type ReactNode, useEffect, useRef, useState } from 'react'
import type { Role } from '@/api/types'
import { Dot } from '@/components/dot'
import { sectionIcon, useFrameSections } from '@/components/frame-sections'
import { IconMark, useIcon } from '@/components/icon-mark'
import { appHue, hueStyle } from '@/components/lane'
import { Go } from '@/components/link'
import { partHref } from '@/components/part-pick'
import { cn } from '@/lib/utils'
import { atLeast } from '@/workspace'

/** An app's own mark while none is chosen: its first letter, white on a colour of its own. */
export function LetterMark({ name, className, match }: { name: string; className?: string; match?: string }) {
	return (
		<span
			data-match={match}
			className={cn('mark-tile grid shrink-0 place-items-center', className)}
			style={hueStyle(appHue(name))}
			aria-hidden="true"
		>
			<span className="mark-letter">{(name.trim()[0] ?? '?').toUpperCase()}</span>
		</span>
	)
}

/** The app's mark (redesign/v10-refresh identity.js drawMark82): the icon chosen for it (#2162), else its first letter, white on a colour of its own. */
export function AppTile({
	name,
	large,
	small,
	tiny,
	row,
	mark,
	orb,
	head,
	pick,
}: {
	name: string
	large?: boolean
	small?: boolean
	/** The sidebar's size (V7 side7.js): 20px. */
	tiny?: boolean
	/** A table row's size (V7 .tb7-n .mono-tile.xs): 22px. */
	row?: boolean
	/** The Overview's mark (redesign/v10 .mark8): 31px, 9px corners. */
	mark?: boolean
	/** The middle of an app's Orbit (redesign/v10 .badgeOrbit82 .mark8): 53px, 15px corners. */
	orb?: boolean
	/** The heading of an app's page (redesign/v10 .app-id .mark8): 40px, 11px corners. */
	head?: boolean
	/** A choice in a side panel (redesign/v10-refresh drawers.css .picker8 .mark8): 33px, 10px corners. */
	pick?: boolean
}) {
	const icon = useIcon('app', name)
	const size = cn(
		large
			? 'size-11.5 rounded-13'
			: orb
				? 'size-13.25 rounded-card @max-orbit-m:size-11'
				: head
					? 'size-10 rounded-11 max-md:size-9'
					: pick
						? 'size-8.25 rounded-10'
						: mark
							? 'size-7.75 rounded-9'
							: row
								? 'size-5.5 rounded-chip'
								: tiny
									? 'size-5 rounded-chip'
									: small
										? 'size-7.25 rounded-lg'
										: 'size-8.5 rounded-lg text-more',
	)
	const own = (
		<LetterMark name={name} className={size} match={large ? 'tile-lg' : tiny ? 'tile-xs' : undefined} />
	)
	return icon ? <IconMark icon={icon} className={size} fallback={own} /> : own
}

/**
 * The app's tabs, each at the app's own address. V7 (the v7 drawing, approved 2026-11-30): no
 * Environments tab (the copy menu beside the app's name holds the copies) and no Stackstead
 * way tab (Overview's last fact opens it); their pages keep their addresses. Domains is
 * named Addresses, at its old address.
 */
/** The sections listed under Change it in the frame's column. */
const SETUP = new Set(['environments', 'way', 'variables', 'domains', 'settings'])

/** The sections with the choice of a part at their top (part-bar.tsx). */
const BY_PART = new Set(['settings', 'logs', 'metrics', 'terminal', 'variables'])

export function AppTabs({
	ws,
	app,
	current,
	memberRole,
	query = '',
	part,
	deploying = false,
	marks,
}: {
	ws: string
	app: string
	/** The tab shown. */
	current: string
	memberRole: Role
	/** The environment shown, as "?env=staging", so every tab keeps it (empty for production). */
	query?: string
	/** The part chosen, kept from one page that shows a part to the next (#2463). */
	part?: string
	/** A deploy of the app is running; a dot on the Deployments tab. */
	deploying?: boolean
	/** The tabs with changes waiting for a deploy get a dot (#951). */
	marks?: { variables: boolean; settings: boolean }
}) {
	const dev = atLeast(memberRole, 'developer')
	const project = `/${ws}/apps/${app}`
	const all: [id: string, name: string, may: boolean][] = [
		['overview', 'Overview', true],
		['deployments', 'Deployments', true],
		['alerts', 'Alerts', true],
		['metrics', 'Metrics', true],
		['logs', 'Logs', dev],
		['terminal', 'Terminal', dev],
		['files', 'Files', true],
		['settings', 'Settings', dev],
		['environments', 'Environments', true],
		['way', 'Setup checklist', true],
		['variables', 'Variables', dev],
		['domains', 'Addresses', dev],
	]
	const listing = all.filter(([, , may]) => may)
	// The row over a narrow page keeps to what is used most: these two are in the column (V7's ruling).
	const tabs = listing.filter(([id]) => id !== 'environments' && id !== 'way')
	const href = (id: string) => {
		const to = `${id === 'overview' ? project : `${project}/${id}`}${query}`
		return BY_PART.has(id) ? partHref(to, part) : to
	}
	// The frame's column lists the same sections, the setup ones under Change it (#2463).
	const listed = useFrameSections({
		label: 'App sections',
		items: listing.map(([id, name]) => {
			const changed = (id === 'variables' || id === 'settings') && !!marks?.[id]
			return {
				id,
				name,
				href: href(id),
				current: id === current,
				icon: sectionIcon(id),
				setup: SETUP.has(id),
				...(id === 'deployments' && deploying
					? { dot: 'run' as const, note: 'a deploy is running' }
					: changed
						? { dot: 'warn' as const, note: 'has changes waiting for a deploy' }
						: {}),
			}
		}),
	})
	// On a phone the tabs scroll sideways (#1779): the open one is brought into view, and an
	// edge with more tabs past it fades, so the row reads as one that goes on.
	const bar = useRef<HTMLElement>(null)
	const [more, setMore] = useState({ before: false, after: false })
	// biome-ignore lint/correctness/useExhaustiveDependencies: rerun when the open tab or the tabs shown change, read through the DOM.
	useEffect(() => {
		const el = bar.current
		if (!el) return
		const on = el.querySelector<HTMLElement>('[aria-current="page"]')
		if (
			on &&
			(on.offsetLeft < el.scrollLeft || on.offsetLeft + on.offsetWidth > el.scrollLeft + el.clientWidth)
		)
			el.scrollLeft = on.offsetLeft - (el.clientWidth - on.offsetWidth) / 2
		const look = () =>
			setMore({
				before: el.scrollLeft > 1,
				after: el.scrollLeft + el.clientWidth < el.scrollWidth - 1,
			})
		look()
		el.addEventListener('scroll', look, { passive: true })
		// The bar's width or its tabs can change without the window's: watch the bar itself.
		const seen = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(look)
		seen?.observe(el)
		window.addEventListener('resize', look)
		return () => {
			el.removeEventListener('scroll', look)
			window.removeEventListener('resize', look)
			seen?.disconnect()
		}
	}, [current, tabs.length])
	return (
		<nav
			ref={bar}
			aria-label="App sections"
			data-match="tabs"
			data-more-before={more.before || undefined}
			data-more-after={more.after || undefined}
			className={cn(
				'mt-6.5 flex gap-0.5 overflow-x-auto border-b border-line [scrollbar-width:none]',
				more.after && 'mask-r-from-85%',
				more.before && 'mask-l-from-85%',
				// The frame's column lists them beside the page (v10); on a narrow screen it is in the menu.
				listed && 'side:hidden',
			)}
		>
			{tabs.map(([id, name]) => (
				<Go
					key={id}
					href={href(id)}
					aria-current={id === current ? 'page' : undefined}
					data-match={id === current ? 'tab-on' : 'tab'}
					className="relative inline-flex h-10 items-center gap-1.75 px-2.75 font-medium whitespace-nowrap text-ink-3 transition-ink after:absolute after:inset-x-2 after:-bottom-px after:h-0.5 after:rounded-full hover:text-ink current:text-ink current:after:bg-ink"
				>
					{name}
					{id === 'deployments' && deploying && <Dot tone="run" />}
					{(id === 'variables' || id === 'settings') && marks?.[id] && (
						<>
							<Dot tone="warn" className="size-1.5" />
							<span className="sr-only">has changes waiting for a deploy</span>
						</>
					)}
				</Go>
			))}
		</nav>
	)
}

/** The header of an app's page (redesign/v10 .app-head): its mark, its name at the page heading's size, its copy and state, the line under it, and its actions. */
export function AppHeader({
	name,
	switcher,
	state,
	description,
	meta,
	actions,
}: {
	name: string
	/** Which environment is shown, in the title (the v6 drawing envSwitch). */
	switcher?: ReactNode
	state: ReactNode
	/** The app's "what" line, shown under the title when given. */
	description?: string
	meta: ReactNode
	actions?: ReactNode
}) {
	return (
		<header
			data-match="app-head"
			className="flex flex-wrap items-center justify-between gap-4.5 max-page:items-start max-page:gap-3.25"
		>
			<div data-match="app-id" className="flex min-w-0 items-center gap-3.5 max-md:items-start">
				<AppTile name={name} head />
				<div className="min-w-0">
					<h1
						data-match="h1"
						className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 text-page font-hello tracking-title8 break-words"
					>
						<span className="min-w-0 wrap-anywhere">{name}</span>
						{switcher}
						{state}
					</h1>
					{/* v10 .app-meta: the address, what it is, its server and what runs, on one line. */}
					<div
						data-match="app-meta"
						className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1 text-ui text-ink-3 max-page:mt-1.25"
					>
						{meta}
						{description && <span>{description}</span>}
					</div>
				</div>
			</div>
			{actions && <div className="flex items-center gap-2">{actions}</div>}
		</header>
	)
}
