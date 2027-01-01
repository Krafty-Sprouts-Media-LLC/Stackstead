// Add an app, the first deploy (the v7 drawing, views/add-app.js addDeployView, "deploying, on
// the same page"): the page's own heading says Deploying or is live, each step
// of the deploy with its time, the last lines of the log, and then Open it.
import { keepPreviousData, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useId, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { api } from '@/api/client'
import { Glyph } from '@/components/glyph'
import { Go } from '@/components/link'
import { Button, buttonVariants } from '@/components/ui/button'
import { useFollowBottom } from '@/hooks/use-follow-bottom'
import { cn } from '@/lib/utils'
import {
	logFocus,
	pipelineQuery,
	type Row,
	rows,
	STEP_LABEL,
	secs,
	stepLog,
	stepsQuery,
} from '@/routes/deployments/model'
import { useCurrentWorkspace } from '@/workspace'

/** How the first deploy is going: the heading's words, and the body below it. */
export function useFirstDeploy(id: string) {
	const w = useCurrentWorkspace()
	// Nothing is asked before there is a deploy (#2505).
	const q = useQuery({ ...pipelineQuery(w.id, id), enabled: !!id })
	const status = q.data?.status
	const running = !['succeeded', 'failed', 'cancelled'].includes(status ?? '')
	const s = useQuery({ ...stepsQuery(w.id, id, running), retry: false, enabled: !!id })
	return {
		w,
		d: q.data,
		steps: s.data,
		done: status === 'succeeded',
		failed: status === 'failed' || status === 'cancelled',
	}
}

/** How many of the release step's last lines are shown on their own. */
const SAID_LINES = 12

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
	const list: Row[] = useMemo(() => (d?.services && steps ? rows(d, steps) : []), [d, steps])
	// Once it is live, the whole deploy: every step and part under its own heading, not only the
	// last step's few lines (#2186). One that failed keeps the log of the step that failed.
	const whole = useQueries({
		queries: list.map((r) => ({
			queryKey: ['pipeline', w.id, id, 'log', r.key],
			queryFn: () => stepLog(w.id, id, r.key),
			enabled: done && !r.synthetic,
			staleTime: 0,
		})),
		combine: (all) => all.map((q) => q.data?.trim() ?? ''),
	})
	const all = !done
		? ''
		: list
				.flatMap((r, i) =>
					whole[i]
						? [`── ${r.parent ? `${STEP_LABEL[r.parent] ?? r.parent} · ` : ''}${r.label}\n${whole[i]}`]
						: [],
				)
				.join('\n\n')
	// What the app itself printed in its release step (a setup code, an address to open).
	const said = done
		? (whole[list.findIndex((r) => r.key === 'release')] ?? '')
				.split('\n')
				.filter((l) => l.trim())
				.slice(-SAID_LINES)
				.join('\n')
		: ''
	const text = all || (stepText.data?.trim() ? stepText.data : (d?.log ?? ''))
	const lines = useMemo(() => text.trimEnd().split('\n'), [text])
	const { box, onScroll } = useFollowBottom<HTMLDivElement>(text, focus?.key)
	const partId = useId()
	// Which part the log is of: "Build · worker-graphics (3 of 5)" (#1796).
	const part = useMemo(() => {
		const row = !done ? list.find((r) => r.key === focus?.key && r.parent) : undefined
		if (!row?.parent) return ''
		const all = list.filter((r) => r.parent === row.parent)
		const head = STEP_LABEL[row.parent] ?? row.parent
		// One part: the drawing has no such line.
		return all.length > 1 ? `${head} · ${row.label} (${all.indexOf(row) + 1} of ${all.length})` : ''
	}, [list, focus?.key, done])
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
		<>
			{list.length > 0 && (
				<ul className="mt-3 grid gap-0.5" aria-label="Steps of the first deploy" data-match="dsteps">
					{list
						.filter((r) => !r.parent)
						.map((r) => {
							const began = r.runAt ? new Date(r.runAt).getTime() : Number.NaN
							const ended = r.finishedAt ? new Date(r.finishedAt).getTime() : Date.now()
							const at = r.state === 'running'
							const done = r.state === 'succeeded' || r.state === 'skipped'
							return (
								<li
									key={r.key}
									data-match="dstep"
									className={cn(
										'grid grid-cols-dstep items-center gap-2.5 py-0.75 text-ui',
										at
											? 'font-medium text-ink'
											: r.state === 'failed'
												? 'font-medium text-err-ink'
												: done
													? 'text-ink-2'
													: 'text-ink-3',
									)}
								>
									<StepGlyph state={r.state} />
									<span>{r.label}</span>
									<time className="font-mono text-fine text-ink-3">
										{Number.isNaN(began) ? '' : secs((ended - began) / 1000)}
									</time>
								</li>
							)
						})}
				</ul>
			)}
			{failed && <p className="mt-3 text-err-ink">{d?.reason}</p>}
			{said && (
				<section aria-label={`What ${name} said`} className="mt-4 rounded-12 bg-brand-soft px-3.5 py-3">
					<div className="flex items-center justify-between gap-3">
						<b className="font-semibold">What {name} said in its release step</b>
						<Button
							variant="outline"
							size="sm"
							onClick={() =>
								navigator.clipboard.writeText(said).then(
									() => toast('Copied'),
									() => toast('It could not be copied. Select it instead.'),
								)
							}
						>
							<Glyph name="copy" />
							Copy
						</Button>
					</div>
					<pre className="mt-2 font-mono text-log break-words whitespace-pre-wrap text-ink">{said}</pre>
				</section>
			)}
			{part && (
				<p id={partId} data-match="term-part" className="mt-3.5 text-more font-medium text-ink-2">
					{part}
				</p>
			)}
			<div
				ref={box}
				onScroll={onScroll}
				role="log"
				// biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling log takes focus so the keyboard can scroll it.
				tabIndex={0}
				aria-label={part ? undefined : 'Deploy log'}
				aria-labelledby={part ? partId : undefined}
				data-match="term"
				className={cn(
					part ? 'mt-1.5' : 'mt-3.5',
					'h-55 overflow-auto rounded-13 bg-term px-4 py-3 font-mono text-log leading-add-term text-term-ink',
				)}
			>
				{lines.map((l, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: the log's lines, in order; the same line can come twice.
					<div key={i} className="-mx-1.5 flex gap-2.5 rounded-5 px-1.5 break-words whitespace-pre-wrap">
						<span>{l}</span>
					</div>
				))}
			</div>
			{running ? (
				// While it deploys the drawing has Cancel and no Open (#1005).
				<>
					<Button
						variant="outline"
						className="mt-4"
						data-match="cancel"
						disabled={cancelling}
						onClick={cancel}
					>
						Cancel
					</Button>
					{cancelError && <p className="mt-2 text-ui text-err-ink">{cancelError}</p>}
				</>
			) : (
				<div className="mt-7.5">
					<div className="flex flex-wrap items-center gap-2.5">
						{projectId && (
							<Go href={`/${w.id}/apps/${projectId}`} data-match="open" className={buttonVariants()}>
								<Glyph name="arrow" />
								Open {name}
							</Go>
						)}
						{done && address && (
							<a
								href={`https://${encodeURI(address)}`}
								target="_blank"
								rel="noreferrer"
								data-match="site"
								className={cn(buttonVariants({ variant: 'outline' }), 'text-center')}
							>
								<Glyph name="external" />
								{address}
							</a>
						)}
						{failed && (
							// Not drawn: a deploy that failed is read on its own page.
							<Go href={`/${w.id}/deployments/${id}`} className={buttonVariants({ variant: 'ghost' })}>
								The whole deploy, step by step
							</Go>
						)}
						<Button variant="ghost" data-match="another" onClick={onAnother}>
							Add another app
						</Button>
					</div>
					{done && projectId && todo.length > 0 && (
						<div
							data-match="sugg"
							className="mt-5.5 flex flex-wrap items-center gap-3 rounded-12 bg-brand-soft px-3.5 py-3"
						>
							<Glyph name="list" className="text-brand" />
							<div className="min-w-55 flex-1">
								<b className="block font-semibold">
									{name}’s To do: {todo.length}
								</b>
								<span className="text-more text-ink-2">{todo[0]}</span>
							</div>
							<Go
								href={`/${w.id}/apps/${projectId}/way`}
								data-match="sugg-open"
								className={buttonVariants({ variant: 'outline', size: 'sm' })}
							>
								Open
							</Go>
						</div>
					)}
				</div>
			)}
		</>
	)
}

/** A step's state as the drawing's icon (the v7 drawing addDeployView): done, running, failed, or not yet. */
function StepGlyph({ state }: { state: Row['state'] }) {
	if (state === 'succeeded' || state === 'skipped') return <Glyph name="okc" className="size-4 text-ok-ink" />
	if (state === 'running')
		return (
			<span className="inline-flex motion-safe:animate-spin text-brand">
				<Glyph name="spin" className="size-4" />
			</span>
		)
	if (state === 'failed') return <Glyph name="badc" className="size-4 text-err-ink" />
	return <Glyph name="minus" className="size-4 text-ink-3" />
}
