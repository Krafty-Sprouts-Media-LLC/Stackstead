// Home, in the redesign's order (redesign/v3/index.html), with only what
// Phases 1 to 3 have: a greeting and one sentence; the numbers; what needs
// attention beside the running deployment's steps; your projects; servers
// with their meters; recent deployments. Approvals, traffic and backups join
// with their phases. A workspace with no server and no project gets the
// first-run guide instead of everything after the numbers.
import { useQueries, useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { alertCountQuery, alertsQuery } from '@/api/alerts'
import { projectsQuery, stagedQuery, type WorkspaceDeployment, workspaceDeploymentsQuery } from '@/api/apps'
import { coverageQuery } from '@/api/backups'
import { Dot, Issue, Issues, Numbers, PageTitle, Panel, Status, type Tone } from '@/components/kit'
import { ago } from '@/lib/format'
import { HrefLink } from '@/shell/thing-nav'
import { useCurrentWorkspace } from '@/workspace'
import { STEP_LABEL, stepsQuery } from './deployments/model'
import { attention, type Waiting } from './home/attention'
import { FirstRun } from './home/FirstRun'
import { serviceTone } from './projects/queries'
import { ServerStatus, UsageCell } from './servers/parts'
import { serversQuery } from './servers/queries'

function greeting(hour = new Date().getHours()) {
	return hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening'
}

const DEP: Record<WorkspaceDeployment['status'], [Tone, string]> = {
	queued: ['idle', 'Queued'],
	running: ['run', 'Running'],
	waiting: ['warn', 'Waiting'],
	succeeded: ['ok', 'Live'],
	failed: ['err', 'Failed'],
	cancelled: ['idle', 'Cancelled'],
}

/** A block that could not be read says so, never "nothing". */
function Unread({ what, error }: { what: string; error: Error }) {
	return (
		<p className="px-5 py-4 text-ink-2">
			The {what} could not be read. {error.message}
		</p>
	)
}

const sameDay = (iso: string, now = new Date()) => new Date(iso).toDateString() === now.toDateString()

/** The running deployment's steps, beside what needs attention. */
function DeployingNow({ ws, d }: { ws: string; d: WorkspaceDeployment }) {
	const steps = useQuery(stepsQuery(ws, d.id, true))
	return (
		<Panel
			title="Deploying now"
			actions={
				<HrefLink href={`/w/${ws}/deployments/${d.id}`} className="pr-2 text-[13px] font-medium text-ink-2">
					Open pipeline
				</HrefLink>
			}
			pad={false}
		>
			<div className="px-5 pt-4 pb-2">
				<b className="font-semibold">{d.serviceNames.join(', ')}</b>
				{d.commitMessage && <span className="text-ink-2"> · {d.commitMessage}</span>}
				<p className="text-[12.5px] text-ink-3">
					{[d.commit.slice(0, 7), d.startedBy && `by ${d.startedBy}`, `started ${ago(d.createdAt)}`]
						.filter(Boolean)
						.join(', ')}
				</p>
			</div>
			<ul className="px-5 pb-4">
				{(steps.data ?? []).map((s) => (
					<li key={s.key} className="flex items-center gap-2 py-1 text-[13.5px]">
						<Dot
							tone={
								s.state === 'succeeded'
									? 'ok'
									: s.state === 'running'
										? 'run'
										: s.state === 'failed'
											? 'err'
											: 'idle'
							}
						/>
						<span className="flex-1">{STEP_LABEL[s.key.split(':')[0]] ?? s.key}</span>
						<span className="text-[12.5px] text-ink-3">{s.state === 'succeeded' ? 'done' : s.state}</span>
					</li>
				))}
			</ul>
		</Panel>
	)
}

/** The workspace's Home. */
export function HomePage() {
	const w = useCurrentWorkspace()
	const servers = useQuery(serversQuery(w.id))
	const projects = useQuery(projectsQuery(w.id))
	const recent = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const coverage = useQuery(coverageQuery(w.id))
	const open = useQuery(alertsQuery(w.id))
	const count = useQuery(alertCountQuery(w.id))
	const envs = (projects.data ?? []).flatMap((p) =>
		p.environments.map((e) => ({ env: e, where: `${p.name} · ${e.name}`, projectId: p.id })),
	)
	const staged = useQueries({ queries: envs.map((e) => stagedQuery(w.id, e.env.id)) })
	const waiting: Waiting[] = envs.map((e, i) => ({
		envId: e.env.id,
		where: e.where,
		projectId: e.projectId,
		count: staged[i]?.data?.length ?? 0,
	}))
	const deps = recent.data ?? []
	const items = attention(servers.data ?? [], deps, waiting, coverage.data ?? [], open.data ?? [], count.data)
	const services = (projects.data ?? []).flatMap((p) => p.environments.flatMap((e) => e.services))
	const healthy = services.filter((s) => serviceTone(s.status)[0] === 'ok').length
	const online = (servers.data ?? []).filter((s) => s.status === 'online').length
	const backedUp = (coverage.data ?? []).filter((c) => c.kind !== 'platform')
	const today = deps.filter((d) => sameDay(d.createdAt))
	const running = deps.filter((d) => d.status === 'running')
	const empty = servers.data?.length === 0 && projects.data?.length === 0
	// What needs attention is only "nothing" when every source answered.
	const unread = [
		servers.isError && 'the servers',
		recent.isError && 'the deployments',
		projects.isError && 'the projects',
		staged.some((s) => s.isError) && 'the changes waiting',
		coverage.isError && 'the backups',
		open.isError && 'the alerts',
	].filter((x): x is string => !!x)
	const looking =
		servers.isPending || recent.isPending || projects.isPending || staged.some((s) => s.isPending)
	const unreadNote =
		unread.length > 0
			? `What needs attention could not all be read: ${unread.join(', ')} did not answer, so something may be missing here.`
			: undefined

	const sentence: ReactNode = empty
		? 'Nothing runs here yet. Three steps below get your first service live.'
		: [
				services.length > 0 && `${healthy} of ${services.length} services are healthy.`,
				items.length > 0
					? `${items.length} ${items.length === 1 ? 'thing needs' : 'things need'} you.`
					: unread.length || looking
						? ''
						: 'Nothing needs you.',
			]
				.filter(Boolean)
				.join(' ')

	const go = (href: string, label: string) => (
		<HrefLink
			href={`/w/${w.id}${href}`}
			className="rounded-lg border bg-surface px-3 py-1.5 text-[13px] font-medium whitespace-nowrap"
		>
			{label}
		</HrefLink>
	)

	return (
		<>
			<PageTitle
				kind="house"
				title={greeting()}
				state={items.length ? { tone: 'warn', label: `${items.length} need attention` } : undefined}
				sentence={sentence}
			/>
			<div className="grid gap-5">
				<Numbers
					items={[
						{
							label: 'Services healthy',
							value: `${healthy} / ${services.length}`,
							note: projects.isError
								? 'Could not be read'
								: services.length
									? `${services.length - healthy} not running well`
									: 'None yet',
						},
						{
							label: 'Deploys today',
							value: today.length,
							note: recent.isError
								? 'Could not be read'
								: `${today.filter((d) => d.status === 'running').length} running, ${today.filter((d) => d.status === 'failed').length} failed`,
						},
						{
							label: 'Servers',
							value: `${online} of ${servers.data?.length ?? 0} online`,
							tone: servers.data && online < servers.data.length ? 'warn' : undefined,
							note: servers.isError ? 'Could not be read' : undefined,
						},
						{ label: 'Projects', value: projects.data?.length ?? 0, note: `${services.length} services` },
						...(backedUp.length
							? [
									{
										label: 'Backups',
										value: `${backedUp.filter((c) => c.state === 'covered').length} of ${backedUp.length} covered`,
										tone: backedUp.some((c) => c.state === 'late' || c.state === 'failing')
											? ('err' as const)
											: undefined,
									},
								]
							: []),
					]}
				/>

				{empty ? (
					<FirstRun
						ws={w.id}
						role={w.role}
						hasServer={false}
						hasProject={false}
						hasDeploy={deps.length > 0}
					/>
				) : (
					<>
						{/* The guide stays until the first app is added (#414). */}
						{projects.data?.length === 0 && (
							<FirstRun ws={w.id} role={w.role} hasServer hasProject={false} hasDeploy={deps.length > 0} />
						)}
						<div
							className={
								running.length
									? 'grid items-start gap-5 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]'
									: 'grid gap-5'
							}
						>
							{items.length ? (
								<div className="grid gap-2">
									{unreadNote && <p className="text-[13px] text-warn-ink">{unreadNote}</p>}
									<Issues>
										{items.slice(0, 5).map((i) => (
											<Issue
												key={i.key}
												tone={i.tone}
												icon={i.icon}
												title={i.title}
												body={i.body}
												action={go(i.href, i.action)}
											/>
										))}
									</Issues>
								</div>
							) : (
								<Panel title="Needs attention">
									<p className="text-ink-2">
										{unreadNote ??
											(looking
												? 'Looking at the servers, the deployments and the changes waiting…'
												: 'Nothing needs you. Servers report, the latest deploys went live, and nothing waits to deploy.')}
									</p>
								</Panel>
							)}
							{running[0] && <DeployingNow ws={w.id} d={running[0]} />}
						</div>

						<Panel
							title="Your projects"
							note={`${projects.data?.length ?? 0} projects, ${services.length} services`}
							actions={go('/projects', 'All projects')}
							pad={false}
						>
							{projects.isError ? (
								<Unread what="projects" error={projects.error} />
							) : projects.data?.length === 0 ? (
								<p className="px-5 py-4 text-ink-2">
									No projects yet. A project holds the services that work together.
								</p>
							) : (
								<ul className="divide-y">
									{(projects.data ?? []).map((p) => (
										<li
											key={p.id}
											className="grid gap-2 px-5 py-3 md:grid-cols-[minmax(0,14rem)_minmax(0,1fr)_auto]"
										>
											<HrefLink
												href={`/w/${w.id}/projects/${p.id}`}
												className="truncate font-semibold"
												title={p.name}
											>
												{p.name}
											</HrefLink>
											<div className="flex flex-wrap gap-1.5">
												{p.environments.flatMap((e) =>
													e.services.map((s) => (
														<HrefLink
															key={s.id}
															href={`/w/${w.id}/${s.kind === 'database' ? 'databases' : 'services'}/${s.id}`}
															className="inline-flex max-w-[16rem] items-center gap-1.5 rounded-md border bg-surface px-2 py-0.5 text-[12.5px]"
															title={s.name}
														>
															<Dot tone={serviceTone(s.status)[0]} />
															<span className="truncate">{s.name}</span>
														</HrefLink>
													)),
												)}
											</div>
											<span className="text-[12.5px] text-ink-3">
												{[...new Set(p.environments.map((e) => e.serverName))].join(', ')}
											</span>
										</li>
									))}
								</ul>
							)}
						</Panel>

						<Panel title="Servers" actions={go('/servers', 'All servers')} pad={false}>
							{servers.isError ? (
								<Unread what="servers" error={servers.error} />
							) : (
								<ul className="divide-y">
									{(servers.data ?? []).map((s) => (
										<li
											key={s.id}
											className="grid items-center gap-3 px-5 py-2.5 md:grid-cols-[minmax(0,12rem)_minmax(0,1fr)_7rem_7rem_7rem]"
										>
											<HrefLink
												href={`/w/${w.id}/servers/${s.id}`}
												className="truncate font-medium"
												title={s.name}
											>
												{s.name}
											</HrefLink>
											<ServerStatus s={s} />
											<UsageCell s={s} pick="cpu" label="CPU" />
											<UsageCell s={s} pick="mem" warnAt={85} label="memory" />
											<UsageCell s={s} pick="disk" label="disk" />
										</li>
									))}
								</ul>
							)}
						</Panel>

						<Panel title="Recent deployments" actions={go('/deployments', 'Every deployment')} pad={false}>
							{recent.isError ? (
								<Unread what="deployments" error={recent.error} />
							) : deps.length === 0 ? (
								<p className="px-5 py-4 text-ink-2">No deployments yet.</p>
							) : (
								<ul className="divide-y">
									{deps.slice(0, 6).map((d) => (
										<li key={d.id} className="flex items-center gap-3 px-5 py-2.5">
											<HrefLink
												href={`/w/${w.id}/deployments/${d.id}`}
												className="min-w-0 flex-1 truncate font-medium"
												title={d.commitMessage || d.tag}
											>
												{d.serviceNames.join(', ')}
												<span className="font-normal text-ink-2">
													{' '}
													· {d.commitMessage || d.label || d.tag}
												</span>
											</HrefLink>
											<Status tone={DEP[d.status][0]}>{DEP[d.status][1]}</Status>
											<span className="w-20 text-right text-[12.5px] text-ink-3">{ago(d.createdAt)}</span>
										</li>
									))}
								</ul>
							)}
						</Panel>
					</>
				)}
			</div>
		</>
	)
}
