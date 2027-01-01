// Alerts that ended (#2530; the drawing redesign/app-alerts): one row each, and the story of one in a
// side panel: why it happened, when it began, who was told, how it ended, the times before, and the log
// from then. Shared by an app's Alerts and the workspace's.
import { useQuery } from '@tanstack/react-query'
import { type Alert, alertQuery, RULES } from '@/api/alerts'
import { copyQuery, projectsQuery } from '@/api/apps'
import { AskButton } from '@/assistant/Dock'
import { FormError } from '@/auth/layout'
import { Glyph, type GlyphName } from '@/components/glyph'
import { Go } from '@/components/link'
import { StateBadge, SymbolTile } from '@/components/panel'
import { partHref } from '@/components/part-pick'
import { SidePanel } from '@/components/side-panel'
import { buttonVariants } from '@/components/ui/button'
import { clock, dayHead, dayKey, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A kind's icon and its short name; one not here is named by its rule. */
const KIND: Record<string, [GlyphName, string?]> = {
	'site-down': ['globe'],
	errors: ['alert', 'Many requests failed'],
	slow: ['clock', 'Answered slowly'],
	'visitors-stopped': ['visitors', 'Visitors stopped'],
	crashing: ['refresh'],
	stopped: ['stop'],
	'server-silent': ['server', 'Server not reporting'],
	'docker-down': ['server'],
	'disk-filling': ['database', 'Disk filling'],
	'disk-full': ['database'],
	'disk-outside': ['database'],
	'server-oom': ['server', 'Server out of memory'],
	'server-memory-short': ['server', 'Server short of memory'],
	'oom-kill': ['cpu', 'Out of memory'],
	'memory-growing': ['cpu', 'Memory keeps growing'],
	'deploy-failed': ['rocket'],
	'deploy-waiting': ['rocket', 'Deploy waiting'],
	'run-failed': ['clock'],
	'run-missed': ['clock'],
	'checkin-missed': ['clock'],
	'cert-expiring': ['lock'],
	unreachable: ['globe', 'Server not reached'],
	'sites-down': ['globe'],
	limit: ['chart'],
	'wrong-port': ['route'],
	'part-errors': ['logs', 'Writing errors'],
	'mail-stopped': ['mail'],
	'ai-request': ['sparkle'],
}

/** A kind of alert in a few words: "Out of memory". */
export const kindName = (kind: string) =>
	KIND[kind]?.[1] ??
	(/^(backup|restore|wal|storage)/.test(kind) && !RULES[kind] ? 'Backups' : RULES[kind]?.split('. ')[0]) ??
	'Alert'

/** A kind's icon. */
export const kindIcon = (kind: string): GlyphName =>
	KIND[kind]?.[0] ?? (/^(backup|restore|wal|storage|database)/.test(kind) ? 'database' : 'alert')

/** Whether an alert is drawn in red: visitors were affected. */
export const isBad = (a: Alert) => a.severity === 'outage'

/** How long, short: "12 min", "2 h 10 min", "3 days". */
export function lastedShort(from: string, to?: string | null): string {
	const min = Math.max(0, Math.round(((to ? Date.parse(to) : Date.now()) - Date.parse(from)) / 60_000))
	if (min < 1) return 'under 1 min'
	if (min < 60) return `${min} min`
	if (min < 48 * 60) return `${Math.floor(min / 60)} h${min % 60 ? ` ${min % 60} min` : ''}`
	return `${Math.round(min / 1440)} days`
}

const ordinal = (n: number) => {
	const teen = n % 100 > 10 && n % 100 < 14
	return `${n}${teen ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th')}`
}

/** "3rd time in 30 days", from the second on. */
export function Again({ times, className }: { times?: number; className?: string }) {
	if (!times || times < 2) return null
	return (
		<span className={cn('inline-flex items-center gap-1.25 text-note font-medium text-ink-2', className)}>
			<Glyph name="refresh" size="sm" />
			{ordinal(times)} time in 30 days
		</span>
	)
}

/** From when to when: "yesterday 20:05 to 20:19". */
function span(a: Alert): string {
	const end = a.resolvedAt ?? a.openedAt
	return `${when(a.openedAt)} to ${dayKey(a.openedAt) === dayKey(end) ? clock(end) : when(end)}`
}

/** One that ended; `app` is named first where the list holds several apps. */
export function EndedRow({ a, app, onOpen }: { a: Alert; app?: string; onOpen: (id: string) => void }) {
	const long = lastedShort(a.openedAt, a.resolvedAt)
	return (
		<button
			type="button"
			data-match="ended-row"
			aria-label={`${app ? `${app}: ` : ''}${a.title}, ${span(a)}, lasted ${long}`}
			onClick={() => onOpen(a.id)}
			className="flex w-full min-w-0 items-center gap-3 border-t border-line px-5.5 py-3 text-left hover:bg-fill @max-dash-m/page:px-4"
		>
			<SymbolTile name={kindIcon(a.kind)} tone={isBad(a) ? 'err' : 'warn'} small />
			<span className="grid min-w-0 flex-1 justify-items-start gap-0.5">
				<b className="text-ui font-name wrap-anywhere">
					{app && `${app}: `}
					{a.title}
				</b>
				<small className="text-note text-ink-3">{span(a)}</small>
				<Again times={a.times} className="mt-0.5" />
			</span>
			<span className="shrink-0 text-note text-ink-2 tabular-nums">{long}</span>
			<Glyph name="right" size="sm" className="shrink-0 text-ink-3" />
		</button>
	)
}

const STEP = { began: 'It began', told: 'You were told', ended: 'It ended' } as const
/** Output is kept this long on the server that wrote it. */
const LOGS_KEPT = 14 * 86_400_000
const HEAD = 'mt-6 mb-1.5 text-ui font-name'

/** The story of one alert; `known` are the alerts already read, for the times before. */
export function AlertStory({
	id,
	known,
	onOpen,
	onClose,
}: {
	id: string
	known: Alert[]
	onOpen: (id: string) => void
	onClose: () => void
}) {
	const w = useCurrentWorkspace()
	const q = useQuery(alertQuery(w.id, id))
	const projects = useQuery(projectsQuery(w.id))
	const a = q.data?.alert ?? known.find((x) => x.id === id)
	const app = projects.data?.find((p) => p.id === a?.projectId)
	const env = app?.environments.find((e) => e.id === a?.environmentId)
	const part = env?.services.find((s) => s.id === a?.serviceId)
	const before = a
		? known.filter(
				(x) =>
					x.id !== a.id &&
					x.kind === a.kind &&
					x.subjectId === a.subjectId &&
					Date.parse(x.openedAt) < Date.parse(a.openedAt),
			)
		: []
	const keep = app && env && copyQuery(app, env)
	const log =
		a && app && part && atLeast(w.role, 'developer') && Date.now() - Date.parse(a.openedAt) < LOGS_KEPT
			? partHref(
					`/${w.id}/apps/${app.slug ?? app.id}/logs?${keep ? `${keep}&` : ''}at=${encodeURIComponent(a.openedAt)}`,
					part.name,
				)
			: undefined
	const cause = a?.cause && a.cause.strength !== 'none' ? a.cause.text : undefined
	return (
		<SidePanel
			open
			onOpenChange={(o) => !o && onClose()}
			icon={a ? kindIcon(a.kind) : 'alert'}
			context={[app?.name, part?.name ?? (a && a.name !== app?.name ? a.name : undefined)]
				.filter(Boolean)
				.join(' · ')}
			title={a?.title ?? 'Alert'}
			footer={
				a && (
					<>
						{log && (
							<Go href={log} className={buttonVariants()}>
								<Glyph name="logs" size="sm" data-icon="inline-start" />
								Log from then
							</Go>
						)}
						<AskButton
							label="Ask AI"
							question="Investigate this alert: why did it happen, and how do I keep it from coming back?"
							subject={{ label: a.name, context: { kind: 'investigate', alertId: a.id } }}
						/>
					</>
				)
			}
		>
			{q.isError && !q.data ? (
				<FormError>{q.error.message}</FormError>
			) : !a ? (
				<p role="status" className="text-ink-2">
					Looking at what happened…
				</p>
			) : (
				<div className="text-ui">
					<div className="flex flex-wrap items-center gap-2.5">
						<StateBadge tone={a.state === 'open' ? (isBad(a) ? 'err' : 'warn') : 'ok'}>
							{a.state === 'open' ? 'Open' : 'Ended'}
						</StateBadge>
						<b className="font-name">
							{a.state === 'open' ? 'For' : 'Lasted'} {lastedShort(a.openedAt, a.resolvedAt)}
						</b>
						<Again times={a.times} />
					</div>
					{cause && (
						<>
							<h3 className={HEAD}>Why</h3>
							<p className="text-ink-2">
								{cause}
								{a.cause?.strength === 'likely' && ' A match in time, not proof.'}
							</p>
						</>
					)}
					<h3 className={HEAD}>What happened</h3>
					<p className="mb-1.5 text-note text-ink-3">{dayHead(a.openedAt)}</p>
					<ol className="m-0 list-none p-0">
						{(q.data?.story ?? [{ at: a.openedAt, step: 'began' as const, text: a.what }]).map((s) => (
							<li key={s.step} className="flex gap-3.5 border-t border-line py-2.25">
								<time dateTime={s.at} className="w-11 shrink-0 text-note text-ink-3 tabular-nums">
									{clock(s.at)}
								</time>
								<div className="min-w-0">
									<b className="font-name">{STEP[s.step]}</b>
									{s.text && <p className="mt-0.5 wrap-anywhere text-ink-2">{s.text}</p>}
								</div>
							</li>
						))}
					</ol>
					{before.length > 0 && (
						<>
							<h3 className={HEAD}>The same before</h3>
							{before.slice(0, 5).map((x) => (
								<button
									key={x.id}
									type="button"
									onClick={() => onOpen(x.id)}
									className="flex w-full items-center gap-3 border-t border-line py-2.5 text-left hover:text-brand"
								>
									<span className="flex-1 font-name">{when(x.openedAt)}</span>
									<span className="text-note text-ink-2 tabular-nums">
										{lastedShort(x.openedAt, x.resolvedAt)}
									</span>
									<Glyph name="right" size="sm" className="text-ink-3" />
								</button>
							))}
						</>
					)}
				</div>
			)}
		</SidePanel>
	)
}
