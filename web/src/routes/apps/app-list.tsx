// The apps as v10 lists them (redesign/v10 views.js inventory8, appRow8 and map8, overview.js
// cards81, opened with ?now=1): a list with columns to sort by, cards, or a map by server. Home
// shows six in its panel; the Apps page shows every one, and there each app also says its parts,
// its backups' trouble, its exception and its memory, which the page has said since v6.
import { FlagIcon } from 'lucide-react'
import { Fragment, useState } from 'react'
import type { Project, WorkspaceDeployment } from '@/api/apps'
import type { Overview } from '@/api/overview'
import type { Server } from '@/api/types'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Meter } from '@/components/meter'
import { StateBadge } from '@/components/panel'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { trendPath } from '@/components/trend-chart'
import { agoTiny, mem } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AppTile } from '@/routes/apps/app-header'
import { ServerMap } from '@/routes/servers/fleet'
import type { SideApp } from '@/shell/side-lists'

/** How the apps are laid out (redesign/v10 W.layout). */
export type AppsLayout = 'list' | 'cards' | 'map'
type Sort = 'default' | 'name' | 'server' | 'rate' | 'memory' | 'deploy'

/** One app as the list shows it. */
export interface AppRow {
	side: SideApp
	href: string
	servers: string[]
	/** Requests in the newest complete minute; undefined when none were reported. */
	rpm?: number
	/** Its requests in each complete minute of the last hour, for its small line. */
	line?: (number | null)[]
	/** Its newest deployment, if the list read holds one. */
	last?: WorkspaceDeployment
	/** Its parts, and the memory they use now. */
	parts: number
	memBytes: number
	/** What only the Apps page says; Home's rows leave it out. */
	more?: AppMore
}

/** What the Apps page says of an app beyond Home's row. */
export interface AppMore {
	/** Its parts by name, red when one needs you. */
	parts: { id: string; label: string; bad: boolean }[]
	/** A backup problem beside its state ("backups failing"). */
	note?: string
	/** The first thing it keeps that is not the Stackstead way. */
	exception?: string
	/** Its parts' memory limits together. */
	limitBytes: number
}

/** The servers a project's copies run on, by name. */
export function serversOf(p: Project): string[] {
	return [...new Set(p.environments.map((e) => e.serverName).filter(Boolean))]
}

/** Each app's parts, the memory they use now and their limits, from the overview. */
export function appUse(ov: Overview | undefined): Map<string, { parts: number; mem: number; limit: number }> {
	const out = new Map<string, { parts: number; mem: number; limit: number }>()
	for (const sv of ov?.servers ?? [])
		for (const a of sv.apps) {
			const t = out.get(a.projectId) ?? { parts: 0, mem: 0, limit: 0 }
			t.parts += a.parts.length
			t.mem += a.parts.reduce((x, p) => x + p.memBytes, 0)
			t.limit += a.parts.reduce((x, p) => x + p.limitBytes, 0)
			out.set(a.projectId, t)
		}
	return out
}

/** The row's columns (redesign/v10 .row8), narrowing as the panel does. */
const ROW =
	'grid items-center gap-2.5 border-t border-line px-5.5 @max-dash-m/page:px-4 @max-row-m:gap-1.5 @max-row-m:grid-cols-apps-m @max-perf-s:grid-cols-apps-s @max-row-xs:grid-cols-apps-xs'
/** With the Apps page's Memory, while there is room for it. */
const COLS = { plain: 'grid-cols-apps', full: 'grid-cols-apps-full' }

/** The switch between a list, cards and the server map. */
export function LayoutSwitch({ value, onChange }: { value: AppsLayout; onChange: (v: AppsLayout) => void }) {
	return (
		<Seg
			label="Show the apps as"
			value={value}
			onChange={onChange}
			small
			options={[
				['list', <LayoutIcon key="list" name="list" label="List" />],
				['cards', <LayoutIcon key="cards" name="dashboard" label="Cards" />],
				['map', <LayoutIcon key="map" name="map" label="Server map" />],
			]}
		/>
	)
}

function LayoutIcon({ name, label }: { name: GlyphName; label: string }) {
	return (
		<>
			<Glyph name={name} size="sm" />
			<span className="sr-only">{label}</span>
		</>
	)
}

/** The apps in the chosen layout, in the order given until a column is chosen. */
export function AppsBody({
	ws,
	apps,
	layout,
	most,
	servers,
	room,
	saturated,
	canAddApp,
	full,
}: {
	ws: string
	apps: AppRow[]
	layout: AppsLayout
	/** Only the first so many; the map shows every one. */
	most?: number
	/** The servers on the map. */
	servers: Server[]
	/** Each server's room for new apps, by id. */
	room: Map<string, number>
	/** The deployments read are only the newest: an app without one there may still have deployed. */
	saturated: boolean
	canAddApp: boolean
	/** The Apps page: memory has a column. */
	full?: boolean
}) {
	const [sort, setSort] = useState<Sort>('default')
	const time = (a: AppRow) => (a.last ? Date.parse(a.last.createdAt) : 0)
	const order: Record<Sort, (a: AppRow, b: AppRow) => number> = {
		default: () => 0,
		name: (a, b) => a.side.p.name.localeCompare(b.side.p.name),
		server: (a, b) => (a.servers[0] ?? '').localeCompare(b.servers[0] ?? ''),
		rate: (a, b) => (b.rpm ?? 0) - (a.rpm ?? 0),
		memory: (a, b) => b.memBytes - a.memBytes,
		deploy: (a, b) => time(b) - time(a),
	}
	const sorted = [...apps].sort(order[sort])
	const shown = sorted.slice(0, most)
	const col = (label: string, key: Sort) => (
		<button
			type="button"
			aria-pressed={sort === key}
			onClick={() => setSort(sort === key ? 'default' : key)}
			className="inline-flex items-center gap-1 whitespace-nowrap hover:text-brand aria-pressed:text-brand"
		>
			{label}
			<Glyph name={sort === key ? 'down' : 'expand'} className="size-3" />
		</button>
	)
	const row = cn(ROW, full ? COLS.full : COLS.plain)
	if (layout === 'map')
		return (
			<ServerMap
				addHref={canAddApp ? `/${ws}/new/app` : undefined}
				hosts={servers.map((s) => ({
					id: s.id,
					name: s.name,
					href: `/${ws}/servers/${s.name}`,
					line: room.has(s.id) ? `${mem(room.get(s.id) ?? 0)} room` : s.statusSentence,
					apps: sorted
						.filter((a) => a.side.p.environments.some((e) => e.serverId === s.id))
						.map((a) => ({
							key: a.side.p.id,
							name: a.side.p.name,
							href: a.href,
							tone: a.side.tone,
							word: a.side.word,
							parts: a.parts,
						})),
				}))}
			/>
		)
	if (layout === 'cards')
		return (
			<div data-match="cards" className="grid grid-cols-cards border-t border-line">
				{shown.map((a) => (
					<Go
						key={a.side.p.id}
						href={a.href}
						className="group flex flex-col gap-2.25 p-4.25 shadow-cell hover:bg-fill"
					>
						<span className="flex flex-wrap items-center gap-2.25">
							<AppTile name={a.side.p.name} mark />
							<b
								className="min-w-19.5 flex-1 truncate font-name group-hover:text-brand"
								title={a.side.p.name}
							>
								{a.side.p.name}
							</b>
							<StateBadge tone={a.side.tone} wrap>
								{a.side.word}
							</StateBadge>
						</span>
						{a.more && <Notes more={a.more} />}
						{a.more && <PartNames parts={a.more.parts} />}
						<span className="mt-auto flex items-center justify-between text-note">
							<span className="text-fine text-ink-3">
								{a.parts} {a.parts === 1 ? 'part' : 'parts'}
								{a.memBytes > 0 && `, ${mem(a.memBytes)} in use`}
							</span>
							<span className="tabular-nums">{a.rpm == null ? '—' : Math.round(a.rpm)} req/min</span>
						</span>
						<span className="flex items-center gap-1.5 text-fine text-ink-3">
							<Glyph name="server" size="sm" />
							{a.servers.join(', ') || 'No server'}
						</span>
					</Go>
				))}
			</div>
		)
	return (
		<div>
			<div
				data-match="row-labels"
				className={cn(row, 'min-h-9.25 bg-bg text-tag font-medium text-ink-3 @max-row-xs:text-row-xs')}
			>
				<span>{col('App', 'name')}</span>
				<span>Status</span>
				<span className="@max-row-m:hidden">{col('Server', 'server')}</span>
				<span>{col('Req/min', 'rate')}</span>
				{full && <span className="@max-row-m:hidden">{col('Memory', 'memory')}</span>}
				<span className="@max-perf-s:hidden">{col('Last deploy', 'deploy')}</span>
				<span />
			</div>
			{shown.map((a) => (
				<Go
					key={a.side.p.id}
					href={a.href}
					data-match="row"
					className={cn(row, 'group min-h-15 py-2.25 text-note text-ink-2 @max-row-xs:text-tag')}
				>
					<span className="flex min-w-0 items-center gap-2.5 @max-perf-s:gap-1.75">
						<AppTile name={a.side.p.name} mark />
						<span className="grid min-w-0">
							<b
								className="truncate text-ui leading-issue font-name text-ink group-hover:text-brand"
								title={a.side.p.name}
							>
								{a.side.p.name}
							</b>
							{a.more && <PartNames parts={a.more.parts} />}
							{/* The columns a narrow page has no room for. */}
							{a.more && (
								<small className="hidden text-fine leading-small8 text-ink-3 @max-row-m:block">
									{[a.servers.join(', '), a.memBytes > 0 && `${mem(a.memBytes)} in use`]
										.filter(Boolean)
										.join(' · ')}
								</small>
							)}
						</span>
					</span>
					<span className="grid min-w-0 justify-items-start gap-1">
						<StateBadge tone={a.side.tone} wrap>
							{a.side.word}
						</StateBadge>
						{a.more && <Notes more={a.more} />}
					</span>
					<span className="truncate @max-row-m:hidden" title={a.servers.join(', ') || undefined}>
						{a.servers.join(', ') || '—'}
					</span>
					<span className="flex items-center gap-2 tabular-nums">
						<RateLine a={a} className="h-6.75 w-rate @max-perf-s:hidden" />
						{a.rpm == null ? (
							<span className="text-ink-3">—</span>
						) : (
							Math.round(a.rpm).toLocaleString('en-US')
						)}
					</span>
					{full && (
						<span className="min-w-0 @max-row-m:hidden">
							<Memory a={a} />
						</span>
					)}
					<span className="@max-perf-s:hidden">
						{a.last ? agoTiny(a.last.createdAt) : saturated ? '—' : 'Never'}
					</span>
					<span className="text-ink-3">
						<Glyph name="right" size="sm" />
					</span>
				</Go>
			))}
		</div>
	)
}

/** An app's requests over the last hour as a small line (redesign/v10 performance.js spark8); nothing without two readings. */
function RateLine({ a, className }: { a: AppRow; className?: string }) {
	const known = (a.line ?? []).filter((v): v is number => v != null)
	if (!a.line || known.length < 2) return null
	return (
		<svg
			viewBox="0 0 1000 180"
			preserveAspectRatio="none"
			role="img"
			aria-label={`${a.side.p.name}: requests a minute over the last hour`}
			className={cn('shrink-0 overflow-visible text-brand', className)}
		>
			<path
				d={trendPath(a.line, 0, Math.max(1, ...known))}
				className="fill-none stroke-current"
				strokeWidth={1.6}
				vectorEffect="non-scaling-stroke"
				strokeLinejoin="round"
				strokeLinecap="round"
			/>
		</svg>
	)
}

/** An app's parts under its name; one in trouble is red. */
function PartNames({ parts }: { parts: AppMore['parts'] }) {
	if (parts.length === 0) return null
	return (
		<small className="text-fine leading-small8 wrap-anywhere text-ink-3">
			{parts.map((p, i) => (
				<Fragment key={p.id}>
					{i > 0 && ' · '}
					<span className={p.bad ? 'text-err-ink' : undefined}>{p.label}</span>
				</Fragment>
			))}
		</small>
	)
}

/** What stands beside an app's state: its backups' trouble, and that it keeps an exception. */
function Notes({ more }: { more: AppMore }) {
	if (!more.note && !more.exception) return null
	return (
		<span className="flex flex-wrap items-center gap-1.5 text-fine">
			{more.note && <span className="text-warn-ink">{more.note}</span>}
			{more.exception && (
				<Tag className="bg-warn-soft text-warn-ink">
					<FlagIcon className="size-3.5" role="img" aria-label="Exception" />
					<span className="sr-only">{more.exception}</span>
				</Tag>
			)}
		</span>
	)
}

/** What an app's parts use now, of their limits together. */
function Memory({ a }: { a: AppRow }) {
	if (a.memBytes <= 0) return <span className="text-ink-3">No live data</span>
	const limit = a.more?.limitBytes ?? 0
	return (
		<span className="grid min-w-0 gap-1">
			<span className="tabular-nums">
				{mem(a.memBytes)}
				{limit > 0 && <span className="text-ink-3"> of {mem(limit)}</span>}
			</span>
			<Meter
				pct={limit > 0 ? (a.memBytes / limit) * 100 : 0}
				label={`${a.side.p.name}'s memory`}
				className="h-1.25"
			/>
		</span>
	)
}
