// Step 2: the report, before anything moves. Each Dokploy item, what it
// becomes, and one of four grades with its note. The report is kept after
// the move, to read or download.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type Grade, type Move, reportURL, step } from '@/api/imports'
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
