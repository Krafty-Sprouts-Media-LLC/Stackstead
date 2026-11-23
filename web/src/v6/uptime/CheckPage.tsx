// One uptime check, v6 (first drawn in redesign/v3/uptime-check.html): its
// state, its incidents, the last day of results, and (admins) the path it asks
// for and a word the page must hold.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { checkQuery, setCheck } from '@/api/uptime'
import { FormError } from '@/auth/layout'
import { buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { Field } from '@/routes/backups/form'
import { atLeast, useCurrentWorkspace } from '@/workspace'
import { Dot, type DotTone } from '../dot'
import { Section } from '../section'

function when(iso: string): string {
	return new Date(iso).toLocaleString(undefined, {
		day: 'numeric',
		month: 'short',
		hour: '2-digit',
		minute: '2-digit',
	})
}

const TEXT: Record<DotTone, string> = {
	ok: 'text-ok-ink',
	err: 'text-err-ink',
	off: 'text-ink-3',
	warn: 'text-warn-ink',
	run: 'text-brand',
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
		<Section title="What the check asks for">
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
					<button type="submit" className={buttonVariants({ size: 'sm' })} disabled={save.isPending}>
						Save
					</button>
				</div>
			</form>
		</Section>
	)
}

/** One check's page. */
export function CheckPage({ id }: { id: string }) {
	const w = useCurrentWorkspace()
	const q = useQuery(checkQuery(w.id, id))
	const c = q.data
	if (!c)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">Uptime check</h1>
				<p className="mt-1.5 text-ink-2">{q.isError ? 'This check could not be read.' : 'Looking…'}</p>
			</div>
		)
	const last = c.results[0]
	const state: { tone: DotTone; label: string } =
		last == null || last.up == null
			? { tone: 'off', label: 'Not checked' }
			: last.up
				? { tone: 'ok', label: 'Up' }
				: { tone: 'err', label: 'Failing' }
	return (
		<div className="mx-auto max-w-270 py-3">
			<header>
				<h1 className="flex flex-wrap items-center gap-3 font-mono text-title font-semibold tracking-tight">
					{c.address}
					<span
						className={cn(
							'inline-flex items-center gap-1.5 font-sans text-ui font-medium tracking-normal',
							TEXT[state.tone],
						)}
					>
						<Dot tone={state.tone} />
						{state.label}
					</span>
				</h1>
				<p className="mt-1.5 text-ink-2">
					{`${c.serviceName}'s address, asked for ${c.path}${c.word ? ` and expected to hold “${c.word}”` : ''}.${c.certExpiresAt ? ` Its certificate ends ${new Date(c.certExpiresAt).toLocaleDateString()}.` : ''}`}
				</p>
			</header>
			<div className="mt-7 grid items-start gap-10 lg:grid-cols-2">
				<Section title="Incidents" hint="When it was down, and why.">
					{c.incidents.length === 0 ? (
						<p className="text-ink-2">No incidents in the last 90 days</p>
					) : (
						<ul className="divide-y divide-line">
							{c.incidents.map((i) => (
								<li key={i.startedAt} className="py-3">
									<b className="font-semibold">{when(i.startedAt)}</b>
									<span className="text-ink-3"> to {i.endedAt ? when(i.endedAt) : 'now'}</span>
									<p className="text-ui text-ink-2">{i.cause}</p>
								</li>
							))}
						</ul>
					)}
				</Section>
				<Section title="The last day" hint="Newest first.">
					<ul className="max-h-105 divide-y divide-line overflow-y-auto">
						{c.results.map((r) => {
							const tone: DotTone = r.up == null ? 'off' : r.up ? 'ok' : 'err'
							return (
								<li key={r.at} className="flex items-center justify-between gap-3 py-2 text-ui">
									<span className="text-ink-2">{when(r.at)}</span>
									<span className="text-ink-3">
										{r.error || (r.status ? `${r.status} in ${r.ms} ms` : '')}
									</span>
									<span className={cn('inline-flex items-center gap-1.5 font-medium', TEXT[tone])}>
										<Dot tone={tone} />
										{r.up == null ? 'Not checked' : r.up ? 'Up' : 'Down'}
									</span>
								</li>
							)
						})}
					</ul>
				</Section>
				{atLeast(w.role, 'admin') && (
					<SetCheck key={`${c.path}|${c.word}`} id={c.id} path={c.path} word={c.word} />
				)}
			</div>
		</div>
	)
}
