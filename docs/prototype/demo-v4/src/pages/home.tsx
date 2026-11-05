// Home (demo v2's overview.js): greeting with a status pill and one sentence
// (no banner), facts, what needs attention, approvals, deploys running now,
// traffic, servers, recent deployments and backups.
import { ArrowRightIcon, FoldersIcon, PlugZapIcon, PlusIcon, SparklesIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { IssueItem } from '../components/issues'
import {
	A,
	DepStatus,
	EmptyState,
	Facts,
	Meter,
	MeterCell,
	PageHeader,
	Panel,
	RangePicker,
	SimpleTable,
	Spark,
	Status,
	type Tone,
} from '../components/kit'
import { MetricChart } from '../components/metric-chart'
import { series } from '../data/series'
import { useApp } from '../state'

export function HomePage() {
	const { ws, go, range, wsId } = useApp()
	// Traffic differs per workspace; only Harbour & Pine has the Booking API slowdown.
	const big = wsId === 'hp'
	const offline = ws.servers.filter((s) => s.status === 'offline').length
	const online = ws.servers.length - offline
	const lastRun = ws.backups.runs.find((r) => r.status === 'ok')
	const drill = ws.backups.drills[0]
	const svcs = ws.services
	const healthy = svcs.filter((s) => s.status === 'healthy').length
	const degraded = svcs.filter((s) => s.status === 'degraded')
	const building = ws.deployments.filter((d) => d.status === 'building')
	const action = ws.issues.filter((i) => i.sev !== 'advisory').length
	const advisory = ws.issues.filter((i) => i.sev === 'advisory').length
	const covered = svcs.filter((s) => !Object.values(s.backup).includes('fail')).length
	const hour = new Date().getHours()
	const greet = hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening'
	const tone: Tone = ws.issues.some((i) => i.sev === 'outage') ? 'err' : ws.issues.length ? 'warn' : 'ok'
	const cost = ws.servers.reduce((a, s) => a + (({ CPX41: 28.1, 's-4vcpu-8gb': 48, CPX21: 8.9 }) as Record<string, number>)[s.plan] || 8.9, 0) + 4.5

	const sentence = ws.issues.length ? (
		<>
			{healthy} of {svcs.length} services are healthy.{' '}
			{degraded.map((s, i) => (
				<span key={s.id}>
					{i > 0 && ', '}
					<A to={`#/service/${s.id}`}>{s.name}</A>
				</span>
			))}
			{degraded.length > 0 && ' is degraded. '}
			{action} thing{action === 1 ? '' : 's'} need{action === 1 ? 's' : ''} action and {advisory} advisor{advisory === 1 ? 'y is' : 'ies are'} open.
			{ws.approvals.length > 0 && ` ${ws.approvals.length} proposed fix${ws.approvals.length > 1 ? 'es wait' : ' waits'} for your approval.`}
		</>
	) : (
		<>All {svcs.length} services are healthy. Backups are current and nothing needs you right now.</>
	)

	return (
		<>
			<PageHeader
				title={`${greet}, Kingsley`}
				status={{ tone, word: tone === 'ok' ? 'All good' : `${ws.issues.length} need${ws.issues.length === 1 ? 's' : ''} attention`, sentence }}
				actions={
					<>
						<Button variant="outline" size="sm" nativeButton={false} render={<a href="#/projects" />}>
							<FoldersIcon data-icon="inline-start" />
							Projects
						</Button>
						<Button size="sm" onClick={() => toast('New: app from GitHub, Docker image, template, database or server.')}>
							<PlusIcon data-icon="inline-start" />
							New
						</Button>
					</>
				}
			/>

			<Facts
				items={[
					['Services healthy', `${healthy} / ${svcs.length}`],
					['Requests, 24 h', big ? '1.21 M' : '48.3 K'],
					['Error rate, 24 h', big ? '0.42 %' : '0.05 %', '5xx responses across all apps'],
					['Deploys today', `${ws.deployments.filter((d) => /Today|min ago/.test(d.started)).length}`],
					['Backups covered', `${covered} / ${svcs.length}`],
					['Servers', `${online} online${offline ? `, ${offline} offline` : ''}, ~$${cost.toFixed(0)}/mo`],
				]}
			/>

			<div className="mt-5 grid gap-5 xl:grid-cols-3">
				<div className="xl:col-span-2">
					<Panel
						title={
							<>
								Needs attention <span className="ml-1 font-normal text-muted-foreground">{ws.issues.length}</span>
							</>
						}
						hint="Each item says what happened, whether it matters, and what to do."
						actions={
							<Button variant="ghost" size="sm" nativeButton={false} render={<a href="#/alerts" />}>
								All alerts
							</Button>
						}
						pad={false}
					>
						{ws.issues.length ? (
							<>
								<ul className="divide-y">
									{ws.issues.slice(0, 3).map((x) => (
										<IssueItem key={x.id} x={x} />
									))}
								</ul>
								{ws.issues.length > 3 && (
									<a href="#/alerts" className="flex items-center gap-1 border-t px-4 py-2.5 text-[13px] font-medium hover:bg-muted/50">
										See {ws.issues.length - 3} more in Alerts <ArrowRightIcon className="size-3.5" />
									</a>
								)}
							</>
						) : (
							<EmptyState icon="ph-check-circle" title="Nothing needs you" text="Your assistant keeps watching and will tell you if anything changes." />
						)}
					</Panel>
				</div>
				<div className="space-y-5">
					<Panel title="Waiting for your approval" hint="Risky actions from the assistant or MCP tools wait here." pad={false}>
						{ws.approvals.length ? (
							<ul className="divide-y">
								{ws.approvals.map((a) => (
									<li key={a.id} className="flex items-start gap-3 px-4 py-3">
										{a.by.includes('MCP') ? (
											<PlugZapIcon className="mt-0.5 size-4 shrink-0 text-cobalt-600 dark:text-cobalt-300" />
										) : (
											<SparklesIcon className="mt-0.5 size-4 shrink-0 text-cobalt-600 dark:text-cobalt-300" />
										)}
										<div className="min-w-0 flex-1">
											<p className="text-[13px] font-medium">{a.title}</p>
											<p className="text-[12px] text-muted-foreground">
												{a.by}, {a.when}. Risk: {a.risk}
											</p>
										</div>
										<Button size="sm" variant="outline" onClick={() => go(`#/assistant?approval=${a.id}`)}>
											Review
										</Button>
									</li>
								))}
							</ul>
						) : (
							<p className="px-4 py-6 text-center text-[13px] text-muted-foreground">Nothing waiting.</p>
						)}
					</Panel>
					<Panel title="Deploying now" pad={false}>
						{building.length ? (
							building.map((d) => (
								<div key={d.id} className="px-4 py-3">
									<div className="flex items-center justify-between gap-2">
										<A to={`#/service/${d.svc}?tab=deployments`}>{d.svc}</A>
										<DepStatus status="building" />
									</div>
									<p className="mt-1 truncate text-[13px]">{d.msg}</p>
									<p className="text-[12px] text-muted-foreground">
										<span className="font-mono">{d.commit}</span> by {d.by}, started {d.started}
									</p>
									<div className="mt-2 h-1 overflow-hidden rounded bg-muted text-cobalt-500">
										<div className="progress-indeterminate h-full rounded" />
									</div>
									<p className="mt-1 text-[12px] text-muted-foreground">Stage 3 of 6: building image</p>
								</div>
							))
						) : (
							<p className="px-4 py-6 text-center text-[13px] text-muted-foreground">No deploys running.</p>
						)}
					</Panel>
				</div>
			</div>

			<Panel
				className="mt-5"
				title="Traffic and errors, all apps"
				hint={`Errors are shown per thousand requests so both lines fit.${big ? ' The bump in the last 90 minutes is Booking API timeouts.' : ''}`}
				actions={<RangePicker />}
			>
				<MetricChart
					range={range}
					height={180}
					series={[
						{ key: 'req', name: 'Requests / s', values: series(`req-${wsId}`, range, big ? 30 : 1.2, big ? 14 : 0.6, big ? 6 : 0.4, { min: 0.1 }) },
						{
							key: 'err',
							name: 'Errors per 1,000',
							values: series(`err-${wsId}`, range, big ? 0.4 : 0.05, big ? 0.2 : 0.03, big ? 0.3 : 0.04, { min: 0, spike: big ? { withinMin: 85, add: 1.1 } : undefined, dp: 2 }).map((v) => (v == null ? null : +(v * 10).toFixed(1))),
							color: 'var(--chart-4)',
						},
					]}
					area={false}
				/>
			</Panel>

			<Panel
				className="mt-5"
				title="Servers"
				pad={false}
				actions={
					<Button size="sm" variant="outline" onClick={() => go('#/servers?add=1')}>
						<PlusIcon data-icon="inline-start" />
						Add server
					</Button>
				}
			>
				<SimpleTable
					onRow={(s) => go(`#/server/${s.id}`)}
					rows={ws.servers}
					cols={[
						{
							h: 'Server',
							cell: (s) => (
								<>
									<A to={`#/server/${s.id}`}>{s.name}</A>
									<div className="text-[12px] text-muted-foreground">
										{s.provider}, {s.region}
									</div>
								</>
							),
						},
						{
							h: 'Status',
							cell: (s) =>
								s.status === 'offline' ? (
									<Status tone="err">Offline</Status>
								) : (
									<Status tone={s.status === 'ok' ? 'ok' : 'warn'}>{s.status === 'ok' ? 'Online' : 'Attention'}</Status>
								),
						},
						{
							h: 'CPU',
							className: 'w-[13%]',
							cell: (s) =>
								s.status === 'offline' ? (
									<span className="text-[12px] text-muted-foreground">No live data</span>
								) : (
									<MeterCell pct={s.cpu} label={`${s.name} CPU`} />
								),
						},
						{ h: 'Memory', className: 'w-[13%]', cell: (s) => (s.status === 'offline' ? null : <MeterCell pct={s.mem} warnAt={85} label={`${s.name} memory`} />) },
						{ h: 'Disk', className: 'w-[13%]', cell: (s) => (s.status === 'offline' ? null : <MeterCell pct={s.disk} label={`${s.name} disk`} />) },
						{
							h: 'CPU, 24 h',
							className: 'hidden w-[13%] md:table-cell',
							// An offline server's line stops where its helper went quiet (45 minutes ago).
							cell: (s) => (
								<Spark
									values={series(`cpu${s.id}`, '24h', s.cpu || 20, 12, 8, s.status === 'offline' ? { gap: { fromMin: 45, toMin: 0 } } : {})}
									tone={s.status === 'warn' ? 'warn' : 'zinc'}
								/>
							),
						},
						{ h: 'Services', cell: (s) => ws.services.filter((x) => x.server === s.id).length },
						{ h: 'Helper', className: 'hidden lg:table-cell', cell: (s) => <span className="text-[12px] text-muted-foreground">v{s.agent}, seen {s.seen}</span> },
					]}
				/>
			</Panel>

			<div className="mt-5 grid gap-5 xl:grid-cols-3">
				<div className="xl:col-span-2">
					<Panel
						title="Recent deployments"
						pad={false}
						actions={
							<Button size="sm" variant="ghost" nativeButton={false} render={<a href="#/deployments" />}>
								All deployments
							</Button>
						}
					>
						<SimpleTable
							rows={ws.deployments.slice(0, 6)}
							empty="No deployments in this workspace yet. Deploys from GitHub, image updates and rollbacks show up here."
							cols={[
								{ h: 'Status', cell: (d) => <DepStatus status={d.status} /> },
								{ h: 'Service', cell: (d) => <A to={`#/service/${d.svc}?tab=deployments`}>{d.svc}</A> },
								{
									h: 'Change',
									cell: (d) => (
										<>
											<span className="block max-w-[280px] truncate">{d.msg}</span>
											<span className="text-[12px] text-muted-foreground">
												{d.commit ? (
													<>
														<span className="font-mono">{d.commit}</span> on {d.branch}
													</>
												) : (
													d.via
												)}
											</span>
										</>
									),
								},
								{ h: 'By', className: 'hidden md:table-cell', cell: (d) => d.by },
								{ h: 'When', cell: (d) => <span className="whitespace-nowrap">{d.started}</span> },
								{ h: 'Took', className: 'hidden sm:table-cell', cell: (d) => d.duration ?? <span className="text-muted-foreground">running</span> },
							]}
						/>
					</Panel>
				</div>
				<Panel
					title="Backups"
					actions={
						<Button size="sm" variant="ghost" nativeButton={false} render={<a href="#/backups" />}>
							Open
						</Button>
					}
				>
					<div className="space-y-3 text-[13px]">
						<div className="flex items-center justify-between">
							<span>Coverage</span>
							<b>
								{covered} of {svcs.length} services
							</b>
						</div>
						<div className="flex items-center justify-between">
							<span>Last successful run</span>
							<b>{lastRun ? lastRun.started : 'No runs recorded yet'}</b>
						</div>
						<div className="flex items-center justify-between">
							<span>Failing</span>
							{ws.backups.runs.some((r) => r.status === 'fail') ? <Status tone="err">1 volume (quota)</Status> : <Status tone="ok">None</Status>}
						</div>
						<div className="flex items-center justify-between">
							<span>Last restore drill</span>
							{drill ? (
								<Status tone={drill.result === 'pass' ? 'ok' : 'err'}>
									{drill.result === 'pass' ? 'Passed' : 'Failed'} {drill.when.replace(/ \d\d:\d\d$/, '')}
								</Status>
							) : (
								<Status tone="idle">Not run yet</Status>
							)}
						</div>
						<div className="flex items-center justify-between">
							<span>Control server backup</span>
							<Status tone="ok">12 min ago</Status>
						</div>
						{ws.backups.destinations.map((d) => (
							<div key={d.id}>
								<div className="mb-1 flex justify-between text-[12px]">
									<span>{d.name}</span>
									<span className="text-muted-foreground">
										{d.usedGb} GB{d.quotaGb ? ` of ${d.quotaGb}` : ''}
									</span>
								</div>
								<Meter pct={d.quotaGb ? (d.usedGb / d.quotaGb) * 100 : 30} label={`${d.name} used`} />
							</div>
						))}
					</div>
				</Panel>
			</div>
		</>
	)
}

