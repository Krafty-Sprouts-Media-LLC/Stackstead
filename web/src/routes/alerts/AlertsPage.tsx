// Alerts, v6 (redesign/v6 views/more.js VIEWS.alerts): one page. Open: each
// problem with its cause and its fix as buttons, the same row as Home's; then
// Waiting for your OK (the assistant's proposed changes, not built yet), Ended
// (one line each, how long it lasted), and What raises an alert, with a link
// to where alerts go. Quieting a problem and turning its rule off are buttons
// on the problem itself (the owner's default, 2026-11-23).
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
import { Go } from '@/components/link'
import { Problem } from '@/components/problem'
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
import { cn } from '@/lib/utils'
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

/** When something happened, short: "21:21" today, else "18 Nov 21:21", in the viewer's time zone. */
function when(iso: string): string {
	const d = new Date(iso)
	const today = new Date().toDateString() === d.toDateString()
	const time = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
	return today ? time : `${d.toLocaleDateString(undefined, { day: 'numeric', month: 'short' })} ${time}`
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
	const lead = open.isError
		? 'Alerts could not be read.'
		: !open.data
			? 'Looking at what is open…'
			: n
				? `${n} thing${n === 1 ? '' : 's'} need${n === 1 ? 's' : ''} you, each with its cause and its fix.`
				: 'Nothing needs you.'
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="text-title font-semibold tracking-tight">Alerts</h1>
				<p className="mt-1.5 text-ink-2">{lead}</p>
			</header>
			<div className="mt-7 grid grid-cols-1 gap-10">
				<Section title="Open" count={open.data ? n : undefined}>
					{open.data && n === 0 ? (
						<p className="text-ink-2">
							All clear. Stackstead checks your sites every minute, and your apps, servers, scheduled jobs and
							backups as they report.
						</p>
					) : (
						<div>
							{list.map((a) => (
								<OpenProblem
									key={a.id}
									a={a}
									explainedBy={list.find((x) => x.id === a.cause?.causedBy)?.name}
								/>
							))}
						</div>
					)}
				</Section>

				<Section
					title="Waiting for your OK"
					hint="Changes the assistant would make. Nothing happens until you press Approve; what you approve is in Activity."
				>
					<p className="flex flex-wrap items-center gap-2 text-ink-3 opacity-70">
						The assistant’s proposed fixes, each with Approve and Not now. <Tag>Coming soon</Tag>
					</p>
				</Section>

				<EndedList list={ended.data} />

				<Section
					title="What raises an alert"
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
	)
}

/** The rules that raise an alert: the most met (as v6 and the Phase 8 drawing list them), then every one. */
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
	const [all, setAll] = useState(false)
	const kinds = all ? Object.keys(RULES) : FIRST
	return (
		<>
			<dl className="divide-y divide-line">
				{kinds.map((k) => {
					const [name, ...rest] = RULES[k].split('. ')
					return (
						<div key={k} className="flex flex-wrap justify-between gap-x-6 gap-y-0.5 py-2.5">
							<dt>{name}</dt>
							<dd className="text-ink-3 sm:max-w-120 sm:text-right">{rest.join('. ')}</dd>
						</div>
					)
				})}
			</dl>
			<p className="mt-2 text-ui text-ink-3">{USUAL_NOTE}</p>
			<Button size="sm" variant="ghost" className="mt-2 -ml-2" onClick={() => setAll(!all)}>
				{all ? 'Show the most met' : `Show every rule (${Object.keys(RULES).length})`}
			</Button>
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
			<Problem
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
				tag={<LevelTag severity={a.severity} />}
				cause={
					<>
						{cause}
						{likely} {a.todo}
						<span className="mt-0.5 block text-note text-ink-3">{facts}</span>
					</>
				}
			>
				{a.cause?.action && (
					<Go href={a.cause.action.link} className={buttonVariants({ size: 'sm' })}>
						{a.cause.action.label}
					</Go>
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
							{admin && a.subjectKind !== 'installation' && RULES[a.kind] && (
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
			</Problem>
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

/** What ended, newest first: five, then all of the last 90 days. */
function EndedList({ list }: { list: Alert[] | undefined }) {
	const [all, setAll] = useState(false)
	if (!list) return null
	const shown = all ? list : list.slice(0, 5)
	return (
		<Section title="Ended" hint="The last 90 days, newest first.">
			{list.length === 0 ? (
				<p className="text-ink-2">Nothing ended in the last 90 days.</p>
			) : (
				<>
					<ul className="divide-y divide-line">
						{shown.map((a) => (
							<li key={a.id} className="flex gap-3 py-3">
								<CircleCheckIcon className="mt-0.5 size-4.5 shrink-0 text-ink-3" aria-hidden="true" />
								<div className="min-w-0 flex-1">
									<b className="font-medium">{a.title}</b>
									<span className="ml-1.5">
										<LevelTag severity={a.severity} />
									</span>
									<p className="text-note text-ink-3">
										{a.what} Lasted {lasted(a.openedAt, a.resolvedAt)}.
									</p>
								</div>
								<span className="text-note whitespace-nowrap text-ink-3">{when(a.openedAt)}</span>
							</li>
						))}
					</ul>
					{list.length > 5 && (
						<Button size="sm" variant="ghost" className="mt-2 -ml-2" onClick={() => setAll(!all)}>
							{all ? 'Show the newest five' : `Show all ${list.length}`}
						</Button>
					)}
				</>
			)}
		</Section>
	)
}

/**
 * How loud an alert is, as v6 tags it beside its title: an outage wakes you,
 * something to act on is told the same day, an advisory is just kept
 * (routes/settings/notify.ts LEVELS).
 */
export function LevelTag({ severity }: { severity: Alert['severity'] }) {
	const [word, cls] =
		severity === 'outage'
			? ['Wake me', 'bg-err-soft text-err']
			: severity === 'action'
				? ['Tell me today', 'bg-warn-soft text-warn-ink']
				: ['Just keep it', 'bg-fill text-ink-2']
	return (
		<span
			className={cn(
				'ml-1.5 inline-flex h-5 items-center rounded-md px-1.75 align-middle text-tag font-medium',
				cls,
			)}
		>
			{word}
		</span>
	)
}
