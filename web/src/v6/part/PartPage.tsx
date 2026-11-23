// One part of an app, v6 (redesign/v6 apps.js, an app's tabs): its name and
// state, its state in a sentence, its facts in a line, Open and the Deploy
// split button (Deploy, Deploy a tag, Roll back, Promote), the changes waiting
// to deploy, then its tabs: Overview, Metrics, Deployments, Scheduled runs (a
// scheduled part), Logs, Backups and Settings. Settings lists its sections
// beside them. Viewers see no deploy or settings controls and no logs.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
	ArrowUpRightIcon,
	BoxIcon,
	ChevronDownIcon,
	RocketIcon,
	SendIcon,
	TagIcon,
	Undo2Icon,
} from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { locate, projectsQuery, serviceQuery, stagedQuery } from '@/api/apps'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { ago } from '@/lib/format'
import { ServiceBackups } from '@/routes/backups/ServiceBackups'
import { DeployDialog, PromoteDialog, RollbackDialog } from '@/routes/services/DeployDialog'
import { DeploymentsTab } from '@/routes/services/DeploymentsTab'
import { LogsTab } from '@/routes/services/LogsTab'
import { MetricsTab } from '@/routes/services/MetricsTab'
import { OverviewTab } from '@/routes/services/OverviewTab'
import {
	addressesQuery,
	DEP_STATUS,
	type Deployment,
	type DeployUnit,
	deploymentsQuery,
	isScheduled,
	serviceStatus,
} from '@/routes/services/queries'
import { RunsTab } from '@/routes/services/RunsTab'
import { SettingsTab, type SetupSection } from '@/routes/services/SettingsTab'
import { StagedBar } from '@/routes/services/StagedBar'
import { visibleSections } from '@/shell/things'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import type { DotTone } from '../dot'
import { Empty } from '../empty'
import { Go } from '../link'
import { StateWord } from '../state'
import { Tabs } from '../tabs'
import { Tag } from '../tag'

/** A part page tab. */
export type ServiceTab = 'overview' | 'metrics' | 'deployments' | 'logs' | 'settings' | 'runs' | 'backups'

/** The old tones the services queries still speak, as v6's. */
const DOT: Record<string, DotTone> = { ok: 'ok', warn: 'warn', err: 'err', run: 'run', idle: 'off' }
const dot = (t: string): DotTone => DOT[t] ?? 'off'

/** Settings' sections, beside the section shown. */
function SetupList({ ws, id, section }: { ws: string; id: string; section: SetupSection }) {
	const w = useCurrentWorkspace()
	const items = visibleSections('service', { role: w.role }).find((g) => g.label === 'Setup')?.items ?? []
	return (
		<nav
			aria-label="Settings"
			className="flex shrink-0 gap-1 overflow-x-auto max-lg:border-b max-lg:border-line max-lg:pb-2 lg:sticky lg:top-3 lg:grid lg:w-52 lg:content-start lg:gap-0.5 lg:self-start"
		>
			{items.map((s) => (
				<Go
					key={s.id}
					href={`/w/${ws}/services/${id}/${s.id}`}
					aria-current={s.id === section ? 'page' : undefined}
					className="flex h-8 shrink-0 items-center rounded-lg px-2.5 text-ui whitespace-nowrap text-ink-2 hover:bg-fill-2 hover:text-ink current:bg-fill-2 current:font-medium current:text-ink"
				>
					{s.label}
				</Go>
			))}
		</nav>
	)
}

/** One part. */
export function ServicePage({
	id,
	tab,
	setup = 'source',
}: {
	id: string
	tab: ServiceTab
	setup?: SetupSection
}) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const service = useQuery(serviceQuery(w.id, id))
	const projects = useQuery(projectsQuery(w.id))
	const deps = useQuery(deploymentsQuery(w.id, id))
	const addresses = useQuery(addressesQuery(w.id, id))
	const envId = service.data?.environmentId ?? ''
	const staged = useQuery({ ...stagedQuery(w.id, envId), enabled: !!envId && atLeast(w.role, 'developer') })
	const [deploy, setDeploy] = useState<'no' | 'current' | 'tag'>('no')
	const [rollback, setRollback] = useState<Deployment | null>(null)
	const [promote, setPromote] = useState(false)

	if (service.isPending)
		return (
			<div className="mx-auto max-w-270 py-3">
				<p role="status" className="text-ink-2">
					Looking at this part…
				</p>
			</div>
		)
	if (service.isError) {
		const gone = service.error instanceof ApiError && service.error.status === 404
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">Service</h1>
				<div className="mt-7">
					{gone ? (
						<Empty
							title="Service not found"
							text="It may belong to another workspace or a project you cannot see, or it was deleted."
							action={
								<Button
									size="sm"
									variant="outline"
									onClick={() => navigate({ to: '/w/$ws/projects', params: { ws: w.id } })}
								>
									Projects
								</Button>
							}
						/>
					) : (
						<div className="grid justify-items-start gap-3">
							<FormError>{service.error.message}</FormError>
							<Button size="sm" variant="outline" onClick={() => service.refetch()}>
								Try again
							</Button>
						</div>
					)}
				</div>
			</div>
		)
	}

	const s = service.data
	if (s.kind === 'database')
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">{s.name}</h1>
				<div className="mt-7">
					<Empty
						title={`${s.name} is a database`}
						text="Databases have their own page with connections, backups and upgrades."
						action={
							<Button
								size="sm"
								onClick={() => navigate({ to: '/w/$ws/databases/$id', params: { ws: w.id, id: s.id } })}
							>
								Open database page
							</Button>
						}
					/>
				</div>
			</div>
		)

	const can = atLeast(w.role, 'developer')
	const loc = locate(projects.data, id)
	const env = loc?.environment
	const others = loc?.project.environments.filter((e) => e.id !== s.environmentId) ?? []
	const list = deps.data ?? []
	const running = list.find((d) => d.status === 'running' || d.status === 'queued')
	const last = list[0]
	const succeeded = list.filter((d) => d.status === 'succeeded')
	const previous = succeeded[1]
	const scheduled = isScheduled(s)
	const unit: DeployUnit = s.groupId
		? { kind: 'groups', id: s.groupId, name: `${s.name} and its deploy group` }
		: { kind: 'services', id: s.id, name: s.name }
	const mine = (staged.data ?? []).filter((c) => c.serviceId === s.id)
	const base = `/w/${w.id}/services/${id}`

	let [tone, word] = serviceStatus(s, !!running)
	let sentence: ReactNode
	if (running)
		sentence = (
			<>
				Deploying {running.tag || s.tag} now. If anything fails, the version running now keeps serving.{' '}
				{tab !== 'deployments' && (
					<Go href={`${base}/deployments`} className="font-medium underline underline-offset-2">
						See its progress
					</Go>
				)}
			</>
		)
	else if (s.status === 'new')
		sentence = <>Nothing runs until its first deploy. Its settings wait as staged changes until then.</>
	else if (last?.status === 'failed') {
		tone = 'warn'
		word = 'Last deploy failed'
		sentence = (
			<>
				The deploy of {last.tag} failed{last.failedStep ? ` at ${last.failedStep}` : ''}
				{last.reason ? `: ${last.reason}` : '.'} The version before it keeps running.
			</>
		)
	} else if (scheduled)
		sentence = (
			<>
				Runs on the schedule <span className="font-mono">{s.settings.schedule}</span>, in the server's time
				zone. It is not kept running: it starts for each run and stops when the command exits.
			</>
		)
	else
		sentence = (
			<>
				Running {s.tag} with {s.settings.replicas} cop{s.settings.replicas === 1 ? 'y' : 'ies'}.
			</>
		)

	const toDeployments = () => navigate({ href: `${base}/deployments` })
	const open = addresses.data?.find((a) => a.kind === 'own') ?? addresses.data?.[0]
	const lastTone = last ? DEP_STATUS[last.status] : undefined

	const menu: [icon: ReactNode, label: string, run: () => void][] = [
		[<TagIcon key="t" />, 'Deploy a tag', () => setDeploy('tag')],
	]
	if (previous)
		menu.push([<Undo2Icon key="r" />, `Roll back to ${previous.tag}`, () => setRollback(previous)])
	if (others.length)
		menu.push([<SendIcon key="p" />, 'Promote to another environment', () => setPromote(true)])

	// The tabs: the part's own sections the person may open, then Settings.
	const own = visibleSections('service', { role: w.role }, { scheduled })[0]?.items ?? []
	const tabs: [string, string, boolean][] = own.map((t) => [t.label, `${base}/${t.id}`, t.id === tab])
	if (can) tabs.push(['Settings', `${base}/source`, tab === 'settings'])

	return (
		<div className="mx-auto max-w-270 py-3">
			{loc && (
				<Go
					href={`/w/${w.id}/projects/${loc.project.id}`}
					className="mb-3 inline-flex text-ui text-ink-3 hover:text-ink"
				>
					{loc.project.name}
				</Go>
			)}
			<header className="flex flex-wrap items-start justify-between gap-4">
				<div className="flex min-w-0 items-start gap-3.5">
					<span
						className="grid size-11.5 shrink-0 place-items-center rounded-xl bg-sunken text-ink-2"
						aria-hidden="true"
					>
						<BoxIcon className="size-5" />
					</span>
					<div className="min-w-0">
						<div className="flex flex-wrap items-center gap-2.5">
							<h1 className="min-w-0 text-title font-semibold tracking-tight break-all">{s.name}</h1>
							<StateWord tone={dot(tone)} className="text-ui">
								{word}
							</StateWord>
							{env && <Tag>{env.name}</Tag>}
						</div>
						<p className="mt-1 max-w-170 text-ink-2">{sentence}</p>
						<p className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-note text-ink-3">
							<span className="font-mono break-all" title={`${s.image}:${s.tag}`}>
								{s.image}:{s.tag}
							</span>
							{env && (
								<span>
									On{' '}
									<Go href={`/w/${w.id}/servers/${env.serverId}`} className="text-ink-2 hover:underline">
										{env.serverName}
									</Go>
								</span>
							)}
							<span>
								{scheduled ? (
									<>
										Schedule <span className="font-mono">{s.settings.schedule}</span>
									</>
								) : (
									`${s.settings.replicas} cop${s.settings.replicas === 1 ? 'y' : 'ies'}`
								)}
							</span>
							<span>{s.settings.port ? `Port ${s.settings.port}` : 'No port'}</span>
							<span className="inline-flex items-center gap-1.5">
								Last deploy{' '}
								{last && lastTone ? (
									<>
										<StateWord tone={dot(lastTone[0])}>{lastTone[1]}</StateWord>
										{ago(last.createdAt)}
									</>
								) : (
									'never'
								)}
							</span>
						</p>
					</div>
				</div>
				<div className="flex flex-wrap items-center gap-2">
					{open && (
						<Button
							variant="outline"
							size="sm"
							nativeButton={false}
							render={<a href={`https://${open.host}`} target="_blank" rel="noreferrer" />}
						>
							<ArrowUpRightIcon data-icon="inline-start" />
							Open
						</Button>
					)}
					{can && (
						<div className="inline-flex">
							<Button size="sm" className="rounded-r-none" onClick={() => setDeploy('current')}>
								<RocketIcon data-icon="inline-start" />
								Deploy
							</Button>
							<DropdownMenu>
								<DropdownMenuTrigger
									render={
										<Button
											size="icon-sm"
											className="rounded-l-none border-l border-line-strong"
											aria-label="More deploy actions"
										/>
									}
								>
									<ChevronDownIcon />
								</DropdownMenuTrigger>
								<DropdownMenuContent align="end" className="w-64">
									{menu.map(([icon, label, run]) => (
										<DropdownMenuItem key={label} onClick={run}>
											{icon}
											{label}
										</DropdownMenuItem>
									))}
								</DropdownMenuContent>
							</DropdownMenu>
						</div>
					)}
				</div>
			</header>

			<Tabs label={s.name} tabs={tabs} />

			<div className="mt-5">
				<StagedBar envId={s.environmentId} serviceId={s.id} />
			</div>

			<div className="mt-7">
				{tab === 'overview' && <OverviewTab s={s} />}
				{tab === 'metrics' && <MetricsTab s={s} />}
				{tab === 'deployments' && <DeploymentsTab s={s} onDeploy={() => setDeploy('current')} />}
				{tab === 'runs' && <RunsTab s={s} />}
				{tab === 'backups' && <ServiceBackups id={s.id} name={s.name} kind={s.kind} />}
				{tab === 'logs' &&
					(can ? (
						<LogsTab s={s} />
					) : (
						<Empty
							title="Viewers cannot read an app's output"
							text="It can contain personal data or secrets the app prints. Ask an admin to make you a developer."
						/>
					))}
				{tab === 'settings' &&
					(can ? (
						<div className="flex flex-col gap-6 lg:flex-row lg:gap-10">
							<SetupList ws={w.id} id={s.id} section={setup} />
							<div className="min-w-0 flex-1">
								<SettingsTab s={s} section={setup} />
							</div>
						</div>
					) : (
						<Empty
							title="Only developers and above change settings"
							text="You can see this service's status, deployments and runs. Ask an admin for the developer role to change it."
						/>
					))}
			</div>

			{can && (
				<>
					<DeployDialog
						open={deploy !== 'no'}
						onOpenChange={(o) => !o && setDeploy('no')}
						units={[unit]}
						staged={mine}
						tagFirst={deploy === 'tag'}
						currentTag={s.tag}
						onDeployed={toDeployments}
					/>
					<RollbackDialog
						deployment={rollback}
						serviceName={s.name}
						onOpenChange={(o) => !o && setRollback(null)}
						onDone={toDeployments}
					/>
					{others.length > 0 && env && (
						<PromoteDialog
							open={promote}
							onOpenChange={setPromote}
							serviceId={s.id}
							serviceName={s.name}
							from={env.name}
							targets={others}
						/>
					)}
				</>
			)}
		</div>
	)
}
