// Alerts, v10 (redesign/v10 events.js VIEWS.alerts, opened with ?now=1): what is open, worst first,
// each with how loud it is, its cause and its fix as buttons; or what ended in the last 90 days, each
// with its story (ended.tsx), for every app or one (#2530).
// Beside it, what raises an alert, and a button to where alerts go. Quieting a problem and turning
// its rule off are buttons on the problem itself (the owner's default, 2026-11-23). The assistant's
// suggestions and quiet hours are not built, so they are not drawn.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { EllipsisIcon } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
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
import { projectsQuery } from '@/api/apps'
import { AskButton } from '@/assistant/Dock'
import { Confirm } from '@/components/confirm'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { PageHead, PanelBar, PanelNote } from '@/components/page-head'
import { Jump, Panel, SymbolTile } from '@/components/panel'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { agoTiny, when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { AlertFix, fixOf } from '@/routes/alerts/alert-fix'
import { Again, AlertStory, EndedRow } from '@/routes/alerts/ended'
import { MutedRules } from '@/routes/alerts/muted'
import { AppTile } from '@/routes/apps/app-header'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const ORDER: Severity[] = ['outage', 'action', 'advisory']
/** How many that ended show before Show older. */
const NEWEST = 10

const quietNow = (a: Alert) =>
	a.snoozedTillResolved || (a.snoozedUntil != null && Date.parse(a.snoozedUntil) > Date.now())

/** The apps by each of their parts' ids, for an alert's mark. */
function useAppOfPart(ws: string): Map<string, string> {
	const projects = useQuery(projectsQuery(ws))
	return new Map(
		(projects.data ?? []).flatMap((p) =>
			p.environments.flatMap((e) => e.services.map((s) => [s.id, p.name] as const)),
		),
	)
}

/** The Alerts page. */
export function AlertsPage() {
	const w = useCurrentWorkspace()
	const open = useQuery(alertsQuery(w.id, 'open'))
	const ended = useQuery(alertsQuery(w.id, 'resolved'))
	const projects = useQuery(projectsQuery(w.id))
	const apps = useAppOfPart(w.id)
	const navigate = useNavigate()
	const asked = useRouterState({ select: (s) => (s.location.search as { alert?: string }).alert })
	const [tab, setTab] = useState<'open' | 'resolved'>('open')
	// One app's alone (#2530): its own, and a grouped backup alert it is in.
	const [app, setApp] = useState('')
	const [all, setAll] = useState(false)
	const ofApp = (a: Alert) => !app || a.projectId === app || !!a.members?.some((m) => m.appId === app)
	const list = (open.data ?? [])
		.filter(ofApp)
		.sort((a, b) => ORDER.indexOf(a.severity) - ORDER.indexOf(b.severity))
	const past = (ended.data ?? []).filter(ofApp)
	const shown = all ? past : past.slice(0, NEWEST)
	const q = tab === 'open' ? open : ended
	const appName = (a: Alert) =>
		projects.data?.find((p) => p.id === a.projectId)?.name ??
		(a.serviceId ? apps.get(a.serviceId) : undefined)
	const show = (id?: string) =>
		navigate({
			to: '.',
			search: ((s: Record<string, unknown>) => ({ ...s, alert: id })) as never,
			replace: true,
			resetScroll: false,
		})
	// One that ended opens its story; one still open is marked in the list.
	const story = asked && open.data && !open.data.some((a) => a.id === asked) ? asked : undefined
	return (
		<div className="@container/page tracking-body">
			<PageHead title="Alerts">
				<Go
					href={`/${w.id}/settings/alerts`}
					data-match="notify"
					className={buttonVariants({ variant: 'outline' })}
				>
					<Glyph name="sliders" size="sm" />
					Notifications
				</Go>
			</PageHead>
			<div className="grid min-w-0 grid-cols-pair items-start gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1 max-page:gap-3.75">
				<Panel label={tab === 'open' ? 'Open alerts' : 'Resolved alerts'} match="cases">
					<PanelBar match="cases-head">
						<div className="flex min-w-0 flex-wrap items-center gap-2.5">
							<Seg
								label="Show"
								value={tab}
								onChange={setTab}
								small
								options={[
									['open', `Open${open.data ? ` · ${list.length}` : ''}`],
									['resolved', `Resolved${ended.data ? ` · ${past.length}` : ''}`],
								]}
							/>
							<select
								aria-label="App"
								value={app}
								onChange={(e) => setApp(e.target.value)}
								className="h-9 max-w-50 min-w-0 truncate rounded-lg bg-surface px-2.75 text-more text-ink shadow-edge transition-edge outline-none focus:shadow-focus"
							>
								<option value="">Every app</option>
								{(projects.data ?? []).map((p) => (
									<option key={p.id} value={p.id}>
										{p.name}
									</option>
								))}
							</select>
						</div>
						<Jump href={`/${w.id}/activity`}>Activity</Jump>
					</PanelBar>
					{q.isPending ? (
						<PanelNote status>
							{tab === 'open' ? 'Looking at what is open…' : 'Looking at what ended…'}
						</PanelNote>
					) : q.isError ? (
						<PanelNote>
							<p className="mb-3 text-ink-2">Alerts could not be read. {q.error.message}</p>
							<Button size="sm" variant="outline" onClick={() => q.refetch()}>
								Try again
							</Button>
						</PanelNote>
					) : tab === 'open' ? (
						list.length === 0 ? (
							<PanelNote>
								<Glyph name="okc" className="mr-1.5 inline-block align-text-bottom text-ok-ink" />
								<b className="font-name text-ink">All clear.</b>{' '}
								{app ? 'This app has no open alert.' : 'Stackstead is watching every app and server.'}
							</PanelNote>
						) : (
							list.map((a) => (
								<OpenProblem
									key={a.id}
									a={a}
									app={appName(a)}
									times={a.times}
									explainedBy={list.find((x) => x.id === a.cause?.causedBy)?.name}
								/>
							))
						)
					) : past.length === 0 ? (
						<PanelNote>Nothing ended in the last 90 days.</PanelNote>
					) : (
						<>
							{shown.map((a) => (
								<EndedRow key={a.id} a={a} app={app ? undefined : appName(a)} onOpen={show} />
							))}
							<footer className="flex flex-wrap items-center justify-between gap-2 border-t border-line px-5.5 py-3 text-note text-ink-3 @max-dash-m/page:px-4">
								{/* The newest 200 are read: with that many, older ones may not be here. */}
								<span>
									{(ended.data?.length ?? 0) >= 200
										? 'The newest 200 that ended.'
										: 'What ended in the last 90 days.'}
								</span>
								{past.length > shown.length && (
									<Button size="sm" variant="outline" onClick={() => setAll(true)}>
										Show {past.length - shown.length} older
									</Button>
								)}
							</footer>
						</>
					)}
				</Panel>
				<div className="grid min-w-0 gap-5 max-page:gap-3.75">
					<MutedRules project={app || undefined} />
					<Panel title="When alerts fire" match="rules">
						<RuleList />
					</Panel>
				</div>
			</div>
			{story && (
				<AlertStory id={story} known={ended.data ?? []} onOpen={show} onClose={() => show(undefined)} />
			)}
		</div>
	)
}

/** One alert's block in the list (redesign/v10 .cases8 article). */
const CASE = 'border-t border-line px-5.5 py-4.25 @max-dash-m/page:px-4'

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
			<ul className="m-0 list-none p-0">
				{FIRST.map((k) => {
					const [name, ...rest] = RULES[k].split('. ')
					return (
						<li
							key={k}
							data-match="rule"
							className="border-t border-line px-5.5 py-2.5 @max-dash-m/page:px-4"
						>
							<b className="block text-more font-name">{name}</b>
							<span className="mt-0.25 block text-note text-ink-2">{rest.join('. ')}</span>
						</li>
					)
				})}
			</ul>
			<p className="border-t border-line px-5.5 py-3.5 text-tag text-ink-2 @max-dash-m/page:px-4">
				{USUAL_NOTE}
			</p>
		</>
	)
}

/** One open problem: what is wrong, its cause, and its fix as buttons; quiet and the rule in More. */
export function OpenProblem({
	a,
	app,
	explainedBy,
	times,
}: {
	a: Alert
	app?: string
	explainedBy?: string
	/** How often it came in 30 days, said from the second on (#2530). */
	times?: number
}) {
	const titleId = useId()
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const asked = useRouterState({ select: (s) => (s.location.search as { alert?: string }).alert })
	const [muting, setMuting] = useState(false)
	const dev = atLeast(w.role, 'developer')
	const admin = atLeast(w.role, 'admin')
	const quiet = quietNow(a)
	const canMute = admin && a.subjectKind !== 'installation' && a.kind !== 'backup-group' && !!RULES[a.kind]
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
		<article
			id={`alert-${a.id}`}
			aria-labelledby={titleId}
			data-tone={a.severity === 'outage' ? 'err' : 'warn'}
			data-match="case"
			className={cn(CASE, 'scroll-mt-20', asked === a.id && 'bg-brand-soft')}
		>
			<div data-match="severity" className="mb-2.5 flex items-center justify-between gap-2.5">
				<LevelTag severity={a.severity} level={a.level} />
				<time dateTime={a.openedAt} title={when(a.openedAt)} className="text-tag text-ink-3 tabular-nums">
					{agoTiny(a.openedAt)}
				</time>
			</div>
			<div data-match="case-top" className="flex items-center gap-2.75">
				<span aria-hidden="true" className="relative inline-grid shrink-0">
					{app ? (
						<AppTile name={app} mark />
					) : (
						<SymbolTile
							name={a.subjectKind === 'server' ? 'server' : 'alert'}
							tone={a.severity === 'outage' ? 'err' : 'warn'}
							className="size-7.75 rounded-9"
						/>
					)}
					<i
						className={cn(
							'absolute -right-px -bottom-px size-2.5 rounded-pill ring-2 ring-surface',
							a.severity === 'outage' ? 'bg-err' : 'bg-warn',
						)}
					/>
				</span>
				<div className="min-w-0">
					<h3 id={titleId} data-match="case-t" className="text-sec leading-issue font-name wrap-anywhere">
						{a.link ? (
							<Go href={a.link} className="hover:text-brand">
								{a.title}
							</Go>
						) : (
							a.title
						)}
					</h3>
					<small className="block text-note leading-small8 wrap-anywhere text-ink-3">{facts}</small>
				</div>
			</div>
			<p data-match="case-p" className="mt-1.25 max-w-180 text-more leading-edit text-ink-2">
				{cause}
				{likely} {a.todo}
			</p>
			<Again times={times} className="mt-2" />
			<footer data-match="case-foot" className="mt-3.75 flex flex-wrap items-center gap-2.5">
				{fix ? (
					<AlertFix ws={w.id} alert={a} fix={fix} />
				) : (
					a.cause?.action && (
						<Go href={a.cause.action.link} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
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
				{/* Quieted, and its rule not one to turn off: nothing is left for the menu to hold (#2398). */}
				{dev && (!quiet || canMute) && (
					<DropdownMenu>
						<DropdownMenuTrigger
							render={<Button size="icon-sm" variant="ghost" aria-label={`More: ${a.title}`} />}
						>
							<EllipsisIcon />
						</DropdownMenuTrigger>
						<DropdownMenuContent align="start" className="w-60">
							{!quiet && (
								<DropdownMenuItem onClick={() => snooze.mutate('1d')}>
									<Glyph name="clock" />
									Quiet for a day
								</DropdownMenuItem>
							)}
							{!quiet && (
								<DropdownMenuItem onClick={() => snooze.mutate('resolved')}>
									<Glyph name="moon" />
									Quiet until it ends
								</DropdownMenuItem>
							)}
							{canMute && (
								<>
									{!quiet && <DropdownMenuSeparator />}
									<DropdownMenuItem onClick={() => setMuting(true)}>
										<Glyph name="ban" />
										Turn this rule off for {a.name}
									</DropdownMenuItem>
								</>
							)}
						</DropdownMenuContent>
					</DropdownMenu>
				)}
			</footer>
			<Confirm
				open={muting}
				onOpenChange={setMuting}
				title={`Turn this rule off for ${a.name}?`}
				desc="This alert ends now, and this rule raises nothing more for it until an admin turns it back on. Other rules, and this rule for everything else, keep working."
				action="Turn it off"
				onConfirm={() => mute.mutateAsync()}
			/>
		</article>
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
