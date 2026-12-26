// The workspace menu, v10 (redesign/v10 navigation.js global82, navigation.css): dark in both
// themes. Stackstead's mark; New; Overview, Apps, Deployments, Servers and Addresses; a line;
// Backups, Alerts and Activity; the pinned apps; at the foot the control server and Settings, and
// you. On an app's or a server's page it folds to a strip of icons beside that page's own column,
// and opens over the page while the keyboard is in it, or when its button in the top bar says so;
// the page never moves. A pointer on an icon only names it (#2122). Tokens only: src/test/drift.test.ts holds this file.

import { useQuery } from '@tanstack/react-query'
import { Link, useMatchRoute, useRouterState } from '@tanstack/react-router'
import type { ComponentProps } from 'react'
import { aiRequestsQuery } from '@/api/ai'
import { alertCountQuery } from '@/api/alerts'
import { Glyph } from '@/components/glyph'
import { BrandMark } from '@/components/mark'
import { cn } from '@/lib/utils'
import type { MyWorkspace } from '@/workspace'
import { AccountMenu } from './account-menu'
import { type Area, TOP_AREAS, WORKSPACE_AREAS } from './nav'
import { NewMenu } from './new-menu'
import { ControlRow, PinnedApps, RAIL_ICON, RAIL_ROW } from './side-lists'

const ROLE_LABEL = { owner: 'Owner', admin: 'Admin', developer: 'Developer', viewer: 'Viewer' } as const

/** What a count says: open alerts with an outage (red), open alerts without one (amber, #1637), deploys running. */
type Tone = 'alert' | 'warn' | 'live'

/** A count beside a menu entry: open alerts (red with an outage, else amber) or deploys running (violet). */
function Count({ n, tone, compact }: { n?: number; tone: Tone; compact: boolean }) {
	if (n == null || n <= 0) return null
	// Folded, a count is a dot on the icon's corner (redesign/v10 @container strip).
	if (compact)
		return (
			<span
				aria-hidden
				className={cn(
					'absolute top-1.25 right-1.25 size-1.75 rounded-pill ring-2 ring-rail',
					tone === 'alert' ? 'bg-err' : tone === 'warn' ? 'bg-warn' : 'bg-rail-live',
				)}
			/>
		)
	return (
		<span
			data-match={tone === 'live' ? 'count-brand' : `count-${tone === 'alert' ? 'err' : 'warn'}`}
			className={cn(
				'ml-auto min-w-5.25 rounded-6 px-1 text-center text-tag font-semibold tabular-nums',
				tone === 'alert'
					? 'bg-rail-count-bg text-rail-count group-current:bg-rail-bright group-current:text-rail-count-on'
					: tone === 'warn'
						? 'bg-warn/15 text-warn group-current:bg-rail-bright group-current:text-warn-ink'
						: 'bg-rail-hover-2 text-rail-add group-current:bg-rail-bright group-current:text-rail-on',
			)}
		>
			{n}
		</span>
	)
}

function AreaLink({
	area,
	ws,
	compact,
	count,
	tone = 'alert',
}: {
	area: Area
	ws: string
	compact: boolean
	count?: number
	tone?: Tone
}) {
	const matchRoute = useMatchRoute()
	const path = useRouterState({ select: (s) => s.location.pathname })
	// Overview is lit only on itself; the rest also for the pages inside them. An app's page lights
	// Apps, a server's (and the control server's) Servers, one deployment Deployments (v10 area()).
	const here =
		area.to === '/$ws'
			? path.replace(/\/$/, '') === `/${ws}`
			: Boolean(matchRoute({ to: area.to, params: { ws }, fuzzy: true })) ||
				(area.id === 'servers' && path.startsWith(`/${ws}/control`)) ||
				(area.id === 'apps' && path.startsWith(`/${ws}/new/app`)) ||
				(area.id === 'servers' && path.startsWith(`/${ws}/new/server`))
	// Folded, the icon is named with its count; open, the row's own words say it. (The bell says
	// "Alerts, 2 open"; this says it its own way, so the two are told apart.)
	const said =
		count && count > 0 ? `${area.label}: ${count} ${tone === 'live' ? 'deploying' : 'open'}` : area.label
	return (
		<Link
			to={area.to}
			params={{ ws }}
			activeOptions={{ exact: area.to === '/$ws' }}
			className={cn(RAIL_ROW, compact && 'w-10 overflow-hidden')}
			data-match={here ? 'nav-on' : 'nav-a'}
			aria-current={here ? 'page' : undefined}
			aria-label={compact ? said : undefined}
			data-tip={compact ? said : undefined}
			data-tip-side="right"
		>
			<Glyph name={area.icon} className={RAIL_ICON} />
			{!compact && <span className="min-w-0 truncate">{area.label}</span>}
			<Count n={count} tone={tone} compact={compact} />
		</Link>
	)
}

/** The workspace menu; compact is the strip of icons, which may stand open over the page (wide). */
export function WorkspaceMenu({
	current,
	running,
	compact,
	wide,
	rest,
}: {
	current?: MyWorkspace
	running: number
	/** Folded to the strip: an app's or a server's page, or folded by its button. */
	compact: boolean
	/** The strip stands open over the page. */
	wide: boolean
	/** Tells the frame when the mouse settles on the strip, and when it leaves. */
	rest?: Pick<ComponentProps<'nav'>, 'onPointerMove' | 'onPointerLeave'>
}) {
	const ws = current?.id ?? ''
	const alerts = useQuery({ ...alertCountQuery(ws), enabled: !!current })
	// Requests of an AI that wait for a person (#2452).
	const requests = useQuery({ ...aiRequestsQuery(ws), enabled: !!current })
	const asks = requests.data?.filter((r) => r.state === 'waiting').length
	const path = useRouterState({ select: (s) => s.location.pathname })
	const folded = compact && !wide
	return (
		<nav
			aria-label="Stackstead"
			data-match="side"
			{...rest}
			data-compact={compact || undefined}
			data-wide={wide || undefined}
			className={cn(
				'flex h-full min-h-0 flex-col overflow-hidden bg-rail px-2.75 tracking-body text-rail-text transition-menu',
				compact ? 'absolute inset-y-0 left-0 z-10 w-15.5' : 'w-58',
				wide && 'w-58 shadow-rail-wide',
			)}
		>
			{current ? (
				<Link
					to="/$ws"
					params={{ ws }}
					aria-label={`${current.name}: Overview`}
					data-match="brand"
					className="flex min-h-16 shrink-0 items-center gap-3.5 px-1.25 text-wordmark font-tile tracking-wordmark whitespace-nowrap text-rail-bright short:min-h-14.5 shorter:min-h-13.5 max-page:min-h-13.75"
				>
					<BrandMark />
					{!folded && <span>Stackstead</span>}
				</Link>
			) : (
				<Link
					to="/"
					className="flex min-h-16 shrink-0 items-center gap-3.5 px-1.25 text-wordmark font-tile tracking-wordmark whitespace-nowrap text-rail-bright"
				>
					<BrandMark />
					{!folded && <span>Stackstead</span>}
				</Link>
			)}
			{current && (
				<>
					<div
						data-match="rail"
						className={cn(
							'flex-1 overflow-x-hidden overflow-y-auto overscroll-contain [scrollbar-width:none]',
							!folded && 'pt-2',
						)}
					>
						<NewMenu variant="rail" folded={folded} />
						{TOP_AREAS.map((a) => (
							<AreaLink
								key={a.id}
								area={a}
								ws={ws}
								compact={folded}
								count={a.id === 'deployments' ? running : undefined}
								tone="live"
							/>
						))}
						<hr className={cn('my-3 border-rail-line', folded ? 'w-10' : 'mx-1.5')} />
						{WORKSPACE_AREAS.map((a) => (
							<AreaLink
								key={a.id}
								area={a}
								ws={ws}
								compact={folded}
								count={a.id === 'alerts' ? alerts.data?.open : a.id === 'ai' ? asks : undefined}
								// Red only while an outage is open, as the bell: a backup problem alone is amber (#1637).
								tone={a.id === 'alerts' && (alerts.data?.outage ?? 0) > 0 ? 'alert' : 'warn'}
							/>
						))}
						<PinnedApps ws={ws} compact={folded} />
					</div>
					<div
						data-match="foot"
						className="shrink-0 overflow-x-hidden overflow-y-auto border-t border-rail-line py-2 short:py-1.25"
					>
						<ControlRow ws={ws} compact={folded} />
						<Link
							to="/$ws/settings"
							params={{ ws }}
							aria-label={folded ? 'Settings' : undefined}
							data-tip={folded ? 'Settings' : undefined}
							data-tip-side="right"
							aria-current={path.startsWith(`/${ws}/settings`) ? 'page' : undefined}
							className={cn(RAIL_ROW, folded && 'w-10 overflow-hidden')}
						>
							<Glyph name="gear" className={RAIL_ICON} />
							{!folded && <span>Settings</span>}
						</Link>
					</div>
					<div className="shrink-0">
						<AccountMenu folded={folded} role={ROLE_LABEL[current.role]} rail />
					</div>
				</>
			)}
		</nav>
	)
}
