// A PostgreSQL part's Going back block (Phase 9 point-in-time, task 6;
// redesign/compare-phase9-pitr-v1.html, 3): how far back it can go, Name
// this moment (developers and up), which waits until the moment is safely
// sent, and its named moments with who named them and how long each stays
// reachable. A database that does not keep every change offers Turn on to
// admins, with its one restart said first.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { dayOf, dayTime, momentsQuery, pitrQuery, windowLine } from '@/api/pitr'
import { FormError } from '@/auth/layout'
import { Confirm } from '@/components/confirm'
import { Dot } from '@/components/dot'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

/** What Turn on says before it restarts the database. */
export const TURN_ON_WORDS =
	"It restarts once, for a few seconds; its data stays as it is. Going back to any second starts after tonight's base backup."

export function GoingBack({
	ws,
	id,
	developer,
	admin,
}: {
	ws: string
	id: string
	developer: boolean
	admin: boolean
}) {
	const qc = useQueryClient()
	const win = useQuery({ ...pitrQuery(ws, id), enabled: !!ws })
	const on = !!win.data?.on
	const moments = useQuery({ ...momentsQuery(ws, id), enabled: !!ws && on })
	const [naming, setNaming] = useState(false)
	const [name, setName] = useState('')
	const [error, setError] = useState('')
	const [turning, setTurning] = useState(false)
	const named = useMutation({
		mutationFn: () =>
			api<{ name: string }>(`/api/v1/workspaces/${ws}/databases/${id}/moments`, {
				method: 'POST',
				body: { name },
			}),
		onSuccess: (m) => {
			toast.success(`Named: ${m.name ?? name.trim()}`)
			setNaming(false)
			setName('')
			setError('')
			void qc.invalidateQueries({ queryKey: ['pitr', ws, id] })
		},
		onError: (e) => setError(e.message),
	})
	if (!win.data) return null
	const line = windowLine(win.data, Date.now(), '')
	return (
		<section aria-label="Going back" className="mt-3.5 border-t border-line pt-3.5">
			<div className="flex flex-wrap items-center gap-2">
				<h3 className="text-ui font-semibold">Going back</h3>
				{on && developer && win.data.from && !naming && (
					<Button size="sm" variant="ghost" className="ml-auto" onClick={() => setNaming(true)}>
						Name this moment
					</Button>
				)}
				{!on && admin && (
					<Button size="sm" variant="ghost" className="ml-auto" onClick={() => setTurning(true)}>
						Turn on
					</Button>
				)}
			</div>
			{!on ? (
				<p className="mt-1 text-note text-ink-3">
					It goes back only to its nightly backups. Turn on to go back to any second of the last 7 days.
				</p>
			) : (
				line && (
					<p className="mt-1 flex items-center gap-2 text-note text-ink-2">
						<Dot tone={line.tone === 'ok' ? 'ok' : line.tone === 'warn' ? 'warn' : 'off'} />
						{line.text.charAt(0).toUpperCase() + line.text.slice(1)}
					</p>
				)
			)}
			{naming && (
				<form
					className="mt-2 flex flex-wrap items-center gap-2"
					onSubmit={(e) => {
						e.preventDefault()
						named.mutate()
					}}
				>
					<Input
						aria-label="The moment's name"
						placeholder="Before the import"
						maxLength={60}
						value={name}
						onChange={(e) => setName(e.target.value)}
						disabled={named.isPending}
						className="max-w-64"
					/>
					<Button size="sm" type="submit" disabled={!name.trim() || named.isPending}>
						Name it
					</Button>
					<Button
						size="sm"
						variant="ghost"
						type="button"
						disabled={named.isPending}
						onClick={() => setNaming(false)}
					>
						Cancel
					</Button>
					{named.isPending && (
						<span role="status" className="text-note text-ink-3">
							Waiting until it is safely sent…
						</span>
					)}
				</form>
			)}
			{error && <FormError>{error}</FormError>}
			{on && (moments.data ?? []).length > 0 && (
				<ul className="mt-2 grid gap-1 text-note">
					{(moments.data ?? []).map((m) => (
						<li key={m.id} className="flex flex-wrap gap-x-3 gap-y-0.5">
							<span className="font-medium text-ink">{m.name}</span>
							{m.automatic && <span className="text-ink-3">by Stackstead</span>}
							<span className="text-ink-3 tabular-nums">{dayTime(m.at)}</span>
							<span className="text-ink-3">
								{m.reachable ? `reachable until ${dayOf(m.reachableUntil)}` : 'No longer reachable'}
							</span>
						</li>
					))}
				</ul>
			)}
			<Confirm
				open={turning}
				onOpenChange={setTurning}
				destructive={false}
				title="Turn on going back to any second?"
				desc={TURN_ON_WORDS}
				action="Turn on"
				onConfirm={async () => {
					await api(`/api/v1/workspaces/${ws}/databases/${id}/pitr/on`, { method: 'POST', body: {} })
					toast.success('Turned on. It restarts once.')
					void qc.invalidateQueries({ queryKey: ['pitr', ws, id] })
				}}
			/>
		</section>
	)
}
