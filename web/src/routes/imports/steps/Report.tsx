// Step 2: the report, before anything moves. Each Dokploy item, what it
// becomes, and one of four grades with its note. The report is kept after
// the move, to read or download.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { type AppPart, type Grade, type Move, type Pairing, reportURL, step } from '@/api/imports'
import { Panel, SimpleTable } from '@/components/kit'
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
		<Panel title={`${m.projectName} is paired with Dokploy`} note="Step 2 of 5">
			<div className="flex flex-wrap items-center gap-3 text-[13.5px]">
				<p className="flex-1 text-ink-2">
					The copy has not started. It copies while the app keeps running on Dokploy.
				</p>
				<Button disabled={go.isPending} onClick={() => go.mutate()}>
					Copy
				</Button>
			</div>
			{go.error && <p className="pt-2 text-[13px] text-destructive">{go.error.message}</p>}
		</Panel>
	)
}

/** A part can hold an item of its kind: a database of the same engine, or an app part for an application. */
const fits = (part: AppPart, kind: string) =>
	kind === 'application' ? part.kind === 'app' : part.kind === 'database' && part.engine === kind

/** Step 2 of a move into an app: pair Dokploy's items with the app's parts, then copy. */
function IntoReport({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const plan = useQuery({
		queryKey: ['imports', ws, m.id, 'pairings'],
		queryFn: () => step(ws, m.id, 'plan') as Promise<{ parts?: AppPart[]; pairings?: Pairing[] }>,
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
	const behind = pairings.filter((p) => !parts.some((x) => fits(x, p.itemKind)))
	return (
		<Panel
			title={`Pair ${m.projectName}'s parts with Dokploy`}
			note="Step 2 of 5"
			hint="Each part of the app is filled from the Dokploy item it is paired with. What is not paired stays behind on Dokploy, untouched."
			foot={
				<div className="flex w-full flex-wrap items-center justify-end gap-2">
					<Button disabled={go.isPending || plan.isPending} onClick={() => go.mutate()}>
						Use these and copy
					</Button>
				</div>
			}
		>
			{plan.isPending && <p className="text-[13px] text-ink-2">Reading the Dokploy project…</p>}
			{plan.error && <p className="text-[13px] text-destructive">{plan.error.message}</p>}
			{go.error && <p className="pb-2 text-[13px] text-destructive">{go.error.message}</p>}
			<ul className="grid gap-2 text-[13.5px]" aria-label="Pairings">
				{pairable.map((p) => (
					<li key={p.itemKey} className="flex flex-wrap items-center gap-3">
						<span className="min-w-48">
							<b className="font-medium">{p.itemName}</b>
							<span className="text-ink-3"> · {p.itemKind}</span>
						</span>
						<span className="text-ink-3">fills</span>
						<select
							aria-label={`What ${p.itemName} fills`}
							className="h-8 rounded-md border bg-transparent px-2"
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
				<p className="mt-3 text-[12.5px] text-warn-ink">
					A Dokploy app left behind keeps running on Dokploy against Dokploy's own databases, which stop at
					the switch.
				</p>
			)}
			{behind.length > 0 && (
				<p className="mt-3 text-[12.5px] text-ink-3">
					Stays behind on Dokploy: {behind.map((p) => p.itemName).join(', ')}.
				</p>
			)}
		</Panel>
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
		<Panel
			title={`${m.projectName}: ${m.items.length} things found`}
			note="Step 2 of 5"
			foot={
				<div className="flex w-full flex-wrap items-center justify-between gap-2">
					<a className="underline" href={reportURL(ws, m.id)}>
						Download the report
					</a>
					<Button disabled={go.isPending} onClick={() => go.mutate()}>
						Make {m.projectName} and copy
					</Button>
				</div>
			}
			pad={false}
		>
			<div className="flex flex-wrap gap-3 px-4 py-3 text-[13px]">
				{GRADES.map((g) => (
					<span key={g.grade}>{`${g.word} ${m.items.filter((i) => i.grade === g.grade).length}`}</span>
				))}
			</div>
			{go.error && <p className="px-4 pb-2 text-[13px] text-destructive">{go.error.message}</p>}
			<SimpleTable
				rows={rows}
				rowKey={(i) => i.id}
				cols={[
					{
						id: 'what',
						h: 'In Dokploy',
						cell: (i) => (
							<span>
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
					{ id: 'note', h: 'Note', cell: (i) => i.note },
				]}
			/>
		</Panel>
	)
}
