// An app's own sections, v6: Variables (shared by its parts), Backups and
// Settings (environments, each environment's branch, renaming and deleting),
// under the same header and tabs as its Overview. The environment shown is
// kept in the address as ?env=<name>. Owners and admins add environments and
// rename the app; only owners delete it (project.delete needs the owner role).
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { type Project, projectsQuery, type Service } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Button } from '@/components/ui/button'
import { count } from '@/routes/projects/queries'
import { ProjectBackups } from '@/v6/backups/ProjectBackups'
import { ServiceBackups } from '@/v6/backups/ServiceBackups'
import { StagedBar } from '@/v6/part/StagedBar'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Empty } from '../empty'
import { Go } from '../link'
import { DeployDialog } from '../part/DeployDialog'
import { DeploymentsTab } from '../part/Deployments'
import { LogsTab } from '../part/Logs'
import { MetricsTab } from '../part/Metrics'
import { RunsTab } from '../part/Runs'
import { DomainsSection } from '../part/settings/Domains'
import { VariablesSection } from '../part/settings/Variables'
import { Section } from '../section'
import { AddEnvironmentDialog } from './AddEnvironment'
import { AppSettings } from './AppSettings'
import { AppTop } from './AppTop'
import { EnvironmentBranch } from './EnvironmentBranch'
import { PartChoice } from './PartChoice'
import { ProjectStandard } from './ProjectStandard'
import { SharedVariables } from './SharedVariables'

/** A section of an app. */
/** An app's tabs other than its Overview (redesign/v6 apps.js APP_TABS), plus Backups until the
 * Backups page shows each app's runs in place. */
export const APP_SECTIONS = [
	'deployments',
	'environments',
	'metrics',
	'logs',
	'terminal',
	'variables',
	'domains',
	'backups',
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
	const p = projects.data.find((x) => x.id === id)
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
								render={<Link to="/w/$ws/projects" params={{ ws: w.id }} />}
							>
								All projects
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

	const base = `/w/${w.id}/projects/${p.id}/${section}`
	const here = current && p.environments.length > 1 ? `${base}?env=${encodeURIComponent(current.name)}` : base

	return (
		<div className="mx-auto max-w-270 py-3">
			<AppTop p={p} env={env} tab={section} />

			<div className="mt-7">
				{section === 'deployments' && (
					<PartChoice env={current} part={part} href={here} databases={false}>
						{(s) => (
							<div className="grid grid-cols-1 gap-10">
								{s.settings.schedule && <RunsTab s={s} />}
								<DeploymentsTab s={s} onDeploy={() => setDeployingPart(s)} />
							</div>
						)}
					</PartChoice>
				)}
				{section === 'environments' && (
					<div className="grid grid-cols-1 gap-10">
						<Section
							id="environments"
							title="Environments"
							count={p.environments.length}
							hint="Each is one copy of the app on one server."
							action={
								isAdmin && (
									<Button size="sm" variant="outline" onClick={() => setAddingEnv(true)}>
										<PlusIcon data-icon="inline-start" />
										Add environment
									</Button>
								)
							}
						>
							{p.environments.length === 0 ? (
								<p className="text-ink-2">No environments yet.</p>
							) : (
								<ul className="divide-y divide-line">
									{p.environments.map((e) => (
										<li key={e.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-3">
											<b className="font-medium">{e.name}</b>
											<span className="text-ink-3">{count(e.services.length, 'part')}</span>
											<span className="ml-auto text-ui text-ink-2">
												{e.serverName ? (
													<Go href={`/w/${w.id}/servers/${e.serverId}`} className="hover:underline">
														{e.serverName}
													</Go>
												) : (
													'a server that was removed'
												)}
											</span>
										</li>
									))}
								</ul>
							)}
						</Section>
						{current && <EnvironmentBranch ws={w.id} env={current} admin={isAdmin} />}
					</div>
				)}
				{section === 'metrics' && (
					<PartChoice env={current} part={part} href={here}>
						{(s) => <MetricsTab s={s} />}
					</PartChoice>
				)}
				{section === 'logs' && (
					<PartChoice env={current} part={part} href={here}>
						{(s) => <LogsTab s={s} />}
					</PartChoice>
				)}
				{section === 'terminal' && (
					<Empty
						title="A terminal in a part: coming soon"
						text="A shell inside any part of the app, from the browser, with every command kept in Activity. Until then, the logs show what each part writes."
					/>
				)}
				{section === 'variables' && current && (
					<div className="grid grid-cols-1 gap-10">
						<StagedBar envId={current.id} />
						<SharedVariables env={current} />
						<Section
							title="Each part's own"
							hint="A part's own value wins over a shared one, and a shared one over one Stackstead sets."
						>
							<PartChoice env={current} part={part} href={here} databases={false}>
								{(s) => <VariablesSection s={s} />}
							</PartChoice>
						</Section>
					</div>
				)}
				{section === 'domains' && (
					<PartChoice env={current} part={part} href={here} databases={false}>
						{(s) => <DomainsSection s={s} />}
					</PartChoice>
				)}
				{section === 'backups' && (
					<div className="grid grid-cols-1 gap-10">
						<ProjectBackups projectId={p.id} />
						<PartChoice env={current} part={part} href={here}>
							{(s) => <ServiceBackups id={s.id} name={s.name} kind={s.kind} />}
						</PartChoice>
					</div>
				)}
				{section === 'way' && (
					<ProjectStandard ws={w.id} projectId={p.id} canTick={atLeast(w.role, 'developer')} />
				)}
				{section === 'settings' && current && (
					<div className="grid grid-cols-1 gap-8">
						<StagedBar envId={current.id} />
						<PartChoice env={current} part={part} href={here} databases={false}>
							{(s) => <AppSettings p={p} s={s} sec={sec} />}
						</PartChoice>
					</div>
				)}
			</div>

			{deployingPart && (
				<DeployDialog
					open
					onOpenChange={(o) => !o && setDeployingPart(null)}
					units={[
						deployingPart.groupId
							? {
									kind: 'groups',
									id: deployingPart.groupId,
									name: `${deployingPart.name} and its deploy group`,
								}
							: { kind: 'services', id: deployingPart.id, name: deployingPart.name },
					]}
					currentTag={deployingPart.tag}
				/>
			)}
			{isAdmin && (
				<AddEnvironmentDialog ws={w.id} p={p} from={current} open={addingEnv} onOpenChange={setAddingEnv} />
			)}
		</div>
	)
}
