// Service settings (demo v2): one page with a scroll-spy table of contents.
// Changes are staged with useApp().stage and go live together from the bar at
// the top ("Deploy changes"); nothing changes on the server before that.
import { CopyIcon, FileTextIcon, FileUpIcon, GitCompareIcon, PlusIcon, XIcon } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { Hint, Panel, SimpleTable, Status, Tag } from '../../components/kit'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { useBackups } from '../../components/backup-settings'
import { DeployFromCi, ServiceIdField, webhookUrl } from './deploy-from-ci'
import { ActionDialog, type ActionSpec, Field, logActivity, type Option, Pick, Rows, Segmented } from './common'
import { defaultRelease } from './deploy-dialog'
import { allKeys, automaticOf, parseSchedule, rememberStaged, requiredOf, scheduleOf, setRequired, sharedOf, triggersOf, useShip, varsOf } from './store'

const SECTIONS: [id: string, label: string][] = [
	['source', 'Source & build'],
	['domains', 'Domains & routing'],
	['env', 'Environment variables'],
	['storage', 'Storage'],
	['health', 'Health check'],
	['resources', 'Resources & scaling'],
	['copies', 'Copies & stopping'],
	['jobs', 'Workers & scheduled jobs'],
	['schedule', 'Schedule'],
	['network', 'Networking'],
	['deploy', 'Deploy behaviour'],
	['ci', 'Deploy from your CI'],
	['notify', 'Notifications'],
	['danger', 'Danger zone'],
]

/* ---------- Staged controls ---------- */

function useStaged(s: Service, field: string, from: string): [string, (v: string) => void, boolean] {
	const { pending, stage } = useApp()
	const p = pending.find((x) => x.svc === s.id && x.field === field)
	return [p ? p.to : from, (to) => stage({ svc: s.id, field, from, to }), !!p]
}

const changed = 'border-amber-500 ring-1 ring-amber-500/30'

function SInput({ s, field, value, className, mono }: { s: Service; field: string; value: string; className?: string; mono?: boolean }) {
	const [v, set, dirty] = useStaged(s, field, value)
	return <Input aria-label={field} value={v} onChange={(e) => set(e.target.value)} className={cn('h-8 text-[13px]', mono && 'font-mono', dirty && changed, className)} />
}

function SSwitch({ s, field, on }: { s: Service; field: string; on: boolean }) {
	const [v, set] = useStaged(s, field, on ? 'On' : 'Off')
	return <Switch aria-label={field} checked={v === 'On'} onCheckedChange={(c) => set(c ? 'On' : 'Off')} />
}

function SSelect({ s, field, value, options, className }: { s: Service; field: string; value: string; options: Option[]; className?: string }) {
	const [v, set, dirty] = useStaged(s, field, value)
	return <Pick label={field} value={v} onChange={set} options={options} className={cn(dirty && changed, className)} />
}

/* ---------- Page ---------- */

export function SettingsTab({ s }: { s: Service }) {
	const { ws, server, route, pending } = useApp()
	const { cfg } = useBackups()
	const [active, setActive] = useState('source')
	const [action, setAction] = useState<ActionSpec | null>(null)
	const mine = pending.filter((p) => p.svc === s.id).length

	useEffect(() => {
		const els = SECTIONS.map(([id]) => document.getElementById(`set-${id}`)).filter((e): e is HTMLElement => !!e)
		const obs = new IntersectionObserver((es) => es.forEach((e) => e.isIntersecting && setActive(e.target.id.slice(4))), { rootMargin: '-30% 0px -60% 0px' })
		els.forEach((e) => obs.observe(e))
		return () => obs.disconnect()
	}, [])
	useEffect(() => {
		const id = route.q.section
		if (id) setTimeout(() => document.getElementById(`set-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 60)
	}, [route.q.section])

	const git = s.source?.type === 'git'
	const lar = s.type === 'laravel'
	const wp = s.type === 'wordpress'
	const ip = server(s.server)?.ip ?? 'the server'

	return (
		<div className="grid gap-6 lg:grid-cols-[200px_1fr]">
			<nav aria-label="Settings sections" className="hidden lg:block">
				<div className="sticky top-28 space-y-0.5">
					{SECTIONS.map(([id, l]) => (
						<a
							key={id}
							href={`#set-${id}`}
							onClick={(e) => {
								e.preventDefault()
								setActive(id)
								document.getElementById(`set-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
							}}
							aria-current={active === id ? 'true' : undefined}
							className={cn(
								'block rounded px-2 py-1 text-[13px] text-muted-foreground hover:text-foreground',
								active === id && 'bg-muted font-medium text-foreground',
								id === 'danger' && 'text-rose-700 dark:text-rose-400',
							)}
						>
							{l}
						</a>
					))}
					<Hint className="px-2 pt-3 text-[11px]">Changes are staged. Nothing goes live until you deploy them from the bar at the top.</Hint>
					{mine > 0 && (
						<p className="px-2 pt-1 text-[12px]">
							<Status tone="warn">
								{mine} staged change{mine > 1 ? 's' : ''}
							</Status>
						</p>
					)}
				</div>
			</nav>

			<div className="min-w-0 space-y-5">
				<Panel id="set-source" title="Source & build" hint="How the service is built.">
					<Rows>
						<Field label="Source" help="Where the code or image comes from.">
							{git ? (
								<div className="flex flex-wrap gap-2">
									<Pick label="Repository" options={[`GitHub: ${s.source?.repo}`]} />
									<SSelect s={s} field="Branch" value={s.source?.branch ?? 'main'} options={[s.source?.branch ?? 'main', 'develop', 'release']} className="w-32" />
								</div>
							) : (
								<SInput s={s} field="Image" value={s.source?.image ?? ''} mono />
							)}
						</Field>
						<Field label="Build method" help="Railpack detects the language and builds without a Dockerfile.">
							<SSelect s={s} field="Build method" value={s.builder ?? 'Docker image'} options={[...new Set([s.builder ?? 'Docker image', 'Railpack', 'Dockerfile', 'Static', 'Docker image'])].map((b): [string, string] => [b, b === 'Railpack' ? 'Railpack (auto-detect)' : b === 'Static' ? 'Static files' : b])} className="w-60" />
						</Field>
						<Field label="Build command" help="Leave empty to use the detected default.">
							<SInput s={s} field="Build command" value={lar ? 'composer install --no-dev && npm run build' : 'npm run build'} mono />
						</Field>
						<Field label="Release command" help="Runs once per deploy, before traffic switches. If it fails, the old version keeps running. The same as the release step in Deploy behaviour.">
							<SInput s={s} field="Release command" value={defaultRelease(s)} mono />
						</Field>
						<Field label="Watch paths" help="Only deploy when files matching these change.">
							<SInput s={s} field="Watch paths" value={lar ? 'app/**, routes/**, composer.lock' : '**'} mono />
						</Field>
						<Field label="Build server" help="Building elsewhere keeps the app server fast during deploys.">
							<SSelect s={s} field="Build server" value="build-01 (dedicated)" options={['build-01 (dedicated)', 'Same server as the app']} className="w-60" />
						</Field>
					</Rows>
				</Panel>

				<DomainsSection s={s} ip={ip} />
				<EnvSection s={s} />

				<Panel id="set-storage" title="Storage" hint="Volumes keep files between deploys. Each is backed up with the service.">
					{s.volumes && s.volumes.length ? (
						<div className="-mx-4 -mt-4 overflow-x-auto border-b">
							<SimpleTable
								rows={s.volumes}
								cols={[
									{ h: 'Volume', cell: (v) => <span className="font-mono text-[12px]">{v.name}</span> },
									{ h: 'Mounted at', cell: (v) => <span className="font-mono text-[12px]">{v.mount}</span> },
									{ h: 'Size', cell: (v) => v.size },
									{ h: 'Backed up', cell: () => (s.backup.files === 'fail' ? <Status tone="err">Failing</Status> : <Status tone="ok">Nightly</Status>) },
								]}
							/>
						</div>
					) : (
						<p className="text-[13px] text-muted-foreground">No persistent storage. Files written inside the container are lost on redeploy, which is normal for stateless apps.</p>
					)}
					<Button variant="outline" size="sm" className="mt-3" onClick={() => toast('Add a volume, bind mount or config file. It is staged with your other changes.')}>
						<PlusIcon data-icon="inline-start" />
						Add storage
					</Button>
				</Panel>

				<Panel id="set-health" title="Health check">
					<Rows>
						<Field label="Check" help="Used to decide when a new version is ready, and to restart it if it stops answering.">
							<HealthCheck s={s} lar={lar} />
						</Field>
						<Field label="Every / timeout / retries">
							<div className="flex gap-2">
								<SInput s={s} field="Health interval" value="30s" className="w-20" />
								<SInput s={s} field="Health timeout" value="5s" className="w-20" />
								<SInput s={s} field="Health retries" value="3" className="w-16" />
							</div>
						</Field>
						<Field label="Grace period on deploy" help="How long a new version may take to start. Raise it for slow migrations.">
							<SInput s={s} field="Start grace period" value="60s" className="w-24" />
						</Field>
						<Field label="Auto-heal" help="Restart automatically when the check fails 3 times. The assistant reports it in Activity.">
							<SSwitch s={s} field="Auto-heal" on />
						</Field>
					</Rows>
				</Panel>

				<Panel id="set-resources" title="Resources & scaling" hint="Limits stop one service from slowing down everything else on the server.">
					<Rows>
						<Field label="CPU limit" help={`Currently using ${s.cpu}% of this.`}>
							<div className="flex items-center gap-2">
								<SInput s={s} field="CPU limit" value={String(s.cpuLimit)} className="w-20" />
								<span className="text-[13px] text-muted-foreground">cores</span>
							</div>
						</Field>
						<Field label="Memory limit" help={`Currently ${s.memMb} MB. If an app hits its memory limit it is restarted.`}>
							<div className="flex items-center gap-2">
								<SInput s={s} field="Memory limit" value={String(s.memLimitMb)} className="w-24" />
								<span className="text-[13px] text-muted-foreground">MB</span>
							</div>
						</Field>
						<Field label="Replicas" help="More replicas share traffic and keep the app up during restarts.">
							<SInput s={s} field="Replicas" value={String(s.replicas ?? 1)} className="w-20" />
						</Field>
						<Field label="Autoscale">
							<div className="flex flex-wrap items-center gap-2 text-[13px] text-muted-foreground">
								<SSwitch s={s} field="Autoscale" on={false} />
								<span>between</span>
								<SInput s={s} field="Autoscale min" value="1" className="w-14" />
								<span>and</span>
								<SInput s={s} field="Autoscale max" value="3" className="w-14" />
								<span>replicas at 70% CPU</span>
							</div>
						</Field>
						<Field label="Sleep when idle" help="Good for staging and rarely used tools.">
							<SSwitch s={s} field="Sleep when idle" on={s.status === 'sleeping'} />
						</Field>
					</Rows>
				</Panel>

				<CopiesSection s={s} />

				<JobsSection s={s} lar={lar} wp={wp} />
				<ScheduleSection s={s} />

				<Panel id="set-network" title="Networking">
					<Rows>
						<Field label="Internal address" help="Other services in this environment reach it here.">
							<span className="inline-flex items-center gap-1">
								<span className="font-mono text-[13px]">
									{s.name}:{s.port}
								</span>
								<Button
									variant="ghost"
									size="icon-xs"
									aria-label="Copy internal address"
									onClick={() => {
										navigator.clipboard?.writeText(`${s.name}:${s.port}`).catch(() => {})
										toast(`Copied ${s.name}:${s.port}`)
									}}
								>
									<CopyIcon />
								</Button>
							</span>
						</Field>
						<Field label="Port the app listens on">
							<SInput s={s} field="Port" value={String(s.port ?? 80)} className="w-24" />
						</Field>
						<Field label="Expose a TCP port publicly" help="Off by default. Only for non-HTTP traffic.">
							<SSwitch s={s} field="Public TCP port" on={false} />
						</Field>
						<PublishedPorts s={s} />
					</Rows>
				</Panel>

				<Panel id="set-deploy" title="Deploy behaviour" hint="These settings belong to the deploy group: the service and the workers that run its image deploy together.">
					<Rows>
						<DeployGroup s={s} />
						<Field label="Deploy on push" help="Every push to the branch deploys after checks pass.">
							<SSwitch s={s} field="Deploy on push" on={git} />
						</Field>
						<Field label="Wait for GitHub checks">
							<SSwitch s={s} field="Wait for GitHub checks" on />
						</Field>
						<Field label="Zero-downtime" help="Start the new version next to the old one and switch only when healthy.">
							<SSwitch s={s} field="Zero-downtime" on />
						</Field>
						<Field label="Snapshot data before each deploy" help="A database snapshot is taken so a bad migration can be undone. Also on the Backups tab.">
							<SSwitch s={s} field="Snapshot before deploy" on={cfg(s).snapshot} />
						</Field>
						<Field label="Keep previous versions" help="How many old images to keep for instant rollback.">
							<SInput s={s} field="Keep previous versions" value="5" className="w-20" />
						</Field>
						<ServiceIdField s={s} />
						<Field label="Deploy webhook" help="Deploys the latest image, or the tag you send. Used by Deploy from your CI below.">
							<div className="flex gap-2">
								<Input readOnly aria-label="Deploy webhook" className="h-8 font-mono text-[12px]" value={`${webhookUrl(s)}••••`} />
								<Button variant="outline" size="sm" onClick={() => toast.success('Webhook token rotated. The old URL stops working now.')}>
									Rotate
								</Button>
							</div>
						</Field>
					</Rows>
				</Panel>

				<DeployFromCi s={s} />

				<Panel id="set-notify" title="Notifications">
					<Rows>
						<Field label="Use workspace rules" help="Alerts for this service follow Settings, Alerts. Add overrides below.">
							<SSwitch s={s} field="Use workspace alert rules" on />
						</Field>
						<Field label="Also notify">
							<SSelect s={s} field="Also notify" value="Nobody extra" options={['Nobody extra', ...ws.members.filter((m) => m.role !== 'Viewer' && m.name !== 'Kingsley').map((m) => `${m.name.split(' ')[0]} (Telegram)`)]} className="w-60" />
						</Field>
					</Rows>
				</Panel>

				<DangerZone s={s} onAction={setAction} />
			</div>
			<ActionDialog spec={action} onClose={() => setAction(null)} />
		</div>
	)
}

/* ---------- Domains ---------- */

function DomainsSection({ s, ip }: { s: Service; ip: string }) {
	const { ws, update } = useApp()
	const [host, setHost] = useState('')
	const rows = ws.domains.filter((d) => d.svc === s.id)
	const add = () => {
		const h = host.trim().toLowerCase()
		if (!/^[a-z0-9.-]+\.[a-z]{2,}$/.test(h)) {
			toast.error('Enter a domain like shop.example.com.')
			return
		}
		if (ws.domains.some((d) => d.host === h)) {
			toast.error(`${h} is already connected.`)
			return
		}
		update((w) => {
			w.domains.push({ host: h, svc: s.id, dns: 'pending', cert: 'Waiting for DNS', expires: null, redirect: null })
			logActivity(w, `added domain ${h}`, s.name)
		})
		setHost('')
		toast(`Added. Point its DNS to ${ip} and HTTPS is issued automatically.`)
	}
	return (
		<Panel id="set-domains" title="Domains & routing" hint="Addresses that reach this service. Certificates renew automatically.">
			<div className="-mx-4 -mt-4 overflow-x-auto border-b">
				<SimpleTable
					rows={rows}
					empty="No domains yet. The service is only reachable on its internal address."
					cols={[
						{ h: 'Address', cell: (d) => <span className="font-mono text-[12px]">{d.host}</span> },
						{ h: 'DNS', cell: (d) => (d.dns === 'ok' ? <Status tone="ok">Points here</Status> : d.dns === 'pending' ? <Status tone="idle">Not checked yet</Status> : <Status tone="err">Wrong IP</Status>) },
						{ h: 'HTTPS', cell: (d) => (d.expires ? `${d.cert}, ${d.expires} days` : <Status tone="idle">Waiting for DNS</Status>) },
						{ h: 'Redirect', cell: (d) => (d.redirect ? <span className="text-[12px]">{d.redirect}</span> : null) },
					]}
				/>
			</div>
			<form
				className="mt-3 flex flex-wrap gap-2"
				onSubmit={(e) => {
					e.preventDefault()
					add()
				}}
			>
				<Input aria-label="New domain" className="h-8 w-72 text-[13px]" placeholder="add.yourdomain.com" value={host} onChange={(e) => setHost(e.target.value)} />
				<Button type="submit" variant="outline" size="sm" className="h-8">
					Add domain
				</Button>
			</form>
			<div className="mt-3 grid gap-x-6 md:grid-cols-2">
				<Field label="Force HTTPS">
					<SSwitch s={s} field="Force HTTPS" on />
				</Field>
				<Field label="Compress responses (gzip, zstd)">
					<SSwitch s={s} field="Compression" on />
				</Field>
				<Field label="Password protect" help="Basic auth in front of the app.">
					<SSwitch s={s} field="Password protect" on={false} />
				</Field>
				<Field label="Path prefix">
					<SInput s={s} field="Path prefix" value="/" mono className="w-40" />
				</Field>
			</div>
		</Panel>
	)
}

/* ---------- Environment variables ---------- */

type Layer = 'Automatic' | 'Environment shared' | 'Service'
interface Row {
	key: string
	value: string
	secret: boolean
	file?: string
	note?: string
	layer: Layer
	/** A higher layer sets the same key, so this value is not used. */
	over?: Layer
	staged?: string
}

const ADMIN = (role: string) => role === 'Owner' || role === 'Admin'

function EnvSection({ s }: { s: Service }) {
	const { stage, update, ws, wsId, meta, pending } = useApp()
	const st = useShip()
	const [shown, setShown] = useState<string[]>([])
	const [add, setAdd] = useState(false)
	const [raw, setRaw] = useState(false)
	const [k, setK] = useState('')
	const [v, setV] = useState('')
	const [secret, setSecret] = useState(false)
	const [asFile, setAsFile] = useState(false)
	const [path, setPath] = useState('')
	const own = varsOf(st, wsId, s)
	const shared = sharedOf(st, wsId, s.project, s.env).filter((x) => !x.only || x.only.includes(s.name))
	const auto = automaticOf(s, ws)
	const svcKeys = new Set(own.map((x) => x.key))
	const sharedKeys = new Set(shared.map((x) => x.key))
	const staged = (key: string) => pending.find((p) => p.svc === s.id && p.field === `Variable ${key}`)
	const rows: Row[] = [
		...own.map((x): Row => ({ ...x, layer: 'Service', staged: staged(x.key)?.to })),
		...pending
			.filter((p) => p.svc === s.id && p.field.startsWith('Variable ') && !svcKeys.has(p.field.slice(9)))
			.map((p): Row => ({ key: p.field.slice(9), value: p.to, secret: p.to.startsWith('(secret'), layer: 'Service', staged: p.to, note: 'New' })),
		...shared.map((x): Row => ({ ...x, layer: 'Environment shared', over: svcKeys.has(x.key) ? 'Service' : undefined, note: x.only ? `Only for ${x.only.join(', ')}` : undefined })),
		...auto.map((x): Row => ({ ...x, layer: 'Automatic', over: svcKeys.has(x.key) ? 'Service' : sharedKeys.has(x.key) ? 'Environment shared' : undefined })),
	]
	const admin = ADMIN(meta.role)
	const reveal = (key: string) => {
		setShown((x) => [...x, key])
		update((w) => logActivity(w, `revealed the secret ${key}`, s.name))
		toast('Revealed. Revealing is recorded in Activity.')
	}
	const stageVar = () => {
		const was = own.find((x) => x.key === k)
		rememberStaged(wsId, s.id, k, { value: v, secret, file: asFile ? path || `/run/secrets/${k.toLowerCase()}` : undefined })
		stage({ svc: s.id, field: `Variable ${k}`, from: was ? (was.secret ? '(secret)' : was.value) : '(not set)', to: secret ? (was ? '(secret, changed)' : '(secret)') : v || '(empty)' })
		setAdd(false)
		setK('')
		setV('')
		setSecret(false)
		setAsFile(false)
		setPath('')
	}
	return (
		<Panel id="set-env" title="Environment variables" hint="Three layers, each value shows where it comes from: automatic (made by Stackstead), shared by the environment, and the service's own. A service value wins over a shared one, and a shared one over an automatic one.">
			<div className="mb-3 flex flex-wrap gap-2">
				<Button variant="outline" size="sm" onClick={() => setAdd(true)}>
					<PlusIcon data-icon="inline-start" />
					Add
				</Button>
				<Button variant="outline" size="sm" onClick={() => setRaw(true)}>
					<FileTextIcon data-icon="inline-start" />
					Edit as .env
				</Button>
				<Button variant="outline" size="sm" onClick={() => toast('Production compared with staging: 3 keys differ, 1 is missing in staging (MAIL_FROM).')}>
					<GitCompareIcon data-icon="inline-start" />
					Compare environments
				</Button>
				<Button variant="ghost" size="sm" nativeButton={false} render={<a href={`#/project/${s.project}?env=${s.env}&tab=variables`} />}>
					Shared variables of {s.env}
				</Button>
			</div>
			<div className="-mx-4 overflow-x-auto border-y">
				<SimpleTable
					dense
					rows={rows}
					empty="No variables. Add one, or upload .env.example in Required variables below to list what the app needs."
					cols={[
						{
							h: 'Key',
							cell: (e) => (
								<>
									<span className={cn('font-mono text-[12px]', e.over && 'text-muted-foreground line-through')}>{e.key}</span>
									{e.file && <span className="block text-[11px] text-muted-foreground">Mounted as a file at {e.file}</span>}
								</>
							),
						},
						{
							h: 'Value',
							cell: (e) =>
								e.staged ? (
									<span className="font-mono text-[12px]">{e.staged.startsWith('(secret') ? (e.note === 'New' ? 'set' : 'set, changed') : e.staged === '(removed)' ? 'removed' : e.staged}</span>
								) : e.secret ? (
									<span className="inline-flex items-center gap-2">
										<span className={cn('font-mono text-[12px]', !shown.includes(e.key) && 'text-muted-foreground')}>{shown.includes(e.key) ? e.value : 'set'}</span>
										{!shown.includes(e.key) &&
											(admin ? (
												<button type="button" className="text-[12px] text-muted-foreground hover:underline" onClick={() => reveal(e.key)}>
													Reveal
												</button>
											) : (
												<span className="text-[11px] text-muted-foreground">Only admins can reveal</span>
											))}
									</span>
								) : (
									<span className="font-mono text-[12px] break-all">{e.value}</span>
								),
						},
						{ h: 'Source', cell: (e) => <Tag>{e.layer === 'Environment shared' ? 'Environment, shared' : e.layer}</Tag> },
						{
							h: <span className="sr-only">Notes</span>,
							cell: (e) =>
								e.staged ? (
									<Status tone="warn">Staged</Status>
								) : e.over ? (
									<span className="text-[12px] text-muted-foreground">Not used: {e.over === 'Service' ? 'the service' : 'a shared variable'} sets it</span>
								) : e.note === 'check' ? (
									<Status tone="ok">Key valid, checked 2 h ago</Status>
								) : e.note ? (
									<span className="text-[12px] text-muted-foreground">{e.note}</span>
								) : null,
						},
						{
							h: <span className="sr-only">Actions</span>,
							className: 'text-right',
							cell: (e) =>
								e.layer === 'Service' && !e.staged ? (
									<Button
										size="xs"
										variant="ghost"
										onClick={() => {
											stage({ svc: s.id, field: `Variable ${e.key}`, from: e.secret ? '(secret)' : e.value, to: '(removed)' })
											toast(`Staged: remove ${e.key}. It goes on the next deploy from the dashboard.`)
										}}
									>
										Remove
									</Button>
								) : null,
						},
					]}
				/>
			</div>
			<Hint className="mt-2">Secrets are encrypted, shown only as set, never written to logs, and hidden from the assistant and MCP clients. {admin ? 'As an admin you can reveal one; revealing is recorded in Activity.' : 'Only admins can reveal a secret.'}</Hint>

			<RequiredVars s={s} />

			<Dialog open={add} onOpenChange={setAdd}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Add variable</DialogTitle>
						<DialogDescription>Staged with your other changes. The app sees it after you deploy from the dashboard.</DialogDescription>
					</DialogHeader>
					<div className="space-y-3">
						<div className="space-y-1.5">
							<Label htmlFor="ev-k">Key</Label>
							<Input id="ev-k" className="font-mono" value={k} onChange={(e) => setK(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, '_'))} placeholder="API_URL" />
						</div>
						<div className="space-y-1.5">
							<Label htmlFor="ev-v">Value</Label>
							{asFile ? (
								<Textarea id="ev-v" rows={4} className="font-mono text-[12px]" value={v} onChange={(e) => setV(e.target.value)} />
							) : (
								<Input id="ev-v" className="font-mono" value={v} onChange={(e) => setV(e.target.value)} type={secret ? 'password' : 'text'} />
							)}
						</div>
						<label className="flex items-center gap-2 text-[13px]">
							<Checkbox checked={secret} onCheckedChange={(c) => setSecret(!!c)} /> Secret (encrypted, shown only as set, hidden from logs, the assistant and MCP clients)
						</label>
						<label className="flex items-center gap-2 text-[13px]">
							<Checkbox checked={asFile} onCheckedChange={(c) => setAsFile(!!c)} /> Mount as a file instead of an environment variable
						</label>
						{asFile && (
							<div className="space-y-1.5">
								<Label htmlFor="ev-path">Path inside the container</Label>
								<Input id="ev-path" className="font-mono" value={path} onChange={(e) => setPath(e.target.value)} placeholder={`/run/secrets/${k.toLowerCase() || 'name'}`} />
								<p className="text-[12px] text-muted-foreground">For apps that read a key or certificate from a file. The file is read only.</p>
							</div>
						)}
					</div>
					<DialogFooter>
						<Button variant="ghost" onClick={() => setAdd(false)}>
							Cancel
						</Button>
						<Button disabled={!k} onClick={stageVar}>
							Stage variable
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<Sheet open={raw} onOpenChange={setRaw}>
				<SheetContent side="right" className="w-full sm:max-w-lg">
					<SheetHeader>
						<SheetTitle>Edit {s.name} variables as .env</SheetTitle>
						<SheetDescription>Only service values are listed. Secrets stay hidden: leave a hidden value as it is to keep it.</SheetDescription>
					</SheetHeader>
					<div className="flex-1 px-4">
						<Textarea
							id="raw-env"
							aria-label=".env contents"
							className="h-[50dvh] font-mono text-[12px]"
							defaultValue={own
								.filter((e) => !e.file)
								.map((e) => `${e.key}=${e.secret ? '••••••••' : e.value}`)
								.join('\n')}
						/>
					</div>
					<SheetFooter className="flex-row justify-end">
						<Button variant="ghost" onClick={() => setRaw(false)}>
							Cancel
						</Button>
						<Button
							onClick={() => {
								stage({ svc: s.id, field: 'Variables (.env)', from: 'current', to: 'edited' })
								setRaw(false)
								toast('Staged. Deploy the changes from the bar at the top.')
							}}
						>
							Stage changes
						</Button>
					</SheetFooter>
				</SheetContent>
			</Sheet>
		</Panel>
	)
}

/** Names the app needs; a deploy from the dashboard is blocked while one is missing from every layer. */
function RequiredVars({ s }: { s: Service }) {
	const { ws, wsId, pending } = useApp()
	const st = useShip()
	const names = requiredOf(st, wsId, s)
	const have = allKeys(st, wsId, s, ws)
	for (const p of pending) if (p.svc === s.id && p.field.startsWith('Variable ') && p.to !== '(removed)') have.add(p.field.slice(9))
	const missing = names.filter((n) => !have.has(n))
	const [name, setName] = useState('')
	const file = useRef<HTMLInputElement>(null)
	const fromExample = (text: string) => {
		const found = text
			.split(/\r?\n/)
			.map((l) => l.trim())
			.filter((l) => l && !l.startsWith('#'))
			.map((l) => l.replace(/^export\s+/, '').split('=')[0].trim())
			.filter((n) => /^[A-Za-z_][A-Za-z0-9_]*$/.test(n))
		const next = [...new Set([...names, ...found])]
		setRequired(wsId, s, next)
		toast.success(`Took ${found.length} name${found.length === 1 ? '' : 's'} from .env.example (${next.length - names.length} new). Values in the file were ignored.`)
	}
	return (
		<div className="mt-5">
			<div className="mb-2 flex flex-wrap items-center justify-between gap-2">
				<div>
					<p className="text-[13px] font-medium">Required variables</p>
					<Hint>A deploy from the dashboard is blocked while one of these is missing from every layer.</Hint>
				</div>
				<div className="flex gap-1.5">
					<Button size="sm" variant="outline" onClick={() => file.current?.click()}>
						<FileUpIcon data-icon="inline-start" />
						Upload .env.example
					</Button>
					<input
						ref={file}
						type="file"
						accept=".example,.env,.txt,text/plain"
						className="hidden"
						onChange={(e) => {
							const f = e.target.files?.[0]
							if (f) void f.text().then(fromExample)
							e.target.value = ''
						}}
					/>
				</div>
			</div>
			{names.length === 0 ? (
				<p className="rounded-lg border border-dashed px-3 py-4 text-center text-[13px] text-muted-foreground">No required variables yet. Upload the app's .env.example: only the names are taken, the values are ignored.</p>
			) : (
				<>
					<ul className="flex flex-wrap gap-1.5">
						{names.map((n) => (
							<li key={n} className="inline-flex items-center gap-1.5 rounded border px-1.5 py-0.5 text-[12px]">
								<span className="font-mono">{n}</span>
								{have.has(n) ? <Status tone="ok">set</Status> : <Status tone="err">missing</Status>}
								<button type="button" aria-label={`Stop requiring ${n}`} className="text-muted-foreground hover:text-foreground" onClick={() => setRequired(wsId, s, names.filter((x) => x !== n))}>
									<XIcon className="size-3" />
								</button>
							</li>
						))}
					</ul>
					{missing.length > 0 && (
						<p className="mt-2 text-[13px]">
							<Status tone="err">Blocks the deploy</Status> <span className="text-muted-foreground">Missing {missing.join(', ')}. Add them above, or as shared variables of {s.env}.</span>
						</p>
					)}
				</>
			)}
			<form
				className="mt-2 flex flex-wrap gap-2"
				onSubmit={(e) => {
					e.preventDefault()
					const n = name.trim().toUpperCase()
					if (!n) return
					setRequired(wsId, s, [...new Set([...names, n])])
					setName('')
				}}
			>
				<Input aria-label="Required variable name" className="h-8 w-56 font-mono text-[12px]" placeholder="SMTP_HOST" value={name} onChange={(e) => setName(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, '_'))} />
				<Button type="submit" size="sm" variant="ghost" className="h-8">
					Add name
				</Button>
			</form>
		</div>
	)
}

/* ---------- Health check kinds ---------- */

const HEALTH: [value: string, label: string][] = [
	['HTTP GET', 'http: a path answers'],
	['TCP port', 'tcp: the port accepts connections'],
	['Command', 'command: exits with 0'],
	["The image's own", "the image's own check"],
	['Stays up for 10 seconds', 'stays up for 10 seconds (weak)'],
]

function HealthCheck({ s, lar }: { s: Service; lar: boolean }) {
	const [kind] = useStaged(s, 'Health check type', 'HTTP GET')
	return (
		<div className="space-y-2">
			<div className="flex flex-wrap gap-2">
				<SSelect s={s} field="Health check type" value="HTTP GET" options={HEALTH} className="w-64" />
				{kind === 'HTTP GET' && <SInput s={s} field="Health check path" value={lar ? '/api/health' : '/'} mono className="w-56" />}
				{kind === 'TCP port' && <SInput s={s} field="Health check port" value={String(s.port ?? 80)} className="w-24" />}
				{kind === 'Command' && <SInput s={s} field="Health check command" value={lar ? 'php artisan health:check' : 'curl -fs localhost/health'} mono className="w-64" />}
			</div>
			{kind === "The image's own" && <p className="text-[12px] text-muted-foreground">Uses the HEALTHCHECK written into the image. If the image has none, the deploy says so and uses "stays up for 10 seconds".</p>}
			{kind === 'Stays up for 10 seconds' && (
				<p className="text-[12px]">
					<Status tone="warn">Weak</Status> <span className="text-muted-foreground">Only checks that it does not stop in its first 10 seconds. A version that starts but cannot answer requests still goes live.</span>
				</p>
			)}
		</div>
	)
}

/* ---------- Copies and stopping ---------- */

/** Seconds from "30 s", "2 min", "90". */
const secs = (t: string) => {
	const m = t.trim().toLowerCase().match(/^(\d+(?:\.\d+)?)\s*(s|sec|secs|seconds?|m|min|mins|minutes?)?$/)
	if (!m) return null
	return +m[1] * (m[2] && m[2].startsWith('m') ? 60 : 1)
}

function CopiesSection({ s }: { s: Service }) {
	const [one] = useStaged(s, 'One copy at a time', 'Off')
	const [grace] = useStaged(s, 'Graceful stop', '30 s')
	const g = secs(grace)
	return (
		<Panel id="set-copies" title="Copies & stopping" hint="How copies are replaced on a deploy and how they are asked to stop.">
			<Rows>
				<Field label="One copy at a time" help="Off by default: the new copy starts next to the old one, so there is no downtime.">
					<div className="space-y-2">
						<SSwitch s={s} field="One copy at a time" on={false} />
						{one === 'On' && (
							<p className="text-[13px]">
								<Status tone="warn">Downtime on each deploy</Status>{' '}
								<span className="text-muted-foreground">Stops the old copy before starting the new one: a few seconds of downtime on each deploy. For apps that must never run twice, such as one using a SQLite file or a lock.</span>
							</p>
						)}
						{one !== 'On' && (s.replicas ?? 1) === 1 && <Hint>For apps that must never run twice, such as one using a SQLite file or a lock, turn this on.</Hint>}
					</div>
				</Field>
				<Field label="Graceful stop" help="How long a copy gets to finish open requests and work after it is asked to stop, before it is stopped hard. Default 30 s, up to 60 min.">
					<div className="space-y-1">
						<SInput s={s} field="Graceful stop" value="30 s" className="w-28" />
						{g == null ? (
							<p className="text-[12px] text-destructive">Write it like 30 s or 5 min.</p>
						) : g > 3600 ? (
							<p className="text-[12px] text-destructive">At most 60 min.</p>
						) : g < 1 ? (
							<p className="text-[12px] text-destructive">At least 1 s.</p>
						) : null}
					</div>
				</Field>
			</Rows>
		</Panel>
	)
}

/* ---------- Published ports ---------- */

function PublishedPorts({ s }: { s: Service }) {
	const { stage } = useApp()
	const [ports, setPorts] = useState<[host: string, inner: string, proto: string][]>([])
	const [host, setHost] = useState('')
	const [inner, setInner] = useState(String(s.port ?? 80))
	const [proto, setProto] = useState('tcp')
	return (
		<Field label="Published ports" help="Opens a port on the server straight to the app, around the web proxy. Only for non-HTTP traffic such as SMTP, game servers or MQTT.">
			{ports.length === 0 ? (
				<p className="text-[13px] text-muted-foreground">No published ports. The app is reached through its web address only.</p>
			) : (
				<ul className="space-y-1.5">
					{ports.map(([h, i, p]) => (
						<li key={`${h}/${p}`} className="flex flex-wrap items-center gap-2 text-[13px]">
							<span className="font-mono text-[12px]">
								{h} → {i}/{p}
							</span>
							<Status tone="warn">This port is open to the internet.</Status>
							<Button
								size="xs"
								variant="ghost"
								onClick={() => {
									setPorts((x) => x.filter((y) => y[0] !== h || y[2] !== p))
									stage({ svc: s.id, field: `Published port ${h}/${p}`, from: '(none)', to: '(none)' })
								}}
							>
								Remove
							</Button>
						</li>
					))}
				</ul>
			)}
			<form
				className="mt-2 flex flex-wrap items-center gap-2"
				onSubmit={(e) => {
					e.preventDefault()
					const n = Number(host)
					if (!Number.isInteger(n) || n < 1 || n > 65535) {
						toast.error('Enter a port between 1 and 65535.')
						return
					}
					if ([80, 443].includes(n)) {
						toast.error('Ports 80 and 443 belong to the web proxy. Add a domain instead.')
						return
					}
					setPorts((x) => [...x, [host, inner, proto]])
					stage({ svc: s.id, field: `Published port ${host}/${proto}`, from: '(none)', to: `${host} → ${inner}/${proto}` })
					setHost('')
				}}
			>
				<Input aria-label="Port on the server" className="h-8 w-24 text-[13px]" placeholder="2525" value={host} onChange={(e) => setHost(e.target.value.replace(/\D/g, ''))} />
				<span className="text-[13px] text-muted-foreground">to</span>
				<Input aria-label="Port in the app" className="h-8 w-24 text-[13px]" value={inner} onChange={(e) => setInner(e.target.value.replace(/\D/g, ''))} />
				<Pick label="Protocol" value={proto} onChange={setProto} options={['tcp', 'udp']} className="w-20" />
				<Button type="submit" size="sm" variant="outline" className="h-8">
					Publish port
				</Button>
			</form>
		</Field>
	)
}

/* ---------- Deploy group: release step and registry watching ---------- */

function DeployGroup({ s }: { s: Service }) {
	const { ws, wsId } = useApp()
	const st = useShip()
	const image = s.source?.type === 'image'
	const tag = s.source?.image?.split(':')[1] ?? 'latest'
	const [mode, setMode] = useStaged(s, 'Registry watching', s.name === 'booking-api' ? 'Version pattern' : image ? 'Follow a tag' : 'Off')
	const last = triggersOf(st, wsId, s, ws).find((t) => t.source === 'Registry')
	const group = [s.name, ...(s.workers ?? []).map((w) => w.name)]
	return (
		<>
			<Field label="Deploy group" help="Deploys always cover the whole group, so the app and its workers never run different versions.">
				<div className="flex flex-wrap gap-1">
					{group.map((g) => (
						<Tag key={g}>{g}</Tag>
					))}
				</div>
			</Field>
			<Field label="Release step" help="Runs once, before new copies start, while the old version keeps serving. Migrations must keep working with the previous version: add columns and tables, and remove them in a later release.">
				<SInput s={s} field="Release command" value={defaultRelease(s)} mono />
				<p className="mt-1 text-[12px] text-muted-foreground">
					For example <span className="font-mono">php artisan migrate --force</span>. Leave empty for none. If it fails, nothing changes for visitors.
				</p>
			</Field>
			<Field label="Registry watching" help="Stackstead checks the registry and deploys a new image on its own. Only the image changes; staged changes wait for a deploy from the dashboard.">
				<div className="space-y-2">
					<Segmented
						label="Registry watching"
						value={mode}
						onChange={setMode}
						options={[
							['Off', 'Off'],
							['Follow a tag', 'Follow a tag'],
							['Version pattern', 'Version pattern'],
						]}
					/>
					{mode === 'Follow a tag' && (
						<div className="space-y-1">
							<SInput s={s} field="Watched tag" value={tag} mono className="w-48" />
							<p className="text-[12px] text-muted-foreground">
								For example <span className="font-mono">latest</span>: deploys when it points at a new image.
							</p>
						</div>
					)}
					{mode === 'Version pattern' && (
						<div className="space-y-1">
							<SInput s={s} field="Version pattern" value="v2.*" mono className="w-48" />
							<p className="text-[12px] text-muted-foreground">
								For example <span className="font-mono">v*</span> or <span className="font-mono">v2.*</span>: deploys the newest matching version. Tags that do not match are ignored and listed in the trigger log.
							</p>
						</div>
					)}
					{mode !== 'Off' && (
						<div className="flex flex-wrap items-center gap-2 text-[13px]">
							<span className="text-muted-foreground">Check every</span>
							<SSelect s={s} field="Registry check every" value="5 minutes" options={['1 minute', '5 minutes', '15 minutes', '30 minutes', '1 hour']} className="w-32" />
						</div>
					)}
					{mode !== 'Off' && (
						<p className="text-[13px]">
							<span className="text-muted-foreground">Last check: </span>
							{last ? (
								<>
									{last.at}, <Status tone={last.outcome === 'failed' ? 'err' : last.outcome === 'deployed' ? 'ok' : 'idle'}>{last.outcome}</Status> <span className="text-muted-foreground">{last.reason}</span>
								</>
							) : (
								<span className="text-muted-foreground">Not checked yet. The first check runs a minute after you deploy this setting.</span>
							)}
						</p>
					)}
				</div>
			</Field>
		</>
	)
}

/* ---------- Schedule ---------- */

function ScheduleSection({ s }: { s: Service }) {
	const { wsId, stage, pending, server } = useApp()
	const st = useShip()
	const live = scheduleOf(st, wsId, s)
	const p = pending.find((x) => x.svc === s.id && x.field === 'Schedule')
	const current = p ? (p.to === '(none)' ? null : p.to) : (live?.when ?? null)
	const [text, setText] = useState(current ?? 'every day at 03:00')
	const parsed = parseSchedule(text)
	const tz = `${server(s.server)?.name ?? s.server}: UTC`
	const from = live?.when ?? '(none)'
	return (
		<Panel id="set-schedule" title="Schedule" hint="A service with a schedule is not kept running. It starts for each run and stops when the command exits.">
			<Rows>
				<Field label="Run on a schedule" help="If a run is still going when the next one is due, the next one is skipped.">
					<div className="flex flex-wrap items-center gap-3">
						<Switch aria-label="Run on a schedule" checked={current != null} onCheckedChange={(c) => stage({ svc: s.id, field: 'Schedule', from, to: c ? (parsed ? text : 'every day at 03:00') : '(none)' })} />
						{live && (
							<a href={`#/service/${s.id}?tab=runs`} className="text-[13px] underline decoration-border underline-offset-2">
								See its runs
							</a>
						)}
						{p && <Status tone="warn">Staged</Status>}
					</div>
				</Field>
				{current != null && (
					<>
						<Field label="When" help="Cron, like 0 3 * * *, or plain words, like every day at 03:00 or every 15 minutes. In the server's time zone.">
							<div className="space-y-1">
								<div className="flex flex-wrap gap-2">
									<Input aria-label="Schedule" className={cn('h-8 w-64 font-mono text-[13px]', p && changed)} value={text} onChange={(e) => setText(e.target.value)} />
									<Button size="sm" variant="outline" className="h-8" disabled={!parsed || text === current} onClick={() => stage({ svc: s.id, field: 'Schedule', from, to: text.trim() })}>
										Stage schedule
									</Button>
								</div>
								{parsed ? (
									<p className="text-[12px] text-muted-foreground">
										Understood as <span className="font-mono">{parsed.cron}</span> ({parsed.words}, in the server's time zone, {tz}).
									</p>
								) : (
									<p className="text-[12px] text-destructive">Not understood. Write cron like 0 3 * * *, or words like every day at 03:00 or every 15 minutes.</p>
								)}
							</div>
						</Field>
						<Field label="Command" help="Leave empty to run the image's own command.">
							<SInput s={s} field="Job command" value={s.id === 'booking-cleanup' ? 'php artisan bookings:prune --months=18' : ''} mono />
						</Field>
						<Field label="Time limit" help="A run that goes past it is stopped and marked timed out.">
							<SSelect s={s} field="Job time limit" value="30 minutes" options={['5 minutes', '30 minutes', '1 hour', '6 hours']} className="w-36" />
						</Field>
					</>
				)}
			</Rows>
		</Panel>
	)
}

/* ---------- Workers and scheduled jobs ---------- */

type Job = [name: string, cron: string, words: string, cmd: string, ok: boolean, last: string]

function JobsSection({ s, lar, wp }: { s: Service; lar: boolean; wp: boolean }) {
	const { stage } = useApp()
	const [jobs, setJobs] = useState<Job[]>(() =>
		lar
			? [
					['Prune old tokens', '0 3 * * *', 'daily 03:00', 'php artisan sanctum:prune-expired', true, 'OK, 7 h ago'],
					['Send reminders', '*/5 * * * *', 'every 5 min', 'php artisan reminders:send', true, 'OK, 2 min ago'],
				]
			: wp
				? [['WP-Cron', '*/5 * * * *', 'every 5 min', 'wp cron event run --due-now', true, 'OK, 1 min ago']]
				: [],
	)
	const [open, setOpen] = useState(false)
	const [name, setName] = useState('')
	const [when, setWhen] = useState('every Monday at 9')
	const [cmd, setCmd] = useState('')
	return (
		<Panel id="set-jobs" title="Workers & scheduled jobs">
			{s.workers && s.workers.length ? (
				<div className="-mx-4 -mt-4 overflow-x-auto border-b">
					<SimpleTable
						rows={s.workers}
						cols={[
							{ h: 'Worker', cell: (w) => <b>{w.name}</b> },
							{ h: 'Command', cell: (w) => <span className="font-mono text-[12px]">{w.cmd}</span> },
							{ h: 'Replicas', cell: (w) => w.replicas },
							{ h: 'Status', cell: () => <Status tone="ok">Running</Status> },
						]}
					/>
				</div>
			) : (
				<p className="text-[13px] text-muted-foreground">No workers.</p>
			)}
			<p className="mt-4 mb-2 text-[13px] font-medium">Scheduled jobs</p>
			<div className="-mx-4 overflow-x-auto border-y">
				<SimpleTable
					rows={jobs}
					empty="No scheduled jobs."
					cols={[
						{ h: 'Name', cell: (j) => j[0] },
						{
							h: 'Schedule',
							cell: (j) => (
								<>
									<span className="font-mono text-[12px]">{j[1]}</span> <span className="text-[12px] text-muted-foreground">{j[2]}</span>
								</>
							),
						},
						{ h: 'Command', cell: (j) => <span className="font-mono text-[12px]">{j[3]}</span> },
						{ h: 'Last run', cell: (j) => <Status tone={j[4] ? 'ok' : 'idle'}>{j[5]}</Status> },
					]}
				/>
			</div>
			<Button variant="outline" size="sm" className="mt-3" onClick={() => setOpen(true)}>
				<PlusIcon data-icon="inline-start" />
				Add job
			</Button>
			<Dialog open={open} onOpenChange={setOpen}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>New scheduled job</DialogTitle>
						<DialogDescription>Runs a command inside {s.name} on a schedule. Write the schedule as cron or in plain words.</DialogDescription>
					</DialogHeader>
					<div className="space-y-3">
						<div className="space-y-1.5">
							<Label htmlFor="job-n">Name</Label>
							<Input id="job-n" value={name} onChange={(e) => setName(e.target.value)} placeholder="Weekly report" />
						</div>
						<div className="space-y-1.5">
							<Label htmlFor="job-w">Schedule</Label>
							<Input id="job-w" value={when} onChange={(e) => setWhen(e.target.value)} />
							<p className="text-[12px] text-muted-foreground">
								Understood as <span className="font-mono">0 9 * * 1</span> (every Monday at 09:00, Africa/Lagos).
							</p>
						</div>
						<div className="space-y-1.5">
							<Label htmlFor="job-c">Command</Label>
							<Input id="job-c" className="font-mono" value={cmd} onChange={(e) => setCmd(e.target.value)} placeholder={lar ? 'php artisan report:weekly' : 'node scripts/report.js'} />
						</div>
						<div className="space-y-1.5">
							<Label>Timeout</Label>
							<Pick label="Timeout" options={['5 minutes', '15 minutes', '1 hour']} className="w-40" />
						</div>
					</div>
					<DialogFooter>
						<Button variant="ghost" onClick={() => setOpen(false)}>
							Cancel
						</Button>
						<Button
							disabled={!name || !cmd}
							onClick={() => {
								setJobs((x) => [...x, [name, '0 9 * * 1', when, cmd, false, 'Not run yet']])
								stage({ svc: s.id, field: `Scheduled job ${name}`, from: '(none)', to: when })
								setOpen(false)
								setName('')
								setCmd('')
							}}
						>
							Stage job
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</Panel>
	)
}

/* ---------- Danger zone ---------- */

function DangerZone({ s, onAction }: { s: Service; onAction: (a: ActionSpec) => void }) {
	const { ws, update, go } = useApp()
	const [del, setDel] = useState(false)
	const [rename, setRename] = useState(false)
	const [typed, setTyped] = useState('')
	const [newName, setNewName] = useState(s.name)
	const [vols, setVols] = useState(false)
	const others = ws.servers.filter((x) => x.id !== s.server && x.role !== 'Builds')
	const target = useRef(others[0]?.name ?? '')
	const rows: [title: string, desc: string, button: string, run: () => void][] = [
		[
			'Transfer to another server',
			'Copies volumes, then switches. Downtime under a minute.',
			'Transfer',
			() =>
				others.length === 0
					? toast(`${s.server} is the only app server in this workspace. Add a server first, then transfer.`, { action: { label: 'Add server', onClick: () => go('#/servers?add=1') } })
					: onAction({
					title: `Transfer ${s.name}`,
					desc: 'Copies volumes, then switches. Downtime under a minute.',
					body: <Pick label="Target server" defaultValue={target.current} onChange={(v) => (target.current = v)} options={others.map((x) => x.name)} className="w-full" />,
					steps: ['Copying volumes (first pass, app keeps running)', 'Stopping briefly and copying the last changes', 'Starting on the new server', 'Health check passed', 'Switching traffic'],
					confirm: 'Transfer',
					icon: 'ph-arrows-left-right',
					onDone: () => {
						const dest = ws.servers.find((x) => x.name === target.current)
						update((w) => {
							const x = w.services.find((y) => y.id === s.id)
							if (x && dest) x.server = dest.id
							logActivity(w, `transferred to ${target.current}`, s.name)
						})
						toast.success(`${s.name} now runs on ${target.current}. Downtime was 38 seconds.`)
					},
				}),
		],
		['Rename service', 'Changes its internal address. Linked services are updated.', 'Rename', () => setRename(true)],
		['Delete service', 'Stops it and removes containers. A final backup is kept for 30 days. Volumes are kept unless you choose otherwise.', 'Delete', () => setDel(true)],
	]
	return (
		<section id="set-danger" className="scroll-mt-28 rounded-xl border border-rose-200 bg-card dark:border-rose-900/60">
			<div className="border-b border-rose-200 px-4 py-2.5 dark:border-rose-900/60">
				<h2 className="text-sm font-semibold text-rose-700 dark:text-rose-400">Danger zone</h2>
			</div>
			<div className="divide-y divide-rose-100 dark:divide-rose-900/40">
				{rows.map(([t, d, b, run]) => (
					<div key={t} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
						<div>
							<p className="text-[13px] font-medium">{t}</p>
							<p className="text-[12px] text-muted-foreground">{d}</p>
						</div>
						<Button size="sm" variant={b === 'Delete' ? 'destructive' : 'outline'} onClick={run}>
							{b}
						</Button>
					</div>
				))}
			</div>

			<Dialog open={rename} onOpenChange={setRename}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Rename {s.name}</DialogTitle>
						<DialogDescription>
							Its internal address becomes {newName}:{s.port}. Services that link to it are updated on their next deploy.
						</DialogDescription>
					</DialogHeader>
					<Input aria-label="New name" className="font-mono" value={newName} onChange={(e) => setNewName(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, '-'))} />
					<DialogFooter>
						<Button variant="ghost" onClick={() => setRename(false)}>
							Cancel
						</Button>
						<Button
							disabled={!newName || newName === s.name}
							onClick={() => {
								update((w) => {
									const x = w.services.find((y) => y.id === s.id)
									if (x) x.name = newName
									logActivity(w, `renamed ${s.name} to ${newName}`, newName)
								})
								setRename(false)
								toast.success(`Renamed to ${newName}.`)
							}}
						>
							Rename
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>

			<AlertDialog
				open={del}
				onOpenChange={(o) => {
					setDel(o)
					if (!o) setTyped('')
				}}
			>
				<AlertDialogContent className="data-[size=default]:sm:max-w-md">
					<AlertDialogHeader>
						<AlertDialogTitle>Delete {s.name}?</AlertDialogTitle>
						<AlertDialogDescription>It stops and its containers are removed. A final backup is kept for 30 days.</AlertDialogDescription>
					</AlertDialogHeader>
					<div className="space-y-3">
						<div className="space-y-1.5">
							<Label htmlFor="del-name">
								Type <b className="font-mono">{s.name}</b> to confirm
							</Label>
							<Input id="del-name" className="font-mono" value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" />
						</div>
						<label className="flex items-center gap-2 text-[13px]">
							<Checkbox checked={vols} onCheckedChange={(c) => setVols(!!c)} /> Also delete its volumes (cannot be undone)
						</label>
					</div>
					<AlertDialogFooter>
						<AlertDialogCancel>Keep it</AlertDialogCancel>
						<Button
							variant="destructive"
							disabled={typed.trim() !== s.name}
							onClick={() => {
								const proj = s.project
								const env = s.env
								update((w) => {
									w.services = w.services.filter((x) => x.id !== s.id)
									w.domains = w.domains.filter((d) => d.svc !== s.id)
									logActivity(w, `deleted the service${vols ? ' and its volumes' : ''}`, s.name)
								})
								setDel(false)
								toast(`Deleted ${s.name}. A final backup is kept for 30 days${vols ? '' : ', and its volumes are kept'}.`)
								go(`#/project/${proj}?env=${env}`)
							}}
						>
							Delete service
						</Button>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</section>
	)
}
