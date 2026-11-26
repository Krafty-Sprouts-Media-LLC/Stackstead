// One app, v6 (redesign/v6/views/apps.js VIEWS.app, tabOverview): its header
// and tabs, then the Overview: what needs you, the parts map with a part
// opening in place, and the facts beside it. The environment shown is in the
// address (?env=<name>), production first. What the old project page did
// stays here: adding a part or a Compose file, the changes waiting to deploy,
// bringing data from Dokploy, and the app's To do (the Stackstead way).
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { appMapQuery } from '@/api/app-map'
import { projectNotesQuery, projectsQuery, workspaceDeploymentsQuery } from '@/api/apps'
import { Go } from '@/components/link'
import { Problem } from '@/components/problem'
import { Section } from '@/components/section'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { AppTop } from '@/routes/apps/AppTop'
import { ComposeImportDialog } from '@/routes/apps/ComposeImport'
import { NewServiceDialog } from '@/routes/apps/NewServiceDialog'
import {
	BackupsBlock,
	CodeBlock,
	DeploysBlock,
	SizesLink,
	VariablesBlock,
	VisitorsBlock,
} from '@/routes/apps/overview-blocks'
import { PartPanel } from '@/routes/apps/part-panel'
import { PartsMap } from '@/routes/apps/parts-map'
import { partTrouble } from '@/routes/apps/trouble'
import { WrongPortFix } from '@/routes/apps/wrong-port'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const OUTLINE = cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'border-line-strong')
const MB = 1024 ** 2
const fmt = (b: number) =>
	b >= 1024 * MB ? `${+(b / (1024 * MB)).toFixed(1)} GB` : `${Math.round(b / MB)} MB`

/** One app's page; env is the environment's name from the address. */
export function AppPage({ id, env }: { id: string; env?: string }) {
	const w = useCurrentWorkspace()
	const projects = useQuery(projectsQuery(w.id))
	const p = projects.data?.find((x) => x.slug === id || x.id === id)
	const envs = p?.environments ?? []
	const chosen = envs.find((e) => e.name === env)
	const map = useQuery({ ...appMapQuery(w.id, p?.id ?? id, chosen?.id), enabled: !!p })
	const deps = useQuery(workspaceDeploymentsQuery(w.id, 'limit=50'))
	const alerts = useQuery(alertsQuery(w.id))
	const notes = useQuery(projectNotesQuery(w.id, p?.id ?? id))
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
				<Go href={`/${w.id}/apps`} className={cn(OUTLINE, 'mt-4')}>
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
	const q = shown && envs.length > 1 ? `?env=${encodeURIComponent(shown.name)}` : ''
	const dev = atLeast(w.role, 'developer')
	const owner = w.role === 'owner'
	// The header speaks of the environment shown, never of another one.
	const selPart = parts.find((x) => x.id === selected)
	const set = parts.reduce((t, x) => t + (x.limitBytes || x.memBytes), 0)
	// What needs you in the copy shown: the open alerts of its parts, as on Home.
	const mine = (alerts.data ?? []).filter(
		(a) => a.state === 'open' && a.serviceId && parts.some((x) => x.id === a.serviceId),
	)
	const todoLeft = (notes.data ?? []).filter((n) => n.kind === 'todo' && !n.doneAt).length
	const exceptions = (notes.data ?? []).filter((n) => n.kind === 'exception').length
	const freshData = parts.some((x) => x.kind === 'database' && x.status === 'new')

	return (
		<div className="mx-auto max-w-270 py-3">
			<AppTop p={p} env={env} tab="overview" />

			{mine.length > 0 && (
				<div className="mt-4">
					{mine.map((a) => (
						<Problem
							key={a.id}
							tone={a.severity === 'advisory' ? 'warn' : 'err'}
							title={a.title}
							cause={a.what}
						>
							{dev && (
								<WrongPortFix
									ws={w.id}
									alert={a}
									onDone={() => {
										void alerts.refetch()
										void deps.refetch()
									}}
								/>
							)}
							<Go href={a.link} className={OUTLINE}>
								Open it
							</Go>
						</Problem>
					))}
				</div>
			)}

			{owner && freshData && (
				<div className="mt-4">
					<Problem
						tone="idea"
						title="Its data can still come from Dokploy"
						cause="Its databases have not started yet, so they can take Dokploy's data before anything runs."
					>
						<Go href={`/${w.id}/imports?into=${p.id}`} className={OUTLINE}>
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
						<Go href={`/${w.id}/apps/${p.slug ?? p.id}/settings`} className={cn(OUTLINE, 'mt-4')}>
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
							note={<SizesLink ws={w.id} app={p.slug ?? p.id} />}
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
								<PartPanel
									ws={w.id}
									app={p.slug ?? p.id}
									part={selPart}
									onClose={() => setSelected(null)}
									developer={dev}
									admin={atLeast(w.role, 'admin')}
									owner={atLeast(w.role, 'owner')}
									appName={p.name}
									env={q ? shown?.name : undefined}
								/>
							)}
						</Section>
						<div className="mt-5">
							<VisitorsBlock />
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
							{address && <p className="text-note text-ink-3">HTTPS, renewed by itself</p>}
							{main && dev && (
								<Go
									href={`/${w.id}/apps/${p.slug ?? p.id}/domains?part=${encodeURIComponent(main.name)}`}
									className="text-note text-brand hover:underline"
								>
									{address ? 'Add your own domain' : 'Add an address'}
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
							<p className="text-note text-ink-3">The Stackstead way</p>
							<p className="font-medium">
								{todoLeft ? `${todoLeft} To do left` : 'Follows it'}
								{exceptions > 0 && `, ${exceptions} ${exceptions === 1 ? 'exception' : 'exceptions'}`}
							</p>
							<Go
								href={`/${w.id}/apps/${p.slug ?? p.id}/way${q}`}
								className="text-note text-brand hover:underline"
							>
								Open
							</Go>
						</div>
						<div>
							<p className="text-note text-ink-3">Environment</p>
							<p className="font-medium">{m.environment.name}</p>
							{shown?.gitBranch && (
								<p className="text-note text-ink-3">Pushes to {shown.gitBranch} deploy it</p>
							)}
						</div>
						<DeploysBlock ws={w.id} app={p.slug ?? p.id} projectId={p.id} envId={shown?.id} />
						<CodeBlock ws={w.id} app={p.slug ?? p.id} project={p} branch={shown?.gitBranch} />
						<VariablesBlock ws={w.id} app={p.slug ?? p.id} />
						<BackupsBlock ws={w.id} />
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
