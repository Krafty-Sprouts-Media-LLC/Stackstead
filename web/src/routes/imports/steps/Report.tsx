// Step 2, v6: the report, before anything moves. Each Dokploy item, what it
// becomes, and one of four grades with its note. The report is kept after
// the move, to read or download.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { type AppPart, type Grade, type Move, type Pairing, reportURL, step } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { MORE, Section } from '@/components/section'
import { Table } from '@/components/table'
import { Button } from '@/components/ui/button'

export const GRADES: { grade: Grade; word: string }[] = [
	{ grade: 'comes', word: 'Comes over' },
	{ grade: 'note', word: 'With a note' },
	{ grade: 'step', word: 'Data needs a step' },
	{ grade: 'stays', word: 'Stays behind' },
]

export const gradeWord = (g: Grade) => GRADES.find((x) => x.grade === g)?.word ?? g

const BECOMES: Record<string, string> = {
	app: 'An app',
	database: 'A managed database',
	compose: 'Services from its Compose file',
	scheduled: 'A scheduled service',
}

export function Report({ ws, m }: { ws: string; m: Move }) {
	if (m.intoProjectId && m.projectId) return <PairedCopy ws={ws} m={m} />
	if (m.intoProjectId) return <IntoReport ws={ws} m={m} />
	return <MakeReport ws={ws} m={m} />
}

/** A move already paired with its app whose copy did not start: copy, without reading the report again (that would wipe the pairings). */
function PairedCopy({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const go = useMutation({
		mutationFn: () => step(ws, m.id, 'copy'),
		onSuccess: () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] }),
	})
	return (
		<Section title={`${m.projectName} is paired with Dokploy`}>
			<div className="flex flex-wrap items-center gap-3">
				<p className="min-w-0 flex-1 text-ink-2">
					The copy has not started. It copies while the app keeps running on Dokploy.
				</p>
				<Button disabled={go.isPending} onClick={() => go.mutate()}>
					Copy
				</Button>
			</div>
			<div className="pt-2">
				<FormError>{go.error?.message}</FormError>
			</div>
		</Section>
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
		<Section
			title={`Pair ${m.projectName}'s parts with Dokploy`}
			note="Each part of the app is filled from the Dokploy item it is paired with. What is not paired stays behind on Dokploy, untouched."
		>
			<div className="grid gap-3">
				{plan.isPending && <p className="text-ink-2">Reading the Dokploy project…</p>}
				<FormError>{plan.error?.message}</FormError>
				<FormError>{go.error?.message}</FormError>
				<ul className="divide-y divide-line" aria-label="Pairings">
					{pairable.map((p) => (
						<li key={p.itemKey} className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5 py-2.5">
							<span className="min-w-0 break-all sm:min-w-48">
								<b className="font-medium">{p.itemName}</b>
								<span className="text-ink-3"> · {p.itemKind}</span>
							</span>
							<span className="text-ink-3">fills</span>
							<select
								aria-label={`What ${p.itemName} fills`}
								className="h-8 max-w-full rounded-lg border border-line bg-surface px-2 text-ui"
								value={chosen[p.itemKey] ?? ''}
								onChange={(e) => setChoice({ ...chosen, [p.itemKey]: e.target.value })}
							>
								<option value="">Nothing: leave it behind</option>
								{parts
									.filter((x) => fits(x, p.itemKind))
									.map((x) => (
										<option key={x.serviceId} value={x.serviceId}>
											{x.name}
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
				<div className="flex flex-wrap items-center justify-end gap-2 pt-1">
					<Button disabled={go.isPending || plan.isPending} onClick={() => go.mutate()}>
						Use these and copy
					</Button>
				</div>
			</div>
		</Section>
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
	const rows = [...m.items].sort(
		(a, b) => GRADES.findIndex((g) => g.grade === a.grade) - GRADES.findIndex((g) => g.grade === b.grade),
	)
	return (
		<Section title={`${m.projectName}: ${m.items.length} things found`}>
			<div className="grid gap-3">
				<div className="flex flex-wrap gap-x-4 gap-y-1 text-ink-2">
					{GRADES.map((g) => (
						<span key={g.grade}>{`${g.word} ${m.items.filter((i) => i.grade === g.grade).length}`}</span>
					))}
				</div>
				<FormError>{go.error?.message}</FormError>
				<Table
					rows={rows}
					rowKey={(i) => i.id}
					empty="Nothing here yet."
					cols={[
						{
							id: 'what',
							h: 'In Dokploy',
							cell: (i) => (
								<span className="break-all">
									<b className="font-medium">{i.name}</b> <span className="text-ink-3">{i.kind}</span>
								</span>
							),
						},
						{
							id: 'becomes',
							h: 'Becomes',
							cell: (i) =>
								i.grade === 'stays' ? 'Left behind' : (BECOMES[i.becomes] ?? 'Copied with its service'),
						},
						{ id: 'grade', h: 'Grade', cell: (i) => gradeWord(i.grade) },
						{ id: 'note', h: 'Note', cell: (i) => <span className="text-ink-2">{i.note}</span> },
					]}
				/>
				<div className="flex flex-wrap items-center justify-between gap-2 pt-1">
					<a className={MORE} href={reportURL(ws, m.id)}>
						Download the report
					</a>
					<Button disabled={go.isPending} onClick={() => go.mutate()}>
						Make {m.projectName} and copy
					</Button>
				</div>
			</div>
		</Section>
	)
}
