// Backup settings for one service or database (issue #31): which policy
// applies, which parts, volume paths to skip, extra destinations, a snapshot
// before each deploy and, for PostgreSQL, point-in-time recovery. Used by the
// service Backups tab, the database Backups tab, the project Backups tab and
// the Backups hub. Changes on a service go through the staged-changes bar;
// what went live is kept here (the sample data has no field for it).
import { type ReactNode, useSyncExternalStore } from 'react'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { DATA } from '../data/sample'
import type { Service, WorkspaceData } from '../data/types'
import { onApplied, useApp } from '../state'
import { A, Hint, Panel, Status } from './kit'

/* ---------- Model ---------- */

/** One service's backup settings. `policy` is a policy id, or "none". */
export interface SvcBackup {
	policy: string
	db: boolean
	files: boolean
	settings: boolean
	/** Paths inside the volumes that are not backed up, comma separated. */
	skip: string
	/** Destination ids that get a copy on top of the policy's own. */
	extra: string[]
	snapshot: boolean
	pitr: boolean
}

interface WsBackup {
	svc: Record<string, SvcBackup>
	/** Default policy for new services, per project. */
	proj: Record<string, string>
}

export const NONE = 'none'
/** Policies that are not attached to services from the policy side. */
const SPECIAL = ['control', 'pitr']

const isPg = (s: Pick<Service, 'type'>) => s.type === 'postgres'
const hasDb = (s: Pick<Service, 'backup'>) => s.backup.db !== 'na'
const hasFiles = (s: Pick<Service, 'backup'>) => s.backup.files !== 'na'

/** The policy a service is on before anyone changed anything. */
function firstPolicy(ws: WorkspaceData, s: Service): string {
	const ids = ws.backups.policies.map((p) => p.id).filter((id) => !SPECIAL.includes(id))
	const want = s.kind === 'database' && s.type !== 'redis' ? 'db-hourly' : 'std'
	return ids.includes(want) ? want : (ids[0] ?? NONE)
}

function derive(ws: WorkspaceData, s: Service, policy?: string): SvcBackup {
	return {
		policy: policy ?? firstPolicy(ws, s),
		db: hasDb(s),
		files: hasFiles(s),
		settings: true,
		skip: s.type === 'wordpress' ? 'cache/, *.log' : '',
		extra: s.id === 'orders-db' ? ['r2'] : [],
		snapshot: true,
		pitr: !!s.pitr,
	}
}

/* A tiny store outside React, so settings survive moving between pages. */
let state: Record<string, WsBackup> = Object.fromEntries(
	Object.entries(DATA).map(([id, ws]) => [id, { svc: Object.fromEntries(ws.services.map((s) => [s.id, derive(ws, s)])), proj: {} }]),
)
const subs = new Set<() => void>()
function set(wsId: string, fn: (w: WsBackup) => void) {
	const w = structuredClone(state[wsId] ?? { svc: {}, proj: {} })
	fn(w)
	state = { ...state, [wsId]: w }
	subs.forEach((f) => f())
}
const subscribe = (cb: () => void) => {
	subs.add(cb)
	return () => {
		subs.delete(cb)
	}
}

/** Display name of a policy id ("No backups" for none). */
export function policyName(ws: WorkspaceData, id: string): string {
	return id === NONE ? 'No backups' : (ws.backups.policies.find((p) => p.id === id)?.name ?? id)
}

/** Staged field name, how to show the value, and how to apply it. */
const FIELDS: Record<string, (c: SvcBackup, v: string, ws: WorkspaceData) => void> = {
	'Backup policy': (c, v, ws) => {
		c.policy = v === 'No backups' ? NONE : (ws.backups.policies.find((p) => p.name === v)?.id ?? c.policy)
	},
	'Back up database': (c, v) => {
		c.db = v === 'On'
	},
	'Back up volumes and files': (c, v) => {
		c.files = v === 'On'
	},
	'Back up settings': (c, v) => {
		c.settings = v === 'On'
	},
	'Skip in volumes': (c, v) => {
		c.skip = v
	},
	'Extra backup copy': (c, v, ws) => {
		c.extra = v === 'None' ? [] : v.split(', ').map((n) => ws.backups.destinations.find((d) => d.name === n)?.id ?? n)
	},
	'Snapshot before deploy': (c, v) => {
		c.snapshot = v === 'On'
	},
	'Point-in-time recovery': (c, v) => {
		c.pitr = v === 'On'
	},
}

onApplied.add((applied, wsId, ws) => {
	const mine = applied.filter((p) => FIELDS[p.field])
	if (!mine.length) return
	set(wsId, (w) => {
		for (const p of mine) {
			const s = ws.services.find((x) => x.id === p.svc)
			if (!s) continue
			const c = w.svc[s.id] ?? derive(ws, s, w.proj[s.project])
			FIELDS[p.field](c, p.to, ws)
			w.svc[s.id] = c
		}
	})
})

/** Backup settings for the current workspace: live values and the changes made outside the staged bar. */
export function useBackups() {
	const { ws, wsId } = useApp()
	const all = useSyncExternalStore(subscribe, () => state)
	const mine = all[wsId] ?? { svc: {}, proj: {} }
	const cfg = (s: Service): SvcBackup => mine.svc[s.id] ?? derive(ws, s, mine.proj[s.project])
	return {
		cfg,
		/** Services on a policy. Point-in-time lists the databases that have it on. */
		attached: (policyId: string) => ws.services.filter((s) => (policyId === 'pitr' ? cfg(s).pitr : cfg(s).policy === policyId)),
		/** Changes a service's live backup settings directly (the hub's attach and detach). */
		setSvc: (s: Service, patch: Partial<SvcBackup>) => set(wsId, (w) => void (w.svc[s.id] = { ...cfg(s), ...patch })),
		projectDefault: (projectId: string) => mine.proj[projectId] ?? ws.backups.policies.find((p) => !SPECIAL.includes(p.id))?.id ?? NONE,
		setProjectDefault: (projectId: string, policy: string) => set(wsId, (w) => void (w.proj[projectId] = policy)),
	}
}

/** What a service's backup is, in a few words, for tables. */
export function BackupWord({ s }: { s: Service }) {
	const { ws } = useApp()
	const { cfg } = useBackups()
	const c = cfg(s)
	if (c.policy === NONE) return <Status tone="warn">No backups</Status>
	return (
		<span className="text-[12px] whitespace-nowrap">
			{policyName(ws, c.policy)}
			{c.pitr && ' + point-in-time'}
		</span>
	)
}

/* ---------- Staged controls ---------- */

function useStagedValue(s: Service, field: string, from: string): [string, (v: string) => void, boolean] {
	const { pending, stage } = useApp()
	const p = pending.find((x) => x.svc === s.id && x.field === field)
	return [p ? p.to : from, (to) => stage({ svc: s.id, field, from, to }), !!p]
}

const changed = 'border-amber-500 ring-1 ring-amber-500/30'

/** A settings row (the same shape as the service settings page). */
function Row({ label, help, children }: { label: ReactNode; help?: ReactNode; children: ReactNode }) {
	return (
		<div className="grid gap-1 py-3 md:grid-cols-[minmax(0,240px)_1fr] md:gap-6">
			<div>
				<div className="text-[13px] font-medium">{label}</div>
				{help && <Hint className="mt-0.5">{help}</Hint>}
			</div>
			<div className="min-w-0">{children}</div>
		</div>
	)
}

/** A select of plain [value, label] options. */
export function PolicySelect({ value, onChange, options, label, className }: { value: string; onChange: (v: string) => void; options: [string, string][]; label: string; className?: string }) {
	const items = options.map(([v, l]) => ({ value: v, label: l }))
	return (
		<Select items={items} value={value} onValueChange={(v) => v != null && onChange(v as string)}>
			<SelectTrigger size="sm" className={cn('w-64 max-w-full text-[13px]', className)} aria-label={label}>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{items.map((i) => (
					<SelectItem key={i.value} value={i.value} className="text-[13px]">
						{i.label}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	)
}

/** Policies a service can be on (not the control server's or point-in-time), plus "No backups". */
export function policyOptions(ws: WorkspaceData): [string, string][] {
	return [...ws.backups.policies.filter((p) => !SPECIAL.includes(p.id)).map((p): [string, string] => [p.id, p.name]), [NONE, 'No backups']]
}

function PartBox({ s, field, label, on, available, disabled }: { s: Service; field: string; label: string; on: boolean; available: boolean; disabled: boolean }) {
	const [v, set, dirty] = useStagedValue(s, field, on ? 'On' : 'Off')
	return (
		<label className={cn('flex items-center gap-2 rounded-md border px-3 py-2 text-[13px]', (!available || disabled) && 'text-muted-foreground', dirty && changed)}>
			<Checkbox checked={available && v === 'On'} disabled={!available || disabled} onCheckedChange={(c) => set(c ? 'On' : 'Off')} />
			{label}
			{!available && <span className="text-[11px]">(none)</span>}
		</label>
	)
}

/* ---------- The panel ---------- */

/** Editable backup settings for a service or database. Changes are staged. */
export function BackupSettingsPanel({ s }: { s: Service }) {
	const { ws } = useApp()
	const { cfg } = useBackups()
	const live = cfg(s)
	const [policyV, setPolicy, policyDirty] = useStagedValue(s, 'Backup policy', policyName(ws, live.policy))
	const policy = ws.backups.policies.find((p) => p.name === policyV)
	const off = policyV === 'No backups'
	const destName = (id: string) => ws.backups.destinations.find((d) => d.id === id)?.name ?? id
	const policyDests = policy ? policy.dest.split(' + ') : []
	const extraChoices = ws.backups.destinations.filter((d) => !policyDests.includes(d.id))
	const extraFrom = live.extra.length ? live.extra.map(destName).join(', ') : 'None'
	const [extraV, setExtra, extraDirty] = useStagedValue(s, 'Extra backup copy', extraFrom)
	const extra = extraV === 'None' ? [] : extraV.split(', ')
	const [skipV, setSkip, skipDirty] = useStagedValue(s, 'Skip in volumes', live.skip)
	const [snapV, setSnap, snapDirty] = useStagedValue(s, 'Snapshot before deploy', live.snapshot ? 'On' : 'Off')
	const [pitrV, setPitr, pitrDirty] = useStagedValue(s, 'Point-in-time recovery', live.pitr ? 'On' : 'Off')
	const db = s.kind === 'database'
	const vols = s.volumes ?? []

	return (
		<Panel id="backup-settings" title="Backup settings" hint="Changes are staged with the service's other settings and go live when you deploy them from the bar at the top.">
			<div className="-my-3 divide-y">
				<Row label="Policy" help="When to back up, how long to keep each copy and where to store it. Policies are shared and edited under Backups, Policies.">
					<PolicySelect label="Backup policy" value={off ? NONE : (policy?.id ?? live.policy)} onChange={(id) => setPolicy(policyName(ws, id))} options={policyOptions(ws)} className={cn(policyDirty && changed)} />
					{off ? (
						<div className="mt-2 space-y-1 text-[13px]">
							<Status tone="warn">Not backed up</Status>
							<p className="text-muted-foreground">
								{s.preview
									? 'Usual for a preview: it is rebuilt from its pull request and deleted when the PR closes.'
									: `If ${s.name} or its server is lost, its ${db ? 'data' : 'files and settings'} cannot be brought back. Choose a policy unless this really holds nothing worth keeping.`}
							</p>
						</div>
					) : (
						policy && (
							<p className="mt-2 text-[12px] text-muted-foreground">
								{policy.schedule}. Keeps {policy.keep}. Stored in {policyDests.map(destName).join(' + ')}. <A to="#/backups?tab=policies">Edit the policy</A>
							</p>
						)
					)}
				</Row>
				<Row label="What to back up" help="Everything ticked is restored together, so a restore brings back the whole service.">
					<div className="grid gap-2 sm:grid-cols-3">
						<PartBox s={s} field="Back up database" label="Database" on={live.db} available={hasDb(s)} disabled={off} />
						<PartBox s={s} field="Back up volumes and files" label="Volumes and files" on={live.files} available={hasFiles(s)} disabled={off} />
						<PartBox s={s} field="Back up settings" label="Settings" on={live.settings} available disabled={off} />
					</div>
				</Row>
				{!db && (
					<Row label="Skip in volumes" help="Paths inside the volumes that are not worth keeping, such as caches and logs. Comma separated.">
						{vols.length ? (
							<>
								<Input aria-label="Skip in volumes" value={skipV} disabled={off} placeholder="cache/, tmp/, *.log" onChange={(e) => setSkip(e.target.value)} className={cn('h-8 max-w-md font-mono text-[13px]', skipDirty && changed)} />
								<Hint className="mt-1">
									In {vols.map((v) => v.name).join(', ')} ({vols.map((v) => v.mount).join(', ')}).
								</Hint>
							</>
						) : (
							<span className="text-[13px] text-muted-foreground">This service has no volumes.</span>
						)}
					</Row>
				)}
				<Row label="Extra copy" help="Also send each backup here, on top of the policy's own storage. Useful for an offsite copy of one important service.">
					{extraChoices.length ? (
						<div className={cn('flex flex-wrap gap-2 rounded-md', extraDirty && 'ring-1 ring-amber-500/40 ring-offset-4 ring-offset-card')}>
							{extraChoices.map((d) => (
								<label key={d.id} className={cn('flex items-center gap-2 rounded-md border px-3 py-2 text-[13px]', off && 'text-muted-foreground')}>
									<Checkbox
										checked={extra.includes(d.name)}
										disabled={off}
										onCheckedChange={(c) => {
											const next = c ? [...extra, d.name] : extra.filter((n) => n !== d.name)
											setExtra(next.length ? extraChoices.filter((x) => next.includes(x.name)).map((x) => x.name).join(', ') : 'None')
										}}
									/>
									{d.name}
								</label>
							))}
						</div>
					) : (
						<span className="text-[13px] text-muted-foreground">
							{policy ? 'The policy already stores in every destination. ' : ''}
							<A to="#/backups?tab=destinations">Add storage</A>
						</span>
					)}
				</Row>
				<Row label="Snapshot before each deploy" help={db ? 'Taken before a deploy of any app that uses this database, so a bad migration can be undone. Kept 3 days.' : 'A quick snapshot so a bad migration or upgrade can be undone. Kept 3 days. Also under Settings, Deploy behaviour.'}>
					<span className={cn('inline-flex rounded-full', snapDirty && 'ring-2 ring-amber-500/50 ring-offset-2 ring-offset-card')}>
						<Switch aria-label="Snapshot before each deploy" checked={snapV === 'On'} onCheckedChange={(c) => setSnap(c ? 'On' : 'Off')} />
					</span>
				</Row>
				{db && isPg(s) && (
					<Row label="Point-in-time recovery" help="Continuous archiving of every change, so you can restore to any second in the last 7 days, for example just before a bad migration.">
						<span className={cn('inline-flex rounded-full', pitrDirty && 'ring-2 ring-amber-500/50 ring-offset-2 ring-offset-card')}>
							<Switch aria-label="Point-in-time recovery" checked={pitrV === 'On'} disabled={off} onCheckedChange={(c) => setPitr(c ? 'On' : 'Off')} />
						</span>
						<Hint className="mt-1">
							{pitrV === 'On' ? `Adds about ${Math.max(0.1, (s.sizeGb ?? 1) * 0.04).toFixed(1)} GB of storage a day at the current write rate. Stored in ${policyDests.map(destName).join(' + ') || 'the policy storage'}.` : 'Off: you can restore to the hourly or daily copies only.'}
						</Hint>
					</Row>
				)}
			</div>
		</Panel>
	)
}
