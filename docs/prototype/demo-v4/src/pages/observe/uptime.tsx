// Uptime (demo v2's observe.js): checks of public addresses from several
// places, 90 days of history per monitor, a status page and new monitors.
import { PlusIcon, RadioIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'
import { Dot, EmptyState, PageHeader, Panel, Status } from '../../components/kit'
import type { Monitor } from '../../data/types'
import { useApp } from '../../state'
import { Pick, Seg, TextField } from './ui'

function bars(m: Monitor): ('ok' | 'warn' | 'err')[] {
	return Array.from({ length: 90 }, (_, i) => (m.incidents.includes(i) ? (m.status === 'warn' && i === 89 ? 'warn' : 'err') : 'ok'))
}
const BAR = { ok: 'bg-emerald-400', warn: 'bg-amber-400', err: 'bg-rose-400' }
const BAR_WORD = { ok: 'up', warn: 'slow', err: 'down for part of the day' }

function NewMonitor({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const { update } = useApp()
	const [kind, setKind] = useState('url')
	const [name, setName] = useState('')
	const [url, setUrl] = useState('')
	const [every, setEvery] = useState('60 s')
	const [regions, setRegions] = useState('London, Frankfurt')
	const ok = name.trim() && (kind === 'cron' || url.trim())
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>New monitor</DialogTitle>
					<DialogDescription>Checked from outside your servers, like a visitor would.</DialogDescription>
				</DialogHeader>
				<div className="grid gap-3">
					<div className="grid gap-1.5">
						<Label className="text-[13px]">What to check</Label>
						<Seg
							label="Monitor type"
							value={kind}
							onChange={setKind}
							options={[
								['url', 'Web address'],
								['keyword', 'Keyword on a page'],
								['tcp', 'TCP port'],
								['cron', 'Cron check-in'],
							]}
						/>
					</div>
					<TextField id="mon-name" label="Name" value={name} onChange={setName} placeholder="Booking page" />
					{kind !== 'cron' ? (
						<TextField
							id="mon-url"
							label={kind === 'tcp' ? 'Host and port' : 'Address'}
							value={url}
							onChange={setUrl}
							mono
							placeholder={kind === 'tcp' ? 'orders-db.internal:5432' : 'https://api.portal.example.com/health'}
							help={kind === 'keyword' ? 'Up when the page contains the word you give next (set after creating).' : undefined}
						/>
					) : (
						<p className="text-[13px] text-muted-foreground">You get a unique address to call when the job finishes. If it is not called on time, you are alerted.</p>
					)}
					<div className="grid grid-cols-2 gap-3">
						<div className="grid gap-1.5">
							<Label className="text-[13px]">Every</Label>
							<Pick label="Check every" value={every} onChange={setEvery} options={['30 s', '60 s', '5 min']} className="w-full" />
						</div>
						<div className="grid gap-1.5">
							<Label className="text-[13px]">From</Label>
							<Pick label="Check from" value={regions} onChange={setRegions} options={['London, Frankfurt', 'London, Frankfurt, Virginia', 'London, Frankfurt, Lagos', 'Frankfurt']} className="w-full" />
						</div>
					</div>
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button
						disabled={!ok}
						onClick={() => {
							update((w) => {
								w.monitors.push({
									name: name.trim(),
									url: kind === 'cron' ? 'Check-in (cron heartbeat)' : url.trim(),
									every: kind === 'cron' ? 'Daily' : every,
									regions: kind === 'cron' ? 'n/a' : regions,
									up: 100,
									avg: null,
									status: 'ok',
									incidents: [],
								})
							})
							onOpenChange(false)
							setName('')
							setUrl('')
							toast.success(`${name.trim()} is being checked. The first result arrives within a minute.`)
						}}
					>
						Create monitor
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

export function UptimePage() {
	const { ws } = useApp()
	const [adding, setAdding] = useState(false)
	const m = ws.monitors
	const slow = m.filter((x) => x.status === 'warn')
	const down = m.filter((x) => x.status === 'err')
	return (
		<>
			<PageHeader
				title="Uptime"
				desc="Checks your public addresses from several places in the world, like a visitor would. Separate from the server helper, so it still works if a whole server is down."
				status={
					m.length
						? down.length
							? { tone: 'err', word: `${down.length} down`, sentence: `${down.map((x) => x.name).join(', ')} is not answering.` }
							: slow.length
								? { tone: 'warn', word: `${slow.length} slow`, sentence: `${m.length - slow.length} of ${m.length} monitors are up and fast. ${slow.map((x) => x.name).join(', ')} answers, but slowly.` }
								: { tone: 'ok', word: 'All up', sentence: `All ${m.length} monitors are up.` }
						: undefined
				}
				actions={
					<>
						<Button variant="outline" size="sm" onClick={() => toast('Status page: status.harbourpine.example shows these monitors to your customers.')}>
							<RadioIcon data-icon="inline-start" />
							Status page
						</Button>
						<Button size="sm" onClick={() => setAdding(true)}>
							<PlusIcon data-icon="inline-start" />
							New monitor
						</Button>
					</>
				}
			/>
			{m.length ? (
				<div className="space-y-3">
					{m.map((x, i) => (
						<Panel key={`${x.name}-${i}`}>
							<div className="flex flex-wrap items-center gap-x-4 gap-y-1">
								{x.status === 'ok' ? <Status tone="ok">Up</Status> : x.status === 'warn' ? <Status tone="warn">Slow</Status> : <Status tone="err">Down</Status>}
								<span className="font-semibold">{x.name}</span>
								<span className="font-mono text-[12px] break-all text-muted-foreground">{x.url}</span>
								<span className="ml-auto text-[12px] text-muted-foreground">
									every {x.every}, from {x.regions}
								</span>
							</div>
							<div className="mt-3 flex gap-px" role="img" aria-label={`${x.name}: ${x.incidents.length} day${x.incidents.length === 1 ? '' : 's'} with problems in the last 90 days`}>
								{bars(x).map((c, j) => (
									<div key={j} className={cn('h-7 min-w-0 flex-1 rounded-[1px]', BAR[c])} title={`${90 - j} days ago: ${BAR_WORD[c]}`} />
								))}
							</div>
							<div className="mt-2 flex flex-wrap justify-between gap-2 text-[12px] text-muted-foreground">
								<span>90 days ago</span>
								<span>
									<b className="text-foreground">{x.up}%</b> up
									{x.avg != null && (
										<>
											, average response <b className="text-foreground">{x.avg} ms</b>
										</>
									)}
								</span>
								<span>Today</span>
							</div>
						</Panel>
					))}
					<p className="flex flex-wrap gap-4 text-[12px] text-muted-foreground">
						<span className="inline-flex items-center gap-1.5">
							<Dot tone="ok" />
							Up all day
						</span>
						<span className="inline-flex items-center gap-1.5">
							<Dot tone="warn" />
							Slow
						</span>
						<span className="inline-flex items-center gap-1.5">
							<Dot tone="err" />
							Down for part of the day
						</span>
					</p>
				</div>
			) : (
				<Panel>
					<EmptyState
						icon="ph-heartbeat"
						title="No monitors yet"
						text="Add a monitor for each public address. You are told when it stops answering, even if the whole server is down."
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								New monitor
							</Button>
						}
					/>
				</Panel>
			)}
			<NewMonitor open={adding} onOpenChange={setAdding} />
		</>
	)
}
