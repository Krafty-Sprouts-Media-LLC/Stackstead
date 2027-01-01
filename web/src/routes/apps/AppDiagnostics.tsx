// An app's Metrics and its Logs (redesign/v10 diagnostics.js diagnostics81, redesign/app-settings
// follow47): two pages with the part chosen at the top of each (part-bar.tsx, ?part=, #2463).
// Metrics has charts only: Performance beside the Timeline of deploys and stops and what each part
// uses, or the chosen part's own charts. Logs has the log first, then the same. Pressing a point of
// the chart or a moment of the timeline shows the log around it: in place on Logs, five minutes
// either side, and from Metrics on Logs at that moment (?at=). On Logs a new range moves the log too.
import { useQueries, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import type { Environment, Project } from '@/api/apps'
import { type MetricsCompare, type ServiceMetrics, serviceMetricsQuery } from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { EVERY_PART } from '@/components/part-pick'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
import { when } from '@/lib/format'
import { updateWords, versionLabel } from '@/lib/version'
import { AppDisk } from '@/routes/apps/app-disk'
import { AppPerformance, RANGES } from '@/routes/apps/app-performance'
import { appDeploysQuery } from '@/routes/apps/deploy-entries'
import { clock, num, SpikeStrip } from '@/routes/apps/metric-card'
import { AppLogs, type LogAsk } from '@/routes/apps/part/AppLogs'
import { type LimitDraft, LimitSheet } from '@/routes/apps/part/settings/LimitForm'
import { findSpike } from '@/routes/apps/part/spike'
import { PartBar, standIn, stateOnly } from '@/routes/apps/part-bar'
import { PartCharts } from '@/routes/apps/part-charts'
import { ResourceUse } from '@/routes/apps/resource-use'
import { Timeline, type TimelineMoment } from '@/routes/apps/timeline'
import type { PerfRange } from '@/routes/home/overview-performance'
import { serverQuery } from '@/routes/servers/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A range in words: "the last 24 hours". */
const SAID: Record<PerfRange, string> = {
	'1h': 'last hour',
	'24h': 'last 24 hours',
	'7d': 'last 7 days',
	'30d': 'last 30 days',
}
const RANGE_MS: Record<PerfRange, number> = {
	'1h': 3_600_000,
	'24h': 86_400_000,
	'7d': 7 * 86_400_000,
	'30d': 30 * 86_400_000,
}

/** The page. `logsFirst` is the Logs section; else it is Metrics. */
export function AppDiagnostics({
	project,
	env,
	parts,
	partsFailed,
	part,
	href,
	base,
	logsFirst,
}: {
	project: Project
	env?: Environment
	/** The parts of the copy shown; undefined until read. */
	parts?: MapPart[]
	partsFailed?: boolean
	/** The address's part: on Metrics the one whose own charts are open, on Logs the one shown. */
	part?: string
	/** This section's address, with its environment. */
	href: string
	/** The app's address, before its section. */
	base: string
	logsFirst: boolean
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const assistant = useOptionalAssistant()
	const [range, setRange] = useState<PerfRange>('24h')
	const [compare, setCompare] = useState(true)
	const [draft, setDraft] = useState<LimitDraft | null>(null)
	const [ask, setAsk] = useState<LogAsk>({ n: 0 })
	const [chosen, setChosen] = useState<string>()
	const logs = useRef<HTMLDivElement>(null)
	// Viewers cannot read output.
	const mayRead = atLeast(w.role, 'developer')
	const canSet = mayRead

	const against: MetricsCompare | undefined = range === '30d' ? undefined : range === '7d' ? 'week' : 'day'
	const served = (parts ?? []).filter((p) => p.kind !== 'outside')
	const qs = useQueries({ queries: served.map((p) => serviceMetricsQuery(w.id, p.id, range, against)) })
	// Restarts today come from the day's chart, whatever range is shown.
	const day = useQueries({ queries: served.map((p) => serviceMetricsQuery(w.id, p.id, '24h')) })
	const server = useQuery({ ...serverQuery(w.id, env?.serverId ?? ''), enabled: !!env?.serverId })
	const deploys = useQuery({ ...appDeploysQuery(w.id, env?.id ?? '', 'all', 'all'), enabled: !!env?.id })
	const byId = new Map<string, ServiceMetrics | undefined>(served.map((p, i) => [p.id, qs[i]?.data]))
	const dayOf = new Map<string, ServiceMetrics | undefined>(served.map((p, i) => [p.id, day[i]?.data]))
	const web = served.find((p) => p.public && p.role !== 'database')
	const wm = web && byId.get(web.id)

	const moments: TimelineMoment[] = [
		...(deploys.data ?? []).map((d) => {
			const failed = d.state === 'failed'
			const version = versionLabel(d.tag, d.commit)
			return {
				key: d.id,
				at: Date.parse(d.startedAt ?? d.createdAt),
				bad: failed,
				icon: 'rocket' as const,
				title: updateWords(d) ?? [version, d.commitMessage].filter(Boolean).join(' · '),
				kind: failed ? 'Failed deployment' : 'Deployment',
				tip: `${failed ? 'Failed deploy' : 'Deploy'} ${version}`,
			}
		}),
		...served.flatMap((p) =>
			(byId.get(p.id)?.deaths ?? []).map((d, i) => ({
				key: `${p.id}-${d.at}-${i}`,
				at: Date.parse(d.at),
				bad: true,
				icon: 'cpu' as const,
				title: `${p.name} stopped`,
				kind: d.exitCode == null ? 'Restarted by Docker' : `Exit code ${d.exitCode}`,
				tip: `${p.name} stopped`,
			})),
		),
	]
		.filter((m) => m.at >= Date.now() - RANGE_MS[range])
		.sort((a, b) => b.at - a.at)
	const known = !!deploys.data && !!parts && qs.every((q) => !q.isPending)

	const env0 = href.includes('?') ? href.slice(href.indexOf('?')) : ''
	/** One of the two pages, with the copy shown kept, and a part or a moment. */
	const page = (section: 'logs' | 'metrics', more: Record<string, string | undefined> = {}) => {
		const u = new URL(`${base}/${section}${env0}`, 'http://x')
		for (const [k, v] of Object.entries(more)) if (v) u.searchParams.set(k, v)
		return `${u.pathname}${u.search}`
	}
	const show = () => logs.current?.scrollIntoView?.({ block: 'nearest' })
	const toPart = (name: string) => navigate({ href: page('logs', { part: name }) })
	const focus = (at: string, key?: string) => {
		if (!logsFirst) return navigate({ href: page('logs', { at }) })
		setChosen(key)
		if (part && part !== EVERY_PART) toPart(EVERY_PART)
		setAsk((a) => ({ n: a.n + 1, at }))
		show()
	}
	const chartsOf = (name: string) => page('metrics', { part: name })

	const requests = (wm?.requests?.sum ?? []).map((v) =>
		v == null ? null : v / ((wm?.stepSeconds ?? 60) / 60),
	)
	const spike = findSpike(requests, 'requests')
	const one = part ? served.find((p) => p.name === part || p.id === part) : undefined
	const detail = logsFirst ? undefined : one
	const pickRange = (r: PerfRange) => {
		setRange(r)
		setChosen(undefined)
		setAsk((a) => ({ n: a.n + 1, time: r === '30d' ? '7d' : r }))
	}

	// The log can be read by part even when the app's map cannot.
	const choices = parts ? served : standIn(env)
	// On Logs a part that wrote errors in what is shown says how many.
	const bar = (errors?: (id: string) => number) => (
		<PartBar
			app={project.name}
			parts={choices}
			current={part && choices.find((p) => p.name === part || p.id === part)?.id}
			href={(p) => page(logsFirst ? 'logs' : 'metrics', { part: p?.name })}
			says={(p) => {
				const n = errors?.(p.id) ?? 0
				if (n) return { text: `${num(n)} ${n === 1 ? 'error' : 'errors'}`, tone: 'err' }
				return parts ? undefined : stateOnly(p)
			}}
			bare
		/>
	)

	const panel = mayRead ? (
		<div ref={logs} className="grid min-w-0 scroll-mt-4 grid-cols-1 gap-5 max-page:gap-3.5">
			<AppLogs
				bar={bar}
				project={project}
				env={env}
				part={part}
				onPart={toPart}
				href={page('logs')}
				ask={ask}
				onFull={() => setChosen(undefined)}
			/>
		</div>
	) : (
		logsFirst && (
			<p className="rounded-card border border-line bg-surface px-5.5 py-4 text-ink-2 shadow-panel">
				Reading the logs needs the developer role. An owner or admin can change yours.
			</p>
		)
	)

	return (
		<div data-match="diagnostics" className="grid grid-cols-1 gap-5 max-page:gap-3.5">
			<LimitSheet p={project} draft={draft} onClose={() => setDraft(null)} />
			{(!logsFirst || !mayRead) && bar()}
			{logsFirst && panel}
			{!parts && (
				<p role="status" className="text-ink-3">
					{partsFailed ? 'Its parts could not be read. Try again in a moment.' : 'Looking at its parts…'}
				</p>
			)}
			{parts && served.length === 0 && <p className="text-ink-3">Nothing here yet to measure.</p>}
			{detail && (
				<div className="flex flex-wrap items-center justify-end gap-2">
					<Seg label="Time range" small value={range} options={RANGES} onChange={pickRange} />
					{against && (
						<Button
							size="sm"
							variant="outline"
							aria-pressed={compare}
							onClick={() => setCompare(!compare)}
							className="aria-pressed:bg-brand-soft aria-pressed:text-brand"
						>
							{range === '7d' ? 'Previous 7d' : 'Previous 24h'}
						</Button>
					)}
				</div>
			)}
			{served.length > 0 && !detail && (
				<div className="grid min-w-0 grid-cols-pair gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1">
					<AppPerformance
						ws={w.id}
						appName={project.name}
						parts={served}
						range={range}
						onRange={pickRange}
						compare={compare}
						onCompare={setCompare}
						events={moments.map((m) => ({
							key: m.key,
							at: m.at,
							bad: m.bad,
							tip: `${m.tip}, ${when(new Date(m.at).toISOString())}`,
						}))}
						onPick={mayRead ? (at) => focus(at) : undefined}
						onAsk={() =>
							assistant?.shortcut(
								{
									label: `${project.name} charts`,
									context: {
										kind: 'explain',
										serviceId: (web ?? served[0])?.id,
										from: new Date(Date.now() - RANGE_MS[range]).toISOString(),
										to: new Date().toISOString(),
									},
								},
								`What changed in ${project.name}’s charts over the ${SAID[range]}, and why?`,
							)
						}
					/>
					<Timeline
						moments={moments}
						read={known}
						failed={deploys.isError}
						range={range}
						chosen={chosen}
						onPick={mayRead ? (m) => focus(new Date(m.at).toISOString(), m.key) : undefined}
						deploymentsHref={`${base}/deployments${env0}`}
					/>
				</div>
			)}
			{!logsFirst && (!detail || detail.id === web?.id) && spike && wm && (
				<SpikeStrip
					what={`Requests more than doubled at ${clock(wm.times[spike.index])}`}
					rest={`, to ${num(spike.value)} a minute${spike.wentBack ? ', then went back.' : '.'}`}
					onSuggest={
						canSet && env
							? () =>
									setDraft({
										environmentId: env.id,
										serviceId: null,
										measure: 'requests',
										direction: 'above',
										value: String(spike.suggested),
										minutes: '5',
										level: 'today',
									})
							: undefined
					}
				/>
			)}
			{served.length > 0 && !detail && (
				<ResourceUse
					parts={served}
					metrics={byId}
					day={dayOf}
					cpus={server.data?.cpuCount}
					chartsOf={chartsOf}
					settingsHref={`${base}/settings${env0}`}
					onLogs={
						mayRead
							? (name) => {
									toPart(name)
									if (logsFirst) show()
								}
							: undefined
					}
				/>
			)}
			{!logsFirst && served.length > 0 && !detail && env && <AppDisk ws={w.id} env={env.id} />}
			{detail && (
				<PartCharts
					part={detail}
					m={byId.get(detail.id)}
					range={range}
					against={compare && !!against}
					deploys={deploys.data ?? []}
					environmentId={env?.id}
					canSet={canSet}
					onSuggest={setDraft}
				/>
			)}
		</div>
	)
}
