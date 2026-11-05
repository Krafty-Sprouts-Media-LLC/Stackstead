// The restore wizard (v2's restoreStep): choose, prepare, check, apply. A
// restore goes into a test copy first; replacing the live service directly is
// possible but asks for the service name.
import { CheckIcon, ChevronRightIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { cn } from '@/lib/utils'
import { Status, Tag } from '../../components/kit'
import { StepRunner } from '../../components/steps'
import type { Service } from '../../data/types'
import { useApp } from '../../state'
import { Choice, restorePoints, useOnce } from './common'

type Phase = 'choose' | 'prepare' | 'check' | 'apply'

function checkText(s: Service): string {
	if (s.type === 'wordpress') return 'Home page answered 200 in 0.4 s, admin login page loads, 3,912 products and 6,201 orders found.'
	if (s.type === 'postgres') return 'The database accepts connections, 41,882 rows in bookings, and the schema matches the live one.'
	if (s.type === 'mariadb') return 'The database accepts connections, 3,912 posts and 6,201 orders found, all tables check clean.'
	if (s.type === 'redis') return 'The cache starts and accepts connections. Its settings match the live one.'
	return 'Home page answered 200 in 0.4 s and the health check passed.'
}

/** Opens the wizard for a service and a restore point; both can be changed when not fixed. */
export function RestoreWizard({
	open,
	onOpenChange,
	svcId,
	when,
	pickable = false,
}: {
	open: boolean
	onOpenChange: (o: boolean) => void
	svcId?: string
	when?: string
	/** Let the user pick the service and the point (from the Backups hub). */
	pickable?: boolean
}) {
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-2xl">{open && <Wizard svcId={svcId} when={when} pickable={pickable} close={() => onOpenChange(false)} />}</DialogContent>
		</Dialog>
	)
}

function Wizard({ svcId, when: when0, pickable, close }: { svcId?: string; when?: string; pickable: boolean; close: () => void }) {
	const { ws, update } = useApp()
	const candidates = ws.services.filter((s) => Object.values(s.backup).some((v) => v === 'ok'))
	const [id, setId] = useState(() => (svcId && ws.services.some((x) => x.id === svcId) ? svcId : (candidates[0]?.id ?? '')))
	const [when, setWhen] = useState(when0 ?? 'Today 02:04')
	const [mode, setMode] = useState<'copy' | 'replace'>('copy')
	const [confirm, setConfirm] = useState('')
	const [phase, setPhase] = useState<Phase>('choose')
	const [ready, setReady] = useState(false)
	const s = ws.services.find((x) => x.id === id)
	const [parts, setParts] = useState({ db: true, files: true, settings: true })
	const prepared = useOnce(() => setReady(true))
	const finish = useOnce(() => {
		if (!s) return
		setReady(true)
		update((w) => {
			w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `restored ${s.name} to ${when}${mode === 'copy' ? ' (through a test copy)' : ''}`, target: s.id, tag: 'undo point kept' })
		})
		toast.success('Restore complete. Recorded in Activity with an undo point.')
	})
	if (!s)
		return (
			<>
				<DialogHeader>
					<DialogTitle>Nothing to restore</DialogTitle>
					<DialogDescription>No service in this workspace has a backup yet.</DialogDescription>
				</DialogHeader>
				<DialogFooter>
					<Button onClick={close}>Close</Button>
				</DialogFooter>
			</>
		)

	const copyHost = `restore-${s.name}.preview.example`
	const dest = ws.backups.destinations[0]?.name.replace(/ \(.*\)$/, '') ?? 'your storage'
	const labels = mode === 'copy' ? ['Choose', 'Prepare', 'Check', 'Apply'] : ['Choose', 'Apply']
	const at = { choose: 0, prepare: 1, check: 2, apply: mode === 'copy' ? 3 : 1 }[phase]
	const has = { db: s.backup.db !== 'na', files: s.backup.files !== 'na', settings: true }

	return (
		<>
			<DialogHeader>
				<DialogTitle>Restore {s.name}</DialogTitle>
				<DialogDescription>A restore brings back every part you pick, together, so the service works as it did at that moment.</DialogDescription>
			</DialogHeader>
			<ol className="flex flex-wrap items-center gap-2 border-y py-2.5 text-[13px]" aria-label="Restore steps">
				{labels.map((x, i) => (
					<li key={x} className={cn('inline-flex items-center gap-1.5', i === at ? 'font-semibold' : 'text-muted-foreground')} aria-current={i === at ? 'step' : undefined}>
						<span
							className={cn(
								'grid size-5 place-items-center rounded-full text-[11px]',
								i < at ? 'bg-emerald-500 text-white' : i === at ? 'bg-foreground text-background' : 'bg-muted',
							)}
						>
							{i < at ? <CheckIcon className="size-3" /> : i + 1}
						</span>
						{x}
						{i < labels.length - 1 && <ChevronRightIcon className="size-3.5 text-muted-foreground/60" />}
					</li>
				))}
			</ol>

			{phase === 'choose' && (
				<div className="space-y-3">
					{pickable && (
						<div className="grid gap-2 sm:grid-cols-2">
							<div>
								<p className="mb-1 text-[12px] font-medium">Service</p>
								<Choice label="Service" value={id} onChange={setId} options={candidates.map((c) => [c.id, `${c.name} (${c.env})`])} />
							</div>
							<div>
								<p className="mb-1 text-[12px] font-medium">Restore point</p>
								<Choice label="Restore point" value={when} onChange={setWhen} options={restorePoints().map((p) => [p.when, `${p.when}, ${p.kind.toLowerCase()}, ${p.id}`])} />
							</div>
						</div>
					)}
					<p className="text-[13px]">
						Restore <b>{s.name}</b> to <b>{when}</b>.
					</p>
					<RadioGroup value={mode} onValueChange={(v) => setMode(v as 'copy' | 'replace')} aria-label="How to restore">
						<label className={cn('flex cursor-pointer gap-3 rounded-lg border p-3', mode === 'copy' && 'border-foreground')}>
							<RadioGroupItem value="copy" className="mt-0.5" />
							<span>
								<span className="block text-[13px] font-semibold">Into a test copy first (recommended)</span>
								<span className="text-[12px] text-muted-foreground">A separate copy at {copyHost}. Check it, then swap it in. The live service is not touched.</span>
							</span>
						</label>
						<label className={cn('flex cursor-pointer gap-3 rounded-lg border p-3', mode === 'replace' && 'border-foreground')}>
							<RadioGroupItem value="replace" className="mt-0.5" />
							<span>
								<span className="block text-[13px] font-semibold">Replace the live service</span>
								<span className="text-[12px] text-muted-foreground">Changes made after {when} are lost. A snapshot of the current state is taken first so this can be undone.</span>
							</span>
						</label>
					</RadioGroup>
					<div className="grid gap-2 pt-1 text-[13px] sm:grid-cols-3">
						{(
							[
								['db', 'Database'],
								['files', 'Volumes'],
								['settings', 'Settings'],
							] as const
						).map(([k, l]) => (
							<label key={k} className={cn('flex items-center gap-2 rounded-md border px-3 py-2', !has[k] && 'text-muted-foreground')}>
								<Checkbox checked={has[k] && parts[k]} disabled={!has[k]} onCheckedChange={(c) => setParts((p) => ({ ...p, [k]: !!c }))} />
								{l}
								{!has[k] && <span className="ml-auto text-[11px]">not backed up</span>}
							</label>
						))}
					</div>
					{mode === 'replace' && (
						<div className="rounded-lg border border-destructive/40 p-3">
							<label htmlFor="restore-confirm" className="text-[13px]">
								Type <span className="font-mono font-medium">{s.name}</span> to replace the live service
							</label>
							<Input id="restore-confirm" value={confirm} onChange={(e) => setConfirm(e.target.value)} className="mt-1.5 font-mono" autoComplete="off" />
						</div>
					)}
				</div>
			)}

			{phase === 'prepare' && (
				<StepRunner
					steps={[`Downloading snapshot 51aa0e (2.1 GB) from ${dest}`, 'Decrypting with your key', `Creating test copy restore-${s.name}`, 'Restoring database and volumes', 'Starting and running checks']}
					onDone={prepared}
				/>
			)}

			{phase === 'check' && (
				<div className="space-y-3">
					<div className="rounded-lg border p-3">
						<Status tone="ok">The test copy works</Status>
						<p className="mt-1 text-[13px]">{checkText(s)}</p>
					</div>
					<p className="flex flex-wrap items-center gap-2 text-[13px]">
						Test copy: <span className="font-mono">{copyHost}</span> <Tag>password protected</Tag>
					</p>
					<p className="text-[13px] text-muted-foreground">Look around before deciding. The copy is deleted automatically after 24 hours if you do nothing.</p>
				</div>
			)}

			{phase === 'apply' && (
				<StepRunner
					steps={
						mode === 'copy'
							? ['Snapshot of the current live state (undo point)', 'Switching traffic to the restored copy', 'Health check passed', 'Old version kept for 24 h in case you want it back']
							: [
									'Snapshot of the current live state (undo point)',
									`Downloading snapshot 51aa0e (2.1 GB) from ${dest}`,
									'Decrypting with your key',
									`Restoring ${[parts.db && has.db && 'database', parts.files && has.files && 'volumes', 'settings'].filter(Boolean).join(', ')} into the live service`,
									'Health check passed',
								]
					}
					onDone={finish}
				/>
			)}

			<DialogFooter>
				{phase === 'choose' && (
					<>
						<Button variant="ghost" onClick={close}>
							Cancel
						</Button>
						{mode === 'copy' ? (
							<Button onClick={() => setPhase('prepare')}>Prepare restore</Button>
						) : (
							<Button variant="destructive" disabled={confirm !== s.name} onClick={() => setPhase('apply')}>
								Replace live service
							</Button>
						)}
					</>
				)}
				{phase === 'prepare' && (
					<Button
						disabled={!ready}
						onClick={() => {
							setReady(false)
							setPhase('check')
						}}
					>
						Continue
					</Button>
				)}
				{phase === 'check' && (
					<>
						<Button
							variant="ghost"
							onClick={() => {
								toast('Kept the live service as is. The test copy is deleted in 24 hours.')
								close()
							}}
						>
							Keep live as is
						</Button>
						<Button variant="destructive" onClick={() => setPhase('apply')}>
							Swap the copy in
						</Button>
					</>
				)}
				{phase === 'apply' && (
					<Button disabled={!ready} onClick={close}>
						Done
					</Button>
				)}
			</DialogFooter>
		</>
	)
}
