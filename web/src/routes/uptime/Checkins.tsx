// Check-ins (design section 6): a job that runs inside an app calls its URL
// when it finishes, or the URL with /fail when it fails. Admins make them,
// see their URL (a URL secret, not a password), renew and remove them.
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
import { EmptyState, Panel, StatusPill, type Tone } from '@/components/kit'
import { Button } from '@/components/ui/button'
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from '@/components/ui/dialog'
import { Choice, Field } from '@/routes/backups/form'
import { atLeast, useCurrentWorkspace } from '@/workspace'

const STATE: Record<CheckinState, { tone: Tone; label: string }> = {
	ok: { tone: 'ok', label: 'On time' },
	missed: { tone: 'err', label: 'Missed' },
	failed: { tone: 'err', label: 'Failed' },
	waiting: { tone: 'idle', label: 'Waiting for its first call' },
}

function when(iso: string | null): string {
	if (!iso) return 'Never'
	const d = new Date(iso)
	return d.toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
}

/** The URL a job calls, with a copy button and how to call it. */
function CallIt({ url }: { url: string }) {
	return (
		<div className="grid gap-2">
			<div className="flex items-center gap-2">
				<code className="min-w-0 flex-1 truncate rounded-md bg-sunken px-2.5 py-1.5 font-mono text-[12.5px]">
					{url}
				</code>
				<Button
					size="sm"
					variant="outline"
					aria-label="Copy the URL"
					onClick={() => {
						void navigator.clipboard?.writeText(url)
						toast.success('Copied.')
					}}
				>
					Copy
				</Button>
			</div>
			<p className="text-[12.5px] text-ink-3">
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
	const [kind, setKind] = useState<'every' | 'daily'>('every')
	const [every, setEvery] = useState('')
	const [at, setAt] = useState('02:00')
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
					: { name, dailyAt: at, timeZone: zone, ...(grace ? { graceMinutes: Number(grace) } : {}) },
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
							<Button onClick={() => close(false)}>Done</Button>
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
							onChange={(v) => setKind(v as 'every' | 'daily')}
							options={[
								['every', 'Every so many minutes'],
								['daily', 'Once a day, at a time'],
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
						) : (
							<div className="grid gap-3 sm:grid-cols-2">
								<Field label="At" type="time" value={at} onChange={setAt} required />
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
							<Button type="submit" disabled={save.isPending}>
								Make it
							</Button>
						</DialogFooter>
					</form>
				)}
			</DialogContent>
		</Dialog>
	)
}

/** The check-ins panel on Uptime. */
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
		<Panel
			title="Jobs that check in"
			note="For jobs inside an app: Stackstead runs scheduled services itself and knows"
			actions={
				admin && (
					<Button size="sm" variant="outline" onClick={() => setAdding(true)}>
						Add a check-in
					</Button>
				)
			}
			pad={false}
		>
			{q.data && list.length === 0 ? (
				<EmptyState
					icon="clock"
					title="No check-ins yet"
					text="A job that runs inside an app can call a URL when it finishes, and you hear when it does not."
				/>
			) : (
				<table className="w-full text-[13.5px]">
					<thead className="text-left text-[12.5px] text-ink-3">
						<tr className="border-b">
							<th className="px-5 py-2 font-medium">Job</th>
							<th className="px-3 py-2 font-medium">Expected</th>
							<th className="px-3 py-2 font-medium">Last good call</th>
							<th className="px-5 py-2 text-right font-medium">Now</th>
						</tr>
					</thead>
					<tbody className="divide-y">
						{list.map((c) => (
							<tr key={c.id} className="align-top">
								<td className="px-5 py-3">
									<b className="font-semibold">{c.name}</b>
									{admin && c.url && (
										<div className="mt-2 max-w-[520px]">
											<CallIt url={c.url} />
											<div className="mt-1 flex gap-1">
												<Button size="sm" variant="ghost" className="-ml-2" onClick={() => setRenewing(c)}>
													New URL
												</Button>
												<Button size="sm" variant="ghost" onClick={() => setRemoving(c)}>
													Remove
												</Button>
											</div>
										</div>
									)}
								</td>
								<td className="px-3 py-3">
									<div>{rhythm(c)}</div>
									<div className="text-[12.5px] text-ink-3">Late after {c.graceUsedMinutes} minutes</div>
								</td>
								<td className="px-3 py-3 text-ink-2">{when(c.lastOkAt)}</td>
								<td className="px-5 py-3 text-right">
									<StatusPill tone={STATE[c.state].tone}>{STATE[c.state].label}</StatusPill>
								</td>
							</tr>
						))}
					</tbody>
				</table>
			)}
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
