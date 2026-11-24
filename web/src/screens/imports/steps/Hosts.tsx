// Step 1, continued, v6: for each Dokploy server the project uses, the one
// line to run on it as root (a key only the target server can use, for this
// move only) and the line that removes it; then the server's identity as the
// target server saw it, to confirm before anything is read.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { confirmHost, type Move, type MoveHost, readHostKey, step } from '@/api/imports'
import { FormError } from '@/auth/layout'
import { copy } from '@/components/copy'
import { Section } from '@/components/section'
import { Button } from '@/components/ui/button'

export function Hosts({ ws, m }: { ws: string; m: Move }) {
	const qc = useQueryClient()
	const refresh = () => qc.invalidateQueries({ queryKey: ['imports', ws, m.id] })
	const plan = useMutation({ mutationFn: () => step(ws, m.id, 'plan'), onSuccess: refresh })
	const all = m.hosts.every((h) => h.confirmedAt)
	return (
		<Section
			title="Let your server copy from Dokploy"
			action={<span className="text-note text-ink-3">Step 1 of 5</span>}
		>
			<div className="grid gap-6">
				{m.hosts.map((h) => (
					<Host key={h.serverId} ws={ws} m={m} h={h} onDone={refresh} />
				))}
				{all && (
					<div className="grid justify-items-start gap-2">
						<Button disabled={plan.isPending} onClick={() => plan.mutate()}>
							Look at what is there
						</Button>
						<FormError>{plan.error?.message}</FormError>
					</div>
				)}
			</div>
		</Section>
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
		<section className="grid min-w-0 gap-2">
			<h3 className="font-semibold tracking-tight break-words">
				{h.name} <span className="font-normal text-ink-3">({h.address})</span>
			</h3>
			{h.addLine && (
				<>
					<p>Run once, as root, on {h.name}:</p>
					<div className="flex min-w-0 items-start gap-2">
						<code className="block min-w-0 flex-1 rounded-lg bg-sunken px-3 py-2 font-mono text-note break-all ring-1 ring-line">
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
			<p className="max-w-170 text-note text-ink-3">
				A key only your server can use, for this move only. Nothing is installed. Stackstead removes the line
				when you finish; to remove it yourself: <code className="font-mono break-all">{h.removeLine}</code>
			</p>
			{h.confirmedAt ? (
				<p className="break-all">Identity confirmed: {h.fingerprint}</p>
			) : seen ? (
				<div className="grid min-w-0 gap-2 rounded-2xl p-4 ring-1 ring-line">
					<p className="font-semibold">Is this {h.name}?</p>
					<p className="font-mono break-all">{seen}</p>
					<p className="text-note text-ink-3">
						The identity your server saw. To compare, run{' '}
						<code className="font-mono break-all">ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub</code> on{' '}
						{h.name}.
					</p>
					{notIt ? (
						<p className="text-err-ink">
							Then do not go on: the line may be on the wrong server, or something answers in its place. Check
							the address, then check again.
						</p>
					) : (
						<div className="flex flex-wrap gap-2">
							<Button variant="outline" onClick={() => setNotIt(true)}>
								It is not
							</Button>
							<Button disabled={yes.isPending} onClick={() => yes.mutate()}>
								Yes, it is {h.name}
							</Button>
						</div>
					)}
					<FormError>{yes.error?.message}</FormError>
				</div>
			) : (
				<div className="grid justify-items-start gap-2">
					<Button variant="outline" disabled={read.isPending} onClick={() => read.mutate()}>
						I added it: check {h.name}
					</Button>
					<FormError>{read.error?.message}</FormError>
				</div>
			)}
		</section>
	)
}
