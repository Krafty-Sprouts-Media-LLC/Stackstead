// An app's own sections, v6: Variables (shared by its parts) and
// Settings (the app's own groups, or a part's when one is chosen with the
// part picker, The app first; ruling 2026-11-29),
// under the same header and tabs as its Overview. The environment shown is
// kept in the address as ?env=<name>. Owners and admins add environments and
// rename the app; only owners delete it (project.delete needs the owner role).
import { useQueries, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { appMapQuery, DATA_ROLES } from '@/api/app-map'
import { copyNamed, copyQuery, type Project, projectsQuery, serviceQuery } from '@/api/apps'
import { FormError } from '@/auth/layout'
import { Empty } from '@/components/empty'
import { partHref } from '@/components/part-pick'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { AddEnvironmentPanel } from '@/routes/apps/AddEnvironment'
import { AppAlerts } from '@/routes/apps/AppAlerts'
import { AppDatabase } from '@/routes/apps/AppDatabase'
import { AppDeployments } from '@/routes/apps/AppDeployments'
import { AppDiagnostics } from '@/routes/apps/AppDiagnostics'
import { AppDomains } from '@/routes/apps/AppDomains'
import { AppEnvironments } from '@/routes/apps/AppEnvironments'
import { AppFiles } from '@/routes/apps/AppFiles'
import { AppSettingsPane } from '@/routes/apps/AppSettings'
import { AppTop } from '@/routes/apps/AppTop'
import { AppVariables } from '@/routes/apps/AppVariables'
import { AppTabs } from '@/routes/apps/app-header'
import { EnvironmentBranch } from '@/routes/apps/EnvironmentBranch'
import { partsOf as servicesOf } from '@/routes/apps/PartChoice'
import { ProjectStandard } from '@/routes/apps/ProjectStandard'
import { RunsTab } from '@/routes/apps/part/Runs'
import { TerminalTab } from '@/routes/apps/part/Terminal'
import { PartBar, standIn, stateOnly } from '@/routes/apps/part-bar'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** A section of an app. */
/** An app's tabs other than its Overview (the v6 drawing apps.js APP_TABS). Backups are on the Backups page, each app's line opening in place. */
export const APP_SECTIONS = [
	'deployments',
	'alerts',
	'environments',
	'metrics',
	'logs',
	'terminal',
	'files',
	'database',
	'variables',
	'domains',
	'settings',
	'way',
] as const
export type ProjectSection = (typeof APP_SECTIONS)[number] | 'services'
type Tab = Exclude<ProjectSection, 'services'>

/** The tabs that are a tool of their own (redesign/v10 .toolhead82): the page's name is the heading (#2046 step 4b). */
const TOOLS: Partial<Record<Tab, string>> = {
	deployments: 'Deployments',
	alerts: 'Alerts',
	environments: 'Environments',
	metrics: 'Metrics',
	logs: 'Logs',
	terminal: 'Terminal',
	files: 'Files',
	database: 'Database',
	variables: 'Variables',
	domains: 'Addresses',
}

/** One app at one of its sections; env is the environment name from the address. */
/** The tabs rebuilt to V7, which use the page's full width (the rest keep v6's until theirs). */
const V7_TABS = new Set<string>([
	// Environments is v10's since #2046 step 4a, at the page's full width too.
	'environments',
	'deployments',
	'alerts',
	'logs',
	'metrics',
	'variables',
	'terminal',
	'files',
	'database',
	'domains',
	'settings',
])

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

/** One part's scheduled runs, headed by its name; a part with no schedule shows nothing. Its deploys are on the app's list. */
function PartRuns({ id, name }: { id: string; name: string }) {
	const w = useCurrentWorkspace()
	const q = useQuery(serviceQuery(w.id, id))
	const s = q.data
	if (q.isError) return <FormError>{q.error.message}</FormError>
	if (!s?.settings.schedule) return null
	return (
		<section aria-label={name} className="grid gap-4">
			<h3 className="border-t border-line pt-4 text-head font-semibold tracking-tight">{name}</h3>
			<RunsTab s={s} />
		</section>
	)
}

/** The Scheduled runs section: shown only when a part has a schedule, so it never stands empty. */
function ScheduledRuns({ parts }: { parts: { id: string; name: string }[] }) {
	const w = useCurrentWorkspace()
	const rs = useQueries({ queries: parts.map((x) => serviceQuery(w.id, x.id)) })
	if (!rs.some((r) => r.data?.settings.schedule)) return null
	return (
		<Section title="Scheduled runs" hint="A part's own scheduled runs, where it has any.">
			<div className="grid grid-cols-1 gap-10">
				{parts.map((x) => (
					<PartRuns key={x.id} id={x.id} name={x.name} />
				))}
			</div>
		</Section>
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
	const current = copyNamed(p, env)
	const [addingEnv, setAddingEnv] = useState(false)
	const [deployingApp, setDeployingApp] = useState(false)
	const partsOf = useQuery({
		...appMapQuery(w.id, p.id, current?.id),
		enabled: ['variables', 'domains', 'metrics', 'logs', 'database'].includes(section) && !!current,
	})

	const base0 = `/${w.id}/apps/${p.slug ?? p.id}`
	const keep = copyQuery(p, current)
	const base = `${base0}/${section}`
	const here = current && p.environments.length > 1 ? `${base}?env=${encodeURIComponent(current.name)}` : base

	// Settings has a heading of its own, under the app's own menu, which never changes (#2463).
	if (section === 'settings' && current)
		return (
			<>
				{/* On a phone the tabs are first on the page: no room over them, and some under. */}
				<div className="-mt-6.5 mb-5 side:m-0">
					<AppTabs
						ws={w.id}
						app={p.slug ?? p.id}
						current="settings"
						memberRole={w.role}
						query={keep && `?${keep}`}
						part={part}
					/>
				</div>
				<AppSettingsPane p={p} env={current} sec={sec} part={part} />
			</>
		)

	return (
		// The app's header spans V7's page width; a tab keeps v6's width until its V7 page is built.
		<div className={cn('pb-3', TOOLS[section] && '@container/page tracking-body')}>
			<AppTop
				p={p}
				env={env}
				part={part}
				tab={section}
				tool={TOOLS[section]}
				deployOpen={deployingApp}
				onDeployOpen={setDeployingApp}
			/>

			<div className={cn(TOOLS[section] ? 'max-page:mt-4.5' : 'mt-7', !V7_TABS.has(section) && 'max-w-270')}>
				{section === 'deployments' && (
					<div className="grid grid-cols-1 gap-5">
						<AppDeployments
							p={p}
							env={current}
							canDeploy={atLeast(w.role, 'developer')}
							settingsHref={`${base0}/settings?sec=deploys${p.environments.length > 1 && current ? `&env=${encodeURIComponent(current.name)}` : ''}`}
						/>
						<ScheduledRuns parts={servicesOf(current, false).filter((x) => x.kind === 'app')} />
					</div>
				)}
				{/* One of its own for each copy: the filters and the story are that copy's. */}
				{section === 'alerts' && <AppAlerts key={current?.id} p={p} env={current} />}
				{section === 'environments' && (
					<div className="grid grid-cols-1 gap-5">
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
						{current && (
							<div className="rounded-card border border-line bg-surface px-5.5 py-4 shadow-panel max-page:px-4">
								<EnvironmentBranch key={current.id} ws={w.id} env={current} admin={isAdmin} />
							</div>
						)}
					</div>
				)}
				{(section === 'metrics' || section === 'logs') && (
					<AppDiagnostics
						// Each section starts with its own time and part.
						key={section}
						project={p}
						env={current}
						parts={partsOf.data?.parts}
						partsFailed={partsOf.isError}
						part={part}
						href={here}
						base={base0}
						logsFirst={section === 'logs'}
					/>
				)}
				{section === 'terminal' && (
					<div className="grid">
						<TerminalTab p={p} env={current} part={part} href={here} />
					</div>
				)}
				{section === 'files' && (
					<div className="grid">
						<AppFiles p={p} env={current} />
					</div>
				)}
				{section === 'database' &&
					(partsOf.data ? (
						<AppDatabase
							ws={w.id}
							app={p.name}
							parts={partsOf.data.parts}
							part={part}
							href={here}
							terminalHref={`${base0}/terminal${keep && `?${keep}`}`}
							developer={atLeast(w.role, 'developer')}
							owner={w.role === 'owner'}
						/>
					) : (
						<p role="status" className="text-ink-3">
							{partsOf.isError
								? 'Its databases could not be read. Try again in a moment.'
								: 'Looking for its databases…'}
						</p>
					))}
				{section === 'variables' && current && (
					<div className="grid grid-cols-1">
						{/* Only the parts that run code read variables here; a database's own are on its page. */}
						<PartBar
							app={p.name}
							parts={(partsOf.data?.parts ?? standIn(current)).filter((x) => !DATA_ROLES.includes(x.role))}
							current={part}
							href={(x) => partHref(here, x?.name)}
							allSays="Every part that reads them"
							says={partsOf.data ? undefined : stateOnly}
						/>
						<AppVariables
							app={p.name}
							envId={current.id}
							part={part}
							parts={
								partsOf.data?.parts.filter((x) => x.kind !== 'outside') ??
								// Until the app's map is read, the environment's own parts stand in.
								standIn(current)
							}
						/>
					</div>
				)}
				{section === 'domains' && (
					<div className="grid">
						{partsOf.data ? (
							<AppDomains
								app={p.name}
								parts={partsOf.data?.parts ?? []}
								server={partsOf.data?.environment?.serverName}
							/>
						) : (
							<p className="text-ink-2">Reading the addresses…</p>
						)}
					</div>
				)}
				{section === 'way' && (
					<ProjectStandard
						ws={w.id}
						projectId={p.id}
						appName={p.name}
						canTick={atLeast(w.role, 'developer')}
						hasDatabase={!!current?.services.some((x) => x.kind === 'database')}
						variablesHref={`${base0}/variables${keep && `?${keep}`}`}
						overviewHref={
							current && p.environments.length > 1
								? `${base0}?env=${encodeURIComponent(current.name)}`
								: base0
						}
						hasCache={!!current?.services.some((x) => x.kind === 'database' && /redis|valkey/i.test(x.image))}
					/>
				)}
			</div>
		</div>
	)
}
