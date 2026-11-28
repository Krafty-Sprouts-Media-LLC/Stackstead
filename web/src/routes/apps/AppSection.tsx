// An app's own sections, v6: Variables (shared by its parts) and
// Settings (environments, each environment's branch, renaming and deleting;
// a database part's own settings when one is chosen, ruling 2026-11-24),
// under the same header and tabs as its Overview. The environment shown is
// kept in the address as ?env=<name>. Owners and admins add environments and
// rename the app; only owners delete it (project.delete needs the owner role).
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { appMapQuery } from '@/api/app-map'
import { type Project, projectsQuery, type Service, serviceQuery } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { AddEnvironmentPanel } from '@/routes/apps/AddEnvironment'
import { AppDeployments } from '@/routes/apps/AppDeployments'
import { AppDomains } from '@/routes/apps/AppDomains'
import { AppEnvironments } from '@/routes/apps/AppEnvironments'
import { AppMetrics } from '@/routes/apps/AppMetrics'
import { AppSettingsPane } from '@/routes/apps/AppSettings'
import { AppTop } from '@/routes/apps/AppTop'
import { AppVariables } from '@/routes/apps/AppVariables'
import { EnvironmentBranch } from '@/routes/apps/EnvironmentBranch'
import { PartChoice, partsOf as servicesOf } from '@/routes/apps/PartChoice'
import { ProjectStandard } from '@/routes/apps/ProjectStandard'
import { DeployDialog } from '@/routes/apps/part/DeployDialog'
import { DeploymentsTab } from '@/routes/apps/part/Deployments'
import { LogsTab } from '@/routes/apps/part/Logs'
import { MetricsTab } from '@/routes/apps/part/Metrics'
import { RunsTab } from '@/routes/apps/part/Runs'
import { VariablesSection } from '@/routes/apps/part/settings/Variables'
import { TerminalTab } from '@/routes/apps/part/Terminal'
import { SharedVariables } from '@/routes/apps/SharedVariables'
import { unitsOf } from '@/routes/services/queries'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A section of an app. */
/** An app's tabs other than its Overview (redesign/v6 apps.js APP_TABS). Backups are on the Backups page, each app's line opening in place. */
export const APP_SECTIONS = [
	'deployments',
	'environments',
	'metrics',
	'logs',
	'terminal',
	'variables',
	'domains',
	'settings',
	'way',
] as const
export type ProjectSection = (typeof APP_SECTIONS)[number] | 'services'
type Tab = Exclude<ProjectSection, 'services'>

/** One app at one of its sections; env is the environment name from the address. */
export function ProjectPage({
	id,
	env,
	part,
	sec,
	section = 'services',
}: {
	id: string
	env?: string
	part?: string
	/** The Settings section open. */
	sec?: string
	section?: ProjectSection
}) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))

	if (projects.isPending)
		return (
			<div className="mx-auto max-w-270 py-3">
				<p role="status" className="text-ink-2">
					Looking at this app…
				</p>
			</div>
		)
	if (projects.isError)
		return (
			<div className="mx-auto grid max-w-270 justify-items-start gap-3 py-3">
				<h1 className="text-title font-semibold tracking-tight">App</h1>
				<FormError>{projects.error.message}</FormError>
				<Button size="sm" variant="outline" onClick={() => projects.refetch()}>
					Try again
				</Button>
			</div>
		)
	const p = projects.data.find((x) => x.slug === id || x.id === id)
	if (!p)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">App not found</h1>
				<div className="mt-7">
					<Empty
						title="Project not found"
						text="It may have been deleted, belong to another workspace, or not be one you have access to."
						action={
							<Button
								variant="outline"
								nativeButton={false}
								render={<Link to="/$ws/apps" params={{ ws: w.id }} />}
							>
								All apps
							</Button>
						}
					/>
				</div>
			</div>
		)
	return (
		<AppSectionView
			p={p}
			env={env}
			part={part}
			sec={sec}
			section={section === 'services' ? 'settings' : section}
		/>
	)
}

/** One part's runs and deploys, headed by its name, on the app's Deployments tab. */
function PartDeploys({ id, name, onDeploy }: { id: string; name: string; onDeploy: (s: Service) => void }) {
	const w = useCurrentWorkspace()
	const q = useQuery(serviceQuery(w.id, id))
	const s = q.data
	return (
		<section aria-label={name} className="grid gap-4">
			<h3 className="border-t border-line pt-4 text-head font-semibold tracking-tight">{name}</h3>
			{q.isError ? (
				<FormError>{q.error.message}</FormError>
			) : !s ? (
				<p role="status" className="text-ink-2">
					Looking at {name}…
				</p>
			) : (
				<div className="grid grid-cols-1 gap-10">
					{s.settings.schedule && <RunsTab s={s} />}
					<DeploymentsTab s={s} onDeploy={() => onDeploy(s)} />
				</div>
			)}
		</section>
	)
}

/** One part's own variables, headed by its name, on the app's Variables tab: adding, revealing and removing them. */
function PartVariables({ id, name }: { id: string; name: string }) {
	const w = useCurrentWorkspace()
	const q = useQuery(serviceQuery(w.id, id))
	return (
		<section aria-label={name} className="grid gap-4">
			<h3 className="border-t border-line pt-4 text-head font-semibold tracking-tight">{name}</h3>
			{q.isError ? (
				<FormError>{q.error.message}</FormError>
			) : !q.data ? (
				<p role="status" className="text-ink-2">
					Looking at {name}…
				</p>
			) : (
				<VariablesSection s={q.data} />
			)}
		</section>
	)
}

function AppSectionView({
	p,
	env,
	part,
	sec,
	section,
}: {
	p: Project
	env?: string
	part?: string
	sec?: string
	section: Tab
}) {
	const w = useCurrentWorkspace()
	const isAdmin = atLeast(w.role, 'admin')
	const current = p.environments.find((e) => e.name === env) ?? p.environments[0]
	const [addingEnv, setAddingEnv] = useState(false)
	const [deployingPart, setDeployingPart] = useState<Service | null>(null)
	const [deployingApp, setDeployingApp] = useState(false)
	const partsOf = useQuery({
		...appMapQuery(w.id, p.id, current?.id),
		enabled: (section === 'variables' || section === 'domains' || section === 'metrics') && !!current,
	})

	const base0 = `/${w.id}/apps/${p.slug ?? p.id}`
	const base = `${base0}/${section}`
	const here = current && p.environments.length > 1 ? `${base}?env=${encodeURIComponent(current.name)}` : base

	return (
		<div className="mx-auto max-w-270 py-3">
			<AppTop p={p} env={env} tab={section} deployOpen={deployingApp} onDeployOpen={setDeployingApp} />

			<div className="mt-7">
				{section === 'deployments' && (
					<div className="grid grid-cols-1 gap-10">
						<AppDeployments
							p={p}
							env={current}
							canDeploy={atLeast(w.role, 'developer')}
							onDeploy={() => setDeployingApp(true)}
						/>
						<Section
							title="Each part's own"
							hint="Rolling back, scheduled runs and the trigger log belong to one part, so they are here."
						>
							<div className="grid grid-cols-1 gap-10">
								{servicesOf(current, false).map((x) => (
									<PartDeploys key={x.id} id={x.id} name={x.name} onDeploy={setDeployingPart} />
								))}
							</div>
						</Section>
					</div>
				)}
				{section === 'environments' && (
					<div className="grid grid-cols-1 gap-10">
						<AppEnvironments
							p={p}
							current={current}
							base={base0}
							admin={isAdmin}
							onAdd={() => setAddingEnv(true)}
							adding={
								addingEnv && current ? (
									<AddEnvironmentPanel ws={w.id} p={p} from={current} close={() => setAddingEnv(false)} />
								) : null
							}
						/>
						{current && <EnvironmentBranch ws={w.id} env={current} admin={isAdmin} />}
					</div>
				)}
				{section === 'metrics' && (
					<div className="grid grid-cols-1 gap-10">
						<AppMetrics app={p.name} parts={partsOf.data?.parts ?? []} detail={part} href={here} />
						{/* A part's own charts open when its row is clicked (v6 keeps the tab to the rows). */}
						{part && (
							<Section
								id="part"
								title={`${part}, its own`}
								hint="A part's requests, errors and limits, with Suggest an alert."
							>
								<PartChoice env={current} part={part} href={here}>
									{(s) => <MetricsTab s={s} p={p} />}
								</PartChoice>
							</Section>
						)}
					</div>
				)}
				{section === 'logs' && (
					<PartChoice
						env={current}
						part={part}
						href={here}
						every
						onEvery={() => <LogsTab project={p} env={current} every />}
					>
						{(s) => <LogsTab s={s} project={p} env={current} />}
					</PartChoice>
				)}
				{section === 'terminal' && <TerminalTab p={p} env={current} part={part} href={here} />}
				{section === 'variables' && current && (
					<div className="grid grid-cols-1 gap-11">
						{/* v6: the list itself, grouped; no outer heading around the groups. */}
						<AppVariables
							envId={current.id}
							partName={(id) => partsOf.data?.parts.find((x) => x.id === id)?.name ?? 'A part'}
							parts={(partsOf.data?.parts ?? [])
								.filter((x) => x.kind === 'app')
								.map((x) => ({ id: x.id, name: x.name }))}
						/>
						<SharedVariables env={current} />
						<Section
							title="Each part's own"
							hint="Variables only one part reads. Adding, revealing and removing them is here."
						>
							<div className="grid grid-cols-1 gap-10">
								{servicesOf(current, false)
									.filter((x) => x.kind !== 'database')
									.map((x) => (
										<PartVariables key={x.id} id={x.id} name={x.name} />
									))}
							</div>
						</Section>
					</div>
				)}
				{section === 'domains' && (
					<AppDomains
						parts={(partsOf.data?.parts ?? [])
							.filter((x) => x.kind !== 'outside')
							.map((x) => ({ id: x.id, name: x.name, public: x.public }))}
					/>
				)}
				{section === 'way' && (
					<ProjectStandard
						ws={w.id}
						projectId={p.id}
						appName={p.name}
						canTick={atLeast(w.role, 'developer')}
						hasDatabase={!!current?.services.some((x) => x.kind === 'database')}
						variablesHref={`${base0}/variables`}
						hasCache={!!current?.services.some((x) => x.kind === 'database' && /redis|valkey/i.test(x.image))}
					/>
				)}
				{section === 'settings' && current && (
					<AppSettingsPane p={p} env={current} sec={sec ?? (part ? 'parts' : undefined)} />
				)}
			</div>

			{deployingPart && (
				<DeployDialog
					open
					onOpenChange={(o) => !o && setDeployingPart(null)}
					units={unitsOf([deployingPart], current?.services ?? [deployingPart])}
					currentTag={deployingPart.tag}
				/>
			)}
		</div>
	)
}
