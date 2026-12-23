// Check-ins, v10 (redesign/v10 core/views/addresses.js checkinsSection): a job
// that runs inside an app calls its URL when it finishes, or the URL with
// /fail when it fails. Admins make them, see their URL (a URL secret, not a
// password), renew and remove them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ClockIcon, CopyIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import {
	type Checkin,
	type CheckinState,
	checkinsQuery,
	deleteCheckin,
	renewCheckin,
	rhythm,
	saveCheckin,
} from '@/api/uptime'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { copy } from '@/components/copy'
import type { DotTone } from '@/components/dot'
import { Choice, Field } from '@/components/form'
import { InfoHint } from '@/components/hint'
import { PanelNote } from '@/components/page-head'
import { Amount, Panel, StateBadge } from '@/components/panel'
import { buttonVariants } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { ago } from '@/lib/format'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE: Record<CheckinState, { tone: DotTone; label: string }> = {
	ok: { tone: 'ok', label: 'On time' },
	missed: { tone: 'err', label: 'Missed' },
	failed: { tone: 'err', label: 'Failed' },
	waiting: { tone: 'off', label: 'Waiting for its first call' },
}
const OUTLINE = cn(buttonVariants({ size: 'sm', variant: 'outline' }), 'gap-1.75 border-line-strong')
const GHOST = buttonVariants({ size: 'sm', variant: 'ghost' })

/** The URL a job calls, with a copy button and how to call it. */
function CallIt({ url }: { url: string }) {
	return (
		<div className="grid gap-2">
			<div className="flex items-center gap-2">
				<code className="min-w-0 flex-1 truncate rounded-md bg-sunken px-2.5 py-1.5 font-mono text-note">
					{url}
				</code>
				<button
					type="button"
					className={OUTLINE}
					aria-label="Copy the URL"
					onClick={() => {
						void navigator.clipboard?.writeText(url)
						toast.success('Copied.')
					}}
				>
					Copy
				</button>
			</div>
			<p className="text-note text-ink-3">
				At the end of the job: <code className="font-mono text-ink-2">curl -fsS {url}</code>. If it fails,
				call <code className="font-mono text-ink-2">{url}/fail</code> instead.
			</p>
		</div>
	)
}

function AddCheckin({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [name, setName] = useState('')
	const [kind, setKind] = useState<'every' | 'daily' | 'schedule'>('every')
	const [every, setEvery] = useState('')
	const [at, setAt] = useState('02:00')
	const [cronText, setCronText] = useState('0 6 1 * *')
	const [zone, setZone] = useState(Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC')
	const [grace, setGrace] = useState('')
	const [made, setMade] = useState<string | null>(null)
	const [error, setError] = useState('')
	const save = useMutation({
		mutationFn: () =>
			saveCheckin(
				w.id,
				kind === 'every'
					? { name, everyMinutes: Number(every) || 0, ...(grace ? { graceMinutes: Number(grace) } : {}) }
					: kind === 'daily'
						? { name, dailyAt: at, timeZone: zone, ...(grace ? { graceMinutes: Number(grace) } : {}) }
						: { name, schedule: cronText, timeZone: zone, ...(grace ? { graceMinutes: Number(grace) } : {}) },
			),
		onSuccess: (r) => {
			setMade(r.url)
			void qc.invalidateQueries({ queryKey: ['checkins', w.id] })
		},
		onError: (e) => setError(e.message),
	})
	const close = (o: boolean) => {
		if (!o) {
			setMade(null)
			setName('')
			setEvery('')
			setGrace('')
			setError('')
		}
		onOpenChange(o)
	}
	return (
		<Dialog open={open} onOpenChange={close}>
			<DialogContent className="sm:max-w-lg">
				<DialogHeader>
					<DialogTitle>{made ? 'Give the job this URL' : 'Add a check-in'}</DialogTitle>
					<DialogDescription>
						{made
							? 'The job calls it each time it finishes. Admins can see it again on this page.'
							: 'For a job inside an app, such as a worker’s nightly import or WordPress cron: it calls a URL when it finishes, and you hear when it does not.'}
					</DialogDescription>
				</DialogHeader>
				{made ? (
					<>
						<CallIt url={made} />
						<DialogFooter>
							<button type="button" className={buttonVariants()} onClick={() => close(false)}>
								Done
							</button>
						</DialogFooter>
					</>
				) : (
					<form
						className="grid gap-3"
						onSubmit={(e) => {
							e.preventDefault()
							setError('')
							save.mutate()
						}}
					>
						<Field label="Name" value={name} onChange={setName} placeholder="nightly import" required />
						<Choice
							label="It runs"
							value={kind}
							onChange={(v) => setKind(v as 'every' | 'daily' | 'schedule')}
							options={[
								['every', 'Every so many minutes'],
								['daily', 'Once a day, at a time'],
								['schedule', 'On a schedule (monthly, weekdays…)'],
							]}
						/>
						{kind === 'every' ? (
							<Field
								label="Every how many minutes"
								type="number"
								value={every}
								onChange={setEvery}
								required
							/>
						) : kind === 'daily' ? (
							<div className="grid gap-3 sm:grid-cols-2">
								<Field label="At" type="time" value={at} onChange={setAt} required />
								<Field label="Time zone" value={zone} onChange={setZone} placeholder="Europe/London" />
							</div>
						) : (
							<div className="grid gap-3 sm:grid-cols-2">
								<Field
									label="Schedule (cron)"
									value={cronText}
									onChange={setCronText}
									placeholder="0 6 1 * *"
									hint="5 fields: minute, hour, day, month, weekday. 0 6 1 * * is 06:00 on the 1st."
									required
								/>
								<Field label="Time zone" value={zone} onChange={setZone} placeholder="Europe/London" />
							</div>
						)}
						<Field
							label="Grace, in minutes"
							type="number"
							value={grace}
							onChange={setGrace}
							hint="How late a call may be. Empty: a tenth of the rhythm, at least 5 minutes."
						/>
						{error && <FormError>{error}</FormError>}
						<DialogFooter>
							<button
								type="button"
								className={buttonVariants({ variant: 'ghost' })}
								onClick={() => close(false)}
							>
								Cancel
							</button>
							<button type="submit" className={buttonVariants()} disabled={save.isPending}>
								Make it
							</button>
						</DialogFooter>
					</form>
				)}
			</DialogContent>
		</Dialog>
	)
}

/** Jobs that check in, on Uptime. */
export function Checkins() {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const q = useQuery(checkinsQuery(w.id))
	const admin = atLeast(w.role, 'admin')
	const [adding, setAdding] = useState(false)
	const [removing, setRemoving] = useState<Checkin | null>(null)
	const [renewing, setRenewing] = useState<Checkin | null>(null)
	const refresh = () => qc.invalidateQueries({ queryKey: ['checkins', w.id] })
	const list = q.data ?? []
	const late = list.filter((c) => c.state !== 'ok' && c.state !== 'waiting').length
	return (
		<Panel
			title={
				<>
					Jobs that check in
					<InfoHint text="For jobs inside an app: Stackstead runs scheduled services itself and knows when they run." />
					{late > 0 && <Amount tone="err">{late}</Amount>}
				</>
			}
			label="Jobs that check in"
			v7="checkins"
			action={
				admin && (
					<button type="button" className={OUTLINE} onClick={() => setAdding(true)}>
						<PlusIcon className="size-4" aria-hidden="true" />
						Add a check-in
					</button>
				)
			}
		>
			{q.isPending && <PanelNote status>Looking at the check-ins…</PanelNote>}
			{q.isError && <PanelNote>The check-ins could not be read. {q.error.message}</PanelNote>}
			{q.data && list.length === 0 && (
				<PanelNote>
					<p className="font-name text-ink-2">No check-ins yet</p>
					<p className="mx-auto mt-1 max-w-110">
						A job that runs inside an app can call a URL when it finishes, and you hear when it does not.
					</p>
				</PanelNote>
			)}
			<ul className="m-0 list-none p-0">
				{list.map((c) => {
					const st = STATE[c.state]
					// A clock tile; the name with its state; how often, its grace and the last call; what is
					// wrong in its tone; its URL and the bin at the right.
					return (
						<li
							key={c.id}
							data-v7="checkin"
							className="flex flex-wrap items-start gap-3.5 border-t border-line px-5.5 py-3.75 @max-dash-m/page:px-4"
						>
							<span
								className="grid size-8 shrink-0 place-items-center rounded-9 bg-brand-soft text-brand"
								aria-hidden="true"
							>
								<ClockIcon className="size-4" />
							</span>
							<div className="min-w-0 flex-1 basis-52">
								<p className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
									<b className="text-sline font-name wrap-anywhere">{c.name}</b>
									<StateBadge tone={st.tone}>{st.label}</StateBadge>
								</p>
								<p className="mt-1 flex flex-wrap gap-x-3 text-fine text-ink-3">
									<span>
										{rhythm(c)}, {c.graceMinutes} min of grace
									</span>
									<span>Last call {c.lastOkAt ? ago(c.lastOkAt) : 'not yet'}</span>
								</p>
								{c.state === 'missed' && (
									<p className="mt-0.5 text-note text-warn-ink">
										Late: no call in {c.graceUsedMinutes} min of its {c.graceMinutes} min of grace.
									</p>
								)}
								{c.state === 'failed' && (
									<p className="mt-0.5 text-note text-err-ink">
										It called back to say it failed{c.lastFailAt ? `, ${ago(c.lastFailAt)}` : ''}.
									</p>
								)}
							</div>
							{admin && c.url && (
								<span className="flex shrink-0 items-center gap-0.5">
									<button
										type="button"
										className={GHOST}
										onClick={() => {
											copy(c.url ?? '')
											toast.success('Its URL is copied. Give it to the job.')
										}}
									>
										<CopyIcon className="size-3.5" aria-hidden="true" />
										Its URL
									</button>
									<button type="button" className={GHOST} onClick={() => setRenewing(c)}>
										New URL
									</button>
									<button
										type="button"
										className={GHOST}
										aria-label={`Remove ${c.name}`}
										onClick={() => setRemoving(c)}
									>
										<Trash2Icon className="size-4" aria-hidden="true" />
									</button>
								</span>
							)}
						</li>
					)
				})}
			</ul>
			<AddCheckin open={adding} onOpenChange={setAdding} />
			<Confirm
				open={!!renewing}
				onOpenChange={(o) => !o && setRenewing(null)}
				title={`Give ${renewing?.name ?? 'it'} a new URL?`}
				desc="The old URL stops working at once. Give the job the new one."
				action="Make a new URL"
				onConfirm={async () => {
					if (renewing) await renewCheckin(w.id, renewing.id)
					await refresh()
				}}
			/>
			<Confirm
				open={!!removing}
				onOpenChange={(o) => !o && setRemoving(null)}
				title={`Remove ${removing?.name ?? 'it'}?`}
				desc="Its URL stops working, and you no longer hear when the job does not check in."
				action="Remove"
				onConfirm={async () => {
					if (removing) await deleteCheckin(w.id, removing.id)
					await refresh()
				}}
			/>
		</Panel>
	)
}
