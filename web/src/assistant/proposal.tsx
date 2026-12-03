// A change the assistant suggests, drawn under its answer. The assistant has
// changed nothing: Apply asks first (what changes, in which app and
// environment, and what else is already waiting on the part), then makes the
// same calls the settings pages make, as the person, so their role checks and
// Activity records apply. What became of the card is recorded on the server
// with the stored receipt, so an old card cannot be applied again.
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'
import { type StagedChange, serviceQuery, stagedQuery } from '@/api/apps'
import { ApplyError, applyProposal, type Proposal, setProposalState } from '@/api/assistant'
import { Confirm7 } from '@/components/confirm7'
import { Seg } from '@/components/seg'
import { Button } from '@/components/ui/button'
import { mem } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'

const MB = 1024 * 1024

/** What the change is, in words: the part, and for memory the size it has and the size it would get. */
export function proposalTitle(p: Proposal): string {
	if (p.kind === 'restart') return `Restart ${p.service}`
	const to = mem((p.memoryMb ?? 0) * MB)
	const from = p.currentMb ? `from ${mem(p.currentMb * MB)} ` : ''
	return `Give ${p.service}'s memory ${from}to ${to}, then deploy it`
}

const waitingLine = (c: StagedChange) => `${c.serviceName ?? 'Shared variables'}: ${c.target} ${c.change}`

export function ProposalCard({ p, conversationId }: { p: Proposal; conversationId?: string }) {
	const ws = useCurrentWorkspace().id
	const qc = useQueryClient()
	const [state, setState] = useState<'' | 'applied' | 'declined'>(p.state ?? '')
	const [looking, setLooking] = useState(false)
	const [ask, setAsk] = useState<{ running: boolean; waiting: StagedChange[] } | null>(null)
	const [scope, setScope] = useState<'all' | 'only'>('all')
	const memory = p.kind === 'memory'
	const title = proposalTitle(p)

	if (state === 'declined') return <p className="text-note text-ink-3">Not applied: {title}.</p>
	if (state === 'applied') return <p className="text-note text-ink-2">Applied: {title}.</p>

	const where = `${p.project}, ${p.environment}`
	const open = async () => {
		setLooking(true)
		try {
			// Read fresh, never from the cache: what is shown is what a deploy would take live.
			const svc = await qc.fetchQuery({ ...serviceQuery(ws, p.serviceId), staleTime: 0 })
			const waiting = memory
				? (await qc.fetchQuery({ ...stagedQuery(ws, svc.environmentId), staleTime: 0 })).filter(
						(c) => c.serviceId === p.serviceId || c.serviceId === null,
					)
				: []
			setScope('all')
			setAsk({ running: svc.status === 'running', waiting })
		} catch {
			// Nothing is applied that could not be shown first.
			toast.error(`Could not check ${p.service}. Nothing was changed.`)
		} finally {
			setLooking(false)
		}
	}
	const decline = async () => {
		try {
			if (conversationId) await setProposalState(ws, conversationId, p.callId, '', 'declined')
			setState('declined')
		} catch (e) {
			toast.error(e instanceof Error ? e.message : 'Could not record that.')
		}
	}
	const apply = async () => {
		// Claim the card first: a second Apply, here or in another window, is refused.
		if (conversationId) await setProposalState(ws, conversationId, p.callId, '', 'applied')
		try {
			await applyProposal(ws, p, scope === 'all')
			toast.success(
				!memory
					? `${p.service} is restarting.`
					: scope === 'all'
						? `${p.service} has ${mem((p.memoryMb ?? 0) * MB)} and is deploying. Its data was not touched.`
						: `${p.service}'s memory setting is saved and goes live with the next deploy.`,
			)
		} catch (e) {
			if (e instanceof ApplyError && !e.changed) {
				// Nothing changed: give the card back, and keep the box open with the reason.
				if (conversationId)
					await setProposalState(ws, conversationId, p.callId, 'applied', '').catch(() => {})
				throw e
			}
			toast.error(e instanceof Error ? e.message : 'Something went wrong.')
		}
		setState('applied')
		void qc.invalidateQueries({ queryKey: ['staged', ws] })
		void qc.invalidateQueries({ queryKey: ['deployments', ws] })
	}
	const others = ask?.waiting ?? []
	return (
		<fieldset
			className="m-0 grid min-w-0 gap-2 rounded-lg border px-3.5 py-3 text-ui"
			aria-label="Suggested change"
		>
			<b className="font-semibold">{title}</b>
			<p className="text-note text-ink-2">
				{p.outside ? `Not the page you are on: this part is in ${where}.` : `In ${where}.`}
			</p>
			{p.why && <p className="text-note text-ink-3">The assistant&rsquo;s reason: {p.why}</p>}
			<p className="text-note text-ink-3">Nothing has changed yet.</p>
			<div className="flex gap-2">
				<Button size="sm" disabled={looking} onClick={open}>
					Apply
				</Button>
				<Button size="sm" variant="ghost" disabled={looking} onClick={decline}>
					Not now
				</Button>
			</div>
			{ask && (
				<Confirm7
					open
					onOpenChange={(o) => !o && setAsk(null)}
					title={title}
					action={memory && scope === 'only' ? 'Save the memory' : memory ? 'Apply and deploy' : 'Restart'}
					onConfirm={apply}
					desc={
						<>
							<span className="block">
								{memory
									? `In ${where}. ${p.service} gets a limit of ${mem((p.memoryMb ?? 0) * MB)}${p.currentMb ? `, up from ${mem(p.currentMb * MB)}` : ''}, and is deployed. ${ask.running ? 'It is down for a moment while it restarts. ' : ''}Its data is not touched.`
									: `In ${where}. ${p.service} restarts${ask.running ? ' and is down for a moment' : ''}.`}
							</span>
							{others.length > 0 && (
								<span className="mt-3 block">
									<span className="block">
										{others.length === 1 ? 'One other change is' : `${others.length} other changes are`}{' '}
										already waiting on {p.service}:
									</span>
									<ul className="mt-1 list-disc pl-5">
										{others.map((c) => (
											<li key={c.id}>{waitingLine(c)}</li>
										))}
									</ul>
									<span className="mt-3 block">
										<Seg
											small
											label="What to apply"
											value={scope}
											options={[
												['all', 'Deploy everything waiting'],
												['only', 'Only the memory change'],
											]}
											onChange={setScope}
										/>
									</span>
									{scope === 'only' && (
										<span className="mt-2 block">
											The rest stays waiting. The memory setting goes live with the next deploy.
										</span>
									)}
								</span>
							)}
						</>
					}
				/>
			)}
		</fieldset>
	)
}
