// An app's Metrics and its Logs, v10 (redesign/v10 diagnostics.js diagnostics81): one page in two
// orders. Metrics opens with Performance beside the Timeline of deploys and stops, then the log;
// Logs puts the log first. The three share their time: pressing a point of the chart or a moment of
// the timeline shows the log five minutes either side of it, and a new range moves the log too.
// Under them, what each part uses, and on Metrics a part's own charts once its name is pressed (?part=).
import { useQueries, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import type { MapPart } from '@/api/app-map'
import type { Environment, Project } from '@/api/apps'
import { type MetricsCompare, type ServiceMetrics, serviceMetricsQuery } from '@/api/observe'
import { useOptionalAssistant } from '@/assistant/useAssistant'
import { EVERY_PART } from '@/components/part-pick'
import { when } from '@/lib/format'
import { updateWords, versionLabel } from '@/lib/version'
import { AppPerformance } from '@/routes/apps/app-performance'
import { appDeploysQuery } from '@/routes/apps/deploy-entries'
import { clock, num, SpikeStrip } from '@/routes/apps/metric-card'
import { AppLogs, type LogAsk } from '@/routes/apps/part/AppLogs'
import { type LimitDraft, LimitSheet } from '@/routes/apps/part/settings/LimitForm'
import { findSpike } from '@/routes/apps/part/spike'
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
	// On Metrics the address holds the part with its own charts, so the log's part stays here.
	const [logPart, setLogPart] = useState<string>(EVERY_PART)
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

	const show = () => logs.current?.scrollIntoView?.({ block: 'nearest' })
	const toPart = (name: string) => {
		if (!logsFirst) return setLogPart(name)
		const u = new URL(href, 'http://x')
		u.searchParams.set('part', name)
		navigate({ href: `${u.pathname}${u.search}` })
	}
	const focus = (at: string, key?: string) => {
		setChosen(key)
		if (logsFirst ? part && part !== EVERY_PART : logPart !== EVERY_PART) toPart(EVERY_PART)
		setAsk((a) => ({ n: a.n + 1, at }))
		show()
	}

	const env0 = href.includes('?') ? href.slice(href.indexOf('?')) : ''
	const logsHref = `${base}/logs${env0}`
	const chartsOf = (name: string) =>
		`${base}/metrics${env0}${env0 ? '&' : '?'}part=${encodeURIComponent(name)}`

	const requests = (wm?.requests?.sum ?? []).map((v) =>
		v == null ? null : v / ((wm?.stepSeconds ?? 60) / 60),
	)
	const spike = findSpike(requests, 'requests')
	const detail = logsFirst || !part ? undefined : served.find((p) => p.name === part || p.id === part)

	const panel = mayRead ? (
		<div ref={logs} className="min-w-0 scroll-mt-4">
			<AppLogs
				project={project}
				env={env}
				part={logsFirst ? part : logPart}
				onPart={toPart}
				href={logsHref}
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
			{logsFirst && panel}
			{!parts && (
				<p role="status" className="text-ink-3">
					{partsFailed ? 'Its parts could not be read. Try again in a moment.' : 'Looking at its parts…'}
				</p>
			)}
			{parts && served.length === 0 && <p className="text-ink-3">Nothing here yet to measure.</p>}
			{served.length > 0 && (
				<div className="grid min-w-0 grid-cols-pair gap-5 @max-dash-m/page:grid-cols-pair-m @max-dash-m/page:gap-3.5 @max-pair/page:grid-cols-1">
					<AppPerformance
						ws={w.id}
						appName={project.name}
						parts={served}
						range={range}
						onRange={(r) => {
							setRange(r)
							setChosen(undefined)
							setAsk((a) => ({ n: a.n + 1, time: r === '30d' ? '7d' : r }))
						}}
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
			{!logsFirst && spike && wm && (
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
			{!logsFirst && panel}
			{served.length > 0 && (
				<ResourceUse
					parts={served}
					metrics={byId}
					day={dayOf}
					cpus={server.data?.cpuCount}
					detail={detail?.name}
					chartsOf={chartsOf}
					settingsHref={`${base}/settings${env0}`}
					onLogs={
						mayRead
							? (name) => {
									toPart(name)
									show()
								}
							: undefined
					}
				/>
			)}
			{detail && (
				<PartCharts
					part={detail}
					parts={served}
					m={byId.get(detail.id)}
					range={range}
					against={compare && !!against}
					deploys={deploys.data ?? []}
					href={href}
					environmentId={env?.id}
					canSet={canSet}
					onSuggest={setDraft}
				/>
			)}
		</div>
	)
}
