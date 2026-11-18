// Step 1, continued: for each Dokploy server the project uses, the one line
// to run on it as root (a key only the target server can use, for this move
// only) and the line that removes it; then the server's identity as the
// target server saw it, to confirm before anything is read.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { confirmHost, type Move, type MoveHost, readHostKey, step } from '@/api/imports'
import { Panel } from '@/components/kit'
import { Button } from '@/components/ui/button'
import { copy } from '@/routes/servers/AddServerDialog'

export function Hosts({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const refresh = () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] })
	const plan = useMutation({ mutationFn: () => step(ws, m.id, 'plan'), onSuccess: refresh })
	const all = m.hosts.every((h) => h.confirmedAt)
	return (
		<Panel title="Let your server copy from Dokploy" note="Step 1 of 5">
			<div className="space-y-5">
				{m.hosts.map((h) => (
					<Host key={h.serverId} ws={ws} m={m} h={h} onDone={refresh} />
				))}
				{all && (
					<div>
						<Button disabled={plan.isPending} onClick={() => plan.mutate()}>
							Look at what is there
						</Button>
						{plan.error && <p className="mt-2 text-[13px] text-destructive">{plan.error.message}</p>}
					</div>
				)}
			</div>
		</Panel>
	)
}

function Host({ ws, m, h, onDone }: { ws: string; m: Move; h: MoveHost; onDone: () => void }) {
	const [seen, setSeen] = useState(h.fingerprint)
	const [notIt, setNotIt] = useState(false)
	const read = useMutation({
		mutationFn: () => readHostKey(ws, m.id, h.serverId),
		onSuccess: (r) => setSeen(r.fingerprint),
	})
	const yes = useMutation({
		mutationFn: () => confirmHost(ws, m.id, h.serverId, seen ?? ''),
		onSuccess: onDone,
	})
	return (
		<section className="space-y-2 text-[13px]">
			<h3 className="font-medium">
				{h.name} <span className="font-normal text-ink-3">({h.address})</span>
			</h3>
			{h.addLine && (
				<>
					<p>Run once, as root, on {h.name}:</p>
					<div className="flex items-start gap-2">
						<code className="block flex-1 rounded-md bg-muted px-3 py-2 font-mono text-[12px] break-all">
							{h.addLine}
						</code>
						<Button
							variant="outline"
							size="sm"
							aria-label={`Copy the line for ${h.name}`}
							onClick={() => copy(h.addLine ?? '')}
						>
							Copy
						</Button>
					</div>
				</>
			)}
			<p className="text-ink-3">
				A key only your server can use, for this move only. Nothing is installed. Stackstead removes the line
				when you finish; to remove it yourself: <code className="font-mono">{h.removeLine}</code>
			</p>
			{h.confirmedAt ? (
				<p>Identity confirmed: {h.fingerprint}</p>
			) : seen ? (
				<div className="space-y-2 rounded-md border p-3">
					<p className="font-medium">Is this {h.name}?</p>
					<p className="font-mono">{seen}</p>
					<p className="text-ink-3">
						The identity your server saw. To compare, run{' '}
						<code className="font-mono">ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</code> on {h.name}.
					</p>
					{notIt ? (
						<p className="text-destructive">
							Then do not go on: the line may be on the wrong server, or something answers in its place. Check
							the address, then check again.
						</p>
					) : (
						<div className="flex gap-2">
							<Button variant="outline" onClick={() => setNotIt(true)}>
								It is not
							</Button>
							<Button disabled={yes.isPending} onClick={() => yes.mutate()}>
								Yes, it is {h.name}
							</Button>
						</div>
					)}
					{yes.error && <p className="text-destructive">{yes.error.message}</p>}
				</div>
			) : (
				<div>
					<Button variant="outline" disabled={read.isPending} onClick={() => read.mutate()}>
						I added it: check {h.name}
					</Button>
					{read.error && <p className="mt-2 text-destructive">{read.error.message}</p>}
				</div>
			)}
		</section>
	)
}
