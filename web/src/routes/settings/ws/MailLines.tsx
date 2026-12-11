// The workspace's Settings, Mail (Phase 10, redesign/compare-phase10-mail-v2.html,
// right-hand side): the provider (Change opens the mail service form), the
// domain it sends from, what Stackstead sends through it, the separate key
// for apps, the sending domain's records (only looked up: Stackstead never
// adds or changes one), the apps that send through it, and a test. No button
// adds a record.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { FormError } from '@/auth/layout'
import { Field } from '@/components/form'
import { StateWord } from '@/components/state'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { ago } from '@/lib/format'
import type { Line } from '@/routes/settings/engine'
import { CHANNEL_STATE, type MailRecords, type NotifySettings, notifyQuery } from '@/routes/settings/notify'
import { MailForm } from '@/routes/settings/ws/AlertsGo'
import { atLeast, useCurrentWorkspace } from '@/workspace'

/** The domain of a From address: "Shop <noreply@example.com>" is example.com. */
export function fromDomain(from: string | undefined): string {
	const m = /@([^\s>]+)>?\s*$/.exec(from ?? '')
	return m ? m[1].toLowerCase() : ''
}

/** The record results and when they were last looked up. */
export function recordsWords(r: MailRecords | undefined, now = Date.now()): string {
	if (!r) return 'Not checked yet'
	const one = (name: string, state: string, missing: string, notChecked: string) =>
		state === 'ok' ? `${name} found` : state === 'missing' ? `${name} ${missing}` : `${name} ${notChecked}`
	const parts = [
		one('SPF', r.spf, 'not found', 'not checked'),
		one('DKIM', r.dkim, 'not found', r.selector ? 'not checked' : 'not checked: name its selector'),
		one('DMARC', r.dmarc, 'not found (optional; set by whoever runs this domain’s email)', 'not checked'),
	]
	parts.push(r.checkedAt ? `Checked ${ago(r.checkedAt, now)}` : 'Not checked yet')
	return parts.join(' · ')
}

function recordsSummary(r: MailRecords | undefined): string {
	if (!r) return 'Not checked yet'
	const mark = (state: string) => (state === 'ok' ? '✓' : state === 'missing' ? '–' : '?')
	return `SPF ${mark(r.spf)} · DKIM ${mark(r.dkim)} · DMARC ${mark(r.dmarc)}`
}

/** The separate key apps send with: a login and password of the provider, and the address apps send from. */
function AppsKeyForm({ ws, s, onDone }: { ws: string; s: NotifySettings | undefined; onDone: () => void }) {
	const qc = useQueryClient()
	const apps = s?.mail?.apps
	const [f, setF] = useState({ username: apps?.username ?? '', secret: '', from: apps?.from ?? '' })
	const [error, setError] = useState('')
	const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	const base = `/api/v1/workspaces/${ws}/notifications/mail/apps`
	const save = useMutation({
		mutationFn: (body: object) => api(base, { method: 'PUT', body }),
		onSuccess: () => {
			qc.invalidateQueries({ queryKey: ['notifications', ws] })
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
				save.mutate(f, {
					onSuccess: () => toast.success('Saved the key for apps. Apps use it from their next deploy.'),
				})
			}}
		>
			<p className="text-ink-2">
				Make a second key at {s?.mail?.provider ?? 'your provider'} for apps, so an app’s settings can never
				send Stackstead’s own mail. Apps get it with the mail server above, never Stackstead’s own password.
			</p>
			<Field label="Login" value={f.username} onChange={set('username')} required />
			<Field
				label="Password"
				secret
				value={f.secret}
				onChange={set('secret')}
				hint={apps?.configured ? 'Leave empty to keep the saved one.' : undefined}
			/>
			<Field
				label="Apps send from"
				value={f.from}
				onChange={set('from')}
				placeholder={s?.mail?.from ?? 'noreply@example.com'}
				hint="Leave empty to use the mail service’s address."
			/>
			{error && <FormError>{error}</FormError>}
			<div className="flex gap-2">
				<Button type="submit" disabled={save.isPending}>
					{save.isPending ? 'Saving…' : 'Save'}
				</Button>
				{apps?.configured && (
					<Button
						type="button"
						variant="outline"
						disabled={save.isPending}
						onClick={() =>
							save.mutate({ remove: true }, { onSuccess: () => toast.success('Removed the key for apps.') })
						}
					>
						Remove the key
					</Button>
				)}
			</div>
		</form>
	)
}

/** Where the records are looked up: the provider's return-path domain and its DKIM selector. */
function RecordsForm({ ws, s, onDone }: { ws: string; s: NotifySettings | undefined; onDone: () => void }) {
	const qc = useQueryClient()
	const r = s?.mail?.records
	const [f, setF] = useState({ returnPath: r?.returnPath ?? '', selector: r?.selector ?? '' })
	const [error, setError] = useState('')
	const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }))
	const save = useMutation({
		mutationFn: () => api(`/api/v1/workspaces/${ws}/notifications/mail/records`, { method: 'PUT', body: f }),
		onSuccess: () => {
			qc.invalidateQueries({ queryKey: ['notifications', ws] })
			toast.success('Looked up the records again.')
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
			<p className="break-words text-ink-2">{recordsWords(r)}</p>
			<p className="break-words text-ink-2">
				Stackstead only looks these records up; it never adds or changes one. They belong to{' '}
				{fromDomain(s?.mail?.from) || 'the domain'} and its provider. Your provider’s setup page names both.
			</p>
			<Field
				label="Return-path domain"
				value={f.returnPath}
				onChange={set('returnPath')}
				placeholder="bounce.example.com"
				hint="SPF is often checked here rather than on the From domain. Leave empty to look on the From domain."
			/>
			<Field
				label="DKIM selector"
				value={f.selector}
				onChange={set('selector')}
				placeholder="zmail"
				hint="Without it, DKIM is not checked."
			/>
			{error && <FormError>{error}</FormError>}
			<div>
				<Button type="submit" disabled={save.isPending}>
					{save.isPending ? 'Looking up…' : 'Save and look up'}
				</Button>
			</div>
		</form>
	)
}

/** The Mail section's lines, and its side panels. */
export function useMailLines(): { lines: Line[]; dialogs: ReactNode } {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const admin = atLeast(w.role, 'admin')
	const settings = useQuery({ ...notifyQuery(w.id), enabled: admin })
	const [panel, setPanel] = useState<'service' | 'apps' | 'records' | null>(null)
	const test = useMutation({
		mutationFn: () =>
			api<{ ok: boolean; message?: string; ports?: string }>(
				`/api/v1/workspaces/${w.id}/notifications/mail/test`,
				{
					method: 'POST',
				},
			),
		onSuccess: (r) => {
			qc.invalidateQueries({ queryKey: ['notifications', w.id] })
			if (r.ok)
				toast.success('Test sent to you. Check that it arrived.', { description: r.ports || undefined })
			else
				toast.error('The test did not arrive, so email is off', {
					description: [r.message, r.ports].filter(Boolean).join(' '),
				})
		},
		onError: (e) => toast.error('The test was not sent', { description: e.message }),
	})
	const s = settings.data
	const m = s?.mail
	const lines: Line[] = []
	if (!admin) {
		lines.push({
			k: 'mail-who',
			label: 'Mail',
			type: 'info',
			note: 'Owners and admins set up the workspace’s mail.',
		})
		return { lines, dialogs: null }
	}
	const state = m?.status ? CHANNEL_STATE[m.status] : null
	lines.push({
		k: 'mail-provider',
		label: 'Provider',
		type: 'custom',
		wrapValue: true,
		tip: 'One mail service for the workspace, used for every email it sends. Its password is stored sealed and never shown again.',
		render: () => (
			<span className="flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
				{m?.configured ? (
					<span className="min-w-0 break-words text-ink-2">{m.provider ?? m.host}</span>
				) : (
					<span className="text-ink-3">Not set up</span>
				)}
				{state && <StateWord tone={state[0]}>{state[1]}</StateWord>}
				<Button size="sm" variant="outline" aria-label="Change: Provider" onClick={() => setPanel('service')}>
					{m?.configured ? 'Change' : 'Set up'}
				</Button>
			</span>
		),
	})
	if (m?.configured) {
		lines.push({
			k: 'mail-from',
			label: 'Sends from',
			type: 'info',
			tip: m.from,
			text: fromDomain(m.from) || m.from,
		})
	}
	lines.push({
		k: 'mail-sends',
		label: 'What Stackstead sends',
		type: 'info',
		tip: 'Without a mail service, invitations and resets are links you pass on. Password resets go only through the installation’s own mail service.',
		text: m?.configured
			? 'Alerts, invitations, password resets'
			: 'Invitations and resets are links you pass on',
	})
	if (!m?.configured) return { lines, dialogs: dialogsFor() }
	lines.push({
		k: 'mail-apps-key',
		label: 'For apps',
		type: 'custom',
		wrapValue: true,
		tip: 'A separate key, so an app’s settings can never send Stackstead’s own mail.',
		render: () => (
			<span className="flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
				{m.apps?.configured ? (
					<span className="text-ink-2">Key set</span>
				) : (
					<span className="text-ink-3">No key yet</span>
				)}
				<Button size="sm" variant="outline" aria-label="Change: For apps" onClick={() => setPanel('apps')}>
					{m.apps?.configured ? 'Change' : 'Add a key'}
				</Button>
			</span>
		),
	})
	lines.push({
		k: 'mail-records',
		label: 'Its records, checked',
		type: 'custom',
		wrapValue: true,
		tip: 'They belong to the domain and its provider; Stackstead only looks them up, so you can see why mail lands in spam.',
		render: () => (
			<span className="flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
				<span role="img" aria-label={recordsWords(m.records)} className="text-ink-2">
					{recordsSummary(m.records)}
				</span>
				<Button
					size="sm"
					variant="outline"
					aria-label="Where to look: records"
					onClick={() => setPanel('records')}
				>
					Where to look
				</Button>
			</span>
		),
	})
	const using = m.appsUsing ?? []
	lines.push({
		k: 'mail-apps',
		label: 'Apps that send through it',
		type: 'custom',
		wrapValue: true,
		tip: 'Apps with Send email through the workspace’s mail on, in their Variables. A change here reaches each at its next deploy.',
		render: () =>
			using.length === 0 ? (
				<span className="text-ink-3">None yet</span>
			) : (
				<span className="flex min-w-0 flex-wrap justify-end gap-x-2 text-ink-2">
					{using.map((a, i) => (
						<span key={a.id} className="min-w-0 break-words">
							{a.name}
							{a.redeployed ? '' : ' (Not yet redeployed)'}
							{i < using.length - 1 ? ',' : ''}
						</span>
					))}
				</span>
			),
	})
	lines.push({
		k: 'mail-limits',
		label: 'Its limits',
		type: 'info',
		text: 'Shared',
		note: `All of it shares ${m.provider ?? m.host}’s limits for this account.`,
	})
	lines.push({
		k: 'mail-test',
		label: 'Send a test',
		type: 'action',
		cta: test.isPending ? 'Sending…' : 'Send to you',
		tip: 'Tries ports 587 and 465 first, and says which answered.',
		run: () => test.mutate(),
	})
	return { lines, dialogs: dialogsFor() }

	function dialogsFor() {
		const done = () => {
			setPanel(null)
			qc.invalidateQueries({ queryKey: ['notifications', w.id] })
		}
		return (
			<Sheet open={panel !== null} onOpenChange={(o) => !o && done()}>
				<SheetContent side="right" className="w-full overflow-y-auto sm:max-w-2xl">
					<SheetHeader>
						<SheetTitle>
							{panel === 'apps' ? 'Mail for apps' : panel === 'records' ? 'Its records' : 'Mail service'}
						</SheetTitle>
					</SheetHeader>
					<div className="px-4 pb-6">
						{panel === 'service' && <MailForm ws={w.id} s={s} onDone={done} />}
						{panel === 'apps' && <AppsKeyForm ws={w.id} s={s} onDone={done} />}
						{panel === 'records' && <RecordsForm ws={w.id} s={s} onDone={done} />}
					</div>
				</SheetContent>
			</Sheet>
		)
	}
}
