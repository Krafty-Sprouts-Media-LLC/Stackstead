// An alert's fix in place (#850; redesign/v7 views/home.js problemHTML): the choice
// and the button right under the alert, doing the real change, on Alerts and Home.
// A part that ran out of memory: "Give it" a size from the ones its server has room
// for, then "Apply and restart". A build killed for memory: "Give builds 2 GB and
// retry" and "See the log". Each runs the same calls the settings pages make
// (applyFix), so who may do it and what Activity records are theirs. The alert says
// which fix it has; this draws it, or nothing when the person may not apply it.
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { RefreshCwIcon } from 'lucide-react'
import { Fragment, useState } from 'react'
import { toast } from 'sonner'
import { type Alert, applyFix, type AlertFix as Fix } from '@/api/alerts'
import type { Role } from '@/api/types'
import { Go } from '@/components/link'
import { Seg } from '@/components/seg'
import { Tag } from '@/components/tag'
import { Button, buttonVariants } from '@/components/ui/button'
import { mem } from '@/lib/format'
import { atLeast } from '@/workspace'

const MB = 1024 * 1024

/** The fix this person may apply to this alert, or null (they see the cause's link instead). A part's memory is a developer's to change, a server's build memory an admin's. */
export function fixOf(a: Alert, role: Role): Fix | null {
	const f = a.fix
	if (!f || a.state !== 'open') return null
	if (f.kind === 'memory') return atLeast(role, 'developer') ? f : null
	return atLeast(role, 'admin') ? f : null
}

/** The fix's controls: the size and Apply, or the one build button and the log link. */
export function AlertFix({ ws, alert, fix }: { ws: string; alert: Alert; fix: Fix }) {
	const qc = useQueryClient()
	const suggested = fix.sizes?.find((s) => s.suggested)?.mb ?? fix.sizes?.find((s) => !s.current)?.mb ?? 0
	const [pick, setPick] = useState(String(suggested))
	const apply = useMutation({
		mutationFn: () => applyFix(ws, fix, Number(pick)),
		onSuccess: () => {
			toast.success(
				fix.kind === 'memory'
					? `${fix.service} has ${mem(Number(pick) * MB)} and is restarting. Its data was not touched.`
					: `Builds on ${fix.server} have ${mem((fix.toMb ?? 0) * MB)}. ${fix.service} is building again.`,
			)
			void qc.invalidateQueries({ queryKey: ['alerts', ws] })
			void qc.invalidateQueries({ queryKey: ['deployments', ws] })
		},
		onError: (e) => toast.error(e.message),
	})
	if (fix.kind === 'memory') {
		const sizes = fix.sizes ?? []
		return (
			<>
				<span className="text-note text-ink-3">Give it</span>
				<Seg
					small
					tint
					label={`Memory for ${fix.service}`}
					value={pick}
					current={String(sizes.find((s) => s.current)?.mb ?? '')}
					options={sizes.map((s) => [
						String(s.mb),
						<Fragment key={s.mb}>
							{mem(s.mb * MB)}
							{s.suggested && (
								<Tag className="ml-0.5 h-4.25 bg-brand-soft text-pick-tag text-brand">suggested</Tag>
							)}
						</Fragment>,
					])}
					onChange={setPick}
				/>
				<Button size="sm" disabled={apply.isPending || !Number(pick)} onClick={() => apply.mutate()}>
					Apply and restart
				</Button>
			</>
		)
	}
	return (
		<>
			<Button size="sm" disabled={apply.isPending} onClick={() => apply.mutate()}>
				<RefreshCwIcon data-icon="inline-start" aria-hidden="true" />
				Give builds {mem((fix.toMb ?? 0) * MB)} and retry
			</Button>
			{alert.link && (
				<Go href={alert.link} className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
					See the log
				</Go>
			)}
		</>
	)
}
