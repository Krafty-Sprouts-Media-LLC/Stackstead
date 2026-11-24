// Step 5, v6: letting Dokploy go. Your server removes its key line from each
// Dokploy server, the keys are deleted, and Dokploy is yours to shut down;
// Stackstead never deletes anything there. The report stays in Activity. A
// line that could not be removed is shown with the command that removes it.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { type Move, type MoveHost, step } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'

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
	return (
		<Section
			title={finished ? `${m.projectName} has moved` : 'Letting Dokploy go'}
			action={<span className="text-note text-ink-3">Step 5 of 5</span>}
		>
			<div className="grid max-w-170 gap-2">
				{finished ? (
					<>
						<p>Removed: the SSH line where it could be, the move's keys, and the Dokploy API key.</p>
						{(left ?? []).map((h) => (
							<p key={h.serverId} className="min-w-0">
								Still on {h.name}: remove the line yourself with{' '}
								<code className="font-mono text-note break-all">{h.removeLine}</code>
							</p>
						))}
						<p>
							Left as it is: Dokploy and everything on its servers, with the switched services stopped. Shut
							it down when you are sure.
						</p>
						<p className="text-ink-2">Kept: the move's report, in Activity.</p>
					</>
				) : (
					<>
						<p>Every service is switched or left behind.</p>
						<p className="text-ink-3">
							Finishing removes the SSH line from each Dokploy server and deletes the move's keys and the
							Dokploy API key. Dokploy itself is left as it is.
						</p>
						<div className="mt-1 flex gap-2">
							<Button disabled={done.isPending} onClick={() => done.mutate()}>
								Finish the move
							</Button>
						</div>
						<FormError>{done.error?.message}</FormError>
					</>
				)}
			</div>
		</Section>
	)
}
