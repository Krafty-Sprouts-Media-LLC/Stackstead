// The Overview's panels (redesign/v10 overview.js numbers81, views.js queue8, inventory8,
// activity8 and servers8, opened with ?now=1): the workspace's totals, what needs attention, the
// apps, what happened lately and the servers. Every figure is read from the control server; a
// piece the API does not give yet is left out, never filled with a sample (HANDOFF.md rule 2).
// What today's Home said and could do is all here (rule 3): what needs you with its fix and its
// "Ask why", each server's room and meters, the running deploys, the backups, the Stackstead way,
// the update and the certificates.
import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useId, useState } from 'react'
import type { WorkspaceDeployment } from '@/api/apps'
import type { ActivityItem, Server } from '@/api/types'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel, SymbolTile } from '@/components/panel'
import { agoTiny } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, isUpdatingWords } from '@/lib/version'
import { aboutApp } from '@/routes/activity/ActivityPage'
import { AppTile } from '@/routes/apps/app-header'
import { type AppRow, AppsBody, type AppsLayout, LayoutSwitch } from '@/routes/apps/app-list'
import { STEP_LABEL, stepsQuery } from '@/routes/deployments/model'
import type { AttentionItem } from '@/routes/home/attention'
import { type ServerCard, ServerCards } from '@/routes/servers/fleet'

/** A row's soft dividing line, and the panel's own sides (redesign/v10 --space8: 22px, 16px when narrow). */
const SIDES = 'px-5.5 @max-dash-m/page:px-4'

// ===================================================================== Workspace totals

/** One of the four totals: its tile, its name, its figure and its line, linking to its page. */
export interface Total {
	href: string
	icon: GlyphName
	tone: 'brand' | 'blue' | 'amber' | 'ok'
	name: string
	value: ReactNode
	note: ReactNode
	/** The line in amber: something failed. */
	warn?: boolean
}

/** The totals strip (redesign/v10 numbers81). */
export function TotalsPanel({ totals }: { totals: Total[] }) {
	return (
		<section
			aria-label="Workspace totals"
			data-match="totals"
			className="grid min-w-0 grid-cols-4 rounded-card border border-line bg-surface py-4 shadow-panel max-page:rounded-13 @max-dash-s/page:grid-cols-2 @max-dash-s/page:gap-x-0 @max-dash-s/page:gap-y-3.75"
		>
			{totals.map((t) => (
				<Go
					key={t.name}
					href={t.href}
					data-match="total"
					className={cn(
						'group flex min-w-0 items-center gap-3.25 px-5.5 py-0.5 not-first:border-l not-first:border-line @max-dash-m/page:gap-2.25 @max-dash-m/page:px-3.25',
					)}
				>
					<SymbolTile name={t.icon} tone={t.tone} />
					<div className="grid min-w-0 grid-cols-total items-baseline gap-x-2.25">
						<span className="col-span-full text-note font-medium text-ink-2">{t.name}</span>
						<strong className="truncate text-total font-panel tracking-total group-hover:text-brand">
							{t.value}
						</strong>
						<small
							className={cn(
								'text-fine @max-dash-m/page:col-span-full',
								t.warn ? 'text-warn-ink' : 'text-ink-3',
							)}
						>
							{t.note}
						</small>
					</div>
					<Glyph name="right" size="sm" className="ml-auto shrink-0 text-ink-3 @max-dash-m/page:hidden" />
				</Go>
			))}
		</section>
	)
}

// ===================================================================== Needs attention

const ICON: Record<string, GlyphName> = {
	box: 'box',
	server: 'server',
	globe: 'globe',
	clock: 'clock',
	'shield-check': 'shield',
	pause: 'pause',
	'bell-off': 'bell',
	'hard-drive': 'server',
	rocket: 'rocket',
	layers: 'layers',
}
const SYMBOL_TONE: Record<AttentionItem['tone'], 'err' | 'warn' | 'brand' | 'ok'> = {
	err: 'err',
	warn: 'warn',
	idle: 'brand',
	run: 'brand',
	ok: 'ok',
}
/** How many problems show before "Show all": enough to read, never one hidden without a way to it. */
export const NEEDS_SHOWN = 3

/** What needs attention (redesign/v10 queue8): the first few, each a row to its page. */
export function NeedsPanel({
	ws,
	items,
	unread,
	looking,
}: {
	ws: string
	items: AttentionItem[]
	/** The sources that did not answer, named. */
	unread: string[]
	looking: boolean
}) {
	const [all, setAll] = useState(false)
	const shown = all ? items : items.slice(0, NEEDS_SHOWN)
	const more = items.length - shown.length
	return (
		<Panel
			title="Needs attention"
			count={looking ? undefined : items.length}
			countTone={items.length ? 'err' : undefined}
			match="queue"
			className="flex flex-col"
			action={<Jump href={`/${ws}/alerts`} />}
		>
			{unread.length > 0 && (
				<p data-match="unread" className={cn(SIDES, 'text-note text-warn-ink')}>
					What needs you could not all be read: {unread.join(', ')} did not answer, so something may be
					missing.
				</p>
			)}
			{items.length === 0 ? (
				<p
					data-match="queue-empty"
					className="m-auto flex items-center gap-2 px-3.75 py-6.25 text-center text-ink-3"
				>
					{looking ? (
						'Looking at everything…'
					) : unread.length ? (
						'Nothing else is known to need you.'
					) : (
						<>
							<Glyph name="okc" className="text-ok-ink" />
							Everything is running. Nothing needs you.
						</>
					)}
				</p>
			) : (
				<div data-match="issues" className="mx-5.5 flex flex-1 flex-col @max-dash-m/page:mx-4">
					{shown.map((i) => (
						<Need key={i.key} ws={ws} item={i} />
					))}
				</div>
			)}
			{(more > 0 || all) && items.length > NEEDS_SHOWN && (
				<button
					type="button"
					aria-expanded={all}
					onClick={() => setAll(!all)}
					className={cn(SIDES, 'py-2 text-left text-note font-jump text-brand hover:underline')}
				>
					{all ? 'Show fewer' : `Show all ${items.length}`}
				</button>
			)}
			<Go
				href={`/${ws}/alerts`}
				data-match="advice"
				className="mx-5.5 mt-3.25 mb-5 flex min-h-10.5 items-center gap-2.25 rounded-9 bg-brand-soft px-3 text-note font-badge-s text-brand hover:shadow-edge @max-dash-m/page:mx-4"
			>
				<Glyph name="clock" />
				View alert history
				<Glyph name="right" size="sm" className="ml-auto" />
			</Go>
		</Panel>
	)
}

/** One thing that needs you, as one row to its page, where its fix and Ask why are (redesign/v10-refresh views.js alert8). */
function Need({ ws, item: i }: { ws: string; item: AttentionItem }) {
	const id = useId()
	return (
		<article
			aria-labelledby={id}
			data-match="issue"
			data-tone={i.tone}
			className="not-first:border-t not-first:border-line"
		>
			<Go
				// An alert opens itself, where its fix is; anything else, its page.
				href={i.alert ? `/${ws}/alerts?alert=${i.alert.id}` : (i.to ?? `/${ws}${i.href}`)}
				title={i.body}
				className="group flex min-h-17.5 items-center gap-3.25 py-3.5 @max-row-xs:gap-2.25"
			>
				<SymbolTile
					name={ICON[i.icon] ?? 'warn'}
					tone={SYMBOL_TONE[i.tone]}
					className="size-7.75 rounded-9"
				/>
				<span className="grid min-w-0 flex-1">
					<h3
						id={id}
						className="truncate text-ui leading-issue font-name group-hover:text-brand @max-row-xs:text-note"
					>
						{i.title}
					</h3>
					<small className="mt-0.75 flex min-w-0 gap-1 text-note leading-small8 text-ink-3 @max-row-xs:text-tag">
						<span className="truncate">{i.body}</span>
						{i.alert && <span className="shrink-0">· {agoTiny(i.alert.openedAt)}</span>}
					</small>
				</span>
				<span className="sr-only">{i.action}</span>
				<Glyph name="right" size="sm" className="shrink-0 text-ink-3 group-hover:text-brand" />
			</Go>
		</article>
	)
}

// ===================================================================== Apps

/** The apps (redesign/v10 inventory8): a list, cards or a map by server; six at most, then a link to every one. */
export function AppsPanel({
	ws,
	apps,
	servers,
	room,
	failed,
	loading,
	way,
	canAddApp,
}: {
	ws: string
	apps: AppRow[]
	/** The apps are still being read: nothing is said about them yet. */
	loading?: boolean
	/** The servers that run apps, for the map. */
	servers: Server[]
	/** Each server's room for new apps, by id. */
	room: Map<string, number>
	/** The apps could not be read. */
	failed?: string
	/** The Stackstead way's line (Home's fact since v6). */
	way: ReactNode
	canAddApp: boolean
}) {
	const [layout, setLayout] = useState<AppsLayout>('list')
	const most = layout === 'map' ? undefined : 6
	const more = most != null && apps.length > most
	return (
		<Panel
			title="Apps"
			count={loading || failed ? undefined : apps.length}
			match="inventory"
			className="self-start overflow-hidden"
			action={
				<div className="flex min-w-0 items-center gap-3.75 @max-perf-s:gap-2">
					<LayoutSwitch value={layout} onChange={setLayout} />
					<Jump href={`/${ws}/apps`} />
				</div>
			}
		>
			{failed ? (
				<p className={cn(SIDES, 'pb-5 text-ink-2')}>The apps could not be read. {failed}</p>
			) : loading ? (
				<p className="px-3.75 py-6.25 text-center text-ink-3">Looking at the apps…</p>
			) : apps.length === 0 ? (
				<p className="px-3.75 py-6.25 text-center text-ink-3">
					No apps yet.{' '}
					{canAddApp && (
						<Go href={`/${ws}/new/app`} className="text-brand hover:underline">
							Add an app
						</Go>
					)}
				</p>
			) : (
				<AppsBody
					ws={ws}
					apps={apps}
					layout={layout}
					most={most}
					servers={servers}
					room={room}
					canAddApp={canAddApp}
				/>
			)}
			{(more || way) && (
				<footer
					className={cn(
						SIDES,
						'flex flex-wrap items-center justify-between gap-2 border-t border-line py-3 text-note text-ink-3',
					)}
				>
					<span data-match="way">{way}</span>
					{more && <Jump href={`/${ws}/apps`}>{`All ${apps.length} apps`}</Jump>}
				</footer>
			)}
		</Panel>
	)
}

// ===================================================================== Recent activity

/** A line of activity's symbol, from what it says (redesign/v10 activity8). */
function symbolOf(e: ActivityItem): [GlyphName, 'ok' | 'warn' | 'err' | 'brand' | 'blue'] {
	const s = `${e.action} ${e.summary}`.toLowerCase()
	if (/fail|stopped|refused/.test(s)) return ['badc', 'err']
	if (/backup|backed|restor/.test(s)) return ['database', 'ok']
	if (/restart|alert/.test(s)) return ['refresh', 'warn']
	if (/server/.test(s)) return ['server', 'blue']
	if (/deploy/.test(s)) return ['rocket', 'brand']
	return ['check', 'ok']
}

/** A deployment under way, with its step (Home's Now since v6). */
function Running({ ws, d }: { ws: string; d: WorkspaceDeployment }) {
	const steps = useQuery(stepsQuery(ws, d.id, true)).data ?? []
	const at = steps.findIndex((s) => s.state === 'running')
	const step = at >= 0 ? steps[at] : undefined
	const since = Date.parse(d.startedAt ?? d.createdAt)
	const [now, setNow] = useState(() => Date.now())
	useEffect(() => {
		const t = setInterval(() => setNow(Date.now()), 1000)
		return () => clearInterval(t)
	}, [])
	const secs = Math.max(0, Math.round((now - since) / 1000))
	return (
		<li data-match="running" className="relative">
			<Go href={`/${ws}/deployments/${d.id}`} className="group flex items-start gap-2.75 pt-2.5 pb-3.5">
				<SymbolTile name="rocket" round tone="brand" />
				<span className="grid min-w-0 flex-1">
					<b className="text-more leading-issue font-name group-hover:text-brand">
						{d.projectName} {isUpdatingWords(d.label) ?? `is deploying ${deployVersion(d)}`}
					</b>
					{steps.length > 0 && (
						<span className="mt-2 flex gap-1" aria-hidden="true">
							{steps.map((s, i) => (
								<i
									key={s.key}
									className={cn(
										'h-1 flex-1 rounded-full',
										i < at || s.state === 'succeeded'
											? 'bg-brand'
											: i === at
												? 'pulse-dot bg-brand'
												: 'bg-fill-2',
									)}
								/>
							))}
						</span>
					)}
					{step && (
						<small className="mt-1.5 text-fine leading-small8 text-ink-3">
							{STEP_LABEL[step.key.split(':')[0]] ?? step.key}, step {at + 1} of {steps.length}
						</small>
					)}
				</span>
				<time className="text-tag whitespace-nowrap text-ink-3 tabular-nums">
					{secs >= 60 ? `${Math.floor(secs / 60)} min ${secs % 60} s` : `${secs} s`}
				</time>
			</Go>
		</li>
	)
}

/** How many lines Recent activity shows. */
const LATEST = 6

/**
 * The newest lines, with a problem that was told more than once (it grew, came back, or was said again
 * as a reminder) told once, as it was last (#2514). Its end stays a line of its own.
 */
function newestOfEach(items: ActivityItem[]): ActivityItem[] {
	const told = new Set<string>()
	return items
		.filter((e) => {
			if (e.action !== 'alert.opened' && e.action !== 'alert.reminded') return true
			const problem = `${e.detail?.kind} ${e.targetId}`
			if (told.has(problem)) return false
			told.add(problem)
			return true
		})
		.slice(0, LATEST)
}

/** What happened lately (redesign/v10 activity8), with any deploy under way first. */
export function ActivityPanel({
	ws,
	running,
	items,
	failed,
}: {
	ws: string
	running: WorkspaceDeployment[]
	items: ActivityItem[] | undefined
	failed?: boolean
}) {
	return (
		<Panel title="Recent activity" match="timeline" action={<Jump href={`/${ws}/activity`} />}>
			<ol className="timeline m-0 list-none px-5.5 pb-3.5 @max-dash-m/page:px-4 @max-row-xs:pb-2">
				{running.map((d) => (
					<Running key={d.id} ws={ws} d={d} />
				))}
				{newestOfEach(items ?? []).map((e) => {
					const [icon, tone] = symbolOf(e)
					const about = aboutApp(e)
					return (
						<li key={e.id} data-match="moment" className="relative">
							<Go href={`/${ws}/activity`} className="group flex items-start gap-2.75 pt-2.5 pb-3.5">
								<SymbolTile name={icon} tone={tone} round />
								<span className="grid min-w-0 flex-1">
									<b className="text-more leading-issue font-name group-hover:text-brand">{e.summary}</b>
									<small className="mt-0.75 flex min-w-0 items-center gap-1.5 text-fine leading-small8 wrap-anywhere text-ink-3">
										{about && e.app && <AppTile name={e.app.name} tiny />}
										<span className="min-w-0">{[about, e.actorLabel].filter(Boolean).join(' · ')}</span>
									</small>
								</span>
								<time dateTime={e.at} className="text-tag whitespace-nowrap text-ink-3">
									{agoTiny(e.at)}
								</time>
							</Go>
						</li>
					)
				})}
				{failed && <li className="py-6.25 text-center text-ink-3">The activity could not be read.</li>}
				{!failed && items && items.length === 0 && running.length === 0 && (
					<li className="py-6.25 text-center text-ink-3">Nothing has happened yet.</li>
				)}
				{!failed && !items && <li className="py-6.25 text-center text-ink-3">Looking…</li>}
			</ol>
		</Panel>
	)
}

// ===================================================================== Servers

/** The servers (redesign/v10 servers8): each with its apps, its size, its room and its meters. */
export function ServersPanel({
	ws,
	cards,
	failed,
	loading,
	action,
}: {
	ws: string
	cards: ServerCard[]
	failed?: string
	/** The servers are still being read: no count, and it says so. */
	loading?: boolean
	action?: ReactNode
}) {
	return (
		<Panel
			title="Servers"
			count={loading || failed ? undefined : cards.length}
			match="fleet"
			action={
				<span className="flex items-center gap-3.75">
					{action}
					<Jump href={`/${ws}/servers`} />
				</span>
			}
		>
			{failed && <p className={cn(SIDES, 'pb-5 text-ink-2')}>The servers could not be read. {failed}</p>}
			{loading && <p className={cn(SIDES, 'pb-5 text-ink-3')}>Looking…</p>}
			<ServerCards cards={cards} />
		</Panel>
	)
}
