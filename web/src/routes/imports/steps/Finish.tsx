// Step 5 (redesign/v10-refresh migrations.js): letting Dokploy go. Your server removes its key line from each
// Dokploy server, the keys are deleted, and Dokploy is yours to shut down;
// Stackstead never deletes anything there. The report stays in Activity. A
// line that could not be removed is shown with the command that removes it.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { type Move, type MoveHost, step } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { Glyph } from '@/components/glyph'
import { StateBadge } from '@/components/panel'
import { Button } from '@/components/ui/button'
import { Bar, Block } from '../pieces'

export function Finish({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const [left, setLeft] = useState<MoveHost[] | null>(null)
	const done = useMutation({
		mutationFn: () => step(ws, m.id, 'finish'),
		onSuccess: (r) => {
			setLeft((r.hosts as MoveHost[] | undefined) ?? [])
			qc.invalidateQueries({ queryKey: ['imports', ws, m.id] })
		},
	})
	const finished = m.state === 'finished' || left !== null
	return finished ? (
		<Block
			title={`${m.projectName} has moved`}
			badge={<StateBadge tone="ok">Finished</StateBadge>}
			match="stage"
		>
			<div className="mt-2 grid gap-2 text-ink-2">
				<p>Removed: the SSH line where it could be, the move's keys, and the Dokploy API key.</p>
				{(left ?? []).map((h) => (
					<p key={h.serverId} className="min-w-0 text-warn-ink">
						Still on {h.name}: remove the line yourself with{' '}
						<code className="font-mono text-note break-all">{h.removeLine}</code>
					</p>
				))}
				<p>
					Left as it is: Dokploy and everything on its servers, with the switched services stopped. Shut it
					down when you are sure.
				</p>
			</div>
		</Block>
	) : (
		<Block
			title="Ready to finish"
			badge={<StateBadge tone="run">Finish</StateBadge>}
			lead="Every service is switched or left behind. Finishing removes the SSH line from each Dokploy server and deletes the move's keys and the Dokploy API key. Dokploy itself is left as it is."
			match="stage"
		>
			<Bar>
				<Button disabled={done.isPending} onClick={() => done.mutate()}>
					<Glyph name="check" size="sm" />
					Finish the move
				</Button>
			</Bar>
			<FormError>{done.error?.message}</FormError>
		</Block>
	)
}
