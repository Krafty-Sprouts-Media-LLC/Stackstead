// The Overview's panels (redesign/v10 overview.js numbers81, views.js queue8, inventory8,
// activity8 and servers8, opened with ?now=1): the workspace's totals, what needs attention, the
// apps, what happened lately and the servers. Every figure is read from the control server; a
// piece the API does not give yet is left out, never filled with a sample (HANDOFF.md rule 2).
// What today's Home said and could do is all here (rule 3): what needs you with its fix and its
// "Ask why", each server's room and meters, the running deploys, the backups, the Stackstead way,
// the update and the certificates.
import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useId, useState } from 'react'
import type { Alert } from '@/api/alerts'
import type { Project, WorkspaceDeployment } from '@/api/apps'
import type { Overview } from '@/api/overview'
import type { ActivityItem, Role, Server } from '@/api/types'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { Dot, type DotTone } from '@/components/dot'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { Jump, Panel, StateBadge, SymbolTile } from '@/components/panel'
import { Seg } from '@/components/seg'
import { buttonVariants } from '@/components/ui/button'
import { agoTiny, mem } from '@/lib/format'
import { cn } from '@/lib/utils'
import { deployVersion, isUpdatingWords } from '@/lib/version'
import { AlertFix, fixOf } from '@/routes/alerts/alert-fix'
import { AppTile } from '@/routes/apps/app-header'
import { STEP_LABEL, stepsQuery } from '@/routes/deployments/model'
import type { AttentionItem } from '@/routes/home/attention'
import type { SideApp } from '@/shell/side-lists'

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
			data-v7="totals"
			className="grid min-w-0 grid-cols-4 rounded-card border border-line bg-surface py-4 shadow-panel max-page:rounded-13 @max-dash-s/page:grid-cols-2 @max-dash-s/page:gap-x-0 @max-dash-s/page:gap-y-3.75"
		>
			{totals.map((t) => (
				<Go
					key={t.name}
					href={t.href}
					data-v7="total"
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
export const NEEDS_SHOWN = 5

/** What needs attention (redesign/v10 queue8), with each fix and "Ask why" in place. */
export function NeedsPanel({
	ws,
	role,
	items,
	unread,
	looking,
}: {
	ws: string
	role: Role
	items: AttentionItem[]
	/** The sources that did not answer, named. */
	unread: string[]
	looking: boolean
}) {
	const assistant = useOptionalAssistant()
	const [all, setAll] = useState(false)
	const shown = all ? items : items.slice(0, NEEDS_SHOWN)
	const more = items.length - shown.length
	return (
		<Panel
			title="Needs attention"
			count={looking ? undefined : items.length}
			countTone={items.length ? 'err' : undefined}
			v7="queue"
			className="flex flex-col"
			action={<Jump href={`/${ws}/alerts`} />}
		>
			{unread.length > 0 && (
				<p data-v7="unread" className={cn(SIDES, 'text-note text-warn-ink')}>
					What needs you could not all be read: {unread.join(', ')} did not answer, so something may be
					missing.
				</p>
			)}
			{items.length === 0 ? (
				<p
					data-v7="queue-empty"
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
				<div data-v7="issues" className="mx-5.5 flex flex-1 flex-col @max-dash-m/page:mx-4">
					{shown.map((i) => (
						<Need
							key={i.key}
							ws={ws}
							role={role}
							item={i}
							onAsk={assistant ? assistant.shortcut : undefined}
						/>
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
				data-v7="advice"
				className="mx-5.5 mt-3.25 mb-5 flex min-h-10.5 items-center gap-2.25 rounded-9 bg-brand-soft px-3 text-note font-badge-s text-brand hover:shadow-edge @max-dash-m/page:mx-4"
			>
				<Glyph name="clock" />
				View alert history
				<Glyph name="right" size="sm" className="ml-auto" />
			</Go>
		</Panel>
	)
}

/** One thing that needs you: what, why, and what to do about it. */
function Need({
	ws,
	role,
	item: i,
	onAsk,
}: {
	ws: string
	role: Role
	item: AttentionItem
	onAsk?: (subject: { label: string; context: NonNullable<AttentionItem['about']> }, question: string) => void
}) {
	const id = useId()
	const href = i.to ?? `/${ws}${i.href}`
	const fix = i.alert ? fixOf(i.alert, role) : null
	return (
		<article
			aria-labelledby={id}
			data-v7="issue"
			data-tone={i.tone}
			className="flex min-h-17.5 flex-wrap items-start gap-x-3.25 gap-y-2 py-3.5 not-first:border-t not-first:border-line @max-row-xs:gap-x-2.25"
		>
			<SymbolTile name={ICON[i.icon] ?? 'warn'} tone={SYMBOL_TONE[i.tone]} className="size-7.75 rounded-9" />
			<Go href={href} className="group grid min-w-0 flex-1 basis-40">
				<h3 id={id} className="text-ui leading-issue font-name group-hover:text-brand @max-row-xs:text-note">
					{i.title}
				</h3>
				<small className="mt-0.75 block text-note leading-small8 text-ink-3 @max-row-xs:text-tag">
					{i.body}
					{i.alert && <> · {agoTiny(i.alert.openedAt)}</>}
				</small>
			</Go>
			<span className="flex flex-wrap items-center gap-1.5">
				{fix ? (
					<AlertFix ws={ws} alert={i.alert as Alert} fix={fix} />
				) : (
					<Go
						href={href}
						className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')}
					>
						{i.action}
					</Go>
				)}
				{i.about && onAsk && (
					<button
						type="button"
						className={cn(buttonVariants({ variant: 'ghost', size: 'sm' }), 'text-brand')}
						onClick={() => i.about && onAsk({ label: i.title, context: i.about }, `Why: ${i.title}?`)}
					>
						<Glyph name="sparkle" size="sm" />
						Ask why
					</button>
				)}
			</span>
		</article>
	)
}

// ===================================================================== Apps

/** How the Apps panel lays its apps out (redesign/v10 W.layout). */
export type AppsLayout = 'list' | 'cards' | 'map'
type Sort = 'default' | 'name' | 'server' | 'rate' | 'deploy'

/** One app as the panel shows it. */
export interface AppRow {
	side: SideApp
	href: string
	servers: string[]
	/** Requests in the newest complete minute; undefined when none were reported. */
	rpm?: number
	/** Its newest deployment, if the list read holds one. */
	last?: WorkspaceDeployment
	/** Its parts, and the memory they use now. */
	parts: number
	memBytes: number
}

/** The tone of a state's badge: Deploying is brand, a part that needs you red or amber. */
const badgeTone = (t: DotTone) => (t === 'run' ? 'run' : t)

/** The apps (redesign/v10 inventory8): a list, cards or a map by server; six at most, then a link to every one. */
export function AppsPanel({
	ws,
	apps,
	servers,
	room,
	failed,
	loading,
	saturated,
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
	/** The deployments read are only the newest: an app without one there may still have deployed. */
	saturated: boolean
	/** The Stackstead way's line (Home's fact since v6). */
	way: ReactNode
	canAddApp: boolean
}) {
	const [layout, setLayout] = useState<AppsLayout>('list')
	const [sort, setSort] = useState<Sort>('default')
	const time = (a: AppRow) => (a.last ? Date.parse(a.last.createdAt) : 0)
	const order: Record<Sort, (a: AppRow, b: AppRow) => number> = {
		default: () => 0,
		name: (a, b) => a.side.p.name.localeCompare(b.side.p.name),
		server: (a, b) => (a.servers[0] ?? '').localeCompare(b.servers[0] ?? ''),
		rate: (a, b) => (b.rpm ?? 0) - (a.rpm ?? 0),
		deploy: (a, b) => time(b) - time(a),
	}
	const sorted = [...apps].sort(order[sort])
	const n = layout === 'map' ? sorted.length : 6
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
	return (
		<Panel
			title="Apps"
			count={loading || failed ? undefined : apps.length}
			v7="inventory"
			className="self-start overflow-hidden"
			action={
				<div className="flex min-w-0 items-center gap-3.75 @max-perf-s:gap-2">
					<Seg
						label="Show the apps as"
						value={layout}
						onChange={setLayout}
						small
						options={[
							['list', <AppsIcon key="list" name="list" label="List" />],
							['cards', <AppsIcon key="cards" name="dashboard" label="Cards" />],
							['map', <AppsIcon key="map" name="map" label="Server map" />],
						]}
					/>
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
			) : layout === 'list' ? (
				<div>
					<div
						data-v7="row-labels"
						className={cn(ROW, 'min-h-9.25 bg-bg text-tag font-medium text-ink-3 @max-row-xs:text-row-xs')}
					>
						<span>{col('App', 'name')}</span>
						<span>Status</span>
						<span className="@max-row-m:hidden">{col('Server', 'server')}</span>
						<span>{col('Req/min', 'rate')}</span>
						<span className="@max-perf-s:hidden">{col('Last deploy', 'deploy')}</span>
						<span />
					</div>
					{sorted.slice(0, n).map((a) => (
						<Go
							key={a.side.p.id}
							href={a.href}
							data-v7="row"
							className={cn(ROW, 'group min-h-15 py-2.25 text-note text-ink-2 @max-row-xs:text-tag')}
						>
							<span className="flex min-w-0 items-center gap-2.5 @max-perf-s:gap-1.75">
								<AppTile name={a.side.p.name} mark />
								<b
									className="truncate text-ui leading-issue font-name text-ink group-hover:text-brand"
									title={a.side.p.name}
								>
									{a.side.p.name}
								</b>
							</span>
							<span className="min-w-0">
								<StateBadge tone={badgeTone(a.side.tone)} wrap>
									{a.side.word}
								</StateBadge>
							</span>
							<span className="truncate @max-row-m:hidden" title={a.servers.join(', ') || undefined}>
								{a.servers.join(', ') || '—'}
							</span>
							<span className="tabular-nums">
								{a.rpm == null ? (
									<span className="text-ink-3">—</span>
								) : (
									Math.round(a.rpm).toLocaleString('en-US')
								)}
							</span>
							<span className="@max-perf-s:hidden">
								{a.last ? agoTiny(a.last.createdAt) : saturated ? '—' : 'Never'}
							</span>
							<span className="text-ink-3">
								<Glyph name="right" size="sm" />
							</span>
						</Go>
					))}
				</div>
			) : layout === 'cards' ? (
				<div data-v7="cards" className="grid grid-cols-cards border-t border-line">
					{sorted.slice(0, n).map((a) => (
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
								<StateBadge tone={badgeTone(a.side.tone)}>{a.side.word}</StateBadge>
							</span>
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
			) : (
				<div
					data-v7="map"
					className="server-dots rounded-b-card border-t border-line px-5.5 py-4.5 @max-dash-m/page:px-4"
				>
					{servers.map((s) => {
						const here = sorted.filter((a) => a.side.p.environments.some((e) => e.serverId === s.id))
						return (
							<section
								key={s.id}
								aria-label={s.name}
								className="grid grid-cols-host items-center gap-8 py-2.5 @max-perf-s:grid-cols-1 @max-perf-s:gap-3.5"
							>
								<Go
									href={`/${ws}/servers/${s.name}`}
									className="flex min-w-0 items-center gap-2 hover:text-brand"
								>
									<ServerTile />
									<span className="grid min-w-0">
										<b className="truncate font-name" title={s.name}>
											{s.name}
										</b>
										<small className="text-fine text-ink-3">
											{room.has(s.id) ? `${mem(room.get(s.id) ?? 0)} room` : s.statusSentence}
										</small>
									</span>
								</Go>
								<div className="grid grid-cols-hosted gap-2.25">
									{here.length ? (
										here.map((a) => (
											<Go
												key={a.side.p.id}
												href={a.href}
												className="flex min-w-0 items-center gap-2 rounded-9 border border-line-strong bg-surface p-2 text-note hover:border-brand"
											>
												<AppTile name={a.side.p.name} row />
												<span className="grid min-w-0">
													<span className="flex items-center gap-1.5">
														<b className="truncate font-name" title={a.side.p.name}>
															{a.side.p.name}
														</b>
														<Dot tone={a.side.tone} className="size-1.75" />
														<span className="sr-only">{a.side.word}</span>
													</span>
													<small className="text-tag text-ink-3">
														{a.parts} {a.parts === 1 ? 'part' : 'parts'}
													</small>
												</span>
											</Go>
										))
									) : canAddApp ? (
										<Go
											href={`/${ws}/new/app`}
											className="flex items-center gap-1.5 rounded-9 border border-dashed border-line-strong bg-surface p-2 text-note text-brand hover:border-brand"
										>
											<Glyph name="plus" size="sm" />
											Add an app
										</Go>
									) : (
										<span className="p-2 text-note text-ink-3">Nothing runs here yet.</span>
									)}
								</div>
							</section>
						)
					})}
				</div>
			)}
			{(sorted.length > n || way) && (
				<footer
					className={cn(
						SIDES,
						'flex flex-wrap items-center justify-between gap-2 border-t border-line py-3 text-note text-ink-3',
					)}
				>
					<span data-v7="way">{way}</span>
					{sorted.length > n && <Jump href={`/${ws}/apps`}>{`All ${sorted.length} apps`}</Jump>}
				</footer>
			)}
		</Panel>
	)
}

/** The row's columns (redesign/v10 .row8), narrowing as the panel does. */
const ROW =
	'grid items-center gap-2.5 border-t border-line px-5.5 grid-cols-apps @max-dash-m/page:px-4 @max-row-m:grid-cols-apps-m @max-row-m:gap-1.5 @max-perf-s:grid-cols-apps-s @max-row-xs:grid-cols-apps-xs'

function AppsIcon({ name, label }: { name: GlyphName; label: string }) {
	return (
		<>
			<Glyph name={name} size="sm" />
			<span className="sr-only">{label}</span>
		</>
	)
}

/** A server's mark (redesign/v10 serverMark82): its icon on the brand's soft tile. */
export function ServerTile() {
	return (
		<span
			aria-hidden
			className="grid size-5.5 shrink-0 place-items-center rounded-6 bg-brand-soft text-brand"
		>
			<Glyph name="server" className="size-3.5" />
		</span>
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
		<li data-v7="running" className="relative">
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
		<Panel title="Recent activity" v7="timeline" action={<Jump href={`/${ws}/activity`} />}>
			<ol className="timeline m-0 list-none px-5.5 pb-3.5 @max-dash-m/page:px-4 @max-row-xs:pb-2">
				{running.map((d) => (
					<Running key={d.id} ws={ws} d={d} />
				))}
				{(items ?? []).slice(0, 6).map((e) => {
					const [icon, tone] = symbolOf(e)
					return (
						<li key={e.id} data-v7="moment" className="relative">
							<Go href={`/${ws}/activity`} className="group flex items-start gap-2.75 pt-2.5 pb-3.5">
								<SymbolTile name={icon} tone={tone} round />
								<span className="grid min-w-0 flex-1">
									<b className="text-more leading-issue font-name group-hover:text-brand">{e.summary}</b>
									<small className="mt-0.75 text-fine leading-small8 wrap-anywhere text-ink-3">
										{e.actorLabel}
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

/** One server's card in the Servers panel. */
export interface ServerCard {
	key: string
	name: string
	href?: string
	tone: DotTone
	/** "Control server · 4 GB", "8 apps · 16 GB · 4.2 GB room". */
	line: string
	/** Its meters, when it reports; else what it says instead. */
	load?: { cpu: number; mem: number; disk: number }
	instead?: ReactNode
	/** One more line: Stackstead's version and update, or an empty server's first app. */
	extra?: ReactNode
	control?: boolean
}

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
			v7="fleet"
			action={
				<span className="flex items-center gap-3.75">
					{action}
					<Jump href={`/${ws}/servers`} />
				</span>
			}
		>
			{failed && <p className={cn(SIDES, 'pb-5 text-ink-2')}>The servers could not be read. {failed}</p>}
			{loading && <p className={cn(SIDES, 'pb-5 text-ink-3')}>Looking…</p>}
			<div className="grid grid-cols-fleet border-t border-line">
				{cards.map((c) => (
					<article
						key={c.key}
						data-v7="server"
						className="min-w-0 px-5.5 py-4.75 shadow-cell-r @max-dash-m/page:px-4"
					>
						{c.href ? (
							<Go href={c.href} className="group flex items-center gap-2.25 font-name hover:text-brand">
								<CardName c={c} />
								<Glyph name="right" size="sm" className="ml-auto text-ink-3" />
							</Go>
						) : (
							<span className="flex items-center gap-2.25 font-name">
								<CardName c={c} />
							</span>
						)}
						<small className="mt-0.75 block text-note text-ink-3">{c.line}</small>
						{c.load ? (
							(
								[
									['CPU', c.load.cpu],
									['Memory', c.load.mem],
									['Disk', c.load.disk],
								] as const
							).map(([label, v]) => (
								<span
									key={label}
									data-v7="load"
									className="mt-3.25 grid grid-cols-load items-center gap-2 text-fine text-ink-2 tabular-nums"
								>
									{label}
									{/* biome-ignore lint/a11y/useSemanticElements: a native <meter> cannot take v10's look in every browser; the role says the same. */}
									<span
										role="meter"
										aria-label={`${c.name} ${label}`}
										aria-valuenow={Math.round(v)}
										aria-valuemin={0}
										aria-valuemax={100}
										className="h-1.5 rounded-6 bg-fill-2"
									>
										<i
											className={cn(
												'block h-full rounded-6',
												v >= 90 ? 'bg-err' : v >= 80 ? 'bg-warn' : 'bg-brand',
											)}
											style={{ width: `${Math.min(100, Math.max(0, v))}%` }}
										/>
									</span>
									{Math.round(v)}%
								</span>
							))
						) : (
							<p className="mt-3.25 text-note text-ink-3">{c.instead}</p>
						)}
						{c.extra && <p className="mt-3.5 text-note text-ink-2">{c.extra}</p>}
					</article>
				))}
			</div>
		</Panel>
	)
}

function CardName({ c }: { c: ServerCard }) {
	return (
		<>
			<ServerTile />
			<span className="truncate" title={c.name}>
				{c.name}
			</span>
			<Dot tone={c.tone} className="size-1.75" />
			<span className="sr-only">{c.tone === 'ok' ? 'Online' : c.tone === 'err' ? 'Not reporting' : ''}</span>
		</>
	)
}

/** The apps of a project, by the servers its copies run on. */
export function serversOf(p: Project): string[] {
	return [...new Set(p.environments.map((e) => e.serverName).filter(Boolean))]
}

/** An app's parts and the memory they use now, from the overview. */
export function appUse(ov: Overview | undefined): Map<string, { parts: number; mem: number }> {
	const out = new Map<string, { parts: number; mem: number }>()
	for (const sv of ov?.servers ?? [])
		for (const a of sv.apps) {
			const t = out.get(a.projectId) ?? { parts: 0, mem: 0 }
			t.parts += a.parts.length
			t.mem += a.parts.reduce((x, p) => x + p.memBytes, 0)
			out.set(a.projectId, t)
		}
	return out
}
