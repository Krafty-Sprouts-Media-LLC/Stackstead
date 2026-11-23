// Alerts, v6 (redesign/v6/views/more.js VIEWS.alerts; first drawn in
// redesign/v3/alerts.html, alerts-history.html, alert-states.html): what is
// open, worst first, with the chosen alert's three answers, its cause, its
// technical line and what can be done about it; and what ended in the last 90
// days. Only what exists is shown.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { type ReactNode, useEffect, useState } from 'react'
import { toast } from 'sonner'
import {
	type Alert,
	type AlertCause,
	alertsQuery,
	CAUSE_LABEL,
	causeShort,
	muteRule,
	RULES,
	SEVERITY,
	type Severity,
	type SnoozeFor,
	snoozeAlert,
} from '@/api/alerts'
import { AskButton } from '@/assistant/Dock'
import { Confirm } from '@/components/confirm'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Dot, type DotTone } from '../dot'
import { Go } from '../link'

const ORDER: Severity[] = ['outage', 'action', 'advisory']
const TONE: Record<string, DotTone> = { err: 'err', warn: 'warn', idle: 'off' }
const TEXT: Record<string, string> = { err: 'text-err-ink', warn: 'text-warn-ink', idle: 'text-ink-2' }
const OUTLINE = cn(buttonVariants({ size: 'sm', variant: 'outline' }), 'border-line-strong')

/** "12 minutes", "3 hours", "2 days", like the messages say it. */
export function lasted(from: string, to?: string | null): string {
	const ms = (to ? Date.parse(to) : Date.now()) - Date.parse(from)
	const min = Math.max(0, Math.floor(ms / 60_000))
	const n = (v: number, one: string) => `${v} ${one}${v === 1 ? '' : 's'}`
	if (min < 1) return 'less than a minute'
	if (min < 120) return n(min, 'minute')
	if (min < 48 * 60) return n(Math.floor(min / 60), 'hour')
	return n(Math.floor(min / (24 * 60)), 'day')
}

/** When something happened, short: "21:21" today, else "18 Nov 21:21", in the viewer's time zone. */
function when(iso: string): string {
	const d = new Date(iso)
	const today = new Date().toDateString() === d.toDateString()
	const time = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
	return today ? time : `${d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })} ${time}`
}

function sentence(list: Alert[]): string {
	if (list.length === 0) return 'Nothing is open. Sites, apps, servers, scheduled jobs and backups are fine.'
	const by = (s: Severity) => list.filter((a) => a.severity === s).length
	const parts = [by('outage') ? `${by('outage')} outage${by('outage') === 1 ? '' : 's'} now.` : 'No outage.']
	if (by('action')) parts.push(`${by('action')} need${by('action') === 1 ? 's' : ''} action.`)
	if (by('advisory')) parts.push(`${by('advisory')} worth knowing.`)
	return parts.join(' ')
}

/** A framed block with an optional heading row. */
function Box({ title, note, children }: { title?: ReactNode; note?: string; children: ReactNode }) {
	return (
		<div className="overflow-hidden rounded-2xl ring-1 ring-line">
			{title && (
				<div className="flex flex-wrap items-baseline gap-2 border-b border-line px-5 py-3">
					<h2 className="text-sm font-semibold">{title}</h2>
					{note && <span className="text-note text-ink-3">{note}</span>}
				</div>
			)}
			{children}
		</div>
	)
}

function Segments({ ws, ended }: { ws: string; ended: boolean }) {
	const cls = (on: boolean) =>
		cn(
			'rounded-md px-3 py-1 text-ui font-medium',
			on ? 'bg-bg text-ink shadow-xs ring-1 ring-line' : 'text-ink-3 hover:text-ink',
		)
	return (
		<nav aria-label="Open or ended" className="flex gap-0.5 rounded-lg bg-sunken p-0.75">
			<Go href={`/w/${ws}/alerts`} className={cls(!ended)} aria-current={!ended ? 'page' : undefined}>
				Open
			</Go>
			<Go href={`/w/${ws}/alerts/history`} className={cls(ended)} aria-current={ended ? 'page' : undefined}>
				Ended
			</Go>
		</nav>
	)
}

/** The alerts area: open, or ended (history). */
export function AlertsPage({ ended = false }: { ended?: boolean }) {
	const w = useCurrentWorkspace()
	const q = useQuery(alertsQuery(w.id, ended ? 'resolved' : 'open'))
	const list = q.data ?? []
	const outage = list.some((a) => a.severity === 'outage')
	const text = ended
		? `${list.length} problem${list.length === 1 ? '' : 's'} ended in the last 90 days.`
		: q.isError
			? 'Alerts could not be read.'
			: q.data
				? sentence(list)
				: 'Looking at what is open…'
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="flex flex-wrap items-end justify-between gap-4">
				<div>
					<div className="flex items-center gap-3">
						<h1 className="text-title font-semibold tracking-tight">Alerts</h1>
						{!ended && list.length > 0 && (
							<span
								className={cn(
									'inline-flex items-center gap-1.5 text-ui font-medium',
									outage ? 'text-err-ink' : 'text-warn-ink',
								)}
							>
								<Dot tone={outage ? 'err' : 'warn'} />
								{list.length} open
							</span>
						)}
					</div>
					<p className="mt-1.5 text-ink-2">{text}</p>
				</div>
				<Segments ws={w.id} ended={ended} />
			</header>
			<div className="mt-7">
				{ended ? <Ended list={list} pending={q.isPending} /> : <Open list={list} pending={q.isPending} />}
			</div>
		</div>
	)
}

function Open({ list, pending }: { list: Alert[]; pending: boolean }) {
	const asked = useRouterState({ select: (s) => (s.location.search as { alert?: string }).alert })
	const [chosen, setChosen] = useState<string | null>(asked ?? null)
	// A link to one alert (a cause pointing at the alert that explains it).
	useEffect(() => {
		if (asked) setChosen(asked)
	}, [asked])
	if (!pending && list.length === 0)
		return (
			<div className="rounded-2xl px-6 py-10 text-center ring-1 ring-line">
				<p className="font-semibold">Nothing is open</p>
				<p className="mx-auto mt-1 max-w-120 text-ink-2">
					Stackstead checks your sites every minute, and your apps, servers, scheduled jobs and backups as
					they report. Problems show here, and in the bell, until they end.
				</p>
			</div>
		)
	const sorted = [...list].sort((a, b) => ORDER.indexOf(a.severity) - ORDER.indexOf(b.severity))
	const current = sorted.find((a) => a.id === chosen) ?? sorted[0]
	return (
		<div className="grid items-start gap-5 lg:grid-cols-2">
			<Box title="Open now" note="Worst first. An alert leaves by itself when its problem ends.">
				{ORDER.map((sev) => {
					const group = sorted.filter((a) => a.severity === sev)
					if (group.length === 0) return null
					return (
						<div key={sev} className="border-b border-line last:border-b-0">
							<div className="flex items-baseline gap-2 bg-sunken px-5 py-2 text-note font-semibold">
								{SEVERITY[sev].label}
								<small className="font-normal text-ink-3">{SEVERITY[sev].note}</small>
							</div>
							<div role="listbox" aria-label={SEVERITY[sev].label}>
								{group.map((a) => (
									<button
										key={a.id}
										type="button"
										role="option"
										aria-selected={a.id === current?.id}
										onClick={() => setChosen(a.id)}
										className={cn(
											'flex w-full gap-3 px-5 py-3 text-left hover:bg-sunken',
											a.id === current?.id && 'bg-sunken',
										)}
									>
										<Dot tone={TONE[SEVERITY[a.severity].tone]} className="mt-1.5" />
										<span className="min-w-0 flex-1">
											<b className="block truncate font-semibold">{a.title}</b>
											<span className="block text-note text-ink-3">
												{a.name} · since {when(a.openedAt)}
												{(a.snoozedTillResolved ||
													(a.snoozedUntil && Date.parse(a.snoozedUntil) > Date.now())) &&
													' · quiet'}
											</span>
											{a.cause && (
												<span
													className={cn(
														'block text-note',
														a.cause.strength === 'none' ? 'text-ink-3' : 'font-medium text-ink-2',
													)}
												>
													{causeShort(a.cause)}
												</span>
											)}
										</span>
									</button>
								))}
							</div>
						</div>
					)
				})}
			</Box>
			{current && (
				<Detail
					key={current.id}
					a={current}
					explainedBy={list.find((x) => x.id === current.cause?.causedBy)?.name}
				/>
			)}
		</div>
	)
}

/** Why it happened: the tag, the sentence and the facts. */
function Cause({ c, explainedBy }: { c: AlertCause; explainedBy?: string }) {
	const label = CAUSE_LABEL[c.strength]
	const tone =
		c.strength === 'known'
			? 'bg-err-soft text-err-ink'
			: c.strength === 'likely'
				? 'bg-warn-soft text-warn-ink'
				: 'bg-fill-2 text-ink-2'
	return (
		<fieldset
			aria-label={label}
			className="m-0 grid min-w-0 gap-1.5 rounded-xl border-0 bg-sunken px-3.5 py-3 text-ui"
		>
			<div className="flex items-baseline gap-2">
				<span className={cn('rounded-full px-2 py-px text-tag font-semibold whitespace-nowrap', tone)}>
					{label}
				</span>
				<span>{c.text}</span>
			</div>
			{c.facts.length > 0 && (
				<ul className="list-disc space-y-0.5 pl-4.5 text-note text-ink-2">
					{c.facts.map((f) => (
						<li key={f.text}>
							{f.at && <time dateTime={f.at}>{when(f.at)}: </time>}
							{f.text}
						</li>
					))}
				</ul>
			)}
			{c.strength === 'likely' && c.action?.label === 'See that change' && (
				<span className="text-xs text-ink-3">A match in time, not proof.</span>
			)}
			{c.held && explainedBy && (
				<span className="text-xs text-ink-3">Not sent on its own: {explainedBy}'s alert covers it.</span>
			)}
		</fieldset>
	)
}

function Detail({ a, explainedBy }: { a: Alert; explainedBy?: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [muting, setMuting] = useState(false)
	const done = (msg: string) => {
		toast.success(msg)
		void qc.invalidateQueries({ queryKey: ['alerts', w.id] })
	}
	const snooze = useMutation({
		mutationFn: (until: SnoozeFor) => snoozeAlert(w.id, a.id, until),
		onSuccess: () => done('No more messages about it for now. It stays here until it ends.'),
		onError: (e) => toast.error(e.message),
	})
	const mute = useMutation({
		mutationFn: () => muteRule(w.id, a.kind, a.subjectId),
		onSuccess: () => done(`This rule is off for ${a.name}.`),
		onError: (e) => toast.error(e.message),
	})
	const quiet = a.snoozedTillResolved || (a.snoozedUntil != null && Date.parse(a.snoozedUntil) > Date.now())
	const titleId = `alert-${a.id}`
	// With no clear cause, the assistant is the next step and comes first.
	const noClear = a.cause?.strength === 'none'
	const ask = (
		<AskButton
			label="Investigate with AI"
			question="Investigate this alert: why did it happen, and what should I do?"
			subject={{ label: a.name, context: { kind: 'investigate', alertId: a.id } }}
		/>
	)
	const sev = SEVERITY[a.severity]
	return (
		<section aria-labelledby={titleId} className="rounded-2xl px-5 py-4.5 ring-1 ring-line">
			<div className="flex flex-wrap items-start justify-between gap-3">
				<h2 id={titleId} className="text-base font-semibold tracking-tight">
					{a.title}
				</h2>
				<span className={cn('inline-flex items-center gap-1.5 text-ui font-medium', TEXT[sev.tone])}>
					<Dot tone={TONE[sev.tone]} />
					{sev.label}
				</span>
			</div>
			<dl className="mt-3 grid gap-3">
				{(
					[
						['What happened', a.what],
						['Does it matter', a.matters],
						['What to do', a.todo],
					] as const
				).map(([k, v]) => (
					<div key={k}>
						<dt className="text-note font-semibold text-ink-3">{k}</dt>
						<dd className="mt-0.5 text-ink">{v}</dd>
						{k === 'What happened' && a.cause && (
							<dd className="mt-2">
								<Cause c={a.cause} explainedBy={explainedBy} />
							</dd>
						)}
					</div>
				))}
			</dl>
			{a.detail && (
				<code className="mt-3 block rounded-lg bg-sunken px-3 py-2 font-mono text-note text-ink-2">
					{a.detail}
				</code>
			)}
			<div className="mt-4 flex flex-wrap gap-2">
				{noClear && ask}
				{a.cause?.action && (
					<Go href={a.cause.action.link} className={noClear ? OUTLINE : buttonVariants({ size: 'sm' })}>
						{a.cause.action.label}
					</Go>
				)}
				{a.link && (
					<Go href={a.link} className={a.cause?.action ? OUTLINE : buttonVariants({ size: 'sm' })}>
						Open it
					</Go>
				)}
				{!noClear && ask}
				{atLeast(w.role, 'developer') && !quiet && (
					<>
						<button
							type="button"
							className={OUTLINE}
							disabled={snooze.isPending}
							onClick={() => snooze.mutate('1h')}
						>
							Quiet for an hour
						</button>
						<button
							type="button"
							className={buttonVariants({ size: 'sm', variant: 'ghost' })}
							disabled={snooze.isPending}
							onClick={() => snooze.mutate('1d')}
						>
							Quiet for a day
						</button>
						<button
							type="button"
							className={buttonVariants({ size: 'sm', variant: 'ghost' })}
							disabled={snooze.isPending}
							onClick={() => snooze.mutate('resolved')}
						>
							Quiet until it ends
						</button>
					</>
				)}
			</div>
			<p className="mt-3 text-ui text-ink-3">
				Open for {lasted(a.openedAt)}.{' '}
				{quiet
					? `Quiet: no more messages until ${a.snoozedTillResolved ? 'it ends.' : `${when(a.snoozedUntil ?? '')}.`}`
					: ''}
			</p>
			{RULES[a.kind] && (
				<div className="mt-4 border-t border-line pt-3">
					<h3 className="text-ui font-semibold">The rule that raised it</h3>
					<p className="mt-1 text-ui text-ink-2">{RULES[a.kind]}</p>
					{atLeast(w.role, 'admin') && a.subjectKind !== 'installation' && (
						<button
							type="button"
							className={cn(buttonVariants({ size: 'sm', variant: 'ghost' }), 'mt-2 -ml-2')}
							onClick={() => setMuting(true)}
						>
							Turn this rule off for {a.name}
						</button>
					)}
				</div>
			)}
			<Confirm
				open={muting}
				onOpenChange={setMuting}
				title={`Turn this rule off for ${a.name}?`}
				desc="This alert ends now, and this rule raises nothing more for it until an admin turns it back on. Other rules, and this rule for everything else, keep working."
				action="Turn it off"
				onConfirm={() => mute.mutateAsync()}
			/>
		</section>
	)
}

function Ended({ list, pending }: { list: Alert[]; pending: boolean }) {
	if (!pending && list.length === 0)
		return (
			<div className="rounded-2xl px-6 py-10 text-center ring-1 ring-line">
				<p className="font-semibold">Nothing ended in the last 90 days</p>
			</div>
		)
	return (
		<Box title="Ended" note="The last 90 days, newest first.">
			<ul className="divide-y divide-line">
				{list.map((a) => (
					<li key={a.id} className="flex gap-3 px-5 py-3">
						<Dot tone={TONE[SEVERITY[a.severity].tone]} className="mt-1.5" />
						<div className="min-w-0 flex-1">
							<b className="font-semibold">{a.title}</b>
							<p className="text-ui text-ink-2">{a.what}</p>
						</div>
						<span className="text-right text-note text-ink-3">
							{when(a.openedAt)}, for {lasted(a.openedAt, a.resolvedAt)}
							{a.link && (
								<>
									<br />
									<Go href={a.link} className="font-medium text-ink underline underline-offset-2">
										Open
									</Go>
								</>
							)}
						</span>
					</li>
				))}
			</ul>
		</Box>
	)
}
