// The workspace's Settings, Where alerts go (redesign/v6 settings.js,
// workspace.notify), with who hears about which alert (alert routing, issue
// 426): first where an outage goes right now, in one sentence (in the
// warning colour when it reaches nobody); then each channel with its state
// and the levels it takes (Wake me, Tell me today, Just keep it); the mail
// service, the other addresses and who gets email; and quiet hours. Adding,
// testing, editing and removing a channel open in a side panel. Slack is
// not built yet, so it shows as Coming soon.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Choice, Field } from '@/components/form'
import { Go } from '@/components/link'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Switch } from '@/components/ui/switch'
import type { Line } from '@/routes/settings/engine'
import { type Channel, Channels } from '@/routes/settings/NotificationsSettings'
import {
	browserZone,
	CHANNEL_STATE,
	CHOICES,
	LEVELS,
	type Level,
	myNotifyQuery,
	type NotifySettings,
	notifyQuery,
} from '@/routes/settings/notify'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const KIND: Record<Channel['kind'], string> = { email: 'Email', telegram: 'Telegram' }

/** Where a channel sends, in words. */
function target(c: Channel): string {
	if (c.kind === 'email')
		return c.config.others ? `To people by their choice, and ${c.config.others}` : 'To people by their choice'
	return c.config.chatId ? `To chat ${c.config.chatId}` : c.name
}

/** Quiet hours as the pick offers them. */
const WINDOWS: [string, string, string][] = [
	['23', '23:00', '07:00'],
	['22', '22:00', '08:00'],
]

/** The three level switches of a channel. Email never takes Just keep it. */
function LevelSwitches({
	c,
	admin,
	onSave,
}: {
	c: Channel
	admin: boolean
	onSave: (levels: Level[]) => void
}) {
	const now = c.levels ?? ['wake', 'today']
	const levels = c.kind === 'email' ? LEVELS.filter(([l]) => l !== 'keep') : LEVELS
	return (
		<span className="flex flex-wrap items-center justify-end gap-x-4 gap-y-2">
			{levels.map(([l, word]) => (
				<span key={l} className="inline-flex items-center gap-2 whitespace-nowrap">
					<Switch
						aria-label={`${c.name}: ${word}`}
						checked={now.includes(l)}
						disabled={!admin}
						onCheckedChange={(on: boolean) =>
							onSave(LEVELS.map(([x]) => x).filter((x) => (x === l ? on : now.includes(x))))
						}
					/>
					<span className="text-ink-2">{word}</span>
				</span>
			))}
		</span>
	)
}

/** The mail service form: saved, then a test is sent to you. */
export function MailForm({
	ws,
	s,
	onDone,
}: {
	ws: string
	s: NotifySettings | undefined
	onDone: () => void
}) {
	const qc = useQueryClient()
	const m = s?.mail
	const [f, setF] = useState<Record<string, string>>(() => ({
		host: m?.host ?? '',
		port: String(m?.port ?? 587),
		tls: m?.tls ?? 'starttls',
		username: m?.username ?? '',
		from: m?.from ?? '',
		secret: '',
	}))
	const [error, setError] = useState('')
	const set = (k: string) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	const base = `/api/v1/workspaces/${ws}/notifications`
	const save = useMutation({
		mutationFn: async () => {
			await api(`${base}/mail`, { method: 'PUT', body: f })
			return api<{ ok: boolean; message?: string }>(`${base}/mail/test`, { method: 'POST' })
		},
		onSuccess: (r) => {
			qc.invalidateQueries({ queryKey: ['notifications', ws] })
			qc.invalidateQueries({ queryKey: ['channels'] })
			if (!r.ok) {
				setError(`Saved, but the test message did not arrive, so email is off: ${r.message ?? ''}`)
				return
			}
			toast.success('Test sent to you. Check that it arrived; email is on.')
			onDone()
		},
		onError: (e) => setError(e.message),
	})
	return (
		<form
			className="grid gap-3"
			onSubmit={(e) => {
				e.preventDefault()
				setError('')
				save.mutate()
			}}
		>
			<p className="text-ink-2">
				One mail service for the workspace: ZeptoMail, Resend, Postmark, SES, Mailgun or any SMTP server. A
				test goes to you when you save; email is used once it arrives.
			</p>
			<div className="flex flex-wrap gap-3">
				<div className="min-w-0 flex-1 basis-48">
					<Field
						label="Mail server"
						value={f.host}
						onChange={set('host')}
						placeholder="smtp.zeptomail.com"
						required
					/>
				</div>
				<div className="w-20 max-w-full">
					<Field label="Port" value={f.port} onChange={set('port')} required />
				</div>
			</div>
			<Choice
				label="Encryption"
				value={f.tls}
				onChange={set('tls')}
				options={[
					['starttls', 'STARTTLS (usually port 587)'],
					['tls', 'TLS (usually port 465)'],
					['none', 'None (no login)'],
				]}
			/>
			<Field label="Login" value={f.username} onChange={set('username')} />
			<Field
				label="Password"
				secret
				value={f.secret}
				onChange={set('secret')}
				hint={m?.hasSecret ? 'Leave empty to keep the saved one.' : undefined}
			/>
			<Field
				label="From"
				value={f.from}
				onChange={set('from')}
				placeholder="Stackstead <alerts@example.com>"
				required
			/>
			{error && <FormError>{error}</FormError>}
			<div>
				<Button type="submit" disabled={save.isPending}>
					{save.isPending ? 'Sending…' : 'Save and send a test'}
				</Button>
			</div>
		</form>
	)
}

/** Every time zone the browser knows, the saved one and the browser's first. */
function zones(saved: string): string[] {
	let all: string[] = []
	try {
		all =
			(Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ??
			[]
	} catch {
		all = []
	}
	return [...new Set([saved, browserZone(), 'UTC', ...all])]
}

/** The time zone quiet hours are read in, in a side panel. */
function ZoneForm({ zone, onSave }: { zone: string; onSave: (z: string) => Promise<void> }) {
	const [z, setZ] = useState(zone)
	const [error, setError] = useState('')
	const [busy, setBusy] = useState(false)
	return (
		<form
			className="grid gap-3"
			onSubmit={async (e) => {
				e.preventDefault()
				setError('')
				setBusy(true)
				try {
					await onSave(z)
				} catch (x) {
					setError(x instanceof Error ? x.message : String(x))
				} finally {
					setBusy(false)
				}
			}}
		>
			<p className="text-ink-2">The time zone the window is read in, and the morning message’s times.</p>
			<Choice
				label="Time zone"
				value={z}
				onChange={setZ}
				options={zones(zone).map(
					(x) => [x, x === browserZone() ? `Your time zone (${x})` : x] as [string, string],
				)}
			/>
			{error && <FormError>{error}</FormError>}
			<div>
				<Button type="submit" disabled={busy || z === zone}>
					Save
				</Button>
			</div>
		</form>
	)
}

/** The lines of Where alerts go, and the side panels they open. */
export function useAlertsGo(): { lines: Line[]; dialogs: ReactNode } {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const admin = atLeast(w.role, 'admin')
	const root = `/api/v1/workspaces/${w.id}/notifications`
	const base = `${root}/channels`
	const settings = useQuery(notifyQuery(w.id))
	const mine = useQuery(myNotifyQuery)
	const myChoice = mine.data?.find((x) => x.workspaceId === (w.uuid ?? w.id))?.choice
	const channels = useQuery({
		queryKey: ['channels', base],
		queryFn: () => api<{ channels: Channel[] }>(base).then((r) => r.channels),
		enabled: admin,
	})
	const [panel, setPanel] = useState<'channels' | 'mail' | 'zone' | null>(null)
	const refresh = () => {
		qc.invalidateQueries({ queryKey: ['notifications', w.id] })
		qc.invalidateQueries({ queryKey: ['channels', base] })
	}
	const saveLevels = async (c: Channel, levels: Level[]) => {
		try {
			await api(`${base}/${c.id}/levels`, { method: 'PUT', body: { levels } })
			toast.success(
				`${c.name} now hears: ${LEVELS.filter(([l]) => levels.includes(l))
					.map(([, x]) => x)
					.join(', ')}`,
			)
		} catch (e) {
			toast.error(`${c.name} was not changed`, { description: e instanceof Error ? e.message : String(e) })
		}
		refresh()
	}
	const s = settings.data
	const list = channels.data ?? []
	const email = list.find((c) => c.kind === 'email')
	const chats = list.filter((c) => c.kind !== 'email')
	const lines: Line[] = []

	if (s)
		lines.push({
			k: 'outage',
			label: 'Where an outage goes now',
			type: 'custom',
			tip: 'Outages and data at risk wake people, at any hour, quiet hours or not. Everything else is quieter.',
			render: () => (
				<span className={s.outage.nobody ? 'font-medium text-warn-ink' : 'text-ink-2'}>
					{s.outage.sentence}
				</span>
			),
		})

	for (const c of chats) {
		const [tone, word] = CHANNEL_STATE[c.status]
		const same = chats.filter((x) => x.kind === c.kind).length > 1
		lines.push({
			k: `channel-${c.id}`,
			label: same ? `${KIND[c.kind]}: ${c.name}` : KIND[c.kind],
			type: 'custom',
			tip: c.lastError ? `${target(c)}. Last error: ${c.lastError}` : `${target(c)}.`,
			render: () => (
				<span className="flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
					<span className="min-w-0 truncate text-ink-2">{target(c)}</span>
					<StateWord tone={tone}>
						{c.status === 'paused' && c.lastError ? `${word}: ${c.lastError}` : word}
					</StateWord>
				</span>
			),
		})
		lines.push({
			k: `levels-${c.id}`,
			label: `${c.name} hears`,
			type: 'custom',
			tip: 'Wake me: outages and data at risk, at any hour. Tell me today: what can wait for the morning. Just keep it: what Stackstead handles itself, such as a certificate it renews.',
			render: () => <LevelSwitches c={c} admin={admin} onSave={(l) => void saveLevels(c, l)} />,
		})
	}

	if (admin) {
		const m = s?.mail
		const state = m?.status ? CHANNEL_STATE[m.status] : null
		lines.push({
			k: 'mail',
			label: 'Mail service',
			type: 'custom',
			tip: 'One per workspace, used for every email it sends. Its password is stored sealed and never shown again. Settings, Mail has its records, the key for apps and a test.',
			render: () => (
				<span className="flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
					{m?.configured ? (
						<span className="min-w-0 truncate text-ink-2">
							{m.host}, from {m.from}
						</span>
					) : (
						<span className="text-ink-3">Not set up</span>
					)}
					{state && (
						<StateWord tone={state[0]}>
							{m?.status === 'paused' && m.lastError ? `${state[1]}: ${m.lastError}` : state[1]}
						</StateWord>
					)}
					<Button
						size="sm"
						variant="outline"
						aria-label="Set up: Mail service"
						onClick={() => setPanel('mail')}
					>
						{m?.configured ? 'Change' : 'Set up'}
					</Button>
					<Go href={`/${w.id}/settings/mail`} className="text-ui text-ink-2 hover:text-ink">
						Mail
					</Go>
				</span>
			),
		})
		if (email) {
			lines.push({
				k: 'others',
				label: 'Other addresses',
				type: 'text',
				value: email.config.others ?? '',
				empty: 'None',
				tip: 'Addresses besides the people in the workspace, such as a shared inbox. A change sends a test again.',
				save: async (v) => {
					await api(`${base}/${email.id}`, {
						method: 'PUT',
						body: { kind: 'email', name: email.name, others: String(v) },
					})
					const r = await api<{ ok: boolean; message?: string }>(`${root}/mail/test`, { method: 'POST' })
					refresh()
					if (!r.ok) throw new Error(`The test did not arrive, so email is off: ${r.message ?? ''}`)
				},
			})
			lines.push({
				k: `levels-${email.id}`,
				label: 'Other addresses hear',
				type: 'custom',
				tip: 'Only the other addresses follow these. Each person chooses for themselves, under Your account.',
				render: () => <LevelSwitches c={email} admin={admin} onSave={(l) => void saveLevels(email, l)} />,
			})
		}
	}

	if (s)
		lines.push({
			k: 'who',
			label: 'Who gets email',
			type: 'info',
			tip: 'Each person may move up or down under Your account; their role only sets where they start. Just keep it is never emailed.',
			text: 'By role',
			note: `Owners and admins: ${CHOICES.find(([c]) => c === s.roleDefaults.owner)?.[1]}. Developers and viewers: ${CHOICES.find(([c]) => c === s.roleDefaults.developer)?.[1]}.`,
		})

	// Where someone looks for an off switch: their own choice lives under Your account (#1826).
	lines.push({
		k: 'my-email',
		label: 'Your own alerts by email',
		type: 'custom',
		tip: 'Only you can change this. Choose None to stop alert email to you in this workspace.',
		render: () => (
			<span className="flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
				<span className="text-ink-2">
					{myChoice
						? (CHOICES.find(([c]) => c === myChoice)?.[1] ?? myChoice)
						: mine.isError || mine.isSuccess
							? 'Could not read your choice'
							: 'Reading your choice…'}
				</span>
				<Go
					href={`/${w.id}/settings/account`}
					aria-label="Choose: Alerts by email"
					className="text-ui text-ink-2 hover:text-ink"
				>
					Choose
				</Go>
			</span>
		),
	})

	if (admin)
		lines.push({
			k: 'channels',
			label: chats.length ? 'Add, test or change a channel' : 'Channels',
			type: 'custom',
			tip: 'Telegram, and email through the mail service. A channel is used once a test message arrives.',
			render: () => (
				<span className="flex items-center gap-3">
					{list.length === 0 && <span className="text-ink-3">None yet</span>}
					<Button
						size="sm"
						variant="outline"
						aria-label="Manage: Where alerts go"
						onClick={() => setPanel('channels')}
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

	lines.push({
		k: 'slack',
		label: 'Slack',
		type: 'switch',
		value: false,
		tip: 'Connect a channel to turn it on.',
		soon: 'sending alerts to Slack.',
	})

	const q = s?.quiet
	const windowNow = q?.on
		? (WINDOWS.find(([, f, u]) => f === q.from && u === q.until)?.[0] ?? 'custom')
		: 'off'
	const zone = q && q.zone !== 'UTC' ? q.zone : browserZone()
	const saveQuiet = async (body: { on: boolean; from: string; until: string; zone: string }) => {
		await api(`${root}/quiet`, { method: 'PUT', body })
		refresh()
	}
	lines.push({
		k: 'quiet',
		label: 'Quiet hours',
		type: 'pick',
		value: windowNow,
		def: 'off',
		opts: [
			['off', 'None'],
			...WINDOWS.map(([k, f, u]) => [k, `${f} to ${u}`] as [string, string]),
			...(windowNow === 'custom' && q ? [['custom', `${q.from} to ${q.until}`] as [string, string]] : []),
		],
		apply: 'now',
		tip: q?.on
			? `${q.says} In ${q.zone}.`
			: 'Tell me today waits for the morning, then goes out as one message. Outages and data at risk always come through.',
		after:
			q?.on && admin
				? () => (
						<Button
							size="sm"
							variant="outline"
							aria-label="Change: time zone"
							onClick={() => setPanel('zone')}
						>
							Time zone
						</Button>
					)
				: undefined,
		readonly: admin ? undefined : 'Owners and admins set quiet hours.',
		soon: q ? undefined : 'reading the quiet hours.',
		save: async (v) => {
			if (!q) return
			const win = WINDOWS.find(([k]) => k === v)
			await saveQuiet(
				win
					? { on: true, from: win[1], until: win[2], zone }
					: { on: false, from: q.from, until: q.until, zone: q.zone },
			)
		},
	})
	return {
		lines,
		dialogs: admin && (
			<Sheet
				open={panel !== null}
				onOpenChange={(o) => {
					if (!o) {
						setPanel(null)
						refresh()
					}
				}}
			>
				<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
					<SheetHeader>
						<SheetTitle>
							{panel === 'mail'
								? 'Mail service'
								: panel === 'zone'
									? 'Quiet hours are in'
									: 'Where alerts go'}
						</SheetTitle>
					</SheetHeader>
					<div className="px-4 pb-6">
						{panel === 'channels' && (
							<Channels
								base={base}
								title="Channels"
								note="Each channel hears the levels it takes. Outages and data at risk wake; what can wait goes out in the day."
							/>
						)}
						{panel === 'zone' && q && (
							<ZoneForm
								zone={q.zone}
								onSave={async (z) => {
									await saveQuiet({ on: q.on, from: q.from, until: q.until, zone: z })
									toast.success(`Quiet hours are in ${z}`)
									setPanel(null)
								}}
							/>
						)}
						{panel === 'mail' && (
							<MailForm
								ws={w.id}
								s={s}
								onDone={() => {
									setPanel(null)
									refresh()
								}}
							/>
						)}
					</div>
				</SheetContent>
			</Sheet>
		),
	}
}
