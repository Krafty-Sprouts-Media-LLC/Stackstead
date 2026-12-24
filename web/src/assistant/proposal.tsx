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
import { Confirm } from '@/components/confirm'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { Button, buttonVariants } from '@/components/ui/button'
import { mem, when } from '@/lib/format'
import { useCurrentWorkspace } from '@/workspace'

const MB = 1024 * 1024

/** What the change is, in words: the part, and for memory the size it has and the size it would get. */
export function proposalTitle(p: Proposal): string {
	if (p.kind === 'restart') return `Restart ${p.service}`
	if (p.kind === 'rollback')
		return `Roll ${p.project} back to the deploy of ${p.deployAt ? when(p.deployAt) : 'before'}${p.deployTag ? ` (${p.deployTag})` : ''}`
	const to = mem((p.memoryMb ?? 0) * MB)
	const from = p.currentMb ? `from ${mem(p.currentMb * MB)} ` : ''
	return `Give ${p.service}'s memory ${from}to ${to}, then deploy it`
}

/** "up from 512 MB" or "down from 2 GB", or nothing when the size is not changing. */
function change(p: Proposal): string {
	const cur = p.currentMb ?? 0
	const to = p.memoryMb ?? 0
	if (!cur || cur === to) return ''
	return ` (${to > cur ? 'up' : 'down'} from ${mem(cur * MB)})`
}

/** What a list of waiting changes is, for telling whether it is the one the person was shown. */
const sig = (list: StagedChange[]) =>
	list
		.map((c) => `${c.id}:${c.change}:${c.target}`)
		.sort()
		.join('|')

const waitingLine = (c: StagedChange) => `${c.serviceName ?? 'Shared variables'}: ${c.target} ${c.change}`

/**
 * A roll back the assistant suggests. It applies nothing: its button goes to
 * the app's Deployments tab with the Roll back question open on that deploy,
 * where the person decides as they would from the list.
 */
function RollbackCard({ p, conversationId }: { p: Proposal; conversationId?: string }) {
	const ws = useCurrentWorkspace().id
	const [state, setState] = useState<'' | 'applied' | 'declined'>(p.state ?? '')
	if (state === 'declined') return <p className="text-note text-ink-3">Turned down: {proposalTitle(p)}.</p>
	const where = `${p.project}, ${p.environment}`
	const href = `/${ws}/apps/${p.projectId}/deployments?env=${encodeURIComponent(p.environment)}&roll=${p.deployId}`
	return (
		<fieldset
			className="m-0 grid min-w-0 gap-2 rounded-lg border px-3.5 py-3 text-ui"
			aria-label="Suggested change"
		>
			<b className="font-semibold">{proposalTitle(p)}</b>
			<p className="text-note text-ink-2">
				{p.outside ? `Not the page you are on: this app is ${where}.` : `In ${where}.`}
			</p>
			{p.why && <p className="text-note text-ink-3">The assistant&rsquo;s reason: {p.why}</p>}
			<p className="text-note text-ink-3">Nothing has changed. You decide on the Deployments tab.</p>
			<div className="flex gap-2">
				<Go href={href} className={buttonVariants({ size: 'sm' })}>
					Review the roll back
				</Go>
				<Button
					size="sm"
					variant="ghost"
					onClick={() => {
						setState('declined')
						if (conversationId)
							void setProposalState(ws, conversationId, p.callId, '', 'declined').catch(() => {})
					}}
				>
					Not now
				</Button>
			</div>
		</fieldset>
	)
}

export function ProposalCard(props: { p: Proposal; conversationId?: string }) {
	if (props.p.kind === 'rollback') return <RollbackCard {...props} />
	return <ChangeCard {...props} />
}

function ChangeCard({ p, conversationId }: { p: Proposal; conversationId?: string }) {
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
	/** The part's state and every change waiting on it, read fresh, never from the cache: what is shown is what a deploy would take live. */
	const read = async () => {
		const svc = await qc.fetchQuery({ ...serviceQuery(ws, p.serviceId), staleTime: 0 })
		const waiting = memory
			? (await qc.fetchQuery({ ...stagedQuery(ws, svc.environmentId), staleTime: 0 })).filter(
					(c) => c.serviceId === p.serviceId || c.serviceId === null,
				)
			: []
		return { running: svc.status === 'running', waiting }
	}
	const open = async () => {
		setLooking(true)
		try {
			const now = await read()
			setScope('all')
			setAsk(now)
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
		if (ask && memory) {
			// What waits may have changed since the box opened: if so, show it again and ask again.
			const now = await read()
			if (sig(now.waiting) !== sig(ask.waiting)) {
				setAsk(now)
				throw new Error(`What is waiting on ${p.service} changed. Check the list and apply again.`)
			}
		}
		// Recorded as applied only once the first write has succeeded: a failed one leaves the card open, an applied one is never reopened.
		const record = async () => {
			try {
				if (conversationId) await setProposalState(ws, conversationId, p.callId, '', 'applied')
			} catch (e) {
				toast.error(e instanceof Error ? e.message : 'Could not record that.')
			}
			setState('applied')
		}
		try {
			await applyProposal(ws, p, scope === 'all', record)
			toast.success(
				!memory
					? `${p.service} is restarting.`
					: scope === 'all'
						? `${p.service} has ${mem((p.memoryMb ?? 0) * MB)} and is deploying. Its data was not touched.`
						: `${p.service}'s memory setting is saved and goes live with the next deploy.`,
			)
		} catch (e) {
			// Nothing was written: keep the box open with the reason. Otherwise it is said once and the card is applied.
			if (e instanceof ApplyError && !e.changed) throw e
			toast.error(e instanceof Error ? e.message : 'Something went wrong.')
		}
		void qc.invalidateQueries({ queryKey: ['staged', ws] })
		void qc.invalidateQueries({ queryKey: ['deployments', ws] })
	}
	const only = memory && scope === 'only'
	const dialogTitle = only
		? `Save ${p.service}'s memory as ${mem((p.memoryMb ?? 0) * MB)}; it goes live with the next deploy`
		: title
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
				<Confirm
					destructive={false}
					open
					onOpenChange={(o) => !o && setAsk(null)}
					title={dialogTitle}
					action={memory && scope === 'only' ? 'Save the memory' : memory ? 'Apply and deploy' : 'Restart'}
					onConfirm={apply}
					desc={
						<>
							<span className="block">
								{memory
									? only
										? `In ${where}. ${p.service} gets a limit of ${mem((p.memoryMb ?? 0) * MB)}${change(p)}. It is saved now and goes live with the next deploy; nothing restarts now. Its data is not touched.`
										: `In ${where}. ${p.service} gets a limit of ${mem((p.memoryMb ?? 0) * MB)}${change(p)}, and is deployed. ${ask.running ? 'It is down for a moment while it restarts. ' : ''}Its data is not touched.`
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
