// The Backups hub (demo v2's data.js): coverage, runs, policies, storage and
// restore drills, plus the restore wizard. Problems sit where they apply: the
// failing backup is an attention item above the coverage table.
import { CircleCheckIcon, CircleXIcon, HistoryIcon, LockIcon, MinusIcon, PlayIcon, PlusIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Icon } from '@/lib/icons'
import { IssueItem } from '../../components/issues'
import { A, EmptyState, Facts, Hint, Meter, PageHeader, Panel, SimpleTable, Status, StatusPill, Tag } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { BackupState, Backups } from '../../data/types'
import { useApp } from '../../state'
import { Choice, RouteTabs, useOnce } from './common'
import { RestoreWizard } from './restore'

type Policy = Backups['policies'][number]
type Dest = Backups['destinations'][number]

function Cell({ v }: { v: BackupState }) {
	if (v === 'ok')
		return (
			<span title="Backed up" className="inline-flex">
				<CircleCheckIcon className="size-[18px] text-emerald-500" aria-hidden />
				<span className="sr-only">Backed up</span>
			</span>
		)
	if (v === 'fail')
		return (
			<span title="Failing" className="inline-flex">
				<CircleXIcon className="size-[18px] text-rose-500" aria-hidden />
				<span className="sr-only">Failing</span>
			</span>
		)
	return (
		<span title="Nothing to back up" className="inline-flex">
			<MinusIcon className="size-4 text-muted-foreground/50" aria-hidden />
			<span className="sr-only">Nothing to back up</span>
		</span>
	)
}

const TABS: [string, string, string][] = [
	['overview', 'Coverage', 'ph-shield-check'],
	['runs', 'Runs', 'ph-list-checks'],
	['policies', 'Policies', 'ph-calendar'],
	['destinations', 'Storage', 'ph-cloud'],
	['drills', 'Restore drills', 'ph-seal-check'],
]

export function BackupsPage() {
	const { ws, route, update } = useApp()
	const b = ws.backups
	const svcs = ws.services
	const failing = svcs.filter((s) => Object.values(s.backup).includes('fail'))
	const full = svcs.length - failing.length
	const tab = TABS.some(([k]) => k === route.q.tab) ? route.q.tab : 'overview'
	const [restore, setRestore] = useState(false)
	const lastDrill = b.drills[0]
	const lastOk = b.runs.find((r) => r.status === 'ok')
	const failed7 = b.runs.filter((r) => r.status === 'fail').length ? 9 : 0

	const runAll = () => {
		const n = svcs.filter((s) => Object.values(s.backup).some((v) => v !== 'na')).length + 1
		update((w) => {
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `started ${n} backup jobs by hand`, target: 'backups' })
		})
		toast(`Started ${n} backup jobs. Follow them under Runs.`)
	}

	return (
		<>
			<PageHeader
				title="Backups"
				desc="One place for every backup: databases, volumes, settings and the platform itself. Each service's backup covers all its parts, so a restore brings back the whole service."
				status={{
					tone: failing.length ? 'warn' : 'ok',
					word: failing.length ? `${failing.length} failing` : 'All backed up',
					sentence: failing.length ? (
						<>
							{full} of {svcs.length} services are fully backed up.{' '}
							{failing.map((s, i) => (
								<span key={s.id}>
									{i > 0 && ', '}
									<A to={`#/service/${s.id}?tab=backups`}>{s.name}</A>
								</span>
							))}
							: volume backups have been failing for 9 days because Backblaze storage is full.
						</>
					) : (
						<>
							All {svcs.length} services are fully backed up.
							{lastDrill ? ` The last restore drill passed ${lastDrill.when.replace(/ \d\d:\d\d$/, '')}.` : ' No restore drill has run yet.'}
						</>
					),
				}}
				actions={
					<>
						<Button size="sm" variant="outline" onClick={runAll}>
							<PlayIcon data-icon="inline-start" />
							Run all now
						</Button>
						<Button size="sm" onClick={() => setRestore(true)}>
							<HistoryIcon data-icon="inline-start" />
							Restore
						</Button>
					</>
				}
			/>
			<Facts
				items={[
					['Fully covered', `${full} / ${svcs.length}`],
					['Last run', lastOk?.started ?? (b.runs.length ? b.runs[0].started : 'Not yet')],
					['Failed, 7 days', String(failed7)],
					['Stored', `${b.destinations.reduce((a, d) => a + d.usedGb, 0).toFixed(1)} GB`],
					['Last drill', lastDrill ? `${lastDrill.result === 'pass' ? 'Passed' : 'Failed'} ${lastDrill.when.replace(/ \d\d:\d\d$/, '')}` : 'None yet'],
					['Platform backup', '12 min ago'],
				]}
			/>
			<div className="mt-5">
				<RouteTabs base="#/backups" active={tab} items={TABS.map(([k, l, i]) => (k === 'runs' ? [k, l, i, b.runs.length] : [k, l, i]))} />
			</div>
			{tab === 'overview' && <Coverage />}
			{tab === 'runs' && <Runs />}
			{tab === 'policies' && <Policies />}
			{tab === 'destinations' && <Destinations />}
			{tab === 'drills' && <Drills />}
			<RestoreWizard open={restore} onOpenChange={setRestore} svcId="bakery-shop" when="Today 02:04" pickable />
		</>
	)
}

function Coverage() {
	const { ws, project } = useApp()
	const issues = ws.issues.filter((i) => i.kind === 'Backup failing')
	return (
		<div className="space-y-5">
			{issues.length > 0 && (
				<Panel title="Needs attention" pad={false}>
					<ul className="divide-y">
						{issues.map((x) => (
							<IssueItem key={x.id} x={x} />
						))}
					</ul>
				</Panel>
			)}
			<Panel pad={false}>
				<div className="overflow-x-auto">
					<SimpleTable
						rows={ws.services}
						empty="No services yet. Backups start as soon as you add an app or database."
						cols={[
							{
								h: 'Service',
								cell: (s) => (
									<span className="inline-flex items-center gap-1.5 whitespace-nowrap">
										<A to={`#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}?tab=backups`}>{s.name}</A> <Tag>{s.env}</Tag>
									</span>
								),
							},
							{ h: 'Project', cell: (s) => project(s.project)?.name },
							{ h: 'Database', className: 'text-center', cell: (s) => <Cell v={s.backup.db} /> },
							{ h: 'Volumes', className: 'text-center', cell: (s) => <Cell v={s.backup.files} /> },
							{ h: 'Settings', className: 'text-center', cell: (s) => <Cell v={s.backup.settings} /> },
							{ h: 'Policy', cell: (s) => <span className="text-[12px]">{s.pitr ? 'Point-in-time' : s.kind === 'database' && s.type !== 'redis' ? 'Databases hourly' : 'Standard nightly'}</span> },
							{
								h: 'Last good',
								cell: (s) =>
									s.backup.files === 'fail' ? (
										<Status tone="err">Volumes: 9 days ago</Status>
									) : (
										<span className="text-[12px] whitespace-nowrap">{s.kind === 'database' ? 'Today 10:00' : 'Today 02:00'}</span>
									),
							},
						]}
					/>
				</div>
				<div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2.5 text-[13px]">
					<span className="inline-flex flex-wrap items-center gap-2">
						<Icon name="ph-brain" className="size-4" />
						<b>{ws.control.name}</b>
						<span className="text-muted-foreground">the platform itself: all settings, secrets (encrypted), users and history</span>
					</span>
					<Status tone="ok">Hourly, 12 min ago</Status>
				</div>
			</Panel>
			<p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-muted-foreground">
				<span className="inline-flex items-center gap-1">
					<CircleCheckIcon className="size-3.5 text-emerald-500" aria-hidden /> Backed up
				</span>
				<span className="inline-flex items-center gap-1">
					<CircleXIcon className="size-3.5 text-rose-500" aria-hidden /> Failing
				</span>
				<span className="inline-flex items-center gap-1">
					<MinusIcon className="size-3.5" aria-hidden /> Nothing to back up
				</span>
			</p>
		</div>
	)
}

function Runs() {
	const { ws } = useApp()
	const b = ws.backups
	if (!b.runs.length)
		return (
			<Panel pad={false}>
				<EmptyState
					icon="ph-list-checks"
					title="No backup runs yet"
					text={`The first run follows your policy${b.policies[0] ? ` (${b.policies[0].name}: ${b.policies[0].schedule.toLowerCase()})` : ''}. Every run, failed or not, is listed here.`}
				/>
			</Panel>
		)
	return (
		<Panel pad={false}>
			<div className="overflow-x-auto">
				<SimpleTable
					rows={b.runs}
					cols={[
						{ h: 'Status', cell: (x) => (x.status === 'ok' ? <Status tone="ok">Succeeded</Status> : <Status tone="err">Failed</Status>) },
						{ h: 'Target', cell: (x) => <span className="font-mono text-[12px]">{x.target}</span> },
						{ h: 'Kind', cell: (x) => <Tag>{x.kind}</Tag> },
						{ h: 'Policy', cell: (x) => <span className="whitespace-nowrap">{x.policy}</span> },
						{ h: 'Started', cell: (x) => <span className="whitespace-nowrap">{x.started}</span> },
						{ h: 'Took', cell: (x) => <span className="whitespace-nowrap">{x.duration}</span> },
						{ h: 'Size', cell: (x) => <span className="whitespace-nowrap">{x.size}</span> },
						{ h: 'Stored in', className: 'hidden md:table-cell', cell: (x) => <span className="text-[12px]">{b.destinations.find((d) => d.id === x.dest)?.name ?? x.dest}</span> },
						{
							h: 'Detail',
							cell: (x) => (x.error ? <span className="text-[12px] text-rose-700 dark:text-rose-400">{x.error}</span> : <span className="text-[12px] text-muted-foreground">verified</span>),
						},
					]}
				/>
			</div>
		</Panel>
	)
}

function Policies() {
	const { ws, update } = useApp()
	const b = ws.backups
	const [edit, setEdit] = useState<Policy | null>(null)
	const destName = (dest: string) =>
		dest
			.split(' + ')
			.map((x) => b.destinations.find((d) => d.id === x)?.name ?? x)
			.join(' + ')
	return (
		<>
			{b.policies.length ? (
				<div className="grid gap-4 lg:grid-cols-2">
					{b.policies.map((p) => (
						<Panel key={p.id}>
							<div className="flex items-start justify-between gap-2">
								<div>
									<p className="font-semibold">{p.name}</p>
									<p className="text-[13px] text-muted-foreground">{p.what}</p>
								</div>
								<Tag>{p.applied} attached</Tag>
							</div>
							<dl className="mt-3 space-y-1.5 text-[13px]">
								{(
									[
										['Schedule', p.schedule],
										['Keep', p.keep],
										['Stored in', destName(p.dest)],
										['Before each deploy', 'Snapshot'],
										['Alert if', 'A run fails, or nothing succeeded in 26 h'],
									] as const
								).map(([k, v]) => (
									<div key={k} className="flex justify-between gap-3">
										<dt className="text-muted-foreground">{k}</dt>
										<dd className="text-right">{v}</dd>
									</div>
								))}
							</dl>
							<div className="mt-3 flex gap-1.5">
								<Button size="sm" variant="outline" onClick={() => setEdit(p)}>
									Edit
								</Button>
								<Button
									size="sm"
									variant="ghost"
									onClick={() => {
										update((w) => {
											w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `ran the ${p.name} policy by hand (${p.applied} service${p.applied === 1 ? '' : 's'})`, target: 'backups' })
										})
										toast(`Started a run for every service on ${p.name}.`)
									}}
								>
									Run now
								</Button>
							</div>
						</Panel>
					))}
				</div>
			) : (
				<Panel pad={false}>
					<EmptyState icon="ph-calendar" title="No backup policies" text="A policy says when to back up, how long to keep each copy and where to store it." />
				</Panel>
			)}
			<Hint className="mt-3">Retention example: "7 daily, 4 weekly, 6 monthly" keeps one backup per day for a week, one per week for a month, and one per month for half a year.</Hint>
			<Dialog open={edit != null} onOpenChange={(o) => !o && setEdit(null)}>
				<DialogContent className="sm:max-w-lg">{edit && <EditPolicy p={edit} close={() => setEdit(null)} />}</DialogContent>
			</Dialog>
		</>
	)
}

function EditPolicy({ p, close }: { p: Policy; close: () => void }) {
	const { ws, update } = useApp()
	const [name, setName] = useState(p.name)
	const [schedule, setSchedule] = useState(p.schedule)
	const [keep, setKeep] = useState(p.keep)
	const [dest, setDest] = useState(p.dest)
	const dests = ws.backups.destinations
	const destOptions: [string, string][] = [...dests.map((d): [string, string] => [d.id, d.name]), ...(dests.length > 1 ? [[dests.map((d) => d.id).join(' + '), 'All of them'] as [string, string]] : [])]
	return (
		<>
			<DialogHeader>
				<DialogTitle>Edit {p.name}</DialogTitle>
				<DialogDescription>Applies to the {p.applied} service{p.applied === 1 ? '' : 's'} on this policy from the next run.</DialogDescription>
			</DialogHeader>
			<div className="space-y-3 text-[13px]">
				<div>
					<label htmlFor="pol-name" className="mb-1 block font-medium">
						Name
					</label>
					<Input id="pol-name" value={name} onChange={(e) => setName(e.target.value)} />
				</div>
				<div>
					<label htmlFor="pol-schedule" className="mb-1 block font-medium">
						Schedule
					</label>
					<Input id="pol-schedule" value={schedule} onChange={(e) => setSchedule(e.target.value)} />
					<Hint className="mt-1">In plain words ("Every day at 02:00") or cron ("0 2 * * *").</Hint>
				</div>
				<div>
					<label htmlFor="pol-keep" className="mb-1 block font-medium">
						Keep
					</label>
					<Input id="pol-keep" value={keep} onChange={(e) => setKeep(e.target.value)} />
					<Hint className="mt-1">Hourly, daily, weekly and monthly copies, for example "7 daily, 4 weekly, 6 monthly".</Hint>
				</div>
				<div>
					<p className="mb-1 font-medium">Stored in</p>
					<Choice label="Stored in" value={dest} onChange={setDest} options={destOptions.some(([k]) => k === dest) ? destOptions : [[dest, dest], ...destOptions]} />
				</div>
				<p className="text-muted-foreground">Compression (zstd) and encryption with your key are always on. Hooks before and after each run can be added in the full product.</p>
			</div>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button
					disabled={!name.trim() || !schedule.trim() || !keep.trim()}
					onClick={() => {
						update((w) => {
							const x = w.backups.policies.find((y) => y.id === p.id)
							if (x) Object.assign(x, { name: name.trim(), schedule: schedule.trim(), keep: keep.trim(), dest })
						})
						toast.success(`Saved ${name.trim()}.`)
						close()
					}}
				>
					Save policy
				</Button>
			</DialogFooter>
		</>
	)
}

function Destinations() {
	const { ws, update } = useApp()
	const b = ws.backups
	const [edit, setEdit] = useState<Dest | 'new' | null>(null)
	const [key, setKey] = useState(false)
	return (
		<>
			<div className="grid gap-4 lg:grid-cols-2">
				{b.destinations.map((d) => (
					<Panel key={d.id}>
						<div className="flex items-start justify-between gap-2">
							<div className="min-w-0">
								<p className="font-semibold">{d.name}</p>
								<p className="text-[13px] text-muted-foreground">
									{d.type}, bucket <span className="font-mono">{d.bucket}</span>, {d.region}
								</p>
							</div>
							<Status tone={d.status === 'ok' ? 'ok' : 'warn'}>{d.status === 'ok' ? 'Connected' : 'Nearly full'}</Status>
						</div>
						<div className="mt-3 text-[13px]">
							<div className="mb-1 flex justify-between">
								<span>{d.usedGb} GB used</span>
								<span className="text-muted-foreground">{d.quotaGb ? `quota ${d.quotaGb} GB` : 'no quota'}</span>
							</div>
							<Meter pct={d.quotaGb ? (d.usedGb / d.quotaGb) * 100 : 20} label={`${d.name} used`} />
						</div>
						<p className="mt-2 flex items-start gap-1.5 text-[12px] text-muted-foreground">
							<LockIcon className="mt-0.5 size-3.5 shrink-0" aria-hidden />
							<span>
								Encrypted before upload with your key. {d.note}
							</span>
						</p>
						<div className="mt-3 flex gap-1.5">
							<TestButton name={d.name} />
							<Button size="sm" variant="ghost" onClick={() => setEdit(d)}>
								Edit
							</Button>
						</div>
					</Panel>
				))}
				<button
					type="button"
					onClick={() => setEdit('new')}
					className="flex min-h-[150px] items-center justify-center gap-2 rounded-xl border border-dashed text-[13px] font-medium text-muted-foreground hover:border-foreground/40 hover:text-foreground"
				>
					<PlusIcon className="size-4" />
					Add storage
				</button>
			</div>
			<Panel title="Your encryption key" className="mt-4">
				<p className="text-[13px]">
					Backups are locked with a key that only you hold. Without it, nobody can read them, including us. <b>Store it somewhere safe outside Stackstead.</b>
				</p>
				<div className="mt-3 flex flex-wrap gap-2">
					<Button size="sm" variant="outline" onClick={() => setKey(true)}>
						Show recovery key
					</Button>
					<Button size="sm" variant="outline" onClick={() => toast('Downloaded stackstead-recovery-kit.pdf (demo).')}>
						Download recovery kit
					</Button>
				</div>
			</Panel>
			<Dialog open={edit != null} onOpenChange={(o) => !o && setEdit(null)}>
				<DialogContent className="sm:max-w-lg">{edit && <EditDest d={edit === 'new' ? null : edit} close={() => setEdit(null)} />}</DialogContent>
			</Dialog>
			<Dialog
				open={key}
				onOpenChange={(o) => {
					setKey(o)
					if (!o) toast('Recovery key hidden again.')
				}}
			>
				<DialogContent className="sm:max-w-lg">
					<DialogHeader>
						<DialogTitle>Recovery key</DialogTitle>
						<DialogDescription>Shown once, then hidden again. Viewing it is recorded in Activity.</DialogDescription>
					</DialogHeader>
					{key && <KeyShown onShown={() => update((w) => void w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'viewed the backup recovery key', target: 'backups', tag: 'security' }))} />}
					<DialogFooter>
						<Button onClick={() => setKey(false)}>I stored it safely</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	)
}

function KeyShown({ onShown }: { onShown: () => void }) {
	const once = useOnce(onShown)
	useEffect(() => once(), [once])
	return <pre className="overflow-x-auto rounded-md bg-zinc-950 p-3 font-mono text-[13px] text-zinc-200">SSKEY-7F3A-91QD-K2ZX-55MW-HR8C-0TPL-4V6B</pre>
}

function TestButton({ name }: { name: string }) {
	const [busy, setBusy] = useState(false)
	return (
		<Button
			size="sm"
			variant="outline"
			disabled={busy}
			onClick={() => {
				setBusy(true)
				setTimeout(() => {
					setBusy(false)
					toast.success(`${name}: connection test passed. Write, read and delete in 1.2 s.`)
				}, 1200)
			}}
		>
			{busy ? 'Testing' : 'Test'}
		</Button>
	)
}

const KINDS = ['Amazon S3', 'Backblaze B2', 'Cloudflare R2', 'Wasabi', 'MinIO', 'SFTP', 'Another server']

function EditDest({ d, close }: { d: Dest | null; close: () => void }) {
	const { update } = useApp()
	const [kind, setKind] = useState(d ? (KINDS.find((k) => d.name.startsWith(k)) ?? 'Amazon S3') : 'Backblaze B2')
	const [name, setName] = useState(d?.name ?? '')
	const [bucket, setBucket] = useState(d?.bucket ?? '')
	const [region, setRegion] = useState(d?.region ?? '')
	const [quota, setQuota] = useState(d?.quotaGb ? String(d.quotaGb) : '')
	const ok = name.trim() && bucket.trim()
	return (
		<>
			<DialogHeader>
				<DialogTitle>{d ? `Edit ${d.name}` : 'Add storage'}</DialogTitle>
				<DialogDescription>Where backups are stored. Everything is encrypted with your key before it leaves the server.</DialogDescription>
			</DialogHeader>
			<div className="space-y-3 text-[13px]">
				{!d && (
					<div>
						<p className="mb-1 font-medium">Provider</p>
						<Choice
							label="Provider"
							value={kind}
							onChange={(k) => {
								setKind(k)
								if (!name) setName(k)
							}}
							options={KINDS}
						/>
					</div>
				)}
				<div>
					<label htmlFor="dest-name" className="mb-1 block font-medium">
						Name
					</label>
					<Input id="dest-name" value={name} onChange={(e) => setName(e.target.value)} placeholder={`${kind} (offsite copy)`} />
				</div>
				<div className="grid gap-3 sm:grid-cols-2">
					<div>
						<label htmlFor="dest-bucket" className="mb-1 block font-medium">
							{kind === 'SFTP' || kind === 'Another server' ? 'Path' : 'Bucket'}
						</label>
						<Input id="dest-bucket" value={bucket} onChange={(e) => setBucket(e.target.value)} className="font-mono" />
					</div>
					<div>
						<label htmlFor="dest-region" className="mb-1 block font-medium">
							Region
						</label>
						<Input id="dest-region" value={region} onChange={(e) => setRegion(e.target.value)} placeholder="auto" />
					</div>
				</div>
				<div>
					<label htmlFor="dest-quota" className="mb-1 block font-medium">
						Quota in GB (optional)
					</label>
					<Input id="dest-quota" inputMode="numeric" value={quota} onChange={(e) => setQuota(e.target.value.replace(/\D/g, ''))} className="w-32" />
					<Hint className="mt-1">With a quota, you are warned at 80% and before a run would fail.</Hint>
				</div>
				{!d && <p className="text-muted-foreground">The access key is asked for on the next screen and stored encrypted. It is never shown again.</p>}
			</div>
			<DialogFooter>
				<Button variant="ghost" onClick={close}>
					Cancel
				</Button>
				<Button
					disabled={!ok}
					onClick={() => {
						update((w) => {
							if (d) {
								const x = w.backups.destinations.find((y) => y.id === d.id)
								if (x) Object.assign(x, { name: name.trim(), bucket: bucket.trim(), region: region.trim() || 'auto', quotaGb: quota ? +quota : null })
							} else {
								w.backups.destinations.push({
									id: `dest-${w.backups.destinations.length + 1}`,
									name: name.trim(),
									type: kind === 'SFTP' || kind === 'Another server' ? kind : 'S3-compatible',
									bucket: bucket.trim(),
									region: region.trim() || 'auto',
									usedGb: 0,
									quotaGb: quota ? +quota : null,
									encrypted: true,
									status: 'ok',
									note: 'Not used by a policy yet',
								})
							}
						})
						toast.success(d ? `Saved ${name.trim()}.` : `${name.trim()} added. Connection test passed. Attach it to a policy to use it.`)
						close()
					}}
				>
					{d ? 'Save' : 'Add storage'}
				</Button>
			</DialogFooter>
		</>
	)
}

function Drills() {
	const { ws } = useApp()
	const b = ws.backups
	const [run, setRun] = useState(false)
	const failed = b.drills.filter((d) => d.result !== 'pass').length
	const runBtn = (
		<Button size="sm" variant="outline" onClick={() => setRun(true)}>
			Run a drill now
		</Button>
	)
	return (
		<>
			<Panel
				title={
					<span className="inline-flex items-center gap-2">
						Restore drills
						{b.drills.length > 0 && <StatusPill tone={failed ? 'err' : 'ok'}>{failed ? `${failed} failed` : 'Proven to work'}</StatusPill>}
					</span>
				}
				hint="Every Sunday at 03:00, two services are restored into hidden test copies and checked. Results land here and in Activity."
				pad={false}
				actions={runBtn}
			>
				{b.drills.length ? (
					<div className="overflow-x-auto">
						<SimpleTable
							rows={b.drills}
							cols={[
								{ h: 'When', cell: (x) => <span className="whitespace-nowrap">{x.when}</span> },
								{ h: 'Service', cell: (x) => <span className="font-mono text-[12px]">{x.target}</span> },
								{ h: 'Result', cell: (x) => <Status tone={x.result === 'pass' ? 'ok' : 'err'}>{x.result === 'pass' ? 'Passed' : 'Failed'}</Status> },
								{ h: 'What was checked', cell: (x) => <span className="text-[12px]">{x.detail}</span> },
							]}
						/>
					</div>
				) : (
					<EmptyState
						icon="ph-seal-check"
						title="No restore drills yet"
						text="A drill restores a service into a hidden test copy and checks it works, so you know your backups can be used. The first one runs on Sunday at 03:00."
						action={runBtn}
					/>
				)}
			</Panel>
			<Dialog open={run} onOpenChange={setRun}>
				<DialogContent className="sm:max-w-lg">{run && <DrillRun close={() => setRun(false)} />}</DialogContent>
			</Dialog>
		</>
	)
}

function DrillRun({ close }: { close: () => void }) {
	const { ws, update } = useApp()
	const target = ws.services.find((s) => s.type === 'wordpress' && s.env === 'production') ?? ws.services[0]
	const [done, setDone] = useState(false)
	const finish = useOnce(() => {
		setDone(true)
		update((w) => {
			w.backups.drills.unshift({ when: 'Just now', target: target?.name ?? 'service', result: 'pass', detail: 'Restored database + uploads into a hidden copy, home page and /shop returned 200' })
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `ran a restore drill: passed`, target: target?.id ?? '' })
		})
		toast.success(`Restore drill for ${target?.name} passed.`)
	})
	if (!target)
		return (
			<>
				<DialogHeader>
					<DialogTitle>Nothing to drill</DialogTitle>
					<DialogDescription>Add a service with a backup first.</DialogDescription>
				</DialogHeader>
				<DialogFooter>
					<Button onClick={close}>Close</Button>
				</DialogFooter>
			</>
		)
	return (
		<>
			<DialogHeader>
				<DialogTitle>Restore drill: {target.name}</DialogTitle>
				<DialogDescription>Restores last night's backup into a hidden copy. The live service is not touched. Takes about 3 minutes.</DialogDescription>
			</DialogHeader>
			<StepRunner
				steps={['Downloading last night\'s snapshot', 'Decrypting with your key', `Restoring into hidden copy drill-${target.name}`, 'Running checks: home page, admin login, row counts', 'Deleting the hidden copy']}
				onDone={finish}
			/>
			<DialogFooter>
				<Button disabled={!done} onClick={close}>
					Done
				</Button>
			</DialogFooter>
		</>
	)
}
