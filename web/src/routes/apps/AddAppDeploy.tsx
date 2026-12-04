// Add an app, the first deploy (redesign/v6/views/add-app.js, "deploying, on
// the same page"): the page's own heading says Deploying or is live, each step
// of the deploy with its time, the last lines of the log, and then Open it.
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { Go } from '@/components/link'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import {
	logFocus,
	pipelineQuery,
	type Row,
	rows,
	secs,
	stepLog,
	stepsQuery,
} from '@/routes/deployments/model'
import { StepIcon } from '@/routes/deployments/StepIcon'
import { useCurrentWorkspace } from '@/workspace'

/** How the first deploy is going: the heading's words, and the body below it. */
export function useFirstDeploy(id: string) {
	const w = useCurrentWorkspace()
	const q = useQuery(pipelineQuery(w.id, id))
	const status = q.data?.status
	const running = !['succeeded', 'failed', 'cancelled'].includes(status ?? '')
	const s = useQuery({ ...stepsQuery(w.id, id, running), retry: false })
	return {
		w,
		d: q.data,
		steps: s.data,
		done: status === 'succeeded',
		failed: status === 'failed' || status === 'cancelled',
	}
}

/** The steps and the log of the first deploy, and where to go next. */
export function Deploying({
	id,
	name,
	projectId,
	progress,
	todo,
	address,
	onAnother,
	onStopped,
}: {
	id: string
	name: string
	projectId: string | null
	progress: ReturnType<typeof useFirstDeploy>
	/** The To do the app starts with, so it is not missed. */
	todo: string[]
	/** Where it answers once live (its Stackstead address or own domain); none when private or not known. */
	address?: string
	onAnother: () => void
	/** Cancel took the app back, as nothing of it ran: the form again. */
	onStopped: () => void
}) {
	const { w, d, steps, done, failed } = progress
	// The log is the running step's own (as Deployments shows it), not only the deploy's own
	// lines, which stay at "Its progress is in the Build step" while the build runs (#1042 item 6).
	// One part's log while parts start side by side, not the newest, so it does not flicker.
	const focus = logFocus(steps ?? [])
	const running = !done && !failed
	const stepText = useQuery({
		queryKey: ['pipeline', w.id, id, 'log', focus?.key ?? ''],
		queryFn: () => stepLog(w.id, id, focus?.key ?? ''),
		enabled: !!focus,
		refetchInterval: running ? 2000 : false,
		// The last log stays shown while the next step's loads.
		placeholderData: keepPreviousData,
	})
	const text = stepText.data?.trim() ? stepText.data : (d?.log ?? '')
	const lines = useMemo(() => text.trimEnd().split('\n').slice(-8), [text])
	const list: Row[] = useMemo(() => (d?.services && steps ? rows(d, steps) : []), [d, steps])
	// Once asked, Cancel stays off: the deploy's status says the rest.
	const [cancelling, setCancelling] = useState(false)
	const [cancelError, setCancelError] = useState('')
	// The cancel went through: only then is the app's fate asked.
	const [cancelled, setCancelled] = useState(false)
	const cancel = async () => {
		setCancelling(true)
		setCancelError('')
		try {
			await api(`/api/v1/workspaces/${w.id}/deploys/${id}/cancel`, { method: 'POST', body: {} })
			setCancelled(true)
		} catch (err) {
			setCancelError(err instanceof Error ? err.message : 'The deploy was not cancelled. Try again.')
			setCancelling(false)
		}
	}
	// Once the cancelled deploy has ended, an app none of which ran, and so
	// holds no data, is taken back: "Stopped. Nothing was created." as drawn.
	// One that ran stays, and does not go live (owner, 2026-12-04).
	const qc = useQueryClient()
	const [takenBack, setTakenBack] = useState(false)
	useEffect(() => {
		if (!cancelled || running || takenBack) return
		setTakenBack(true)
		const keep = () => toast(`Cancelling. ${name} does not go live.`)
		// Ended some other way in the meantime (it switched and went live):
		// its status says so, and nothing is taken back.
		if (d?.status !== 'cancelled') return
		if (!projectId) {
			keep()
			return
		}
		api<{ removed: boolean }>(`/api/v1/workspaces/${w.id}/apps/${projectId}/cancel`, {
			method: 'POST',
			body: {},
		})
			.then((r) => {
				if (!r.removed) return keep()
				void qc.invalidateQueries({ queryKey: ['projects', w.id] })
				toast('Stopped', { description: 'Nothing was created.' })
				onStopped()
			})
			.catch(keep)
	}, [cancelled, running, takenBack, d?.status, projectId, name, w.id, qc, onStopped])
	// The deploy replaces the form, which was scrolled to its end: bring its
	// progress into view.
	useEffect(() => {
		window.scrollTo({ top: 0, behavior: 'smooth' })
	}, [])
	return (
		<div className="max-w-180">
			{list.length > 0 && (
				<ul className="grid gap-0.5" aria-label="Steps of the first deploy">
					{list
						.filter((r) => !r.parent)
						.map((r) => {
							const began = r.runAt ? new Date(r.runAt).getTime() : Number.NaN
							const ended = r.finishedAt ? new Date(r.finishedAt).getTime() : Date.now()
							return (
								<li
									key={r.key}
									className={cn(
										'flex items-center gap-2.5 py-1 text-ui',
										r.state === 'running'
											? 'font-medium text-ink'
											: r.state === 'idle' || r.state === 'waiting'
												? 'text-ink-3'
												: 'text-ink-2',
									)}
								>
									<StepIcon state={r.state} />
									<span className="flex-1">{r.label}</span>
									{!Number.isNaN(began) && (
										<time className="font-mono text-note text-ink-3">{secs((ended - began) / 1000)}</time>
									)}
								</li>
							)
						})}
				</ul>
			)}
			{failed && <p className="mt-3 text-err-ink">{d?.reason}</p>}
			<pre className="mt-3.5 max-h-56 overflow-auto rounded-2xl bg-term p-3.5 font-mono text-note leading-6 break-words whitespace-pre-wrap text-term-ink">
				{lines.join('\n')}
			</pre>
			{running ? (
				// While it deploys the drawing has Cancel and no Open (#1005).
				<div className="mt-4">
					<Button variant="outline" disabled={cancelling} onClick={cancel}>
						Cancel
					</Button>
					{cancelError && <p className="mt-2 text-ui text-err-ink">{cancelError}</p>}
				</div>
			) : (
				<div className="mt-7 flex flex-wrap items-center gap-2.5">
					{projectId && (
						<Go href={`/${w.id}/apps/${projectId}`} className={buttonVariants()}>
							Open {name}
						</Go>
					)}
					{done && address && (
						<a
							href={`https://${address}`}
							target="_blank"
							rel="noreferrer"
							className={buttonVariants({ variant: 'outline' })}
						>
							{address}
						</a>
					)}
					{failed && (
						// Not drawn: a deploy that failed is read on its own page.
						<Go href={`/${w.id}/deployments/${id}`} className="px-3 py-1.5 text-ui text-ink-2 underline">
							The whole deploy, step by step
						</Go>
					)}
					<Button variant="ghost" size="sm" onClick={onAnother}>
						Add another app
					</Button>
				</div>
			)}
			{done && projectId && todo.length > 0 && (
				<div className="mt-5 flex flex-wrap items-center gap-3 rounded-xl bg-brand-soft px-3.5 py-3">
					<div className="min-w-55 flex-1">
						<b className="block font-semibold">
							{name}'s To do: {todo.length}
						</b>
						<span className="text-ui text-ink-2">{todo[0]}</span>
					</div>
					<Go href={`/${w.id}/apps/${projectId}/way`} className={buttonVariants({ variant: 'outline' })}>
						Open
					</Go>
				</div>
			)}
		</div>
	)
}
