// Updates (redesign/v10-refresh update.js, update.css): what is running and on offer in one banner, with
// Update and the release notes; the update's steps, or how the last one ended; the servers and their
// helpers; and the settings: updating by itself in a window, on a channel, and where updates come from.
// Updating backs Stackstead up first and puts this version back by itself if the new one does not start.
// The drawing's percentage and seconds are not known to the control server, so its step is shown.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { alertsQuery } from '@/api/alerts'
import { api } from '@/api/client'
import { type UpdatesState, updatesQuery } from '@/api/updates'
import { AskButton } from '@/assistant/Dock'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import type { DotTone } from '@/components/dot'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Markdown } from '@/components/markdown'
import { Panel, StateBadge } from '@/components/panel'
import { noAutofill, SecretInput } from '@/components/secret-input'
import { StateWord } from '@/components/state'
import { Button, buttonVariants } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ago, day } from '@/lib/format'
import { cn } from '@/lib/utils'
import { diskForecast, serverState } from '@/routes/servers/head'
import { version } from '@/routes/servers/parts'
import { serversQuery } from '@/routes/servers/queries'
import { type Line, SettingLine } from '@/routes/settings/engine'
import { UpdateArt } from '@/routes/settings/update-art'
import { UPDATE_STEPS, updateSteps } from '@/routes/settings/ws/update-steps'
import { useCurrentWorkspace } from '@/workspace'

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

/** The page. */
export function ControlUpdates() {
	const qc = useQueryClient()
	const [polling, setPolling] = useState(false)
	const state = useQuery({ ...updatesQuery, refetchInterval: polling ? 3000 : false })
	const [asking, setAsking] = useState(false)
	const [sheet, setSheet] = useState<'notes' | 'settings' | null>(null)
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

	if (state.isPending) return <Skeleton className="h-64 w-full rounded-card" />
	if (!s) return <FormError>{state.error?.message}</FormError>
	return (
		<section aria-label="Updates" className="grid min-w-0 grid-cols-1 gap-5">
			<Banner
				s={s}
				busy={busy}
				applying={apply.isPending}
				onUpdate={update}
				onNotes={() => setSheet('notes')}
				onSettings={() => setSheet('settings')}
			/>
			<FormError>{apply.error?.message}</FormError>
			<div className="grid min-w-0 grid-cols-updates gap-5 @max-host-m/page:grid-cols-1">
				<Steps s={s} busy={busy} onNotes={s.offer ? () => setSheet('notes') : undefined} />
				<div className="grid min-w-0 content-start gap-4.5 @max-host-m/page:grid-cols-2 @max-host-s/page:grid-cols-1">
					<Helpers />
					<Summary s={s} onEdit={() => setSheet('settings')} />
				</div>
			</div>
			<Sheet open={sheet !== null} onOpenChange={(o) => !o && setSheet(null)}>
				<SheetContent side="right" className="w-full gap-0 overflow-y-auto p-5.5 sm:max-w-2xl">
					<SheetHeader className="p-0 pb-4">
						<SheetTitle>
							{sheet === 'notes' ? `Release notes, ${s.offer?.version ?? ''}` : 'Update settings'}
						</SheetTitle>
					</SheetHeader>
					{sheet === 'notes' ? (
						<Markdown text={s.offer?.changelog.trim() || 'This release came without notes.'} />
					) : (
						<div className="grid gap-4 text-ui">
							<UpdateLines s={s} />
							<AutoForm s={s} />
							<SourceForm s={s} />
						</div>
					)}
				</SheetContent>
			</Sheet>
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				title="Update without a backup?"
				desc="There is no backup of Stackstead to go back to. Set it up under Its own backup first, or update without one. The old version still comes back by itself if the new one does not start."
				action="Update anyway"
				onConfirm={() => apply.mutateAsync(true)}
			/>
		</section>
	)
}

/** What to say at the top, from the update's real state. */
function bannerOf(
	s: UpdatesState,
	busy: boolean,
): { tone: DotTone; state: string; title: string; text: ReactNode } {
	if (busy)
		return {
			tone: 'run',
			state: 'In progress',
			title: 'Updating Stackstead',
			text: 'Your apps keep running. The dashboard is gone for about a minute, then this page comes back by itself.',
		}
	if (!s.sourceSet)
		return {
			tone: 'warn',
			state: 'Not set up',
			title: 'This installation cannot update yet',
			text: 'Enter the release bucket and its read-only keys. No update is offered until they are saved.',
		}
	if (s.progress?.error)
		return { tone: 'warn', state: 'Stopped', title: 'The update did not start', text: s.progress.error }
	if (s.offer) {
		const o = s.offer
		const undone = s.undone === o.version
		return {
			tone: undone || !s.backupSet ? 'warn' : 'run',
			state: undone ? 'Recovered' : s.backupSet ? 'Update available' : 'No backup',
			title: undone
				? 'Previous version restored'
				: s.backupSet
					? 'A new version is ready'
					: 'Review before updating',
			text: (
				<>
					{undone
						? `${o.version} did not start, so ${s.running} came back by itself. Nothing was lost. It will not be tried again by itself.`
						: s.backupSet
							? `Released ${releasedOn(o.date)}. Stackstead is backed up first, and ${s.running} comes back by itself if the new version does not start.`
							: `Released ${releasedOn(o.date)}. Stackstead has no backup to go back to: set one up first.`}
					{s.needsFirst && (
						<span className="mt-1.5 block">
							{s.newest} needs {s.needsFirst} first. This update goes to {o.version}; {s.newest} is offered
							after it.
						</span>
					)}
					{s.checkError && <span className="mt-1.5 block text-err-ink">{s.checkError}</span>}
				</>
			),
		}
	}
	if (s.checkError)
		return {
			tone: 'err',
			state: 'Stopped',
			title: 'Release check failed',
			text: `${s.checkError}${s.checkedAt ? ` ${ago(s.checkedAt).replace(/^./, (c) => c.toUpperCase())}.` : ''} Nothing was offered or changed.`,
		}
	return {
		tone: 'ok',
		state: 'Up to date',
		title: 'Stackstead is up to date',
		text: `${s.running} is the newest on your channel. New versions are looked for by themselves${s.checkedAt ? `; last checked ${ago(s.checkedAt)}` : ''}.`,
	}
}

/** The banner: the state, the versions, what it means, and Update or how far it is. */
function Banner({
	s,
	busy,
	applying,
	onUpdate,
	onNotes,
	onSettings,
}: {
	s: UpdatesState
	busy: boolean
	applying: boolean
	onUpdate: () => void
	onNotes: () => void
	onSettings: () => void
}) {
	const w = useCurrentWorkspace()
	const b = bannerOf(s, busy)
	const to = busy ? s.progress?.version : s.sourceSet ? s.offer?.version : undefined
	const steps = updateSteps(s.progress?.step ?? '')
	const at = Math.max(0, steps.indexOf('run'))
	return (
		<section
			data-v7="up-hero"
			className="up-ground relative isolate flex min-w-0 items-center justify-between gap-2.75 overflow-hidden rounded-card border border-line p-up shadow-panel max-page:rounded-13 @max-host-s/page:p-5 @max-up-xs/page:p-4.25"
		>
			<div
				data-v7="up-text"
				className="relative z-2 w-27/50 max-w-152.5 @max-host-m/page:w-31/50 @max-host-s/page:w-full"
			>
				<div className="flex items-center gap-3.5">
					<StateBadge tone={b.tone}>{b.state}</StateBadge>
				</div>
				<h2
					data-v7="up-title"
					className="mt-3.75 mb-3 text-up font-door tracking-up @max-host-s/page:max-w-13/20 @max-host-s/page:text-up-s @max-up-xs/page:my-3 @max-up-xs/page:max-w-16/25 @max-up-xs/page:text-lead"
				>
					{b.title}
				</h2>
				<p data-v7="up-versions" className="flex flex-wrap items-center gap-2 text-ink-2">
					<span className="sr-only">Running </span>
					<code className={cn(VERSION, 'bg-fill')}>{s.running}</code>
					{to && (
						<>
							<Glyph name="arrow" size="sm" label="to" />
							<code className={cn(VERSION, 'bg-brand-soft text-brand')}>{to}</code>
						</>
					)}
				</p>
				<div
					data-v7="up-say"
					role={b.tone === 'err' ? 'alert' : undefined}
					className="mt-3.5 max-w-123.75 leading-start wrap-anywhere text-ink-2 @max-host-s/page:text-more"
				>
					{b.text}
				</div>
				{busy ? (
					<div className="mt-5.75">
						<div className="mb-2.25 flex items-center justify-between gap-2.75 text-more">
							<strong className="font-badge-s">{UPDATE_STEPS[at].name}</strong>
							<b className="text-sec text-brand tabular-nums">
								Step {at + 1} of {UPDATE_STEPS.length}
							</b>
						</div>
						<div
							role="progressbar"
							aria-label="Installation progress"
							aria-valuemin={0}
							aria-valuemax={UPDATE_STEPS.length}
							aria-valuenow={at}
							aria-valuetext={`Step ${at + 1} of ${UPDATE_STEPS.length}: ${UPDATE_STEPS[at].name}`}
							className="h-2 overflow-hidden rounded-20 bg-fill-2"
						>
							<i
								className="block h-full rounded-20 bg-brand transition-all duration-700"
								style={{ width: `${((at + 0.5) / UPDATE_STEPS.length) * 100}%` }}
							/>
						</div>
					</div>
				) : (
					<div className="mt-5.75 flex flex-wrap items-center gap-2 empty:hidden">
						{!s.sourceSet && <Button onClick={onSettings}>Set where updates come from</Button>}
						{s.sourceSet && s.offer && (
							<>
								<Button disabled={applying} onClick={onUpdate}>
									{applying ? <Spinner data-icon="inline-start" /> : <Glyph name="refresh" />}
									{s.undone === s.offer.version ? 'Update again' : `Update to ${s.offer.version}`}
								</Button>
								{!s.backupSet && (
									<Go
										href={`/${w.id}/control/settings?sec=backup`}
										className={buttonVariants({ variant: 'outline' })}
									>
										<Glyph name="shield" />
										Set up a backup
									</Go>
								)}
								<Button variant="outline" onClick={onNotes}>
									<Glyph name="logs" />
									Release notes
								</Button>
								<AskButton
									label="What changes?"
									question="Should I update Stackstead now?"
									subject={{
										label: 'Stackstead update',
										context: { kind: 'explain' },
										chips: ['What changes in this version?', 'Is anything stopping me from updating?'],
									}}
								/>
							</>
						)}
					</div>
				)}
			</div>
			<UpdateArt moving={busy} />
		</section>
	)
}

const VERSION = 'rounded-6 px-2 py-1 font-mono text-more font-medium wrap-anywhere'

const ENDED: Record<string, (l: NonNullable<UpdatesState['last']>) => string> = {
	updated: (l) => `Updated to ${l.version} from ${l.from}`,
	undone: (l) => `${l.version} did not start, so ${l.from} came back by itself`,
	failed: (l) => `The update to ${l.version} did not finish; ${l.from} is still running`,
	refused: (l) => `The update to ${l.version} was refused`,
}

/** The steps while it updates; else how the last update ended (until dismissed) over what an update does. */
function Steps({ s, busy, onNotes }: { s: UpdatesState; busy: boolean; onNotes?: () => void }) {
	const w = useCurrentWorkspace()
	const states = updateSteps(busy ? (s.progress?.step ?? '') : '')
	return (
		<Panel
			title={busy ? 'Update progress' : 'What an update does'}
			v7="up-steps"
			className="flex flex-col"
			action={!busy && <span className="text-note text-ink-2">About a minute</span>}
		>
			{!busy && <LastResult s={s} />}
			<ol
				aria-label="The update's steps"
				data-v7="up-timeline"
				className="m-0 grid flex-1 list-none border-t border-line px-5.75 py-2 @max-host-s/page:px-4"
			>
				{UPDATE_STEPS.map((x, i) => {
					// Without a backup of its own there is nothing to save first.
					const skipped = x.at === 'backing up' && !s.backupSet
					const st = states[i]
					return (
						<li
							key={x.name}
							data-state={st}
							data-v7="up-step"
							className={cn(
								'relative grid grid-cols-upstep items-center gap-3.75 py-3.25 @max-host-m/page:py-2.75 @max-host-s/page:gap-2.5 @max-up-xs/page:grid-cols-upstep-s text-ink-2 not-last:after:absolute not-last:after:top-1/2 not-last:after:left-3.5 not-last:after:mt-4.25 not-last:after:h-3/5 not-last:after:w-px not-last:after:bg-line-strong',
								st === 'run' && 'text-brand',
							)}
						>
							<span
								className={cn(
									'grid size-7.25 place-items-center rounded-half border',
									st === 'ok' && 'border-transparent bg-ok-soft text-ok-ink',
									st === 'run' && 'border-transparent bg-brand text-brand-ink ring-4 ring-brand-soft',
									st === 'wait' && 'border-line bg-bg',
								)}
							>
								<Glyph
									name={st === 'ok' ? 'check' : st === 'run' ? 'spin' : skipped ? 'minus' : 'clock'}
									size="sm"
									className={cn(st === 'run' && 'animate-spin')}
								/>
							</span>
							<span className="min-w-0">
								<strong className={cn('font-badge-s', st === 'ok' && 'text-ink')}>{x.name}</strong>
								<small className="mt-0.75 block text-note text-ink-2">
									{skipped ? 'Skipped: no backup of its own is set up.' : x.what}
								</small>
							</span>
							{busy && (
								<span className="text-fine @max-up-xs/page:hidden">
									{st === 'ok' ? 'Done' : st === 'run' ? 'Now' : 'Waiting'}
								</span>
							)}
						</li>
					)
				})}
			</ol>
			<footer className="flex flex-wrap items-center gap-0.75 border-t border-line px-3.5 py-2.75">
				{busy && onNotes && (
					<Button size="sm" variant="ghost" onClick={onNotes}>
						<Glyph name="logs" size="sm" />
						Release notes
					</Button>
				)}
				<Go href={`/${w.id}/control/activity`} className={buttonVariants({ size: 'sm', variant: 'ghost' })}>
					<Glyph name="clock" size="sm" />
					Past updates, in Activity
				</Go>
			</footer>
		</Panel>
	)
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
		<div className="grid gap-2 border-t border-line px-5.5 py-4 @max-host-s/page:px-4">
			<div className="flex flex-wrap items-center justify-between gap-2.5">
				<p className="min-w-0">
					<StateWord tone={tone} className="whitespace-normal">
						{(ENDED[l.outcome] ?? ENDED.failed)(l)}
					</StateWord>
					<span className="ml-2 text-note text-ink-3">{ago(l.at)}</span>
				</p>
				<Button size="sm" variant="outline" disabled={dismiss.isPending} onClick={() => dismiss.mutate()}>
					Dismiss
				</Button>
			</div>
			{l.output && l.outcome !== 'updated' && (
				<pre className="max-h-40 overflow-auto rounded-lg bg-sunken p-2 font-mono text-note break-words whitespace-pre-wrap">
					{l.output}
				</pre>
			)}
		</div>
	)
}

/** This workspace's servers and their helpers, which update themselves after Stackstead does. */
function Helpers() {
	const w = useCurrentWorkspace()
	const servers = useQuery(serversQuery(w.id))
	const alerts = useQuery(alertsQuery(w.id))
	return (
		<Panel title="App servers" count={servers.data?.length} v7="up-servers" className="overflow-hidden">
			{servers.isError && <p className="px-5.5 pb-5 text-ink-2">The servers could not be read.</p>}
			{servers.data?.length === 0 && (
				<p className="border-t border-line px-5.5 py-5 text-ink-3">
					No server has joined this workspace yet.
				</p>
			)}
			{servers.data?.map((x) => {
				const st = serverState(x, 'row', diskForecast(alerts.data, x.id))
				return (
					<Go
						key={x.id}
						href={`/${w.id}/servers/${x.name}`}
						data-v7="up-host"
						className="flex items-center gap-3 border-t border-line px-5.25 py-3.25 hover:bg-bg @max-host-s/page:px-4 @max-up-xs/page:gap-1.75 @max-up-xs/page:p-3"
					>
						<span
							aria-hidden
							className="grid size-8 shrink-0 place-items-center rounded-9 bg-brand-soft text-brand"
						>
							<Glyph name="server" size="sm" />
						</span>
						<span className="min-w-0 wrap-anywhere">
							<strong className="block font-badge-s">{x.name}</strong>
							<small className="block text-note text-ink-2">
								{x.agentVersion ? `Helper ${version(x.agentVersion)}` : 'No helper yet'}
							</small>
						</span>
						<StateBadge tone={st.tone} wrap className="ml-auto shrink-0">
							{st.word}
						</StateBadge>
					</Go>
				)
			})}
		</Panel>
	)
}

/** The settings in short, with Edit. */
function Summary({ s, onEdit }: { s: UpdatesState; onEdit: () => void }) {
	const days = DAYS.filter(([d]) => s.days.includes(d)).map(([, n]) => n)
	const rows: [string, string][] = [
		['Installation', s.auto ? 'By itself' : 'When you choose'],
		...(s.auto
			? [
					[
						'At',
						`${String(s.hour).padStart(2, '0')}:00, ${days.length === 7 ? 'every day' : days.join(', ') || 'no day chosen'} · ${s.timeZone || 'UTC'}`,
					] as [string, string],
				]
			: []),
		['Channel', s.channel === 'rc' ? 'Includes pre-releases' : 'Releases only'],
		['Backup', s.backupSet ? 'Before updating' : 'Not set up'],
		['Source', s.sourceSet ? s.bucket : 'Not set yet'],
	]
	return (
		<Panel
			title="Update settings"
			v7="up-summary"
			action={
				<Button size="sm" variant="ghost" onClick={onEdit}>
					<Glyph name="sliders" size="sm" />
					Edit
				</Button>
			}
		>
			<dl className="m-0 border-t border-line px-5.5 pt-2.75 pb-3.25 text-more">
				{rows.map(([k, v]) => (
					<div key={k} className="flex items-start justify-between gap-2.75 py-1.5">
						<dt className="text-note text-ink-2">{k}</dt>
						<dd className="m-0 min-w-0 text-right font-badge-s wrap-anywhere">{v}</dd>
					</div>
				))}
			</dl>
			{s.autoWaiting && <p className="px-5.5 pb-4 text-note text-warn-ink">{s.autoWaiting}</p>}
		</Panel>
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
