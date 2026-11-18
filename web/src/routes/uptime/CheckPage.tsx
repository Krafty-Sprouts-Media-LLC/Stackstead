// One uptime check (redesign/v3/uptime-check.html): its state, the last day
// of results, its incidents, and (admins) the path it asks for and a word
// the page must hold.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { checkQuery, setCheck } from '@/api/uptime'
import { FormError } from '@/auth/layout'
import { EmptyState, PageTitle, Panel, StatusPill } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { Field } from '@/routes/backups/form'
import { atLeast, useCurrentWorkspace } from '@/workspace'

function when(iso: string): string {
	return new Date(iso).toLocaleString(undefined, {
		day: 'numeric',
		month: 'short',
		hour: '2-digit',
		minute: '2-digit',
	})
}

function SetCheck({ id, path, word }: { id: string; path: string; word: string }) {
	const w = useCurrentWorkspace()
	const qc = useQueryClient()
	const [p, setP] = useState(path)
	const [x, setX] = useState(word)
	const [error, setError] = useState('')
	const save = useMutation({
		mutationFn: () => setCheck(w.id, id, p, x),
		onSuccess: () => {
			toast.success('Saved. The next check uses it.')
			void qc.invalidateQueries({ queryKey: ['uptime', w.id] })
		},
		onError: (e) => setError(e.message),
	})
	return (
		<Panel title="What the check asks for">
			<form
				className="grid max-w-md gap-3"
				onSubmit={(e) => {
					e.preventDefault()
					setError('')
					save.mutate()
				}}
			>
				<Field label="Path" value={p} onChange={setP} placeholder="/health" />
				<Field
					label="A word the page must hold"
					value={x}
					onChange={setX}
					hint="Empty: any answer below 500 counts as up."
				/>
				{error && <FormError>{error}</FormError>}
				<div>
					<Button type="submit" size="sm" disabled={save.isPending}>
						Save
					</Button>
				</div>
			</form>
		</Panel>
	)
}

/** One check's page. */
export function CheckPage({ id }: { id: string }) {
	const w = useCurrentWorkspace()
	const q = useQuery(checkQuery(w.id, id))
	const c = q.data
	if (!c)
		return (
			<PageTitle
				kind="activity"
				title="Uptime check"
				sentence={q.isError ? 'This check could not be read.' : 'Looking…'}
			/>
		)
	const last = c.results[0]
	const state =
		last == null || last.up == null
			? { tone: 'idle' as const, label: 'Not checked' }
			: last.up
				? { tone: 'ok' as const, label: 'Up' }
				: { tone: 'err' as const, label: 'Failing' }
	return (
		<>
			<PageTitle
				kind="activity"
				title={c.address}
				state={state}
				sentence={`${c.serviceName}'s address, asked for ${c.path}${c.word ? ` and expected to hold “${c.word}”` : ''}.${c.certExpiresAt ? ` Its certificate ends ${new Date(c.certExpiresAt).toLocaleDateString()}.` : ''}`}
			/>
			<div className="grid items-start gap-5 lg:grid-cols-2">
				<Panel title="Incidents" note="When it was down, and why" pad={false}>
					{c.incidents.length === 0 ? (
						<EmptyState icon="circle-check" title="No incidents in the last 90 days" />
					) : (
						<ul className="divide-y">
							{c.incidents.map((i) => (
								<li key={i.startedAt} className="px-5 py-3">
									<b className="font-semibold">{when(i.startedAt)}</b>
									<span className="text-ink-3"> to {i.endedAt ? when(i.endedAt) : 'now'}</span>
									<p className="text-[13px] text-ink-2">{i.cause}</p>
								</li>
							))}
						</ul>
					)}
				</Panel>
				<Panel title="The last day" note="Newest first" pad={false}>
					<ul className="max-h-[420px] divide-y overflow-y-auto">
						{c.results.map((r) => (
							<li key={r.at} className="flex items-center justify-between gap-3 px-5 py-2 text-[13px]">
								<span className="text-ink-2">{when(r.at)}</span>
								<span className="text-ink-3">{r.error || (r.status ? `${r.status} in ${r.ms} ms` : '')}</span>
								<StatusPill tone={r.up == null ? 'idle' : r.up ? 'ok' : 'err'}>
									{r.up == null ? 'Not checked' : r.up ? 'Up' : 'Down'}
								</StatusPill>
							</li>
						))}
					</ul>
				</Panel>
				{atLeast(w.role, 'admin') && (
					<SetCheck key={`${c.path}|${c.word}`} id={c.id} path={c.path} word={c.word} />
				)}
			</div>
		</>
	)
}
