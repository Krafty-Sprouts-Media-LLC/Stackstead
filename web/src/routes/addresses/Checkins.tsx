// Check-ins, v6 (redesign/v6 addresses drawing, "Jobs that check in"): a job
// that runs inside an app calls its URL when it finishes, or the URL with
// /fail when it fails. Admins make them, see their URL (a URL secret, not a
// password), renew and remove them.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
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
import { Dot, type DotTone } from '@/components/dot'
import { Choice, Field } from '@/components/form'
import { Section } from '@/components/section'
import { buttonVariants } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE: Record<CheckinState, { tone: DotTone; label: string; text: string }> = {
	ok: { tone: 'ok', label: 'On time', text: 'text-ok-ink' },
	missed: { tone: 'err', label: 'Missed', text: 'text-err-ink' },
	failed: { tone: 'err', label: 'Failed', text: 'text-err-ink' },
	waiting: { tone: 'off', label: 'Waiting for its first call', text: 'text-ink-3' },
}
const OUTLINE = cn(buttonVariants({ size: 'sm', variant: 'outline' }), 'border-line-strong')
const GHOST = buttonVariants({ size: 'sm', variant: 'ghost' })

function when(iso: string | null): string {
	if (!iso) return 'Never'
	return new Date(iso).toLocaleString(undefined, {
		day: 'numeric',
		month: 'short',
		hour: '2-digit',
		minute: '2-digit',
	})
}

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
	return (
		<Section
			title="Jobs that check in"
			hint="For jobs inside an app: Stackstead runs scheduled services itself and knows when they run."
			action={
				admin && (
					<button type="button" className={OUTLINE} onClick={() => setAdding(true)}>
						Add a check-in
					</button>
				)
			}
		>
			{q.isError && <p className="text-ink-2">The check-ins could not be read. {q.error.message}</p>}
			{q.data && list.length === 0 && (
				<div className="rounded-2xl px-6 py-8 text-center ring-1 ring-line">
					<p className="font-semibold">No check-ins yet</p>
					<p className="mx-auto mt-1 max-w-110 text-ink-2">
						A job that runs inside an app can call a URL when it finishes, and you hear when it does not.
					</p>
				</div>
			)}
			<ul className="divide-y divide-line">
				{list.map((c) => {
					const st = STATE[c.state]
					return (
						<li key={c.id} className="flex flex-wrap items-start gap-x-4 gap-y-2 py-3">
							<div className="min-w-0 flex-1">
								<b className="font-semibold">{c.name}</b>
								<span className="mt-0.5 flex flex-wrap gap-x-3 text-note text-ink-3">
									<span>{rhythm(c)}</span>
									<span>Late after {c.graceUsedMinutes} minutes</span>
									<span>Last good call {when(c.lastOkAt)}</span>
								</span>
								{admin && c.url && (
									<div className="mt-2 max-w-130">
										<CallIt url={c.url} />
										<div className="mt-1 flex gap-1">
											<button type="button" className={cn(GHOST, '-ml-2')} onClick={() => setRenewing(c)}>
												New URL
											</button>
											<button type="button" className={GHOST} onClick={() => setRemoving(c)}>
												Remove
											</button>
										</div>
									</div>
								)}
							</div>
							<span className={cn('inline-flex items-center gap-1.5 text-ui font-medium', st.text)}>
								<Dot tone={st.tone} />
								{st.label}
							</span>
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
		</Section>
	)
}
