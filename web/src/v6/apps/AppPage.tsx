// One app, v6 (redesign/v6/views/apps.js VIEWS.app, tabOverview): its header
// and tabs, then the Overview: what needs you, the parts map with a part
// opening in place, and the facts beside it. The environment shown is in the
// address (?env=<name>), production first. What the old project page did
// stays here: adding a part or a Compose file, the changes waiting to deploy,
// bringing data from Dokploy, and the app's To do (the Stackstead way).
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { ExternalLinkIcon, PlusIcon, ServerIcon } from 'lucide-react'
import { useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { appMapQuery } from '@/api/app-map'
import { projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { NewServiceDialog } from '@/routes/projects/NewServiceDialog'
import { ProjectStandard } from '@/routes/projects/ProjectStandard'
import { ComposeImportDialog } from '@/routes/services/ComposeImport'
import { StagedBar } from '@/routes/services/StagedBar'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { AppHeader, AppTabs } from '../app/app-header'
import { PartPanel } from '../app/part-panel'
import { PartsMap } from '../app/parts-map'
import { Dot } from '../dot'
import { Go } from '../link'
import { Problem } from '../problem'
import { Section } from '../section'
import { Seg } from '../seg'
import { appState } from './AppsPage'
import { partTrouble } from './trouble'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')
const MB = 1024 ** 2
const fmt = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** One app's page; env is the environment's name from the address. */
export function AppPage({ id, env }: { id: string; env?: string }) {
	const w = useCurrentWorkspace()
	const navigate = useNavigate()
	const projects = useQuery(projectsQuery(w.id))
	const p = projects.data?.find((x) => x.id === id)
	const envs = p?.environments ?? []
	const chosen = envs.find((e) => e.name === env)
	const map = useQuery({ ...appMapQuery(w.id, id, chosen?.id), enabled: !!p })
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const [selected, setSelected] = useState<string | null>(null)
	const [adding, setAdding] = useState(false)
	const [importing, setImporting] = useState(false)

	if (projects.isPending) return <p className="py-6 text-ink-2">Looking at the app…</p>
	if (projects.isError)
		return <p className="py-6 text-ink-2">The app could not be read. {projects.error.message}</p>
	if (!p)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">App not found</h1>
				<p className="mt-1.5 text-ink-2">It was deleted, or you may not see it.</p>
				<Go href={`/w/${w.id}/projects`} className={cn(OUTLINE, 'mt-4')}>
					All apps
				</Go>
			</div>
		)

	const m = map.data
	const shown = m?.environment ? envs.find((e) => e.id === m.environment?.id) : undefined
	// Trouble comes from alerts and failed deploys: a part's own status only says new or running.
	const trouble = partTrouble(alerts.data ?? [], deps.data ?? [])
	const parts = (m?.parts ?? []).map((x) => {
		const t = trouble.get(x.id)
		return t ? { ...x, status: t.tone === 'err' ? 'failed' : 'warning' } : x
	})
	const main =
		parts.find((x) => x.public && x.kind !== 'database') ?? parts.find((x) => x.kind !== 'database')
	const address = parts.find((x) => x.public)?.domains[0]
	const dev = atLeast(w.role, 'developer')
	const owner = w.role === 'owner'
	// The header speaks of the environment shown, never of another one.
	const st = appState(m?.parts ?? [], trouble)
	const last = (deps.data ?? []).find((d) => d.projectId === p.id && (!shown || d.environmentId === shown.id))
	const selPart = parts.find((x) => x.id === selected)
	const set = parts.reduce((t, x) => t + (x.limitBytes || x.memBytes), 0)
	const freshData = parts.some((x) => x.kind === 'database' && x.status === 'new')

	return (
		<div className="mx-auto max-w-270 py-3">
			<AppHeader
				name={p.name}
				state={
					<span className="inline-flex items-center gap-1.5 text-ui font-medium tracking-normal">
						<Dot tone={st.tone} />
						{st.word}
					</span>
				}
				meta={
					<>
						{address && (
							<a
								href={`https://${address}`}
								target="_blank"
								rel="noreferrer"
								className="inline-flex items-center gap-1 text-brand hover:underline"
							>
								{address}
								<ExternalLinkIcon className="size-3.5" aria-hidden="true" />
							</a>
						)}
						{m?.environment && (
							<Go
								href={`/w/${w.id}/servers/${m.environment.serverId}`}
								className="inline-flex items-center gap-1.5 hover:text-ink"
							>
								<ServerIcon className="size-3.5 text-ink-3" aria-hidden="true" />
								{m.environment.serverName}
							</Go>
						)}
						{last && (
							<Go href={`/w/${w.id}/deployments/${last.id}`} className="hover:text-ink">
								Last deploy {last.commit ? last.commit.slice(0, 7) : last.tag},{' '}
								{new Date(last.createdAt).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}
							</Go>
						)}
					</>
				}
				actions={
					<>
						{main && dev && (
							<Go href={`/w/${w.id}/services/${main.id}`} className={OUTLINE}>
								Deploy
							</Go>
						)}
						{dev && shown && (
							<button
								type="button"
								className={buttonVariants({ size: 'sm' })}
								onClick={() => setAdding(true)}
							>
								<PlusIcon aria-hidden="true" />
								Add a part
							</button>
						)}
					</>
				}
			/>
			<AppTabs ws={w.id} app={p.id} main={main?.id} current="overview" memberRole={w.role} />

			{envs.length > 1 && m?.environment && (
				<div className="mt-4 flex flex-wrap items-center gap-3">
					<Seg
						label="Environment"
						value={m.environment.name}
						options={envs.map((e) => [e.name, e.name] as [string, string])}
						onChange={(name) =>
							navigate({ to: '/w/$ws/projects/$id', params: { ws: w.id, id: p.id }, search: { env: name } })
						}
						small
					/>
					<span className="text-note text-ink-3">
						Each environment is a whole copy of {p.name}, with its own parts and data.
					</span>
				</div>
			)}

			{shown && (
				<div className="mt-4">
					<StagedBar envId={shown.id} />
				</div>
			)}

			{owner && freshData && (
				<div className="mt-4">
					<Problem
						tone="idea"
						title="Its data can still come from Dokploy"
						cause="Its databases have not started yet, so they can take Dokploy's data before anything runs."
					>
						<Go href={`/w/${w.id}/imports?into=${p.id}`} className={OUTLINE}>
							Bring its data from Dokploy
						</Go>
					</Problem>
				</div>
			)}

			{map.isError && (
				<p className="mt-6 text-ink-2">The app's parts could not be read. {map.error.message}</p>
			)}

			{m && !m.environment && (
				<div className="mt-8 rounded-2xl px-6 py-8 text-center ring-1 ring-line">
					<p className="font-semibold">{p.name} has no environment yet</p>
					<p className="mx-auto mt-1 max-w-110 text-ink-2">
						An environment is one copy of the app on one server, for example production. Its parts live in it.
					</p>
					{atLeast(w.role, 'admin') && (
						<Go href={`/w/${w.id}/projects/${p.id}/settings`} className={cn(OUTLINE, 'mt-4')}>
							Add an environment
						</Go>
					)}
				</div>
			)}

			{m?.environment && (
				<div className="mt-7 grid gap-10 xl:flex">
					<div className="min-w-0 xl:flex-1">
						<Section
							title="Its parts"
							count={parts.length}
							hint="Each box is a part of the app. Lines show what reaches what: visitors reach the parts with an address, and a part reaches the databases it is linked to. Click a part to open it here."
							action={
								dev ? (
									<button type="button" className={OUTLINE} onClick={() => setImporting(true)}>
										{parts.length ? 'Import a Compose file again' : 'Import a Compose file'}
									</button>
								) : undefined
							}
						>
							{parts.length === 0 ? (
								<p className="text-ink-2">
									Nothing in {m.environment.name} yet.{' '}
									{dev
										? 'Add a part from an image, import a Compose file, or add a database.'
										: 'A developer, admin or owner can add parts.'}
								</p>
							) : (
								<PartsMap
									parts={parts}
									selected={selected}
									onSelect={(x) => setSelected((s) => (s === x ? null : x))}
								/>
							)}
							{selPart && (
								<PartPanel ws={w.id} part={selPart} onClose={() => setSelected(null)} developer={dev} />
							)}
						</Section>
						<div className="mt-9">
							<ProjectStandard ws={w.id} projectId={p.id} canTick={dev} />
						</div>
					</div>
					<aside className="grid content-start gap-5 text-ui sm:grid-cols-3 xl:w-65 xl:shrink-0 xl:grid-cols-1">
						<div>
							<p className="text-note text-ink-3">Address</p>
							{address ? (
								<p className="font-medium">{address}</p>
							) : (
								<p className="text-ink-2">No address yet</p>
							)}
							{main && dev && (
								<Go
									href={`/w/${w.id}/services/${main.id}/domains`}
									className="text-note text-brand hover:underline"
								>
									{address ? 'Its addresses' : 'Add an address'}
								</Go>
							)}
						</div>
						<div>
							<p className="text-note text-ink-3">Server</p>
							<p className="font-medium">{m.environment.serverName}</p>
							<p className="text-note text-ink-3">
								{set ? `${p.name} uses or sets aside ${fmt(set)} here` : 'No memory figures yet'}
							</p>
						</div>
						<div>
							<p className="text-note text-ink-3">Environment</p>
							<p className="font-medium">{m.environment.name}</p>
							{shown?.gitBranch && (
								<p className="text-note text-ink-3">Pushes to {shown.gitBranch} deploy it</p>
							)}
						</div>
					</aside>
				</div>
			)}

			{dev && shown && (
				<>
					<NewServiceDialog envId={shown.id} open={adding} onOpenChange={setAdding} />
					<ComposeImportDialog
						envId={shown.id}
						open={importing}
						onOpenChange={setImporting}
						again={parts.length > 0}
					/>
				</>
			)}
		</div>
	)
}
