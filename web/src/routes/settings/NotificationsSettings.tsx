// Settings, Notifications: where Stackstead tells people about problems, by
// email (SMTP) and Telegram. In Phase 4 that means backups that fail, are
// late, or a storage nearly full; more kinds come with alerts (Phase 5). A
// channel is off until a test message from it arrives. Its secret (a mail
// password or a bot token) is stored sealed and never shown again. The same
// list serves a workspace and, for instance admins, the installation.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Confirm, useLast } from '@/components/confirm'
import { Choice, Field } from '@/components/form'
import { PanelList, PanelListItem } from '@/components/panel-list'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { CHANNEL_STATE } from '@/routes/settings/notify'

export interface Channel {
	id: string
	kind: 'email' | 'telegram'
	name: string
	config: Record<string, string>
	on: boolean
	failsInARow: number
	lastError: string
	status: 'on' | 'off' | 'paused' | 'not-delivering'
	hasSecret: boolean
	/** The levels it gets: wake, today, keep. */
	levels?: ('wake' | 'today' | 'keep')[]
	/** When setup failures paused it; null when it is not paused. */
	pausedAt?: string | null
}

const STATUS = CHANNEL_STATE

type Draft = Record<string, string>

function ChannelDialog({
	base,
	kind,
	editing,
	onClose,
}: {
	base: string
	kind: Channel['kind'] | null
	editing: Channel | null
	onClose: () => void
}) {
	const qc = useQueryClient()
	const open = !!kind
	const [f, setF] = useState<Draft>({})
	const [seeded, setSeeded] = useState<string | null>(null)
	const [error, setError] = useState('')
	const key = `${kind}-${editing?.id ?? 'new'}`
	if (open && seeded !== key) {
		setSeeded(key)
		setError('')
		setF(editing ? { name: editing.name, ...editing.config, secret: '' } : { tls: 'starttls', port: '587' })
	}
	const set = (k: string) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	// Its server is the mail service's, set on its own: with one there, this is who else gets email
	// (#2322). Sent again from here it would replace the service, its login with it.
	const all = base.replace(/\/channels$/, '')
	const mail = useQuery({
		queryKey: ['channels', base, 'mail'],
		queryFn: () => api<{ mail?: { configured: boolean; host?: string } }>(all).then((r) => r.mail ?? null),
		enabled: kind === 'email',
	})
	const service = mail.data?.configured ? mail.data : undefined
	const save = useMutation({
		mutationFn: async () => {
			const body = service ? { name: f.name, others: f.others ?? '', kind } : { ...f, kind }
			const saved = editing
				? await api<{ id: string }>(`${base}/${editing.id}`, { method: 'PUT', body })
				: await api<{ id: string }>(base, { method: 'POST', body })
			return api<{ ok: boolean; message?: string }>(`${base}/${saved.id}/test`, { method: 'POST' })
		},
		onSuccess: (r) => {
			qc.invalidateQueries({ queryKey: ['channels', base] })
			if (!r.ok) {
				setError(`Saved, but the test message did not arrive, so the channel is off: ${r.message ?? ''}`)
				return
			}
			toast.success('Test sent. Check that it arrived; the channel is on.')
			setSeeded(null)
			onClose()
		},
		onError: (e) => setError(e.message),
	})
	const others = (
		<Field
			label="Other addresses"
			value={f.others ?? ''}
			onChange={set('others')}
			placeholder="team@example.com"
			hint="Optional. People in the workspace get email by their own choice; add a shared inbox here."
		/>
	)
	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				if (!o) {
					setSeeded(null)
					onClose()
				}
			}}
		>
			<DialogContent icon="bell">
				<DialogHeader>
					<DialogTitle>{kind === 'email' ? 'Email (SMTP)' : 'Telegram'}</DialogTitle>
					<DialogDescription>
						{service
							? `Sent through the mail service, ${service.host}. Change that one in Settings, Mail service.`
							: kind === 'email'
								? 'Your mail provider gives you these: ZeptoMail, Resend, Postmark, SES, Mailgun or any SMTP server.'
								: 'Make a bot with BotFather, add it to your chat, and paste its token and the chat ID.'}{' '}
						A test message is sent when you save; the channel is used once it arrives.
					</DialogDescription>
				</DialogHeader>
				<form
					className="grid gap-3"
					onSubmit={(e) => {
						e.preventDefault()
						setError('')
						save.mutate()
					}}
				>
					<Field label="Name" value={f.name ?? ''} onChange={set('name')} required />
					{kind === 'telegram' ? (
						<>
							<Field
								label="Chat ID"
								value={f.chatId ?? ''}
								onChange={set('chatId')}
								required
								hint="For a group it starts with -100."
							/>
							<Field
								label="Bot token"
								secret
								value={f.secret ?? ''}
								onChange={set('secret')}
								required={!editing}
								hint={editing ? 'Leave empty to keep the saved one.' : undefined}
							/>
						</>
					) : mail.isPending ? (
						<p role="status" className="text-ink-2">
							Looking at the mail service…
						</p>
					) : mail.isError ? (
						<FormError>{`The mail service could not be read. ${mail.error.message}`}</FormError>
					) : service ? (
						others
					) : (
						<>
							<div className="flex flex-wrap gap-3">
								<div className="min-w-0 flex-1 basis-48">
									<Field
										label="Mail server"
										value={f.host ?? ''}
										onChange={set('host')}
										placeholder="smtp.zeptomail.com"
										required
									/>
								</div>
								<div className="w-20 max-w-full">
									<Field label="Port" value={f.port ?? ''} onChange={set('port')} required />
								</div>
							</div>
							<Choice
								label="Encryption"
								value={f.tls ?? 'starttls'}
								onChange={set('tls')}
								options={[
									['starttls', 'STARTTLS (usually port 587)'],
									['tls', 'TLS (usually port 465)'],
									['none', 'None (no login)'],
								]}
							/>
							<Field label="Login" value={f.username ?? ''} onChange={set('username')} />
							<Field
								label="Password"
								secret
								value={f.secret ?? ''}
								onChange={set('secret')}
								hint={editing ? 'Leave empty to keep the saved one.' : undefined}
							/>
							<Field
								label="From"
								value={f.from ?? ''}
								onChange={set('from')}
								placeholder="Stackstead <alerts@example.com>"
								required
							/>
							{others}
						</>
					)}
					{error && <FormError>{error}</FormError>}
					<DialogFooter>
						<Button
							type="button"
							variant="outline"
							onClick={() => {
								setSeeded(null)
								onClose()
							}}
						>
							Cancel
						</Button>
						<Button type="submit" disabled={save.isPending || (kind === 'email' && !mail.isSuccess)}>
							{save.isPending ? 'Sending…' : 'Save and send a test'}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	)
}

/** The channels at base (a workspace's, or the installation's). */
export function Channels({ base, title, note }: { base: string; title: string; note: string }) {
	const qc = useQueryClient()
	const channels = useQuery({
		queryKey: ['channels', base],
		queryFn: () => api<{ channels: Channel[] }>(base).then((r) => r.channels),
	})
	const [dialog, setDialog] = useState<{ kind: Channel['kind']; editing: Channel | null } | null>(null)
	const [removing, setRemoving] = useState<Channel | null>(null)
	const lastRemoving = useLast(removing)
	const [why, setWhy] = useState<Record<string, string>>({})
	const test = useMutation({
		mutationFn: (c: Channel) =>
			api<{ ok: boolean; message?: string }>(`${base}/${c.id}/test`, { method: 'POST' }),
		onSuccess: (r, c) => {
			qc.invalidateQueries({ queryKey: ['channels', base] })
			setWhy((x) => ({ ...x, [c.id]: r.ok ? '' : (r.message ?? '') }))
			if (r.ok) toast.success(`Test sent through ${c.name}.`)
		},
		onError: (e) => toast.error(e.message),
	})
	return (
		<>
			<Section
				title={title}
				note={note}
				action={
					<div className="flex flex-wrap gap-2">
						<Button size="sm" variant="outline" onClick={() => setDialog({ kind: 'email', editing: null })}>
							Add email
						</Button>
						<Button
							size="sm"
							variant="outline"
							onClick={() => setDialog({ kind: 'telegram', editing: null })}
						>
							Add Telegram
						</Button>
					</div>
				}
			>
				{channels.isError ? (
					<p className="text-ink-2">The channels could not be read. {channels.error.message}</p>
				) : channels.data?.length ? (
					<PanelList label={title}>
						{channels.data.map((c) => {
							const error =
								why[c.id] || ((c.status === 'not-delivering' || c.status === 'paused') && c.lastError)
							return (
								<PanelListItem
									key={c.id}
									wideActions
									label={c.name}
									state={
										<StateWord tone={STATUS[c.status][0]} className="shrink-0">
											{STATUS[c.status][1]}
										</StateWord>
									}
									facts={
										c.kind === 'email'
											? `Email to people by their choice${c.config.others ? `, and ${c.config.others}` : ''}`
											: `Telegram chat ${c.config.chatId}`
									}
									detail={error && <p className="text-note break-words text-err-ink">{error}</p>}
									actions={
										<>
											<Button
												size="sm"
												variant="outline"
												disabled={test.isPending}
												onClick={() => test.mutate(c)}
											>
												Send test
											</Button>
											<Button
												size="sm"
												variant="ghost"
												onClick={() => setDialog({ kind: c.kind, editing: c })}
											>
												Edit
											</Button>
											<Button size="sm" variant="ghost" onClick={() => setRemoving(c)}>
												Remove
											</Button>
										</>
									}
								/>
							)
						})}
					</PanelList>
				) : (
					<p className="py-3 text-ui text-ink-3">
						No channel yet. Without one, problems show on Home and in Activity only.
					</p>
				)}
			</Section>
			<ChannelDialog
				base={base}
				kind={dialog?.kind ?? null}
				editing={dialog?.editing ?? null}
				onClose={() => setDialog(null)}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${lastRemoving?.name ?? ''}?`}
				desc="Nothing more is sent through it. Problems still show on Home and in Activity."
				action="Remove"
				onConfirm={async () => {
					if (!removing) return
					await api(`${base}/${removing.id}`, { method: 'DELETE' })
					qc.invalidateQueries({ queryKey: ['channels', base] })
					setRemoving(null)
				}}
			/>
		</>
	)
}

/** Settings, Notifications, for a workspace. */
export function NotificationsSettings({ ws }: { ws: string }) {
	return (
		<Channels
			base={`/api/v1/workspaces/${ws}/notifications/channels`}
			title="Channels"
			note="Backups that fail, are late, or a storage nearly full: once when it starts, then at most once a day, and once more when it works again."
		/>
	)
}
