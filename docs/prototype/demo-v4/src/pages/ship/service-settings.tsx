// Service settings (demo v2): one page with a scroll-spy table of contents.
// Changes are staged with useApp().stage and go live together from the bar at
// the top ("Deploy changes"); nothing changes on the server before that.
import { CopyIcon, FileTextIcon, GitCompareIcon, PlusIcon } from 'lucide-react'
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
import { ActionDialog, type ActionSpec, Field, logActivity, type Option, Pick, Rows } from './common'

const SECTIONS: [id: string, label: string][] = [
	['source', 'Source & build'],
	['domains', 'Domains & routing'],
	['env', 'Environment variables'],
	['storage', 'Storage'],
	['health', 'Health check'],
	['resources', 'Resources & scaling'],
	['jobs', 'Workers & scheduled jobs'],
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
						<Field label="Release command" help="Runs once per deploy, before traffic switches. If it fails, the old version keeps running.">
							<SInput s={s} field="Release command" value={lar ? 'php artisan migrate --force' : ''} mono />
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
							<div className="flex flex-wrap gap-2">
								<SSelect s={s} field="Health check type" value="HTTP GET" options={['HTTP GET', 'Command', 'TCP port']} className="w-28" />
								<SInput s={s} field="Health check path" value={lar ? '/api/health' : '/'} mono className="w-56" />
							</div>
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

				<JobsSection s={s} lar={lar} wp={wp} />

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
					</Rows>
				</Panel>

				<Panel id="set-deploy" title="Deploy behaviour">
					<Rows>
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

type Env = [key: string, value: string, from: string, secret: boolean, note: string]

function EnvSection({ s }: { s: Service }) {
	const { stage, update } = useApp()
	const db = s.depends?.find((d) => /db/.test(d)) ?? `${s.name}-db`
	const [envs, setEnvs] = useState<Env[]>(() => [
		['APP_ENV', s.env === 'production' ? 'production' : s.env, 'Environment', false, ''],
		['APP_KEY', 'base64:Zk9…', 'Service', true, ''],
		['DB_HOST', db, 'Service', false, `Linked to ${db}`],
		['DB_PASSWORD', '••••••••', 'Service', true, `Linked to ${db}`],
		['CACHE_DRIVER', 'redis', 'Service', false, ''],
		['STRIPE_SECRET_KEY', 'sk_••••', 'Service', true, 'check'],
		['MAIL_FROM', 'hello@harbourpine.example', 'Project', false, ''],
		['TZ', 'Africa/Lagos', 'Workspace', false, ''],
	])
	const [shown, setShown] = useState<string[]>([])
	const [add, setAdd] = useState(false)
	const [raw, setRaw] = useState(false)
	const [k, setK] = useState('')
	const [v, setV] = useState('')
	const [secret, setSecret] = useState(false)
	const reveal = (key: string) => {
		setShown((x) => [...x, key])
		update((w) => logActivity(w, `revealed the secret ${key}`, s.name))
		toast('Revealing secrets is logged in Activity.')
	}
	const REVEALED: Record<string, string> = { APP_KEY: 'base64:Zk9qL2xB0x1d7Qw==', DB_PASSWORD: 'p4Rk-Gl3n-77x', STRIPE_SECRET_KEY: 'sk_live_51H…9fQ' }
	return (
		<Panel id="set-env" title="Environment variables">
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
			</div>
			<div className="-mx-4 overflow-x-auto border-y">
				<SimpleTable
					dense
					rows={envs}
					cols={[
						{ h: 'Key', cell: (e) => <span className="font-mono text-[12px]">{e[0]}</span> },
						{
							h: 'Value',
							cell: (e) => (
								<span className="inline-flex items-center gap-2">
									<span className={cn('font-mono text-[12px]', e[3] && !shown.includes(e[0]) && 'text-muted-foreground')}>{e[3] && shown.includes(e[0]) ? (REVEALED[e[0]] ?? e[1]) : e[1]}</span>
									{e[3] && !shown.includes(e[0]) && (
										<button type="button" className="text-[12px] text-muted-foreground hover:underline" onClick={() => reveal(e[0])}>
											reveal
										</button>
									)}
								</span>
							),
						},
						{ h: 'From', cell: (e) => <Tag>{e[2]}</Tag> },
						{ h: <span className="sr-only">Notes</span>, cell: (e) => (e[4] === 'check' ? <Status tone="ok">Key valid, checked 2 h ago</Status> : e[4] ? <span className="text-[12px] text-muted-foreground">{e[4]}</span> : null) },
					]}
				/>
			</div>
			<Hint className="mt-2">A service value overrides environment, project and workspace values with the same key. Secrets are encrypted, never shown in logs, and hidden from the assistant and MCP clients.</Hint>

			<Dialog open={add} onOpenChange={setAdd}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Add variable</DialogTitle>
						<DialogDescription>Staged with your other changes. The app sees it after you deploy.</DialogDescription>
					</DialogHeader>
					<div className="space-y-3">
						<div className="space-y-1.5">
							<Label htmlFor="ev-k">Key</Label>
							<Input id="ev-k" className="font-mono" value={k} onChange={(e) => setK(e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, '_'))} placeholder="API_URL" />
						</div>
						<div className="space-y-1.5">
							<Label htmlFor="ev-v">Value</Label>
							<Input id="ev-v" className="font-mono" value={v} onChange={(e) => setV(e.target.value)} type={secret ? 'password' : 'text'} />
						</div>
						<label className="flex items-center gap-2 text-[13px]">
							<Checkbox checked={secret} onCheckedChange={(c) => setSecret(!!c)} /> Secret (encrypted, hidden from logs, the assistant and MCP clients)
						</label>
					</div>
					<DialogFooter>
						<Button variant="ghost" onClick={() => setAdd(false)}>
							Cancel
						</Button>
						<Button
							disabled={!k}
							onClick={() => {
								setEnvs((x) => [...x.filter((e) => e[0] !== k), [k, secret ? '••••••••' : v, 'Service', secret, '']])
								stage({ svc: s.id, field: `Variable ${k}`, from: '(not set)', to: secret ? '(secret)' : v || '(empty)' })
								setAdd(false)
								setK('')
								setV('')
								setSecret(false)
							}}
						>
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
							defaultValue={envs
								.filter((e) => e[2] === 'Service')
								.map((e) => `${e[0]}=${e[1]}`)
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
