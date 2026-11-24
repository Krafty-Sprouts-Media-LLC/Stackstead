// The workspace's Settings, Where alerts go (redesign/v6 settings.js,
// workspace.notify): each channel on a line with its state and where it
// sends; adding, testing, editing and removing open in a side panel. Slack and
// quiet hours are not built yet (alert routing, issue 426), so they show as Coming
// soon.
import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { api } from '@/api/client'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import type { Line } from '@/routes/settings/engine'
import { type Channel, Channels } from '@/routes/settings/NotificationsSettings'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATUS: Record<Channel['status'], ['ok' | 'off' | 'err', string]> = {
	on: ['ok', 'On'],
	off: ['off', 'Off until a test arrives'],
	paused: ['err', 'Paused'],
	'not-delivering': ['err', 'Not delivering'],
}

const KIND: Record<Channel['kind'], string> = { email: 'Email', telegram: 'Telegram' }

/** Where a channel sends, in words. */
function target(c: Channel): string {
	if (c.kind === 'email')
		return c.config.others ? `To people by their choice, and ${c.config.others}` : 'To people by their choice'
	return c.config.chatId ? `To chat ${c.config.chatId}` : c.name
}

/** The lines of Where alerts go, and the side panel they open. */
export function useAlertsGo(): { lines: Line[]; dialogs: ReactNode } {
	const w = useCurrentWorkspace()
	const admin = atLeast(w.role, 'admin')
	const base = `/api/v1/workspaces/${w.id}/notifications/channels`
	const channels = useQuery({
		queryKey: ['channels', base],
		queryFn: () => api<{ channels: Channel[] }>(base).then((r) => r.channels),
		enabled: admin,
	})
	const [open, setOpen] = useState(false)
	const list = channels.data ?? []
	const lines: Line[] = list.map((c) => {
		const [tone, word] = STATUS[c.status]
		const same = list.filter((x) => x.kind === c.kind).length > 1
		return {
			k: `channel-${c.id}`,
			label: same ? `${KIND[c.kind]}: ${c.name}` : KIND[c.kind],
			type: 'custom',
			tip: c.lastError ? `${target(c)}. Last error: ${c.lastError}` : `${target(c)}.`,
			render: () => (
				<span className="flex min-w-0 items-center gap-3">
					<span className="min-w-0 truncate text-ink-2">{target(c)}</span>
					<StateWord tone={tone}>{word}</StateWord>
				</span>
			),
		}
	})
	if (admin)
		lines.push({
			k: 'channels',
			label: list.length ? 'Add, test or change a channel' : 'Channels',
			type: 'custom',
			tip: 'Email and Telegram. A channel is used once a test message arrives.',
			render: () => (
				<span className="flex items-center gap-3">
					{list.length === 0 && <span className="text-ink-3">None yet</span>}
					<Button
						size="sm"
						variant="outline"
						aria-label="Manage: Where alerts go"
						onClick={() => setOpen(true)}
					>
						{list.length ? 'Manage' : 'Add a channel'}
					</Button>
				</span>
			),
		})
	else
		lines.push({
			k: 'channels',
			label: 'Channels',
			type: 'info',
			text: 'Owners and admins choose where alerts go.',
		})
	lines.push(
		{
			k: 'slack',
			label: 'Slack',
			type: 'switch',
			value: false,
			tip: 'Connect a channel to turn it on.',
			soon: 'sending alerts to Slack.',
		},
		{
			k: 'quiet',
			label: 'Quiet hours',
			type: 'pick',
			value: 'off',
			opts: [
				['off', 'None'],
				['23', '23:00 to 07:00'],
				['22', '22:00 to 08:00'],
			],
			tip: 'In your time zone. Only "down" alerts come through.',
			soon: 'who hears about which alert, and when (issue 426).',
		},
	)
	return {
		lines,
		dialogs: admin && (
			<Sheet open={open} onOpenChange={setOpen}>
				<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
					<SheetHeader>
						<SheetTitle>Where alerts go</SheetTitle>
					</SheetHeader>
					<div className="px-4 pb-6">
						<Channels
							base={base}
							title="Channels"
							note="Backups that fail, are late, or a storage nearly full: once when it starts, then at most once a day, and once more when it works again."
						/>
					</div>
				</SheetContent>
			</Sheet>
		),
	}
}
