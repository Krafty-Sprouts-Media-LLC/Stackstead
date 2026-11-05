// Notification channels ("Where alerts go"), shared by Alerts and Settings:
// the table with on/off, test and connect, plus the add/connect dialog.
import { PlusIcon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { EmptyState, Panel, SimpleTable, Status } from '../../components/kit'
import type { Channel } from '../../data/types'
import { useApp } from '../../state'
import { Pick, TextField } from './ui'

const KINDS: [string, string, string][] = [
	['Email', 'Address', 'ops@example.com'],
	['Telegram', 'Bot and chat', '@your_bot to "Ops"'],
	['WhatsApp', 'Phone number', '+234 803 000 0000'],
	['Slack', 'Channel', '#ops'],
	['Discord', 'Webhook address', 'https://discord.com/api/webhooks/...'],
	['Webhook', 'Address (signed)', 'https://hooks.example.com/stackstead'],
]
const EVENTS = ['All', 'Outage, Action needed', 'Outage only']

function ChannelDialog({ open, onOpenChange, preset }: { open: boolean; onOpenChange: (o: boolean) => void; preset?: string }) {
	const { update } = useApp()
	const [kind, setKind] = useState(preset ?? 'Email')
	const [target, setTarget] = useState('')
	const [events, setEvents] = useState('All')
	const [seen, setSeen] = useState(preset)
	if (seen !== preset) {
		setSeen(preset)
		setKind(preset ?? 'Email')
	}
	const k = KINDS.find((x) => x[0] === kind) ?? KINDS[0]
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>{preset ? `Connect ${preset}` : 'Add a channel'}</DialogTitle>
					<DialogDescription>Alerts go here as soon as a rule fires. You can send a test message after adding it.</DialogDescription>
				</DialogHeader>
				<div className="grid gap-3">
					{!preset && (
						<div className="grid gap-1.5">
							<Label className="text-[13px]">Channel</Label>
							<Pick label="Channel type" value={kind} onChange={setKind} options={KINDS.map((x) => x[0])} className="w-full" />
						</div>
					)}
					<TextField id="ch-target" label={k[1]} value={target} onChange={setTarget} placeholder={k[2]} mono={kind === 'Webhook' || kind === 'Discord'} />
					<div className="grid gap-1.5">
						<Label className="text-[13px]">Which alerts</Label>
						<Pick label="Which alerts" value={events} onChange={setEvents} options={EVENTS} className="w-full" />
					</div>
				</div>
				<DialogFooter>
					<Button variant="outline" onClick={() => onOpenChange(false)}>
						Cancel
					</Button>
					<Button
						disabled={!target.trim()}
						onClick={() => {
							update((w) => {
								const ex = w.channels.find((c) => c.name === kind)
								if (ex) Object.assign(ex, { target: target.trim(), events, on: true })
								else w.channels.push({ name: kind, target: target.trim(), events, on: true })
							})
							onOpenChange(false)
							setTarget('')
							toast.success(`${kind} is connected. A test message is on its way.`)
						}}
					>
						{preset ? 'Connect' : 'Add channel'}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	)
}

/** The channels panel. */
export function ChannelsPanel({ title, actions }: { title?: string; actions?: ReactNode }) {
	const { ws, update } = useApp()
	const [dialog, setDialog] = useState<{ preset?: string } | null>(null)
	const connected = (c: Channel) => c.target !== 'Not connected'
	return (
		<>
			<Panel
				title={title ?? 'Where alerts go'}
				hint="Each channel gets the alerts you pick. Outages can wake someone up; advisories wait for the weekly report."
				pad={false}
				actions={
					<>
						{actions}
						<Button size="sm" variant="outline" onClick={() => setDialog({})}>
							<PlusIcon data-icon="inline-start" />
							Add channel
						</Button>
					</>
				}
			>
				{ws.channels.length ? (
					<SimpleTable
						rows={ws.channels}
						cols={[
							{ h: 'On', className: 'w-12', cell: (c) => <Switch size="sm" checked={c.on} disabled={!connected(c)} aria-label={`${c.name} on`} onCheckedChange={(on) => {
								update((w) => {
									const x = w.channels.find((y) => y.name === c.name)
									if (x) x.on = on
								})
								toast(on ? `${c.name} turned on.` : `${c.name} paused. Alerts skip it until you turn it back on.`)
							}} /> },
							{ h: 'Channel', cell: (c) => <b>{c.name}</b> },
							{ h: 'Sends to', className: 'max-w-[320px] whitespace-normal break-all', cell: (c) => c.target },
							{ h: 'Which alerts', cell: (c) => c.events },
							{ h: 'Status', cell: (c) => (!connected(c) ? <Status tone="idle">Not connected</Status> : c.on ? <Status tone="ok">Active</Status> : <Status tone="idle">Paused</Status>) },
							{
								h: <span className="sr-only">Actions</span>,
								className: 'text-right',
								cell: (c) =>
									connected(c) ? (
										<Button size="sm" variant="outline" onClick={() => toast.success(`Test message sent to ${c.name}.`)}>
											Send test
										</Button>
									) : (
										<Button size="sm" variant="outline" onClick={() => setDialog({ preset: c.name })}>
											Connect
										</Button>
									),
							},
						]}
					/>
				) : (
					<EmptyState
						icon="ph-paper-plane-tilt"
						title="No channels yet"
						text="Alerts only show in the dashboard until you add a channel. Add email first, then Telegram or WhatsApp for outages."
						action={
							<Button size="sm" onClick={() => setDialog({})}>
								Add channel
							</Button>
						}
					/>
				)}
			</Panel>
			<ChannelDialog open={!!dialog} onOpenChange={(o) => !o && setDialog(null)} preset={dialog?.preset} />
		</>
	)
}
