// An alert's fix in place (#850; the v7 drawing views/home.js problemHTML): the choice
// and the button right under the alert, doing the real change, on Alerts and Home.
// A part that ran out of memory: "Give it" a size from the ones its server has room
// for, then "Apply and restart". A build killed for memory: "Give builds 2 GB and
// retry" and "See the log". Each runs the same calls the settings pages make
// (applyFix), so who may do it and what Activity records are theirs. The alert says
// which fix it has; this draws it, or nothing when the person may not apply it.
import { useQueryClient } from '@tanstack/react-query'
import { RefreshCwIcon } from 'lucide-react'
import { Fragment, useState } from 'react'
import { toast } from 'sonner'
import { type Alert, applyFix, type AlertFix as Fix, FixError } from '@/api/alerts'
import { type StagedChange, serviceQuery, stagedQuery } from '@/api/apps'
import type { Role } from '@/api/types'
import { Confirm } from '@/components/confirm'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { mem } from '@/lib/format'
import { atLeast } from '@/workspace'

const MB = 1024 * 1024

/** The fix this person may apply to this alert, or null (they see the cause's link instead). An app part's memory is a developer's to change; a database's, and a server's build memory, an admin's. */
export function fixOf(a: Alert, role: Role): Fix | null {
	const f = a.fix
	if (!f || a.state !== 'open') return null
	if (f.kind === 'memory' && !f.database) return atLeast(role, 'developer') ? f : null
	return atLeast(role, 'admin') ? f : null
}

const waitingLine = (c: StagedChange) => `${c.serviceName ?? 'Shared variables'}: ${c.target} ${c.change}`

/** The fix's controls: the size and Apply, or the one build button and the log link. Each asks first and says what will change. */
export function AlertFix({ ws, alert, fix }: { ws: string; alert: Alert; fix: Fix }) {
	const qc = useQueryClient()
	const suggested = fix.sizes?.find((s) => s.suggested)?.mb ?? fix.sizes?.find((s) => !s.current)?.mb ?? 0
	const [pick, setPick] = useState(String(suggested))
	const [looking, setLooking] = useState(false)
	// What the question box shows: the part's state and every change already waiting on it, read when Apply is pressed.
	const [ask, setAsk] = useState<{ running: boolean; waiting: StagedChange[] } | null>(null)
	const [scope, setScope] = useState<'all' | 'only'>('all')
	const memory = fix.kind === 'memory'
	const size = memory ? Number(pick) : (fix.toMb ?? 0)

	const open = async () => {
		setLooking(true)
		try {
			// Read fresh, never from the cache: what is shown is what a deploy would take live.
			const svc = await qc.fetchQuery({ ...serviceQuery(ws, fix.serviceId), staleTime: 0 })
			// A database's memory applies by itself: nothing else waiting goes live with it.
			const waiting = fix.database
				? []
				: (await qc.fetchQuery({ ...stagedQuery(ws, svc.environmentId), staleTime: 0 })).filter(
						(c) => c.serviceId === fix.serviceId || c.serviceId === null,
					)
			setScope('all')
			setAsk({ running: svc.status === 'running', waiting })
		} catch {
			// Nothing is applied that could not be shown first.
			toast.error(`Could not check what is waiting on ${fix.service}. Nothing was changed.`)
		} finally {
			setLooking(false)
		}
	}

	const apply = async () => {
		try {
			await applyFix(ws, fix, size, scope === 'all')
			toast.success(
				memory
					? scope === 'all'
						? `${fix.service} has ${mem(size * MB)} and is restarting. Its data was not touched.`
						: `${fix.service} will have ${mem(size * MB)} with the next deploy.`
					: scope === 'all'
						? `Builds on ${fix.server} have ${mem(size * MB)}. ${fix.service} is building again.`
						: `Builds on ${fix.server} have ${mem(size * MB)}. ${fix.service} uses it with the next deploy.`,
			)
		} catch (e) {
			// Changed, deploy failed: said once and the box closes (pressing Apply again would not help).
			// Nothing changed: the box stays open with the reason.
			if (e instanceof FixError && !e.changed) throw e
			toast.error(e instanceof Error ? e.message : 'Something went wrong.')
		}
		void qc.invalidateQueries({ queryKey: ['alerts', ws] })
		void qc.invalidateQueries({ queryKey: ['deployments', ws] })
		void qc.invalidateQueries({ queryKey: ['staged', ws] })
	}

	const others = ask?.waiting ?? []
	const title = memory
		? `Give ${fix.service} ${mem(size * MB)} and restart it`
		: `Give builds ${mem(size * MB)} and retry`
	const question = ask && (
		<Confirm
			destructive={false}
			open
			onOpenChange={(o) => !o && setAsk(null)}
			title={title}
			action={scope === 'all' ? (memory ? 'Apply and restart' : 'Apply and retry') : 'Apply'}
			onConfirm={apply}
			desc={
				<>
					<span className="block">
						{memory
							? `${fix.service} gets a limit of ${mem(size * MB)}. ${ask.running ? 'It is down for a moment while it restarts. ' : ''}Its data is not touched.`
							: `Builds on ${fix.server} get ${mem(size * MB)}, for every app that builds there. ${fix.service} then builds again.`}
					</span>
					{others.length > 0 && (
						<span className="mt-3 block">
							<span className="block">
								{others.length === 1 ? 'One other change is' : `${others.length} other changes are`} already
								waiting on {fix.service}:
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
										['only', memory ? 'Only the memory change' : 'Only the build memory'],
									]}
									onChange={setScope}
								/>
							</span>
							{scope === 'only' && (
								<span className="mt-2 block">
									The rest stays waiting. {memory ? 'The memory' : 'The build memory'} goes live with the next
									deploy.
								</span>
							)}
						</span>
					)}
				</>
			}
		/>
	)
	if (memory) {
		const sizes = fix.sizes ?? []
		return (
			<>
				<span className="text-note text-ink-3">Give it</span>
				<Seg
					small
					tint
					fit
					label={`Memory for ${fix.service}`}
					value={pick}
					current={String(sizes.find((s) => s.current)?.mb ?? '')}
					options={sizes.map((s) => [
						String(s.mb),
						<Fragment key={s.mb}>
							{mem(s.mb * MB)}
							{s.suggested && (
								<Tag mini brand>
									suggested
								</Tag>
							)}
						</Fragment>,
					])}
					onChange={setPick}
				/>
				<Button size="sm" disabled={looking || !Number(pick)} onClick={open}>
					Apply and restart
				</Button>
				{question}
			</>
		)
	}
	return (
		<>
			<Button size="sm" disabled={looking} onClick={open}>
				<RefreshCwIcon data-icon="inline-start" aria-hidden="true" />
				Give builds {mem((fix.toMb ?? 0) * MB)} and retry
			</Button>
			{alert.link && (
				<Go href={alert.link} className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
					See the log
				</Go>
			)}
			{question}
		</>
	)
}
