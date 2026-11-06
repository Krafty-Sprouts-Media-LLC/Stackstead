// Projects (demo v2's ship.js): the project grid, and a project's page with its
// environments and the tabs Services, Shared variables, Preview rules, Backups, Settings.
import { ArrowRightIcon, CopyIcon, FolderPlusIcon, PlusIcon, SearchIcon } from 'lucide-react'
import { useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { BackupWord, NONE, PolicySelect, policyName, policyOptions, useBackups } from '../../components/backup-settings'
import { A, Dot, EmptyState, Hint, PageHeader, Panel, SimpleTable, Status, SvcStatus, svcTone, Tag, type Tone } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { ActionDialog, type ActionSpec, Field, logActivity, Pick, Rows, Segmented, SvcIcon, svcHref, typeLabel } from './common'
import { NewServiceDialog } from './new-service'
import { ComposeImportDialog } from './compose-import'
import { PromoteDialog } from './deploy-dialog'
import { StagedBar, useDemoSeed } from './staged'
import { copyServiceStore, key, scheduleOf, setShared, sharedOf, useShip, varsOf, getShip } from './store'

/** Worst state across services: a tone and a word. */
function health(svcs: Service[]): [Tone, string] {
	if (svcs.some((s) => s.status === 'failed')) return ['err', 'Failing']
	if (svcs.some((s) => s.status === 'degraded')) return ['warn', 'Degraded']
	if (svcs.length && svcs.every((s) => s.status === 'sleeping' || s.status === 'stopped')) return ['idle', 'Sleeping']
	return ['ok', 'Healthy']
}

function healthSentence(svcs: Service[]) {
	const ok = svcs.filter((s) => s.status === 'healthy').length
	const bad = svcs.filter((s) => s.status === 'degraded' || s.status === 'failed')
	const asleep = svcs.filter((s) => s.status === 'sleeping').length
	return (
		<>
			{ok} of {svcs.length} service{svcs.length === 1 ? ' is' : 's are'} healthy.
			{bad.map((s, i) => (
				<span key={s.id}>
					{i === 0 ? ' ' : ', '}
					<A to={svcHref(s)}>{s.name}</A>
				</span>
			))}
			{bad.length > 0 && ` ${bad.length === 1 ? 'is' : 'are'} ${bad.some((s) => s.status === 'failed') ? 'failing' : 'degraded'}.`}
			{asleep > 0 && ` ${asleep} sleeping until the next visit.`}
		</>
	)
}

/* ---------- Projects ---------- */

export function ProjectsPage() {
	const { ws, update, go } = useApp()
	useDemoSeed()
	const [newSvc, setNewSvc] = useState(false)
	const [newProj, setNewProj] = useState(false)
	const [tone, word] = health(ws.services)
	return (
		<>
			<PageHeader
				title="Projects"
				status={{ tone, word, sentence: <>{ws.projects.length} project{ws.projects.length === 1 ? '' : 's'}. {healthSentence(ws.services)}</> }}
				desc="A project groups the services that work together, for example a website, its database and its cache. Each project has environments such as production, staging and pull-request previews."
				actions={
					<>
						<Button variant="outline" size="sm" onClick={() => setNewProj(true)}>
							<FolderPlusIcon data-icon="inline-start" />
							New project
						</Button>
						<Button size="sm" onClick={() => setNewSvc(true)}>
							<PlusIcon data-icon="inline-start" />
							New service
						</Button>
					</>
				}
			/>
			{ws.projects.length === 0 ? (
				<EmptyState
					icon="ph-folders"
					title="No projects yet"
					text="A project holds an app with its database and cache. Start with one service and Stackstead creates the project for you."
					action={<Button onClick={() => setNewSvc(true)}>New service</Button>}
				/>
			) : (
				<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
					{ws.projects.map((p) => {
						const svcs = ws.services.filter((s) => s.project === p.id)
						const prod = svcs.filter((s) => s.env === p.envs[0])
						const [t, w] = health(svcs)
						return (
							<a key={p.id} href={`#/project/${p.id}`} className="block rounded-xl border bg-card p-4 ring-foreground/10 transition hover:border-foreground/30">
								<div className="flex items-start justify-between gap-2">
									<div className="min-w-0">
										<p className="font-semibold">{p.name}</p>
										<p className="mt-0.5 text-[13px] text-muted-foreground">{p.desc}</p>
									</div>
									<Status tone={t}>{w}</Status>
								</div>
								<div className="mt-4 flex flex-wrap gap-1.5">
									{prod.map((s) => (
										<span key={s.id} className="inline-flex items-center gap-1.5 rounded border px-1.5 py-0.5 text-[12px]">
											<Dot tone={svcTone(s.status)} />
											{s.name}
											<span className="sr-only">: {s.status}</span>
										</span>
									))}
									{prod.length === 0 && <span className="text-[12px] text-muted-foreground">No services in {p.envs[0]} yet.</span>}
								</div>
								<div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-[12px] text-muted-foreground">
									<span>
										{p.envs.length} environment{p.envs.length > 1 ? 's' : ''}: {p.envs.join(', ')}
									</span>
									<span>
										{svcs.length} service{svcs.length === 1 ? '' : 's'}
									</span>
								</div>
								{p.tags.length > 0 && (
									<div className="mt-2 flex flex-wrap gap-1">
										{p.tags.map((t) => (
											<Tag key={t}>{t}</Tag>
										))}
									</div>
								)}
							</a>
						)
					})}
				</div>
			)}
			<NewServiceDialog open={newSvc} onOpenChange={setNewSvc} />
			<NewProjectDialog
				open={newProj}
				onOpenChange={setNewProj}
				onCreate={(name, desc, envs) => {
					const id = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || `project-${Date.now() % 1000}`
					update((w) => {
						w.projects.push({ id, name, desc, envs, color: 'zinc', tags: [] })
						w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'created project', target: name })
					})
					toast.success(`Created ${name} with ${envs.join(' and ')}.`)
					go(`#/project/${id}`)
				}}
			/>
		</>
	)
}

function NewProjectDialog({ open, onOpenChange, onCreate }: { open: boolean; onOpenChange: (o: boolean) => void; onCreate: (name: string, desc: string, envs: string[]) => void }) {
	const [name, setName] = useState('')
	const [desc, setDesc] = useState('')
	const [staging, setStaging] = useState(true)
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>New project</DialogTitle>
					<DialogDescription>A project groups services that work together. You can add services after creating it.</DialogDescription>
				</DialogHeader>
				<div className="space-y-3">
					<div className="space-y-1.5">
						<Label htmlFor="np-name">Name</Label>
						<Input id="np-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Client website" />
					</div>
					<div className="space-y-1.5">
						<Label htmlFor="np-desc">Description</Label>
						<Input id="np-desc" value={desc} onChange={(e) => setDesc(e.target.value)} placeholder="What it is for" />
					</div>
					<label className="flex items-center justify-between gap-3 text-[13px]">
						<span>
							<span className="block font-medium">Also create a staging environment</span>
							<span className="text-[12px] text-muted-foreground">Production is always created.</span>
						</span>
						<Switch checked={staging} onCheckedChange={setStaging} />
					</label>
				</div>
				<DialogFooter>
					<Button variant="ghost" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button
						disabled={!name.trim()}
						onClick={() => {
							onCreate(name.trim(), desc.trim() || 'No description yet', staging ? ['production', 'staging'] : ['production'])
							onOpenChange(false)
							setName('')
							setDesc('')
						}}
					>
						Create project
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/* ---------- Project and environment ---------- */

const envIcon = (e: string) => (e.startsWith('pr-') ? 'ph-git-pull-request' : e === 'production' ? 'ph-broadcast' : 'ph-flask')

export function ProjectPage() {
	const { route, project, ws, go } = useApp()
	const p = project(route.parts[1] ?? '')
	const [newEnv, setNewEnv] = useState(false)
	useDemoSeed()
	if (!p)
		return (
			<>
				<PageHeader title="Project not found" />
				<EmptyState
					icon="ph-folder-dashed"
					title="Project not found"
					text="It may belong to another workspace."
					action={
						<Button variant="outline" nativeButton={false} render={<a href="#/projects" />}>
							All projects
						</Button>
					}
				/>
			</>
		)
	const env = route.q.env && p.envs.includes(route.q.env) ? route.q.env : p.envs[0]
	const tab = route.q.tab || 'services'
	const svcs = ws.services.filter((s) => s.project === p.id && s.env === env)
	const preview = env.startsWith('pr-') ? svcs.find((s) => s.preview) : undefined
	const [tone, word] = health(svcs)
	const href = (e: string, t = tab) => `#/project/${p.id}?env=${e}${t !== 'services' ? `&tab=${t}` : ''}`

	return (
		<>
			<PageHeader
				title={p.name}
				status={
					preview?.preview
						? {
								tone: 'run',
								word: `Preview of PR #${preview.preview.pr}`,
								sentence: (
									<>
										This is a preview environment for pull request #{preview.preview.pr} "{preview.preview.title}". It sleeps after 30 minutes idle and is deleted 3 days after the PR closes.{' '}
										<A to={`#/service/${preview.id}`}>Open preview</A>
									</>
								),
							}
						: svcs.length
							? { tone, word, sentence: <>{p.desc}. {healthSentence(svcs)}</> }
							: { tone: 'idle', word: 'Empty', sentence: <>{p.desc}. No services in {env} yet.</> }
				}
				actions={
					<div className="flex flex-wrap gap-1 rounded-lg border p-1" role="group" aria-label="Environments">
						{p.envs.map((e) => (
							<a
								key={e}
								href={href(e)}
								aria-current={e === env ? 'page' : undefined}
								className={cn(
									'inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[13px] font-medium',
									e === env ? 'bg-foreground text-background' : 'text-muted-foreground hover:bg-muted hover:text-foreground',
								)}
							>
								<Icon name={envIcon(e)} className="size-3.5" />
								{e}
							</a>
						))}
						<Button variant="ghost" size="icon-sm" aria-label="New environment" onClick={() => setNewEnv(true)}>
							<PlusIcon />
						</Button>
					</div>
				}
			/>

			<StagedBar services={svcs} label={`in ${env}`} />

			<Tabs value={tab} onValueChange={(v) => go(href(env, v as string))} className="mb-4">
				<TabsList variant="line" className="w-full justify-start overflow-x-auto border-b">
					<TabsTrigger value="services" className="flex-none">
						<Icon name="ph-stack" />
						Services <span className="rounded bg-muted px-1 text-[11px]">{svcs.length}</span>
					</TabsTrigger>
					<TabsTrigger value="variables" className="flex-none">
						<Icon name="ph-brackets-curly" />
						Shared variables
					</TabsTrigger>
					<TabsTrigger value="previews" className="flex-none">
						<Icon name="ph-git-pull-request" />
						Preview rules
					</TabsTrigger>
					<TabsTrigger value="backups" className="flex-none">
						<Icon name="ph-shield-check" />
						Backups
					</TabsTrigger>
					<TabsTrigger value="settings" className="flex-none">
						<Icon name="ph-gear" />
						Settings
					</TabsTrigger>
				</TabsList>
			</Tabs>

			{tab === 'services' && <ServicesTab projectId={p.id} env={env} svcs={svcs} />}
			{tab === 'variables' && <VariablesTab projectId={p.id} env={env} />}
			{tab === 'previews' && <PreviewsTab />}
			{tab === 'backups' && <ProjectBackups projectId={p.id} />}
			{tab === 'settings' && <ProjectSettings projectId={p.id} />}

			<NewEnvDialog projectId={p.id} open={newEnv} onOpenChange={setNewEnv} />
		</>
	)
}

function ServicesTab({ projectId, env, svcs }: { projectId: string; env: string; svcs: Service[] }) {
	const { ws, update, project, wsId, pending } = useApp()
	const st = useShip()
	const [importAgain, setImportAgain] = useState(false)
	const [promote, setPromote] = useState<Service | null>(null)
	const isFresh = (s: Service) => !!st.fresh[key(wsId, s.id)] || pending.some((x) => x.svc === s.id && x.field === 'Service')
	const prod = project(projectId)?.envs.includes('production') && env !== 'production'
	const p = project(projectId)!
	const [q, setQ] = useState('')
	const [sel, setSel] = useState<string[]>([])
	const [newSvc, setNewSvc] = useState(false)
	const [action, setAction] = useState<ActionSpec | null>(null)
	const cloneName = useRef('staging-2')
	const list = svcs.filter((s) => !q || `${s.name} ${s.title} ${s.type}`.toLowerCase().includes(q.toLowerCase()))
	const chosen = svcs.filter((s) => sel.includes(s.id))
	const all = list.length > 0 && list.every((s) => sel.includes(s.id))

	const bulk = (op: 'Deploy' | 'Restart' | 'Stop') => {
		const names = chosen.map((s) => s.name).join(', ')
		setAction({
			title: `${op} ${chosen.length} service${chosen.length === 1 ? '' : 's'}`,
			desc: names,
			bullets:
				op === 'Stop'
					? ['Visitors see an error page until you start them again', 'Data, volumes and settings are kept']
					: op === 'Deploy'
						? ['Each one starts next to its current version', 'Visitors switch only after its health check passes']
						: ['Rolling restart, one replica at a time', 'No rebuild, the same image is used'],
			steps: chosen.map((s) => `${op === 'Deploy' ? 'Deploying' : op === 'Restart' ? 'Restarting' : 'Stopping'} ${s.name}`),
			confirm: op,
			destructive: op === 'Stop',
			onDone: () => {
				update((w) => {
					for (const s of w.services) if (sel.includes(s.id)) s.status = op === 'Stop' ? 'stopped' : s.status === 'stopped' ? 'healthy' : s.status
					w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `${op.toLowerCase()}ed ${chosen.length} service(s)`.replace('stoped', 'stopped'), target: names })
				})
				setSel([])
				toast.success(`${op === 'Stop' ? 'Stopped' : op === 'Deploy' ? 'Deployed' : 'Restarted'} ${names}.`)
			},
		})
	}

	const clone = () =>
		setAction({
			title: `Clone ${env}`,
			desc: 'Copies services, settings and optionally volume data into a new environment.',
			body: (
				<div className="space-y-3">
					<div className="space-y-1.5">
						<Label htmlFor="clone-name">New environment name</Label>
						<Input id="clone-name" className="font-mono" defaultValue={cloneName.current} onChange={(e) => (cloneName.current = e.target.value)} />
					</div>
					<label className="flex items-center gap-2 text-[13px]">
						<Checkbox defaultChecked /> Copy volume data too (uploads, files)
					</label>
					<label className="flex items-center gap-2 text-[13px]">
						<Checkbox defaultChecked /> Start databases from a copy of {env}
					</label>
				</div>
			),
			steps: ['Copying settings and environment variables', ...svcs.map((s) => `Creating ${s.name}`), 'Copying volume data', 'Health checks passed'],
			confirm: 'Clone environment',
			icon: 'ph-copy',
			onDone: () => {
				const name = cloneName.current.trim().toLowerCase().replace(/[^a-z0-9-]+/g, '-') || 'copy'
				update((w) => {
					const pr = w.projects.find((x) => x.id === projectId)
					if (pr && !pr.envs.includes(name)) pr.envs.push(name)
					for (const s of svcs) w.services.push({ ...structuredClone(s), id: `${s.id}-${name}`, env: name, lastDeploy: null, preview: undefined, url: s.kind === 'database' ? s.url : `${name}-${s.url}` })
					w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `cloned ${env} into ${name}`, target: p.name })
				})
				toast.success(`${name} is ready with ${svcs.length} services.`)
			},
		})

	return (
		<>
			<div className="mb-3 flex flex-wrap items-center gap-2">
				<div className="relative w-full sm:w-64">
					<SearchIcon className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
					<Input value={q} onChange={(e) => setQ(e.target.value)} className="h-8 pl-8 text-[13px]" placeholder="Filter services" aria-label="Filter services" />
				</div>
				{sel.length > 0 && (
					<div className="flex items-center gap-1 rounded-md border bg-muted/50 px-2 py-0.5 text-[13px]">
						<span className="mr-1">{sel.length} selected</span>
						<Button variant="ghost" size="sm" onClick={() => bulk('Deploy')}>
							Deploy
						</Button>
						<Button variant="ghost" size="sm" onClick={() => bulk('Restart')}>
							Restart
						</Button>
						<Button variant="ghost" size="sm" onClick={() => bulk('Stop')}>
							Stop
						</Button>
					</div>
				)}
				<div className="ml-auto flex flex-wrap gap-2">
					<Button variant="outline" size="sm" onClick={() => setImportAgain(true)}>
						<Icon name="ph-arrow-square-in" data-icon="inline-start" />
						{svcs.length ? 'Import again' : 'Import Compose file'}
					</Button>
					<Button variant="outline" size="sm" onClick={clone} disabled={!svcs.length}>
						<CopyIcon data-icon="inline-start" />
						Clone environment
					</Button>
					<Button size="sm" onClick={() => setNewSvc(true)}>
						<PlusIcon data-icon="inline-start" />
						Add service
					</Button>
				</div>
			</div>
			<Panel pad={false}>
				{svcs.length === 0 ? (
					<EmptyState icon="ph-stack" title={`No services in ${env} yet`} text="Add an app, a database or a template. Services here reach each other by name." action={<Button onClick={() => setNewSvc(true)}>Add service</Button>} />
				) : (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={list}
							empty="No services match the filter."
							cols={[
								{
									h: <Checkbox aria-label="Select all" checked={all} onCheckedChange={(c) => setSel(c ? list.map((s) => s.id) : [])} />,
									className: 'w-8',
									cell: (s) => (
										<Checkbox
											aria-label={`Select ${s.name}`}
											checked={sel.includes(s.id)}
											onCheckedChange={(c) => setSel((x) => (c ? [...x, s.id] : x.filter((i) => i !== s.id)))}
										/>
									),
								},
								{
									h: 'Service',
									cell: (s) => (
										<div className="flex items-center gap-2.5">
											<SvcIcon s={s} />
											<div>
												<A to={svcHref(s)}>{s.name}</A>
												<div className="text-[12px] text-muted-foreground">
													{typeLabel(s)}
													{s.engine ? `, ${s.engine}` : ''}
												</div>
											</div>
										</div>
									),
								},
								{
									h: 'Status',
									cell: (s) => {
										if (isFresh(s)) return <Status tone="idle">Not deployed yet</Status>
										const sch = scheduleOf(st, wsId, s)
										if (sch) return <span className="whitespace-nowrap"><Status tone="ok">Scheduled</Status> <span className="text-[12px] text-muted-foreground">{sch.words}</span></span>
										return <SvcStatus status={s.status} />
									},
								},
								{ h: 'Address', cell: (s) => <span className="font-mono text-[12px]">{s.url}</span> },
								{ h: 'Server', className: 'hidden md:table-cell', cell: (s) => <A to={`#/server/${s.server}`}>{s.server}</A> },
								{
									h: 'CPU / memory',
									className: 'hidden md:table-cell',
									cell: (s) => (
										<span className="whitespace-nowrap">
											<span className="tabular-nums">{s.cpu}%</span> <span className="text-muted-foreground">/</span> <span className="tabular-nums">{s.memMb} MB</span>
										</span>
									),
								},
								{
									h: 'Last deploy',
									className: 'hidden lg:table-cell',
									cell: (s) => {
										const d = ws.deployments.find((x) => x.id === s.lastDeploy)
										return d ? <span className="text-[12px]">{d.started}</span> : <span className="text-[12px] text-muted-foreground">{isFresh(s) ? 'Never' : 'n/a'}</span>
									},
								},
								...(prod
									? [
											{
												h: <span className="sr-only">Promote</span>,
												className: 'text-right',
												cell: (s: Service) =>
													s.kind === 'app' && !isFresh(s) ? (
														<Button size="xs" variant="outline" onClick={() => setPromote(s)}>
															Promote
														</Button>
													) : null,
											},
										]
									: []),
							]}
						/>
					</div>
				)}
			</Panel>

			{svcs.some((s) => s.depends?.length) && (
				<Panel className="mt-4" title="How these services connect">
					<div className="flex flex-wrap items-center gap-2 text-[13px]">
						{svcs
							.filter((s) => s.depends?.length)
							.map((s, i) => (
								<span key={s.id} className="inline-flex flex-wrap items-center gap-2">
									{i > 0 && <span className="mx-2 text-border">|</span>}
									<span className="rounded border px-2 py-1 font-mono text-[12px]">{s.name}</span>
									<ArrowRightIcon className="size-3.5 text-muted-foreground" />
									{s.depends!.map((d) => (
										<span key={d} className="rounded border px-2 py-1 font-mono text-[12px]">
											{d}
										</span>
									))}
								</span>
							))}
					</div>
					<Hint className="mt-2">Services in the same environment reach each other by name on a private network. Databases are never exposed to the internet unless you turn on public access.</Hint>
				</Panel>
			)}
			<NewServiceDialog open={newSvc} onOpenChange={setNewSvc} />
			<ActionDialog spec={action} onClose={() => setAction(null)} />
			<ComposeImportDialog key={`${projectId}|${env}|${importAgain}`} open={importAgain} onOpenChange={setImportAgain} project={projectId} env={env} again={svcs.length > 0} />
			{promote && <PromoteDialog s={promote} open onClose={() => setPromote(null)} />}
		</>
	)
}

/** The environment's shared variables: one layer between automatic values and each service's own. */
function VariablesTab({ projectId, env }: { projectId: string; env: string }) {
	const { ws, wsId, meta, update, project } = useApp()
	const st = useShip()
	const rows = sharedOf(st, wsId, projectId, env)
	const names = ws.services.filter((s) => s.project === projectId && s.env === env && s.kind === 'app').map((s) => s.name)
	const [open, setOpen] = useState(false)
	const [k, setK] = useState('')
	const [v, setV] = useState('')
	const [secret, setSecret] = useState(false)
	const [some, setSome] = useState(false)
	const [only, setOnly] = useState<string[]>([])
	const [shown, setShown] = useState<string[]>([])
	const admin = meta.role === 'Owner' || meta.role === 'Admin'
	const pName = project(projectId)?.name ?? projectId
	const reset = () => {
		setK('')
		setV('')
		setSecret(false)
		setSome(false)
		setOnly([])
	}
	return (
		<Panel
			title={`Shared variables for ${env}`}
			hint="Every service in this environment gets these, unless it sets its own value with the same key."
			pad={false}
			actions={
				<Button variant="outline" size="sm" onClick={() => setOpen(true)}>
					<PlusIcon data-icon="inline-start" />
					Add
				</Button>
			}
		>
			{rows.length === 0 ? (
				<EmptyState
					icon="ph-brackets-curly"
					title={`No shared variables in ${env}`}
					text="Add one to give every service here the same value, for example MAIL_FROM or SENTRY_DSN. Automatic values such as DATABASE_URL need no setting."
					action={
						<Button variant="outline" onClick={() => setOpen(true)}>
							Add shared variable
						</Button>
					}
				/>
			) : (
				<div className="overflow-x-auto">
					<SimpleTable
						rows={rows}
						cols={[
							{ h: 'Key', cell: (r) => <span className="font-mono text-[12px]">{r.key}</span> },
							{
								h: 'Value',
								cell: (r) =>
									r.secret ? (
										<span className="inline-flex items-center gap-2">
											<span className="font-mono text-[12px] text-muted-foreground">{shown.includes(r.key) ? r.value : 'set'}</span>
											{!shown.includes(r.key) &&
												(admin ? (
													<button
														type="button"
														className="text-[12px] text-muted-foreground hover:underline"
														onClick={() => {
															setShown((x) => [...x, r.key])
															update((w) => logActivity(w, `revealed the shared secret ${r.key} of ${env}`, pName))
															toast('Revealed. Revealing is recorded in Activity.')
														}}
													>
														Reveal
													</button>
												) : (
													<span className="text-[11px] text-muted-foreground">Only admins can reveal</span>
												))}
										</span>
									) : (
										<span className="font-mono text-[12px] text-muted-foreground">{r.value}</span>
									),
							},
							{ h: 'Used by', cell: (r) => (r.only ? <span className="text-[13px]">Only {r.only.join(', ')}</span> : `All services in ${env}`) },
							{ h: 'Source', cell: () => <Tag>Environment, shared</Tag> },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (r) => (
									<Button
										size="xs"
										variant="ghost"
										onClick={() => {
											setShared(wsId, projectId, env, (x) => x.filter((y) => y.key !== r.key))
											update((w) => logActivity(w, `removed the shared variable ${r.key} from ${env}`, pName))
											toast(`Removed ${r.key}. Services stop getting it on their next deploy from the dashboard.`)
										}}
									>
										Remove
									</Button>
								),
							},
						]}
					/>
				</div>
			)}
			<Hint className="border-t px-4 py-2.5">Three layers, highest first: the service's own value, then shared variables of the environment, then automatic values made by Stackstead (DATABASE_URL, PUBLIC_URL). A service always shows where each value came from.</Hint>
			<Dialog
				open={open}
				onOpenChange={(o) => {
					setOpen(o)
					if (!o) reset()
				}}
			>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Add shared variable</DialogTitle>
						<DialogDescription>Services in {env} get it on their next deploy from the dashboard, unless they set their own value.</DialogDescription>
					</DialogHeader>
					<div className="space-y-3">
						<div className="space-y-1.5">
							<Label htmlFor="sv-k">Key</Label>
							<Input id="sv-k" className="font-mono" value={k} onChange={(e) => setK(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, '_'))} placeholder="API_URL" />
						</div>
						<div className="space-y-1.5">
							<Label htmlFor="sv-v">Value</Label>
							<Input id="sv-v" className="font-mono" value={v} onChange={(e) => setV(e.target.value)} type={secret ? 'password' : 'text'} />
						</div>
						<label className="flex items-center gap-2 text-[13px]">
							<Checkbox checked={secret} onCheckedChange={(c) => setSecret(!!c)} /> Secret (encrypted, shown only as set)
						</label>
						<label className="flex items-center gap-2 text-[13px]">
							<Checkbox checked={some} onCheckedChange={(c) => setSome(!!c)} /> Only for some services
						</label>
						{some &&
							(names.length ? (
								<div className="space-y-1.5 rounded-lg border p-2.5">
									{names.map((n) => (
										<label key={n} className="flex items-center gap-2 text-[13px]">
											<Checkbox checked={only.includes(n)} onCheckedChange={(c) => setOnly((x) => (c ? [...x, n] : x.filter((y) => y !== n)))} />
											<span className="font-mono text-[12px]">{n}</span>
										</label>
									))}
								</div>
							) : (
								<p className="text-[12px] text-muted-foreground">There are no apps in {env} yet to choose from.</p>
							))}
					</div>
					<DialogFooter>
						<Button variant="ghost" onClick={() => setOpen(false)}>
							Cancel
						</Button>
						<Button
							disabled={!k || (some && only.length === 0)}
							onClick={() => {
								setShared(wsId, projectId, env, (x) => [...x.filter((y) => y.key !== k), { key: k, value: v, secret, only: some ? only : undefined }])
								update((w) => logActivity(w, `added the shared variable ${k} to ${env}`, pName))
								setOpen(false)
								toast.success(`Added ${k}${some ? ` for ${only.join(', ')}` : ''}. Services pick it up on their next deploy from the dashboard.`)
								reset()
							}}
						>
							Add variable
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</Panel>
	)
}

function PreviewsTab() {
	const [on, setOn] = useState(true)
	const [copy, setCopy] = useState('web')
	const [sleep, setSleep] = useState(true)
	const [pw, setPw] = useState(true)
	return (
		<Panel
			title="Preview environments for pull requests"
			actions={
				<Button size="sm" variant="outline" onClick={() => toast.success('Preview rules saved. They apply to the next pull request.')}>
					Save
				</Button>
			}
		>
			<Rows>
				<Field label="Create a preview for each pull request" help="Every PR to main gets its own copy at its own address.">
					<Switch checked={on} onCheckedChange={setOn} aria-label="Create a preview for each pull request" />
				</Field>
				<Field label="Address pattern" help="A wildcard certificate covers all preview addresses.">
					<Input className="h-8 max-w-md font-mono text-[13px]" defaultValue="pr-{number}.portal.preview.example" disabled={!on} />
				</Field>
				<Field label="What to copy" help="Databases in previews start from a nightly anonymised copy of production.">
					<Segmented
						label="What to copy"
						value={copy}
						onChange={setCopy}
						options={[
							['web', 'Web services only'],
							['all', 'All services'],
							['pick', 'Choose'],
						]}
					/>
				</Field>
				<Field label="Put to sleep when idle" help="A sleeping preview wakes up on the next visit in a few seconds.">
					<div className="flex items-center gap-3">
						<Switch checked={sleep} onCheckedChange={setSleep} aria-label="Put to sleep when idle" />
						<Pick className="w-40" label="Sleep after" options={['after 30 minutes', 'after 2 hours']} />
					</div>
				</Field>
				<Field label="Delete after">
					<Pick className="w-56" label="Delete after" options={['3 days after the PR closes', 'when the PR closes', 'never']} />
				</Field>
				<Field label="Protect with a password" help="Stops search engines and strangers from finding previews.">
					<Switch checked={pw} onCheckedChange={setPw} aria-label="Protect with a password" />
				</Field>
				<Field label="Maximum previews at once">
					<Input className="h-8 w-24 text-[13px]" defaultValue="5" />
				</Field>
			</Rows>
		</Panel>
	)
}

/* ---------- Backups ---------- */

/** The project's backups: coverage of its services (every environment) and the default policy for new ones. */
function ProjectBackups({ projectId }: { projectId: string }) {
	const { ws, project, update } = useApp()
	const { cfg, projectDefault, setProjectDefault, setSvc } = useBackups()
	const p = project(projectId)!
	const svcs = ws.services.filter((s) => s.project === projectId)
	const state = (s: Service): [Tone, string] => {
		const c = cfg(s)
		if (c.policy === NONE) return ['warn', 'Not backed up']
		if (s.backup.files === 'fail' && c.files) return ['err', 'Volumes failing']
		return ['ok', 'Backed up']
	}
	const failing = svcs.filter((s) => state(s)[0] === 'err')
	const none = svcs.filter((s) => cfg(s).policy === NONE)
	const ok = svcs.length - failing.length - none.length
	const parts = (s: Service) => {
		const c = cfg(s)
		const l = [s.backup.db !== 'na' && c.db && 'Database', s.backup.files !== 'na' && c.files && 'Volumes', c.settings && 'Settings'].filter(Boolean)
		return l.length ? l.join(', ') : 'Nothing'
	}
	const def = projectDefault(projectId)
	return (
		<div className="space-y-5">
			<Panel
				title="Coverage"
				pad={false}
				hint={
					svcs.length ? (
						<>
							{ok} of {svcs.length} services fully backed up
							{failing.length > 0 && `, ${failing.length} failing`}
							{none.length > 0 && `, ${none.length} with no policy`}. Every environment is listed.
						</>
					) : undefined
				}
				actions={
					<Button size="sm" variant="ghost" nativeButton={false} render={<a href="#/backups" />}>
						Backups hub
					</Button>
				}
			>
				<div className="overflow-x-auto">
					<SimpleTable
						rows={svcs}
						empty="No services in this project yet. Each new one starts on the default policy below."
						cols={[
							{
								h: 'Service',
								cell: (s) => (
									<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
										<A to={`${svcHref(s)}?tab=backups`}>{s.name}</A> <Tag>{s.env}</Tag>
									</span>
								),
							},
							{ h: 'State', cell: (s) => <Status tone={state(s)[0]}>{state(s)[1]}</Status> },
							{ h: 'Policy', cell: (s) => <BackupWord s={s} /> },
							{ h: 'What', cell: (s) => <span className="text-[12px] whitespace-nowrap">{cfg(s).policy === NONE ? 'n/a' : parts(s)}</span> },
							{
								h: 'Last good',
								cell: (s) =>
									cfg(s).policy === NONE ? (
										<span className="text-[12px] text-muted-foreground">n/a</span>
									) : (
										<span className="text-[12px] whitespace-nowrap">{s.backup.files === 'fail' && cfg(s).files ? 'Volumes: 9 days ago' : s.kind === 'database' ? 'Today 10:00' : 'Today 02:00'}</span>
									),
							},
						]}
					/>
				</div>
			</Panel>
			<Panel title="Defaults for new services" hint={`Apps and databases added to ${p.name} later start with these. Existing services keep their own settings.`}>
				<Rows>
					<Field label="Backup policy" help="Change one service's policy on its Backups tab.">
						<PolicySelect
							label="Default backup policy"
							value={def}
							options={policyOptions(ws)}
							onChange={(id) => {
								setProjectDefault(projectId, id)
								update((w) => logActivity(w, `set the default backup policy for new services to ${policyName(ws, id)}`, p.name))
								toast.success(id === NONE ? `New services in ${p.name} start with no backups.` : `New services in ${p.name} start on ${policyName(ws, id)}.`)
							}}
						/>
						{def === NONE && (
							<p className="mt-2 text-[13px]">
								<Status tone="warn">New services are not backed up</Status> <span className="text-muted-foreground">until someone chooses a policy for each one.</span>
							</p>
						)}
					</Field>
					{none.length > 0 && def !== NONE && (
						<Field label="Services with no policy" help="Put them on the default policy in one step.">
							<Button
								size="sm"
								variant="outline"
								onClick={() => {
									for (const s of none) setSvc(s, { policy: def })
									update((w) => logActivity(w, `put ${none.length} service${none.length === 1 ? '' : 's'} on ${policyName(ws, def)}`, p.name))
									toast.success(`${none.map((s) => s.name).join(', ')} now on ${policyName(ws, def)}. Applies from the next run.`)
								}}
							>
								Use {policyName(ws, def)} for {none.length} service{none.length === 1 ? '' : 's'}
							</Button>
						</Field>
					)}
				</Rows>
			</Panel>
		</div>
	)
}

function ProjectSettings({ projectId }: { projectId: string }) {
	const { project, ws, update } = useApp()
	const p = project(projectId)!
	const [name, setName] = useState(p.name)
	const [desc, setDesc] = useState(p.desc)
	const people = ws.members.filter((m) => m.scope === 'Everything' || m.scope.startsWith('Everything') || m.scope.includes(p.name)).length
	const dirty = name !== p.name || desc !== p.desc
	return (
		<Panel
			title="Project settings"
			actions={
				<Button
					size="sm"
					disabled={!dirty || !name.trim()}
					onClick={() => {
						update((w) => {
							const x = w.projects.find((y) => y.id === projectId)
							if (x) {
								x.name = name.trim()
								x.desc = desc.trim()
							}
						})
						toast.success('Project settings saved.')
					}}
				>
					Save
				</Button>
			}
		>
			<Rows>
				<Field label="Name">
					<Input className="h-8 max-w-md text-[13px]" value={name} onChange={(e) => setName(e.target.value)} />
				</Field>
				<Field label="Description">
					<Input className="h-8 max-w-md text-[13px]" value={desc} onChange={(e) => setDesc(e.target.value)} />
				</Field>
				<Field label="Tags">
					<div className="flex flex-wrap gap-1">
						{p.tags.length ? p.tags.map((t) => <Tag key={t}>{t}</Tag>) : <span className="text-[13px] text-muted-foreground">No tags</span>}
					</div>
				</Field>
				<Field label="Members with access">
					<span className="text-[13px]">
						Inherited from workspace roles. {people} {people === 1 ? 'person' : 'people'}. <A to="#/settings?tab=members">Members</A>
					</span>
				</Field>
			</Rows>
		</Panel>
	)
}

/** Add environment: a copy of another environment (or empty), on a server you choose. The copy is staged: nothing runs until its first deploy. */
function NewEnvDialog({ projectId, open, onOpenChange }: { projectId: string; open: boolean; onOpenChange: (o: boolean) => void }) {
	const { project, ws, wsId, update, go, stage } = useApp()
	const p = project(projectId)!
	const [name, setName] = useState('')
	const [from, setFrom] = useState(p.envs[0] ?? 'empty')
	const apps = ws.servers.filter((s) => s.role !== 'Builds')
	const [srv, setSrv] = useState('same')
	const [phase, setPhase] = useState<'ask' | 'run' | 'done'>('ask')
	const [result, setResult] = useState<{ env: string; from: string; secrets: string[]; dbs: string[]; n: number } | null>(null)
	const done = useRef(false)
	const srcSvcs = ws.services.filter((s) => s.project === p.id && s.env === from)
	const slug = name.trim().toLowerCase().replace(/[^a-z0-9-]+/g, '-')
	const taken = p.envs.includes(slug)
	const copy = from !== 'empty'
	const close = (o: boolean) => {
		if (phase === 'run') return
		onOpenChange(o)
		if (!o)
			setTimeout(() => {
				setPhase('ask')
				setName('')
				setResult(null)
				done.current = false
			}, 200)
	}
	const finish = () => {
		if (done.current) return
		done.current = true
		const made: Service[] = []
		const secrets = new Set<string>()
		const dbs: string[] = []
		if (copy)
			for (const s of srcSvcs) {
				let id = `${s.id}-${slug}`
				while (ws.services.some((x) => x.id === id)) id = `${id}-2`
				made.push({
					...structuredClone(s),
					id,
					env: slug,
					lastDeploy: null,
					preview: undefined,
					status: 'stopped',
					server: srv === 'same' ? s.server : srv,
					url: s.kind === 'database' ? s.url : `${slug}-${s.url}`,
					urls: s.kind === 'database' ? s.urls : (s.urls ?? []).map((u) => `${slug}-${u}`),
					sizeGb: s.kind === 'database' ? 0 : s.sizeGb,
					conns: s.kind === 'database' ? 0 : s.conns,
					cpu: 0,
					memMb: 0,
				})
				if (s.kind === 'database') dbs.push(s.name)
				else for (const v of varsOf(getShip(), wsId, s)) if (v.secret && !v.note?.startsWith('Linked')) secrets.add(v.key)
			}
		update((w) => {
			const x = w.projects.find((y) => y.id === projectId)
			if (x && !x.envs.includes(slug)) x.envs.push(slug)
			w.services.push(...made)
			logActivity(w, copy ? `made ${slug} as a copy of ${from}, staged` : `added the empty environment ${slug}`, p.name)
		})
		made.forEach((m, i) => {
			copyServiceStore(wsId, srcSvcs[i], m.id)
			stage({ svc: m.id, field: 'Service', from: '(none)', to: 'added' })
		})
		if (copy) {
			const shared = sharedOf(getShip(), wsId, projectId, from)
			setShared(wsId, projectId, slug, () => shared.filter((v) => !v.secret).map((v) => (v.key === 'APP_ENV' ? { ...v, value: slug } : v)))
			for (const v of shared) if (v.secret) secrets.add(v.key)
		}
		setResult({ env: slug, from, secrets: [...secrets], dbs, n: made.length })
		setPhase('done')
		toast.success(copy ? `Made ${slug} as a copy of ${from}. Nothing runs until its first deploy.` : `Environment ${slug} is ready.`)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>Add environment</DialogTitle>
					<DialogDescription>An environment is a separate copy of the project, for example staging, with its own addresses, variables and private network.</DialogDescription>
				</DialogHeader>
				{phase === 'run' ? (
					<StepRunner
						steps={[
							`Creating ${slug}`,
							...(copy ? srcSvcs.map((s) => (s.kind === 'database' ? `Making a new, empty ${s.name}` : `Copying the settings of ${s.name} (secrets are not copied)`)) : []),
							copy ? 'Staged: nothing runs until its first deploy' : 'Ready',
						]}
						onDone={finish}
					/>
				) : phase === 'done' && result ? (
					<div className="space-y-3 text-[13px]">
						{result.from === 'empty' ? (
							<p>
								<Status tone="ok">Ready</Status> {result.env} is empty. Add services to it, or import a Compose file.
							</p>
						) : (
							<>
								<p>
									Made {result.env} as a copy of {result.from}. Nothing runs until its first deploy.
									{result.secrets.length > 0 && <> Secrets to set before it: {result.secrets.join(', ')}.</>}
								</p>
								{result.dbs.length > 0 && (
									<ul className="space-y-0.5">
										{result.dbs.map((d) => (
											<li key={d}>
												<span className="font-mono text-[12px]">{d}</span> <span className="text-muted-foreground">(new and empty)</span>
											</li>
										))}
									</ul>
								)}
								<Hint>Databases start new and empty; copy data in from a backup if you need it. Deploy each service from the bar on the environment page when its secrets are set.</Hint>
							</>
						)}
					</div>
				) : (
					<div className="space-y-3">
						<div className="space-y-1.5">
							<Label htmlFor="ne-name">Name</Label>
							<Input id="ne-name" className="font-mono" value={name} onChange={(e) => setName(e.target.value)} placeholder="staging" aria-invalid={taken || undefined} />
							{taken && <p className="text-[12px] text-destructive">{slug} already exists in this project.</p>}
						</div>
						<div className="space-y-1.5">
							<Label>Start as</Label>
							<Pick className="w-full" label="Start as" value={from} onChange={setFrom} options={[...p.envs.map((e): [string, string] => [e, `A copy of ${e}`]), ['empty', 'Empty']]} />
							<p className="text-[12px] text-muted-foreground">
								{copy
									? `${srcSvcs.length} service${srcSvcs.length === 1 ? '' : 's'} with their settings and variables. Secrets are not copied, and databases start new and empty.`
									: 'Add services to it yourself, or import a Compose file.'}
							</p>
						</div>
						{copy && (
							<div className="space-y-1.5">
								<Label>Server</Label>
								<Pick className="w-full" label="Server" value={srv} onChange={setSrv} options={[['same', `Same servers as ${from}`], ...apps.map((s): [string, string] => [s.id, `${s.name}${s.status === 'offline' ? ' (offline)' : ''}`])]} />
							</div>
						)}
					</div>
				)}
				<DialogFooter>
					{phase === 'done' && result ? (
						<Button
							onClick={() => {
								close(false)
								go(`#/project/${projectId}?env=${result.env}`)
							}}
						>
							Open {result.env}
						</Button>
					) : (
						<>
							<Button variant="ghost" disabled={phase === 'run'} onClick={() => close(false)}>
								Cancel
							</Button>
							<Button disabled={!slug || taken || phase === 'run'} onClick={() => setPhase('run')}>
								{copy ? 'Make the copy' : 'Add environment'}
							</Button>
						</>
					)}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
