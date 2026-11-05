// One "Needs attention" item, in the message style: what happened, does it
// matter, what to do, plus the technical line. Shown on Home and in Alerts.
import { CopyIcon, SparklesIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import type { Issue } from '../data/types'
import { useApp } from '../state'
import { A, SevStatus, SimpleTable, Status, Tag } from './kit'
import { StepRunner } from './steps'

function Target({ id }: { id: string }) {
	const { svc, server } = useApp()
	const s = svc(id)
	if (s) return <A to={`#/${s.kind === 'database' ? 'database' : 'service'}/${id}`}>{id}</A>
	if (server(id)) return <A to={`#/server/${id}`}>{id}</A>
	return <span className="font-medium text-foreground">{id}</span>
}

const FIX_STEPS = [
	'Checking Backblaze bucket usage (99.6 of 100 GB)',
	'Pruning 2 snapshots past the retention policy (4.2 GB freed)',
	'Backing up bakery-uploads: 1,284 files, 3.1 GB new data',
	'Verifying the snapshot can be read back (restic check)',
	'Raising an advisory: bucket will fill again in about 5 weeks, consider a higher quota',
]

export function IssueItem({ x, compact = false }: { x: Issue; compact?: boolean }) {
	const { go, ask, update } = useApp()
	const [fixing, setFixing] = useState(false)
	const [done, setDone] = useState(false)
	const [dns, setDns] = useState(false)

	const primary = x.autoFixable ? (
		<Button size="sm" onClick={() => setFixing(true)}>
			Fix it
		</Button>
	) : x.approval ? (
		<Button size="sm" onClick={() => go(`#/assistant?approval=${x.approval}`)}>
			Review proposed fix
		</Button>
	) : x.kind === 'Server not reporting' ? (
		<Button size="sm" onClick={() => go(`#/server/${x.target}`)}>
			Open server
		</Button>
	) : x.kind === 'Deploy failed' ? (
		<Button size="sm" onClick={() => toast('Retrying the analytics update with a 5-minute health-check window. Follow it in Deployments.')}>
			Retry with 5 min window
		</Button>
	) : (
		<Button size="sm" onClick={() => setDns(true)}>
			Show DNS record
		</Button>
	)

	return (
		<li className="px-4 py-3.5">
			<div className="flex flex-wrap items-center gap-x-3 gap-y-1">
				<SevStatus sev={x.sev} />
				<Tag>{x.kind}</Tag>
				<span className="text-[12px] text-muted-foreground">
					<Target id={x.target} />, for {x.since}
				</span>
			</div>
			<p className="mt-1.5 font-medium">{x.title}</p>
			{!compact && (
				<div className="mt-1.5 grid gap-1 text-[13px] text-muted-foreground">
					<p>
						<span className="font-medium text-foreground">What happened:</span> {x.what}
					</p>
					<p>
						<span className="font-medium text-foreground">Does it matter:</span> {x.matters}
					</p>
					<p>
						<span className="font-medium text-foreground">What to do:</span> {x.todo}
					</p>
					<p className="font-mono text-[11px]">{x.tech}</p>
				</div>
			)}
			<div className="mt-2.5 flex flex-wrap gap-1.5">
				{primary}
				<Button size="sm" variant="outline" onClick={() => ask(`Investigate: ${x.title}`)}>
					<SparklesIcon data-icon="inline-start" />
					Investigate with AI
				</Button>
				<Button
					size="sm"
					variant="ghost"
					onClick={() => {
						update((w) => {
							w.issues = w.issues.filter((i) => i.id !== x.id)
						})
						toast('Snoozed for 24 hours. It comes back if it gets worse.')
					}}
				>
					Snooze 24 h
				</Button>
			</div>

			<Sheet open={fixing} onOpenChange={setFixing}>
				<SheetContent className="flex w-full flex-col sm:max-w-[520px]">
					<SheetHeader>
						<SheetTitle>Fix: {x.title}</SheetTitle>
						<SheetDescription>A safe action: nothing current is deleted. It is recorded in Activity.</SheetDescription>
					</SheetHeader>
					<div className="flex-1 overflow-y-auto px-4">
						{fixing && (
							<StepRunner
								steps={FIX_STEPS}
								onDone={() => {
									setDone(true)
									toast.success('Bakery Shop uploads are backed up again.')
								}}
							/>
						)}
					</div>
					<SheetFooter>
						<Button
							disabled={!done}
							onClick={() => {
								setFixing(false)
								update((w) => {
									w.issues = w.issues.filter((i) => i.id !== x.id)
									const s = w.services.find((s) => s.id === 'bakery-shop')
									if (s) s.backup.files = 'ok'
									w.backups.runs.unshift({ id: 'r-9082', target: 'bakery-uploads', kind: 'Volume', policy: 'Manual (fix)', started: 'Just now', duration: '2 m 04 s', size: '3.1 GB added', status: 'ok', dest: 'b2' })
									w.activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'fixed the failing uploads backup (pruned 2 expired snapshots, re-ran backup)', target: 'bakery-shop' })
								})
							}}
						>
							Done
						</Button>
					</SheetFooter>
				</SheetContent>
			</Sheet>

			<Dialog open={dns} onOpenChange={setDns}>
				<DialogContent className="sm:max-w-xl">
					<DialogHeader>
						<DialogTitle>Point {x.target} here</DialogTitle>
						<DialogDescription>Add or change this record at your domain provider. HTTPS is issued automatically once it resolves.</DialogDescription>
					</DialogHeader>
					<div className="rounded-md border">
						<SimpleTable
							cols={[
								{ h: 'Type', cell: (r: string[]) => r[0] },
								{ h: 'Name', cell: (r) => <span className="font-mono">{r[1]}</span> },
								{ h: 'Value', cell: (r) => <span className="font-mono">{r[2]}</span> },
								{ h: 'TTL', cell: (r) => r[3] },
								{
									h: <span className="sr-only">Copy</span>,
									cell: (r) => (
										<Button
											variant="ghost"
											size="icon-xs"
											aria-label={`Copy ${r[2]}`}
											onClick={() => {
												void navigator.clipboard?.writeText(r[2])
												toast('Copied to clipboard.')
											}}
										>
											<CopyIcon />
										</Button>
									),
								},
							]}
							rows={[
								['A', 'booking', '178.62.40.117', '300'],
								['AAAA', 'booking', '2a03:b0c0:1:d0::e1:7001', '300'],
							]}
						/>
					</div>
					<p className="text-[13px]">
						Current answer: <span className="font-mono">104.21.7.88</span> <Status tone="err">not pointing here</Status>
					</p>
					<DialogFooter>
						<Button variant="outline" onClick={() => toast('Checked again: still 104.21.7.88. DNS changes can take up to an hour.')}>
							Check again
						</Button>
						<Button onClick={() => setDns(false)}>Done</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</li>
	)
}
