// One service, in the redesign (redesign/v3/service.html): the title row with
// its state and one sentence, the Deploy split button (Deploy, Deploy a tag,
// Rollback, Promote), its facts, the staged-changes bar, then the section the
// address names (overview, deployments, scheduled runs, logs or setup). The
// sections are in the sidebar (shell/things.ts); there are no tabs. Viewers
// see no deploy or setup controls and no logs.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ArrowUpRightIcon, ChevronDownIcon, RocketIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { locate, projectsQuery, serviceQuery, stagedQuery } from '@/api/apps'
import { ApiError } from '@/api/client'
import { FormError } from '@/auth/layout'
import { A, EmptyState, Facts, PageHeader, PageTitle, Status, Tag, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { ago } from '@/lib/format'
import { Icon } from '@/lib/icons'
import { HrefLink } from '@/shell/thing-nav'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { ServiceBackups } from '../backups/ServiceBackups'
import { DeployDialog, PromoteDialog, RollbackDialog } from './DeployDialog'
import { DeploymentsTab } from './DeploymentsTab'
import { LogsTab } from './LogsTab'
import { MetricsTab } from './MetricsTab'
import { OverviewTab } from './OverviewTab'
import {
	addressesQuery,
	DEP_STATUS,
	type Deployment,
	type DeployUnit,
	deploymentsQuery,
	isScheduled,
	serviceStatus,
} from './queries'
import { RunsTab } from './RunsTab'
import { SettingsTab, type SetupSection } from './SettingsTab'
import { StagedBar } from './StagedBar'

/** A service page tab. */
export type ServiceTab = 'overview' | 'metrics' | 'deployments' | 'logs' | 'settings' | 'runs' | 'backups'

/** One service. */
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
			<div className="space-y-3" role="status" aria-label="Loading service">
				<Skeleton className="h-8 w-60" />
				<Skeleton className="h-16 w-full" />
				<Skeleton className="h-40 w-full" />
			</div>
		)
	if (service.isError) {
		const gone = service.error instanceof ApiError && service.error.status === 404
		return (
			<>
				<PageHeader title="Service" />
				{gone ? (
					<EmptyState
						icon="ph-cube"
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
					<div className="space-y-3">
						<FormError>{service.error.message}</FormError>
						<Button size="sm" variant="outline" onClick={() => service.refetch()}>
							Try again
						</Button>
					</div>
				)}
			</>
		)
	}

	const s = service.data
	if (s.kind === 'database')
		return (
			<>
				<PageHeader title={s.name} />
				<EmptyState
					icon="ph-database"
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
			</>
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

	let [tone, word] = serviceStatus(s, !!running)
	let sentence: ReactNode
	if (running)
		sentence = (
			<>
				Deploying {running.tag || s.tag} now. If anything fails, the version running now keeps serving.{' '}
				{tab !== 'deployments' && (
					<HrefLink
						href={`/w/${w.id}/services/${id}/deployments`}
						className="font-medium underline underline-offset-2"
					>
						See its progress
					</HrefLink>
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

	const toDeployments = () => navigate({ href: `/w/${w.id}/services/${id}/deployments` })
	const open = addresses.data?.find((a) => a.kind === 'own') ?? addresses.data?.[0]
	const lastTone: [Tone, string] | undefined = last ? DEP_STATUS[last.status] : undefined

	const menu: [icon: string, label: string, run: () => void][] = [
		['ph-rocket-launch', 'Deploy a tag', () => setDeploy('tag')],
		...(previous
			? [
					['ph-arrow-counter-clockwise', `Roll back to ${previous.tag}`, () => setRollback(previous)] as [
						string,
						string,
						() => void,
					],
				]
			: []),
		...(others.length
			? [
					['ph-arrow-up-right', 'Promote to another environment', () => setPromote(true)] as [
						string,
						string,
						() => void,
					],
				]
			: []),
	]

	return (
		<>
			<PageTitle
				kind="box"
				title={s.name}
				state={{ tone, label: word }}
				sentence={
					<>
						{env && <Tag className="mr-2">{env.name}</Tag>}
						{sentence}
					</>
				}
				actions={
					<>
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
												className="rounded-l-none border-l border-primary-foreground/20"
												aria-label="More deploy actions"
											/>
										}
									>
										<ChevronDownIcon />
									</DropdownMenuTrigger>
									<DropdownMenuContent align="end" className="w-64">
										{menu.map(([icon, label, run]) => (
											<DropdownMenuItem key={label} onClick={run}>
												<Icon name={icon} />
												{label}
											</DropdownMenuItem>
										))}
									</DropdownMenuContent>
								</DropdownMenu>
							</div>
						)}
					</>
				}
			/>

			<Facts
				items={[
					[
						'Image',
						<span key="i" className="font-mono text-[12px]">
							{s.image}:{s.tag}
						</span>,
						`${s.image}:${s.tag}`,
					],
					[
						'Environment',
						env?.name ?? (
							<span key="e" className="text-muted-foreground">
								Loading
							</span>
						),
					],
					[
						'Server',
						env ? (
							<A key="sv" to="/w/$ws/servers/$id" params={{ ws: w.id, id: env.serverId }}>
								{env.serverName}
							</A>
						) : (
							<span key="sv" className="text-muted-foreground">
								Loading
							</span>
						),
					],
					[
						scheduled ? 'Schedule' : 'Copies',
						scheduled ? (
							<span key="sc" className="font-mono text-[12px]">
								{s.settings.schedule}
							</span>
						) : (
							s.settings.replicas
						),
					],
					[
						'Last deploy',
						last && lastTone ? (
							<span key="ld" className="inline-flex items-center gap-1.5">
								<Status tone={lastTone[0]}>{lastTone[1]}</Status>
								<span className="text-muted-foreground">{ago(last.createdAt)}</span>
							</span>
						) : (
							<span key="ld" className="text-muted-foreground">
								Never
							</span>
						),
					],
					[
						'Port',
						s.settings.port ? (
							s.settings.port
						) : (
							<span key="p" className="text-muted-foreground">
								None
							</span>
						),
					],
				]}
			/>

			<div className="mt-5">
				<StagedBar envId={s.environmentId} serviceId={s.id} />
			</div>

			{tab === 'overview' && <OverviewTab s={s} />}
			{tab === 'metrics' && <MetricsTab s={s} />}
			{tab === 'deployments' && <DeploymentsTab s={s} onDeploy={() => setDeploy('current')} />}
			{tab === 'runs' && <RunsTab s={s} />}
			{tab === 'backups' && <ServiceBackups id={s.id} name={s.name} kind={s.kind} />}
			{tab === 'logs' &&
				(can ? (
					<LogsTab s={s} />
				) : (
					<EmptyState
						icon="ph-lock-simple"
						title="Viewers cannot read an app's output"
						text="It can contain personal data or secrets the app prints. Ask an admin to make you a developer."
					/>
				))}
			{tab === 'settings' &&
				(can ? (
					<SettingsTab s={s} section={setup} />
				) : (
					<EmptyState
						icon="ph-lock-simple"
						title="Only developers and above change settings"
						text="You can see this service's status, deployments and runs. Ask an admin for the developer role to change it."
					/>
				))}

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
		</>
	)
}
