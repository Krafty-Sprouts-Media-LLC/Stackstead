// The server page's tabs other than Overview (demo v2's infra.js): services,
// Docker, proxy and certificates, security, maintenance, terminal, settings
// (with Remove server, which asks for the server's name).
import { EllipsisIcon, FileCodeIcon, PlusIcon } from 'lucide-react'
import { type KeyboardEvent, useRef, useState } from 'react'
import { toast } from 'sonner'
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { A, EmptyState, Explain, Facts, Hint, Meter, Panel, SimpleTable, Status, StatusPill, SvcStatus, Tag } from '../../components/kit'
import type { Server, Service, ServiceStatus } from '../../data/types'
import { useApp } from '../../state'
import { BarRow, Choice, conn, Row, Rows, Segmented } from './common'
import { helperVersion, PROXY_VERSION, useP2 } from './phase2'
import { HelperWord, UpdateHelperButton } from './server-phase2'

/** For tabs that need a connected helper. */
export function NotYet({ s }: { s: Server }) {
	return (
		<Panel pad={false}>
			<EmptyState icon="ph-plugs" title="Nothing to show yet" text={`This appears once the helper on ${s.name} connects. Run the install command on the machine as root.`} />
		</Panel>
	)
}

/** A switch that says what changed. */
function Toggle({ label, on: on0, says }: { label: string; on: boolean; says: (on: boolean) => string }) {
	const [on, setOn] = useState(on0)
	return (
		<Switch
			aria-label={label}
			checked={on}
			onCheckedChange={(v) => {
				setOn(v)
				toast(says(v))
			}}
		/>
	)
}

export function ServicesTab({ s, svcs }: { s: Server; svcs: Service[] }) {
	const { project, go } = useApp()
	if (!svcs.length)
		return (
			<Panel pad={false}>
				<EmptyState
					icon="ph-stack"
					title="No services on this server"
					text={s.role === 'Builds' ? `${s.name} only builds images. Apps run on your other servers, so builds never slow them down.` : 'Deploy an app or database and pick this server, or move one here from its settings.'}
				/>
			</Panel>
		)
	return (
		<Panel pad={false}>
			<div className="overflow-x-auto">
				<SimpleTable
					rows={svcs}
					onRow={(x) => go(`#/${x.kind === 'database' ? 'database' : 'service'}/${x.id}`)}
					cols={[
						{
							h: 'Service',
							cell: (x) => (
								<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
									<A to={`#/${x.kind === 'database' ? 'database' : 'service'}/${x.id}`}>{x.name}</A> <Tag>{x.env}</Tag>
								</span>
							),
						},
						{ h: 'Project', cell: (x) => project(x.project)?.name },
						{ h: 'Status', cell: (x) => <SvcStatus status={x.status} /> },
						{ h: 'CPU', cell: (x) => `${x.cpu}%` },
						{ h: 'Memory', cell: (x) => <span className="whitespace-nowrap">{`${x.memMb} / ${x.memLimitMb} MB`}</span> },
						{ h: 'Share of server memory', className: 'w-40', cell: (x) => <Meter pct={(x.memMb / (s.ram * 1024)) * 100} warnAt={30} errAt={50} label={`${x.name} share of memory`} /> },
					]}
				/>
			</div>
		</Panel>
	)
}

export function DockerTab({ s, svcs }: { s: Server; svcs: Service[] }) {
	const p2 = useP2()
	const ctrs: { n: string; img: string; st: ServiceStatus; cpu: number; mem: number; up: string }[] = svcs
		.flatMap((x) =>
			Array.from({ length: x.replicas || 1 }, (_, i) => ({
				n: `${x.name}-${i + 1}`,
				img: x.source ? (x.source.image ?? `registry.local/${x.name}`) : (x.engine ?? x.type),
				st: x.status,
				cpu: x.cpu,
				mem: x.memMb,
				up: '1 h 22 m',
			})),
		)
		.concat([
			{ n: 'stackstead-helper', img: `stackstead/helper:${helperVersion(p2, s)}`, st: 'healthy', cpu: 1, mem: 38, up: s.uptime },
			{ n: 'caddy', img: `caddy:${PROXY_VERSION.replace('Caddy v', '')}`, st: 'healthy', cpu: 1, mem: 44, up: s.uptime },
		])
	const vols = svcs.reduce((a, x) => a + (x.volumes ?? []).length, 0) + svcs.filter((x) => x.kind === 'database').length
	const act = (what: string, n: string) => toast(`${what} for ${n} (demo).`)
	return (
		<>
			<div className="mb-4 grid grid-cols-2 gap-4 md:grid-cols-4">
				{(
					[
						['Containers', `${ctrs.length} running`],
						['Images', '23, 9 unused (3.4 GB)'],
						['Volumes', `${vols} in use`],
						['Build cache', s.id === 'edge-01' ? '11.2 GB' : '1.4 GB'],
					] as const
				).map(([k, v]) => (
					<Panel key={k} className="[&>div]:p-3.5">
						<div className="text-[12px] text-muted-foreground">{k}</div>
						<div className="mt-0.5 font-semibold">{v}</div>
					</Panel>
				))}
			</div>
			<Panel title="Containers" pad={false} hint="Raw Docker view for experts. Day to day, manage services from their own pages.">
				<div className="overflow-x-auto">
					<SimpleTable
						dense
						rows={ctrs}
						cols={[
							{ h: 'Name', cell: (c) => <span className="font-mono text-[12px]">{c.n}</span> },
							{ h: 'Image', cell: (c) => <span className="font-mono text-[12px] text-muted-foreground">{c.img}</span> },
							{ h: 'State', cell: (c) => <SvcStatus status={c.st} /> },
							{ h: 'CPU', cell: (c) => `${c.cpu}%` },
							{ h: 'Memory', cell: (c) => <span className="whitespace-nowrap">{c.mem} MB</span> },
							{ h: 'Up', cell: (c) => <span className="whitespace-nowrap">{c.up}</span> },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (c) => (
									<DropdownMenu>
										<DropdownMenuTrigger render={<Button variant="ghost" size="icon-xs" aria-label={`Actions for ${c.n}`} />}>
											<EllipsisIcon />
										</DropdownMenuTrigger>
										<DropdownMenuContent align="end">
											<DropdownMenuItem onClick={() => act('Showing logs', c.n)}>Logs</DropdownMenuItem>
											<DropdownMenuItem onClick={() => toast(`Restarted ${c.n}.`)}>Restart</DropdownMenuItem>
											<DropdownMenuItem onClick={() => act('Inspect output', c.n)}>Inspect</DropdownMenuItem>
											<DropdownMenuItem onClick={() => act('File browser', c.n)}>Browse files</DropdownMenuItem>
										</DropdownMenuContent>
									</DropdownMenu>
								),
							},
						]}
					/>
				</div>
			</Panel>
		</>
	)
}

export function ProxyTab({ s }: { s: Server }) {
	const { ws, svc } = useApp()
	const [config, setConfig] = useState(false)
	const doms = ws.domains.filter((d) => svc(d.svc)?.server === s.id)
	const renew = doms.filter((d) => d.expires).map((d) => d.expires as number)
	const caddy = doms
		.map((d) => {
			const x = svc(d.svc)
			if (d.redirect) return `${d.host} {\n\tredir https://${d.redirect.replace(/^301 to /, '')}{uri} permanent\n}`
			return `${d.host} {\n\tencode zstd gzip\n\treverse_proxy ${x?.name}:${x?.port ?? 80}\n}`
		})
		.join('\n\n')
	return (
		<>
			<Facts
				items={[
					['Proxy', `${PROXY_VERSION}, embedded`],
					['Status', <Status tone="ok">Running</Status>],
					['Routes', String(doms.length)],
					['Certificates', `${renew.length} valid`],
					['Next renewal', renew.length ? `In ${Math.max(1, Math.min(...renew) - 30)} days (auto)` : 'n/a'],
					['HTTP/3', 'On'],
				]}
			/>
			<Panel
				className="mt-5"
				title="Routes"
				pad={false}
				actions={
					<Button size="sm" variant="outline" onClick={() => setConfig(true)}>
						<FileCodeIcon data-icon="inline-start" />
						View config
					</Button>
				}
			>
				<div className="overflow-x-auto">
					<SimpleTable
						rows={doms}
						empty="No addresses point to services on this server yet. Add one under Domains & HTTPS."
						cols={[
							{ h: 'Address', cell: (d) => <span className="font-mono text-[12px]">{d.host}</span> },
							{ h: 'Goes to', cell: (d) => <span className="font-mono text-[12px]">{`${svc(d.svc)?.name}:${svc(d.svc)?.port ?? 80}`}</span> },
							{ h: 'Certificate', cell: (d) => (d.expires ? `${d.cert}, ${d.expires} days left` : <Status tone="idle">Waiting for DNS</Status>) },
							{ h: 'Redirect', cell: (d) => d.redirect ?? '' },
						]}
					/>
				</div>
			</Panel>
			<Dialog open={config} onOpenChange={setConfig}>
				<DialogContent className="sm:max-w-2xl">
					<DialogHeader>
						<DialogTitle>Proxy configuration on {s.name}</DialogTitle>
						<DialogDescription>Generated from your services and domains, read-only. Put anything extra in the advanced overrides file; it is kept across changes.</DialogDescription>
					</DialogHeader>
					<pre className="max-h-[50vh] overflow-auto rounded-md bg-zinc-950 p-3 font-mono text-[12px] leading-relaxed text-zinc-200">
						{`# Generated by Stackstead. Do not edit; changes are overwritten.\n{\n\temail ops@harbourpine.example\n\tservers {\n\t\tprotocols h1 h2 h3\n\t}\n}\n\n${caddy || '# No routes yet'}\n\nimport /etc/stackstead/caddy/overrides/*.caddy`}
					</pre>
					<DialogFooter>
						<Button variant="outline" onClick={() => toast('Opened overrides/custom.caddy in the editor (demo).')}>
							Edit overrides
						</Button>
						<Button onClick={() => setConfig(false)}>Done</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	)
}

export function SecurityTab({ s }: { s: Server }) {
	const [rules, setRules] = useState<[string, string, string, string][]>([
		['22', 'SSH', 'Your IPs only (2)', 'Emergency access'],
		['80', 'HTTP', 'Anywhere', 'Redirects to HTTPS, certificate checks'],
		['443', 'HTTPS', 'Anywhere', 'Your websites and APIs'],
	])
	const [adding, setAdding] = useState(false)
	const [port, setPort] = useState('')
	const [from, setFrom] = useState('')
	const [why, setWhy] = useState('')
	const [installing, setInstalling] = useState(false)
	const [updates, setUpdates] = useState<[string, string, string][]>([
		['openssl', '3.0.13-0ubuntu3.6', 'Security'],
		['linux-image-generic', '6.8.0-88', 'Security'],
		['curl', '8.5.0-2ubuntu10.7', 'Regular'],
	])
	return (
		<div className="grid gap-5 xl:grid-cols-2">
			<Panel
				title="Firewall"
				actions={
					<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						Add rule
					</Button>
				}
			>
				<div className="-mx-4 -mt-4 overflow-x-auto">
					<SimpleTable
						rows={rules}
						cols={[
							{ h: 'Port', cell: (f) => <span className="font-mono">{f[0]}</span> },
							{ h: 'Allows', cell: (f) => f[1] },
							{ h: 'From', cell: (f) => f[2] },
							{ h: 'Why', cell: (f) => <span className="text-[12px] text-muted-foreground">{f[3]}</span> },
						]}
					/>
				</div>
				<Hint className="mt-2">Everything else is closed. The helper connects out to the control server, so no extra port is opened for it.</Hint>
			</Panel>
			<Panel title="SSH and logins">
				<Rows>
					<Row label="Password logins" help="Off: only SSH keys can log in.">
						<Toggle label="Password logins" on={false} says={(on) => (on ? 'Password logins are on. Keys are safer; consider turning this off again.' : 'Password logins are off. Only SSH keys can log in.')} />
					</Row>
					<Row label="Root login">
						<Toggle label="Root login" on={false} says={(on) => (on ? 'Root can log in over SSH.' : 'Root login over SSH is off.')} />
					</Row>
					<Row label="Block repeated failed logins" help="312 addresses blocked in the last 7 days.">
						<Toggle label="Block repeated failed logins" on says={(on) => (on ? 'Repeated failed logins are blocked again.' : 'Failed logins are no longer blocked.')} />
					</Row>
					<Row label="Authorised keys">2 keys: kingsley@laptop, adaeze@workstation</Row>
				</Rows>
			</Panel>
			<Panel
				title="System updates"
				actions={
					updates.length > 0 && (
						<Button
							size="sm"
							variant="outline"
							disabled={installing}
							onClick={() => {
								setInstalling(true)
								setTimeout(() => {
									setInstalling(false)
									setUpdates((u) => u.filter((p) => p[0] === 'linux-image-generic'))
									toast.success(`Installed ${updates.length} updates on ${s.name}. The kernel update applies at the next reboot.`)
								}, 1600)
							}}
						>
							{installing ? 'Installing' : 'Install now'}
						</Button>
					)
				}
			>
				<div className="-mx-4 -mt-4 overflow-x-auto">
					<SimpleTable
						rows={updates}
						empty="Up to date."
						cols={[
							{ h: 'Package', cell: (p) => <span className="font-mono text-[12px]">{p[0]}</span> },
							{ h: 'Update', cell: (p) => <span className="font-mono text-[12px]">{p[1]}</span> },
							{ h: 'Type', cell: (p) => (p[2] === 'Security' ? <Status tone="warn">Security</Status> : <Tag>{p[2]}</Tag>) },
						]}
					/>
				</div>
				<Hint className="mt-2">Security updates install automatically every night. Updates that need a reboot wait for the maintenance window.</Hint>
			</Panel>
			<Panel title="Maintenance window">
				<Rows>
					<Row label="When" help="Reboots and risky maintenance only happen in this window.">
						<Choice label="Maintenance window" className="w-64" options={['Sundays 04:00 to 05:00 (WAT)', 'Daily 03:00 to 04:00']} onChange={(v) => toast(`Maintenance window: ${v}.`)} />
					</Row>
					<Row label="Pending reboot">
						<Status tone="warn">Yes, kernel update</Status>
					</Row>
					<Row label="Notify before" help="24 hours before, by email">
						<Toggle label="Notify before maintenance" on says={(on) => (on ? 'You are emailed 24 hours before maintenance.' : 'No email before maintenance.')} />
					</Row>
				</Rows>
			</Panel>
			<Dialog open={adding} onOpenChange={setAdding}>
				<DialogContent className="sm:max-w-md">
					<DialogHeader>
						<DialogTitle>Add firewall rule</DialogTitle>
						<DialogDescription>Opens one port on {s.name}. Everything not listed stays closed.</DialogDescription>
					</DialogHeader>
					<div className="space-y-3 text-[13px]">
						<div>
							<label htmlFor="fw-port" className="mb-1 block font-medium">
								Port
							</label>
							<Input id="fw-port" inputMode="numeric" value={port} onChange={(e) => setPort(e.target.value.replace(/[^\d-]/g, ''))} placeholder="5432" className="w-32 font-mono" />
						</div>
						<div>
							<label htmlFor="fw-from" className="mb-1 block font-medium">
								From
							</label>
							<Input id="fw-from" value={from} onChange={(e) => setFrom(e.target.value)} placeholder="203.0.113.7 or Anywhere" />
						</div>
						<div>
							<label htmlFor="fw-why" className="mb-1 block font-medium">
								Why (for whoever reads this later)
							</label>
							<Input id="fw-why" value={why} onChange={(e) => setWhy(e.target.value)} placeholder="Office access to the database" />
						</div>
					</div>
					<DialogFooter>
						<Button variant="ghost" onClick={() => setAdding(false)}>
							Cancel
						</Button>
						<Button
							disabled={!port || !from.trim()}
							onClick={() => {
								setRules((r) => [...r, [port, 'TCP', from.trim(), why.trim() || 'Added by hand']])
								setAdding(false)
								setPort('')
								setFrom('')
								setWhy('')
								toast.success(`Port ${port} is open from ${from.trim()} on ${s.name}.`)
							}}
						>
							Add rule
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	)
}

export function MaintenanceTab({ s }: { s: Server }) {
	const parts: [string, number][] = [
		['Volumes (your data)', 38.4],
		['Images', 24.1],
		['Build cache', s.id === 'edge-01' ? 11.2 : 1.4],
		['Databases', 9.6],
		['Logs', 3.1],
		['System', 12.0],
	]
	return (
		<div className="grid gap-5 xl:grid-cols-2">
			<Panel title="Automatic clean-up">
				<Rows>
					<Row label="Remove unused images" help="Keeps the 5 most recent per service for rollback.">
						<Toggle label="Remove unused images" on says={(on) => (on ? 'Unused images are removed automatically.' : 'Unused images are kept.')} />
					</Row>
					<Row label="Clear build cache older than">
						<Choice label="Clear build cache older than" className="w-40" options={['7 days', '30 days']} onChange={(v) => toast(`Build cache older than ${v} is cleared.`)} />
					</Row>
					<Row label="Trim logs older than">
						<Choice label="Trim logs older than" className="w-40" options={['14 days', '30 days']} onChange={(v) => toast(`Logs older than ${v} are trimmed.`)} />
					</Row>
					<Row label="Run">
						<Choice label="When clean-up runs" className="w-60" options={['Daily at 03:30', 'When disk is over 80%']} onChange={(v) => toast(`Clean-up runs: ${v.toLowerCase()}.`)} />
					</Row>
					<Row label="Last run">{s.id === 'edge-01' ? <Status tone="warn">Skipped: build cache rule was off</Status> : <Status tone="ok">Today 03:30, freed 1.2 GB</Status>}</Row>
				</Rows>
			</Panel>
			<Panel title="Disk usage breakdown" actions={<Explain q={`What is using disk on ${s.name}?`} />}>
				<div className="space-y-3">
					{parts.map(([k, v]) => (
						<BarRow key={k} label={k} value={`${v} GB`} pct={(v / s.diskGb) * 100 * 3} />
					))}
				</div>
				<Hint className="mt-3">Bars are scaled so small parts are visible. Total disk: {s.diskGb} GB.</Hint>
			</Panel>
		</div>
	)
}

const DANGER = /\b(rm\s+-rf|mkfs|dd\s+if=|shutdown|reboot|docker\s+system\s+prune|iptables\s+-F)\b/

export function TerminalTab({ s }: { s: Server }) {
	const { meta } = useApp()
	const prompt = `root@${s.name}:~#`
	const [lines, setLines] = useState<{ t: string; cls?: string }[]>(() => [
		{ t: `Connected to ${s.name} (${s.ip}) through the helper. No SSH port needed.`, cls: 'text-zinc-500' },
		{ t: `${prompt} uptime`, cls: 'prompt' },
		{ t: ` ${new Date().toLocaleTimeString([], { hour12: false })} up ${s.uptime},  load average: ${s.load.join(', ')}` },
		{ t: `${prompt} df -h /`, cls: 'prompt' },
		{ t: 'Filesystem      Size  Used Avail Use% Mounted on' },
		{ t: `/dev/vda1       ${s.diskGb}G  ${Math.round((s.diskGb * s.disk) / 100)}G   ${Math.round((s.diskGb * (100 - s.disk)) / 100)}G  ${s.disk}% /` },
	])
	const [cmd, setCmd] = useState('')
	const box = useRef<HTMLDivElement>(null)
	const owner = meta.role === 'Owner'
	const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
		if (e.key !== 'Enter' || !cmd.trim()) return
		const c = cmd.trim()
		const out: { t: string; cls?: string }[] = [{ t: `${prompt} ${c}`, cls: 'prompt' }]
		if (DANGER.test(c)) out.push({ t: `Assistant: "${c}" can delete data or stop every service on ${s.name}. It was not run. Run it from your own SSH session if you are sure.`, cls: 'text-amber-300' })
		else if (c === 'clear') {
			setLines([])
			setCmd('')
			return
		} else if (/^docker ps/.test(c)) out.push({ t: `CONTAINER ID   IMAGE                     STATUS\n3f1c0a9e2b71   stackstead/helper:${s.agent}   Up ${s.uptime}\n8d22e41f0c55   caddy:2.11.7              Up ${s.uptime}` })
		else if (/^(free|free -h)$/.test(c)) out.push({ t: `               total        used        free\nMem:            ${s.ram}Gi       ${((s.ram * s.mem) / 100).toFixed(1)}Gi       ${((s.ram * (100 - s.mem)) / 100).toFixed(1)}Gi` })
		else out.push({ t: `(demo) ${c.split(' ')[0]}: ran. The command is recorded in Activity.`, cls: 'text-zinc-400' })
		setLines((l) => [...l, ...out])
		setCmd('')
		setTimeout(() => box.current?.scrollTo({ top: box.current.scrollHeight }), 0)
	}
	return (
		<Panel
			title={
				<span className="inline-flex items-center gap-2">
					Server shell <StatusPill tone="warn">Root access</StatusPill>
				</span>
			}
			pad={false}
		>
			<p className="px-4 py-2.5 text-[13px]">
				This is root access to {s.name} itself, not to a single app. It is limited to owners, every command is recorded in Activity, and the assistant warns before dangerous commands.
			</p>
			{owner ? (
				<div className="m-4 mt-0 overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950" onClick={() => box.current?.querySelector('input')?.focus()}>
					<div ref={box} className="h-[380px] overflow-y-auto p-3 font-mono text-[12.5px] leading-6 text-zinc-300" role="log">
						{lines.map((l, i) =>
							l.cls === 'prompt' ? (
								<div key={i} className="whitespace-pre-wrap">
									<span className="text-emerald-400">{prompt}</span>
									{l.t.slice(prompt.length)}
								</div>
							) : (
								<div key={i} className={`whitespace-pre-wrap ${l.cls ?? ''}`}>
									{l.t}
								</div>
							),
						)}
						<div className="flex items-center">
							<span className="mr-2 text-emerald-400">{prompt}</span>
							<input
								aria-label={`Command for ${s.name}`}
								value={cmd}
								onChange={(e) => setCmd(e.target.value)}
								onKeyDown={onKey}
								className="min-w-0 flex-1 bg-transparent text-zinc-100 caret-zinc-100 outline-none"
								spellCheck={false}
								autoComplete="off"
							/>
						</div>
					</div>
				</div>
			) : (
				<EmptyState icon="ph-lock-simple" title="Only owners can open a server shell" text="Ask an owner of this workspace, or use an app's own terminal from its page." />
			)}
		</Panel>
	)
}

export function SettingsTab({ s, svcs, onInstall }: { s: Server; svcs: Service[]; onInstall: () => void }) {
	const { update, go, meta } = useApp()
	const p2 = useP2()
	const [name, setName] = useState(s.name)
	const [label, setLabel] = useState(s.label)
	const [role, setRole] = useState(s.role === 'Builds' ? 'Builds' : s.role === 'Both' ? 'Both' : 'Apps')
	const [builds, setBuilds] = useState('2')
	const [wild, setWild] = useState(`*.${s.name}.stackstead.example`)
	const [removing, setRemoving] = useState(false)
	const [confirm, setConfirm] = useState('')
	const c = conn(s)
	const owner = meta.role === 'Owner'
	const dirty = name !== s.name || label !== s.label || role !== s.role
	const blocked = svcs.length > 0
	return (
		<div className="space-y-5">
			<Panel
				title="General"
				actions={
					<Button
						size="sm"
						disabled={!dirty || !/^[a-z0-9][a-z0-9-]{0,30}$/.test(name)}
						onClick={() => {
							update((w) => {
								const x = w.servers.find((y) => y.id === s.id)
								if (x) Object.assign(x, { name, label, role })
							})
							toast.success(`Saved ${name}.`)
						}}
					>
						Save
					</Button>
				}
			>
				<Rows>
					<Row label="Name" htmlFor="srv-set-name">
						<Input id="srv-set-name" value={name} onChange={(e) => setName(e.target.value.toLowerCase())} className="max-w-sm font-mono" />
					</Row>
					<Row label="Label" htmlFor="srv-set-label">
						<Input id="srv-set-label" value={label} onChange={(e) => setLabel(e.target.value)} placeholder="Customer apps" className="max-w-sm" />
					</Row>
					<Row label="Role" help="A builds-only server keeps heavy builds away from live apps.">
						<Segmented
							label="Role"
							value={role}
							onChange={setRole}
							options={[
								['Apps', 'Runs apps'],
								['Builds', 'Builds only'],
								['Both', 'Both'],
							]}
						/>
					</Row>
					<Row label="Concurrent builds" htmlFor="srv-set-builds">
						<Input id="srv-set-builds" inputMode="numeric" value={builds} onChange={(e) => setBuilds(e.target.value.replace(/\D/g, ''))} className="w-20" />
					</Row>
					<Row label="Wildcard domain" help="Free addresses for new services on this server." htmlFor="srv-set-wild">
						<Input id="srv-set-wild" value={wild} onChange={(e) => setWild(e.target.value)} className="max-w-sm font-mono" />
					</Row>
				</Rows>
			</Panel>
			<Panel title="Connection">
				<Rows>
					<Row label="Helper">
						{c === 'waiting' ? (
							<Status tone="run">Waiting for helper</Status>
						) : (
							<span className="inline-flex flex-wrap items-center gap-2">
								{c === 'online' ? <Status tone="ok">Connected</Status> : <Status tone="err">Not connected</Status>}
								<span className="text-[12px] text-muted-foreground">
									v{helperVersion(p2, s)}, outbound TLS to control-01, last check-in {s.seen}
								</span>
								<HelperWord s={s} />
							</span>
						)}
					</Row>
					<Row label="Update helper">
						<UpdateHelperButton s={s} />
					</Row>
					<Row label="Re-install command" help="A new single-use command, for example after reinstalling the machine.">
						<Button size="sm" variant="outline" onClick={onInstall}>
							Show
						</Button>
					</Row>
				</Rows>
			</Panel>
			<section className="rounded-xl border border-destructive/30">
				<div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
					<div>
						<p className="text-[13px] font-medium text-destructive">Remove server</p>
						<p className="text-[12px] text-muted-foreground">
							{blocked ? `Move its ${svcs.length} service${svcs.length === 1 ? '' : 's'} to another server first. ` : ''}
							Its helper stops and can no longer connect. The machine itself is not deleted at your provider.
						</p>
					</div>
					<Button
						size="sm"
						variant="destructive"
						onClick={() => {
							setConfirm('')
							setRemoving(true)
						}}
					>
						Remove
					</Button>
				</div>
			</section>
			<AlertDialog open={removing} onOpenChange={setRemoving}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>Remove {s.name}?</AlertDialogTitle>
						<AlertDialogDescription>Its helper stops and can no longer connect. The machine itself is not deleted at your provider.</AlertDialogDescription>
					</AlertDialogHeader>
					{!owner ? (
						<p className="text-[13px]">Only owners can remove servers. Ask an owner of this workspace.</p>
					) : blocked ? (
						<div className="text-[13px]">
							<p>
								{s.name} still runs {svcs.length} service{svcs.length === 1 ? '' : 's'}. Move {svcs.length === 1 ? 'it' : 'them'} to another server first:
							</p>
							<ul className="mt-1.5 list-disc pl-5">
								{svcs.map((x) => (
									<li key={x.id}>
										<A to={`#/${x.kind === 'database' ? 'database' : 'service'}/${x.id}?tab=settings`}>{x.name}</A> <span className="text-muted-foreground">({x.env})</span>
									</li>
								))}
							</ul>
						</div>
					) : (
						<div className="text-[13px]">
							<label htmlFor="srv-remove-confirm">
								Type <span className="font-mono font-medium">{s.name}</span> to confirm
							</label>
							<Input id="srv-remove-confirm" value={confirm} onChange={(e) => setConfirm(e.target.value)} className="mt-1.5 font-mono" autoComplete="off" />
						</div>
					)}
					<AlertDialogFooter>
						<AlertDialogCancel>Cancel</AlertDialogCancel>
						<Button
							variant="destructive"
							disabled={!owner || blocked || confirm !== s.name}
							onClick={() => {
								setRemoving(false)
								go('#/servers')
								update((w) => {
									w.servers = w.servers.filter((x) => x.id !== s.id)
									w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'removed the server (its helper was stopped; the machine still exists at the provider)', target: s.name })
								})
								toast(`${s.name} was removed. Its helper can no longer connect.`)
							}}
						>
							Remove server
						</Button>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</div>
	)
}
