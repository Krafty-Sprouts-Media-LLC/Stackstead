// Service page (demo v2's service.js): header with status pill and one
// sentence (no verdict banner), facts, the deploy menu, and tabs in the address
// (#/service/<id>?tab=settings; v2's #/service/<id>/settings also works).
import { ArrowUpRightIcon, ChevronDownIcon, RocketIcon, SquareTerminalIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Icon } from '@/lib/icons'
import { A, DepStatus, EmptyState, Facts, PageHeader, Status, svcTone, Tag, type Tone } from '../../components/kit'
import { NONE, useBackups } from '../../components/backup-settings'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { ActionDialog, type ActionSpec, memLabel, Pick, recordDeploy, SvcIcon, typeLabel, logActivity } from './common'
import { BackupsTab } from './service-backups'
import { DeploymentsTab } from './service-deployments'
import { LogsTab, MetricsTab, TerminalTab } from './service-tabs'
import { OverviewTab } from './service-overview'
import { SettingsTab } from './service-settings'
import { DeployDialog, PromoteDialog } from './deploy-dialog'
import { RunsTab } from './runs'
import { StagedBar, useDemoSeed, useFresh } from './staged'
import { runsOf, scheduleOf, useShip } from './store'

const TABS: [key: string, label: string, icon: string][] = [
	['overview', 'Overview', 'ph-gauge'],
	['deployments', 'Deployments', 'ph-rocket-launch'],
	['logs', 'Logs', 'ph-scroll'],
	['metrics', 'Metrics', 'ph-chart-line'],
	['terminal', 'Terminal', 'ph-terminal-window'],
	['backups', 'Backups', 'ph-shield-check'],
	['settings', 'Settings', 'ph-gear'],
]

/** The deploy dialog for a service (also used by Redeploy on the deployments tab). */
export function deploySpec(s: Service, update: ReturnType<typeof useApp>['update'], opts: { title?: string; msg?: string; via?: string; nocache?: boolean } = {}): ActionSpec {
	const db = s.depends?.find((d) => /db/.test(d))
	return {
		title: opts.title ?? `Deploy ${s.name}`,
		desc:
			s.source?.type === 'git' ? (
				<>
					Latest commit on {s.source.branch}: <span className="font-mono">8c41f0e</span> "Add SMS booking reminders"
				</>
			) : (
				<>
					Pull the latest <span className="font-mono">{s.source?.image}</span>
				</>
			),
		bullets: [db ? 'A database snapshot is taken first' : 'A settings snapshot is saved first', 'The new version starts next to the current one', 'Visitors switch only after the health check passes', 'If anything fails, the current version keeps running'],
		steps: [
			db ? `Snapshot taken (${db}, 212 MB)` : 'Settings snapshot saved',
			s.source?.type === 'git' ? `Built on build-01 (${opts.nocache ? 'no cache, full build' : 'cache hit 91%'})` : `Pulled ${s.source?.image}`,
			'Started next to the current version',
			'Health check passed 3 of 3',
			'Traffic switched, old version kept for rollback',
		],
		confirm: 'Deploy now',
		icon: 'ph-rocket-launch',
		onDone: () => {
			update((w) => {
				recordDeploy(w, s.id, opts.msg ?? (s.source?.type === 'git' ? 'Add SMS booking reminders' : `Update to latest ${s.source?.image ?? 'image'}`), opts.via ?? 'Manual deploy')
			})
			toast.success('Deployed with zero downtime.')
		},
	}
}

export function ServicePage() {
	const { route, svc, ws, go, update } = useApp()
	const s = svc(route.parts[1] ?? '')
	const [action, setAction] = useState<ActionSpec | null>(null)
	const { cfg } = useBackups()
	const [deploy, setDeploy] = useState<'no' | 'latest' | 'tag'>('no')
	const [promote, setPromote] = useState(false)
	const { wsId } = useApp()
	const st = useShip()
	const fresh = useFresh({ id: route.parts[1] ?? '' })
	useDemoSeed()
	if (!s)
		return (
			<>
				<PageHeader title="Service not found" />
				<EmptyState
					icon="ph-cube"
					title="Service not found"
					text="It may belong to another workspace, or it was deleted."
					action={
						<Button variant="outline" nativeButton={false} render={<a href="#/projects" />}>
							Projects
						</Button>
					}
				/>
			</>
		)
	if (s.kind === 'database')
		return (
			<>
				<PageHeader title={s.name} />
				<EmptyState
					icon="ph-database"
					title={`${s.name} is a database`}
					text="Databases have their own page with connections, queries and point-in-time restore."
					action={
						<Button nativeButton={false} render={<a href={`#/database/${s.id}`} />}>
							Open database page
						</Button>
					}
				/>
			</>
		)

	const sched = scheduleOf(st, wsId, s)
	const lastRun = runsOf(st, wsId, s)[0]
	const tabs: typeof TABS = sched ? [...TABS.slice(0, 2), ['runs', 'Runs', 'ph-clock'], ...TABS.slice(2)] : TABS
	const tab = tabs.some(([k]) => k === (route.q.tab || route.parts[2])) ? (route.q.tab || route.parts[2])! : 'overview'
	const prodEnv = ws.projects.find((p) => p.id === s.project)?.envs.find((e) => e === 'production')
	const canPromote = s.env !== 'production' && !!prodEnv
	const depId = route.q.dep || route.parts[3]
	const deps = ws.deployments.filter((d) => d.svc === s.id)
	const last = ws.deployments.find((d) => d.id === s.lastDeploy)
	const issue = ws.issues.find((i) => i.target === s.id)
	const approval = issue?.approval
	const memPct = Math.round((s.memMb / s.memLimitMb) * 100)
	const failing = (Object.entries(s.backup) as [string, string][]).filter(([, v]) => v === 'fail').map(([k]) => ({ db: 'Database', files: 'Uploads', settings: 'Settings' })[k])
	const running = deps.find((d) => d.status === 'building')

	let tone: Tone = svcTone(s.status)
	let word = { healthy: 'Healthy', degraded: 'Degraded', failed: 'Failed', sleeping: 'Sleeping', stopped: 'Stopped', deploying: 'Deploying' }[s.status]
	let sentence
	if (s.status === 'degraded')
		sentence = (
			<>
				Responding slowly. 95% of requests finish within {((s.p95 ?? 0) / 1000).toFixed(1)} s (normally 0.4 s) and {s.errRate}% fail. CPU is at its {s.cpuLimit}-core limit and memory at {memPct}%.
				{approval && (
					<>
						{' '}
						A fix is waiting for your approval: <A to={`#/assistant?approval=${approval}`}>review it</A>.
					</>
				)}
			</>
		)
	else if (s.status === 'sleeping') sentence = <>Sleeping to save resources. It wakes up automatically on the next visit, in about 4 seconds.</>
	else if (s.status === 'stopped') sentence = <>Stopped. Visitors see an error page until you start it again. Its data and settings are kept.</>
	else if (s.status === 'failed') sentence = <>Not running. The last start failed its health check. See Logs for the reason.</>
	else if (issue) {
		tone = issue.sev === 'outage' ? 'err' : 'warn'
		word = issue.kind
		sentence = (
			<>
				Running normally, but {issue.title.charAt(0).toLowerCase() + issue.title.slice(1)}.{' '}
				{tab !== 'overview' && <A to={`#/service/${s.id}`}>See what to do</A>}
			</>
		)
	} else
		sentence = (
			<>
				Healthy. {s.p95 ? `95% of requests finish within ${s.p95} ms, ` : ''}
				{s.errRate ? `${s.errRate}% errors, ` : 'no errors, '}up {s.uptime30}% over 30 days.
			</>
		)
	if (sched && !fresh) {
		tone = lastRun?.outcome === 'failed' ? 'err' : lastRun?.outcome === 'timed out' ? 'warn' : 'ok'
		word = 'Scheduled'
		sentence = (
			<>
				Runs {sched.words} (<span className="font-mono">{sched.cron}</span>), in the server's time zone. It is not kept running: it starts for each run and stops when the command exits.
				{lastRun && (
					<>
						{' '}
						Last run {lastRun.started}: <A to={`#/service/${s.id}?tab=runs`}>{lastRun.outcome}</A>.
					</>
				)}
			</>
		)
	}
	if (fresh) {
		tone = 'idle'
		word = 'Not deployed yet'
		sentence = <>Made by an import or an environment copy. Nothing runs until its first deploy; its settings are staged below.</>
	}
	if (running) {
		if (s.status !== 'degraded') {
			tone = 'run'
			word = 'Deploying'
		}
		sentence = (
			<>
				{sentence} Deploying "{running.msg}" now: <A to={`#/service/${s.id}?tab=deployments&dep=${running.id}`}>stage {(running.stage ?? 0) + 1} of 6</A>.
			</>
		)
	}

	const setStatus = (st: Service['status'], what: string) =>
		update((w) => {
			const x = w.services.find((y) => y.id === s.id)
			if (x) x.status = st
			logActivity(w, what, s.name)
		})

	const menu: ([icon: string, label: string, run: () => void] | null)[] = [
		['ph-rocket-launch', 'Deploy a tag', () => setDeploy('tag')],
		...(canPromote ? [['ph-arrow-up-right', `Promote to ${prodEnv}`, () => setPromote(true)] as [string, string, () => void]] : []),
		['ph-arrows-clockwise', 'Redeploy current version', () => setAction(deploySpec(s, update, { title: `Redeploy ${s.name}`, msg: last?.msg ?? 'Redeploy current version', via: 'Redeploy' }))],
		['ph-broom', 'Rebuild without cache', () => setAction(deploySpec(s, update, { title: `Rebuild ${s.name} without cache`, msg: last?.msg ?? 'Rebuild without cache', via: 'Rebuild (no cache)', nocache: true }))],
		[
			'ph-arrow-clockwise',
			'Restart (no rebuild)',
			() =>
				setAction({
					title: `Restart ${s.name}?`,
					desc: 'The same image starts again. No rebuild, no settings change.',
					bullets: [(s.replicas ?? 1) > 1 ? 'One replica at a time, so it stays up' : 'About 5 seconds of downtime with 1 replica', 'Queued work in workers is finished first'],
					steps: ['Draining connections', `Restarting ${s.name}-1`, ...((s.replicas ?? 1) > 1 ? [`Restarting ${s.name}-2`] : []), 'Health check passed'],
					confirm: 'Restart',
					icon: 'ph-arrow-clockwise',
					onDone: () => {
						setStatus(s.status === 'stopped' || s.status === 'failed' ? 'healthy' : s.status, 'restarted the service')
						toast.success(`${s.name} restarted.`)
					},
				}),
		],
		s.status === 'sleeping' || s.status === 'stopped'
			? [
					'ph-play',
					s.status === 'sleeping' ? 'Wake up now' : 'Start',
					() =>
						setAction({
							title: s.status === 'sleeping' ? `Wake ${s.name} up?` : `Start ${s.name}?`,
							steps: ['Starting container', 'Health check passed'],
							confirm: 'Start',
							icon: 'ph-play',
							onDone: () => {
								setStatus('healthy', 'started the service')
								toast.success(`${s.name} is running.`)
							},
						}),
				]
			: [
					'ph-moon',
					'Put to sleep',
					() =>
						setAction({
							title: `Put ${s.name} to sleep?`,
							desc: 'It stops using CPU and memory and wakes up on the next visit, in about 4 seconds.',
							steps: ['Waiting for open requests to finish', 'Stopping containers', 'Wake-up proxy is listening'],
							confirm: 'Put to sleep',
							icon: 'ph-moon',
							onDone: () => {
								setStatus('sleeping', 'put the service to sleep')
								toast.success(`${s.name} is sleeping.`)
							},
						}),
				],
		s.status !== 'stopped'
			? [
					'ph-stop',
					'Stop',
					() =>
						setAction({
							title: `Stop ${s.name}?`,
							desc: 'Visitors see an error page until you start it again. Data, volumes and settings are kept.',
							steps: ['Waiting for open requests to finish', 'Stopping containers', ...(s.workers ?? []).map((w) => `Stopping worker ${w.name}`)],
							confirm: 'Stop service',
							destructive: true,
							icon: 'ph-stop',
							onDone: () => {
								setStatus('stopped', 'stopped the service')
								toast(`${s.name} is stopped.`)
							},
						}),
				]
			: null,
		null,
		[
			'ph-copy',
			'Clone to another environment',
			() => {
				const p = ws.projects.find((x) => x.id === s.project)
				const targets = (p?.envs ?? []).filter((e) => e !== s.env)
				setAction({
					title: `Clone ${s.name}`,
					desc: 'Copies its settings and, if you choose, its volume data. The original is not touched.',
					body: targets.length ? (
						<Pick className="w-full" label="Target environment" options={targets} />
					) : (
						<p className="text-[13px] text-muted-foreground">This project has only one environment. The copy goes into a new one called staging.</p>
					),
					steps: ['Copying settings and variables', 'Copying volume data', 'Starting the copy', 'Health check passed'],
					confirm: 'Clone',
					icon: 'ph-copy',
					onDone: () => toast.success(`Cloned ${s.name}. Open it from the project page.`),
				})
			},
		],
		[
			'ph-arrows-left-right',
			'Move to another server',
			() =>
				setAction({
					title: `Move ${s.name} to another server`,
					desc: 'Copies volumes, then switches. Downtime under a minute.',
					body: <Pick className="w-full" label="Target server" options={ws.servers.filter((x) => x.id !== s.server && x.role !== 'Builds').map((x) => x.name)} />,
					steps: ['Copying volumes', 'Starting on the new server', 'Health check passed', 'Switching traffic', `Removing the old copy from ${s.server}`],
					confirm: 'Move',
					icon: 'ph-arrows-left-right',
					onDone: () => toast.success(`${s.name} moved. Its address did not change.`),
				}),
		],
		['ph-export', 'Export as compose file', () => toast(`Downloaded ${s.name}.compose.yaml with secrets left out.`)],
	]

	const src =
		s.source?.type === 'git' ? (
			<span className="inline-flex items-center gap-1">
				<Icon name="ph-github-logo" className="size-3.5" /> {s.source.repo} <span className="text-muted-foreground">@</span> {s.source.branch}
			</span>
		) : (
			<span className="inline-flex items-center gap-1">
				<Icon name="ph-cube" className="size-3.5" /> <span className="font-mono text-[12px]">{s.source?.image}</span>
			</span>
		)

	return (
		<>
			<PageHeader
				crumb={
					<>
						{s.title}. {typeLabel(s)}, built with {s.builder}
					</>
				}
				title={
					<span className="flex flex-wrap items-center gap-2.5">
						<SvcIcon s={s} size="lg" />
						{s.name}
						<Tag>{s.env}</Tag>
					</span>
				}
				status={{ tone, word, sentence }}
				actions={
					<>
						<Button variant="outline" size="sm" onClick={() => toast(`Opens https://${s.url} in a new tab.`)}>
							<ArrowUpRightIcon data-icon="inline-start" />
							Open
						</Button>
						<Button variant="outline" size="sm" onClick={() => go(`#/service/${s.id}?tab=terminal`)}>
							<SquareTerminalIcon data-icon="inline-start" />
							Terminal
						</Button>
						<div className="inline-flex">
							<Button size="sm" className="rounded-r-none" onClick={() => setDeploy('latest')}>
								<RocketIcon data-icon="inline-start" />
								Deploy
							</Button>
							<DropdownMenu>
								<DropdownMenuTrigger render={<Button size="icon-sm" className="rounded-l-none border-l border-primary-foreground/20" aria-label="More deploy actions" />}>
									<ChevronDownIcon />
								</DropdownMenuTrigger>
								<DropdownMenuContent align="end" className="w-60">
									{menu.map((m, i) =>
										m ? (
											<DropdownMenuItem key={m[1]} onClick={m[2]} variant={m[1] === 'Stop' ? 'destructive' : 'default'}>
												<Icon name={m[0]} />
												{m[1]}
											</DropdownMenuItem>
										) : (
											i > 0 && <DropdownMenuSeparator key={`sep${i}`} />
										),
									)}
								</DropdownMenuContent>
							</DropdownMenu>
						</div>
					</>
				}
			/>

			<Facts
				items={[
					[
						'Address',
						<>
							<span className="font-mono text-[12px]">{s.url}</span>
							{s.urls && s.urls.length > 1 && <span className="text-muted-foreground"> +{s.urls.length - 1}</span>}
						</>,
						s.urls?.join(', '),
					],
					['Source', src],
					[
						'Server',
						<>
							<A to={`#/server/${s.server}`}>{s.server}</A> <span className="text-muted-foreground">× {s.replicas ?? 1}</span>
						</>,
					],
					[
						'Last deploy',
						last ? (
							<span className="inline-flex items-center gap-1.5">
								<DepStatus status={last.status} /> <span className="text-muted-foreground">{last.started}</span>
							</span>
						) : (
							<span className="text-muted-foreground">n/a</span>
						),
					],
					['Resources', `${s.cpuLimit} CPU, ${memLabel(s.memLimitMb)}`],
					['Backups', cfg(s).policy === NONE ? <Status tone="warn">Not backed up</Status> : failing.length ? <Status tone="err">{failing.join(', ')} failing</Status> : <Status tone="ok">All covered</Status>],
				]}
			/>

			<StagedBar services={[s]} className="mt-5 mb-0" />

			<Tabs value={tab} onValueChange={(v) => go(`#/service/${s.id}?tab=${v}`)} className="mt-5 mb-5">
				<TabsList variant="line" className="w-full justify-start overflow-x-auto border-b">
					{tabs.map(([k, l, ic]) => (
						<TabsTrigger key={k} value={k} className="flex-none">
							<Icon name={ic} />
							{l}
							{k === 'deployments' && <span className="rounded bg-muted px-1 text-[11px]">{deps.length}</span>}
						</TabsTrigger>
					))}
				</TabsList>
			</Tabs>

			{tab === 'overview' && <OverviewTab s={s} />}
			{tab === 'deployments' && <DeploymentsTab s={s} depId={depId} onDeploy={() => setDeploy('latest')} />}
			{tab === 'runs' && <RunsTab s={s} />}
			{tab === 'logs' && <LogsTab s={s} />}
			{tab === 'metrics' && <MetricsTab s={s} />}
			{tab === 'terminal' && <TerminalTab s={s} />}
			{tab === 'backups' && <BackupsTab s={s} />}
			{tab === 'settings' && <SettingsTab s={s} />}

			<ActionDialog spec={action} onClose={() => setAction(null)} />
			<DeployDialog key={deploy === 'tag' ? 'tag' : 'latest'} open={deploy !== 'no'} onClose={() => setDeploy('no')} targets={[s]} tagFirst={deploy === 'tag'} />
			{canPromote && <PromoteDialog s={s} open={promote} onClose={() => setPromote(false)} to={prodEnv} />}
		</>
	)
}
