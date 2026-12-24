// A part's output, v6: live, the last 500 lines first, then new ones as they
// happen, over Server-Sent Events; or a search of the output its server keeps
// (Search). Every line is masked on the control server. Viewers cannot read
// output; the page does not offer this tab to them. Phase 8 rest: Every part
// searches the whole app (ProjectLogSearch) with matches over time and counts.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Go } from '@/components/link'
import {
	deploymentQuery,
	deploymentsQuery,
	type LogLine,
	useEventStream,
	wsPath,
} from '@/routes/services/queries'
import { useCurrentWorkspace } from '@/workspace'

const KEEP = 2000

/** Follows a part's output; returns the lines so far and the stream's state. */
export function useServiceLogs(ws: string, serviceId: string, on = true) {
	const [lines, setLines] = useState<LogLine[]>([])
	const state = useEventStream(
		on ? `${wsPath(ws)}/services/${serviceId}/logs/stream` : null,
		['line'],
		(_, data) =>
			setLines((l) => {
				const next = [...l, data as LogLine]
				return next.length > KEEP ? next.slice(-KEEP) : next
			}),
	)
	return { lines, state }
}

/**
 * The lines a failed copy wrote before its deploy stopped it, from the deploy's
 * log (the deploy writes them under "The last lines <name> wrote:", then the
 * log goes on with a time at the start of each line). Exported for its test.
 */
export function failedCopyOutput(log: string, name: string): string[] {
	const out: string[] = []
	let on = false
	for (const line of log.split('\n')) {
		if (on) {
			if (/^\d{2}:\d{2}:\d{2} {2}/.test(line)) break
			out.push(line)
		} else if (line.includes(`The last lines ${name} wrote:`)) on = true
	}
	return out.filter((l, i) => l.trim() !== '' || i < out.length - 1)
}

/**
 * What a part that never ran has to show: the output of the copy that failed
 * its deploy, kept with that deploy, since the copy is gone (#896).
 */
export function FailedDeployOutput({ s }: { s: { id: string; name: string } }) {
	const w = useCurrentWorkspace()
	const list = useQuery(deploymentsQuery(w.id, s.id))
	const failed = list.data?.find((d) => d.status === 'failed')
	const detail = useQuery({ ...deploymentQuery(w.id, failed?.id ?? ''), enabled: !!failed })
	const lines = detail.data ? failedCopyOutput(detail.data.log, s.name) : []
	if (!failed || lines.length === 0) return null
	return (
		<div className="mb-3">
			<p className="mb-1.5 text-ui">
				<b>From the failed deploy.</b> {s.name} never ran. This is what it wrote before the deploy stopped it
				(<Go href={`/${w.id}/deployments/${failed.id}`}>open the deploy</Go>).
			</p>
			<pre className="max-h-80 overflow-auto rounded-lg bg-term px-3 py-2.5 font-mono text-note break-words whitespace-pre-wrap text-term-err">
				{lines.join('\n')}
			</pre>
		</div>
	)
}
