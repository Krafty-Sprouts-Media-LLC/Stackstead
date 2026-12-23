// Settings, Control server, Updates (redesign/v3/control-updates.html,
// design 2026-11-20): the version running, a newer one on offer with its
// changelog and Update, the steps while it updates, how the last one ended,
// updating by itself in a window, and where updates come from. Updating
// backs Stackstead up first and puts this version back by itself if the new
// one does not start.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { api } from '@/api/client'
import { type UpdatesState, updatesQuery } from '@/api/updates'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Markdown } from '@/components/markdown'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { Section } from '@/components/section'
import { StateWord } from '@/components/state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, day } from '@/lib/format'
import { type Line, SettingLine } from '@/routes/settings/engine'

const DAYS: [number, string][] = [
	[1, 'Mon'],
	[2, 'Tue'],
	[3, 'Wed'],
	[4, 'Thu'],
	[5, 'Fri'],
	[6, 'Sat'],
	[0, 'Sun'],
]

const HOURS = Array.from({ length: 24 }, (_, h) => h)

/** The time zones the browser knows, with UTC and the current one. */
function timeZones(current: string): string[] {
	const all = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
	return [...new Set(['UTC', current, ...all])]
}

const STEPS: [string, string][] = [
	['downloading', 'Download and check the signature'],
	['backing up', 'Back up Stackstead'],
	['updating', 'Switch to the new version'],
]

/** The Updates panel. */
/** Saves the automatic settings, keeping the others as the server has them now. */
function useSaveUpdates(s: UpdatesState) {
	const qc = useQueryClient()
	return (patch: { channel?: string; auto?: boolean }) =>
		api('/api/v1/admin/updates/settings', {
			method: 'PUT',
			body: {
				channel: s.channel,
				auto: s.auto,
				hour: s.hour,
				days: [...s.days].sort((a, b) => a - b),
				timeZone: s.timeZone || 'UTC',
				...patch,
			},
		}).then(() => qc.invalidateQueries({ queryKey: updatesQuery.queryKey }))
}

/** The two v6 lines: when versions install, and which versions count. */
function UpdateLines({ s }: { s: UpdatesState }) {
	const save = useSaveUpdates(s)
	const lines: Line[] = [
		{
			k: 'upd-new',
			label: 'New versions',
			type: 'pick',
			value: s.auto ? 'auto' : 'tell',
			def: 'tell',
			opts: [
				['tell', 'Tell me, I update'],
				['auto', 'Install by themselves at night'],
			],
			apply: 'now',
			tip: s.autoWaiting || "Off unless you choose it. Installing by itself needs Stackstead's own backup.",
			save: (v) => save({ auto: v === 'auto' }),
		},
		{
			k: 'upd-which',
			label: 'Which versions',
			type: 'pick',
			value: s.channel === 'rc' ? 'rc' : 'final',
			def: 'final',
			opts: [
				['final', 'Releases only'],
				['rc', 'Releases and pre-releases'],
			],
			apply: 'now',
			tip: 'Pre-releases are test versions. Releases only waits for the ones everyone runs.',
			save: (v) => save({ channel: String(v) }),
		},
	]
	return (
		<div>
			{lines.map((l) => (
				<SettingLine key={l.k} l={l} />
			))}
		</div>
	)
}

export function ControlUpdates() {
	const qc = useQueryClient()
	const [polling, setPolling] = useState(false)
	const state = useQuery({ ...updatesQuery, refetchInterval: polling ? 3000 : false })
	const [asking, setAsking] = useState(false)
	const first = useRef<string | null>(null)
	// After Update, keep asking for a while even before the first step shows,
	// and through the minute the dashboard is gone.
	const appliedAt = useRef(0)
	const s = state.data
	const busy = !!s?.progress?.step && !s.progress.error
	useEffect(() => {
		if (!s) return
		if (first.current === null) first.current = s.running
		else if (s.running !== first.current) window.location.reload()
		setPolling(busy || Date.now() - appliedAt.current < 120_000)
	}, [s, busy])
	const apply = useMutation({
		mutationFn: (confirmNoBackup: boolean) =>
			api('/api/v1/admin/updates/apply', {
				method: 'POST',
				body: { version: s?.offer?.version, confirmNoBackup },
			}),
		onSuccess: () => {
			appliedAt.current = Date.now()
			setPolling(true)
			void qc.invalidateQueries({ queryKey: updatesQuery.queryKey })
		},
	})
	const update = () => (s?.backupSet ? apply.mutate(false) : setAsking(true))

	return (
		<div className="pt-4 pb-5.5">
			<Section
				title="Updates"
				action={
					s ? (
						<span className="min-w-0 text-note break-all text-ink-3">{`Running ${s.running}`}</span>
					) : undefined
				}
			>
				{state.isPending ? (
					<Skeleton className="h-16 w-full" />
				) : !state.data ? (
					<FormError>{state.error?.message}</FormError>
				) : (
					<div className="grid gap-4 text-ui">
						{!state.data.sourceSet && (
							<Alert>
								<AlertTitle>This installation cannot update yet.</AlertTitle>
								<AlertDescription>
									Enter the release bucket and its read-only keys below, under Where updates come from.
								</AlertDescription>
							</Alert>
						)}
						<LastResult s={state.data} />
						<Status s={state.data} busy={busy} onUpdate={update} applying={apply.isPending} />
						<UpdateLines s={state.data} />
						<FormError>{apply.error?.message}</FormError>
						<AutoForm s={state.data} />
						<SourceForm s={state.data} />
					</div>
				)}
			</Section>
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				title="Update without a backup?"
				desc="There is no backup of Stackstead to go back to. Set it up under This installation first, or update without one. The old version still comes back by itself if the new one does not start."
				action="Update anyway"
				onConfirm={() => apply.mutateAsync(true)}
			/>
		</div>
	)
}

/** What is running, on offer, happening, or how the last update ended. */
function Status({
	s,
	busy,
	onUpdate,
	applying,
}: {
	s: UpdatesState
	busy: boolean
	onUpdate: () => void
	applying: boolean
}) {
	const p = s.progress
	if (busy && p) {
		const at = STEPS.findIndex(([k]) => k === p.step)
		return (
			<div className="grid gap-2">
				<b>Updating to {p.version}</b>
				<ol className="grid gap-1.5">
					{STEPS.map(([k, label], i) => (
						<li key={k} className="flex max-w-full min-w-0 items-center gap-2">
							<StateWord tone={i < at ? 'ok' : i === at ? 'run' : 'off'}>
								{i < at ? 'Done' : i === at ? 'Now' : 'Next'}
							</StateWord>
							{label}
						</li>
					))}
				</ol>
				<p className="text-ink-3">
					The dashboard is gone for about a minute. This page comes back by itself.
				</p>
			</div>
		)
	}
	if (!s.sourceSet) return null
	return (
		<div className="grid gap-3">
			{s.checkError && (
				<p>
					<StateWord tone="err" className="whitespace-normal">
						{s.checkError}
					</StateWord>
					{s.checkedAt && (
						<span className="ml-2 text-ink-3">{ago(s.checkedAt)}. Nothing was offered or changed.</span>
					)}
				</p>
			)}
			{p?.error && (
				<p>
					<StateWord tone="warn" className="whitespace-normal">
						The update did not start
					</StateWord>{' '}
					<span className="ml-1 break-words">{p.error}</span>
				</p>
			)}
			{s.offer ? (
				<div className="grid gap-2">
					<b>
						{s.offer.version}, released {releasedOn(s.offer.date)}
					</b>
					{s.needsFirst && (
						<p>
							{s.newest} needs {s.needsFirst} first. This update goes to {s.offer.version}; {s.newest} is
							offered after it.
						</p>
					)}
					{s.undone === s.offer.version && (
						<p>
							<StateWord tone="warn" className="whitespace-normal">
								{s.undone} did not start, so {s.running} came back by itself
							</StateWord>{' '}
							Nothing was lost. It will not be tried again by itself.
						</p>
					)}
					<Changelog text={s.offer.changelog} />
					<p className="text-ink-3">
						Before it starts, Stackstead is backed up. The dashboard is gone for about a minute while it
						switches, and {s.running} comes back by itself if the new version does not start.
					</p>
					<div>
						<Button size="sm" disabled={applying} onClick={onUpdate}>
							{applying && <Spinner data-icon="inline-start" />}
							{s.undone === s.offer.version ? 'Update again' : `Update to ${s.offer.version}`}
						</Button>
					</div>
				</div>
			) : (
				!s.checkError && (
					<p>
						<StateWord tone="ok">Up to date</StateWord>{' '}
						<span className="ml-1">
							{s.running} is the newest on your channel{s.checkedAt ? `. Checked ${ago(s.checkedAt)}.` : '.'}
						</span>
					</p>
				)
			)}
		</div>
	)
}

const ENDED: Record<string, (l: NonNullable<UpdatesState['last']>) => string> = {
	updated: (l) => `Updated to ${l.version} from ${l.from}`,
	undone: (l) => `${l.version} did not start, so ${l.from} came back by itself`,
	failed: (l) => `The update to ${l.version} did not finish; ${l.from} is still running`,
	refused: (l) => `The update to ${l.version} was refused`,
}

/** How the last update ended, until an admin dismisses it. */
function LastResult({ s }: { s: UpdatesState }) {
	const qc = useQueryClient()
	const dismiss = useMutation({
		mutationFn: () => api('/api/v1/admin/updates/dismiss', { method: 'POST' }),
		onSuccess: () => qc.invalidateQueries({ queryKey: updatesQuery.queryKey }),
	})
	const l = s.last
	if (!l) return null
	const tone = l.outcome === 'updated' ? 'ok' : l.outcome === 'undone' ? 'warn' : 'err'
	return (
		<div className="grid gap-1.5 rounded-xl bg-surface p-3 ring-1 ring-line">
			<p>
				<StateWord tone={tone} className="whitespace-normal">
					{(ENDED[l.outcome] ?? ENDED.failed)(l)}
				</StateWord>
				<span className="ml-2 text-ink-3">{ago(l.at)}. It is in Activity.</span>
			</p>
			{l.output && l.outcome !== 'updated' && (
				<pre className="max-h-40 overflow-auto rounded-lg bg-sunken p-2 font-mono text-note break-words whitespace-pre-wrap">
					{l.output}
				</pre>
			)}
			<div>
				<Button size="sm" variant="outline" disabled={dismiss.isPending} onClick={() => dismiss.mutate()}>
					Dismiss
				</Button>
			</div>
		</div>
	)
}

/** A release's changelog, as Markdown: headings, lists and links. */
function Changelog({ text }: { text: string }) {
	if (!text.trim()) return null
	return (
		<div className="max-h-56 overflow-auto rounded-xl bg-surface p-3 ring-1 ring-line">
			<Markdown text={text} />
		</div>
	)
}

/** Updating by itself, in a window, on a channel. */
function AutoForm({ s }: { s: UpdatesState }) {
	const qc = useQueryClient()
	const [hour, setHour] = useState(s.hour)
	const [days, setDays] = useState<number[]>(s.days)
	const [timeZone, setTimeZone] = useState(s.timeZone || 'UTC')
	const zones = timeZones(timeZone)
	const save = useMutation({
		mutationFn: () =>
			api('/api/v1/admin/updates/settings', {
				method: 'PUT',
				body: {
					channel: s.channel,
					auto: s.auto,
					hour,
					days: [...days].sort((a, b) => a - b),
					timeZone,
				},
			}),
		onSuccess: () => qc.invalidateQueries({ queryKey: updatesQuery.queryKey }),
	})
	return (
		<div className="grid gap-2.5 border-t border-line pt-4">
			<b>When it installs</b>
			<div className="flex flex-wrap items-center gap-3">
				<label htmlFor="upd-hour" className="flex max-w-full min-w-0 items-center gap-2">
					Between
					<select
						id="upd-hour"
						value={hour}
						onChange={(e) => setHour(Number(e.target.value))}
						className="h-8 max-w-full min-w-0 rounded-lg border border-line bg-surface px-2"
					>
						{HOURS.map((h) => (
							<option key={`h${h}`} value={h}>
								{String(h).padStart(2, '0')}:00 and {String((h + 1) % 24).padStart(2, '0')}:00
							</option>
						))}
					</select>
				</label>
				<label htmlFor="upd-tz" className="flex max-w-full min-w-0 items-center gap-2">
					Time zone
					<select
						id="upd-tz"
						value={timeZone}
						onChange={(e) => setTimeZone(e.target.value)}
						className="h-8 max-w-full min-w-0 rounded-lg border border-line bg-surface px-2"
					>
						{zones.map((z) => (
							<option key={z} value={z}>
								{z}
							</option>
						))}
					</select>
				</label>
			</div>
			<fieldset className="flex flex-wrap gap-3">
				<legend className="sr-only">Days</legend>
				{DAYS.map(([d, name]) => (
					<label key={d} htmlFor={`upd-day-${d}`} className="flex cursor-pointer items-center gap-1.5">
						<Checkbox
							id={`upd-day-${d}`}
							aria-label={name}
							checked={days.includes(d)}
							onCheckedChange={(v) => setDays((x) => (v ? [...x, d] : x.filter((y) => y !== d)))}
						/>
						{name}
					</label>
				))}
			</fieldset>
			<FormError>{save.error?.message}</FormError>
			<div>
				<Button size="sm" variant="outline" disabled={save.isPending} onClick={() => save.mutate()}>
					{save.isPending && <Spinner data-icon="inline-start" />}
					Save
				</Button>
			</div>
		</div>
	)
}

/** Where updates come from: the release bucket and its read-only key. */
function SourceForm({ s }: { s: UpdatesState }) {
	const qc = useQueryClient()
	const [open, setOpen] = useState(!s.sourceSet)
	const [endpoint, setEndpoint] = useState(s.endpoint)
	const [bucket, setBucket] = useState(s.bucket)
	const [keyId, setKeyId] = useState(s.keyId)
	const [secret, setSecret] = useState('')
	const save = useMutation({
		mutationFn: () =>
			api('/api/v1/admin/updates/source', { method: 'PUT', body: { endpoint, bucket, keyId, secret } }),
		onSuccess: async () => {
			setSecret('')
			setOpen(false)
			await qc.invalidateQueries({ queryKey: updatesQuery.queryKey })
		},
	})
	const vals = { endpoint, bucket, keyId }
	const SOURCE_FIELDS = [
		[
			'upd-endpoint',
			'S3 API',
			'On Cloudflare: R2, your bucket, Settings, S3 API.',
			'Example: https://<account>.r2.cloudflarestorage.com',
			'endpoint',
			setEndpoint,
		],
		[
			'upd-bucket',
			'Bucket name',
			'On Cloudflare: R2, the name of the releases bucket.',
			'',
			'bucket',
			setBucket,
		],
		[
			'upd-keyid',
			'Access Key ID',
			'On Cloudflare: shown with the API token you made.',
			'',
			'keyId',
			setKeyId,
		],
	] as const
	return (
		<div className="grid gap-2.5 border-t border-line pt-4">
			<b>{s.sourceSet ? 'Where updates come from' : 'Where updates come from: not set yet'}</b>
			{s.sourceSet && !open ? (
				<p className="flex flex-wrap items-center gap-2">
					<span className="min-w-0 font-mono text-note break-all">
						{s.endpoint}/{s.bucket}
					</span>
					<Button size="sm" variant="outline" onClick={() => setOpen(true)}>
						Change
					</Button>
				</p>
			) : (
				<form
					className="grid max-w-xl gap-2.5"
					onSubmit={(e) => {
						e.preventDefault()
						save.mutate()
					}}
				>
					<p className="text-ink-3">
						The names below are the ones Cloudflare R2 shows. No update is offered until this is saved. The
						key must only be able to read: see the install guide, step 4. The secret is shown once, never
						again.
					</p>
					{SOURCE_FIELDS.map(([id, label, where, ph, get, set]) => {
						const field = {
							id,
							value: vals[get],
							placeholder: ph,
							onChange: (e: React.ChangeEvent<HTMLInputElement>) => set(e.target.value),
						}
						return (
							<div key={id} className="grid gap-1">
								<label htmlFor={id} className="font-medium">
									{label}
								</label>
								{id === 'upd-keyid' ? (
									<SecretInput {...field} defaultShown />
								) : (
									<Input {...field} {...noAutofill} />
								)}
								<span className="text-note text-ink-3">{where}</span>
							</div>
						)
					})}
					<div className="grid gap-1">
						<label htmlFor="upd-secret" className="font-medium">
							Secret Access Key
						</label>
						<SecretInput
							id="upd-secret"
							value={secret}
							placeholder={s.sourceSet ? 'Leave empty to keep the one saved' : 'Paste the Secret Access Key'}
							onChange={(e) => setSecret(e.target.value)}
						/>
						<span className="text-note text-ink-3">
							On Cloudflare, shown once when you create the API token. Use a token with Object Read only.
						</span>
					</div>
					<FormError>{save.error?.message}</FormError>
					<div>
						<Button type="submit" size="sm" disabled={save.isPending}>
							{save.isPending && <Spinner data-icon="inline-start" />}
							Save where updates come from
						</Button>
					</div>
				</form>
			)}
		</div>
	)
}

/** A release's day: a manifest's plain date ("2026-11-22") is that day wherever you are (#1779). */
function releasedOn(date: string): string {
	return day(/^\d{4}-\d{2}-\d{2}$/.test(date) ? `${date}T12:00:00` : date) || date
}
