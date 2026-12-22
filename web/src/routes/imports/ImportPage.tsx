// One move from Dokploy, v6 (redesign/v6/views/moves.js, approved 2026-11-28;
// built from redesign/v3/import-dokploy-2.html). The move's state and v6's
// five-step bar; the steps already done, folded to one line each; the step you
// are on, open: the SSH line and the server's identity for each Dokploy server,
// the report before anything moves, copying and checking, switching one service
// at a time with its DNS records, and letting Dokploy go; the report, kept
// below once read; and beside it, from where, to where, and when it started. It
// polls every 5 seconds while something copies or switches. There is no
// switching back: Dokploy keeps running untouched, and where a domain points is
// the owner's choice. The way back to all moves is the shell's breadcrumb.
import { useQuery } from '@tanstack/react-query'
import { CircleCheckIcon, DownloadIcon } from 'lucide-react'
import { type Move, moveQuery, reportURL } from '@/api/imports'
import type { DotTone } from '@/components/dot'
import { StateWord } from '@/components/state'
import { when } from '@/lib/format'
import { cn } from '@/lib/utils'
import { Finish } from '@/routes/imports/steps/Finish'
import { Hosts } from '@/routes/imports/steps/Hosts'
import { Moving } from '@/routes/imports/steps/Moving'
import { GRADES, gradeWord, Report } from '@/routes/imports/steps/Report'
import { useWorkspace } from '@/workspace'

/** Whether every service is switched or left behind. */
export const settled = (m: Move) =>
	m.items.some((i) => i.serviceId) &&
	m.items.every((i) => !i.serviceId || i.state === 'switched' || i.state === 'stays')

export const MOVE_STEPS = [
	'Connect',
	'The report',
	'Copied and checked',
	'Switching',
	'Let Dokploy go',
] as const

/** Where a move is on its five steps: each step before it is done. */
export function moveStep(m: Move): number {
	const confirmed = m.hosts.length > 0 && m.hosts.every((h) => h.confirmedAt)
	if (m.state === 'finished') return 5
	if (m.state === 'connected' || !confirmed) return 0
	if (m.state === 'planned') return 1
	if (settled(m)) return 4
	// Copying until every service's data is across; then switching.
	const copying = m.items.some((i) => i.serviceId && (i.state === 'planned' || i.state === 'copying'))
	return copying ? 2 : 3
}

const GRADE_TONE: Record<string, string> = {
	comes: 'bg-ok-soft text-ok-ink',
	note: 'bg-brand-soft text-brand',
	step: 'bg-warn-soft text-warn-ink',
	stays: 'bg-fill text-ink-2',
}

const mb = (b: number) =>
	b >= 1024 ** 3 ? `${(b / 1024 ** 3).toFixed(1)} GB` : `${Math.max(1, Math.round(b / 1024 ** 2))} MB`

export function ImportPage({ id }: { id: string }) {
	const w = useWorkspace()
	const ws = w?.id ?? ''
	const q = useQuery({ ...moveQuery(ws, id), enabled: !!ws })
	const m = q.data
	if (q.error)
		return (
			<div className="mx-auto max-w-270 py-3">
				<h1 className="text-title font-semibold tracking-tight">Moving in from Dokploy</h1>
				<p className="mt-1.5 text-ink-2">{q.error.message}</p>
			</div>
		)
	if (!m) return null
	const confirmed = m.hosts.length > 0 && m.hosts.every((h) => h.confirmedAt)
	const name = m.projectName ?? 'A project'
	const step = moveStep(m)
	const cancelled = m.state === 'cancelled'
	const [tone, word]: [DotTone, string] = cancelled
		? ['off', 'Cancelled']
		: step >= 5
			? ['ok', 'Done']
			: ['run', MOVE_STEPS[step]]
	const count = (g: string) => m.items.filter((i) => i.grade === g).length
	const copied = m.items.filter((i) => i.serviceId && i.sizeBytes > 0 && i.copiedAt)
	const folded: [string, string][] = [
		[
			MOVE_STEPS[0],
			`${m.dokployUrl}, reading only. Your server copies over SSH from ${m.hosts.length === 1 ? 'the Dokploy server' : `${m.hosts.length} Dokploy servers`}, whose identity you confirmed; nothing was installed there.`,
		],
		[
			MOVE_STEPS[1],
			`${m.items.length} things: ${GRADES.map((g) => `${count(g.grade)} ${g.word.toLowerCase()}`).join(', ')}.`,
		],
		[
			MOVE_STEPS[2],
			copied.length
				? `${copied.map((i) => `${i.name} ${mb(i.sizeBytes)}`).join(', ')}: counted on both sides. Running on temporary addresses.`
				: 'Copied and counted on both sides. Running on temporary addresses.',
		],
	]
	return (
		<div className="mx-auto max-w-270 py-3">
			<header className="min-w-0">
				<div className="flex flex-wrap items-center gap-3">
					<h1 className="text-title font-semibold tracking-tight break-words">{name} from Dokploy</h1>
					<StateWord tone={tone}>{word}</StateWord>
				</div>
				<p className="mt-1.5 text-ink-2 break-words">
					From {m.dokployUrl} (Dokploy {m.version}){m.targetAddress ? `, to ${m.targetAddress}` : ''}.{' '}
					{step >= 5
						? 'Moved; Dokploy was let go, left as it is.'
						: 'Dokploy keeps running until you let it go.'}
				</p>
			</header>

			{!cancelled && (
				<div className="mt-4.5 max-w-155">
					<ol className="flex gap-1" aria-label="Steps">
						{MOVE_STEPS.map((s, i) => (
							<li
								key={s}
								aria-current={i === step ? 'step' : undefined}
								className="relative h-1 flex-1 overflow-hidden rounded-full bg-fill-2"
							>
								<span
									className={cn(
										'absolute inset-y-0 left-0 rounded-full bg-brand',
										i < step ? 'w-full' : i === step ? 'w-1/2' : 'w-0',
									)}
								/>
								<span className="sr-only">
									{s}
									{i < step ? ', done' : i === step ? ', under way' : ''}
								</span>
							</li>
						))}
					</ol>
					<div className="mt-1.5 flex justify-between text-note text-ink-3" aria-hidden="true">
						{MOVE_STEPS.map((s, i) => (
							<span key={s} className={cn(i === step ? 'font-medium text-ink' : 'max-md:hidden')}>
								{s}
							</span>
						))}
					</div>
				</div>
			)}

			<div className="mt-1.5 flex flex-col gap-x-14 xl:flex-row">
				<div className="grid min-w-0 content-start gap-10 xl:flex-1">
					{cancelled ? (
						<p className="mt-7 text-ink-2">This move was cancelled; its keys are forgotten.</p>
					) : (
						<>
							{step > 0 && step < 5 && (
								<ul className="mt-5.5 divide-y divide-line" aria-label="Done">
									{folded.slice(0, Math.min(step, 3)).map(([t, d]) => (
										<li key={t} className="flex min-h-11.5 items-start gap-3.5 py-2.5">
											<CircleCheckIcon className="mt-0.5 size-4.5 shrink-0 text-ok-ink" aria-hidden="true" />
											<div className="min-w-0">
												<p className="font-medium">{t}</p>
												<p className="text-note text-ink-3">{d}</p>
											</div>
										</li>
									))}
								</ul>
							)}
							{step >= 5 ? (
								<Finish ws={ws} m={m} />
							) : (
								<>
									{(!confirmed || m.state === 'connected') && <Hosts ws={ws} m={m} />}
									{confirmed && m.state === 'planned' && <Report ws={ws} m={m} />}
									{m.state === 'copying' && <Moving ws={ws} m={m} />}
									{m.state === 'copying' && settled(m) && <Finish ws={ws} m={m} />}
								</>
							)}
							{step >= 2 && m.items.length > 0 && <KeptReport ws={ws} m={m} />}
						</>
					)}
				</div>
				<aside
					className="mt-10 grid content-start divide-y divide-line xl:mt-7 xl:w-75 xl:shrink-0"
					aria-label="About this move"
				>
					<div className="pb-3.5">
						<p className="mb-0.75 text-note text-ink-3">From</p>
						<p className="font-medium break-all">{m.dokployUrl}</p>
						<p className="mt-0.5 text-note text-ink-3">
							Dokploy {m.version}
							{m.projectName ? `, project ${m.projectName}` : ''}, read with an API key
						</p>
					</div>
					<div className="py-3.5">
						<p className="mb-0.75 text-note text-ink-3">To</p>
						<p className="font-medium break-all">{m.targetAddress || 'Not chosen yet'}</p>
						<p className="mt-0.5 text-note text-ink-3">As a new app, {name}</p>
					</div>
					<div className="pt-3.5">
						<p className="mb-0.75 text-note text-ink-3">Started</p>
						<p className="font-medium">{when(m.createdAt)}</p>
						<p className="mt-0.5 text-note text-ink-3">Every step is in Activity</p>
					</div>
				</aside>
			</div>
		</div>
	)
}

/** The report, kept once read: each thing with its grade and why. */
function KeptReport({ ws, m }: { ws: string; m: Move }) {
	const order = (g: string) => GRADES.findIndex((x) => x.grade === g)
	const items = [...m.items].sort((a, b) => order(a.grade) - order(b.grade))
	return (
		<section aria-label="The report">
			<div className="flex items-center justify-between gap-3">
				<h2 className="flex items-center gap-1.75 text-h2 font-semibold tracking-h2">
					The report <span className="font-medium text-ink-3 tabular-nums">{m.items.length}</span>
				</h2>
				<a
					href={reportURL(ws, m.id)}
					className="inline-flex items-center gap-1 text-more text-ink-3 hover:text-ink"
				>
					Download
					<DownloadIcon className="size-3.5" aria-hidden="true" />
				</a>
			</div>
			<ul className="mt-1 divide-y divide-line">
				{items.map((i) => (
					<li key={i.id} className="flex min-h-11 items-start gap-3.5 py-2.5">
						<span
							className={cn(
								'mt-px inline-flex h-5 w-33 shrink-0 items-center justify-center rounded-md text-tag font-medium',
								GRADE_TONE[i.grade],
							)}
						>
							{gradeWord(i.grade)}
						</span>
						<div className="min-w-0">
							<p className="font-medium break-all">{i.name}</p>
							{i.note && <p className="text-note text-ink-3">{i.note}</p>}
						</div>
					</li>
				))}
			</ul>
		</section>
	)
}
