// A ClickHouse's own heavy logs (#2509): what it writes about itself, whose tidying takes memory its
// apps' questions need. New databases have them off; one from before turns them off here, with one
// restart at a moment the person picks. What they wrote is deleted only when the person ticks it.
import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { Service } from '@/api/apps'
import { api } from '@/api/client'
import { Confirm } from '@/components/confirm'
import { say } from '@/components/toast7'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { size } from '@/lib/format'

type OwnLogsState = { off: boolean; bytes: number | null; why?: string }

export const ownLogsQuery = (ws: string, id: string) =>
	queryOptions({
		queryKey: ['database-own-logs', ws, id],
		queryFn: () => api<OwnLogsState>(`/api/v1/workspaces/${ws}/databases/${id}/own-logs`),
	})

/** Under this it is not worth a button: empty tables take a little. */
const LEAST = 1024 ** 2

export function OwnLogs({ ws, s, admin }: { ws: string; s: Service; admin: boolean }) {
	const qc = useQueryClient()
	const q = useQuery(ownLogsQuery(ws, s.id))
	const [asking, setAsking] = useState(false)
	const [old, setOld] = useState(false)
	if (q.isPending) return <span className="text-ink-3">Looking…</span>
	if (q.isError) return <span className="text-ink-3">{q.error.message}</span>
	const { off, bytes, why } = q.data
	const left = bytes != null && bytes >= LEAST ? size(bytes) : ''
	const send = async (deleteOld: boolean) => {
		await api(`/api/v1/workspaces/${ws}/databases/${s.id}/own-logs/off`, {
			method: 'POST',
			body: { deleteOld },
		})
		say(
			off ? `Deleting ${s.name}’s old logs` : `${s.name} is backed up, then restarts`,
			'Activity says how it went.',
		)
		await qc.invalidateQueries({ queryKey: ['database-own-logs', ws, s.id] })
	}
	return (
		<span className="flex flex-wrap items-center justify-end gap-2">
			<span title={why}>
				{off ? (left ? `Off, ${left} of old ones left` : 'Off') : left ? `On, ${left}` : 'On'}
			</span>
			{admin && (!off || left) && (
				<Button
					size="sm"
					variant="outline"
					onClick={() => {
						setOld(off)
						setAsking(true)
					}}
				>
					{off ? 'Delete them…' : 'Turn them off…'}
				</Button>
			)}
			<Confirm
				open={asking}
				onOpenChange={setAsking}
				title={off ? `Delete ${s.name}’s old logs?` : `Turn off ${s.name}’s heavy logs?`}
				desc={
					off
						? `${left} that ClickHouse wrote about itself goes for good. Your apps’ data is not touched, and it does not restart.`
						: `${s.name} is backed up, then restarts once, usually for less than a minute, on the newest build of its version. Changes waiting for it go along. Your apps’ data stays. The logs that help find a fault are kept.`
				}
				action={off ? 'Delete them' : 'Back up and restart'}
				onConfirm={() => send(old)}
			>
				{!off && (
					<label htmlFor="own-logs-old" className="mt-3 flex items-start gap-2.5">
						<Checkbox
							id="own-logs-old"
							className="mt-0.5"
							checked={old}
							onCheckedChange={(v) => setOld(v === true)}
						/>
						<span>
							Also delete what they wrote{left && ` (${left})`}. Until then it stays on the disk and still
							takes memory now and then.
						</span>
					</label>
				)}
			</Confirm>
		</span>
	)
}
