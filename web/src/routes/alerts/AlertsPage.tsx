// Alerts, V7 (redesign/v7 views/lists7.js VIEWS.alerts): a number line, then each
// open problem as a flat strip with its cause and its fix as buttons (the same
// strip as Home's), or "All clear."; then what ended in the last 7 days as a
// lined-up table beside What raises an alert, with a link to where alerts go.
// Quieting a problem and turning its rule off are buttons on the problem itself
// (the owner's default, 2026-11-23). The assistant's proposed fixes (Waiting for
// your OK) are not built, so they are not drawn.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { ArrowRightIcon, CircleCheckIcon, EllipsisIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import {
	type Alert,
	alertsQuery,
	muteRule,
	RULES,
	type Severity,
	type SnoozeFor,
	snoozeAlert,
	USUAL_NOTE,
} from '@/api/alerts'
import { AskButton } from '@/assistant/Dock'
import { Confirm } from '@/components/confirm'
import { LinedTable } from '@/components/lined-table'
import { Go } from '@/components/link'
import { ListHead } from '@/components/list-head'
import { PageSum } from '@/components/page-sum'
import { ProblemStrip } from '@/components/problem-strip'
import { MORE, Section } from '@/components/section'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AlertFix, fixOf } from '@/routes/alerts/alert-fix'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const ORDER: Severity[] = ['outage', 'action', 'advisory']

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

const quietNow = (a: Alert) =>
	a.snoozedTillResolved || (a.snoozedUntil != null && Date.parse(a.snoozedUntil) > Date.now())

/** The Alerts page. */
export function AlertsPage() {
	const w = useCurrentWorkspace()
	const open = useQuery(alertsQuery(w.id, 'open'))
	const ended = useQuery(alertsQuery(w.id, 'resolved'))
	const list = [...(open.data ?? [])].sort((a, b) => ORDER.indexOf(a.severity) - ORDER.indexOf(b.severity))
	const n = list.length
	// What ended in the last 7 days, newest first (the drawing's "Ended, 7 days").
	const week = (ended.data ?? []).filter(
		(a) => Date.now() - Date.parse(a.resolvedAt ?? a.openedAt) < 7 * 86_400_000,
	)
	const lead = open.isError
		? 'Alerts could not be read.'
		: !open.data
			? 'Looking at what is open…'
			: n
				? `${n} thing${n === 1 ? '' : 's'} need${n === 1 ? 's' : ''} you, each with its cause and its fix.`
				: 'Nothing needs you.'
	const wake = list.filter((a) => (a.level ?? (a.severity === 'outage' ? 'wake' : 'x')) === 'wake').length
	return (
		<div>
			<ListHead title="Alerts" lead={lead} />
			<PageSum
				label="The alerts in numbers"
				className="mt-5.5"
				items={[
					{ label: 'Open', value: n, tone: n > 0 ? 'text-err-ink' : undefined },
					{ label: 'Wake me', value: wake },
					{ label: 'Ended, 7 days', value: ended.data ? week.length : '—' },
				]}
			/>
			<div className="@container mt-6 grid gap-6">
				{open.data && n === 0 ? (
					<p className="flex flex-wrap items-baseline gap-x-2.5 text-head">
						<CircleCheckIcon className="size-4.5 self-center text-ok-ink" aria-hidden="true" />
						<b className="font-semibold">All clear.</b>
						<span className="text-ink-2">Stackstead is watching every app and server.</span>
					</p>
				) : (
					<div className="grid gap-2.5">
						{list.map((a) => (
							<OpenProblem
								key={a.id}
								a={a}
								explainedBy={list.find((x) => x.id === a.cause?.causedBy)?.name}
							/>
						))}
					</div>
				)}
				<div className="grid grid-cols-1 gap-x-12 gap-y-9 @split:grid-cols-map">
					<Section title="Ended" count={ended.data ? week.length : undefined} className="min-w-0">
						{ended.data && (
							<LinedTable
								label="Ended"
								rows={week}
								rowKey={(a) => a.id}
								empty="Nothing ended in the last 7 days."
								cols={[
									{
										id: 'what',
										role: 'name',
										h: 'What',
										w: 'minmax(0, 1fr)',
										cell: (a) => (
											<span className="flex min-w-0 items-center gap-2.5">
												<CircleCheckIcon className="size-4.5 shrink-0 text-ink-3" aria-hidden="true" />
												<span className="flex min-w-0 flex-wrap items-baseline gap-x-1.5">
													<b className="font-semibold text-ink">{a.title}</b>
													<small className="block w-full text-xs leading-normal text-ink-3">
														{a.what} Lasted {lasted(a.openedAt, a.resolvedAt)}.
													</small>
												</span>
											</span>
										),
									},
									{
										id: 'loud',
										h: 'How loud',
										w: '130px',
										cell: (a) => <LevelTag severity={a.severity} level={a.level} />,
									},
									{ id: 'when', h: 'When', w: '120px', cell: (a) => when(a.resolvedAt ?? a.openedAt) },
								]}
							/>
						)}
					</Section>
					<Section
						title="What raises an alert"
						className="min-w-0"
						action={
							<Go href={`/${w.id}/settings/alerts`} className={MORE}>
								Where they go
								<ArrowRightIcon className="size-3.5" aria-hidden="true" />
							</Go>
						}
					>
						<RuleList />
					</Section>
				</div>
			</div>
		</div>
	)
}

/** The rules that raise an alert: the most met (as v6 and the Phase 8 drawing list them). */
const FIRST = [
	'site-down',
	'deploy-failed',
	'crashing',
	'slow',
	'errors',
	'visitors-stopped',
	'disk-filling',
	'backup-failing',
]
function RuleList() {
	return (
		<>
			<ul className="m-0 grid list-none p-0">
				{FIRST.map((k) => {
					const [name, ...rest] = RULES[k].split('. ')
					return (
						<li key={k} className="grid gap-0.5 border-t border-line py-2.5 text-more first:border-t-0">
							<b className="font-medium">{name}</b>
							<span className="text-note text-ink-3">{rest.join('. ')}</span>
						</li>
					)
				})}
			</ul>
			<p className="mt-2.5 text-ink-3">{USUAL_NOTE}</p>
		</>
	)
}

/** One open problem: what is wrong, its cause, and its fix as buttons; quiet and the rule in More. */
function OpenProblem({ a, explainedBy }: { a: Alert; explainedBy?: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const asked = useRouterState({ select: (s) => (s.location.search as { alert?: string }).alert })
	const [muting, setMuting] = useState(false)
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const quiet = quietNow(a)
	const fix = fixOf(a, w.role)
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
	// A link to one alert (a cause pointing at the alert that explains it) scrolls to it.
	useEffect(() => {
		if (asked === a.id) document.getElementById(`alert-${a.id}`)?.scrollIntoView?.({ block: 'center' })
	}, [asked, a.id])
	const cause = a.cause && a.cause.strength !== 'none' ? a.cause.text : a.what
	// A likely cause is a match in time, not proof, and says so.
	const likely = a.cause?.strength === 'likely' ? ' A match in time, not proof.' : ''
	const facts = [
		`${a.name}, since ${when(a.openedAt)}.`,
		quiet
			? `Quiet: no messages until ${a.snoozedTillResolved ? 'it ends' : when(a.snoozedUntil ?? '')}.`
			: '',
		a.cause?.held && explainedBy ? `Not sent on its own: ${explainedBy}'s alert covers it.` : '',
	]
		.filter(Boolean)
		.join(' ')
	return (
		<div
			id={`alert-${a.id}`}
			className={cn(
				'scroll-mt-20 border-line not-first:border-t',
				asked === a.id && '-mx-3 rounded-xl px-3 ring-2 ring-brand/30',
			)}
		>
			<ProblemStrip
				tone={a.severity === 'outage' ? 'err' : 'warn'}
				title={
					a.link ? (
						<Go href={a.link} className="hover:underline">
							{a.title}
						</Go>
					) : (
						a.title
					)
				}
				tag={<LevelTag severity={a.severity} level={a.level} />}
				cause={
					<>
						{cause}
						{likely} {a.todo}
						<span className="mt-0.5 block text-note text-ink-3">{facts}</span>
					</>
				}
			>
				{fix ? (
					<AlertFix ws={w.id} alert={a} fix={fix} />
				) : (
					a.cause?.action && (
						<Go href={a.cause.action.link} className={buttonVariants({ size: 'sm' })}>
							{/* A database's memory is an admin's to change: anyone else is only taken to it (#1992). */}
							{a.fix?.database ? 'Open it' : a.cause.action.label}
						</Go>
					)
				)}
				<AskButton
					label="Ask why"
					question="Investigate this alert: why did it happen, and what should I do?"
					subject={{ label: a.name, context: { kind: 'investigate', alertId: a.id } }}
				/>
				{dev && !quiet && (
					<Button size="sm" variant="ghost" disabled={snooze.isPending} onClick={() => snooze.mutate('1h')}>
						Quiet for an hour
					</Button>
				)}
				{dev && (
					<DropdownMenu>
						<DropdownMenuTrigger
							render={<Button size="icon-sm" variant="ghost" aria-label={`More: ${a.title}`} />}
						>
							<EllipsisIcon />
						</DropdownMenuTrigger>
						<DropdownMenuContent align="start" className="w-60">
							{!quiet && (
								<DropdownMenuItem onClick={() => snooze.mutate('1d')}>Quiet for a day</DropdownMenuItem>
							)}
							{!quiet && (
								<DropdownMenuItem onClick={() => snooze.mutate('resolved')}>
									Quiet until it ends
								</DropdownMenuItem>
							)}
							{admin && a.subjectKind !== 'installation' && a.kind !== 'backup-group' && RULES[a.kind] && (
								<>
									{!quiet && <DropdownMenuSeparator />}
									<DropdownMenuItem onClick={() => setMuting(true)}>
										Turn this rule off for {a.name}
									</DropdownMenuItem>
								</>
							)}
						</DropdownMenuContent>
					</DropdownMenu>
				)}
			</ProblemStrip>
			<Confirm
				open={muting}
				onOpenChange={setMuting}
				title={`Turn this rule off for ${a.name}?`}
				desc="This alert ends now, and this rule raises nothing more for it until an admin turns it back on. Other rules, and this rule for everything else, keep working."
				action="Turn it off"
				onConfirm={() => mute.mutateAsync()}
			/>
		</div>
	)
}

/**
 * How loud an alert is, as v6 tags it beside its title. The server says it
 * (`level`, the route's: data at risk always wakes, an app that matters less
 * waits); without it the severity decides: an outage wakes you, something to
 * act on is told the same day, an advisory is just kept (#1828;
 * routes/settings/notify.ts LEVELS).
 */
export function LevelTag({ severity, level }: { severity: Alert['severity']; level?: Alert['level'] }) {
	const l = level ?? (severity === 'outage' ? 'wake' : severity === 'action' ? 'today' : 'keep')
	const [word, cls] =
		l === 'wake'
			? ['Wake me', 'bg-err-soft text-err-ink']
			: l === 'today'
				? ['Tell me today', 'bg-warn-soft text-warn-ink']
				: ['Just keep it', '']
	return <Tag className={cls}>{word}</Tag>
}
