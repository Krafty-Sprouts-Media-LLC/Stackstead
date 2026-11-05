// Alerts (demo v2's observe.js): open problems by urgency, rules, where
// alerts go, and history. Tabs follow the address (#/alerts?tab=rules).
import { EllipsisIcon, PlusIcon, SparklesIcon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { IssueItem } from '../../components/issues'
import { EmptyState, Hint, PageHeader, Panel, SevStatus, SimpleTable, type Tone } from '../../components/kit'
import type { AlertRule, Severity } from '../../data/types'
import { useApp } from '../../state'
import { ChannelsPanel } from './channels'
import { Confirm, Pick, RouteTabs, Seg, TextField } from './ui'

const SEVS: Severity[] = ['outage', 'action', 'advisory']

const HISTORY: [string, string, Severity, string, string][] = [
	['Today 09:39', 'automations health check failing', 'outage', 'Assistant (auto-restart)', '3 min'],
	['Yesterday 11:05', '3 certificates expiring in 14 days', 'action', 'Assistant (renewed)', '2 min'],
	['Mon 22:14', 'main-01 CPU above 90% for 10 min', 'advisory', 'Ended by itself', '14 min'],
	['Last Thu 10:51', 'booking-api deployment failed', 'action', 'Adaeze (cancelled)', '6 min'],
]

function draftFromWords(text: string): { name: string; when: string; scope: string } {
	const t = text.toLowerCase()
	if (/slow|latency|p95/.test(t)) return { name: 'Slow responses (custom)', when: 'p95 latency > 1 s for 10 min', scope: t.includes('booking') ? 'booking-api' : 'All apps' }
	if (/disk/.test(t)) return { name: 'Disk above 90%', when: 'Disk > 90% for 5 min', scope: 'All servers' }
	if (/memory|ram/.test(t)) return { name: 'Memory near limit', when: 'Memory > 90% of limit for 10 min', scope: 'All apps' }
	if (/error|5xx/.test(t)) return { name: 'Errors above normal', when: '5xx rate > 3× its 7-day baseline for 5 min', scope: 'All apps' }
	return { name: text.slice(0, 40) || 'New rule', when: 'Uptime check fails from 2 regions for 1 min', scope: 'All public apps' }
}

function NewRule({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const { update, ws } = useApp()
	const [mode, setMode] = useState('words')
	const [words, setWords] = useState('')
	const [name, setName] = useState('')
	const [metric, setMetric] = useState('p95 latency')
	const [cond, setCond] = useState('> 3× its 7-day baseline')
	const [dur, setDur] = useState('10 min')
	const [scope, setScope] = useState('All apps')
	const [sev, setSev] = useState<Severity>('action')
	const notify = ws.channels.filter((c) => c.on).map((c) => c.name).join(', ') || 'Dashboard only'
	const ready = mode === 'words' ? words.trim().length > 3 : name.trim().length > 0
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>New alert rule</DialogTitle>
					<DialogDescription>Describe it in words and the assistant drafts it, or pick a metric, condition and duration.</DialogDescription>
				</DialogHeader>
				<div className="grid gap-3">
					<Seg
						label="How to write the rule"
						value={mode}
						onChange={setMode}
						options={[
							['words', 'Describe it'],
							['pick', 'Pick a metric'],
						]}
					/>
					{mode === 'words' ? (
						<div className="grid gap-1.5">
							<Label htmlFor="rule-words" className="text-[13px]">
								When should you be told?
							</Label>
							<Textarea id="rule-words" value={words} onChange={(e) => setWords(e.target.value)} placeholder="Tell me when booking-api gets slow for more than 10 minutes" className="text-[13px]" />
						</div>
					) : (
						<>
							<TextField id="rule-name" label="Name" value={name} onChange={setName} placeholder="Booking API slow" />
							<div className="grid gap-3 sm:grid-cols-3">
								<div className="grid gap-1.5">
									<Label className="text-[13px]">Metric</Label>
									<Pick label="Metric" value={metric} onChange={setMetric} options={['p95 latency', '5xx rate', 'CPU', 'Memory', 'Disk', 'Uptime check']} className="w-full" />
								</div>
								<div className="grid gap-1.5">
									<Label className="text-[13px]">Condition</Label>
									<Pick label="Condition" value={cond} onChange={setCond} options={['> 3× its 7-day baseline', '> 90%', '> 2%', 'fails from 2 regions']} className="w-full" />
								</div>
								<div className="grid gap-1.5">
									<Label className="text-[13px]">For</Label>
									<Pick label="Duration" value={dur} onChange={setDur} options={['1 min', '5 min', '10 min', '30 min']} className="w-full" />
								</div>
							</div>
							<div className="grid gap-1.5">
								<Label className="text-[13px]">Applies to</Label>
								<Pick label="Applies to" value={scope} onChange={setScope} options={['All apps', 'All public apps', 'All servers', ...ws.services.filter((s) => s.kind === 'app').map((s) => s.name)]} className="w-full" />
							</div>
						</>
					)}
					<div className="grid gap-1.5">
						<Label className="text-[13px]">Severity</Label>
						<Seg
							label="Severity"
							value={sev}
							onChange={(v) => setSev(v as Severity)}
							options={[
								['outage', 'Outage'],
								['action', 'Action needed'],
								['advisory', 'Advisory'],
							]}
						/>
					</div>
					<p className="text-[12px] text-muted-foreground">Notifies: {notify}. Change this in Where alerts go.</p>
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button
						disabled={!ready}
						onClick={() => {
							const r = mode === 'words' ? draftFromWords(words) : { name: name.trim(), when: `${metric} ${cond} for ${dur}`, scope }
							update((w) => {
								w.alertRules.push({ ...r, notify, sev, on: true })
							})
							onOpenChange(false)
							setWords('')
							setName('')
							toast.success(mode === 'words' ? `Drafted "${r.name}": ${r.when}. It is on; edit it any time.` : `Rule "${r.name}" is on.`)
						}}
					>
						{mode === 'words' ? (
							<>
								<SparklesIcon data-icon="inline-start" />
								Draft and turn on
							</>
						) : (
							'Create rule'
						)}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

function Rules() {
	const { ws, update } = useApp()
	const [adding, setAdding] = useState(false)
	const [removing, setRemoving] = useState<AlertRule | null>(null)
	return (
		<>
			<Panel
				pad={false}
				title={`Rules ${ws.alertRules.length ? `(${ws.alertRules.filter((r) => r.on).length} on)` : ''}`}
				actions={
					<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
						<PlusIcon data-icon="inline-start" />
						New rule
					</Button>
				}
			>
				{ws.alertRules.length ? (
					<SimpleTable
						rows={ws.alertRules}
						cols={[
							{
								h: 'On',
								className: 'w-12',
								cell: (r) => (
									<Switch
										size="sm"
										checked={r.on}
										aria-label={`${r.name} on`}
										onCheckedChange={(on) => {
											update((w) => {
												const x = w.alertRules.find((y) => y.name === r.name)
												if (x) x.on = on
											})
											toast(on ? `"${r.name}" is on.` : `"${r.name}" is off. It will not fire until you turn it back on.`)
										}}
									/>
								),
							},
							{ h: 'Rule', cell: (r) => <b>{r.name}</b> },
							{ h: 'Fires when', className: 'min-w-[220px] whitespace-normal', cell: (r) => r.when },
							{ h: 'Applies to', cell: (r) => r.scope },
							{ h: 'Severity', cell: (r) => <SevStatus sev={r.sev} /> },
							{ h: 'Notify', cell: (r) => r.notify },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'w-10 text-right',
								cell: (r) => (
									<DropdownMenu>
										<DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={`Actions for ${r.name}`} />}>
											<EllipsisIcon />
										</DropdownMenuTrigger>
										<DropdownMenuContent align="end">
											<DropdownMenuItem onClick={() => toast(`Sent a test alert for "${r.name}" to ${r.notify}.`)}>Send a test alert</DropdownMenuItem>
											<DropdownMenuItem variant="destructive" onClick={() => setRemoving(r)}>
												Delete rule
											</DropdownMenuItem>
										</DropdownMenuContent>
									</DropdownMenu>
								),
							},
						]}
					/>
				) : (
					<EmptyState
						icon="ph-sliders-horizontal"
						title="No alert rules yet"
						text="Without rules, problems show in the dashboard but nobody is told. Start with App is down and Backup failed."
						action={
							<Button size="sm" onClick={() => setAdding(true)}>
								New rule
							</Button>
						}
					/>
				)}
			</Panel>
			<Hint className="mt-2">Rules use baselines where possible ("3× slower than its usual"), so they adapt to each service instead of needing fixed numbers.</Hint>
			<NewRule open={adding} onOpenChange={setAdding} />
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Delete "${removing?.name}"?`}
				desc="Nobody is told when this happens any more. Open alerts it raised stay until they are resolved."
				action="Delete rule"
				onConfirm={() => {
					const n = removing?.name
					update((w) => {
						w.alertRules = w.alertRules.filter((r) => r.name !== n)
					})
					toast(`Deleted "${n}".`)
				}}
			/>
		</>
	)
}

export function AlertsPage() {
	const { ws, wsId, route } = useApp()
	const tab = ['open', 'rules', 'channels', 'history'].includes(route.q.tab) ? route.q.tab : 'open'
	const tone: Tone = ws.issues.some((i) => i.sev === 'outage') ? 'err' : ws.issues.some((i) => i.sev === 'action') ? 'warn' : ws.issues.length ? 'idle' : 'ok'
	const history = wsId === 'hp' ? HISTORY : []
	return (
		<>
			<PageHeader
				title="Alerts"
				desc="Problems, grouped by how urgent they are. Outage means visitors are affected now. Action needed means it will become a problem. Advisory is worth knowing."
				status={
					ws.issues.length
						? { tone, word: `${ws.issues.length} open`, sentence: SEVS.map((s) => [s, ws.issues.filter((i) => i.sev === s).length] as const).filter(([, n]) => n).map(([s, n]) => s === 'outage' ? `${n} outage${n === 1 ? '' : 's'}` : s === 'action' ? `${n} need${n === 1 ? 's' : ''} action` : `${n} advisor${n === 1 ? 'y' : 'ies'}`).join(', ') + '.' }
						: { tone: 'ok', word: 'Nothing open', sentence: 'Everything is within its rules.' }
				}
			/>
			<RouteTabs
				value={tab}
				href={(k) => `#/alerts?tab=${k}`}
				items={[
					['open', 'Open', 'ph-warning-circle', ws.issues.length],
					['rules', 'Rules', 'ph-sliders-horizontal', ws.alertRules.length],
					['channels', 'Where alerts go', 'ph-paper-plane-tilt'],
					['history', 'History', 'ph-clock-counter-clockwise'],
				]}
			/>
			{tab === 'open' &&
				(ws.issues.length ? (
					<>
						<div className="mb-3 flex flex-wrap gap-2 text-[13px]">
							{SEVS.map((s) => (
								<span key={s} className="inline-flex items-center gap-2 rounded-md border px-2.5 py-1">
									<SevStatus sev={s} />
									<b className="tabular-nums">{ws.issues.filter((i) => i.sev === s).length}</b>
								</span>
							))}
						</div>
						<Panel pad={false}>
							<ul className="divide-y">
								{ws.issues.map((x, i) => (
									<IssueItem key={`${x.id}-${i}`} x={x} />
								))}
							</ul>
						</Panel>
					</>
				) : (
					<Panel>
						<EmptyState icon="ph-check-circle" title="No open alerts" text="Everything is within its rules. New problems appear here and in your notification channels." />
					</Panel>
				))}
			{tab === 'rules' && <Rules />}
			{tab === 'channels' && <ChannelsPanel />}
			{tab === 'history' && (
				<Panel pad={false} title="Last 90 days">
					<SimpleTable
						rows={history}
						empty="No alerts in the last 90 days."
						cols={[
							{ h: 'When', cell: (x) => <span className="whitespace-nowrap">{x[0]}</span> },
							{ h: 'Alert', cell: (x) => x[1] },
							{ h: 'Severity', cell: (x) => <SevStatus sev={x[2]} /> },
							{ h: 'Resolved by', cell: (x) => x[3] },
							{ h: 'Lasted', cell: (x) => x[4] },
						]}
					/>
				</Panel>
			)}
		</>
	)
}
