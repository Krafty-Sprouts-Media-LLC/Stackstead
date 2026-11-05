// Service backups tab: what is covered, restore points with the restore
// wizard (test copy first), and the policy that applies.
import { CloudUploadIcon, LoaderCircleIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Icon } from '@/lib/icons'
import { cn } from '@/lib/utils'
import { Hint, Panel, SimpleTable, Status, Tag, type Tone } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { BackupState, Service } from '../../data/types'
import { useApp } from '../../state'
import { logActivity } from './common'

const TILES: [key: keyof Service['backup'], label: string, icon: string, desc: string][] = [
	['db', 'Database', 'ph-database', 'Data stored in the database.'],
	['files', 'Volumes and files', 'ph-folder-simple', 'Uploads and anything written to disk.'],
	['settings', 'Settings', 'ph-sliders', 'Addresses, environment variables, limits.'],
]
const ST: Record<BackupState, [Tone, string]> = { ok: ['ok', 'Backed up'], fail: ['err', 'Failing for 9 days'], na: ['idle', 'Nothing to back up'] }

interface Point {
	when: string
	id: string
	size: string
	kind: string
}
const points = (): Point[] =>
	['Today 02:04', 'Yesterday 02:03', 'Monday 02:05', 'Sunday 02:04', 'Saturday 02:02', '1 week ago', '2 weeks ago', '1 month ago'].map((w, i) => ({
		when: w,
		id: ['51aa0e', '4c2a1f', '9b1e27', '0f3d88', 'c1e004', '7aa912', '33b1d0', 'e09a7c'][i],
		size: `${(2.1 + i * 0.07).toFixed(2)} GB`,
		kind: i < 7 ? (i === 6 ? 'Weekly' : 'Daily') : 'Monthly',
	}))

export function BackupsTab({ s }: { s: Service }) {
	const { update, ws } = useApp()
	const [busy, setBusy] = useState(false)
	const [restore, setRestore] = useState<Point | null>(null)
	const policy = ws.backups.policies[0]
	const dest = ws.backups.destinations.map((d) => d.name.replace(/ \(.*\)/, '')).join(' + ')
	const failing = s.backup.files === 'fail'
	const backupNow = () => {
		setBusy(true)
		setTimeout(() => {
			setBusy(false)
			if (failing) {
				toast.error('The uploads backup failed again: the Backblaze bucket is full. Use Fix it on Overview to prune old snapshots first.')
				return
			}
			update((w) => {
				w.backups.runs.unshift({ id: `r-${Date.now() % 10000}`, target: s.name, kind: 'Service', policy: 'Manual', started: 'just now', duration: '14 s', size: '38 MB added', status: 'ok', dest: 'b2' })
				logActivity(w, 'backed up now', s.name)
			})
			toast.success('Backup finished and verified.')
		}, 1800)
	}

	return (
		<>
			<div className="grid gap-4 md:grid-cols-3">
				{TILES.map(([k, l, ic, d]) => (
					<Panel key={k}>
						<div className="flex items-center gap-2">
							<Icon name={ic} className="size-4 text-muted-foreground" />
							<span className="font-medium">{l}</span>
						</div>
						<Hint className="mt-0.5">{d}</Hint>
						<div className="mt-2">
							<Status tone={ST[s.backup[k]][0]}>{ST[s.backup[k]][1]}</Status>
						</div>
						{k === 'files' && failing && <p className="mt-1 text-[12px] text-muted-foreground">The Backblaze bucket hit its 100 GB quota. The database backup still works.</p>}
					</Panel>
				))}
			</div>
			<div className="mt-5 grid gap-5 xl:grid-cols-3">
				<div className="min-w-0 xl:col-span-2">
					<Panel
						title="Restore points"
						pad={false}
						actions={
							<Button variant="outline" size="sm" disabled={busy} onClick={backupNow}>
								{busy ? <LoaderCircleIcon data-icon="inline-start" className="animate-spin" /> : <CloudUploadIcon data-icon="inline-start" />}
								{busy ? 'Backing up' : 'Back up now'}
							</Button>
						}
					>
						<div className="overflow-x-auto">
							<SimpleTable
								rows={points()}
								cols={[
									{ h: 'Taken', cell: (p) => <span className="whitespace-nowrap">{p.when}</span> },
									{ h: 'Type', cell: (p) => <Tag>{p.kind}</Tag> },
									{ h: 'Snapshot', cell: (p) => <span className="font-mono text-[12px]">{p.id}</span> },
									{ h: 'Size', cell: (p) => p.size },
									{
										h: <span className="sr-only">Actions</span>,
										className: 'text-right',
										cell: (p) => (
											<Button variant="outline" size="sm" onClick={() => setRestore(p)}>
												Restore
											</Button>
										),
									},
								]}
							/>
						</div>
					</Panel>
				</div>
				<Panel
					title="Policy"
					actions={
						<Button variant="ghost" size="sm" nativeButton={false} render={<a href="#/backups?tab=policies" />}>
							Change
						</Button>
					}
				>
					<dl className="space-y-2 text-[13px]">
						{(
							[
								['Policy', policy?.name ?? 'Standard nightly'],
								['Schedule', policy?.schedule ?? 'Every day at 02:00'],
								['Keep', policy?.keep ?? '7 daily, 4 weekly, 6 monthly'],
								['Stored in', ws.backups.destinations.length > 1 ? `${dest} copy` : dest],
								['Encryption', 'restic, key held by you'],
								['Before each deploy', 'Snapshot automatically'],
								['Last drill', ws.backups.drills.length ? 'Passed, last Sunday' : 'None yet'],
							] as const
						).map(([k, v]) => (
							<div key={k} className="flex justify-between gap-3">
								<dt className="text-muted-foreground">{k}</dt>
								<dd className="text-right">{v}</dd>
							</div>
						))}
					</dl>
				</Panel>
			</div>
			<RestoreDialog s={s} point={restore} onClose={() => setRestore(null)} />
		</>
	)
}

function RestoreDialog({ s, point, onClose }: { s: Service; point: Point | null; onClose: () => void }) {
	const { update } = useApp()
	const [step, setStep] = useState(0)
	const [mode, setMode] = useState('copy')
	const [ready, setReady] = useState(false)
	const close = () => {
		onClose()
		setTimeout(() => {
			setStep(0)
			setMode('copy')
			setReady(false)
		}, 200)
	}
	const running = (step === 1 || step === 3) && !ready
	const steps = ['Choose', 'Prepare', 'Check', 'Apply']
	const items: [string, boolean][] = [
		['Database', s.backup.db !== 'na'],
		['Volumes', s.backup.files !== 'na'],
		['Settings', true],
	]
	return (
		<Dialog open={!!point} onOpenChange={(o) => !o && !running && close()}>
			<DialogContent className="sm:max-w-2xl">
				<DialogHeader>
					<DialogTitle>
						Restore {s.name} to {point?.when}
					</DialogTitle>
					<DialogDescription className="sr-only">Restore in four steps: choose, prepare, check, apply.</DialogDescription>
					<ol className="flex flex-wrap items-center gap-2 text-[13px]">
						{steps.map((x, i) => (
							<li key={x} className={cn('inline-flex items-center gap-1.5', i === step ? 'font-semibold' : 'text-muted-foreground')}>
								<span className={cn('grid size-5 place-items-center rounded-full text-[11px]', i < step ? 'bg-emerald-500 text-white' : i === step ? 'bg-foreground text-background' : 'bg-muted')}>
									{i < step ? <Icon name="ph-check" className="size-3" /> : i + 1}
								</span>
								{x}
								{i < 3 && <Icon name="ph-caret-right" className="size-3.5" />}
							</li>
						))}
					</ol>
				</DialogHeader>

				{step === 0 && (
					<div className="space-y-3">
						<RadioGroup value={mode} onValueChange={(v) => setMode(v as string)} className="gap-2">
							<label className="flex cursor-pointer gap-3 rounded-lg border p-3 has-data-checked:border-foreground">
								<RadioGroupItem value="copy" className="mt-0.5" />
								<span>
									<span className="block text-[13px] font-semibold">Into a test copy first (recommended)</span>
									<span className="text-[12px] text-muted-foreground">A separate copy at restore-{s.name}.preview.example. Check it, then swap it in. The live service is not touched.</span>
								</span>
							</label>
							<label className="flex cursor-pointer gap-3 rounded-lg border p-3 has-data-checked:border-foreground">
								<RadioGroupItem value="live" className="mt-0.5" />
								<span>
									<span className="block text-[13px] font-semibold">Replace the live service</span>
									<span className="text-[12px] text-muted-foreground">Changes made after {point?.when} are lost. A snapshot of the current state is taken first so this can be undone.</span>
								</span>
							</label>
						</RadioGroup>
						<div className="grid gap-2 text-[13px] sm:grid-cols-3">
							{items.map(([l, on]) => (
								<label key={l} className={cn('flex items-center gap-2 rounded-md border px-3 py-2', !on && 'text-muted-foreground')}>
									<Checkbox defaultChecked={on} disabled={!on} />
									{l}
									{!on && <span className="text-[11px]">(none)</span>}
								</label>
							))}
						</div>
					</div>
				)}
				{step === 1 && (
					<StepRunner
						steps={[`Downloading snapshot ${point?.id} (${point?.size}) from Backblaze`, 'Decrypting with your key', `Creating test copy restore-${s.name}`, 'Restoring database and volumes', 'Starting and running checks']}
						onDone={() => setReady(true)}
					/>
				)}
				{step === 2 && (
					<div className="space-y-3 text-[13px]">
						<p className="flex items-start gap-2">
							<Status tone="ok">Test copy works</Status>
						</p>
						<p>Home page answered 200 in 0.4 s, admin login page loads, 3,912 products and 6,201 orders found.</p>
						<p>
							Test copy: <span className="font-mono">restore-{s.name}.preview.example</span> <Tag>password protected</Tag>
						</p>
						<p className="text-muted-foreground">Look around before deciding. The copy is deleted automatically after 24 hours if you do nothing.</p>
					</div>
				)}
				{step === 3 && (
					<StepRunner
						steps={['Snapshot of the current live state (undo point)', mode === 'copy' ? 'Switching traffic to the restored copy' : `Restoring ${point?.id} over the live service`, 'Health check passed', 'Old version kept for 24 h in case you want it back']}
						onDone={() => {
							if (ready) return
							setReady(true)
							update((w) => logActivity(w, `restored to ${point?.when} (snapshot ${point?.id})`, s.name))
							toast.success('Restore complete. Recorded in Activity with an undo point.')
						}}
					/>
				)}

				<DialogFooter>
					{step === 0 && (
						<>
							<Button variant="ghost" onClick={close}>
								Cancel
							</Button>
							<Button
								onClick={() => {
									setReady(false)
									setStep(mode === 'copy' ? 1 : 3)
								}}
								variant={mode === 'live' ? 'destructive' : 'default'}
							>
								{mode === 'copy' ? 'Prepare restore' : 'Replace live service'}
							</Button>
						</>
					)}
					{step === 1 && (
						<Button disabled={!ready} onClick={() => setStep(2)}>
							Continue
						</Button>
					)}
					{step === 2 && (
						<>
							<Button variant="ghost" onClick={close}>
								Keep live as is
							</Button>
							<Button
								variant="destructive"
								onClick={() => {
									setReady(false)
									setStep(3)
								}}
							>
								Swap the copy in
							</Button>
						</>
					)}
					{step === 3 && (
						<Button disabled={!ready} onClick={close}>
							Done
						</Button>
					)}
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}
