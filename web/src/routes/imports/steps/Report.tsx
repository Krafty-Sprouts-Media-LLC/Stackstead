// Step 2 (redesign/v10-refresh migrations.js), before anything moves: how much
// comes over, or, into an app, which Dokploy item fills each of its parts.
// Each thing with its grade is in the page's source report.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { type AppPart, type Grade, type Move, type Pairing, step } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { Glyph } from '@/components/glyph'
import { Button } from '@/components/ui/button'
import { Bar, Block, PICK } from '../pieces'

export const GRADES: { grade: Grade; word: string }[] = [
	{ grade: 'comes', word: 'Comes over' },
	{ grade: 'note', word: 'With a note' },
	{ grade: 'step', word: 'Data needs a step' },
	{ grade: 'stays', word: 'Stays behind' },
]

export const gradeWord = (g: Grade) => GRADES.find((x) => x.grade === g)?.word ?? g

/** What a Dokploy item becomes here. */
export const BECOMES: Record<string, string> = {
	app: 'An app',
	database: 'A managed database',
	compose: 'Services from its Compose file',
	scheduled: 'A scheduled service',
}

export function Report({ ws, m }: { ws: string; m: Move }) {
	if (m.projectId) return <ReadyCopy ws={ws} m={m} />
	if (m.intoProjectId) return <IntoReport ws={ws} m={m} />
	return <MakeReport ws={ws} m={m} />
}

/**
 * A move already paired with its app, or whose app is made, and whose copy did not start: why, and
 * copy, without reading the report again (that would wipe the pairings) or making the app twice.
 */
function ReadyCopy({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const go = useMutation({
		mutationFn: () => step(ws, m.id, 'copy'),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] }),
	})
	return (
		<Block
			title={m.intoProjectId ? `${m.projectName} is paired with Dokploy` : `${m.projectName} is made here`}
			lead={`The copy ${m.error ? 'could not start' : 'has not started'}. It copies while the app keeps running on Dokploy.`}
			match="stage"
		>
			<FormError>{m.error}</FormError>
			<Bar>
				<Button disabled={go.isPending} onClick={() => go.mutate()}>
					<Glyph name="copy" size="sm" />
					Copy and compare
				</Button>
			</Bar>
			<FormError>{go.error?.message}</FormError>
		</Block>
	)
}

/** A part can hold an item of its kind: a database of the same engine, or an app part for an application. */
const fits = (part: AppPart, kind: string) =>
	kind === 'application' ? part.kind === 'app' : part.kind === 'database' && part.engine === kind

/**
 * The Dokploy app a schedule runs in when the move switches it (paired with
 * a part, so it stops on Dokploy at the switch); null for a server's
 * schedule, a Compose stack's, or an app left behind. The move never turns a
 * schedule off on Dokploy (#440).
 */
function switchedApp(s: Pairing, pairings: Pairing[], chosen: Record<string, string>): string | null {
	if (!s.of?.startsWith('application:') || !chosen[s.of]) return null
	return pairings.find((p) => p.itemKey === s.of)?.itemName ?? null
}

/** The words for a schedule, as internal/importer says them in the report (ScheduleFails, ScheduleKeepsRunning). */
const scheduleFails = (app: string) =>
	`Its runs on Dokploy fail once ${app} stops there at the switch: remove it on Dokploy and add it here, as a scheduled part or in the app's own scheduler with a check-in.`
const SCHEDULE_KEEPS_RUNNING = 'It keeps running on Dokploy: the move does not stop it.'

/** Step 2 of a move into an app: pair Dokploy's items with the app's parts, then copy. */
function IntoReport({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const plan = useQuery({
		queryKey: ['imports', ws, m.id, 'pairings'],
		queryFn: () =>
			step(ws, m.id, 'plan') as Promise<{
				parts?: AppPart[]
				pairings?: Pairing[]
				/** Names only, never values (#440). */
				missingVariables?: string[]
			}>,
		staleTime: Number.POSITIVE_INFINITY,
	})
	const [choice, setChoice] = useState<Record<string, string> | null>(null)
	const pairings = plan.data?.pairings ?? []
	const parts = plan.data?.parts ?? []
	const chosen = choice ?? Object.fromEntries(pairings.map((p) => [p.itemKey, p.serviceId ?? '']))
	const go = useMutation({
		mutationFn: async () => {
			await step(ws, m.id, 'attach', { pairings: chosen })
			return step(ws, m.id, 'copy')
		},
		onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] }),
	})
	const pairable = pairings.filter((p) => parts.some((x) => fits(x, p.itemKind)))
	// Schedules and variables have lines of their own (#440).
	const own = (p: Pairing) => p.itemKind === 'schedule' || p.itemKind === 'variable'
	const behind = pairings.filter((p) => !own(p) && !parts.some((x) => fits(x, p.itemKind)))
	const schedules = pairings.filter((p) => p.itemKind === 'schedule')
	const missing = plan.data?.missingVariables ?? []
	return (
		<Block
			title="Match the databases"
			lead={`Choose which part of ${m.projectName} each Dokploy item fills. What fills nothing stays on Dokploy, untouched.`}
			match="stage"
		>
			<div className="mt-4 grid gap-4">
				{plan.isPending && <p className="text-ink-2">Reading the Dokploy project…</p>}
				<FormError>{plan.error?.message}</FormError>
				<FormError>{go.error?.message}</FormError>
				<ul className="grid gap-4" aria-label="Pairings">
					{pairable.map((p) => (
						<li key={p.itemKey} className="grid gap-1.75">
							<span className="text-more break-words">
								<b className="font-name">{p.itemName}</b>
								<span className="text-ink-3"> · {p.itemKind}</span>
							</span>
							<select
								aria-label={`What ${p.itemName} fills`}
								className={PICK}
								value={chosen[p.itemKey] ?? ''}
								onChange={(e) => setChoice({ ...chosen, [p.itemKey]: e.target.value })}
							>
								<option value="">Nothing: leave it on Dokploy</option>
								{parts
									.filter((x) => fits(x, p.itemKind))
									.map((x) => (
										<option key={x.serviceId} value={x.serviceId}>
											Fills {x.name}
										</option>
									))}
							</select>
						</li>
					))}
				</ul>
				{pairable.some((p) => p.itemKind === 'application' && !chosen[p.itemKey]) && (
					<p className="text-note text-warn-ink">
						A Dokploy app left behind keeps running on Dokploy against Dokploy's own databases, which stop at
						the switch.
					</p>
				)}
				{behind.length > 0 && (
					<p className="text-note break-words text-ink-3">
						Stays behind on Dokploy: {behind.map((p) => p.itemName).join(', ')}.
					</p>
				)}
				{missing.length > 0 && (
					<p className="text-note break-words text-ink-2">
						Variables only Dokploy has: <span className="font-mono">{missing.join(', ')}</span>. Their values
						are not copied: set the ones the app needs in its Variables before the switch.
					</p>
				)}
				{schedules.length > 0 && (
					<ul className="grid gap-1 text-note break-words" aria-label="Dokploy's schedules">
						{schedules.map((p) => {
							const app = switchedApp(p, pairings, chosen)
							return (
								<li key={p.itemKey} className={app ? 'text-warn-ink' : 'text-ink-3'}>
									<b className="font-medium">{p.itemName}</b>:{' '}
									{app ? scheduleFails(app) : SCHEDULE_KEEPS_RUNNING}
								</li>
							)
						})}
					</ul>
				)}
			</div>
			<Bar>
				<Button disabled={go.isPending || plan.isPending} onClick={() => go.mutate()}>
					<Glyph name="copy" size="sm" />
					Copy and compare
				</Button>
			</Bar>
		</Block>
	)
}

function MakeReport({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const go = useMutation({
		mutationFn: async () => {
			await step(ws, m.id, 'build')
			return step(ws, m.id, 'copy')
		},
		onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] }),
	})
	return (
		<Block
			title={`${m.items.length} ${m.items.length === 1 ? 'thing' : 'things'} found`}
			lead={`Read the source report below. Then ${m.projectName} is made here and its data copied, while it keeps running on Dokploy.`}
			match="stage"
		>
			<ul className="mt-4 flex flex-wrap gap-2 text-more text-ink-2">
				{GRADES.map((g) => (
					<li key={g.grade} className="rounded-7 bg-fill px-2.25 py-0.75">
						{`${g.word} ${m.items.filter((i) => i.grade === g.grade).length}`}
					</li>
				))}
			</ul>
			<Bar>
				<Button disabled={go.isPending} onClick={() => go.mutate()}>
					<Glyph name="copy" size="sm" />
					Make {m.projectName} and copy
				</Button>
			</Bar>
			<FormError>{go.error?.message}</FormError>
		</Block>
	)
}
